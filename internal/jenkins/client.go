package jenkins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

const maxErrorBody = 64 << 10

type Options struct {
	BaseURL    string
	Username   string
	Token      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type Client struct {
	baseURL  *url.URL
	username string
	token    string
	http     *http.Client
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

type Request struct {
	Method   string
	Endpoint string
	Header   http.Header
	Body     []byte
}

type HTTPError struct {
	StatusCode int
	Status     string
	Location   string
	Body       string
}

func (e *HTTPError) Error() string {
	if e.Location != "" {
		return fmt.Sprintf("Jenkins returned %s (redirect to %s)", e.Status, e.Location)
	}
	if e.Body != "" {
		return fmt.Sprintf("Jenkins returned %s: %s", e.Status, e.Body)
	}
	return fmt.Sprintf("Jenkins returned %s", e.Status)
}

func New(options Options) (*Client, error) {
	if strings.TrimSpace(options.BaseURL) == "" {
		return nil, errors.New("Jenkins URL is required")
	}
	baseURL, err := url.Parse(options.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse Jenkins URL: %w", err)
	}
	if baseURL.Scheme != "http" && baseURL.Scheme != "https" {
		return nil, errors.New("Jenkins URL must use http or https")
	}
	if baseURL.Host == "" || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, errors.New("Jenkins URL must include a host and must not include query or fragment")
	}
	if (options.Username == "") != (options.Token == "") {
		return nil, errors.New("Jenkins username and API token must be provided together")
	}
	if !strings.HasSuffix(baseURL.Path, "/") {
		baseURL.Path += "/"
	}

	httpClient := &http.Client{}
	if options.HTTPClient != nil {
		clone := *options.HTTPClient
		httpClient = &clone
	}
	if options.Timeout > 0 {
		httpClient.Timeout = options.Timeout
	} else if httpClient.Timeout == 0 {
		httpClient.Timeout = 30 * time.Second
	}
	if httpClient.Jar == nil {
		httpClient.Jar, _ = cookiejar.New(nil)
	}
	if httpClient.CheckRedirect == nil {
		httpClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	return &Client{
		baseURL:  baseURL,
		username: options.Username,
		token:    options.Token,
		http:     httpClient,
	}, nil
}

func (c *Client) BaseURL() string {
	return c.baseURL.String()
}

func (c *Client) HasCredentials() bool {
	return c.username != "" && c.token != ""
}

func (c *Client) Do(request Request) (*Response, error) {
	method := strings.ToUpper(strings.TrimSpace(request.Method))
	if method == "" {
		method = http.MethodGet
	}
	endpointURL, err := c.resolve(request.Endpoint)
	if err != nil {
		return nil, err
	}

	response, err := c.do(method, endpointURL, request.Header, request.Body, "", "")
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusForbidden || isSafeMethod(method) {
		return response, nil
	}

	crumbField, crumb, crumbErr := c.fetchCrumb()
	if crumbErr != nil || crumbField == "" || crumb == "" {
		return response, nil
	}
	return c.do(method, endpointURL, request.Header, request.Body, crumbField, crumb)
}

func (c *Client) GetJSON(endpoint string, destination any) (*Response, error) {
	response, err := c.Do(Request{Method: http.MethodGet, Endpoint: endpoint})
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response, NewHTTPError(response)
	}
	if err := json.Unmarshal(response.Body, destination); err != nil {
		return response, fmt.Errorf("decode Jenkins JSON response: %w", err)
	}
	return response, nil
}

func NewHTTPError(response *Response) error {
	if response == nil {
		return errors.New("empty Jenkins response")
	}
	body := strings.TrimSpace(string(response.Body))
	if len(body) > maxErrorBody {
		body = body[:maxErrorBody] + "…"
	}
	contentType := response.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(contentType), "text/html") {
		body = "HTML response omitted; verify authentication and reverse-proxy/SSO routing"
	}
	return &HTTPError{
		StatusCode: response.StatusCode,
		Status:     fmt.Sprintf("%d %s", response.StatusCode, http.StatusText(response.StatusCode)),
		Location:   response.Header.Get("Location"),
		Body:       body,
	}
}

func (c *Client) resolve(endpoint string) (*url.URL, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, errors.New("Jenkins endpoint is required")
	}
	reference, err := url.Parse(strings.TrimPrefix(endpoint, "/"))
	if err != nil {
		return nil, fmt.Errorf("parse Jenkins endpoint: %w", err)
	}
	if reference.IsAbs() || reference.Host != "" || reference.Fragment != "" {
		return nil, errors.New("Jenkins endpoint must be a relative path without a fragment")
	}
	for _, segment := range strings.Split(reference.Path, "/") {
		if segment == ".." {
			return nil, errors.New("Jenkins endpoint must not escape the configured base path")
		}
	}
	return c.baseURL.ResolveReference(reference), nil
}

func (c *Client) do(method string, endpointURL *url.URL, headers http.Header, body []byte, crumbField, crumb string) (*Response, error) {
	req, err := http.NewRequest(method, endpointURL.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Jenkins request: %w", err)
	}
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if c.username != "" {
		req.SetBasicAuth(c.username, c.token)
	}
	if crumbField != "" {
		req.Header.Set(crumbField, crumb)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send Jenkins request: %w", err)
	}
	defer res.Body.Close()
	responseBody, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read Jenkins response: %w", err)
	}
	return &Response{StatusCode: res.StatusCode, Header: res.Header.Clone(), Body: responseBody}, nil
}

func (c *Client) fetchCrumb() (string, string, error) {
	endpointURL, err := c.resolve("crumbIssuer/api/json")
	if err != nil {
		return "", "", err
	}
	response, err := c.do(http.MethodGet, endpointURL, nil, nil, "", "")
	if err != nil {
		return "", "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", NewHTTPError(response)
	}
	var crumb struct {
		Field string `json:"crumbRequestField"`
		Value string `json:"crumb"`
	}
	if err := json.Unmarshal(response.Body, &crumb); err != nil {
		return "", "", fmt.Errorf("decode Jenkins crumb: %w", err)
	}
	return crumb.Field, crumb.Value, nil
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
