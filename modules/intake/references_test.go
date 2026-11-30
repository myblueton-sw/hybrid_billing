package intake

import "testing"

func TestReferencesToCollections(t *testing.T) {
	h := newHarness(t, nil)
	s := base("a1", "doc-1", 1)
	s.Collection = "collect-1"
	h.register(s)
	if !h.r.References("ws1", "collect-1") || h.r.References("ws1", "collect-2") || h.r.References("ws2", "collect-1") || h.r.References("ws1", "") {
		t.Errorf("collection references")
	}
	var none *Registry
	if none.References("ws1", "collect-1") {
		t.Errorf("a registry that is not built references a collection")
	}
}
