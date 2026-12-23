package jenkins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var inboundName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
var driveRoot = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

func validateInboundName(name string) error {
	if !inboundName.MatchString(name) || strings.EqualFold(name, "built-in") || strings.EqualFold(name, "master") {
		return errors.New("use a dedicated node name: 1-128 ASCII letters, digits, _ or -, starting with a letter or digit")
	}
	return nil
}

// RenderInboundNode is a creation template, never a replacement for a get-node export.
// Validate the remote path independent of the OS running jops.
func RenderInboundNode(name, root string) ([]byte, error) {
	if err := validateInboundName(name); err != nil {
		return nil, err
	}
	p := root
	if driveRoot.MatchString(root) {
		p = strings.ReplaceAll(root[2:], `\`, "/")
	}
	if !utf8.ValidString(root) || len(root) > 4096 || !strings.HasPrefix(p, "/") || p == "/" ||
		path.Clean(p) != p || strings.ContainsAny(p, "\\:*?\"<>|$%") ||
		strings.IndexFunc(p, unicode.IsControl) >= 0 || strings.ContainsAny(p, "\ufffe\uffff") {
		return nil, errors.New("use a dedicated, absolute Unix or drive-qualified Windows path without traversal or variables")
	}
	for _, part := range strings.Split(p[1:], "/") {
		if strings.TrimSpace(part) != part || strings.HasSuffix(part, ".") {
			return nil, errors.New("ambiguous path component in remote filesystem root")
		}
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(root)); err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `<slave>
  <name>%[1]s</name>
  <remoteFS>%[2]s</remoteFS>
  <numExecutors>1</numExecutors>
  <mode>EXCLUSIVE</mode>
  <retentionStrategy class="hudson.slaves.RetentionStrategy$Always"/>
  <launcher class="hudson.slaves.JNLPLauncher">
    <workDirSettings>
      <disabled>false</disabled>
      <internalDir>remoting</internalDir>
      <failIfWorkDirIsMissing>true</failIfWorkDirIsMissing>
    </workDirSettings>
    <webSocket>true</webSocket>
  </launcher>
  <label>%[1]s</label>
  <nodeProperties/>
</slave>
`, name, escaped.String()), nil
}
