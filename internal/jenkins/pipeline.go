package jenkins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"unicode/utf8"
)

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
