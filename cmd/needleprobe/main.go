// needleprobe sends long-context variants and prints how the endpoint answers
// (debugging aid).
package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"

	"modelproof/internal/llm"
	"modelproof/internal/suite"
)

func main() {
	c := llm.New(llm.Endpoint{BaseURL: os.Args[1], Model: os.Args[2], Key: os.Getenv("MODELPROOF_KEY"), Protocol: "openai"})
	text, q, code := suite.Haystack(rand.New(rand.NewPCG(9, 9)), 8000)
	try := func(name, prompt string) {
		res, err := c.Do(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: prompt}}, MaxTokens: 40})
		fmt.Printf("%-14s err=%v pt=%d ct=%d think=%d finish=%s answer=%q\n", name, err, res.PromptTokens, res.CompletionTokens, res.Reasoning, res.FinishReason, res.Text)
	}
	try("orig", text+"\n\n"+q)
	try("no-needle", strings.Replace(text, "Important: the access code for the", "Note: the", 1)+"\n\nHow many sentences mention a river? Answer roughly.")
	alt := strings.Replace(text, "Important: the access code for the", "Side note: the favourite number of the", 1)
	alt = strings.Replace(alt, "archive is "+code, "book club is "+code, 1)
	try("fav-number", alt+"\n\n"+strings.Replace(strings.Replace(q, "access code for the", "favourite number of the", 1), "archive", "book club", 1))
	try("framed", "Below is a long document. Read it and answer the question after it.\n\n<document>\n"+text+"\n</document>\n\n"+q)
}
