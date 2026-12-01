package evidencelink

import (
	"sort"
	"strings"
	"testing"
)

func TestPreservedBundleBytesReproduceAfterTheTargetChange(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	var lines []string
	for _, item := range f.items {
		lines = append(lines, item.Artifact+"="+f.views(item.Artifact).Spec.Digest)
	}
	sort.Strings(lines)
	want := []string{
		"att=ef518e43ebc55c2f0b64b5184493424038ffacb19141d3e2c200df098c7e7a7c",
		"eng=d2543eff3202d6c6141cca77f2399b8b4447ebe06b247f6c1b5c6accd01af04f",
		"ext-b=65e881116b7ce1ff25101a653ed02dd62aef6b8472a1c26964793d7f888a4e72",
		"man-p=f362b274beec45e540921935c5bfe23dedbcfe7c6cc043de363c545356496af3",
		"man-s=42894bab5ad1eb776624677b2f1d8d5e59cb899c68871c3d88479fa7d4c9e4ce",
		"map-p=07b34ba0f8070421a4dbf3aa932608abb0b14729c25c4306af9f30e9411bf19c",
		"map-s=d5d909d4f79d6eb9e2ff9c4253daae38624e465e24ffba270659b110be558810",
		"pol-p=edf7a5b549657e16315af71ef01871f0e6b175ac2b1e866df85b8399159ce505",
		"pol-s=78e37ab918454257627dae8ab2a2d57a3200d1beb4a3d388ba4214da40a2272a",
		"res=39d188a9ea6ab21e51b7a40c104367400c179cf000948c7047d55890374e90e7",
		"scan-b=fe84d88ddd3a13bd4d37ae3d474c70f528653066f940a92866fefbac3d950419",
		"src-a=15ae984d9dafbc7f888c27431e8fbd6bf104d0d9fd1bff6dc506698140008fb6",
		"ver-b=644fe305085c3ec3a18448288c2a71b4bd60f74ab424b9e802c9860bfa89b27c",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("preserved bytes changed:\n%s", strings.Join(lines, "\n"))
	}
	f.expect(f.replay(f.reproducer, "b1", ""), Reproduction{Outcome: Reproduced}, "operational")
}
