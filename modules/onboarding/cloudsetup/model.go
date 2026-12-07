package cloudsetup

type Rules struct {
	Schema   int
	Facts    []Fact
	Clouds   map[string]*Cloud
	Outcomes map[string]Outcome
	Guides   map[string][]GuideStep
	facts    map[string]Fact
}

type Fact struct {
	ID       string
	Values   []string
	Evidence string
}

type Cloud struct {
	Start     string
	Questions []Question
	index     map[string]int
}

type Question struct {
	ID       string
	Mode     string
	Fact     string
	Copy     string
	Conflict string
	Options  []Option
}

type Option struct {
	ID       string
	Copy     string
	Next     *Next
	When     *Condition
	Disabled *Reason
	Evidence string
	Fallback string
}

type Next struct {
	Question string
	Outcome  string
}

type Condition struct {
	Answer string
	Fact   string
	In     []string
	All    []Condition
	Any    []Condition
	Not    *Condition
}

type Reason struct {
	Reason      string
	Alternative string
}

type Outcome struct {
	NotSupported *Reason
	Conflict     *Conflict
	Recipe       *Recipe
}

type Conflict struct {
	Fact     string
	Question string
}

type Recipe struct {
	ID     string
	Guides []string
}

type GuideStep struct {
	Labels      map[string]*string
	Checked     string
	Source      string
	Alternative string
}

func (c *Cloud) Question(id string) (Question, bool) {
	i, ok := c.index[id]
	if !ok {
		return Question{}, false
	}
	return c.Questions[i], true
}

func (r *Rules) Fact(id string) (Fact, bool) {
	f, ok := r.facts[id]
	return f, ok
}
