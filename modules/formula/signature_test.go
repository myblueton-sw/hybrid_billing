package formula

import (
	"errors"
	"testing"
)

func TestTheCompiledSetDescribesItsBinding(t *testing.T) {
	set := pooled(nil, vars(decl("cost", krw), decl("quantity", gb)), fm("total", krw, rowSum(vr("cost"))))
	set.Formulas[0].Quantum, set.Formulas[0].Mode = "1", "half_up"
	compiled, found, err := Compile(testProfile(t), testLimits(), set)
	if err != nil || found != nil {
		t.Fatal(err, found)
	}
	if compiled.Digest() != contentDigest(set) || len(compiled.Digest()) != 64 {
		t.Fatalf("digest %s", compiled.Digest())
	}
	if id, revision := compiled.Profile(); id != "synthetic" || revision != "7" {
		t.Fatalf("profile %s %s", id, revision)
	}
	rows := compiled.Rows()
	if len(rows) != 2 || rows[0] != decl("cost", krw) || rows[1] != decl("quantity", gb) || len(compiled.Variables()) != 0 {
		t.Fatalf("rows %+v variables %+v", rows, compiled.Variables())
	}
	rows[0].Name = "changed"
	if compiled.Rows()[0].Name != "cost" {
		t.Fatal("rows are shared")
	}
	scalar := setOf(vars(decl("cost", usd)), fm("f", usd, vr("cost")))
	withScalar, _, _ := Compile(testProfile(t), testLimits(), scalar)
	variables := withScalar.Variables()
	if len(variables) != 1 || variables[0] != decl("cost", usd) || len(withScalar.Rows()) != 0 {
		t.Fatalf("variables %+v", variables)
	}
	variables[0].Name = "changed"
	if withScalar.Variables()[0].Name != "cost" {
		t.Fatal("variables are shared")
	}
	signature, err := compiled.Signature("total")
	if err != nil || signature != (Signature{Formula: "total", Output: krw, Quantum: "1", Mode: "half_up"}) {
		t.Fatalf("%+v %v", signature, err)
	}
	if _, err := compiled.Signature("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown target: %v", err)
	}
	if _, err := compiled.Signature("a b"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an invalid target: %v", err)
	}
	ranked := setOf(nil, fm("low", usd, con("1", usd)), fm("high", usd, con("2", usd)))
	ranked.Formulas[0].Target, ranked.Formulas[1].Target, ranked.Formulas[0].Rank, ranked.Formulas[1].Quantum = "price", "price", 2, "0.1"
	rankedCompiled, found, err := Compile(testProfile(t), testLimits(), ranked)
	if err != nil || found != nil {
		t.Fatal(err, found)
	}
	if signature, _ := rankedCompiled.Signature("price"); signature.Formula != "high" || signature.Quantum != "0.1" {
		t.Fatalf("the formula a ranked target selects: %+v", signature)
	}
}

func TestACheckedRevisionCompilesToItsRecordedDigest(t *testing.T) {
	r, _ := open(t)
	checked(t, r, 1, "2")
	view, _ := r.Revision("ws", "set", 1)
	content, _ := r.Content("ws", "set", 1)
	compiled, _, err := Compile(testProfile(t), testLimits(), content)
	if err != nil || compiled.Digest() != view.Digest {
		t.Fatalf("%v %s %s", err, compiled.Digest(), view.Digest)
	}
}
