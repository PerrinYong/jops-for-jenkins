package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

type connectionFlags struct {
	flags          *flag.FlagSet
	profile        string
	url            string
	username       string
	authSecretFile string
	tokenFile      string
	timeout        time.Duration
	caFile         string
	retries        int
	noProxy        bool
}

type headerFlags []string

func (h *headerFlags) String() string { return strings.Join(*h, ",") }
func (h *headerFlags) Set(value string) error {
	*h = append(*h, value)
	return nil
}

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	if topic, ok := helpTopic(args); ok {
		return showHelp(topic, stdout, stderr, version)
	}
	return dispatch(args, stdin, stdout, stderr, version)
}

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	switch args[0] {
	case "official":
		return runLegacyNode(args[1:], stdout, stderr)
	case "version", "--version":
		fmt.Fprintf(stdout, "jops %s\n", version)
		return 0
	case "profile":
		return runProfile(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr, version)
	case "discover":
		return runDiscover(args[1:], stdout, stderr)
	case "api":
		return runAPI(args[1:], stdin, stdout, stderr)
	case "connection":
		if len(args) > 1 && args[1] == "test" {
			return runOperation(args[0], args[1:], stdout, stderr)
		}
		return runConnection(args[1:], stdout, stderr)
	case "auth", "artifact", "run", "job", "node", "queue", "plugin", "jcasc":
		return runOperation(args[0], args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runDiscover(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	flags.SetOutput(stderr)
	connection := bindConnectionFlags(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "discover does not accept positional arguments")
		return 2
	}
	client, err := newClient(connection)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	result, err := discover(client)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintf(stderr, "write discovery output: %v\n", err)
		return 1
	}
	return 0
}

func runAPI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("api", flag.ContinueOnError)
	flags.SetOutput(stderr)
	connection := bindConnectionFlags(flags)
	method := flags.String("method", http.MethodGet, "HTTP method")
	data := flags.String("data", "", "literal request body (do not use for secrets)")
	file := flags.String("file", "", "request body file; use - for stdin")
	contentType := flags.String("content-type", "", "request Content-Type")
	showHeaders := flags.Bool("show-headers", false, "print response status and headers before the body")
	apply := flags.Bool("apply", false, "confirm this mutating request")
	maxBytes := flags.Int64("max-bytes", jenkins.DefaultMaxBytes, "maximum response bytes")
	var rawHeaders headerFlags
	flags.Var(&rawHeaders, "header", "request header in Name: Value form; repeatable")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "api requires exactly one relative endpoint")
		return 2
	}
	if *data != "" && *file != "" {
		fmt.Fprintln(stderr, "--data and --file are mutually exclusive")
		return 2
	}
	if strings.ToUpper(*method) != "GET" && strings.ToUpper(*method) != "HEAD" && strings.ToUpper(*method) != "OPTIONS" && !*apply {
		fmt.Fprintln(stderr, "mutating API request requires --apply after reviewing its effects")
		return 2
	}

	body, err := requestBody(*data, *file, stdin)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	headers, err := parseHeaders(rawHeaders)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *contentType != "" {
		headers.Set("Content-Type", *contentType)
	}
	client, err := newClient(connection)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	response, err := client.Do(jenkins.Request{
		Method:   *method,
		Endpoint: flags.Arg(0),
		Header:   headers,
		Body:     body,
		MaxBytes: *maxBytes,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		fmt.Fprintln(stderr, jenkins.NewHTTPError(response))
		return 1
	}
	if *showHeaders {
		fmt.Fprintf(stdout, "HTTP %d\n", response.StatusCode)
		if err := client.PublicHeaders(response.Header).Write(stdout); err != nil {
			fmt.Fprintf(stderr, "write response headers: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout)
	}
	var decoded any
	if json.Unmarshal(response.Body, &decoded) == nil {
		if err := writeJSON(stdout, client, decoded); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "text/html") {
		fmt.Fprintln(stderr, "unexpected HTML response; check endpoint and SSO routing")
		return 1
	}
	if _, err := io.WriteString(stdout, client.Redact(string(response.Body))); err != nil {
		fmt.Fprintf(stderr, "write response body: %v\n", err)
		return 1
	}
	if len(response.Body) > 0 && response.Body[len(response.Body)-1] != '\n' {
		_, _ = fmt.Fprintln(stdout)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		fmt.Fprintln(stderr, jenkins.NewHTTPError(response))
		return 1
	}
	return 0
}

func bindProfile(c *connectionFlags) {
	// flag.PrintDefaults otherwise includes the operator's URL, identity and paths.
	c.flags.Usage = func() {
		fmt.Fprintf(c.flags.Output(), "Options for jops %s:\n", c.flags.Name())
		for _, name := range []string{"profile", "url", "user", "ca-file"} {
			if f := c.flags.Lookup(name); f != nil {
				f.DefValue = ""
			}
		}
		c.flags.PrintDefaults()
	}
	c.flags.StringVar(&c.profile, "profile", os.Getenv("JOPS_PROFILE"), "named Jenkins connection (or JOPS_PROFILE)")
}

func bindIdentityFlags(flags *flag.FlagSet) *connectionFlags {
	connection := &connectionFlags{flags: flags}
	bindProfile(connection)
	flags.StringVar(&connection.url, "url", os.Getenv("JENKINS_URL"), "Jenkins base URL (or JENKINS_URL)")
	flags.StringVar(&connection.username, "user", os.Getenv("JENKINS_USER"), "Jenkins username (or JENKINS_USER)")
	flags.StringVar(&connection.authSecretFile, "auth-secret-file", "", "file containing a Jenkins authentication secret")
	flags.StringVar(&connection.tokenFile, "token-file", "", "protected file containing a Jenkins API token")
	connection.caFile = os.Getenv("JENKINS_CA_FILE")
	return connection
}

func bindConnectionFlags(flags *flag.FlagSet) *connectionFlags {
	connection := bindIdentityFlags(flags)
	flags.DurationVar(&connection.timeout, "timeout", 30*time.Second, "request timeout")
	flags.StringVar(&connection.caFile, "ca-file", connection.caFile, "custom PEM CA bundle; TLS verification remains enabled")
	flags.IntVar(&connection.retries, "retries", 2, "retry count for read-only 429/502/503/504 responses (0..5)")
	flags.BoolVar(&connection.noProxy, "no-proxy", false, "connect directly and ignore HTTP_PROXY/HTTPS_PROXY for this invocation")
	return connection
}

func newClient(connection *connectionFlags) (*jenkins.Client, error) {
	if err := connection.resolveProfile(); err != nil {
		return nil, err
	}
	token := os.Getenv("JENKINS_TOKEN")
	secret := os.Getenv("JENKINS_AUTH_SECRET")
	if connection.profile != "" {
		token, secret = "", ""
	}
	if secret != "" && token != "" && secret != token {
		return nil, errors.New("JENKINS_AUTH_SECRET and JENKINS_TOKEN contain different values")
	}
	if token != "" {
		secret = token
	}
	if connection.authSecretFile != "" && connection.tokenFile != "" {
		return nil, errors.New("use only one of --auth-secret-file and --token-file")
	}
	secretFile := connection.tokenFile
	if secretFile == "" {
		secretFile = connection.authSecretFile
	}
	if secretFile == "" && secret != "" {
		for key, value := range map[string]string{
			"JENKINS_URL": connection.url, "JENKINS_USER": connection.username, "JENKINS_CA_FILE": connection.caFile,
		} {
			if configured := os.Getenv(key); configured != "" && configured != value {
				return nil, errors.New("cannot override " + key + " with environment credentials, select a separate profile")
			}
		}
	}
	if secretFile != "" {
		contents, err := os.ReadFile(secretFile)
		if err != nil {
			return nil, fmt.Errorf("read authentication secret file: %w", err)
		}
		secret = strings.TrimSpace(string(contents))
		if secret == "" {
			return nil, errors.New("empty authentication secret file")
		}
	}
	return jenkins.New(jenkins.Options{
		BaseURL:  connection.url,
		Username: connection.username,
		Secret:   secret,
		Timeout:  connection.timeout,
		CAFile:   connection.caFile,
		Retries:  connection.retries,
		NoProxy:  connection.noProxy,
	})
}

func runConnection(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "inspect" {
		fmt.Fprintln(stderr, "connection requires the inspect subcommand")
		return 2
	}
	flags := flag.NewFlagSet("connection inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	conn := &connectionFlags{flags: flags}
	bindProfile(conn)
	targetURL := flags.String("url", os.Getenv("JENKINS_URL"), "Jenkins base URL (or JENKINS_URL)")
	noProxy := flags.Bool("no-proxy", false, "report an explicitly direct connection")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "connection inspect does not accept positional arguments")
		return 2
	}
	conn.url, conn.noProxy = *targetURL, *noProxy
	if err := conn.resolveProfile(); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	result, err := jenkins.InspectConnectionRoute(conn.url, conn.noProxy)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := writeJSON(stdout, nil, result); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func requestBody(data, file string, stdin io.Reader) ([]byte, error) {
	if file == "" {
		return []byte(data), nil
	}
	if file == "-" {
		body, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read request body from stdin: %w", err)
		}
		return body, nil
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read request body file: %w", err)
	}
	return body, nil
}

func parseHeaders(rawHeaders []string) (http.Header, error) {
	headers := make(http.Header)
	for _, raw := range rawHeaders {
		name, value, found := strings.Cut(raw, ":")
		if !found || strings.TrimSpace(name) == "" {
			return nil, errors.New("invalid header; expected Name: Value")
		}
		headerName := strings.TrimSpace(name)
		if strings.EqualFold(headerName, "Authorization") ||
			strings.EqualFold(headerName, "Proxy-Authorization") ||
			strings.EqualFold(headerName, "Cookie") {
			return nil, errors.New("authentication and cookie headers cannot be passed on the command line")
		}
		headers.Add(headerName, strings.TrimSpace(value))
	}
	return headers, nil
}

type discoveryResult struct {
	SchemaVersion string            `json:"schemaVersion"`
	Kind          string            `json:"kind"`
	URL           string            `json:"url"`
	Version       string            `json:"version,omitempty"`
	Controller    controllerSummary `json:"controller"`
	Identity      identitySummary   `json:"identity"`
	Features      featureSummary    `json:"features"`
	Plugins       jenkins.Evidence  `json:"plugins"`
}

type controllerSummary struct {
	NodeName     string `json:"nodeName,omitempty"`
	Mode         string `json:"mode,omitempty"`
	NumExecutors int    `json:"numExecutors"`
	QuietingDown bool   `json:"quietingDown"`
	UseCrumbs    bool   `json:"useCrumbs"`
}

type identitySummary struct {
	Name          string `json:"name,omitempty"`
	Authenticated bool   `json:"authenticated"`
	Anonymous     bool   `json:"anonymous"`
}

type featureSummary struct {
	RemoteAPI    bool   `json:"remoteApi"`
	CrumbIssuer  string `json:"crumbIssuer"`
	JCasC        string `json:"jcasc"`
	Pipeline     string `json:"pipeline"`
	Multibranch  string `json:"multibranch"`
	PipelineREST string `json:"pipelineRest"`
}

func discover(client *jenkins.Client) (*discoveryResult, error) {
	var controller controllerSummary
	response, err := client.GetJSON("api/json?tree=nodeName,mode,numExecutors,quietingDown,useCrumbs", &controller)
	if err != nil {
		return nil, fmt.Errorf("discover Jenkins controller: %w", err)
	}
	var identity identitySummary
	if _, err := client.GetJSON("whoAmI/api/json", &identity); err != nil {
		return nil, fmt.Errorf("discover Jenkins identity: %w", err)
	}
	if client.HasCredentials() && (!identity.Authenticated || identity.Anonymous) {
		return nil, errors.New("configured Jenkins credentials were not accepted; whoAmI returned anonymous")
	}
	crumbIssuer := "unknown"
	var crumb json.RawMessage
	crumbResponse, crumbErr := client.GetJSON("crumbIssuer/api/json", &crumb)
	if crumbErr == nil {
		crumbIssuer = "available"
	} else if crumbResponse != nil && crumbResponse.StatusCode == http.StatusNotFound {
		crumbIssuer = "absent"
	} else if crumbResponse != nil && (crumbResponse.StatusCode == http.StatusForbidden || crumbResponse.StatusCode == http.StatusUnauthorized) {
		crumbIssuer = "inaccessible"
	} else {
		return nil, fmt.Errorf("discover Jenkins crumb issuer: %w", crumbErr)
	}
	var inventory struct {
		Plugins []struct {
			ShortName string `json:"shortName"`
			Version   string `json:"version"`
			Active    bool   `json:"active"`
			Enabled   bool   `json:"enabled"`
		} `json:"plugins"`
	}
	res, inventoryErr := client.GetJSON("pluginManager/api/json?tree=plugins[shortName,version,active,enabled]", &inventory)
	if inventoryErr == nil && inventory.Plugins == nil {
		inventoryErr = errors.New("plugin inventory response omitted the plugins array")
	}
	plugins := jenkins.Evidence{Status: "available", Data: inventory}
	if inventoryErr != nil {
		plugins = jenkins.Evidence{Status: "unknown", Reason: inventoryErr.Error()}
		if res != nil {
			plugins.HTTPStatus = res.StatusCode
			if res.StatusCode == 403 || res.StatusCode == 401 {
				plugins.Status = "inaccessible"
			}
		}
	}
	feature := func(name string) string {
		if inventoryErr != nil {
			return "unknown"
		}
		for _, p := range inventory.Plugins {
			if p.ShortName == name {
				if p.Active && p.Enabled {
					return "available"
				}
				return "disabled"
			}
		}
		return "absent"
	}
	return &discoveryResult{
		SchemaVersion: "v1",
		Kind:          "jenkins.discovery",
		URL:           client.BaseURL(),
		Version:       response.Header.Get("X-Jenkins"),
		Controller:    controller,
		Identity:      identity,
		Plugins:       plugins,
		Features: featureSummary{
			RemoteAPI:   true,
			CrumbIssuer: crumbIssuer,
			JCasC:       feature("configuration-as-code"), Pipeline: feature("workflow-job"), Multibranch: feature("workflow-multibranch"), PipelineREST: feature("pipeline-rest-api"),
		},
	}, nil
}

func printUsage(output io.Writer) { fmt.Fprintln(output, usage) }

const usage = `JOps for Jenkins - an agent-first toolkit for Jenkins engineering and operations

Usage:
  jops help [GROUP [COMMAND]]
  jops version
  jops profile add --url URL --user USER --token-file ABS_PATH [--ca-file ABS_PATH] [--no-proxy] NAME
  jops profile list
  jops doctor [--offline] [--expect-version VERSION] [--profile NAME] [JOB]
  Select a connection with JOPS_PROFILE or --profile NAME before positional arguments.
  jops discover [--url URL] [--user USER] [--token-file FILE]
  jops auth check [job]
  jops connection inspect|test [--url URL] [--no-proxy]
  jops api [options] <relative-endpoint>
  jops run preflight [--node LABEL] [--param KEY=VALUE] [--show-default NAME] <job>
  jops job search [--folder PATH] [--depth 2] [--limit 20] [fragment]
  jops run params [--source auto|config|history] [--limit 25] <job>
  jops run find [--param KEY=VALUE] [--limit 25] [--since 7d] [--result SUCCESS] [--cursor VALUE] <job>
  jops run trigger --apply --out ticket.json [--follow --progress stages] [--param KEY=VALUE] <job>
  jops run watch [options] [job] [number]
  jops run inspect|diagnose [options] <job> [number]
  jops run log [options] <job> <number>
  jops run report [--full] [--match GLOB --dir NEW] <job> [number]
  jops artifact fetch --match GLOB [--dir NEW] [--expected-sha SHA256] <job> <number>
  jops job review <config.xml>
  jops job diff <before.xml> <after.xml>
  jops job render|render-scm|plan|apply|inspect|export|verify [options] [job]
  jops node list|inspect|doctor [--all] [node]
  jops node render --remote-fs ABSOLUTE_PATH --out NEW.xml NAME
  jops node create (--remote-fs PATH | --file DRAFT.xml) [--apply] NAME
  jops node verify [--remote-fs PATH | --file DRAFT.xml] NAME
  jops node export --out NEW.xml --sensitive-output NAME
  jops node tools [--profile NAME | --url URL] [--java-sha256 HASH --jar-sha256 HASH --out NEW.json]
  jops queue list [options]
  jops plugin inventory [options]
  jops jcasc schema|check [options]

Options precede positional arguments (node create also accepts trailing --apply).
Mutations require --apply.
Exit codes: 0 success; 1 request/verification error; 2 usage;
3 completed non-SUCCESS build; 4 watch timeout/interruption (build continues).

Authentication:
  Prefer HTTPS + username + Jenkins API token. On Windows configure
  TokenCredentialPath for tools/invoke-jops.ps1 (DPAPI). Direct clients use
  JENKINS_URL, JENKINS_USER and --token-file or JENKINS_TOKEN.
  JENKINS_AUTH_SECRET / --auth-secret-file also support permitted passwords.
  No inline secret flag is provided to avoid process-list leaks.
  Use connection inspect before authenticated calls when a private Controller may
  be intercepted by HTTP_PROXY/HTTPS_PROXY; --no-proxy applies only to this process.

Run "jops help node" or "jops node create --help" for focused help.`
