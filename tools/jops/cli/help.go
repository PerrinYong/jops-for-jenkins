package cli

import (
	"fmt"
	"io"
	"strings"
)

func helpTopic(args []string) ([]string, bool) {
	switch args[0] {
	case "help", "--help", "-h":
		return args[1:], true
	}
	if len(args) == 2 || len(args) == 3 {
		switch args[len(args)-1] {
		case "-h", "--help":
			return args[:len(args)-1], true
		}
	}
	return nil, false
}

// The usage lines are also the source of the generated command reference.
// Match a known topic before asking its real flag parser for options.
func showHelp(topic []string, out, stderr io.Writer, version string) int {
	if len(topic) == 0 || topic[0] == "help" || topic[0] == "--help" || topic[0] == "-h" {
		printUsage(out)
		return 0
	}
	if topic[0] == "official" {
		fmt.Fprintln(out, "Compatibility only: who-am-i, create-node, get-node. Use jops help node for new workflows.")
		return 0
	}
	var lines []string
	leaf := false
	for _, line := range strings.Split(usage, "\n") {
		tail, ok := strings.CutPrefix(line, "  jops "+topic[0])
		if !ok || topic[0] == "" || strings.ContainsAny(topic[0], " \t\n") || (tail != "" && tail[0] != ' ') {
			continue
		}
		verb, rest, _ := strings.Cut(strings.TrimSpace(tail), " ")
		single := verb == "" || verb[0] < 'a' || verb[0] > 'z'
		if len(topic) == 1 {
			lines = append(lines, line)
			leaf = single
		} else if len(topic) == 2 && !single {
			for _, v := range strings.Split(verb, "|") {
				if v == topic[1] {
					lines = append(lines, strings.TrimSpace("jops "+topic[0]+" "+v+" "+rest))
					leaf = true
				}
			}
		}
	}
	if len(lines) == 0 {
		fmt.Fprintln(stderr, "Unknown help topic; try jops help.")
		return 2
	}
	fmt.Fprintln(out, "Usage:\n"+strings.Join(lines, "\n"))
	command := strings.Join(topic, " ")
	if example := helpExamples[command]; example != "" {
		fmt.Fprintln(out, example)
	}
	if !leaf {
		fmt.Fprintf(out, "Run jops help %s COMMAND for options.\n", topic[0])
		return 0
	}
	if command == "version" || command == "profile list" {
		return 0
	}
	return dispatch(append(append([]string{}, topic...), "--help"), nil, out, out, version)
}

var helpExamples = map[string]string{
	"plugin install": "Supported IDs: pipeline-rest-api, junit, configuration-as-code, workflow-job, workflow-cps, git, git-client.\nPreview: jops plugin install pipeline-rest-api\nAfter approval of the target, plugin and Update Center dependencies: jops plugin install --apply pipeline-rest-api\nRequires an administrator and pinned node tools. Never restarts. Verify the original operation.",
	"node":           "inspect: runtime status | doctor: scheduling checks | export: private XML | verify: configuration.\ncreate previews one exclusive inbound executor. Only create --apply, export and verify need approved tools.",
	"node create":    "Preview: jops node create --remote-fs /srv/ci/worker-1 worker-1\nAfter approval: jops node create --remote-fs /srv/ci/worker-1 worker-1 --apply\nOnly node render templates are accepted. Creation includes readback, not host installation.",
	"node verify":    "Example: jops node verify worker-1\nChecks the inbound template. Supply --file or --remote-fs to pin the expected root.",
	"node export":    "Example: jops node export --sensitive-output --out worker.xml worker-1\nTreat the new file as sensitive. No XML is printed.",
	"node tools":     "Check local pins: jops node tools\nPrepare jenkins-cli-tools.json in the JOps config directory (JOPS_CONFIG_DIR), or beside the DPAPI connection. Use independently approved hashes. No download, execution or automatic trust.\nExample: jops node tools --profile ci --java-sha256 HASH --jar-sha256 HASH --out jenkins-cli-tools.json",
	"node inspect":   "Example: jops node inspect worker-1",
	"node doctor":    "Example: jops node doctor --all",
	"job search":     "Example: jops job search app",
	"job inspect":    "Example: jops job inspect team/app",
	"run preflight":  "Example: jops run preflight --node worker-1 team/app",
	"run trigger":    "After approval: jops run trigger --apply --out ticket.json team/app",
	"run log":        "Example: jops run log team/app 42",
	"run inspect":    "Example: jops run inspect team/app 42",
	"doctor":         "Example: jops doctor --offline",
}
