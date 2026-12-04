package formula

import (
	"strings"
	"testing"
)

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"",
		"variable a number;",
		"row cost money(USD); row quantity quantity(gb);",
		"variable p price(KRW, gb);" + head + "num(1.5, price(KRW, gb));",
		head + "if(lt(if(le(num(1), num(2)), num(3), num(4)), num(5)), sum(num(1)), gross_up(num(1), num(0.2)));",
		head + strings.Repeat("add(", 30) + "num(1)",
		head + "num(" + strings.Repeat("9", 70) + ");",
		"variable " + strings.Repeat("n", 129) + " number;",
		"variable \xff number;",
		"variable a number;\x00",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		parseHolds(t, testProfile(t), Limits{Variables: 16, Formulas: 8, Nodes: 60, Depth: 10, Digits: 40, Rows: 10, Work: 100000000}, text)
	})
}
