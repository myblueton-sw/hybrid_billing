package formula

import (
	"strings"
	"testing"
)

type pinCase struct {
	name   string
	set    Set
	target string
	inputs [][]string
}

func moded(mode, quantum string, formula Formula) Formula {
	formula.Mode, formula.Quantum = mode, quantum
	return formula
}

func pinCases() []pinCase {
	ab := vars(decl("a", number), decl("b", number))
	cases := []pinCase{
		{name: "constant", set: setOf(nil, fm("c", usd, con("1.005", usd))), target: "c", inputs: [][]string{{}}},
		{name: "variable", set: setOf(vars(decl("x", hour)), fm("x", hour, vr("x"))), target: "x", inputs: [][]string{{"x", "2.345"}, {"x", "-2.355"}, {}}},
		{name: "add", set: setOf(ab, fm("f", number, op(NodeAdd, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1.005", "b", "0.0001"}, {"a", "-3", "b", "1.995"}}},
		{name: "sub", set: setOf(ab, fm("f", number, op(NodeSub, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1", "b", "1.335"}, {"a", "0", "b", "0"}}},
		{name: "mul", set: setOf(vars(decl("q", hour), decl("p", usdHour)), fm("f", usd, op(NodeMul, vr("q"), vr("p")))), target: "f", inputs: [][]string{{"q", "1.5", "p", "0.333"}, {"q", "-0.5", "p", "0.125"}}},
		{name: "div", set: setOf(ab, fm("f", number, op(NodeDiv, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1", "b", "3"}, {"a", "-2", "b", "7"}, {"a", "10", "b", "-4"}}},
		{name: "div_money", set: setOf(vars(decl("m", usd), decl("q", hour)), fm("f", usdHour, op(NodeDiv, vr("m"), vr("q")))), target: "f", inputs: [][]string{{"m", "100", "q", "7.5"}}},
		{name: "min", set: setOf(ab, fm("f", number, op(NodeMin, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1.115", "b", "1.125"}, {"a", "-1", "b", "-1.0001"}}},
		{name: "max", set: setOf(ab, fm("f", number, op(NodeMax, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1.115", "b", "1.125"}, {"a", "2", "b", "2"}}},
		{name: "gross_up", set: setOf(vars(decl("c", usd), decl("m", number)), fm("f", usd, op(NodeGrossUp, vr("c"), vr("m")))), target: "f", inputs: [][]string{{"c", "100", "m", "0.2"}, {"c", "10", "m", "0.3"}, {"c", "-10", "m", "0"}}},
		{name: "gross_up_constant", set: setOf(vars(decl("c", usd)), fm("f", usd, op(NodeGrossUp, vr("c"), con("0.25", number)))), target: "f", inputs: [][]string{{"c", "99.99"}}},
		{name: "referenced_amount", set: setOf(vars(decl("cost", usd)),
			fm("fee", usd, op(NodeMul, vr("cost"), con("0.015", number))),
			fm("total", usd, op(NodeAdd, vr("cost"), ref("fee")))), target: "total", inputs: [][]string{{"cost", "33.3"}, {"cost", "0.5"}}},
		{name: "referenced_share", set: setOf(ab,
			fm("share", number, op(NodeDiv, vr("a"), vr("b"))),
			fm("whole", number, op(NodeMul, ref("share"), vr("b")))), target: "whole", inputs: [][]string{{"a", "1", "b", "3"}, {"a", "2", "b", "0"}}},
		{name: "reason_not_known", set: setOf(ab, fm("f", number, op(NodeAdd, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1"}}},
		{name: "reason_division_by_zero", set: setOf(ab, fm("f", number, op(NodeDiv, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1", "b", "0"}}},
		{name: "reason_margin_range", set: setOf(ab, fm("f", number, op(NodeGrossUp, vr("a"), vr("b")))), target: "f", inputs: [][]string{{"a", "1", "b", "1"}, {"a", "1", "b", "-0.1"}}},
	}
	for _, mode := range []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"} {
		for _, quantum := range []string{"1", "0.01", "0.0001"} {
			cases = append(cases, pinCase{name: mode + "_" + quantum, set: setOf(ab, moded(mode, quantum, fm("f", number, op(NodeDiv, vr("a"), vr("b"))))), target: "f",
				inputs: [][]string{{"a", "1", "b", "8"}, {"a", "-1", "b", "8"}, {"a", "5", "b", "2"}, {"a", "-5", "b", "2"}, {"a", "7", "b", "2"}, {"a", "-2", "b", "3"}, {"a", "1", "b", "16"}, {"a", "3", "b", "20000"}}})
		}
	}
	return cases
}

var pinned = map[string]string{
	"constant":                "275e249b70cff4d040ce271fbc4249d6d8e273b806461d4156d414629ac9cfc4 ; c=1(201/200)",
	"variable":                "15f606321165ba273af66235c14d942a04101dcd9a6517cc96ff021a7bf58bc3 ; x=2.34(469/200) ; x=-2.36(-471/200) ; x:variable_not_known",
	"add":                     "1d3d1d59449ee7c0eff88bd1144ca092957eb6ee62526c51bb233efe9b9f3dd2 ; f=1.01(10051/10000) ; f=-1(-201/200)",
	"sub":                     "9c1c6c33f19bfee4c9d858b88b4314099e9735aac3380e7cd67667c956ebdba1 ; f=-0.34(-67/200) ; f=0(0)",
	"mul":                     "9dd44b4f75a42257023b9897fabbe2d014ecdbb85498519422d2eb66f7745c56 ; f=0.5(999/2000) ; f=-0.06(-1/16)",
	"div":                     "ec2c283c20f7016a12d10b3ae5fa8437643382a48f15626290e0f6195063a2d3 ; f=0.33(1/3) ; f=-0.29(-2/7) ; f=-2.5(-5/2)",
	"div_money":               "e6d6ce43d2a6663c75f3747f7aaf3ba7d2ed7e1d5a8c9cea8fba74d308655c71 ; f=13.33(40/3)",
	"min":                     "284036e022bf7f94b2bf8d71324f424c8331e1e1c289d56af69beb0eb036eda8 ; f=1.12(223/200) ; f=-1(-10001/10000)",
	"max":                     "b1fe9a0880a10128dd1b03d024267f5ab99488816e78bdce2db6c241886d2ade ; f=1.12(9/8) ; f=2(2)",
	"gross_up":                "41cfd1a1ffff1ff4fc4d8505503084f078b8a82c27bceae947bcf8c7c65e9a2a ; f=125(125) ; f=14.29(100/7) ; f=-10(-10)",
	"gross_up_constant":       "321d01da13ea8b4ca2e427b9f9a90d1c9eba1f4cf8ce161bb8dcc9f0bf27be11 ; f=133.32(3333/25)",
	"referenced_amount":       "1fc7da2e38f16ca7601811d36bea2824ef37a0d7765e5e50784dfcac23613173 ; total=33.8(169/5) fee=0.5(999/2000) ; total=0.51(51/100) fee=0.01(3/400)",
	"referenced_share":        "615d5e0cf365e74b9e142599440b0398cb4fd16c0261a3090d1f75ab1c6c91be ; whole=1(1) share=0.33(1/3) ; whole:division_by_zero share:division_by_zero",
	"reason_not_known":        "1d3d1d59449ee7c0eff88bd1144ca092957eb6ee62526c51bb233efe9b9f3dd2 ; f:variable_not_known",
	"reason_division_by_zero": "ec2c283c20f7016a12d10b3ae5fa8437643382a48f15626290e0f6195063a2d3 ; f:division_by_zero",
	"reason_margin_range":     "a09f02c595d928a4607ecfff54c8e2e2099913fd3665e635141c6f2358efa4dd ; f:margin_out_of_range ; f:margin_out_of_range",
	"toward_zero_1":           "68153bbf9161f6aca8639108c091cb53fcf181d3ee3f1cc86055d958a5338a84 ; f=0(1/8) ; f=0(-1/8) ; f=2(5/2) ; f=-2(-5/2) ; f=3(7/2) ; f=0(-2/3) ; f=0(1/16) ; f=0(3/20000)",
	"toward_zero_0.01":        "a5ecce076df8bbd3e259265f3aa5f872cf17cb209e4be52f82c1551c91bd3387 ; f=0.12(1/8) ; f=-0.12(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.66(-2/3) ; f=0.06(1/16) ; f=0(3/20000)",
	"toward_zero_0.0001":      "34f9bf1166b0e5f996908a7ab1ff8b2f7de63ebb6996eeaf7299e62fbd118da8 ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6666(-2/3) ; f=0.0625(1/16) ; f=0.0001(3/20000)",
	"away_from_zero_1":        "5647a5872fab1def8851b458a56233b19466b7416344fea3894f63e0aa9aeb0d ; f=1(1/8) ; f=-1(-1/8) ; f=3(5/2) ; f=-3(-5/2) ; f=4(7/2) ; f=-1(-2/3) ; f=1(1/16) ; f=1(3/20000)",
	"away_from_zero_0.01":     "e166bc003db5372d854e927af74a82374fef4b3fc8a424c43924467390ee52b2 ; f=0.13(1/8) ; f=-0.13(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.67(-2/3) ; f=0.07(1/16) ; f=0.01(3/20000)",
	"away_from_zero_0.0001":   "b57259df1e21b5fd9a8a80319c27c311b26d34becc530b102b3c568fc611492e ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6667(-2/3) ; f=0.0625(1/16) ; f=0.0002(3/20000)",
	"floor_1":                 "d8f7dc2695ca2aa4ebd901c5015c7c82eb80b8e7ab60cdaa6b94be2c38778cc8 ; f=0(1/8) ; f=-1(-1/8) ; f=2(5/2) ; f=-3(-5/2) ; f=3(7/2) ; f=-1(-2/3) ; f=0(1/16) ; f=0(3/20000)",
	"floor_0.01":              "53da5d60444497e912de1758207b9ed66db8bc02659f1d6b2d40a36f6daa5eac ; f=0.12(1/8) ; f=-0.13(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.67(-2/3) ; f=0.06(1/16) ; f=0(3/20000)",
	"floor_0.0001":            "de31dde58c94aff9eab69df279c726d91b7d505718bcfee14bd6bf71d4a5864a ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6667(-2/3) ; f=0.0625(1/16) ; f=0.0001(3/20000)",
	"ceiling_1":               "8f1c27209152ffef0229bc2a04188dfd27a6f78bb3c3148c5810873446b0d824 ; f=1(1/8) ; f=0(-1/8) ; f=3(5/2) ; f=-2(-5/2) ; f=4(7/2) ; f=0(-2/3) ; f=1(1/16) ; f=1(3/20000)",
	"ceiling_0.01":            "12b2abb151638e20a8bf41f085a23dc407bbf21cc3a2215e1ba4f5415975426e ; f=0.13(1/8) ; f=-0.12(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.66(-2/3) ; f=0.07(1/16) ; f=0.01(3/20000)",
	"ceiling_0.0001":          "a83667503fa3d845c76ed5614be4c4e4c1ec5fa92e7d39e0d7a91948450ed84e ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6666(-2/3) ; f=0.0625(1/16) ; f=0.0002(3/20000)",
	"half_up_1":               "08fbc3f38d6069e69ba3c4b899ef24e8a9ed65001cd055d03484181e881af5e5 ; f=0(1/8) ; f=0(-1/8) ; f=3(5/2) ; f=-3(-5/2) ; f=4(7/2) ; f=-1(-2/3) ; f=0(1/16) ; f=0(3/20000)",
	"half_up_0.01":            "eb73f762faa0cfb47b18b9617019789bb79fad1685c4bc7601c392da0c18ae99 ; f=0.13(1/8) ; f=-0.13(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.67(-2/3) ; f=0.06(1/16) ; f=0(3/20000)",
	"half_up_0.0001":          "a24776a1d4d0b5c942b2004cb43a9e794f8f77f759e7b4749fcbc791461031eb ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6667(-2/3) ; f=0.0625(1/16) ; f=0.0002(3/20000)",
	"half_even_1":             "f38161f064fda08ad2ca06edce2c5af3075f9ef487cd3fd0b1c7e68792ff2b14 ; f=0(1/8) ; f=0(-1/8) ; f=2(5/2) ; f=-2(-5/2) ; f=4(7/2) ; f=-1(-2/3) ; f=0(1/16) ; f=0(3/20000)",
	"half_even_0.01":          "ec2c283c20f7016a12d10b3ae5fa8437643382a48f15626290e0f6195063a2d3 ; f=0.12(1/8) ; f=-0.12(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.67(-2/3) ; f=0.06(1/16) ; f=0(3/20000)",
	"half_even_0.0001":        "8786619d6ac58eb70295827e8419855652da46def197a5bef68631d4389c67c0 ; f=0.125(1/8) ; f=-0.125(-1/8) ; f=2.5(5/2) ; f=-2.5(-5/2) ; f=3.5(7/2) ; f=-0.6667(-2/3) ; f=0.0625(1/16) ; f=0.0002(3/20000)",
}

func TestResultsAndDigestsArePinned(t *testing.T) {
	cases := pinCases()
	if len(cases) != len(pinned) {
		t.Errorf("%d cases, %d pins", len(cases), len(pinned))
	}
	for _, each := range cases {
		r, _ := open(t)
		if _, err := r.Draft("ws", "set", 1, "author", each.set); err != nil {
			t.Fatalf("%s: draft %v", each.name, err)
		}
		view, err := r.RunCheck("ws", "set", 1, "checker")
		if err != nil || view.State != StateChecked {
			t.Fatalf("%s: check %v %v", each.name, err, view.Findings)
		}
		parts := []string{view.Digest}
		for _, input := range each.inputs {
			result, err := r.EvaluateRevision("ws", "set", 1, each.target, in(input...))
			if err != nil {
				t.Fatalf("%s: evaluate %v", each.name, err)
			}
			parts = append(parts, shown(result))
		}
		if got := strings.Join(parts, " ; "); got != pinned[each.name] {
			t.Errorf("%s: %s", each.name, got)
		}
	}
}
