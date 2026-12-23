package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func loadNodeTools(allowDPAPI bool) (jenkins.NodeTools, error) {
	var t jenkins.NodeTools
	// The DPAPI launcher binds this non-secret manifest to its connection file.
	if data, ok := os.LookupEnv("JOPS_DPAPI_NODE_TOOLS"); allowDPAPI && ok {
		if json.Unmarshal([]byte(data), &t) != nil {
			return t, errors.New("invalid DPAPI tool manifest")
		}
	} else {
		dir, err := configDir()
		if err != nil {
			return t, err
		}
		if readJSONFile(filepath.Join(dir, "jenkins-cli-tools.json"), &t) != nil {
			return t, errors.New("missing or invalid jenkins-cli-tools.json in the JOps configuration directory; run jops help node tools")
		}
	}
	if t.Transport == "" {
		if allowDPAPI && os.Getenv("JOPS_DPAPI_NODE_TOOLS") != "" {
			return t, errors.New("DPAPI manifest requires an explicit transport")
		}
		t.Transport = "webSocket"
	}
	return t, nil
}

func runNodeTools(args []string, out, stderr io.Writer) int {
	var t jenkins.NodeTools
	fs := flag.NewFlagSet("node tools", flag.ContinueOnError)
	fs.SetOutput(stderr)
	conn := &connectionFlags{flags: fs}
	bindProfile(conn)
	fs.StringVar(&conn.url, "url", os.Getenv("JENKINS_URL"), "approved controller URL if not already configured")
	fs.StringVar(&t.Java, "java", "", "absolute Java executable (default: JAVA_HOME/bin/java)")
	fs.StringVar(&t.Jar, "jar", "", "absolute controller-matched jenkins-cli.jar (default: beside --out)")
	fs.StringVar(&t.JavaSHA256, "java-sha256", "", "approved Java SHA-256")
	fs.StringVar(&t.JarSHA256, "jar-sha256", "", "approved JAR SHA-256")
	fs.StringVar(&t.Transport, "transport", "webSocket", "webSocket or http")
	dest := fs.String("out", "", "prepare a new non-secret manifest; never overwrite")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	preparing := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "profile" && f.Name != "url" {
			preparing = true
		}
	})
	if fs.NArg() != 0 || (preparing && *dest == "") {
		fmt.Fprintln(stderr, "check with node tools [--profile NAME], or supply both pins and --out; see jops help node tools")
		return 2
	}
	if e := conn.resolveProfile(); e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	var err error
	status := "checked"
	if *dest == "" {
		t, err = loadNodeTools(conn.profile == "")
	} else {
		t.JenkinsURL = conn.url
		if t.Java == "" && filepath.IsAbs(os.Getenv("JAVA_HOME")) {
			t.Java = filepath.Join(os.Getenv("JAVA_HOME"), "bin", "java")
			if runtime.GOOS == "windows" {
				t.Java += ".exe"
			}
		}
		if t.Jar == "" {
			t.Jar, err = filepath.Abs(filepath.Join(filepath.Dir(*dest), "jenkins-cli.jar"))
		}
	}
	if err == nil {
		err = t.Check(conn.url)
	}
	if err == nil && *dest != "" {
		data, _ := json.MarshalIndent(t, "", "  ")
		if jenkins.WriteNew(*dest, append(data, '\n')) != nil {
			err = errors.New("cannot create new tool manifest")
		}
		status = "prepared"
	}
	if err == nil {
		err = writeJSON(out, nil, map[string]any{"kind": "jenkins.node.tools", "schemaVersion": "v1", "status": status, "transport": t.Transport})
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
