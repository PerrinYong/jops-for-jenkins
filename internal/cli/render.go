package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/PerrinYong/jenkins-harness/internal/jenkins"
)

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
