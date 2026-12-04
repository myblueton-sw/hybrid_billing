package formula

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var syntaxCodes = map[string]bool{CodeSyntaxUnexpected: true, CodeSyntaxByte: true, CodeSyntaxTooLong: true, CodeTooLarge: true, CodeTooDeep: true}

func punctuation(c byte) bool { return c == '(' || c == ')' || c == ',' || c == ';' || c == '=' }

func blank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func parseHolds(t testing.TB, profile decimal.Profile, limits Limits, text string) string {
	t.Helper()
	set, failure, err := Parse(profile, limits, MaxTextBytes, text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	if failure != nil {
		if !syntaxCodes[failure.Code] || failure.Offset < 0 || failure.Offset > len(text) {
			t.Fatalf("%q: %+v", text, failure)
		}
		if set.Variables != nil || set.Rows != nil || set.Formulas != nil {
			t.Fatalf("%q: a refusal returned content", text)
		}
		at := ""
		if failure.Offset < len(text) {
			at = text[failure.Offset:]
		}
		switch failure.Code {
		case CodeSyntaxTooLong:
			if failure.Offset != 0 {
				t.Fatalf("%q: %+v", text, failure)
			}
		case CodeSyntaxByte:
			if at == "" || wordByte(at[0]) || punctuation(at[0]) || blank(at[0]) {
				t.Fatalf("%q: %+v", text, failure)
			}
		case CodeTooLarge, CodeTooDeep:
			end := 0
			for end < len(at) && wordByte(at[end]) {
				end++
			}
			if expressions[at[:end]] == "" {
				t.Fatalf("%q: %+v", text, failure)
			}
		default:
			if at != "" && !wordByte(at[0]) && !punctuation(at[0]) {
				t.Fatalf("%q: %+v", text, failure)
			}
			if failure.Offset > 0 && at != "" && wordByte(at[0]) && wordByte(text[failure.Offset-1]) {
				t.Fatalf("%q: an offset inside a word: %+v", text, failure)
			}
		}
		return failure.Code
	}
	printed := Print(set)
	if len(printed) > MaxTextBytes {
		t.Fatalf("%q: a print of %d bytes", text, len(printed))
	}
	again, failure, err := Parse(profile, limits, MaxTextBytes, printed)
	if err != nil || failure != nil {
		t.Fatalf("%q: the print %q is refused: %v %v", text, printed, failure, err)
	}
	if Print(again) != printed {
		t.Fatalf("%q: the print is not a fixed point:\n%s\n%s", text, printed, Print(again))
	}
	first, found := structure(profile, limits, set)
	second, foundAgain := structure(profile, limits, again)
	if !reflect.DeepEqual(found, foundAgain) {
		t.Fatalf("%q: %v and %v", text, found, foundAgain)
	}
	if found == nil && contentDigest(first) != contentDigest(second) {
		t.Fatalf("%q: the digest changes through the print", text)
	}
	return "parsed"
}

func syntaxSet(random *rand.Rand, flavour int) Set {
	types := []Type{number, usd, hour, usdHour}
	g := &grower{random: random, depth: 3 + random.Intn(4), reference: types[random.Intn(4)], conditionals: flavour > 0, rows: flavour == 2}
	set := Set{}
	for _, kind := range types {
		set.Variables = append(set.Variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
	}
	if flavour == 2 {
		set.Rows = rowVariables(types)
	}
	quantums := []string{"1", "0.1", "0.01", "0.001", "0.0001"}
	names := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}
	ids := []string{"f", "g", []string{"h", "variable", "sum", "num", "rank"}[random.Intn(5)]}
	targets := []string{"t", "if", "target", "a.b:c-d_e"}
	for index := 0; index < 1+random.Intn(3); index++ {
		output := types[random.Intn(4)]
		set.Formulas = append(set.Formulas, Formula{ID: ids[index], Target: targets[random.Intn(4)], Rank: 1 + random.Intn(999), Output: output,
			Quantum: quantums[random.Intn(5)], Mode: names[random.Intn(6)], Root: g.node(output, 1, false)})
	}
	random.Shuffle(len(set.Variables), func(a, b int) { set.Variables[a], set.Variables[b] = set.Variables[b], set.Variables[a] })
	random.Shuffle(len(set.Rows), func(a, b int) { set.Rows[a], set.Rows[b] = set.Rows[b], set.Rows[a] })
	random.Shuffle(len(set.Formulas), func(a, b int) { set.Formulas[a], set.Formulas[b] = set.Formulas[b], set.Formulas[a] })
	return set
}

func respace(random *rand.Rand, text string) string {
	tokens := []string{}
	for index := 0; index < len(text); {
		switch c := text[index]; {
		case blank(c):
			index++
		case punctuation(c):
			tokens = append(tokens, text[index:index+1])
			index++
		default:
			start := index
			for index < len(text) && wordByte(text[index]) {
				index++
			}
			tokens = append(tokens, text[start:index])
		}
	}
	runs := []string{"", "", " ", "  ", "\t", "\n", "\r\n", " \t\n"}
	var out strings.Builder
	out.WriteString(runs[random.Intn(len(runs))])
	for index, token := range tokens {
		if index > 0 {
			run := runs[random.Intn(len(runs))]
			if run == "" && wordByte(token[0]) && wordByte(tokens[index-1][0]) {
				run = " "
			}
			out.WriteString(run)
		}
		if token == ")" && index > 2 && tokens[index-2] == "(" && tokens[index-3] == "num" && random.Intn(4) == 0 {
			out.WriteString(",number")
		}
		out.WriteString(token)
	}
	out.WriteString(runs[random.Intn(len(runs))])
	return out.String()
}

func TestPrintedSetsParseBackToTheSameDigest(t *testing.T) {
	profile := testProfile(t)
	limits := Limits{Variables: 16, Formulas: 3, Nodes: 400, Depth: 6, Digits: 40, Rows: 10, Work: 100000000}
	random := rand.New(rand.NewSource(2075))
	met := map[string]int{}
	for round := 0; round < 20000; round++ {
		flavour := round % 3
		set := syntaxSet(random, flavour)
		copied, found := structure(profile, limits, set)
		if found != nil {
			t.Fatalf("round %d: %v", round, found)
		}
		text := Print(set)
		if Print(copied) != text {
			t.Fatalf("round %d: the print depends on the order of declaration", round)
		}
		label := semantics(copied)
		met[fmt.Sprintf("flavour %d %s", flavour, label)]++
		if len(text) > MaxTextBytes {
			met["longer than the text limit"]++
			if _, failure := parseWith(t, limits, MaxTextBytes, text); failure != "syntax_too_long@0" {
				t.Fatalf("round %d: %s", round, failure)
			}
			continue
		}
		back, failure := parseWith(t, limits, MaxTextBytes, text)
		if failure != "" {
			t.Fatalf("round %d: %s\n%s", round, failure, text)
		}
		again, found := structure(profile, limits, back)
		if found != nil || Print(back) != text || contentDigest(again) != contentDigest(copied) || semantics(again) != label {
			t.Fatalf("round %d: %v\n%s\n%s", round, found, text, Print(back))
		}
		if !reflect.DeepEqual(again, copied) {
			t.Fatalf("round %d: the parsed tree differs\n%+v\n%+v", round, again, copied)
		}
		noisy := respace(random, text)
		if len(noisy) > MaxTextBytes {
			met["noisy text over the limit"]++
			continue
		}
		if noisy != text {
			met["noisy text"]++
		}
		loose, failure := parseWith(t, limits, MaxTextBytes, noisy)
		if failure != "" || Print(loose) != text {
			t.Fatalf("round %d: %s\n%q\n%s", round, failure, noisy, Print(loose))
		}
		met["round trips"]++
	}
	t.Logf("met %v", met)
	if met["round trips"] < 18000 || met["noisy text"] < 18000 || met["flavour 0 formula_v1"] < 6000 || met["flavour 1 formula_v2"] < 3000 || met["flavour 2 formula_v2"] < 6000 {
		t.Fatalf("met %v", met)
	}
}

func TestTreesBeyondTheLimitsAreRefusedAsCompileFindsThem(t *testing.T) {
	profile := testProfile(t)
	random := rand.New(rand.NewSource(2076))
	met := map[string]int{}
	for round := 0; round < 10000; round++ {
		set := syntaxSet(random, round%3)
		set.Formulas = set.Formulas[:1]
		limits := Limits{Variables: 16, Formulas: 3, Nodes: 1 + random.Intn(30), Depth: 1 + random.Intn(6), Digits: 40, Rows: 10, Work: 100000000}
		_, found := structure(profile, limits, set)
		text := Print(set)
		_, failure := parseWith(t, limits, MaxTextBytes, text)
		code, _, _ := strings.Cut(failure, "@")
		want := ""
		if found != nil {
			want = found[0].Code
		}
		if code != want || len(found) > 1 {
			t.Fatalf("round %d: parse %s, structure %v\n%s", round, failure, found, text)
		}
		met[want]++
	}
	t.Logf("met %v", met)
	if met[CodeTooLarge] < 1500 || met[CodeTooDeep] < 2000 || met[""] < 2000 {
		t.Fatalf("met %v", met)
	}
}

func mutate(random *rand.Rand, text string) string {
	alphabet := "()=,; \t\r\n$#+*/\"'\\\x00\x7f\xc3\xa9\xffanumvrefdsil0123456789.-_:"
	for count := 1 + random.Intn(3); count > 0; count-- {
		at := random.Intn(len(text) + 1)
		switch random.Intn(5) {
		case 0:
			if at < len(text) {
				text = text[:at] + text[at+1:]
			}
		case 1:
			text = text[:at] + string(alphabet[random.Intn(len(alphabet))]) + text[at:]
		case 2:
			if at < len(text) {
				text = text[:at] + string(byte(random.Intn(256))) + text[at+1:]
			}
		case 3:
			end := at + random.Intn(len(text)-at+1)
			text = text[:at] + text[at:end] + text[at:]
		default:
			end := at + random.Intn(len(text)-at+1)
			text = text[:at] + text[end:]
		}
	}
	return text
}

func TestMutatedTextIsRefusedAtAPositionOrParsesCanonically(t *testing.T) {
	profile := testProfile(t)
	limits := Limits{Variables: 16, Formulas: 3, Nodes: 400, Depth: 6, Digits: 40, Rows: 10, Work: 100000000}
	random := rand.New(rand.NewSource(2077))
	met := map[string]int{}
	for round := 0; round < 20000; round++ {
		met[parseHolds(t, profile, limits, mutate(random, Print(syntaxSet(random, round%3))))]++
	}
	t.Logf("met %v", met)
	for _, code := range []string{"parsed", CodeSyntaxUnexpected, CodeSyntaxByte} {
		if met[code] < 100 {
			t.Fatalf("met %v", met)
		}
	}
}
