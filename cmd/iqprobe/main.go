// iqprobe asks one generated question per category and shows the extracted
// answer next to the expected one (debugging the graders).
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"

	"modelproof/internal/llm"
	"modelproof/internal/suite"
)

var tag = regexp.MustCompile(`(?is)<answer>(.*?)</answer>`)

func main() {
	c := llm.New(llm.Endpoint{BaseURL: os.Args[1], Model: os.Args[2], Key: os.Getenv("MODELPROOF_KEY"), Protocol: "openai"})
	for _, p := range suite.SampleItems(42) {
		res, err := c.Do(context.Background(), llm.Request{System: suite.SolveSystem, Messages: []llm.Message{{Role: "user", Content: p.Prompt}}, MaxTokens: 4096})
		got := ""
		if m := tag.FindAllStringSubmatch(res.Text, -1); len(m) > 0 {
			got = m[len(m)-1][1]
		} else if len(res.Text) > 80 {
			got = "…" + res.Text[len(res.Text)-80:]
		} else {
			got = res.Text
		}
		fmt.Printf("%-8s want=%-14s got=%q ok=%v err=%v\n", p.Cat, p.Answer, got, suite.Grade(p, res.Text), err)
	}
}
