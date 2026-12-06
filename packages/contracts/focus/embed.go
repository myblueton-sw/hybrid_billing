package focus

import _ "embed"

//go:embed 1.2.json
var v12 []byte

const (
	Version12    = "1.2"
	Digest12     = "833215358593aecbdfe14031a897fdeff2c4af1ac6e0430f2bca053c52ed65b4"
	SpecCommit12 = "7296e3146fb931ee32b6496fa6e4200e7f4384f7"
)

func Contract12() []byte { return append([]byte(nil), v12...) }
