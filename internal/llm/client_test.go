package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryBusy(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) <= 2 {
			w.Header().Set("Retry-After", "1")
			http.Error(w, `{"error":"busy"}`, http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":1}}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	start := time.Now()
	res, err := New(Endpoint{BaseURL: srv.URL + "/v1", Key: "k", Model: "m", Protocol: OpenAI}).Do(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil || res.Text != "OK" || n.Load() != 3 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, n.Load())
	}
	if time.Since(start) < 2*time.Second {
		t.Fatal("did not wait for Retry-After")
	}
}

func TestNoRetryOnAuth(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := New(Endpoint{BaseURL: srv.URL, Key: "k", Model: "m", Protocol: OpenAI}).Do(context.Background(), Request{})
	if err == nil || n.Load() != 1 {
		t.Fatalf("err=%v calls=%d", err, n.Load())
	}
}
