package jenkins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

type SCMPipelineOptions struct {
	RepositoryURL       string
	CredentialsID       string
	Branch              string
	ScriptPath          string
	Description         string
	RecursiveSubmodules bool
	ParentCredentials   bool
	CheckoutTimeout     int
}

// RenderPipeline wraps an inline Jenkinsfile without interpreting Groovy or
// guessing plugin step availability. SCM-backed pipelines should keep using
// their existing SCM definition rather than replacing it with this template.
func RenderPipeline(script []byte) ([]byte, error) {
	if len(bytes.TrimSpace(script)) == 0 || len(script) > int(DefaultMaxBytes) || !utf8.Valid(script) {
		return nil, errors.New("Jenkinsfile must be nonempty UTF-8 and at most 8 MiB")
	}
	for _, r := range string(script) {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0xfffe || r == 0xffff {
			return nil, errors.New("Jenkinsfile contains characters forbidden in XML 1.0")
		}
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, script); err != nil {
		return nil, errors.New("Jenkinsfile cannot be represented as XML")
	}
	data := []byte(`<flow-definition><description>Managed Pipeline</description><keepDependencies>false</keepDependencies><properties/><definition class="org.jenkinsci.plugins.workflow.cps.CpsFlowDefinition"><script>` + escaped.String() + `</script><sandbox>true</sandbox></definition><triggers/><disabled>false</disabled></flow-definition>`)
	if _, err := XMLFields(data); err != nil {
		return nil, err
	}
	return data, nil
}

// RenderSCMPipeline creates a Pipeline-from-SCM config.xml without contacting
// Jenkins. It deliberately supports only the stable GitSCM fields required by
// a reproducible single-branch Pipeline; callers still use plan/apply/verify.
func RenderSCMPipeline(options SCMPipelineOptions) ([]byte, error) {
	if err := validateSCMPipelineOptions(&options); err != nil {
		return nil, err
	}
	escape := func(value string) string {
		var out bytes.Buffer
		_ = xml.EscapeText(&out, []byte(value))
		return out.String()
	}

	credentials := ""
	if options.CredentialsID != "" {
		credentials = "<credentialsId>" + escape(options.CredentialsID) + "</credentialsId>"
	}
	extensions := "<extensions/>"
	if options.RecursiveSubmodules {
		extensions = `<extensions><hudson.plugins.git.extensions.impl.CloneOption><shallow>false</shallow><noTags>false</noTags><reference></reference><timeout>` + strconv.Itoa(options.CheckoutTimeout) + `</timeout><honorRefspec>false</honorRefspec></hudson.plugins.git.extensions.impl.CloneOption><hudson.plugins.git.extensions.impl.SubmoduleOption><disableSubmodules>false</disableSubmodules><recursiveSubmodules>true</recursiveSubmodules><trackingSubmodules>false</trackingSubmodules><reference></reference><parentCredentials>` + strconv.FormatBool(options.ParentCredentials) + `</parentCredentials><timeout>` + strconv.Itoa(options.CheckoutTimeout) + `</timeout><shallow>false</shallow></hudson.plugins.git.extensions.impl.SubmoduleOption></extensions>`
	}
	data := []byte(`<flow-definition><description>` + escape(options.Description) + `</description><keepDependencies>false</keepDependencies><properties/><definition class="org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition"><scm class="hudson.plugins.git.GitSCM"><configVersion>2</configVersion><userRemoteConfigs><hudson.plugins.git.UserRemoteConfig><url>` + escape(options.RepositoryURL) + `</url>` + credentials + `</hudson.plugins.git.UserRemoteConfig></userRemoteConfigs><branches><hudson.plugins.git.BranchSpec><name>` + escape(options.Branch) + `</name></hudson.plugins.git.BranchSpec></branches><doGenerateSubmoduleConfigurations>false</doGenerateSubmoduleConfigurations><submoduleCfg class="empty-list"/>` + extensions + `</scm><scriptPath>` + escape(options.ScriptPath) + `</scriptPath><lightweight>false</lightweight></definition><triggers/><disabled>false</disabled></flow-definition>`)
	if _, err := XMLFields(data); err != nil {
		return nil, err
	}
	return data, nil
}

func validateSCMPipelineOptions(options *SCMPipelineOptions) error {
	options.RepositoryURL = strings.TrimSpace(options.RepositoryURL)
	options.CredentialsID = strings.TrimSpace(options.CredentialsID)
	options.Branch = strings.TrimSpace(options.Branch)
	options.ScriptPath = strings.TrimSpace(options.ScriptPath)
	options.Description = strings.TrimSpace(options.Description)
	if options.Branch == "" {
		options.Branch = "*/main"
	}
	if options.ScriptPath == "" {
		options.ScriptPath = "Jenkinsfile"
	}
	if options.Description == "" {
		options.Description = "Managed SCM Pipeline"
	}
	if options.CheckoutTimeout == 0 {
		options.CheckoutTimeout = 30
	}
	for _, value := range []string{options.RepositoryURL, options.CredentialsID, options.Branch, options.ScriptPath, options.Description} {
		if !utf8.ValidString(value) || strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("SCM Pipeline fields must be single-line UTF-8")
		}
	}
	if options.RepositoryURL == "" || len(options.RepositoryURL) > 4096 {
		return errors.New("SCM repository URL is required and must be at most 4096 bytes")
	}
	if strings.ContainsAny(options.RepositoryURL, "?#") {
		return errors.New("SCM repository URL cannot contain a query or fragment")
	}
	if strings.Contains(options.RepositoryURL, "://") {
		u, err := url.Parse(options.RepositoryURL)
		_, hasPassword := "", false
		if u != nil && u.User != nil {
			_, hasPassword = u.User.Password()
		}
		userinfoAllowed := u != nil && (u.User == nil || (u.Scheme == "ssh" && !hasPassword))
		if err != nil || u.Scheme == "" || u.Host == "" || !userinfoAllowed || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("SCM repository URL is invalid or contains embedded credentials")
		}
	}
	if len(options.CredentialsID) > 512 || len(options.Branch) > 512 || len(options.Description) > 4096 {
		return errors.New("SCM Pipeline field exceeds its size limit")
	}
	if strings.HasPrefix(options.ScriptPath, "/") || strings.ContainsAny(options.ScriptPath, "\\:") || path.Clean(options.ScriptPath) != options.ScriptPath || options.ScriptPath == "." || options.ScriptPath == ".." || strings.HasPrefix(options.ScriptPath, "../") {
		return errors.New("script path must be a normalized repository-relative path using forward slashes")
	}
	if options.CheckoutTimeout < 1 || options.CheckoutTimeout > 240 {
		return errors.New("checkout timeout must be 1..240 minutes")
	}
	return nil
}
