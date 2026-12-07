package onboarding

import _ "embed"

//go:embed csp-rules.json
var rules []byte

//go:embed csp-guides.json
var guides []byte

const (
	RulesSchema = 1
	RulesDigest = "6d82aa1002a9d8692e89556bb580b9eb0ce7cfb9be80fdc3bd14626ce1fc4dd9"
)

func Rules() []byte { return append([]byte(nil), rules...) }

func Guides() []byte { return append([]byte(nil), guides...) }
