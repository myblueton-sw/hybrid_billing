package server

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/bits"
	"slices"
	"strings"
)

type meterReading struct {
	Parent, Product, Unit, Linked, Tag string
	Used                               int64
	Shared                             bool
}
type meterShare struct {
	Cost, Milli, Quantity int64
}
type customerMeter struct {
	Reading      meterReading
	Direct       int64
	Usage, Equal meterShare
}
type allocationEvidence struct {
	Scope, Method                     string `json:",omitempty"`
	Linked, Tag, Product, Unit        string
	Used, SharedUnits, Direct, Shared int64
	Rate                              int
	Manual                            bool
}

func meterParts(total int64, weights []int64) ([]int64, error) {
	var sum int64
	for _, w := range weights {
		if w <= 0 || w > math.MaxInt64-sum {
			return nil, errSimulation
		}
		sum += w
	}
	if sum == 0 || total < 0 || total > 1e15 {
		return nil, errSimulation
	}
	parts := make([]int64, len(weights))
	rem := make([]uint64, len(weights))
	order := make([]int, len(weights))
	left := total
	for i, w := range weights {
		hi, lo := bits.Mul64(uint64(total), uint64(w))
		q, r := bits.Div64(hi, lo, uint64(sum))
		parts[i], rem[i], order[i] = int64(q), r, i
		left -= int64(q)
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rem[b], rem[a]) })
	for _, i := range order[:left] {
		parts[i]++
	}
	return parts, nil
}

func sampleReadings(v scheduledInput, rows []*sampleReceipt, h int) ([]meterReading, error) {
	weights := make([]int64, len(rows)+1)
	readings := make([]meterReading, len(weights))
	var sum int64
	for i, r := range rows {
		n := customerNumber(r.Owner)
		service := slices.Index(businessServices, r.Service)
		if n == 0 || service < 0 {
			return nil, errSimulation
		}
		weights[i] = int64((5 + service) * (12 + (n*37+service*19+h*(1+n%17))%89))
		sum += weights[i]
		x := meterReading{Parent: v.Account, Product: v.ServiceName, Unit: v.ConsumedUnit}
		if (n+service)%3 != 0 {
			x.Linked = "sub-" + r.Account
		}
		if (n+service)%3 != 1 {
			x.Tag = r.Owner
		}
		readings[i] = x
	}
	weights[len(rows)] = sum / int64(7+len(v.ServiceName)%6)
	readings[len(rows)] = meterReading{Parent: v.Account, Product: v.ServiceName, Unit: v.ConsumedUnit, Shared: true}
	units, err := meterParts(v.Quantity*1000, weights)
	if err != nil {
		return nil, err
	}
	for i := range readings {
		readings[i].Used = units[i]
	}
	return readings, nil
}

func allocateMeters(v scheduledInput, rows []*sampleReceipt, readings []meterReading, h int, tenant string) error {
	links, tags := map[string]int{}, map[string]int{}
	for i, r := range rows {
		if "demo-"+r.Parent != v.Account || r.Provider != v.Provider || tags[r.Owner] != 0 || links["sub-"+r.Account] != 0 {
			return errSimulation
		}
		links["sub-"+r.Account], tags[r.Owner] = i+1, i+1
	}
	n := len(rows)
	weights := make([]int64, n+1)
	ordered := make([]meterReading, n+1)
	var sum int64
	for _, x := range readings {
		if x.Parent != v.Account || x.Product != v.ServiceName || x.Unit != v.ConsumedUnit || x.Used <= 0 || x.Used > v.Quantity*1000-sum {
			return errSimulation
		}
		k := n
		if x.Shared {
			if x.Linked != "" || x.Tag != "" {
				return errSimulation
			}
		} else {
			link, tag := links[x.Linked], tags[x.Tag]
			if x.Linked != "" && link == 0 || x.Tag != "" && tag == 0 || link != 0 && tag != 0 && link != tag {
				return errSimulation
			}
			k = max(link, tag) - 1
		}
		if k < 0 || weights[k] != 0 {
			return errSimulation
		}
		ordered[k], weights[k] = x, x.Used
		sum += x.Used
	}
	if sum != v.Quantity*1000 {
		return errSimulation
	}
	amounts, err := meterParts(v.Cents, weights)
	if err != nil {
		return err
	}
	shares := func(w []int64) ([]meterShare, error) {
		return sharedParts(amounts[n], weights[n], v.Quantity, weights[:n], w)
	}
	usage, err := shares(weights[:n])
	if err != nil {
		return err
	}
	ones := make([]int64, n)
	for i := range ones {
		ones[i] = 1
	}
	equal, err := shares(ones)
	if err != nil {
		return err
	}
	pool := cycleDigest([]any{tenant, v, ordered})
	for i, r := range rows {
		if amounts[i] <= 0 {
			return errSimulation
		}
		if r.Meters == nil {
			r.Meters = new([4]customerMeter)
		}
		r.Meters[h] = customerMeter{ordered[i], amounts[i], usage[i], equal[i]}
		r.Cost[h] = amounts[i] + usage[i].Cost
		r.References[h] = cycleDigest([]any{pool, r.Account, r.Meters[h]})
		r.Facts[h] = []portfolioFact{{portfolioUsage: portfolioUsage{ServiceProviderName: r.Name, ServiceName: v.ServiceName, SkuId: v.SkuId, ConsumedUnit: v.ConsumedUnit, ConsumedQuantity: usage[i].Quantity, BilledCost: r.Cost[h]}, ServiceCategory: v.ServiceCategory, Tags: v.Tags}}
	}
	return nil
}

func (l *sampleLedger) policy(month string) string {
	if l.state.Policies[month] == "equal" {
		return "equal"
	}
	return "usage"
}
func (l *sampleLedger) percent(month, contract string) int {
	if n, ok := l.state.Rates[month+"/"+contract]; ok {
		return n
	}
	return l.export.Rates[contract]
}
func (l *sampleLedger) evaluate(src *sampleReceipt, h int, a customerAssignment, plan sharePlan) (*sampleReceipt, portfolioMoney, allocationEvidence) {
	if src.Meters == nil {
		return src, rateLine(src.Profile, src.Cost[h], a.Customer), allocationEvidence{}
	}
	r := *src
	var evidence allocationEvidence
	for j := 0; j <= h; j++ {
		meter := r.Meters[j]
		month := portfolioPeriods[j]
		policy := l.policy(month)
		share := meter.Usage
		if policy == "equal" {
			share = meter.Equal
		}
		resolved, scoped := plan[j][src.Account]
		if scoped {
			share = resolved.meterShare
		}
		r.Cost[j] = meter.Direct + share.Cost
		if j != h {
			continue
		}
		r.Facts[j] = slices.Clone(src.Facts[j])
		r.Facts[j][0].BilledCost = r.Cost[j]
		r.Facts[j][0].ConsumedQuantity = share.Quantity
		x := meter.Reading
		_, manual := l.state.Assignments[month+"/"+r.Account]
		evidence = allocationEvidence{resolved.Scope, resolved.Method, x.Linked, x.Tag, x.Product, x.Unit, x.Used, share.Milli, meter.Direct, share.Cost, l.percent(month, a.Contract), manual}
		r.References[j] = cycleDigest([]any{src.References[j], a, policy, evidence})
		if scoped {
			r.References[j] = cycleDigest([]string{r.References[j], resolved.Revision})
		}
	}
	margin := (r.Cost[h]*int64(evidence.Rate) + 50) / 100
	return &r, portfolioMoney{Cost: r.Cost[h], Margin: margin, Charge: r.Cost[h] + margin}, evidence
}

func (l *sampleLedger) validSettings() bool {
	s := l.state
	if l.export.Origin == "" {
		return len(s.Policies) == 0 && len(s.Rates) == 0 && len(s.Overrides) == 0
	}
	if s.Tenant != SampleWorkspace+"/"+ledgerNames[0] {
		return false
	}
	for m, p := range s.Policies {
		if !slices.Contains(portfolioPeriods, m) || p != "usage" && p != "equal" {
			return false
		}
	}
	for key, n := range s.Rates {
		month, id, _ := strings.Cut(key, "/")
		if _, ok := l.export.Rates[id]; !ok || !slices.Contains(portfolioPeriods, month) || n < 0 || n > 100 {
			return false
		}
	}
	if !l.validOverrides() {
		return false
	}
	if len(s.Assignments) == 0 {
		return true
	}
	found := 0
	for h, m := range portfolioPeriods {
		seen := map[string]bool{}
		for i := range l.export.Sources {
			r := &l.export.Sources[i]
			a := l.assignment(r, h, portfolioMapping{})
			if _, ok := s.Assignments[m+"/"+r.Account]; ok {
				found++
			}
			key := r.Parent + "/" + a.Customer
			if !a.valid() || seen[key] {
				return false
			}
			seen[key] = true
		}
	}
	return found == len(s.Assignments)
}

func (l *sampleLedger) configure(next *ledgerState, cmd ledgerCommand) error {
	if l.export.Origin == "" || next.Tenant != SampleWorkspace+"/"+ledgerNames[0] {
		return errSimulation
	}
	if cmd.Action == "policy" {
		if cmd.Policy != "usage" && cmd.Policy != "equal" || cmd.Policy == l.policy(cmd.Month) || cmd.Rate != nil || cmd.Contract != "" || cmd.Customer != "" {
			return errSimulation
		}
		next.Policies = maps.Clone(next.Policies)
		if next.Policies == nil {
			next.Policies = map[string]string{}
		}
		next.Policies[cmd.Month] = cmd.Policy
	} else {
		_, ok := l.export.Rates[cmd.Contract]
		if !ok || !strings.HasPrefix(cmd.Contract, cmd.Customer+"-") || customerNumber(cmd.Customer) == 0 || cmd.Policy != "" || cmd.Rate == nil || *cmd.Rate < 0 || *cmd.Rate > 100 || *cmd.Rate == l.percent(cmd.Month, cmd.Contract) {
			return errSimulation
		}
		next.Rates = maps.Clone(next.Rates)
		if next.Rates == nil {
			next.Rates = map[string]int{}
		}
		next.Rates[cmd.Month+"/"+cmd.Contract] = *cmd.Rate
	}
	return nil
}

func meteredExport(out *sampleExport, by map[string]scheduledInput) error {
	groups := map[string][]*sampleReceipt{}
	out.Rates = map[string]int{}
	for i := range out.Sources {
		r := &out.Sources[i]
		groups[r.Parent] = append(groups[r.Parent], r)
		n := customerNumber(r.Owner)
		for k := 1; k <= 1+n%3; k++ {
			out.Rates[fmt.Sprintf("%s-%02d", r.Owner, k)] = 6 + (n+3*(k-1))%10
		}
	}
	for _, v := range by {
		if !eligibleCycle(v.Provider) {
			continue
		}
		rows := groups[strings.TrimPrefix(v.Account, "demo-")]
		h := slices.Index(portfolioPeriods, v.Month)
		events, err := sampleReadings(v, rows, h)
		if err != nil || allocateMeters(v, rows, events, h, out.Tenant) != nil {
			return errSimulation
		}
	}
	return nil
}
