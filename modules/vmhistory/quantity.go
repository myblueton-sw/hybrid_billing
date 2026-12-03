package vmhistory

import (
	"math/big"
	"slices"
	"time"
)

type Quantity string

const (
	QuantityEnergy     Quantity = "energy"
	QuantityPower      Quantity = "power"
	QuantityCPUUsed    Quantity = "cpu_used"
	QuantityMemoryUsed Quantity = "memory_used"
)

type CounterKind string

const (
	KindCumulative CounterKind = "cumulative"
	KindInterval   CounterKind = "interval"
	KindLevel      CounterKind = "level"
)

type Role string

const (
	RolePrimary   Role = "primary"
	RoleRedundant Role = "redundant"
	RoleEstimate  Role = "estimate"
)

const (
	GroupEnergy     = "energy"
	GroupCPUUsed    = "cpu_used"
	GroupMemoryUsed = "memory_used"
)

var (
	quantityGroups = map[Quantity]string{QuantityEnergy: GroupEnergy, QuantityPower: GroupEnergy, QuantityCPUUsed: GroupCPUUsed, QuantityMemoryUsed: GroupMemoryUsed}
	usedGroups     = []string{GroupCPUUsed, GroupMemoryUsed}
	groupUnits     = map[string]string{GroupEnergy: "J", GroupCPUUsed: "MHz-s", GroupMemoryUsed: "B-s"}
	joules         = map[string]*big.Int{
		"J":   big.NewInt(1),
		"kJ":  big.NewInt(1000),
		"MJ":  big.NewInt(1000 * 1000),
		"Wh":  big.NewInt(3600),
		"kWh": big.NewInt(3600 * 1000),
		"MWh": big.NewInt(3600 * 1000 * 1000),
	}
	quantityFactors = map[Quantity]map[string]*big.Int{
		QuantityEnergy:     joules,
		QuantityPower:      {"W": big.NewInt(1), "kW": big.NewInt(1000)},
		QuantityCPUUsed:    {"MHz": big.NewInt(1), "GHz": big.NewInt(1000)},
		QuantityMemoryUsed: sizeUnits,
	}
	wattHourJoules = big.NewInt(3600)
)

func (q Quantity) group() string { return quantityGroups[q] }

func (r Role) known() bool {
	return r == "" || r == RolePrimary || r == RoleRedundant || r == RoleEstimate
}

func (c Counter) factor() *big.Int {
	if !slices.Contains(quantityKinds[string(c.Quantity)], string(c.Kind)) {
		return nil
	}
	return quantityFactors[c.Quantity][c.Unit]
}

func (c Counter) formed(limits Limits) bool {
	if !validID(c.ID) || !validID(c.Asset) || c.factor() == nil || !c.Role.known() || c.MaxGap < 1 || c.MaxGap > limits.MaxGap || (c.Meter != "" && !validID(c.Meter)) {
		return false
	}
	if c.Kind == KindCumulative {
		return c.Interval == 0
	}
	return dividesDay(c.Interval)
}

func (c Counter) epochOf(other Counter) bool {
	return c.Asset == other.Asset && c.Quantity == other.Quantity && c.Kind == other.Kind && c.Unit == other.Unit && c.Role == other.Role && c.Interval == other.Interval && c.MaxGap == other.MaxGap
}

func (c Counter) aligned(at time.Time) bool {
	return c.Kind == KindCumulative || at.Unix()%c.Interval == 0
}

func (c Counter) opens(at time.Time) time.Time {
	return at.Add(-time.Duration(c.Interval) * time.Second)
}

func (meter *counter) reach() (time.Time, time.Time, bool) {
	return reachOf(meter.spec, meter.live)
}

func reachOf(spec Counter, live []*reading) (time.Time, time.Time, bool) {
	if len(live) == 0 {
		return time.Time{}, time.Time{}, false
	}
	return spec.opens(live[0].spec.At), live[len(live)-1].spec.At, true
}

func dayEdge(at time.Time) bool { return at.Unix()%daySeconds == 0 }

func apart(aFrom, aTo, bFrom, bTo time.Time) bool {
	switch {
	case aTo.Before(bFrom) || bTo.Before(aFrom):
		return true
	case aTo.Equal(bFrom):
		return dayEdge(aTo)
	case bTo.Equal(aFrom):
		return dayEdge(bTo)
	}
	return false
}
