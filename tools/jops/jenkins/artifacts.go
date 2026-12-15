package jenkins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Download struct {
	Path   string `json:"path"`
	URL    string `json:"url"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Fetch selects only the current build's archive. Never trust a returned host
// or Content-Disposition. A new directory belongs to exactly one invocation.
func (c *Client) Fetch(ctx context.Context, b *Build, pattern, dir, expected string, budget int64) ([]Download, error) {
	if pattern == "" || dir == "" || budget <= 0 || budget > 1<<40 {
		return nil, errors.New("require --match, a new --dir and a positive download budget up to 1 TiB")
	}
	if expected != "" && len(expected) != 64 {
		return nil, errors.New("expected SHA-256 must have 64 hex digits")
	}
	if _, e := hex.DecodeString(expected); e != nil {
		return nil, errors.New("invalid SHA-256")
	}
	files := []Download{}
	used := map[string]bool{}
	for _, a := range b.Artifacts {
		name := path.Base(a.RelativePath)
		target := name
		if strings.Contains(pattern, "/") {
			target = a.RelativePath
		}
		ok, e := path.Match(pattern, target)
		if e != nil {
			return nil, e
		}
		if !ok {
			continue
		}
		key := strings.ToLower(name)
		if a.URL == "" || used[key] || !filepath.IsLocal(name) || strings.ContainsAny(a.RelativePath, "\\:\x00\r\n") || strings.HasPrefix(a.RelativePath, "/") || path.Clean(a.RelativePath) != a.RelativePath || name == "." || name == ".." || strings.TrimRight(name, ". ") != name {
			return nil, errors.New("unsafe or duplicate artifact path")
		}
		if _, e = c.RelativeLocation(a.URL); e != nil {
			return nil, e
		}
		used[key] = true
		files = append(files, Download{Path: a.RelativePath, URL: a.URL, File: filepath.Join(dir, name)})
	}
	if len(files) == 0 {
		return nil, errors.New("no matching archived artifacts")
	}
	if expected != "" && len(files) != 1 {
		return nil, errors.New("--expected-sha requires exactly one match")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, fmt.Errorf("create fresh artifact directory: %w", err)
	}
	for i := range files {
		if err := c.download(ctx, &files[i], budget, expected); err != nil {
			return files[:i], err
		}
		budget -= files[i].Size
	}
	return files, nil
}

func (c *Client) download(ctx context.Context, d *Download, budget int64, expected string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", d.URL, nil)
	if err != nil {
		return errors.New("invalid archive request")
	}
	if c.HasCredentials() {
		req.SetBasicAuth(c.username, c.secret)
	}
	req.Header.Set("Accept-Encoding", "identity")
	res, err := c.http.Do(req)
	if err != nil {
		return errors.New("archive transport failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("archive returned HTTP %d", res.StatusCode)
	}
	content, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if content == "text/html" && !strings.HasSuffix(strings.ToLower(d.Path), ".html") {
		return errors.New("unexpected HTML instead of artifact")
	}
	if res.ContentLength > budget {
		return errors.New("archive exceeds download budget")
	}
	f, err := os.OpenFile(d.File, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	valid := false
	defer func() {
		if !valid {
			_ = os.Remove(d.File)
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, budget+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || n > budget || (res.ContentLength >= 0 && n != res.ContentLength) {
		return errors.New("incomplete download or byte limit exceeded")
	}
	d.Size = n
	d.SHA256 = hex.EncodeToString(h.Sum(nil))
	if expected != "" && !strings.EqualFold(d.SHA256, expected) {
		return errors.New("artifact SHA-256 mismatch")
	}
	valid = true
	return nil
}
