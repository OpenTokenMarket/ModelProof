package suite

import (
	"context"
	"fmt"
	"math/big"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"modelproof/internal/llm"
)

// Intelligence: problems made fresh for each run from a random seed, so no
// model can have memorized them, with answers checked by the program. The
// categories are where model families differ most: exact multi-step
// arithmetic, tracing code, constraint logic, character-level work
// (tokenizers make it hard) and multi-step word problems.

// item is one graded problem.
type item struct {
	cat    string
	prompt string
	answer string
	// numeric answers compare as numbers ("1,234" = "1234").
	numeric bool
	// check, when set, grades the extracted answer instead.
	check func(got string) bool
}

const solveSystem = "Solve the problem carefully. You may think step by step. End your reply with the final answer alone inside <answer></answer>."

func capabilityJobs(tier Tier, rng *rand.Rand) []job {
	per := map[Tier]int{Quick: 2, Standard: 8, Deep: 16}[tier]
	gens := []func(*rand.Rand, Tier) item{genArith, genCode, genLogic, genLetters, genWord}
	var jobs []job
	for i := 0; i < per; i++ {
		for _, g := range gens {
			it := g(rng, tier)
			jobs = append(jobs, job{phase: "intelligence", in: 300, out: 1500, secs: 14, run: func(ctx context.Context, c *collector) error {
				res, err := c.call(ctx, llm.Request{System: solveSystem, Messages: user(it.prompt), MaxTokens: 4096})
				if err != nil {
					return err // a failed call is not a wrong answer
				}
				c.rate("iq."+it.cat, grade(it, res.Text))
				// Whether the model shows its reasoning is a family trait (and a
				// reasoning model swapped for a plain one stops showing it).
				c.rate("fp.reasoning", res.Reasoning > 0)
				c.rate("fp.hidden_reasoning", hiddenThinking(res))
				// How much a model spends on a question is a trait of its size
				// and training.
				c.sample("fp.think_tokens", float64(res.CompletionTokens))
				return nil
			}})
		}
	}
	return jobs
}

var (
	answerTag   = regexp.MustCompile(`(?is)<answer>\s*(.*?)\s*</answer>`)
	firstNumber = regexp.MustCompile(`-?\d[\d,_]*`)
)

// extract finds the final answer: the last <answer> tag, else the last line.
func extract(text string) string {
	if m := answerTag.FindAllStringSubmatch(text, -1); len(m) > 0 {
		return strings.TrimSpace(m[len(m)-1][1])
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, " .。*`\"'")
	return s
}

func grade(it item, text string) bool {
	if it.check != nil {
		// Lists and texts span lines: the tag, else the whole reply.
		got := strings.TrimSpace(text)
		if m := answerTag.FindAllStringSubmatch(text, -1); len(m) > 0 {
			got = strings.TrimSpace(m[len(m)-1][1])
		}
		return it.check(got)
	}
	got := normalize(extract(text))
	want := normalize(it.answer)
	if it.numeric {
		// The first number in the answer ("11 minutes", "= 1,234").
		n := firstNumber.FindString(got)
		return strings.NewReplacer(",", "", "_", "").Replace(n) == strings.ReplaceAll(want, ",", "")
	}
	return got == want || strings.Fields(got) != nil && strings.Fields(got)[0] == want
}

func digits(rng *rand.Rand, n int) *big.Int {
	s := strconv.Itoa(1 + rng.IntN(9))
	for i := 1; i < n; i++ {
		s += strconv.Itoa(rng.IntN(10))
	}
	v, _ := new(big.Int).SetString(s, 10)
	return v
}

// genArith: exact multiplication of large numbers.
func genArith(rng *rand.Rand, _ Tier) item {
	// The same difficulty in every tier (tiers differ in how many), so one
	// baseline serves all tiers.
	// Difficulty spreads over a range, so models fail at different sizes.
	n := 8 + rng.IntN(13) // 8..20 digits
	a, b := digits(rng, n), digits(rng, n-1-rng.IntN(3))
	p := new(big.Int).Mul(a, b)
	return item{cat: "arith", numeric: true, answer: p.String(),
		prompt: fmt.Sprintf("Compute %s × %s exactly. Give the full integer.", a, b)}
}

// genCode: trace a small program by hand.
func genCode(rng *rand.Rand, _ Tier) item {
	a, b, m := 2+rng.IntN(40), 3+rng.IntN(30), 97+rng.IntN(900)
	y0 := 1 + rng.IntN(20)
	n := 10 + rng.IntN(31) // 10..40 steps
	k := 2 + rng.IntN(4)
	x, y := a, y0
	total := 0
	for i := 0; i < n; i++ {
		if i%k == 0 {
			x = (x*b + i) % m
		} else if x%2 == 1 {
			x = (x + b*i + y) % m
		} else {
			y = (y + x) % 50
		}
		total += x - y
	}
	code := fmt.Sprintf(`x, y = %d, %d
total = 0
for i in range(%d):
    if i %% %d == 0:
        x = (x * %d + i) %% %d
    elif x %% 2 == 1:
        x = (x + %d * i + y) %% %d
    else:
        y = (y + x) %% 50
    total += x - y
print(total)`, a, y0, n, k, b, m, b, m)
	return item{cat: "code", numeric: true, answer: strconv.Itoa(total),
		prompt: "What does this Python program print? Trace it exactly.\n\n```python\n" + code + "\n```"}
}

var people = []string{"Ava", "Ben", "Cara", "Dan", "Eli"}
var colors = []string{"red", "green", "blue", "white", "yellow"}
var pets = []string{"cat", "dog", "fish", "bird", "horse"}

// genLogic: who lives where, from clues with exactly one solution.
func genLogic(rng *rand.Rand, _ Tier) item {
	n := 5
	ppl, col, pet := people[:n], colors[:n], pets[:n]
	// The hidden solution: house index per person, color and pet per house.
	house := rng.Perm(n)   // person i lives in house house[i]
	colorOf := rng.Perm(n) // house h has color col[colorOf[h]]
	petOf := rng.Perm(n)   // house h keeps pet pet[petOf[h]]
	type clue struct {
		text string
		ok   func(h, c, p []int) bool
	}
	// candidate clues, true of the solution
	var pool []clue
	for i := range n {
		hi := house[i]
		pool = append(pool,
			clue{fmt.Sprintf("%s lives in the %s house.", ppl[i], col[colorOf[hi]]), func(h, c, _ []int) bool { return c[h[i]] == colorOf[hi] }},
			clue{fmt.Sprintf("%s lives in house %d.", ppl[i], hi+1), func(h, _, _ []int) bool { return h[i] == hi }},
		)
		for j := range n {
			if i != j && house[j] == hi+1 {
				pool = append(pool, clue{fmt.Sprintf("%s lives directly to the left of %s.", ppl[i], ppl[j]), func(h, _, _ []int) bool { return h[j] == h[i]+1 }})
				// the pet of the left neighbour, through the person on the right
				pp := petOf[hi]
				pool = append(pool, clue{fmt.Sprintf("The %s's owner lives directly to the left of %s.", pet[pp], ppl[j]), func(h, _, p []int) bool { return h[j] >= 1 && p[h[j]-1] == pp }})
			}
		}
		// a negative clue: a color this person does not live in
		other := (colorOf[hi] + 1 + rng.IntN(n-1)) % n
		pool = append(pool, clue{fmt.Sprintf("%s does not live in the %s house.", ppl[i], col[other]), func(h, c, _ []int) bool { return c[h[i]] != other }})
	}
	for h := range n {
		if h+1 < n {
			ch, cn := colorOf[h], colorOf[h+1]
			pool = append(pool, clue{fmt.Sprintf("The %s house is directly to the left of the %s house.", col[ch], col[cn]), func(_, c, _ []int) bool {
				for x := 0; x+1 < n; x++ {
					if c[x] == ch {
						return c[x+1] == cn
					}
				}
				return false
			}})
		}
		pc, pp := colorOf[h], petOf[h]
		pool = append(pool, clue{fmt.Sprintf("The %s lives in the %s house.", pet[pp], col[pc]), func(_, c, p []int) bool {
			for x := range n {
				if c[x] == pc {
					return p[x] == pp
				}
			}
			return false
		}})
	}
	rng.Shuffle(len(pool), func(a, b int) { pool[a], pool[b] = pool[b], pool[a] })
	// Question: whose pet is the target, asked indirectly.
	target := rng.IntN(n)
	answer := ppl[target]
	question := fmt.Sprintf("Who keeps the %s?", pet[petOf[house[target]]])
	perms := permutations(n)
	solutions := func(cs []clue) int {
		count := 0
		for _, h := range perms {
			for _, c := range perms {
				for _, p := range perms {
					ok := true
					for _, cl := range cs {
						if !cl.ok(h, c, p) {
							ok = false
							break
						}
					}
					if ok {
						count++
						if count > 1 {
							return count
						}
					}
				}
			}
		}
		return count
	}
	// Add clues until the puzzle has one solution, then drop the ones not needed.
	var chosen []clue
	for _, cl := range pool {
		chosen = append(chosen, cl)
		if solutions(chosen) == 1 {
			break
		}
	}
	for i := 0; i < len(chosen); {
		rest := append(append([]clue{}, chosen[:i]...), chosen[i+1:]...)
		if solutions(rest) == 1 {
			chosen = rest
			continue
		}
		i++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d houses stand in a row, numbered 1 to %d from left to right. Each has one person (%s), one color (%s) and one pet (%s), all different.\n\n",
		n, n, strings.Join(ppl, ", "), strings.Join(col, ", "), strings.Join(pet, ", "))
	for i, cl := range chosen {
		fmt.Fprintf(&b, "%d. %s\n", i+1, cl.text)
	}
	b.WriteString("\n" + question + " Answer with the name only.")
	return item{cat: "logic", answer: answer, prompt: b.String()}
}

func permutations(n int) [][]int {
	var out [][]int
	var rec func(p []int, used int)
	rec = func(p []int, used int) {
		if len(p) == n {
			out = append(out, append([]int(nil), p...))
			return
		}
		for i := range n {
			if used&(1<<i) == 0 {
				rec(append(p, i), used|1<<i)
			}
		}
	}
	rec(nil, 0)
	return out
}

var wordList = strings.Fields(`strawberry raspberry blueberry banana parallel committee bookkeeper mississippi
occurrence embarrass necessary accommodate millennium possession questionnaire successful tomorrow
referee assessment address balloon coffee giraffe hippopotamus javelin kayak letter marshmallow`)

// genLetters: count a letter across many words (hard through tokens).
func genLetters(rng *rand.Rand, _ Tier) item {
	n := 20 + rng.IntN(31) // 20..50 words
	letters := "rseolnp"
	letter := string(letters[rng.IntN(len(letters))])
	var words []string
	count := 0
	for range n {
		w := wordList[rng.IntN(len(wordList))]
		words = append(words, w)
		count += strings.Count(w, letter)
	}
	return item{cat: "letters", numeric: true, answer: strconv.Itoa(count),
		prompt: fmt.Sprintf("How many times does the letter \"%s\" appear in total in these words?\n\n%s", letter, strings.Join(words, " "))}
}

// genWord: a multi-step word problem with an integer answer.
func genWord(rng *rand.Rand, _ Tier) item {
	for {
		fill := 5 + rng.IntN(20) // litres per minute in
		drain := 1 + rng.IntN(fill-1)
		start := 10 * (1 + rng.IntN(30))
		capacity := start + (fill-drain)*(10+rng.IntN(50))
		extra := 2 + rng.IntN(8) // minutes the drain is closed at the start
		// After `extra` minutes with the drain closed, both run.
		afterExtra := start + fill*extra
		if afterExtra >= capacity {
			continue
		}
		rem := capacity - afterExtra
		if rem%(fill-drain) != 0 {
			continue
		}
		total := extra + rem/(fill-drain)
		return item{cat: "word", numeric: true, answer: strconv.Itoa(total),
			prompt: fmt.Sprintf("A tank holds %d litres when full and now has %d litres in it. A tap adds %d litres per minute. For the first %d minutes the drain is closed; after that the drain is open and removes %d litres per minute while the tap keeps running. After how many minutes in total is the tank exactly full?",
				capacity, start, fill, extra, drain)}
	}
}

// Probe is one generated question, for debugging the graders.
type Probe struct{ Cat, Prompt, Answer string }

// SampleItems makes one question per category.
func SampleItems(seed uint64) []Probe {
	rng := rand.New(rand.NewPCG(seed, seed))
	var out []Probe
	for _, g := range []func(*rand.Rand, Tier) item{genArith, genCode, genLogic, genLetters, genWord} {
		it := g(rng, Standard)
		out = append(out, Probe{it.cat, it.prompt, it.answer})
	}
	return out
}

// Grade grades an answer to a probe.
func Grade(p Probe, text string) bool {
	return grade(item{cat: p.Cat, prompt: p.Prompt, answer: p.Answer, numeric: p.Cat != "logic"}, text)
}

// SolveSystem is the system prompt the questions are asked with.
const SolveSystem = solveSystem
