package jenkins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// NodeTools is a local trust decision, not a set of per-request overrides.
type NodeTools struct {
	JenkinsURL string `json:"jenkinsUrl"`
	Java       string `json:"java"`
	JavaSHA256 string `json:"javaSHA256"`
	Jar        string `json:"jar"`
	JarSHA256  string `json:"jarSHA256"`
	Transport  string `json:"transport"`
}

func (t NodeTools) Check(controller string) error {
	target, err := New(Options{BaseURL: t.JenkinsURL})
	if err != nil || (controller != "" && target.BaseURL() != strings.TrimSuffix(controller, "/")+"/") || strings.ContainsAny(t.JenkinsURL, "\\ \t\r\n") {
		return errors.New("official CLI controller mismatch; check the approved tool manifest")
	}
	host := target.baseURL.Hostname()
	if target.baseURL.Scheme != "https" && host != "127.0.0.1" && host != "::1" && host != "localhost" {
		return errors.New("official CLI requires HTTPS or loopback")
	}
	if t.Transport != "webSocket" && t.Transport != "http" {
		return errors.New("expected webSocket or http transport")
	}
	if !pinnedFile(t.Java, t.JavaSHA256) || !pinnedFile(t.Jar, t.JarSHA256) {
		return errors.New("official CLI tool path or SHA-256 mismatch; check jops node tools")
	}
	return nil
}

func pinnedFile(path, hash string) bool {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, "\\\\") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\"\r\n") || len(hash) != 64 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), hash)
}

type nodeOutput struct{ data bytes.Buffer }

func (b *nodeOutput) Write(p []byte) (int, error) {
	if int64(b.data.Len()+len(p)) > DefaultMaxBytes {
		return 0, errors.New("CLI output too large")
	}
	return b.data.Write(p)
}

// No shell, option forwarding, raw stderr, inherited JVM switches or write retries.
func (c *Client) officialCommand(ctx context.Context, t NodeTools, operation, name string, draft []byte) ([]byte, error) {
	if !c.HasCredentials() {
		return nil, errors.New("official CLI requires an authenticated connection")
	}
	if err := t.Check(c.BaseURL()); err != nil {
		return nil, err
	}
	args := []string{"-Dfile.encoding=UTF-8", "-jar", t.Jar, "-s", c.BaseURL(), "-" + t.Transport, operation}
	switch operation {
	case "who-am-i":
	case "install-plugin":
		if !supportedPlugin(name) {
			return nil, errors.New("unsupported Jenkins plugin ID")
		}
		args = append(args, name, "-deploy")
	case "get-node", "create-node":
		if err := validateInboundName(name); err != nil {
			return nil, err
		}
		args = append(args, name)
	default:
		return nil, errors.New("unsupported official CLI operation")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.Java, args...)
	cmd.Dir = filepath.Dir(t.Java)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{"JENKINS_USER_ID=" + c.username, "JENKINS_API_TOKEN=" + c.secret}
	for _, k := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "USERPROFILE"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	var out nodeOutput
	cmd.Stdin = bytes.NewReader(draft)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s interrupted or timed out: %w", operation, ctx.Err())
		}
		return nil, fmt.Errorf("%s failed over %s; check toolchain, connection and permissions", operation, t.Transport)
	}
	return out.data.Bytes(), nil
}

func (c *Client) CheckNodeIdentity(t NodeTools) error {
	data, err := c.officialCommand(context.Background(), t, "who-am-i", "", nil)
	if err != nil {
		return err
	}
	line, _, _ := strings.Cut(string(data), "\n")
	if strings.TrimSuffix(line, "\r") != "Authenticated as: "+c.username {
		return errors.New("identity was not confirmed")
	}
	return nil
}

func (c *Client) ExportNode(t NodeTools, name, path string) (string, error) {
	xml, err := c.officialCommand(context.Background(), t, "get-node", name, nil)
	if err != nil {
		return "", err
	}
	fields, err := XMLFields(xml)
	if err != nil || fields["/slave[1]/name[1]"] != name {
		return "", errors.New("expected node XML for the requested name")
	}
	if err := WriteNew(path, xml); err != nil {
		return "", errors.New("cannot create new private node XML file")
	}
	return SHA(xml), nil
}

// Reconstruct rather than forwarding caller-supplied XML, including on --file.
func InboundDraft(name, root string, file []byte) ([]byte, error) {
	if file == nil {
		return RenderInboundNode(name, root)
	}
	fields, err := XMLFields(file)
	if err != nil {
		return nil, err
	}
	draft, err := RenderInboundNode(name, fields["/slave[1]/remoteFS[1]"])
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(bytes.TrimSpace(bytes.ReplaceAll(file, []byte("\r\n"), []byte("\n"))), bytes.TrimSpace(draft)) {
		return nil, errors.New("only unmodified jops node render drafts for this node are supported")
	}
	return draft, nil
}

func (c *Client) VerifyNode(t NodeTools, name string, draft []byte) (string, error) {
	xml, err := c.officialCommand(context.Background(), t, "get-node", name, nil)
	if err != nil {
		return "", err
	}
	actual, err := XMLFields(xml)
	if err != nil {
		return "", err
	}
	if draft == nil {
		draft, err = RenderInboundNode(name, actual["/slave[1]/remoteFS[1]"])
		if err != nil {
			return "", err
		}
	}
	expected, err := XMLFields(draft)
	if err != nil || len(Diff(expected, actual)) != 0 {
		return "", errors.New("node configuration does not match the inbound draft")
	}
	return SHA(draft), nil
}

func (c *Client) CreateNode(t NodeTools, name string, draft []byte) error {
	safe, err := InboundDraft(name, "", draft)
	if err != nil {
		return err
	}
	if _, err = c.officialCommand(context.Background(), t, "create-node", name, safe); err != nil {
		return fmt.Errorf("%w; reconcile with jops node verify %s before retry", err, name)
	}
	if _, err = c.VerifyNode(t, name, safe); err != nil {
		return fmt.Errorf("creation accepted but readback failed: %w; run jops node verify %s, do not recreate", err, name)
	}
	return nil
}
