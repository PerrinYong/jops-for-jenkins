package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

type profile struct {
	URL       string
	User      string
	TokenFile string
	CAFile    string
	NoProxy   bool
}

var profileName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,62}$")

func configDir() (string, error) {
	root := os.Getenv("JOPS_CONFIG_DIR")
	if root == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(base, "JOps")
	}
	if !filepath.IsAbs(root) {
		return "", errors.New("JOPS_CONFIG_DIR must be absolute")
	}
	return root, nil
}

func profileDir() (string, error) {
	root, err := configDir()
	return filepath.Join(root, "profiles"), err
}

func profilePath(name string) (string, error) {
	if !profileName.MatchString(name) || !filepath.IsLocal(name+".json") {
		return "", errors.New("invalid profile name, use lowercase letters, digits, '-' or '_' starting with a letter")
	}
	dir, err := profileDir()
	return filepath.Join(dir, name+".json"), err
}

func (p profile) validate() error {
	if p.User == "" || strings.ContainsAny(p.User, ":\r\n") || !filepath.IsAbs(p.TokenFile) || (p.CAFile != "" && !filepath.IsAbs(p.CAFile)) {
		return errors.New("profile requires --user and absolute --token-file and optional --ca-file paths")
	}
	if _, err := jenkins.InspectConnectionRoute(p.URL, p.NoProxy); err != nil {
		return errors.New("invalid Jenkins profile URL")
	}
	return nil
}

func runProfile(args []string, stdout, stderr io.Writer) int {
	result, err := manageProfile(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil {
		err = writeJSON(stdout, nil, result)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

func manageProfile(args []string, stderr io.Writer) (map[string]any, error) {
	v := map[string]any{"kind": "jops.profile", "schemaVersion": "v1"}
	if len(args) == 1 && args[0] == "list" {
		dir, err := profileDir()
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		names := []string{}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), ".json")
			if ok && e.Type().IsRegular() && profileName.MatchString(name) {
				names = append(names, name)
			}
		}
		v["profiles"] = names
		return v, nil
	}
	if len(args) == 0 || args[0] != "add" {
		return nil, errors.New("use profile add or profile list")
	}
	fs := flag.NewFlagSet("profile add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var p profile
	fs.StringVar(&p.URL, "url", "", "Jenkins base URL")
	fs.StringVar(&p.User, "user", "", "Jenkins username")
	fs.StringVar(&p.TokenFile, "token-file", "", "absolute path to protected API token file")
	fs.StringVar(&p.CAFile, "ca-file", "", "absolute path to PEM CA bundle")
	fs.BoolVar(&p.NoProxy, "no-proxy", false, "connect directly")
	if err := fs.Parse(args[1:]); err != nil {
		return nil, err
	}
	if fs.NArg() != 1 {
		return nil, errors.New("profile add requires a name after the options")
	}
	path, err := profilePath(fs.Arg(0))
	if err != nil {
		return nil, err
	}
	if err = p.validate(); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	err = json.NewEncoder(f).Encode(p)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(path)
		return nil, err
	}
	v["created"] = fs.Arg(0)
	return v, nil
}

// One controller and its credentials form a unit. Never merge them with ambient credentials.
func (c *connectionFlags) resolveProfile() error {
	var conflict, explicit bool
	if c.flags != nil {
		c.flags.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "profile":
				explicit = true
			case "url", "user", "token-file", "auth-secret-file", "ca-file", "no-proxy":
				conflict = true
			}
		})
	}
	if c.profile == "" && !explicit {
		return nil
	}
	if conflict {
		return errors.New("profile cannot be combined with connection overrides")
	}
	path, err := profilePath(c.profile)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var p profile
	if json.Unmarshal(raw, &p) != nil || p.validate() != nil {
		return errors.New("invalid Jenkins profile")
	}
	c.url, c.username, c.tokenFile, c.caFile, c.noProxy = p.URL, p.User, p.TokenFile, p.CAFile, p.NoProxy
	return nil
}

func runDoctor(args []string, stdout, stderr io.Writer, version string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := bindConnectionFlags(fs)
	offline := fs.Bool("offline", false, "check local installation only")
	expect := fs.String("expect-version", "", "required CLI version")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 || (*offline && fs.NArg() > 0) {
		fmt.Fprintln(stderr, "doctor accepts one job in online mode only")
		return 2
	}
	if *expect != "" && version != *expect {
		fmt.Fprintln(stderr, "JOps version mismatch, reinstall the complete bundle")
		return 2
	}
	v := map[string]any{
		"kind": "jops.doctor", "schemaVersion": "v1",
		"version": version, "platform": runtime.GOOS + "-" + runtime.GOARCH,
		"offline": *offline,
	}
	var client *jenkins.Client
	var err error
	if !*offline {
		client, err = newClient(c)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		v["connection"], err = client.AuthCheck(context.Background(), fs.Arg(0), true)
	}
	v["ok"] = err == nil
	if e := writeJSON(stdout, client, v); e != nil {
		fmt.Fprintln(stderr, e)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, client.Redact(err.Error()))
		return 1
	}
	return 0
}
