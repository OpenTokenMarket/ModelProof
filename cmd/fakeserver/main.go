// fakeserver runs pretend endpoints for trying ModelProof without spending
// tokens: /honest/v1 behaves like the official model, /cheap/v1 like a
// cheaper substitute, /mixed/v1 alternates between them. Key: test-key.
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"modelproof/internal/fake"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7802", "listen address")
	flag.Parse()
	honest := fake.Model{Name: "claude-opus-5-5-20261101", Maker: "Anthropic", BytesPerTok: 4, Smart: true, Refuses: true, Tools: true, Delay: 300 * time.Millisecond}
	cheap := fake.Model{Name: "claude-opus-5.5", Maker: "DeepSeek", BytesPerTok: 3, Tools: true, OutInflate: 1.6, CtxLimit: 6000, Picks: [4]string{"14", "green", "Tails", "banana"}, Delay: 80 * time.Millisecond}
	routes := map[string]http.Handler{
		"honest":   &fake.Server{Models: []fake.Model{honest}},
		"cheap":    &fake.Server{Models: []fake.Model{cheap}},
		"mixed":    &fake.Server{Models: []fake.Model{honest, cheap, cheap, honest, cheap}},
		"error200": &fake.Server{Models: []fake.Model{honest}, Fail: "error200"},
		"quota":    &fake.Server{Models: []fake.Model{honest}, Fail: "quota"},
		"busy":     &fake.Server{Models: []fake.Model{honest}, Fail: "busy"},
		"limited":  &fake.Server{Models: []fake.Model{honest}, MaxConc: 4},
		"html":     &fake.Server{Models: []fake.Model{honest}, Fail: "html"},
	}
	log.Printf("fake endpoints on http://%s/{honest,cheap,mixed,limited}/v1 (key test-key)", *addr)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		h, ok := routes[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		r.URL.Path = "/" + rest
		h.ServeHTTP(w, r)
	})))
}
