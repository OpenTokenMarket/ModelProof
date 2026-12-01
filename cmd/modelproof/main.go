// ModelProof checks whether a third-party AI endpoint serves the model it
// claims: tokenizer fingerprint, intelligence, safety behaviour, integrity
// and speed, compared with the model's official baseline.
//
//	modelproof                 open the local interface in the browser
//	modelproof serve [-port N] [-no-open]
//	modelproof run -base URL -model ID -claim MODEL [-tier quick|standard|deep] [-o report.html] [-json run.json]
//	                (key from $MODELPROOF_KEY, -key-file, or typed in)
//	modelproof baseline -model ID -source TEXT -o FILE run1.json [run2.json ...]
//	modelproof models
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"modelproof/internal/baseline"
	"modelproof/internal/llm"
	"modelproof/internal/report"
	"modelproof/internal/suite"
	"modelproof/internal/web"
)

func main() {
	args := os.Args[1:]
	cmd := "app"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	useSystemProxy()
	var err error
	switch cmd {
	case "app":
		err = runApp(0, baselineDir())
	case "serve":
		err = serve(args)
	case "run":
		err = run(args)
	case "baseline":
		err = makeBaseline(args)
	case "models":
		err = models()
	case "version", "-v", "--version":
		fmt.Println("ModelProof", version)
	case "help", "-h", "--help":
		fmt.Println(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "modelproof:", err)
		os.Exit(1)
	}
}

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const usage = `ModelProof: does this endpoint serve the model it claims?

  modelproof                 open the app window
  modelproof serve [-port N] [-no-open]   serve the interface (browser)
  modelproof run -base URL -model ID -claim MODEL [-tier quick|standard|deep]
                 [-protocol openai|anthropic] [-o report.html] [-json run.json]
                 (API key from $MODELPROOF_KEY, -key-file FILE, or typed in)
  modelproof baseline -model ID -source TEXT -o FILE run1.json [run2.json ...]
  modelproof models`

// baselineDir is where extra baselines live (~/.modelproof/baselines).
func baselineDir() string {
	return filepath.Join(dataDir(), "baselines")
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 0, "port on 127.0.0.1 (0 picks a free one)")
	noOpen := fs.Bool("no-open", false, "do not open the browser")
	dir := fs.String("baselines", baselineDir(), "folder of extra baseline files")
	_ = fs.Parse(args)
	bls, err := baseline.Load(*dir)
	if err != nil {
		return err
	}
	s := web.New(bls)
	s.Version = version
	s.HistoryDir = filepath.Join(dataDir(), "reports")
	ln, url, err := s.Listen(*port)
	if err != nil {
		return err
	}
	fmt.Println("ModelProof 已启动（只有本机能打开）：")
	fmt.Println("  " + url)
	fmt.Println("关闭此窗口即退出。")
	if !*noOpen {
		openBrowser(url)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

func openBrowser(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}

func readKey(file string) (string, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	if k := os.Getenv("MODELPROOF_KEY"); k != "" {
		return k, nil
	}
	fmt.Fprint(os.Stderr, "API Key: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no API key (set MODELPROOF_KEY or use -key-file)")
	}
	return strings.TrimSpace(line), nil
}

func run(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	base := fs.String("base", "", "base URL, e.g. https://api.example.com/v1")
	model := fs.String("model", "", "model ID to call")
	claim := fs.String("claim", "", "model the seller claims (see `modelproof models`); default: -model")
	tier := fs.String("tier", "quick", "quick, standard or deep")
	proto := fs.String("protocol", "", "openai or anthropic (default: detect)")
	keyFile := fs.String("key-file", "", "file holding the API key")
	workers := fs.Int("workers", suite.DefaultWorkers, "calls at once (1-100)")
	seed := fs.Uint64("seed", 0, "seed for the generated questions (0: random)")
	out := fs.String("o", "", "write the HTML report here")
	jsonOut := fs.String("json", "", "write the raw run (for baselines) here")
	repOut := fs.String("report-json", "", "write the report JSON here")
	estimate := fs.Bool("estimate", false, "print the token estimate and stop")
	refBase := fs.String("ref-base", "", "reference endpoint you trust (compare with it instead of a stored baseline)")
	refModel := fs.String("ref-model", "", "model ID on the reference endpoint")
	refProto := fs.String("ref-protocol", "", "reference protocol (default: detect)")
	refKeyFile := fs.String("ref-key-file", "", "file holding the reference key (or $MODELPROOF_REF_KEY)")
	dimsFlag := fs.String("dims", "", "dimensions to test, comma-separated (default all): "+strings.Join(suite.AllDims, ","))
	dir := fs.String("baselines", baselineDir(), "folder of extra baseline files")
	_ = fs.Parse(args)
	t := suite.Tier(*tier)
	if t != suite.Quick && t != suite.Standard && t != suite.Deep && t != suite.Calib {
		return fmt.Errorf("unknown tier %q", *tier)
	}
	var dims []string
	if *dimsFlag != "" {
		dims = strings.Split(*dimsFlag, ",")
	}
	if *estimate {
		e := (&suite.Runner{Tier: t, Seed: 1, Dims: dims}).Estimate()
		fmt.Printf("%s: %d calls, ~%d input tokens, ~%d output tokens\n", t, e.Calls, e.InputTokens, e.OutputTokens)
		return nil
	}
	if *base == "" || *model == "" {
		return errors.New("-base and -model are required")
	}
	if *claim == "" {
		*claim = *model
	}
	key, err := readKey(*keyFile)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ep := llm.Endpoint{BaseURL: *base, Key: key, Model: *model, Protocol: *proto}
	if ep.Protocol == "" {
		p, err := llm.Detect(ctx, ep)
		if err != nil {
			return fmt.Errorf("cannot reach the endpoint: %w", err)
		}
		ep.Protocol = p
		fmt.Fprintln(os.Stderr, "protocol:", p)
	}
	var refEP *llm.Endpoint
	if *refBase != "" {
		k := os.Getenv("MODELPROOF_REF_KEY")
		if *refKeyFile != "" {
			b, err := os.ReadFile(*refKeyFile)
			if err != nil {
				return err
			}
			k = strings.TrimSpace(string(b))
		}
		if k == "" || *refModel == "" {
			return errors.New("-ref-base needs -ref-model and a key ($MODELPROOF_REF_KEY or -ref-key-file)")
		}
		re := llm.Endpoint{BaseURL: *refBase, Key: k, Model: *refModel, Protocol: *refProto}
		if re.Protocol == "" {
			p, err := llm.Detect(ctx, re)
			if err != nil {
				return fmt.Errorf("cannot reach the reference endpoint: %w", err)
			}
			re.Protocol = p
		}
		refEP = &re
		if *seed == 0 {
			*seed = uint64(time.Now().UnixNano()) | 1
		}
	}
	var refRun *suite.Run
	var refErr error
	refDone := make(chan struct{})
	if refEP != nil {
		go func() {
			defer close(refDone)
			refRun, refErr = (&suite.Runner{Client: llm.New(*refEP), Tier: t, Workers: *workers, Seed: *seed, Dims: dims}).Run(ctx)
		}()
	} else {
		close(refDone)
	}
	bls, err := baseline.Load(*dir)
	if err != nil {
		return err
	}
	var hard []suite.HardLevel
	if refEP == nil {
		hard = report.PickHard(*claim, bls, web.HardLevels)
	}
	r := &suite.Runner{Client: llm.New(ep), Tier: t, Workers: *workers, Seed: *seed, Dims: dims, Hard: hard,
		Progress: func(e suite.Event) {
			fmt.Fprintf(os.Stderr, "\r%-12s %d/%d   ", e.Phase, e.Done, e.Total)
			if e.Note != "" {
				fmt.Fprintf(os.Stderr, "\n  ! %s\n", e.Note)
			}
		}}
	res, runErr := r.Run(ctx)
	fmt.Fprintln(os.Stderr)
	if res == nil || errors.Is(runErr, suite.ErrAborted) {
		return runErr
	}
	if *jsonOut != "" {
		if err := writeJSON(*jsonOut, res); err != nil {
			return err
		}
	}
	<-refDone
	var rep *report.Report
	if refEP != nil {
		if refRun == nil || refRun.Calls == 0 {
			return fmt.Errorf("reference endpoint failed: %v", refErr)
		}
		refBl, err := baseline.AggregateAs(refEP.Model, "reference "+refEP.BaseURL, []*suite.Run{refRun})
		if err != nil {
			return err
		}
		rep = report.BuildAgainst(res, refBl, bls)
		rep.RefEndpoint = refEP
		rs := report.Summarize(refRun)
		rep.RefSummary = &rs
	} else {
		rep = report.Build(res, *claim, bls)
	}
	printReport(rep)
	if *out != "" {
		page, err := web.HTML(rep, "zh")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, page, 0o644); err != nil {
			return err
		}
		fmt.Println("report:", *out)
	}
	if *repOut != "" {
		if err := writeJSON(*repOut, rep); err != nil {
			return err
		}
	}
	return runErr
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func printReport(r *report.Report) {
	score := "—"
	if r.Overall >= 0 {
		score = fmt.Sprintf("%.0f", r.Overall)
	}
	fmt.Printf("\n%s  [%s]  一致度 %s\n", r.ClaimedName, r.VerdictText, score)
	for _, d := range r.Dims {
		s := "未比较"
		if d.Score >= 0 {
			s = fmt.Sprintf("%.0f", d.Score)
		}
		fmt.Printf("  %-8s %6s  %s\n", d.Label, s, d.Value)
	}
	mark := map[string]string{"bad": "✗", "warn": "!", "good": "✓", "info": "·"}
	for _, f := range r.Findings {
		fmt.Printf("  %s %s\n", mark[f.Level], f.Text)
	}
	if len(r.Similar) > 0 {
		fmt.Print("  最像：")
		for i, s := range r.Similar {
			if i == 3 {
				break
			}
			fmt.Printf("%s %.0f  ", s.Name, s.Score)
		}
		fmt.Println()
	}
	s := r.Summary
	fmt.Printf("  %d 次调用，输入 %d / 输出 %d token，%.0f 秒\n", s.Calls, s.TokensIn, s.TokensOut, s.Seconds)
}

func makeBaseline(args []string) error {
	fs := flag.NewFlagSet("baseline", flag.ExitOnError)
	model := fs.String("model", "", "model ID (see `modelproof models`)")
	source := fs.String("source", "OpenTokenMarket official offer", "where the runs were measured")
	out := fs.String("o", "", "output file (default: ~/.modelproof/baselines/<model>.json)")
	_ = fs.Parse(args)
	var runs []*suite.Run
	for _, f := range fs.Args() {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var r suite.Run
		if err := json.Unmarshal(b, &r); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		runs = append(runs, &r)
	}
	bl, err := baseline.Aggregate(*model, *source, runs)
	if err != nil {
		return err
	}
	if *out == "" {
		dir := baselineDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		*out = filepath.Join(dir, bl.Model+".json")
	}
	if err := writeJSON(*out, bl); err != nil {
		return err
	}
	fmt.Printf("%s: %d runs, %d metrics -> %s\n", bl.Model, bl.Runs, len(bl.Metrics), *out)
	return nil
}

func models() error {
	bls, err := baseline.Load(baselineDir())
	if err != nil {
		return err
	}
	for _, m := range baseline.Models {
		b := "no baseline"
		if bl := bls[m.ID]; bl != nil {
			b = "baseline " + bl.Measured
		}
		fmt.Printf("%-22s %-22s %s\n", m.ID, m.Display, b)
	}
	return nil
}
