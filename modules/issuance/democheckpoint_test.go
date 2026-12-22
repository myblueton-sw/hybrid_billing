package issuance

import (
	"github.com/myblueton-sw/hybrid_billing/internal/demostate"
	"reflect"
	"testing"
)

func TestDemoCheckpointIssued(t *testing.T) {
	f := standard(t)
	f.ready(t, "ws", draftOf("d1", "inv"))
	doc := must(f.r.Issue("ws", "d1", human("issuer")))
	must(f.r.Render("ws", "d1", system("job")))
	before := must(f.r.Download("ws", "d1", system("job")))
	w := demostate.Writer()
	if err := f.r.DemoCheckpoint(w, "ws"); err != nil {
		t.Fatal(err)
	}
	data := must(w.Finish())
	g := standard(t)
	r := demostate.Reader(data)
	if err := g.r.DemoCheckpoint(r, "ws"); err != nil {
		t.Fatal(err)
	}
	must(r.Finish())
	after := must(g.r.Download("ws", "d1", system("job")))
	if !reflect.DeepEqual(before, after) || must(g.r.Issue("ws", "d1", human("issuer"))).Snapshot.Digest != doc.Snapshot.Digest {
		t.Fatal("issued document changed")
	}
	if err := g.r.DemoCheckpoint(demostate.Writer(), "other"); err == nil {
		t.Fatal("wrong workspace")
	}
}
