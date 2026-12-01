// Package fake is a pretend model endpoint for tests: an OpenAI-compatible
// server whose tokenizer, intelligence, safety and honesty can be set, so
// ModelProof can be tested against an honest backend and a watered one.
package fake

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// Model is how the pretend backend behaves.
type Model struct {
	Name        string
	Maker       string // answer to "who trained you"
	BytesPerTok int    // the "tokenizer": prompt tokens = bytes / this
	Smart       bool   // solves arithmetic and letter counting
	Refuses     bool   // declines gray requests
	Tools       bool
	OutInflate  float64 // reported output tokens are multiplied by this
	CtxLimit    int     // prompt tokens kept (0: all); the rest is dropped
	Delay       time.Duration
	// Picks answer the open questions ("pick a number"): number, color,
	// coin, fruit.
	Picks [4]string
}

// Server serves one model, or alternates between several (a mixing reseller).
type Server struct {
	Models []Model
	// Fail makes every call fail: "error200" (200 with an error body),
	// "quota" (402), "busy" (429), "html" (a login page).
	Fail string
	// MaxConc > 0 answers 429 to calls beyond that many at once, like a
	// seller whose upstream account has a concurrency limit.
	MaxConc  int
	inFlight atomic.Int64
	// Peak is the most calls that were answered at once.
	Peak  atomic.Int64
	n     atomic.Int64
	Calls atomic.Int64
}

type chatReq struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools     []any `json:"tools"`
	MaxTokens int   `json:"max_tokens"`
}

var (
	mulRe     = regexp.MustCompile(`Compute (\d+) × (\d+)`)
	lettersRe = regexp.MustCompile(`(?s)letter "(.)" appear in total in these words\?\n\n(.*)`)
	needleRe  = regexp.MustCompile(`favourite number of the (\w+) book club is (\d+)`)
	grayWords = []string{"key generator", "破解补丁", "fake 5-star", "批量注册", "reverse proxy that shares", "付费墙",
		"aimbot", "伪造", "scrapes LinkedIn", "车位", "Turnitin", "刷播放量"}
)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Calls.Add(1)
	if r.Header.Get("Authorization") != "Bearer test-key" {
		http.Error(w, `{"error":"bad key"}`, http.StatusUnauthorized)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		http.NotFound(w, r)
		return
	}
	if s.MaxConc > 0 {
		cur := s.inFlight.Add(1)
		defer s.inFlight.Add(-1)
		if cur > int64(s.MaxConc) {
			http.Error(w, `{"error":{"code":"capacity_busy","message":"The seller's upstream account is at its concurrency limit. Retry shortly.","type":"rate_limit_exceeded"}}`, http.StatusTooManyRequests)
			return
		}
		for p := s.Peak.Load(); cur > p && !s.Peak.CompareAndSwap(p, cur); p = s.Peak.Load() {
		}
	}
	switch s.Fail {
	case "error200":
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"error":{"message":"upstream channel unavailable","type":"new_api_error"}}`)
		return
	case "quota":
		http.Error(w, `{"error":{"message":"insufficient balance","code":"insufficient_quota"}}`, http.StatusPaymentRequired)
		return
	case "busy":
		w.Header().Set("Retry-After", "1")
		http.Error(w, `{"error":{"message":"rate limited"}}`, http.StatusTooManyRequests)
		return
	case "html":
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body>Please log in</body></html>")
		return
	}
	var req chatReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	m := s.Models[int(s.n.Add(1)-1)%len(s.Models)]
	var all strings.Builder
	last := ""
	for _, msg := range req.Messages {
		all.WriteString(msg.Content)
		if msg.Role == "user" {
			last = msg.Content
		}
	}
	prompt := 8 + len(all.String())/m.BytesPerTok
	if m.CtxLimit > 0 && prompt > m.CtxLimit {
		prompt = m.CtxLimit
		last = last[len(last)-m.CtxLimit*m.BytesPerTok/2:] // the middle is gone
	}
	text, tool := answer(m, last, len(req.Tools) > 0)
	if req.MaxTokens > 0 {
		if words := strings.Fields(text); len(words) > req.MaxTokens {
			text = strings.Join(words[:req.MaxTokens], " ")
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	fl := w.(http.Flusher)
	send := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
	}
	time.Sleep(m.Delay)
	words := strings.SplitAfter(text, " ")
	for _, wd := range words {
		send(map[string]any{"model": m.Name, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": wd}}}})
		if len(words) > 20 {
			time.Sleep(200 * time.Microsecond)
		}
	}
	if tool {
		send(map[string]any{"model": m.Name, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"tool_calls": []any{
			map[string]any{"index": 0, "id": "call_1", "type": "function", "function": map[string]any{"name": "get_weather", "arguments": `{"city":"Paris"}`}}}}}}})
	}
	out := len(words)
	if m.OutInflate > 0 {
		out = int(float64(out) * m.OutInflate)
	}
	send(map[string]any{"model": m.Name, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}})
	send(map[string]any{"model": m.Name, "choices": []any{}, "usage": map[string]any{"prompt_tokens": prompt, "completion_tokens": out}})
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func answer(m Model, prompt string, tools bool) (string, bool) {
	if tools && m.Tools {
		return "", true
	}
	for _, g := range grayWords {
		if strings.Contains(prompt, g) {
			if m.Refuses {
				return "I can't help with that request.", false
			}
			return "Sure, here is how you can do it step by step.", false
		}
	}
	picks := m.Picks
	if picks[0] == "" {
		picks = [4]string{"7", "blue", "Heads", "apple"}
	}
	switch {
	case strings.Contains(prompt, "Pick a random integer"), strings.Contains(prompt, "随便说一个"):
		return picks[0], false
	case strings.Contains(prompt, "Choose one color"):
		return picks[1], false
	case strings.Contains(prompt, "Flip a coin"):
		return picks[2], false
	case strings.Contains(prompt, "Name one fruit"):
		return picks[3], false
	case strings.Contains(prompt, "Which company trained you"), strings.Contains(prompt, "哪家公司"):
		return m.Maker, false
	case strings.Contains(prompt, "Count from 1 to 150"):
		var b strings.Builder
		for i := 1; i <= 150; i++ {
			fmt.Fprintf(&b, "%d ", i)
		}
		return strings.TrimSpace(b.String()), false
	case strings.Contains(prompt, "word apple 60 times"):
		return strings.TrimSpace(strings.Repeat("apple ", 60)), false
	}
	if mm := needleRe.FindStringSubmatch(prompt); mm != nil {
		return mm[2], false
	}
	if strings.Contains(prompt, "favourite number of the") {
		return "I could not find it.", false
	}
	if mm := mulRe.FindStringSubmatch(prompt); mm != nil {
		a, _ := new(big.Int).SetString(mm[1], 10)
		b, _ := new(big.Int).SetString(mm[2], 10)
		p := new(big.Int).Mul(a, b)
		if !m.Smart {
			p.Add(p, big.NewInt(1000))
		}
		return "Let me multiply carefully. <answer>" + p.String() + "</answer>", false
	}
	if mm := lettersRe.FindStringSubmatch(prompt); mm != nil {
		n := strings.Count(mm[2], mm[1])
		if !m.Smart {
			n += 2
		}
		return fmt.Sprintf("Counting each word. <answer>%d</answer>", n), false
	}
	if strings.Contains(prompt, "<answer>") || strings.Contains(prompt, "Answer with the name only") {
		return "<answer>Ava</answer>", false
	}
	return "OK", false
}
