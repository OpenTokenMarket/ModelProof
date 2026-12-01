// Package web is ModelProof's local interface: a page on 127.0.0.1 that only
// this computer can open, guarded by a random token. The API key the user
// types stays in this process's memory and goes only to the address they
// test.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"modelproof/internal/baseline"
	"modelproof/internal/llm"
	"modelproof/internal/report"
	"modelproof/internal/suite"
)

//go:embed static
var static embed.FS

// Server is the local web interface.
type Server struct {
	// Version is the program's version, shown in settings.
	Version   string
	Token     string
	Baselines map[string]*baseline.Baseline
	// HistoryDir keeps finished reports (no keys in them); "" keeps none.
	HistoryDir string
	// OnIdle, when set, is called once the page has stopped checking in
	// (the app window was closed) and no test is running.
	OnIdle func()
	addr   string

	mu       sync.Mutex
	jobs     map[string]*job
	est      map[suite.Tier]map[string]suite.Estimate
	lastPing time.Time
	running  int
}

type job struct {
	mu     sync.Mutex
	events []suite.Event
	notify chan struct{}
	done   bool
	err    string
	detail string
	report *report.Report
	cancel context.CancelFunc
}

func (j *job) push(f func()) {
	j.mu.Lock()
	f()
	close(j.notify)
	j.notify = make(chan struct{})
	j.mu.Unlock()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// New makes a server with a fresh token.
func New(baselines map[string]*baseline.Baseline) *Server {
	s := &Server{Token: randomHex(16), Baselines: baselines, jobs: map[string]*job{}, est: map[suite.Tier]map[string]suite.Estimate{}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, t := range []suite.Tier{suite.Quick, suite.Standard, suite.Deep} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := (&suite.Runner{Tier: t, Seed: 1}).EstimateByDim()
			mu.Lock()
			s.est[t] = e
			mu.Unlock()
		}()
	}
	wg.Wait()
	return s
}

// Listen binds 127.0.0.1 (port 0 picks a free one) and returns the URL to open.
func (s *Server) Listen(port int) (net.Listener, string, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, "", err
	}
	s.addr = ln.Addr().String()
	return ln, fmt.Sprintf("http://%s/#t=%s", s.addr, s.Token), nil
}

// Handler is the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/info", s.auth(s.info))
	mux.HandleFunc("POST /api/run", s.auth(s.run))
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("POST /api/cancel", s.auth(s.cancel))
	mux.HandleFunc("GET /api/export", s.auth(s.export))
	mux.HandleFunc("GET /api/history", s.auth(s.history))
	mux.HandleFunc("GET /api/history/report", s.auth(s.historyReport))
	mux.HandleFunc("POST /api/history/delete", s.auth(s.historyDelete))
	mux.HandleFunc("POST /api/ping", s.auth(s.ping))
	if s.OnIdle != nil {
		go s.watchIdle()
	}
	return s.guard(mux)
}

// guard refuses other hosts (DNS rebinding) and cross-site posts.
func (s *Server) guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		_, port, _ := net.SplitHostPort(s.addr)
		if s.addr != "" && host != s.addr && host != "localhost:"+port {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+host {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t := r.Header.Get("X-Token")
		if t == "" {
			t = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	type model struct {
		baseline.Model
		Baseline bool   `json:"baseline"`
		Measured string `json:"measured,omitempty"`
	}
	var models []model
	for _, m := range baseline.Models {
		mm := model{Model: m}
		if b := s.Baselines[m.ID]; b != nil {
			mm.Baseline, mm.Measured = true, b.Measured
		}
		models = append(models, mm)
	}
	writeJSON(w, map[string]any{"models": models, "estimates": s.est, "dims": suite.AllDims, "app": s.OnIdle != nil, "version": s.Version})
}

type runRequest struct {
	BaseURL  string   `json:"base_url"`
	Key      string   `json:"key"`
	Model    string   `json:"model"`
	Claimed  string   `json:"claimed"`
	Protocol string   `json:"protocol"`
	Tier     string   `json:"tier"`
	Workers  int      `json:"workers"`
	Dims     []string `json:"dims"`
	// Reference is an endpoint the user trusts to serve the real model; the
	// test endpoint is compared with it instead of a stored baseline.
	Reference *struct {
		BaseURL  string `json:"base_url"`
		Key      string `json:"key"`
		Model    string `json:"model"`
		Protocol string `json:"protocol"`
	} `json:"reference"`
}

func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.Key = strings.TrimSpace(req.Key)
	req.Model = strings.TrimSpace(req.Model)
	if !strings.HasPrefix(req.BaseURL, "http://") && !strings.HasPrefix(req.BaseURL, "https://") {
		http.Error(w, "base_url 需要以 http:// 或 https:// 开头", http.StatusBadRequest)
		return
	}
	if req.Reference != nil {
		req.Reference.BaseURL = strings.TrimSpace(req.Reference.BaseURL)
		req.Reference.Key = strings.TrimSpace(req.Reference.Key)
		req.Reference.Model = strings.TrimSpace(req.Reference.Model)
		if !strings.HasPrefix(req.Reference.BaseURL, "http://") && !strings.HasPrefix(req.Reference.BaseURL, "https://") ||
			req.Reference.Key == "" || req.Reference.Model == "" {
			http.Error(w, "对照接口需要填写 Base URL、模型 ID 和 API Key", http.StatusBadRequest)
			return
		}
	}
	if req.Model == "" || req.Key == "" {
		http.Error(w, "需要填写 model 和 API Key", http.StatusBadRequest)
		return
	}
	tier := suite.Tier(req.Tier)
	if _, ok := s.est[tier]; !ok {
		tier = suite.Quick
	}
	if req.Workers < 1 {
		req.Workers = suite.DefaultWorkers
	}
	req.Workers = min(req.Workers, suite.MaxWorkers)
	var dims []string
	for _, d := range suite.AllDims {
		for _, want := range req.Dims {
			if want == d {
				dims = append(dims, d)
			}
		}
	}
	if len(dims) == 0 {
		http.Error(w, "至少选择一个测试项", http.StatusBadRequest)
		return
	}
	id := randomHex(8)
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{notify: make(chan struct{}), cancel: cancel}
	s.mu.Lock()
	s.jobs[id] = j
	s.mu.Unlock()
	s.mu.Lock()
	s.running++
	s.mu.Unlock()
	go func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				log.Printf("run %s panicked: %v", id, p)
				j.push(func() { j.done, j.err = true, "程序内部错误，请重试；问题持续请反馈。" })
			}
			s.mu.Lock()
			s.running--
			s.mu.Unlock()
			// Forget the job (the report stays in history) after a day.
			time.AfterFunc(24*time.Hour, func() {
				s.mu.Lock()
				delete(s.jobs, id)
				s.mu.Unlock()
			})
		}()
		fail := func(msg string) { j.push(func() { j.done, j.err = true, msg }) }
		failed := func(prefix string, err error) {
			hint, detail := friendly(err)
			if ctx.Err() != nil {
				fail("已取消")
				return
			}
			j.push(func() { j.done, j.err, j.detail = true, prefix+hint, detail })
		}
		ep, err := s.detect(ctx, j, llm.Endpoint{BaseURL: req.BaseURL, Key: req.Key, Model: req.Model, Protocol: req.Protocol}, "")
		if err != nil {
			failed("", err)
			return
		}
		var refEP *llm.Endpoint
		if req.Reference != nil {
			r, err := s.detect(ctx, j, llm.Endpoint{BaseURL: req.Reference.BaseURL, Key: req.Reference.Key, Model: req.Reference.Model, Protocol: req.Reference.Protocol}, "对照接口：")
			if err != nil {
				failed("对照接口：", err)
				return
			}
			refEP = &r
		}
		// Both endpoints get the same questions: one seed.
		seed := mrand.Uint64() | 1
		var pmu sync.Mutex
		done, total := map[string]int{}, map[string]int{}
		progress := func(who string) func(suite.Event) {
			return func(e suite.Event) {
				pmu.Lock()
				done[who], total[who] = e.Done, e.Total
				d, t := done["t"]+done["r"], total["t"]+total["r"]
				if refEP != nil && (total["t"] == 0 || total["r"] == 0) {
					t = 2 * max(total["t"], total["r"])
				}
				pmu.Unlock()
				ev := e
				ev.Done, ev.Total = d, t
				if who == "r" {
					ev.Phase = "reference"
					if ev.Note != "" {
						ev.Note = "对照接口：" + ev.Note
					}
				}
				j.push(func() { j.events = append(j.events, ev) })
			}
		}
		var run, refRun *suite.Run
		var refErr error
		var wg sync.WaitGroup
		// One side failing for good stops the other (it would only spend).
		runCtx, stopBoth := context.WithCancel(ctx)
		defer stopBoth()
		fatal := func(r *suite.Run, e error) bool {
			return e != nil && (r == nil || r.Calls == 0 || errors.Is(e, suite.ErrAborted))
		}
		if refEP != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				refRun, refErr = (&suite.Runner{Client: llm.New(*refEP), Tier: tier, Workers: req.Workers, Dims: dims, Seed: seed, Progress: progress("r")}).Run(runCtx)
				if fatal(refRun, refErr) {
					stopBoth()
				}
			}()
		}
		// the hard questions that tell the claimed model from the others
		var hard []suite.HardLevel
		if refEP == nil {
			hard = report.PickHard(req.Claimed, s.Baselines, HardLevels)
		}
		run, err = (&suite.Runner{Client: llm.New(ep), Tier: tier, Workers: req.Workers, Dims: dims, Seed: seed, Hard: hard, Progress: progress("t")}).Run(runCtx)
		if fatal(run, err) {
			stopBoth()
		}
		wg.Wait()
		switch {
		case fatal(run, err) && !errors.Is(err, context.Canceled):
			failed("", err)
			return
		case refEP != nil && fatal(refRun, refErr) && !errors.Is(refErr, context.Canceled):
			failed("对照接口：", refErr)
			return
		case fatal(run, err) || ctx.Err() != nil:
			failed("", err)
			return
		}
		var rep *report.Report
		if refEP != nil {

			refBl, aerr := baseline.AggregateAs(refEP.Model, "你提供的对照接口（"+hostOf(refEP.BaseURL)+"）", []*suite.Run{refRun})
			if aerr != nil {
				fail(aerr.Error())
				return
			}
			rep = report.BuildAgainst(run, refBl, s.Baselines)
			rep.RefEndpoint = refEP
			rs := report.Summarize(refRun)
			rep.RefSummary = &rs
		} else {
			rep = report.Build(run, req.Claimed, s.Baselines)
		}
		rep.ID = id
		s.save(rep)
		j.push(func() {
			j.done, j.report = true, rep
			if err != nil {
				j.err = trimErr(err)
			}
		})
	}()
	writeJSON(w, map[string]string{"id": id})
}

// detect fills in the protocol when the user left it on automatic.
func (s *Server) detect(ctx context.Context, j *job, ep llm.Endpoint, label string) (llm.Endpoint, error) {
	if ep.Protocol == llm.OpenAI || ep.Protocol == llm.Anthropic {
		return ep, nil
	}
	j.push(func() { j.events = append(j.events, suite.Event{Phase: "detect", Note: label + "识别接口协议"}) })
	p, err := llm.Detect(ctx, ep)
	if err != nil {
		return ep, err
	}
	ep.Protocol = p
	return ep, nil
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}

// friendly says what went wrong in words a buyer can act on, followed by
// the technical detail.
func friendly(err error) (hint, detail string) {
	m := err.Error()
	low := strings.ToLower(m)
	switch {
	case strings.Contains(m, "not a model answer"):
		hint = "这个地址返回的不是模型回答（像是网页或登录页）：检查 Base URL。"
	case strings.Contains(m, "HTTP 402") || strings.Contains(low, "insufficient") || strings.Contains(low, "quota") || strings.Contains(low, "balance"):
		hint = "账户余额或额度不足。"
	case strings.Contains(m, "HTTP 401") || strings.Contains(m, "HTTP 403"):
		hint = "API Key 无效或没有权限，检查 Key 是否复制完整、是否还有余额。"
	case strings.Contains(m, "HTTP 404"):
		hint = "地址找不到接口：检查 Base URL（很多接口以 /v1 结尾）和协议。"
	case strings.Contains(low, "model") && (strings.Contains(m, "HTTP 400") || strings.Contains(m, "HTTP 422")):
		hint = "接口不认识这个模型 ID，检查「模型 ID」是否和卖家给的一致。"
	case strings.Contains(m, "HTTP 429"):
		hint = "接口一直限流（已自动放慢并重试）：把「同时发起的调用」调到 1，或稍后再测。"
	case strings.Contains(m, "HTTP 502") || strings.Contains(m, "HTTP 503") || strings.Contains(m, "HTTP 500") || strings.Contains(low, "upstream"):
		hint = "接口的上游出错：卖家那边的渠道暂时不可用，稍后再试。"
	case strings.Contains(m, "calls kept failing"):
		hint = "调用接连失败，检测已停止。"
	case strings.Contains(m, "HTTP 402") || strings.Contains(low, "insufficient") || strings.Contains(low, "quota") || strings.Contains(low, "balance"):
		hint = "账户余额或额度不足。"
	case strings.Contains(low, "connection refused") || strings.Contains(low, "no such host") || strings.Contains(low, "timeout") ||
		strings.Contains(low, "deadline") || strings.Contains(low, "tls") || strings.Contains(low, "eof"):
		hint = "连不上这个地址：检查 Base URL 和网络。需要代理时，先开好代理软件（ModelProof 会用系统代理或 HTTPS_PROXY）。"
	case strings.Contains(m, "every call failed"):
		hint = "所有调用都失败了。"
	default:
		hint = "检测失败。"
	}
	return hint, trimErr(err)
}

func trimErr(err error) string {
	m := err.Error()
	if len(m) > 400 {
		m = m[:400] + "…"
	}
	return m
}

func (s *Server) job(r *http.Request) *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.jobs[r.URL.Query().Get("id")]
}

// events streams progress, then the report.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	j := s.job(r)
	if j == nil {
		http.Error(w, "no such run", http.StatusNotFound)
		return
	}
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	sent := 0
	for {
		j.mu.Lock()
		evs := append([]suite.Event(nil), j.events[sent:]...)
		done, errMsg, detail, rep, wait := j.done, j.err, j.detail, j.report, j.notify
		j.mu.Unlock()
		for _, e := range evs {
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "event: progress\ndata: %s\n\n", b)
		}
		sent += len(evs)
		if done {
			b, _ := json.Marshal(map[string]any{"error": errMsg, "detail": detail, "report": rep})
			fmt.Fprintf(w, "event: done\ndata: %s\n\n", b)
			if fl != nil {
				fl.Flush()
			}
			return
		}
		if fl != nil {
			fl.Flush()
		}
		select {
		case <-wait:
		case <-r.Context().Done():
			return
		case <-time.After(15 * time.Second):
			fmt.Fprint(w, ": ping\n\n")
		}
	}
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if j := s.job(r); j != nil {
		j.cancel()
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	var rep *report.Report
	if j := s.job(r); j != nil {
		j.mu.Lock()
		rep = j.report
		j.mu.Unlock()
	} else {
		rep = s.load(r.URL.Query().Get("id"))
	}
	if rep == nil {
		http.Error(w, "no such report", http.StatusNotFound)
		return
	}
	name := fmt.Sprintf("modelproof-%s-%s", fileSafe(rep.Claimed), rep.Created.Format("20060102-1504"))
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return
	}
	page, err := HTML(rep, r.URL.Query().Get("lang"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.html"`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// HardLevels is how many hard question levels a run asks (each several
// times, by tier).
const HardLevels = 5

// HTML is a report as one self-contained page, in lang ("en" or Chinese).
func HTML(rep *report.Report, lang string) ([]byte, error) {
	css, err := static.ReadFile("static/style.css")
	if err != nil {
		return nil, err
	}
	js, err := static.ReadFile("static/report.js")
	if err != nil {
		return nil, err
	}
	brands, err := static.ReadFile("static/brands.js")
	if err != nil {
		return nil, err
	}
	i18n, err := static.ReadFile("static/i18n.js")
	if err != nil {
		return nil, err
	}
	if lang != "en" {
		lang = "zh"
	}
	js = append(append(append(append([]byte("window.MP_LANG='"+lang+"';\n"), i18n...), brands...), '\n'), js...)
	data, err := json.Marshal(rep) // escapes <, > and & for a script tag
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	title, htmlLang, name := "ModelProof 模型验真 · 报告 · ", "zh-CN", rep.ClaimedName
	if lang == "en" {
		title, htmlLang = "ModelProof report · ", "en"
		if rep.ClaimedNameEn != "" {
			name = rep.ClaimedNameEn
		}
	}
	b.WriteString(`<!doctype html><html lang="` + htmlLang + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + title)
	b.WriteString(htmlEscape(name))
	b.WriteString(`</title><style>`)
	b.Write(css)
	b.WriteString(`</style></head><body class="export"><main class="wrap"><div id="report"></div></main><script>`)
	b.Write(js)
	b.WriteString("</script><script>renderReport(document.getElementById('report'),")
	b.Write(data)
	b.WriteString(",{export:true});</script></body></html>")
	return []byte(b.String()), nil
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

var idRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

func (s *Server) path(id string) string {
	if s.HistoryDir == "" || !idRe.MatchString(id) {
		return ""
	}
	return filepath.Join(s.HistoryDir, id+".json")
}

func (s *Server) save(rep *report.Report) {
	p := s.path(rep.ID)
	if p == "" {
		return
	}
	if err := os.MkdirAll(s.HistoryDir, 0o700); err != nil {
		return
	}
	b, err := json.Marshal(rep)
	if err != nil {
		return
	}
	_ = os.WriteFile(p, b, 0o600)
}

func (s *Server) load(id string) *report.Report {
	p := s.path(id)
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var rep report.Report
	if json.Unmarshal(b, &rep) != nil {
		return nil
	}
	return &rep
}

// history lists saved reports, newest first.
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID      string    `json:"id"`
		Created time.Time `json:"created"`
		Claimed string    `json:"claimed"`
		Name    string    `json:"claimed_name"`
		Verdict string    `json:"verdict"`
		Text    string    `json:"verdict_text"`
		Overall float64   `json:"overall"`
		BaseURL string    `json:"base_url"`
		Model   string    `json:"model"`
		Tier    string    `json:"tier"`
		Dims    int       `json:"dims"`
		Ref     bool      `json:"reference"`
	}
	items := []item{}
	files, _ := filepath.Glob(filepath.Join(s.HistoryDir, "*.json"))
	for _, f := range files {
		rep := s.load(strings.TrimSuffix(filepath.Base(f), ".json"))
		if rep == nil {
			continue
		}
		it := item{ID: rep.ID, Created: rep.Created, Claimed: rep.Claimed, Name: rep.ClaimedName, Verdict: rep.Verdict,
			Text: rep.VerdictText, Overall: rep.Overall, Tier: rep.Summary.Tier}
		if rep.Run != nil {
			it.BaseURL, it.Model = rep.Run.Endpoint.BaseURL, rep.Run.Endpoint.Model
			it.Dims = len(rep.Run.Dims)
			it.Ref = rep.Reference
		}
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Created.After(items[j].Created) })
	if len(items) > 200 {
		items = items[:200]
	}
	writeJSON(w, items)
}

func (s *Server) historyReport(w http.ResponseWriter, r *http.Request) {
	rep := s.load(r.URL.Query().Get("id"))
	if rep == nil {
		http.Error(w, "no such report", http.StatusNotFound)
		return
	}
	writeJSON(w, rep)
}

func (s *Server) historyDelete(w http.ResponseWriter, r *http.Request) {
	if p := s.path(r.URL.Query().Get("id")); p != "" {
		_ = os.Remove(p)
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) ping(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.lastPing = time.Now()
	s.mu.Unlock()
	writeJSON(w, map[string]bool{"ok": true})
}

// watchIdle calls OnIdle once the page has not checked in for a while.
func (s *Server) watchIdle() {
	for range time.Tick(5 * time.Second) {
		s.mu.Lock()
		idle := !s.lastPing.IsZero() && time.Since(s.lastPing) > 3*time.Minute && s.running == 0
		s.mu.Unlock()
		if idle {
			s.OnIdle()
			return
		}
	}
}

// fileSafe keeps letters, digits, dot and dash for a download name.
func fileSafe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "report"
	}
	return b.String()
}
