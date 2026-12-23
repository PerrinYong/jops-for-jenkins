package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

// Only render new inbound nodes; never read a controller or launch the official CLI.
func runRenderNode(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("node render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("remote-fs", "", "dedicated absolute workspace root on the agent host")
	output := fs.String("out", "", "new inbound node XML; never overwrite")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || *output == "" || *root == "" {
		fmt.Fprintln(stderr, "node render requires --remote-fs ABSOLUTE_PATH --out NEW.xml NAME")
		return 2
	}
	data, err := jenkins.RenderInboundNode(fs.Arg(0), *root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := jenkins.WriteNew(*output, data); err != nil {
		fmt.Fprintln(stderr, "cannot create new node XML file")
		return 1
	}
	if err := writeJSON(stdout, nil, map[string]any{
		"schemaVersion": "v1", "kind": "jenkins.node.render", "status": "rendered", "sha256": jenkins.SHA(data),
	}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// Rendering is entirely local and must not require a Jenkins connection.
func runRender(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("job render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	input := fs.String("file", "", "UTF-8 Jenkinsfile to wrap as a sandboxed inline Pipeline")
	output := fs.String("out", "", "new config.xml file; protect it like the source Jenkinsfile")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || *input == "" || *output == "" {
		fmt.Fprintln(stderr, "job render requires --file Jenkinsfile --out new-pipeline.xml and no positional arguments")
		return 2
	}
	f, err := os.Open(*input)
	if err != nil {
		fmt.Fprintln(stderr, "cannot open Jenkinsfile")
		return 1
	}
	defer f.Close()
	script, err := io.ReadAll(io.LimitReader(f, jenkins.DefaultMaxBytes+1))
	if err != nil {
		fmt.Fprintln(stderr, "cannot read Jenkinsfile")
		return 1
	}
	data, err := jenkins.RenderPipeline(script)
	if err == nil {
		err = jenkins.WriteNew(*output, data)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeJSON(stdout, nil, map[string]any{"schemaVersion": "v1", "kind": "jenkins.pipeline.render", "status": "rendered", "sha256": jenkins.SHA(data), "requiredPlugins": []string{"workflow-job", "workflow-cps"}}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func runRenderSCM(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("job render-scm", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repositoryURL := fs.String("scm-url", "", "Git repository URL without embedded credentials")
	credentialsID := fs.String("credentials-id", "", "existing Jenkins credential ID used by GitSCM")
	branch := fs.String("branch", "*/main", "GitSCM branch specifier")
	scriptPath := fs.String("script-path", "Jenkinsfile", "repository-relative Jenkinsfile path")
	description := fs.String("description", "Managed SCM Pipeline", "single-line Job description")
	recursiveSubmodules := fs.Bool("recursive-submodules", false, "enable recursive Git submodule checkout")
	parentCredentials := fs.Bool("parent-credentials", true, "reuse parent repository credentials for submodules")
	checkoutTimeout := fs.Int("checkout-timeout", 30, "Git checkout/submodule timeout in minutes")
	output := fs.String("out", "", "new config.xml file; never overwrite")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || *repositoryURL == "" || *output == "" {
		fmt.Fprintln(stderr, "job render-scm requires --scm-url URL --out new-pipeline.xml and no positional arguments")
		return 2
	}
	data, err := jenkins.RenderSCMPipeline(jenkins.SCMPipelineOptions{
		RepositoryURL:       *repositoryURL,
		CredentialsID:       *credentialsID,
		Branch:              *branch,
		ScriptPath:          *scriptPath,
		Description:         *description,
		RecursiveSubmodules: *recursiveSubmodules,
		ParentCredentials:   *parentCredentials,
		CheckoutTimeout:     *checkoutTimeout,
	})
	if err == nil {
		err = jenkins.WriteNew(*output, data)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeJSON(stdout, nil, map[string]any{
		"schemaVersion": "v1",
		"kind":          "jenkins.pipeline.scm.render",
		"status":        "rendered",
		"sha256":        jenkins.SHA(data),
		"requiredPlugins": []string{
			"workflow-job", "workflow-cps", "git", "git-client",
		},
	}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
