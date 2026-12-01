package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"modelproof/internal/baseline"
	"modelproof/internal/web"
)

// dataDir is where ModelProof keeps reports, the browser profile of its
// window and its log.
func dataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "ModelProof")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".modelproof"
	}
	return filepath.Join(home, ".modelproof")
}

type instance struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Addr  string `json:"addr"`
}

// alive says whether a ModelProof already answers at the recorded address.
func (in instance) alive() bool {
	req, _ := http.NewRequest("GET", "http://"+in.Addr+"/api/info", nil)
	req.Header.Set("X-Token", in.Token)
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}

// runApp is the desktop program: one local server, shown in its own window,
// gone when the window closes.
func runApp(port int, baselinesDir string) error {
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if f, err := os.OpenFile(filepath.Join(dir, "modelproof.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		log.SetOutput(f)
	}
	lock := filepath.Join(dir, "instance.json")
	if b, err := os.ReadFile(lock); err == nil {
		var in instance
		if json.Unmarshal(b, &in) == nil && in.alive() {
			// Already running: bring up another window on it.
			openWindow(in.URL, dir)
			return nil
		}
	}
	bls, err := baseline.Load(baselinesDir)
	if err != nil {
		return err
	}
	s := web.New(bls)
	s.Version = version
	s.HistoryDir = filepath.Join(dir, "reports")
	s.OnIdle = func() {
		log.Print("window closed; exiting")
		os.Remove(lock)
		os.Exit(0)
	}
	ln, url, err := s.Listen(port)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(instance{URL: url, Token: s.Token, Addr: ln.Addr().String()})
	_ = os.WriteFile(lock, b, 0o600)
	log.Printf("listening on %s", ln.Addr())
	fmt.Println("ModelProof:", url)
	openWindow(url, dir)
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

// openWindow shows the page in an app window (Edge or Chrome without tabs
// and address bar, with ModelProof's own profile), else in the default
// browser.
func openWindow(url, dir string) {
	profile := filepath.Join(dir, "window")
	args := []string{"--app=" + url, "--user-data-dir=" + profile, "--window-size=1280,900",
		"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-extensions"}
	for _, b := range browsers() {
		if _, err := os.Stat(b); err == nil {
			if err := exec.Command(b, args...).Start(); err == nil {
				return
			}
		}
	}
	openBrowser(url)
}

func browsers() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if d := os.Getenv(env); d != "" {
				out = append(out,
					filepath.Join(d, `Microsoft\Edge\Application\msedge.exe`),
					filepath.Join(d, `Google\Chrome\Application\chrome.exe`))
			}
		}
		return out
	case "darwin":
		return []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	default:
		var out []string
		for _, n := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(n); err == nil {
				out = append(out, p)
			}
		}
		return out
	}
}
