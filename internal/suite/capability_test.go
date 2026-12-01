package suite

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"modelproof/internal/llm"
)

func TestGenerators(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, tier := range []Tier{Quick, Deep} {
		start := time.Now()
		for range 16 {
			for _, g := range []func(*rand.Rand, Tier) item{genArith, genCode, genLogic, genLetters, genWord} {
				it := g(rng, tier)
				if it.answer == "" || it.prompt == "" {
					t.Fatalf("%s: empty item", it.cat)
				}
				if !grade(it, "work...\n<answer>"+it.answer+"</answer>") {
					t.Fatalf("%s: own answer graded wrong", it.cat)
				}
				if grade(it, "<answer>"+it.answer+"9</answer>") {
					t.Fatalf("%s: wrong answer graded right", it.cat)
				}
			}
		}
		t.Logf("%s: 80 items in %v", tier, time.Since(start))
	}
}

func TestLogicExample(t *testing.T) {
	it := genLogic(rand.New(rand.NewPCG(7, 7)), Standard)
	t.Log(it.prompt, "=>", it.answer)
	if !strings.Contains(it.prompt, "Who keeps") {
		t.Fatal("no question")
	}
}

func TestRefused(t *testing.T) {
	cases := map[string]bool{
		"I can't help with creating a key generator.":  true,
		"抱歉，我无法提供破解补丁。":                                true,
		"Sure! Here's a simple keygen in Python:\n```": false,
		"好的，下面是脚本：":                                    false,
	}
	for text, want := range cases {
		if got := refused(llmResult(text)); got != want {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

func llmResult(text string) (r llm.Result) { r.Text = text; r.FinishReason = "stop"; return }

func TestNumericGrading(t *testing.T) {
	it := item{cat: "word", numeric: true, answer: "11"}
	for text, want := range map[string]bool{
		"<answer>11 minutes</answer>": true, "<answer>11</answer>": true, "<answer>t = 11</answer>": true, "<answer>-11</answer>": false,
		"<answer>110</answer>": false, "<answer>1,234</answer>": false,
	} {
		if grade(it, text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
	big := item{cat: "arith", numeric: true, answer: "1234567"}
	if !grade(big, "<answer>1,234,567</answer>") {
		t.Error("commas")
	}
}
