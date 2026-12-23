package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

// Preserve the original three launcher forms without exposing a CLI passthrough.
func runLegacyNode(args []string, out, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "who-am-i":
		return runNodeConfig("who-am-i", nil, out, stderr, true)
	case len(args) == 4 && args[0] == "get-node" && args[1] == "--remote-fs":
		return runNodeConfig("verify", args[1:], out, stderr, true)
	case len(args) == 5 && args[0] == "create-node" && args[1] == "--remote-fs" && args[4] == "--apply":
		return runNodeConfig("create", args[1:], out, stderr, true)
	}
	fmt.Fprintln(stderr, "expected official who-am-i, get-node or create-node --apply; try jops help node")
	return 2
}

func readNodeDraft(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open node draft")
	}
	defer f.Close()
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return nil, errors.New("expected a nonempty node render draft up to 64 KiB")
	}
	return data, nil
}

func runNodeConfig(op string, args []string, out, stderr io.Writer, legacy bool) int {
	fs := flag.NewFlagSet("node "+op, flag.ContinueOnError)
	fs.SetOutput(stderr)
	conn := bindIdentityFlags(fs)
	fs.BoolVar(&conn.noProxy, "no-proxy", false, "direct connection (already the default for node XML)")
	var root, file, dest string
	var apply, sensitive bool
	if op == "create" || op == "verify" {
		fs.StringVar(&root, "remote-fs", "", "dedicated absolute workspace root on the node")
		fs.StringVar(&file, "file", "", "reviewed jops node render XML for this node")
	}
	if op == "create" {
		fs.BoolVar(&apply, "apply", false, "create after explicit approval and verify configuration")
	}
	if op == "export" {
		fs.StringVar(&dest, "out", "", "new protected XML file")
		fs.BoolVar(&sensitive, "sensitive-output", false, "acknowledge sensitive output")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	name := fs.Arg(0)
	// Accept the familiar trailing confirmation only after a single name.
	trailing := op == "create" && fs.NArg() == 2 && fs.Arg(1) == "--apply" && !slices.Contains(args, "--")
	badArgs := op != "who-am-i" && fs.NArg() != 1 && !trailing
	fs.Visit(func(f *flag.Flag) {
		if (f.Name == "file" || f.Name == "remote-fs") && f.Value.String() == "" || trailing && f.Name == "apply" {
			badArgs = true
		}
	})
	if badArgs || root != "" && file != "" || op == "create" && root == "" && file == "" || op == "export" && (!sensitive || dest == "") {
		fmt.Fprintf(stderr, "invalid node arguments; see jops help node %s\n", op)
		return 2
	}
	apply = apply || trailing
	var draft []byte
	var err error
	if file != "" {
		draft, err = readNodeDraft(file)
	}
	if err == nil && (root != "" || file != "") {
		draft, err = jenkins.InboundDraft(name, root, draft)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	receipt := map[string]any{"schemaVersion": "v1", "kind": "jenkins.node." + op, "node": name}
	if draft != nil {
		receipt["draftSHA256"] = jenkins.SHA(draft)
	}
	if op == "create" && !apply {
		receipt["status"] = "planned"
		if err = writeJSON(out, nil, receipt); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	client, err := newClient(conn)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if conn.caFile != "" {
		fmt.Fprintln(stderr, "custom API CA cannot be applied to Java; use a separately approved Java trust configuration")
		return 2
	}
	tools, err := loadNodeTools(conn.profile == "" && conn.authSecretFile == "" && conn.tokenFile == "")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	receipt["transport"] = tools.Transport
	switch op {
	case "who-am-i":
		err = client.CheckNodeIdentity(tools)
		receipt = map[string]any{"operation": "who-am-i", "status": "authenticated", "transport": tools.Transport}
	case "create":
		err = client.CreateNode(tools, name, draft)
		receipt["status"] = "verified"
		if legacy {
			receipt["operation"] = "create-node"
			receipt["status"] = "accepted"
		}
	case "verify":
		receipt["draftSHA256"], err = client.VerifyNode(tools, name, draft)
		receipt["status"] = "verified"
		if legacy {
			receipt["operation"] = "get-node"
		}
	case "export":
		receipt["sha256"], err = client.ExportNode(tools, name, dest)
		receipt["status"] = "exported"
	}
	if legacy {
		delete(receipt, "kind")
		delete(receipt, "schemaVersion")
	}
	if err == nil {
		err = writeJSON(out, client, receipt)
	}
	if err != nil {
		fmt.Fprintln(stderr, client.Redact(err.Error()))
		return 1
	}
	return 0
}
