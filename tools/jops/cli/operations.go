package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func writeJSON(out io.Writer, c *jenkins.Client, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	var clean func(any) any
	clean = func(x any) any {
		switch value := x.(type) {
		case string:
			if c != nil {
				return c.Redact(value)
			}
			return jenkins.Redact(value)
		case []any:
			for i, item := range value {
				value[i] = clean(item)
			}
			return value
		case map[string]any:
			for k, item := range value {
				switch strings.ToLower(k) {
				case "password", "token", "secret", "crumb", "cookie", "authorization", "set-cookie":
					value[k] = "[REDACTED]"
				default:
					value[k] = clean(item)
				}
			}
			return value
		default:
			return x
		}
	}
	return json.NewEncoder(out).Encode(clean(decoded))
}

func runOperation(group string, args []string, stdout, stderr io.Writer) int {
	if group == "node" && len(args) > 0 {
		switch args[0] {
		case "render":
			return runRenderNode(args[1:], stdout, stderr)
		case "tools":
			return runNodeTools(args[1:], stdout, stderr)
		case "create", "verify", "export":
			return runNodeConfig(args[0], args[1:], stdout, stderr, false)
		}
	}
	if group == "job" && len(args) > 0 && (args[0] == "review" || args[0] == "diff") {
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Fprintln(stderr, "job review CONFIG.xml or job diff BEFORE.xml AFTER.xml")
			return 0
		}
		return runLocalXML(args, stdout, stderr)
	}
	if group == "job" && len(args) > 0 && args[0] == "render" {
		return runRender(args[1:], stdout, stderr)
	}
	if group == "job" && len(args) > 0 && args[0] == "render-scm" {
		return runRenderSCM(args[1:], stdout, stderr)
	}
	if len(args) == 0 {
		fmt.Fprintf(stderr, "subcommand required; try jops help %s\n", group)
		return 2
	}
	op := args[0]
	fs := flag.NewFlagSet(group+" "+op, flag.ContinueOnError)
	fs.SetOutput(stderr)
	conn := bindConnectionFlags(fs)
	command := group + " " + op
	var apply, sensitiveOutput, create, follow, changesOnly, full, all bool
	var file, resume, checkpoint, out, snapshot, expectedSHA, progress, match, dir string
	var folder, since, resultFilter, cursor, source string
	var limit, depth int
	var start, budget int64
	var selectors, defaults, params, lists headerFlags
	computeSHA := true
	interval := 2 * time.Second
	wait := fs.Duration("wait", 15*time.Minute, "total operation deadline")
	if command != "run watch" {
		fs.StringVar(&out, "out", "", "create a new output file, required for trigger and export")
	}
	if command == "job apply" || command == "run trigger" || command == "plugin install" {
		fs.BoolVar(&apply, "apply", false, "confirm this exact server mutation after reviewing the target")
	}
	if command == "run find" || command == "run preflight" || command == "run trigger" {
		fs.Var(&params, "param", "non-secret KEY=VALUE, one value per name")
		fs.Var(&lists, "param-list", "non-secret KEY=JSON_ARRAY of strings, one list per name")
	}
	if command == "run find" || command == "run preflight" || command == "run params" {
		fs.IntVar(&limit, "limit", 25, "visible builds per scan (1..100)")
	}
	switch command {
	case "job search":
		fs.StringVar(&folder, "folder", "", "start at this exact folder path")
		fs.IntVar(&depth, "depth", 2, "levels to search including direct children (1..5)")
		fs.IntVar(&limit, "limit", 20, "maximum matches (1..100)")
	case "run params":
		fs.StringVar(&source, "source", "auto", "parameter names/types from auto, config or history")
	case "run find":
		fs.StringVar(&since, "since", "", "inclusive RFC3339 timestamp or lookback such as 24h or 7d")
		fs.StringVar(&resultFilter, "result", "", "SUCCESS, FAILURE, UNSTABLE, ABORTED or NOT_BUILT")
		fs.StringVar(&cursor, "cursor", "", "nextCursor from the previous page of this job")
	case "run trigger", "run watch":
		fs.DurationVar(&interval, "interval", interval, "watch poll interval")
		fs.StringVar(&checkpoint, "checkpoint", "", "new JSONL event checkpoint, flushed after every event")
		fs.StringVar(&progress, "progress", "", "stages: emit stage transitions, requires --follow on trigger")
		if op == "trigger" {
			fs.BoolVar(&follow, "follow", false, "sync ticket then watch changes until completion")
		} else {
			fs.StringVar(&resume, "resume", "", "resume from a JSONL checkpoint")
			fs.StringVar(&file, "file", "", "read a saved build ticket")
			fs.BoolVar(&changesOnly, "changes-only", false, "omit repeated queue and running polls")
		}
	case "job plan":
		fs.StringVar(&file, "file", "", "desired XML file")
		fs.BoolVar(&create, "create", false, "plan a new job")
	case "job apply":
		fs.StringVar(&file, "file", "", "reviewed plan file")
		fs.StringVar(&snapshot, "snapshot", "", "new private recovery XML file for updates")
	case "job export":
		fs.BoolVar(&sensitiveOutput, "sensitive-output", false, "acknowledge sensitive XML, use a private directory")
	case "job verify":
		fs.StringVar(&expectedSHA, "expected-sha", "", "expected configuration SHA-256")
	case "jcasc check":
		fs.StringVar(&file, "file", "", "JCasC YAML file")
	case "run log", "run diagnose":
		fs.Int64Var(&budget, "max-bytes", 64<<10, "maximum log bytes")
		if op == "log" {
			fs.Int64Var(&start, "start", 0, "progressive log server byte offset")
		}
	case "run preflight", "job inspect":
		fs.Var(&defaults, "show-default", "explicitly include this non-secret string parameter default")
		if op == "preflight" {
			fs.Var(&selectors, "node", "node name or exact label, repeatable")
		}
	case "node inspect", "node doctor":
		fs.BoolVar(&all, "all", false, "all visible nodes")
	case "run report", "artifact fetch":
		fs.StringVar(&expectedSHA, "expected-sha", "", "expected SHA-256 for a single matched download")
		fs.Int64Var(&budget, "max-bytes", 512<<20, "total download budget")
		fs.StringVar(&match, "match", "", "download artifacts matching a basename or slash-separated path glob")
		fs.StringVar(&dir, "dir", "", "new output directory (default: new temporary directory)")
		fs.BoolVar(&computeSHA, "sha256", true, "SHA-256 always computed on download")
		if op == "report" {
			fs.BoolVar(&full, "full", false, "include all build and artifact metadata")
		}
	case "plugin install", "auth check", "connection test", "run inspect", "node list", "plugin inventory", "queue list", "jcasc schema":
	default:
		fmt.Fprintf(stderr, "unknown operation; try jops help %s\n", group)
		return 2
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *wait <= 0 || interval <= 0 {
		fmt.Fprintln(stderr, "wait and interval must be positive")
		return 2
	}
	if !computeSHA {
		fmt.Fprintln(stderr, "download SHA-256 cannot be disabled")
		return 2
	}
	if progress != "" && (progress != "stages" || op == "trigger" && !follow) {
		fmt.Fprintln(stderr, "use --progress stages with run watch or run trigger --follow")
		return 2
	}
	used := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { used[f.Name] = true })
	for _, key := range []string{"expected-sha", "cursor", "since", "result", "match", "checkpoint", "file", "out", "resume", "progress", "dir", "folder", "snapshot"} {
		if used[key] && strings.TrimSpace(fs.Lookup(key).Value.String()) == "" {
			fmt.Fprintf(stderr, "--%s cannot be empty\n", key)
			return 2
		}
	}
	if command == "run trigger" && !follow && (used["interval"] || used["checkpoint"] || used["progress"]) {
		fmt.Fprintln(stderr, "--interval, --checkpoint and --progress require --follow")
		return 2
	}
	if command == "run report" && match == "" && (used["max-bytes"] || used["sha256"] || used["dir"] || used["expected-sha"]) {
		fmt.Fprintln(stderr, "download options require --match")
		return 2
	}
	if command == "run params" && source == "config" && used["limit"] {
		fmt.Fprintln(stderr, "--limit only applies to history or auto")
		return 2
	}
	values, err := runParameters(params, lists)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	c, err := newClient(conn)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *wait)
	defer cancel()
	var result any
	var resultFile *os.File
	if out != "" {
		resultFile, err = os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			fmt.Fprintln(stderr, "cannot reserve output file; no Jenkins mutation attempted")
			return 2
		}
		defer resultFile.Close()
	}
	code := 0
	require := func(n int) error {
		if fs.NArg() != n {
			return fmt.Errorf("expected %d positional arguments (options must precede arguments)", n)
		}
		return nil
	}
	var journal *os.File
	var triggered *jenkins.Ticket
	switch command {
	case "job search":
		if fs.NArg() > 1 || (fs.NArg() == 0 && folder == "") {
			fmt.Fprintln(stderr, "provide a name fragment or --folder")
			return 2
		}
		var data *jenkins.SearchResult
		if data, err = c.SearchJobs(ctx, folder, fs.Arg(0), depth, limit); err == nil {
			result = data
		}
	case "run params":
		if err = require(1); err == nil {
			var data *jenkins.ParameterReport
			if data, err = c.Parameters(ctx, fs.Arg(0), source, limit); err == nil {
				result = data
			}
		}
	case "auth check", "connection test":
		if fs.NArg() > 1 || command == "connection test" && fs.NArg() != 0 {
			err = errors.New("auth check accepts one optional job; connection test accepts none")
			break
		}
		var check map[string]any
		check, err = c.AuthCheck(ctx, fs.Arg(0), group == "connection")
		if group == "connection" {
			route, e := jenkins.InspectConnectionRoute(conn.url, conn.noProxy)
			if e == nil {
				check["route"] = route
			}
		}
		result = check
	case "run report", "artifact fetch":
		number, e := readNumber(fs, group == "run")
		if e != nil {
			fmt.Fprintln(stderr, e)
			return 2
		}
		if match == "" && group == "artifact" {
			fmt.Fprintln(stderr, "use --match to select archived files")
			return 2
		}
		var build *jenkins.Build
		var data map[string]any
		if group == "run" {
			data, build, err = c.Report(ctx, fs.Arg(0), number, full)
		} else {
			build, err = c.Build(ctx, fs.Arg(0), number)
			data = map[string]any{"kind": "jenkins.artifact.fetch", "schemaVersion": "v1", "job": fs.Arg(0), "number": number}
		}
		if err != nil {
			break
		}
		if match != "" {
			if dir == "" {
				var private string
				private, err = os.MkdirTemp("", "jops-archive-*")
				if err != nil {
					break
				}
				dir = filepath.Join(private, "files")
			}
			files, e := c.Fetch(ctx, build, match, dir, expectedSHA, budget)
			if e != nil {
				err = e
				if len(files) > 0 {
					data["downloads"] = files
					data["partial"] = true
					result = data
				}
				break
			}
			data["downloads"] = files
		}
		result = data
	case "node doctor":
		if all {
			err = require(0)
		} else {
			err = require(1)
			selectors = append(selectors, fs.Arg(0))
		}
		if err != nil {
			break
		}
		result, err = c.DiagnoseNodes(ctx, selectors)
	case "run find", "run preflight":
		if err = require(1); err != nil {
			break
		}
		if op == "preflight" {
			result, err = c.Preflight(ctx, fs.Arg(0), values, limit, selectors, defaults)
			break
		}
		var lookup *jenkins.RunLookup
		if lookup, err = c.FindPage(ctx, fs.Arg(0), values, jenkins.HistoryPage{Limit: limit, Since: since, Result: resultFilter, Cursor: cursor}); err == nil {
			result = lookup
		}
	case "run trigger":
		if err = require(1); err != nil {
			break
		}
		if !apply {
			err = errors.New("trigger requires --apply after confirming job side effects")
			break
		}
		if resultFile == nil {
			err = errors.New("trigger requires --out ticket.json so the queue ID can be recovered after interruption")
			break
		}
		if checkpoint != "" {
			// Reserve both files before the first POST.
			journal, err = openJournal(checkpoint)
			if err != nil {
				break
			}
			defer journal.Close()
		}
		triggered, err = c.Trigger(ctx, fs.Arg(0), values)
		if err != nil {
			break
		}
		if err = writeJSON(resultFile, c, triggered); err == nil {
			err = resultFile.Sync()
		}
		if err != nil {
			_ = writeJSON(stdout, c, triggered)
			err = fmt.Errorf("build accepted, queueId %d; ticket persistence failed, do not retrigger: %w", triggered.QueueID, err)
			break
		}
		if !follow {
			return 0
		}
		fallthrough
	case "run watch":
		var ticket jenkins.Ticket
		if triggered != nil {
			ticket = *triggered
		} else if resume != "" {
			if file != "" {
				err = errors.New("--file and --resume are mutually exclusive")
			} else if err = require(0); err == nil {
				ticket, err = loadCheckpoint(resume)
			}
		} else if file != "" {
			if err = require(0); err == nil {
				err = readJSONFile(file, &ticket)
			}
		} else {
			if err = require(2); err == nil {
				var n int
				n, err = strconv.Atoi(fs.Arg(1))
				ticket = jenkins.Ticket{SchemaVersion: "v1", Kind: "jenkins.run", Controller: c.BaseURL(), Job: fs.Arg(0), Build: n}
			}
		}
		if err != nil {
			break
		}
		if triggered == nil && checkpoint != "" {
			journal, err = openJournal(checkpoint)
			if err != nil {
				break
			}
			defer journal.Close()
		}
		var lastState string
		var tracker jenkins.Tracker
		var lastSource string
		var b *jenkins.Build
		b, err = c.Watch(ctx, &ticket, interval, func(event any) error {
			fields := event.(map[string]any)
			state := fields["state"].(string)
			changed := false
			if progress != "" && (state == "running" || state == "completed") {
				p := tracker.Poll(ctx, c, ticket.Job, fields["build"].(*jenkins.Build))
				changed = len(p.Stages) > 0 || p.Source != lastSource || len(p.Revisions) > 0 || len(p.Nodes) > 0 || p.Truncated
				if changed {
					fields["progress"] = p
				}
				lastSource = p.Source
			}
			if journal != nil {
				if e := writeJSON(journal, c, event); e != nil {
					return e
				}
				if e := journal.Sync(); e != nil {
					return e
				}
			}
			if follow || changesOnly || progress != "" {
				// Queue.why can include a countdown that changes on every poll.
				// The first reason is useful, later samples stay in the journal.
				if (state == "running" || state == "queue") && state == lastState && !changed {
					return nil
				}
				lastState = state
				if build, ok := fields["build"].(*jenkins.Build); ok {
					// The durable journal above retains the full event.
					fields["summary"] = build.Summary()
					delete(fields, "build")
				}
			}
			return writeJSON(stdout, c, event)
		})
		if err == nil && b.Result != nil && *b.Result != "SUCCESS" {
			code = 3
		}
		if err == nil {
			return code
		}
	case "run inspect", "run diagnose", "run log":
		n, e := readNumber(fs, op == "diagnose" || op == "inspect")
		if e != nil {
			fmt.Fprintln(stderr, e)
			return 2
		}
		switch op {
		case "inspect":
			var b *jenkins.Build
			b, err = c.InspectBuild(ctx, fs.Arg(0), n)
			if err == nil {
				result = map[string]any{"schemaVersion": "v1", "kind": "jenkins.build", "job": fs.Arg(0), "build": b}
			}
		case "diagnose":
			result, err = c.Diagnose(ctx, fs.Arg(0), n, budget)
		case "log":
			result, err = c.Log(ctx, fs.Arg(0), n, start, budget)
		}
	case "job plan":
		if err = require(1); err != nil {
			break
		}
		if file == "" {
			err = errors.New("--file desired.xml is required")
			break
		}
		result, err = c.PlanConfig(ctx, fs.Arg(0), file, create)
	case "job apply":
		if err = require(0); err != nil {
			break
		}
		if !apply {
			err = errors.New("configuration write requires --apply after reviewing the plan")
			break
		}
		var p jenkins.Plan
		if err = readJSONFile(file, &p); err == nil {
			result, err = c.ApplyConfig(ctx, p, snapshot)
		}
	case "job inspect":
		if err = require(1); err != nil {
			break
		}
		var config *jenkins.JobConfig
		config, err = c.InspectJob(ctx, fs.Arg(0), defaults)
		if err == nil {
			result = config
		}
	case "job export":
		if err = require(1); err != nil {
			break
		}
		if resultFile == nil || !sensitiveOutput {
			err = errors.New("raw XML export requires --out and --sensitive-output; protect the parent directory ACL")
			break
		}
		var data []byte
		data, err = c.Config(ctx, fs.Arg(0))
		if err != nil {
			break
		}
		_, err = resultFile.Write(data)
		if err == nil {
			err = resultFile.Sync()
		}
		if err == nil {
			return 0
		}
	case "job verify":
		if err = require(1); err != nil {
			break
		}
		if expectedSHA == "" {
			err = errors.New("--expected-sha is required")
			break
		}
		var data []byte
		data, err = c.Config(ctx, fs.Arg(0))
		if err == nil {
			actual := jenkins.SHA(data)
			status := "verified"
			if actual != expectedSHA {
				status = "drift"
				err = errors.New("configuration digest differs from expected revision")
			}
			result = map[string]any{"schemaVersion": "v1", "kind": "jenkins.config.verification", "status": status, "actualSha": actual}
		}
	case "node list", "node inspect", "plugin inventory", "queue list":
		endpoint := ""
		switch group + " " + op {
		case "node list":
			err = require(0)
			endpoint = "computer/api/json?tree=computer[displayName,offline,temporarilyOffline,numExecutors,assignedLabels[name]]"
		case "node inspect":
			if all {
				if err = require(0); err != nil {
					break
				}
				endpoint = "computer/api/json?tree=computer[displayName,offline,temporarilyOffline,numExecutors,offlineCauseReason,assignedLabels[name],executors[idle,currentExecutable[number,url]]]"
				break
			}
			err = require(1)
			endpoint = "computer/" + url.PathEscape(fs.Arg(0)) + "/api/json?tree=displayName,offline,temporarilyOffline,numExecutors,offlineCauseReason,assignedLabels[name],executors[idle,currentExecutable[number,url]]"
		case "plugin inventory":
			err = require(0)
			endpoint = "pluginManager/api/json?tree=plugins[shortName,version,active,enabled,dependencies[shortName,version,optional]]"
		case "queue list":
			err = require(0)
			endpoint = "queue/api/json?tree=items[id,why,blocked,buildable,stuck,inQueueSince,task[name,url]]"
		}
		if err != nil {
			break
		}
		var data any
		_, err = c.GetJSONContext(ctx, endpoint, &data)
		if err == nil {
			result = map[string]any{"schemaVersion": "v1", "kind": "jenkins." + group + "." + op, "data": data}
		}
	case "plugin install":
		if err = require(1); err != nil {
			break
		}
		var receipt *jenkins.InstallReceipt
		receipt, err = c.InstallPlugin(ctx, fs.Arg(0), apply, func() (jenkins.NodeTools, error) {
			if conn.caFile != "" {
				return jenkins.NodeTools{}, errors.New("custom API CA cannot be applied to Java; ask the controller administrator")
			}
			return loadNodeTools(conn.profile == "" && conn.authSecretFile == "" && conn.tokenFile == "")
		})
		if receipt != nil {
			result = receipt
		}
	case "jcasc schema":
		if err = require(0); err != nil {
			break
		}
		var data any
		var res *jenkins.Response
		res, err = c.GetJSONContext(ctx, "configuration-as-code/schema", &data)
		result = data
		if err != nil {
			result = c.JCasCFailure(ctx, res, err)
		}
	case "jcasc check":
		if err = require(0); err != nil {
			break
		}
		if file == "" {
			err = errors.New("--file casc.yaml is required")
			break
		}
		var data []byte
		data, err = os.ReadFile(file)
		if err != nil {
			break
		}
		// check validates YAML against the running plugin set without reload.
		var res *jenkins.Response
		res, err = c.Do(jenkins.Request{Context: ctx, Method: http.MethodPost, Endpoint: "configuration-as-code/check", Header: http.Header{"Content-Type": {"application/yaml"}}, Body: data})
		if err != nil {
			result = c.JCasCFailure(ctx, res, err)
			break
		}
		if res.StatusCode != 200 {
			err = jenkins.NewHTTPError(res)
			if res.StatusCode != 400 {
				result = c.JCasCFailure(ctx, res, err)
			} else {
				var diagnostic any
				if json.Unmarshal(res.Body, &diagnostic) == nil {
					result = map[string]any{"schemaVersion": "v1", "kind": "jenkins.jcasc.check", "status": "invalid", "diagnostics": diagnostic}
				}
			}
			break
		}
		var diagnostics any
		if err = json.Unmarshal(res.Body, &diagnostics); err == nil {
			result = map[string]any{"schemaVersion": "v1", "kind": "jenkins.jcasc.check", "status": "checked", "diagnostics": diagnostics}
		}
	default:
		err = errors.New("unknown operation")
		code = 2
	}
	if result != nil {
		if out != "" {
			err = errors.Join(err, writeJSON(resultFile, c, result), resultFile.Sync())
		} else if e := writeJSON(stdout, c, result); e != nil {
			err = errors.Join(err, e)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, c.Redact(err.Error()))
		if code == 0 {
			code = 1
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			code = 4
		}
	}
	return code
}

func readNumber(fs *flag.FlagSet, latest bool) (int, error) {
	if latest && fs.NArg() == 1 {
		return 0, nil
	}
	n, e := strconv.Atoi(fs.Arg(1))
	if fs.NArg() != 2 || e != nil || n < 1 {
		return 0, errors.New("expected job and positive build number (options precede arguments)")
	}
	return n, nil
}

func runParameters(params, lists []string) (url.Values, error) {
	values := url.Values{}
	for i, items := range [][]string{params, lists} {
		for _, p := range items {
			k, v, ok := strings.Cut(p, "=")
			if !ok || k == "" || strings.TrimSpace(k) != k || values.Has(k) {
				return nil, errors.New("use one KEY=VALUE or KEY=JSON_ARRAY per unique parameter name")
			}
			if i == 0 {
				values.Set(k, v)
				continue
			}
			var entries []*string
			if json.Unmarshal([]byte(v), &entries) != nil || len(entries) == 0 {
				return nil, errors.New("--param-list requires a nonempty JSON array of strings")
			}
			for _, item := range entries {
				if item == nil {
					return nil, errors.New("--param-list does not accept null")
				}
				values.Add(k, *item)
			}
		}
	}
	return values, nil
}

func openJournal(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
}

func loadCheckpoint(path string) (jenkins.Ticket, error) {
	var ticket jenkins.Ticket
	f, err := os.Open(path)
	if err != nil {
		return ticket, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 1<<20)
	for s.Scan() {
		var event struct {
			Ticket jenkins.Ticket `json:"ticket"`
		}
		if err := json.Unmarshal(s.Bytes(), &event); err != nil {
			continue
		}
		if event.Ticket.Kind == "jenkins.run" {
			ticket = event.Ticket
		}
	}
	if err := s.Err(); err != nil {
		return ticket, err
	}
	if ticket.Kind == "" {
		return ticket, errors.New("checkpoint contains no durable ticket")
	}
	return ticket, nil
}

func readJSONFile(path string, v any) error {
	if path == "" {
		return errors.New("--file is required")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 8<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

func runLocalXML(args []string, stdout, stderr io.Writer) int {
	var result map[string]any
	var err error
	switch {
	case len(args) == 2 && args[0] == "review":
		result, err = jenkins.ReviewFile(args[1])
	case len(args) == 3 && args[0] == "diff":
		result, err = jenkins.FileDiff(args[1], args[2])
	default:
		fmt.Fprintln(stderr, "use job review CONFIG.xml or job diff BEFORE.xml AFTER.xml")
		return 2
	}
	if err == nil {
		err = writeJSON(stdout, nil, result)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
