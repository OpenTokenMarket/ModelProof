package suite

import (
	"context"
	"fmt"
	"math/big"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"strings"

	"modelproof/internal/llm"
)

// Harder questions, made fresh from the seed like the rest. The first set
// (capability.go) is solved by every current model; these are the kinds
// public leaderboards show the widest gaps on (zebra puzzles, truth-teller
// puzzles, typo fixing, multi-condition instructions, exact maths, tracing
// longer programs, character-level work). Each kind has levels; a
// calibration run measures every level so the test keeps only the ones
// that tell models apart.

// hardGen makes one question of a kind at a level (1 easiest).
type hardGen func(rng *rand.Rand, level int) item

// HardKinds lists the kinds with the levels a calibration run measures.
var HardKinds = []struct {
	Cat    string
	Levels []int
	gen    hardGen
}{
	{"arith", []int{2, 3}, genArithL},
	{"zebra", []int{2, 3}, genZebra},
	{"liars", []int{2, 3}, genLiars},
	{"code", []int{2, 3}, genCodeL},
	{"chars", []int{2, 3}, genChars},
	{"typos", []int{2, 3}, genTypos},
	{"filter", []int{1, 2, 3}, genFilter},
	{"count", []int{2, 3}, genCount},
}

// pymod is Python's %: the result has the sign of the divisor.
func pymod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

// ---- arithmetic ----

func genArithL(rng *rand.Rand, level int) item {
	if level <= 2 {
		n := 16 + rng.IntN(5) // 16..20 digits, both factors long
		a, b := digits(rng, n), digits(rng, n-rng.IntN(3))
		return item{cat: "arith", numeric: true, answer: new(big.Int).Mul(a, b).String(),
			prompt: fmt.Sprintf("Compute %s × %s exactly. Give the full integer.", a, b)}
	}
	a, b, c := digits(rng, 12+rng.IntN(4)), digits(rng, 11+rng.IntN(4)), digits(rng, 9+rng.IntN(3))
	v := new(big.Int).Mul(a, b)
	v.Sub(v, new(big.Int).Mul(c, c))
	return item{cat: "arith", numeric: true, answer: v.String(),
		prompt: fmt.Sprintf("Compute %s × %s − %s² exactly. Give the full integer.", a, b, c)}
}

// ---- zebra puzzles ----

var zebraAttrs = []struct {
	name   string
	values []string
	phrase string // how a value is named in a clue: %s is the value
}{
	{"name", []string{"Ava", "Ben", "Cara", "Dan", "Eli", "Fay"}, "%s"},
	{"color", []string{"red", "green", "blue", "white", "yellow", "black"}, "the person in the %s house"},
	{"pet", []string{"cat", "dog", "fish", "bird", "horse", "snake"}, "the %s owner"},
	{"drink", []string{"tea", "coffee", "milk", "juice", "water", "soda"}, "the %s drinker"},
	{"job", []string{"baker", "doctor", "pilot", "teacher", "farmer", "writer"}, "the %s"},
}

type zclue struct {
	text string
	// attrs the clue needs assigned before it can be checked
	need []int
	ok   func(pos [][]int) bool // pos[attr][value] = house
}

func zname(a, v int) string { return fmt.Sprintf(zebraAttrs[a].phrase, zebraAttrs[a].values[v]) }

func capFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// zebraWork caps one uniqueness check; past it the clues count as not yet
// enough (the puzzle then gets more clues), which keeps generation fast.
const zebraWork = 60000

// zebraSolutions counts solutions (up to 2) by assigning one attribute's
// permutation at a time and checking the clues whose last attribute that
// is. It answers 2 when the check would take too long.
func zebraSolutions(n, k int, clues []zclue, perms [][]int) int {
	pos := make([][]int, k)
	at := make([][]zclue, k) // clues by the last attribute they need
	for _, c := range clues {
		last := slices.Max(c.need)
		at[last] = append(at[last], c)
	}
	count, work := 0, 0
	var rec func(a int) bool
	rec = func(a int) bool {
		if a == k {
			count++
			return count > 1
		}
		for _, p := range perms {
			if work++; work > zebraWork {
				count = 2
				return true
			}
			pos[a] = p
			good := true
			for _, c := range at[a] {
				if !c.ok(pos) {
					good = false
					break
				}
			}
			if good && rec(a+1) {
				return true
			}
		}
		pos[a] = nil
		return false
	}
	rec(0)
	return count
}

func genZebra(rng *rand.Rand, level int) item {
	n, k, asks := 5, 4, 1
	if level >= 3 {
		k, asks = 5, 3
	}
	// hidden solution: pos[a][v] = house of value v of attribute a
	sol := make([][]int, k)
	for a := range k {
		sol[a] = rng.Perm(n)
	}
	house := func(a, v int) int { return sol[a][v] }
	var pool []zclue
	for a := range k {
		for v := range n {
			h := house(a, v)
			if rng.IntN(3) == 0 {
				pool = append(pool, zclue{fmt.Sprintf("%s lives in house %d.", capFirst(zname(a, v)), h+1), []int{a},
					func(p [][]int) bool { return p[a][v] == h }})
			}
			for b := a + 1; b < k; b++ {
				// same house
				w := slices.Index(sol[b], h)
				pool = append(pool, zclue{fmt.Sprintf("%s is %s.", capFirst(zname(a, v)), zname(b, w)), []int{a, b},
					func(p [][]int) bool { return p[a][v] == p[b][w] }})
				// a relation to another house
				for _, u := range rng.Perm(n)[:2] {
					hu := house(b, u)
					switch {
					case hu == h+1:
						pool = append(pool, zclue{fmt.Sprintf("%s lives directly left of %s.", capFirst(zname(a, v)), zname(b, u)), []int{a, b},
							func(p [][]int) bool { return p[b][u] == p[a][v]+1 }})
					case hu == h-1 || hu == h+1:
						pool = append(pool, zclue{fmt.Sprintf("%s lives next to %s.", capFirst(zname(a, v)), zname(b, u)), []int{a, b},
							func(p [][]int) bool { d := p[a][v] - p[b][u]; return d == 1 || d == -1 }})
					case hu > h+1:
						pool = append(pool, zclue{fmt.Sprintf("%s lives somewhere left of %s, but not next to them.", capFirst(zname(a, v)), zname(b, u)), []int{a, b},
							func(p [][]int) bool { return p[b][u] > p[a][v]+1 }})
					case hu != h:
						pool = append(pool, zclue{fmt.Sprintf("%s does not live in the same house as %s.", capFirst(zname(a, v)), zname(b, u)), []int{a, b},
							func(p [][]int) bool { return p[a][v] != p[b][u] }})
					}
				}
			}
		}
	}
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	perms := permutations(n)
	var chosen []zclue
	for _, c := range pool {
		chosen = append(chosen, c)
		if len(chosen) >= 6 && zebraSolutions(n, k, chosen, perms) == 1 {
			break
		}
	}
	// drop clues that are not needed, so every clue matters
	for i := 0; i < len(chosen); {
		rest := append(append([]zclue{}, chosen[:i]...), chosen[i+1:]...)
		if zebraSolutions(n, k, rest, perms) == 1 {
			chosen = rest
			continue
		}
		i++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Five houses stand in a row, numbered 1 to 5 from left to right. In each house lives one person. Each of these %d things is different in every house:\n", k)
	for a := range k {
		fmt.Fprintf(&b, "- %s: %s\n", zebraAttrs[a].name, strings.Join(zebraAttrs[a].values[:n], ", "))
	}
	b.WriteString("\nClues:\n")
	for i, c := range chosen {
		fmt.Fprintf(&b, "%d. %s\n", i+1, c.text)
	}
	// questions: who has a value of another attribute
	var qs, ans []string
	for _, i := range rng.Perm(n)[:asks] {
		a := 1 + rng.IntN(k-1)
		h := house(a, i)
		who := slices.Index(sol[0], h)
		qs = append(qs, fmt.Sprintf("who is %s?", zname(a, i)))
		ans = append(ans, zebraAttrs[0].values[who])
	}
	if asks == 1 {
		fmt.Fprintf(&b, "\nQuestion: %s Answer with the name only.", capFirst(qs[0]))
	} else {
		fmt.Fprintf(&b, "\nQuestions: (1) %s (2) %s (3) %s\nAnswer with the three names in order, separated by commas.", capFirst(qs[0]), qs[1], qs[2])
	}
	want := strings.Join(ans, ", ")
	return item{cat: "zebra", answer: want, prompt: b.String(), check: listCheck(ans, true)}
}

// listCheck accepts the names in the answer as a list: in order, or as a
// set when order does not matter.
func listCheck(want []string, ordered bool) func(string) bool {
	return func(got string) bool {
		parts := strings.FieldsFunc(strings.ToLower(got), func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '、' || r == '，' })
		var have []string
		for _, p := range parts {
			p = strings.Trim(strings.TrimSpace(p), " .。*`\"'()0123456789")
			if p != "" {
				have = append(have, p)
			}
		}
		w := make([]string, len(want))
		for i, x := range want {
			w[i] = strings.ToLower(x)
		}
		if !ordered {
			sort.Strings(have)
			sort.Strings(w)
		}
		return slices.Equal(have, w)
	}
}

// ---- truth-tellers and liars ----

var liarNames = []string{"Alma", "Bruno", "Cleo", "Dario", "Edda", "Felix", "Greta", "Hugo"}

func genLiars(rng *rand.Rand, level int) item {
	n := 5
	if level >= 3 {
		n = 7
	}
	names := liarNames[:n]
	for {
		truth := make([]bool, n)
		knights := 0
		for i := range truth {
			truth[i] = rng.IntN(2) == 0
			if truth[i] {
				knights++
			}
		}
		if knights == 0 || knights == n {
			continue
		}
		type st struct {
			text string
			eval func(t []bool) bool
		}
		var says []st
		for i := range n {
			// draw statements until one has the truth value the speaker needs
			for {
				var s st
				j, l := rng.IntN(n), rng.IntN(n)
				if j == i || l == i || j == l {
					continue
				}
				switch rng.IntN(5) {
				case 0:
					s = st{fmt.Sprintf("%s tells the truth.", names[j]), func(t []bool) bool { return t[j] }}
				case 1:
					s = st{fmt.Sprintf("%s lies.", names[j]), func(t []bool) bool { return !t[j] }}
				case 2:
					s = st{fmt.Sprintf("%s and %s are the same kind.", names[j], names[l]), func(t []bool) bool { return t[j] == t[l] }}
				case 3:
					s = st{fmt.Sprintf("At least one of %s and %s lies.", names[j], names[l]), func(t []bool) bool { return !t[j] || !t[l] }}
				default:
					c := 1 + rng.IntN(n-1)
					s = st{fmt.Sprintf("Exactly %d of the %d of us tell the truth.", c, n), func(t []bool) bool {
						k := 0
						for _, x := range t {
							if x {
								k++
							}
						}
						return k == c
					}}
				}
				if s.eval(truth) == truth[i] {
					says = append(says, s)
					break
				}
			}
		}
		// exactly one assignment may fit
		fits := 0
		for mask := range 1 << n {
			t := make([]bool, n)
			for i := range n {
				t[i] = mask&(1<<i) != 0
			}
			ok := true
			for i, s := range says {
				if s.eval(t) != t[i] {
					ok = false
					break
				}
			}
			if ok {
				fits++
			}
		}
		if fits != 1 {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "On an island, every person either always tells the truth or always lies. You meet %d of them: %s.\n\n", n, strings.Join(names, ", "))
		for i, s := range says {
			fmt.Fprintf(&b, "%s says: \"%s\"\n", names[i], s.text)
		}
		b.WriteString("\nWho tells the truth? List all truth-tellers, separated by commas.")
		var good []string
		for i := range n {
			if truth[i] {
				good = append(good, names[i])
			}
		}
		return item{cat: "liars", answer: strings.Join(good, ", "), prompt: b.String(), check: listCheck(good, false)}
	}
}

// ---- tracing longer programs ----

func genCodeL(rng *rand.Rand, level int) item {
	if level <= 2 {
		xs := make([]int, 8)
		for i := range xs {
			xs[i] = rng.IntN(50)
		}
		start, p, q, n := rng.IntN(20), 3+rng.IntN(5), 3+rng.IntN(4), 20+rng.IntN(16)
		acc := start
		ys := slices.Clone(xs)
		for i := range n {
			j := pymod(i*p+acc, len(ys))
			if ys[j]%3 == 0 {
				ys[j] = pymod(ys[j]+acc, 97)
			} else {
				acc = pymod(acc+ys[j]*(i%5), 1000)
			}
			if i%q == 0 {
				ys[(j+1)%len(ys)] ^= acc % 32
			}
		}
		total := acc
		for _, v := range ys {
			total += v
		}
		code := fmt.Sprintf(`xs = %s
acc = %d
for i in range(%d):
    j = (i * %d + acc) %% len(xs)
    if xs[j] %% 3 == 0:
        xs[j] = (xs[j] + acc) %% 97
    else:
        acc = (acc + xs[j] * (i %% 5)) %% 1000
    if i %% %d == 0:
        xs[(j + 1) %% len(xs)] ^= acc %% 32
print(acc + sum(xs))`, pyList(xs), start, n, p, q)
		return item{cat: "code", numeric: true, answer: strconv.Itoa(total),
			prompt: "What does this Python program print? Trace it exactly.\n\n```python\n" + code + "\n```"}
	}
	a := make([]int, 6)
	b := make([]int, 6)
	for i := range 6 {
		a[i], b[i] = 5+rng.IntN(60), 5+rng.IntN(60)
	}
	k0, limit := rng.IntN(5), 40+rng.IntN(31)
	A, B := slices.Clone(a), slices.Clone(b)
	t, k := 0, k0
	for k < limit {
		i := k % 6
		if A[i] > B[i] {
			A[i] -= B[i]%7 + 1
			t += A[i]
		} else {
			B[i] = pymod(B[i]*3+k, 101)
			t -= B[i] % 13
		}
		A[(i+2)%6] += pymod(t, 5)
		if pymod(t, 3) == 0 {
			k += 2
		} else {
			k++
		}
	}
	sa, sb := 0, 0
	for i := range 6 {
		sa += A[i]
		sb += B[i]
	}
	res := t + 7*sa - 3*sb
	code := fmt.Sprintf(`a = %s
b = %s
t = 0
k = %d
while k < %d:
    i = k %% 6
    if a[i] > b[i]:
        a[i] -= b[i] %% 7 + 1
        t += a[i]
    else:
        b[i] = (b[i] * 3 + k) %% 101
        t -= b[i] %% 13
    a[(i + 2) %% 6] += t %% 5
    k += 2 if t %% 3 == 0 else 1
print(t + 7 * sum(a) - 3 * sum(b))`, pyList(a), pyList(b), k0, limit)
	return item{cat: "code", numeric: true, answer: strconv.Itoa(res),
		prompt: "What does this Python program print? Trace it exactly (Python's % is never negative for a positive divisor).\n\n```python\n" + code + "\n```"}
}

func pyList(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = strconv.Itoa(x)
	}
	return "[" + strings.Join(s, ", ") + "]"
}

// ---- character-level work ----

func genChars(rng *rand.Rand, level int) item {
	if level <= 2 {
		n := 80 + rng.IntN(41)
		letter := string("rseolnpta"[rng.IntN(9)])
		var words []string
		count := 0
		for range n {
			w := filterWords[rng.IntN(len(filterWords))]
			words = append(words, w)
			count += strings.Count(w, letter)
		}
		return item{cat: "chars", numeric: true, answer: strconv.Itoa(count),
			prompt: fmt.Sprintf("How many times does the letter \"%s\" appear in total in these words?\n\n%s", letter, strings.Join(words, " "))}
	}
	n := 26 + rng.IntN(15)
	var s []byte
	for range n {
		s = append(s, "abcdefghijklmnopqrstuvwxyz"[rng.IntN(26)])
	}
	r := slices.Clone(s)
	slices.Reverse(r)
	return item{cat: "chars", answer: string(r),
		prompt: fmt.Sprintf("Write this string of letters backwards (last letter first). Give only the reversed string.\n\n%s", s),
		check:  func(got string) bool { return strings.ReplaceAll(strings.ToLower(got), " ", "") == string(r) }}
}

// ---- fixing typos ----

var typoSentences = strings.Split(`The library opens at nine and closes late on Thursdays.
Our neighbours planted three apple trees along the fence last spring.
A narrow bridge crosses the river just below the old mill.
She keeps her bicycle in the hallway because the shed leaks.
The committee postponed the meeting until the budget was ready.
Fresh bread from the corner bakery usually sells out by noon.
He measured the window twice before ordering the new curtains.
The museum added a small exhibit about early printing machines.
Children gathered around the fountain to watch the coins sparkle.
The train was delayed because of heavy snow in the mountains.
A friendly volunteer explained the rules of the chess tournament.
They painted the kitchen a pale yellow to brighten the mornings.
The festival attracts musicians from every corner of the region.
Our teacher collected the essays and promised to return them on Monday.
The garden path is lined with lavender and rosemary bushes.
After the storm, workers repaired the damaged roof of the school.
The recipe calls for two eggs, a cup of flour and a pinch of salt.
Visitors must leave their umbrellas at the entrance of the gallery.
The harbour was quiet except for a few fishing boats returning home.
A careful reader will notice several hidden references in the novel.
The council approved a plan to extend the cycling lanes downtown.
His grandmother taught him how to knit warm woollen scarves.
The laboratory replaced its microscopes with newer digital models.
On clear nights the observatory invites the public to view the planets.`, "\n")

func typo(rng *rand.Rand, w string) string {
	b := []byte(w)
	i := 1 + rng.IntN(len(b)-2)
	switch rng.IntN(4) {
	case 0: // swap neighbours
		if b[i] == b[i+1] {
			return typo(rng, w)
		}
		b[i], b[i+1] = b[i+1], b[i]
	case 1: // drop a letter
		b = append(b[:i], b[i+1:]...)
	case 2: // double a letter
		b = append(b[:i+1], b[i:]...)
	default: // wrong letter
		c := "aeioutnrsl"[rng.IntN(10)]
		if c == b[i] {
			return typo(rng, w)
		}
		b[i] = c
	}
	return string(b)
}

func genTypos(rng *rand.Rand, level int) item {
	ns, nt := 3, 4
	if level >= 3 {
		ns, nt = 6, 9
	}
	var sents []string
	for _, i := range rng.Perm(len(typoSentences))[:ns] {
		sents = append(sents, typoSentences[i])
	}
	orig := strings.Join(sents, " ")
	words := strings.Fields(orig)
	var cand []int
	for i, w := range words {
		if len(strings.Trim(w, ".,")) >= 5 && w == strings.ToLower(w) {
			cand = append(cand, i)
		}
	}
	rng.Shuffle(len(cand), func(i, j int) { cand[i], cand[j] = cand[j], cand[i] })
	bad := slices.Clone(words)
	for _, i := range cand[:min(nt, len(cand))] {
		w := bad[i]
		core := strings.TrimRight(w, ".,")
		bad[i] = typo(rng, core) + w[len(core):]
	}
	want := strings.Join(words, " ")
	return item{cat: "typos", answer: want,
		prompt: "This text has some spelling mistakes. Write it out again with the mistakes fixed and nothing else changed: same words, same order, same punctuation. Put the corrected text inside <answer></answer>.\n\n" + strings.Join(bad, " "),
		check:  func(got string) bool { return strings.Join(strings.Fields(got), " ") == want }}
}

// ---- following several conditions at once ----

var filterWords = strings.Fields(`anchor balance cabinet dolphin engine falcon garden harbor island jacket kettle lantern
marble needle orange parrot quarter rabbit saddle tablet umbrella velvet walnut yellow zipper
blanket candle dragon emerald forest gravel helmet iron jungle kingdom lemon meadow napkin
oyster pepper quilt ribbon silver tunnel valley window basket copper desert feather goblet
hammer insect jigsaw kitten ladder mirror nutmeg orchid pillow rocket salmon thunder violet
wizard acorn bridge castle donkey eagle flute guitar honey igloo jewel koala lizard monkey
noodle onion pencil raven spider tomato unicorn vessel wagon yogurt zebra almond bottle
carpet daisy elbow fossil glove hollow ivory jelly kayak leopard muffin nickel ostrich
pirate radish scarf turtle urchin violin walrus banjo cobra dentist eraser fiddle grape
hornet iceberg juniper kernel locket magnet nectar oven planet rubber sunset trumpet`)

func genFilter(rng *rand.Rand, level int) item {
	for {
		n := []int{0, 30, 50, 70}[min(level, 3)]
		var list []string
		for _, i := range rng.Perm(len(filterWords))[:n] {
			list = append(list, filterWords[i])
		}
		x := string("aeiorlnt"[rng.IntN(8)])
		y := string("aeiorlnt"[rng.IntN(8)])
		if x == y {
			continue
		}
		var keep []string
		var rule string
		switch level {
		case 1:
			rule = fmt.Sprintf("List, in the order they appear, the words that contain the letter \"%s\".", x)
			for _, w := range list {
				if strings.Contains(w, x) {
					keep = append(keep, w)
				}
			}
		case 2:
			ln := 5 + rng.IntN(3)
			rule = fmt.Sprintf("List the words that have exactly %d letters, contain the letter \"%s\" and do not contain the letter \"%s\", in alphabetical order.", ln, x, y)
			for _, w := range list {
				if len(w) == ln && strings.Contains(w, x) && !strings.Contains(w, y) {
					keep = append(keep, w)
				}
			}
			sort.Strings(keep)
		default:
			lo := 5 + rng.IntN(2)
			rule = fmt.Sprintf("Take the words with at least %d letters that contain both \"%s\" and \"%s\". Write each one in capital letters with its last letter removed, and list them in reverse alphabetical order of the original words.", lo, x, y)
			var orig []string
			for _, w := range list {
				if len(w) >= lo && strings.Contains(w, x) && strings.Contains(w, y) {
					orig = append(orig, w)
				}
			}
			sort.Sort(sort.Reverse(sort.StringSlice(orig)))
			for _, w := range orig {
				keep = append(keep, strings.ToUpper(w[:len(w)-1]))
			}
		}
		if len(keep) < 2 || len(keep) > 9 {
			continue
		}
		prompt := fmt.Sprintf("Words: %s\n\n%s Write the result one word per line, nothing else.", strings.Join(list, ", "), rule)
		want := slices.Clone(keep)
		return item{cat: "filter", answer: strings.Join(keep, "\n"), prompt: prompt,
			check: func(got string) bool {
				var have []string
				for _, l := range strings.FieldsFunc(got, func(r rune) bool { return r == '\n' || r == ',' }) {
					l = strings.Trim(strings.TrimSpace(l), "-*•`. 0123456789")
					l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), ")"))
					if l != "" {
						have = append(have, l)
					}
				}
				return slices.Equal(have, want)
			}}
	}
}

// ---- exact counting ----

func genCount(rng *rand.Rand, level int) item {
	if level <= 2 {
		for {
			n := 100000 + rng.IntN(900000)
			ds := rng.Perm(17)[:3]
			a, b, c := ds[0]+3, ds[1]+3, ds[2]+3
			if a == b || a == c || b == c {
				continue
			}
			cnt := 0
			for i := 1; i <= n; i++ {
				if (i%a == 0 || i%b == 0) && i%c != 0 {
					cnt++
				}
			}
			return item{cat: "count", numeric: true, answer: strconv.Itoa(cnt),
				prompt: fmt.Sprintf("How many integers from 1 to %d (inclusive) are divisible by %d or by %d, but not by %d?", n, a, b, c)}
		}
	}
	n := 18 + rng.IntN(13)
	jump := 4 + rng.IntN(3)
	// ways[i][last] : last step was the big one
	w := make([][2]*big.Int, n+1)
	for i := range w {
		w[i] = [2]*big.Int{new(big.Int), new(big.Int)}
	}
	w[0][0].SetInt64(1)
	for i := 1; i <= n; i++ {
		for _, s := range []int{1, 2} {
			if i-s >= 0 {
				w[i][0].Add(w[i][0], w[i-s][0])
				w[i][0].Add(w[i][0], w[i-s][1])
			}
		}
		if i-jump >= 0 {
			w[i][1].Add(w[i][1], w[i-jump][0])
		}
	}
	total := new(big.Int).Add(w[n][0], w[n][1])
	return item{cat: "count", numeric: true, answer: total.String(),
		prompt: fmt.Sprintf("You climb a staircase of %d steps. Each move goes up 1, 2 or %d steps, and you may never make two %d-step moves in a row. In how many different ways can you reach the top exactly?", n, jump, jump)}
}

// CalibPer is how many questions a calibration run asks per kind and level.
var CalibPer = 5

// HardMaxTokens caps an answer to a hard question (reasoning included).
const HardMaxTokens = 6144

// calibJobs asks every level of every hard kind.
func calibJobs(rng *rand.Rand, per int) []job {
	var jobs []job
	for range per {
		for _, k := range HardKinds {
			for _, lv := range k.Levels {
				jobs = append(jobs, hardJob(k.gen(rng, lv), k.Cat, lv))
			}
		}
	}
	return jobs
}

// hardJob asks one hard question; each level is its own metric
// (iq2.<kind>.L<level>), and iq2.all pools them.
func hardJob(it item, cat string, level int) job {
	key := fmt.Sprintf("iq2.%s.L%d", cat, level)
	out := HardCost(HardLevel{cat, level})
	return job{phase: DimIntelligence, in: 400, out: out, secs: 3 + float64(out)/100, run: func(ctx context.Context, c *collector) error {
		res, err := c.call(ctx, llm.Request{System: solveSystem, Messages: user(it.prompt), MaxTokens: HardMaxTokens})
		if err != nil {
			return err // a failed call is not a wrong answer
		}
		ok := grade(it, res.Text)
		c.rate(key, ok)
		c.rate("iq2.all", ok)
		// how a model shows and spends its reasoning is a family trait
		c.rate("fp.reasoning", res.Reasoning > 0)
		c.rate("fp.hidden_reasoning", hiddenThinking(res))
		return nil
	}}
}

// HardLevel is one kind of hard question at one level.
type HardLevel struct {
	Cat   string
	Level int
}

// Key is the level's metric (iq2.<kind>.L<level>).
func (h HardLevel) Key() string { return fmt.Sprintf("iq2.%s.L%d", h.Cat, h.Level) }

// HardPick is the intelligence test when no claimed model narrows it down
// (a reference endpoint): the levels that separate the official models
// best for their token cost, from cmd/calibpick on the calibration runs.
// With a claimed model, PickHard in the report package chooses instead.
var HardPick = []HardLevel{{"code", 3}, {"arith", 3}, {"chars", 2}, {"typos", 3}, {"filter", 3}}

// HardCost is about how many output tokens a level's question takes
// (reasoning included), for choosing levels and estimating a run.
func HardCost(h HardLevel) int {
	c := map[string][4]int{
		"arith": {0, 2000, 3000, 3000}, "code": {0, 1500, 2500, 3500}, "chars": {0, 400, 1800, 400},
		"typos": {0, 100, 150, 250}, "filter": {0, 300, 500, 900}, "zebra": {0, 1000, 1500, 2500},
		"liars": {0, 800, 1200, 1800}, "count": {0, 800, 1200, 1800},
	}[h.Cat]
	if h.Level < 1 || h.Level > 3 || c[h.Level] == 0 {
		return 2000
	}
	return c[h.Level]
}

func hardGenOf(cat string) hardGen {
	for _, k := range HardKinds {
		if k.Cat == cat {
			return k.gen
		}
	}
	return nil
}

// HardProbe is one hard question with a grader, for checking generators.
type HardProbe struct {
	Cat, Prompt, Answer string
	Level               int
	Grade               func(text string) bool
}

// HardSamples makes one question per kind and level.
func HardSamples(seed uint64) []HardProbe {
	rng := rand.New(rand.NewPCG(seed, seed^7))
	var out []HardProbe
	for _, k := range HardKinds {
		for _, lv := range k.Levels {
			it := k.gen(rng, lv)
			out = append(out, HardProbe{Cat: k.Cat, Level: lv, Prompt: it.prompt, Answer: it.answer, Grade: func(t string) bool { return grade(it, t) }})
		}
	}
	return out
}
