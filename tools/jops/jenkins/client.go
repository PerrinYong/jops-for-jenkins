package jenkins

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"
)

const DefaultMaxBytes int64 = 8 << 20

type Options struct {
	BaseURL  string
	Username string
	Secret   string
	// Token is retained for source compatibility. New callers should use Secret.
	Token      string
	Timeout    time.Duration
	HTTPClient *http.Client
	CAFile     string
	Retries    int
	NoProxy    bool
}

type Client struct {
	baseURL  *url.URL
	username string
	secret   string
	http     *http.Client
	retries  int
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Truncated  bool
}

type Request struct {
	Method         string
	Endpoint       string
	Header         http.Header
	Body           []byte
	Context        context.Context
	MaxBytes       int64
	AllowTruncated bool
}

type HTTPError struct {
	StatusCode int
	Status     string
	Location   string
	Body       string
}

type ConnectionRoute struct {
	SchemaVersion string `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	Host          string `json:"host"`
	Loopback      bool   `json:"loopback"`
	PrivateIP     bool   `json:"privateIp"`
	Mode          string `json:"mode"`
	Proxy         string `json:"proxy,omitempty"`
	Warning       string `json:"warning,omitempty"`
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
		return nil, errors.New("invalid Jenkins URL")
	}
	if baseURL.Scheme != "http" && baseURL.Scheme != "https" {
		return nil, errors.New("Jenkins URL must use http or https")
	}
	if baseURL.Host == "" || baseURL.User != nil || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, errors.New("Jenkins URL must include a host and must not include query or fragment")
	}
	secret := options.Secret
	if secret != "" && options.Token != "" && secret != options.Token {
		return nil, errors.New("authentication Secret and legacy Token contain different values")
	}
	if secret == "" {
		secret = options.Token
	}
	if (options.Username == "") != (secret == "") {
		return nil, errors.New("Jenkins username and authentication secret must be provided together")
	}
	if strings.ContainsAny(options.Username, ":\r\n") || options.Timeout < 0 || options.Retries < 0 || options.Retries > 5 {
		return nil, errors.New("invalid username, timeout or retry count (0..5)")
	}
	if err := validatePath(baseURL.EscapedPath()); err != nil {
		return nil, err
	}
	if !strings.HasSuffix(baseURL.Path, "/") {
		baseURL.Path += "/"
		if baseURL.RawPath != "" {
			baseURL.RawPath += "/"
		}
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
	httpClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if options.CAFile != "" || options.NoProxy {
		baseTransport := httpClient.Transport
		if baseTransport == nil {
			baseTransport = http.DefaultTransport
		}
		configuredTransport, ok := baseTransport.(*http.Transport)
		if !ok {
			return nil, errors.New("custom CA or no-proxy requires an HTTP transport that can be cloned")
		}
		transport := configuredTransport.Clone()
		if options.CAFile != "" {
			pem, err := os.ReadFile(options.CAFile)
			if err != nil {
				return nil, errors.New("cannot read CA file")
			}
			pool, poolErr := x509.SystemCertPool()
			if poolErr != nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("CA file contains no certificates")
			}
			transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
		}
		if options.NoProxy {
			transport.Proxy = nil
		}
		httpClient.Transport = transport
	}

	return &Client{
		baseURL:  baseURL,
		username: options.Username,
		secret:   secret,
		http:     httpClient,
		retries:  options.Retries,
	}, nil
}

// InspectConnectionRoute reports whether Go's HTTP transport would use a
// proxy for the configured Jenkins URL. It never opens a network connection
// and never includes proxy userinfo in the result.
func InspectConnectionRoute(rawURL string, noProxy bool) (*ConnectionRoute, error) {
	return inspectConnectionRoute(rawURL, noProxy, http.ProxyFromEnvironment)
}

func inspectConnectionRoute(rawURL string, noProxy bool, proxyForRequest func(*http.Request) (*url.URL, error)) (*ConnectionRoute, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid Jenkins URL")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	privateIP := ip != nil && ip.IsPrivate()
	result := &ConnectionRoute{
		SchemaVersion: "v1",
		Kind:          "jenkins.connection.route",
		Target:        u.Scheme + "://" + u.Host + u.EscapedPath(),
		Host:          u.Hostname(),
		Loopback:      loopback,
		PrivateIP:     privateIP,
		Mode:          "direct",
	}
	if noProxy {
		return result, nil
	}
	proxyURL, err := proxyForRequest(&http.Request{URL: u})
	if err != nil {
		return nil, errors.New("invalid HTTP proxy environment")
	}
	if proxyURL == nil {
		return result, nil
	}
	result.Mode = "proxy"
	result.Proxy = proxyURL.Scheme + "://" + proxyURL.Host
	if loopback || privateIP {
		result.Warning = "proxy-selected-for-local-target; verify NO_PROXY or retry with --no-proxy"
	}
	return result, nil
}

func (c *Client) BaseURL() string {
	return c.baseURL.String()
}

func (c *Client) HasCredentials() bool {
	return c.username != "" && c.secret != ""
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

	if request.Context == nil {
		request.Context = context.Background()
	}
	if request.MaxBytes == 0 {
		request.MaxBytes = DefaultMaxBytes
	}
	if request.MaxBytes < 1 || request.MaxBytes > 128<<20 {
		return nil, errors.New("response byte limit must be 1..134217728")
	}
	request.Method = method
	var response *Response
	for attempt := 0; ; attempt++ {
		response, err = c.do(request, endpointURL, "", "")
		if err != nil {
			return nil, err
		}
		if !isSafeMethod(method) || attempt >= c.retries || (response.StatusCode != 429 && response.StatusCode != 502 && response.StatusCode != 503 && response.StatusCode != 504) {
			break
		}
		if err := Pause(request.Context, time.Duration(1<<attempt)*250*time.Millisecond); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusForbidden || isSafeMethod(method) || !bytes.Contains(response.Body, []byte("No valid crumb was included in the request")) {
		return response, nil
	}

	crumbField, crumb, crumbErr := c.fetchCrumb(request.Context)
	if crumbErr != nil || crumbField == "" || crumb == "" {
		return response, nil
	}
	return c.do(request, endpointURL, crumbField, crumb)
}

func (c *Client) GetJSON(endpoint string, destination any) (*Response, error) {
	return c.GetJSONContext(context.Background(), endpoint, destination)
}

func (c *Client) GetJSONContext(ctx context.Context, endpoint string, destination any) (*Response, error) {
	response, err := c.Do(Request{Context: ctx, Method: http.MethodGet, Endpoint: endpoint})
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response, NewHTTPError(response)
	}
	if err := json.Unmarshal(response.Body, destination); err != nil {
		return response, errors.New("expected Jenkins JSON; check authentication, SSO routing and endpoint")
	}
	return response, nil
}

func NewHTTPError(response *Response) error {
	if response == nil {
		return errors.New("empty Jenkins response")
	}
	body := "response body omitted; verify permissions, authentication and endpoint"
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		body = "redirect refused; check base URL and SSO routing"
	}
	return &HTTPError{
		StatusCode: response.StatusCode,
		Status:     fmt.Sprintf("%d %s", response.StatusCode, http.StatusText(response.StatusCode)),
		Body:       body,
	}
}

func (c *Client) resolve(endpoint string) (*url.URL, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, errors.New("Jenkins endpoint is required")
	}
	if strings.HasPrefix(endpoint, "//") || strings.Contains(endpoint, "\\") {
		return nil, errors.New("invalid Jenkins endpoint")
	}
	reference, err := url.Parse(strings.TrimPrefix(endpoint, "/"))
	if err != nil {
		return nil, errors.New("invalid Jenkins endpoint encoding")
	}
	if reference.IsAbs() || reference.Host != "" || reference.Fragment != "" {
		return nil, errors.New("Jenkins endpoint must be a relative path without a fragment")
	}
	if err := validatePath(reference.EscapedPath()); err != nil {
		return nil, err
	}
	decodedPath := reference.EscapedPath()
	for i := 0; i < 4; i++ {
		if strings.HasPrefix(decodedPath, "/") {
			return nil, errors.New("encoded absolute endpoint is not allowed")
		}
		next, err := url.PathUnescape(decodedPath)
		if err != nil || next == decodedPath {
			break
		}
		decodedPath = next
	}
	resolved := c.baseURL.ResolveReference(reference)
	if !strings.HasPrefix(resolved.EscapedPath(), c.baseURL.EscapedPath()) {
		return nil, errors.New("endpoint escapes Jenkins context path")
	}
	return resolved, nil
}

func (c *Client) do(request Request, endpointURL *url.URL, crumbField, crumb string) (*Response, error) {
	req, err := http.NewRequestWithContext(request.Context, request.Method, endpointURL.String(), bytes.NewReader(request.Body))
	if err != nil {
		return nil, errors.New("invalid HTTP request")
	}
	for key, values := range request.Header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if c.username != "" {
		req.SetBasicAuth(c.username, c.secret)
	}
	if crumbField != "" {
		req.Header.Set(crumbField, crumb)
	}

	res, err := c.http.Do(req)
	if err != nil {
		if request.Context.Err() != nil {
			return nil, request.Context.Err()
		}
		return nil, errors.New("Jenkins transport failed; check TLS, connectivity or timeout; write outcome may be unknown, do not replay blindly")
	}
	defer res.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(res.Body, request.MaxBytes+1))
	if err != nil {
		return nil, errors.New("Jenkins response interrupted; write outcome may be unknown")
	}
	truncated := int64(len(responseBody)) > request.MaxBytes
	if truncated && !request.AllowTruncated {
		return nil, errors.New("Jenkins response exceeds byte limit; narrow tree query or use bounded log collection")
	}
	if truncated {
		responseBody = responseBody[:request.MaxBytes]
	}
	return &Response{StatusCode: res.StatusCode, Header: res.Header.Clone(), Body: responseBody, Truncated: truncated}, nil
}

func (c *Client) fetchCrumb(ctx context.Context) (string, string, error) {
	endpointURL, err := c.resolve("crumbIssuer/api/json")
	if err != nil {
		return "", "", err
	}
	response, err := c.do(Request{Context: ctx, Method: http.MethodGet, MaxBytes: 65536}, endpointURL, "", "")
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
	if !strings.EqualFold(crumb.Field, "Jenkins-Crumb") && !strings.EqualFold(crumb.Field, ".crumb") {
		return "", "", errors.New("unsupported crumb header")
	}
	return crumb.Field, crumb.Value, nil
}

func Pause(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func validatePath(path string) error {
	for i := 0; i < 4; i++ {
		if strings.ContainsAny(path, "\\\r\n\x00") {
			return errors.New("invalid path")
		}
		for _, segment := range strings.Split(path, "/") {
			if segment == ".." || segment == "." {
				return errors.New("path traversal is not allowed")
			}
		}
		decoded, err := url.PathUnescape(path)
		if err != nil || decoded == path {
			return nil
		}
		path = decoded
	}
	return errors.New("excessive path encoding")
}

// RelativeLocation validates a server-provided queue or artifact location before
// sending any credentials to it. Location is never used as a new controller URL.
func (c *Client) RelativeLocation(location string) (string, error) {
	u, err := url.Parse(location)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid server location")
	}
	if !u.IsAbs() {
		u = c.baseURL.ResolveReference(u)
	}
	if u.Scheme != c.baseURL.Scheme || u.Host != c.baseURL.Host || !strings.HasPrefix(u.EscapedPath(), c.baseURL.EscapedPath()) {
		return "", errors.New("server location escapes configured Jenkins URL")
	}
	path := strings.TrimPrefix(u.EscapedPath(), c.baseURL.EscapedPath())
	if _, err := c.resolve(path); err != nil {
		return "", err
	}
	return path, nil
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
