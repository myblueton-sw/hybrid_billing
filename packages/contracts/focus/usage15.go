package focus

import _ "embed"

//go:embed 1.5-usage.json
var usage15 []byte

const UsageDigest15 = "2da022f6c67e7b97faf7d4e536d75f3376c5782ac0efe06c465e19ba709b1e0d"

func Usage15() []byte { return append([]byte(nil), usage15...) }

func UsageLayout15(columns []string) (Layout15, error) {
	c, err := catalogue()
	if err != nil {
		return Layout15{}, err
	}
	flags := map[string]bool{}
	for _, key := range c.Conditions {
		flags[key] = key == "UsageMeasurement"
	}
	return LayoutFor15(Digest15, flags, []Header15{{Version: Version15, Dataset: "CostAndUsage", Columns: columns}})
}
