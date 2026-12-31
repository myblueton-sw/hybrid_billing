package server

import (
	"fmt"
	"strings"
	"time"
)

type portfolioPoint struct {
	Month string
	Cost  int64
	Days  int
}
type portfolioBucket struct {
	Cost    int64
	Records int
}
type portfolioUsage struct {
	ServiceProviderName, ServiceName, SkuId, ConsumedUnit string
	ConsumedQuantity                                      int64
	BilledCost                                            int64
}
type portfolioFact struct {
	portfolioUsage
	ServiceCategory, ResourceId string
	Tags                        map[string]string
}
type portfolioGPU struct {
	Allocation string `json:",omitempty"`
	portfolioUsage
	ResourceId, Purpose string
}
type portfolioAnalysis struct {
	collect                         func(portfolioBasis, int, string, string, func(int) int)
	raw                             *[]portfolioFact
	History                         []portfolioPoint
	Breakdown                       map[string]map[string][]int64 `json:",omitempty"`
	Forecast                        portfolioPoint
	PreviousForecast                *int64
	AI, Unattributed                int64
	Categories, TagStatus, Untagged map[string]portfolioBucket
	Tags                            map[string]map[string]portfolioBucket
	Usage                           map[string]portfolioUsage
	GPU                             []portfolioGPU
}

func (a *portfolioAnalysis) addSeries(axis, key string, month int, cost int64) {
	if a.Breakdown == nil {
		a.Breakdown = make(map[string]map[string][]int64)
	}
	series := a.Breakdown[axis]
	if series == nil {
		series = make(map[string][]int64)
		a.Breakdown[axis] = series
	}
	if series[key] == nil {
		series[key] = make([]int64, len(a.History))
	}
	series[key][month] += cost
}

func newPortfolioAnalysis(month int) portfolioAnalysis {
	a := portfolioAnalysis{Categories: map[string]portfolioBucket{}, TagStatus: map[string]portfolioBucket{}, Untagged: map[string]portfolioBucket{}, Tags: map[string]map[string]portfolioBucket{}, Usage: map[string]portfolioUsage{}, GPU: []portfolioGPU{}}
	for _, period := range portfolioPeriods[:month+1] {
		d, _ := time.Parse("2006-01", period)
		next := d.AddDate(0, 1, 0)
		a.History = append(a.History, portfolioPoint{period, 0, next.AddDate(0, 0, -1).Day()})
		a.Forecast = portfolioPoint{next.Format("2006-01"), 0, next.AddDate(0, 1, -1).Day()}
	}
	return a
}
func portfolioPredict(history []portfolioPoint, days int) int64 {
	var sum, count int64
	for _, point := range history[max(0, len(history)-3):] {
		sum += int64(point.Cost)
		count += int64(point.Days)
	}
	return (sum*int64(days) + count/2) / count
}
func (a *portfolioAnalysis) finish() {
	a.Forecast.Cost = portfolioPredict(a.History, a.Forecast.Days)
	if n := len(a.History) - 1; n > 0 {
		prior := portfolioPredict(a.History[:n], a.History[n].Days)
		a.PreviousForecast = &prior
	}
}
func portfolioAdd(m map[string]portfolioBucket, key string, cost int64) {
	b := m[key]
	b.Cost += cost
	b.Records++
	m[key] = b
}
func (a *portfolioAnalysis) record(f portfolioFact) {
	a.recordMapped(f, false, "")
}
func (a *portfolioAnalysis) recordMapped(f portfolioFact, mapped bool, allocation string) {
	if a.raw != nil {
		*a.raw = append(*a.raw, f)
		return
	}
	status := "unknown"
	if f.Tags != nil {
		status = "empty"
		for key, value := range f.Tags {
			if strings.TrimSpace(value) == "" {
				continue
			}
			status = "tagged"
			if a.Tags[key] == nil {
				a.Tags[key] = map[string]portfolioBucket{}
			}
			portfolioAdd(a.Tags[key], value, f.BilledCost)
		}
		if status == "empty" {
			portfolioAdd(a.Untagged, f.ServiceProviderName, f.BilledCost)
		}
	}
	portfolioAdd(a.TagStatus, status, f.BilledCost)
	purpose := f.Tags["purpose"]
	gpu := strings.HasPrefix(f.SkuId, "gpu-") || f.ServiceName == "GPU Compute"
	category := ""
	switch {
	case gpu && (purpose == "training" || purpose == "inference"):
		category = purpose
	case purpose == "rag":
		category = "support"
	case f.ServiceCategory == "AI and Machine Learning":
		category = "model"
		if gpu {
			category = "accelerator"
		} else if f.ServiceName == "Serverless AI" {
			category = "serverless"
		}
	case mapped:
		category = "mapped"
	case gpu || f.ServiceName == "Vector Database" || f.SkuId == "Serverless-Read" || f.ServiceName == "Vector Index":
		category = "pending"
	}
	if gpu {
		a.GPU = append(a.GPU, portfolioGPU{allocation, f.portfolioUsage, f.ResourceId, category})
	}
	if category == "" {
		return
	}
	portfolioAdd(a.Categories, category, f.BilledCost)
	if category == "pending" {
		a.Unattributed += f.BilledCost
	} else {
		a.AI += f.BilledCost
	}
	key := strings.Join([]string{category, f.ServiceProviderName, f.ServiceName, f.SkuId, f.ConsumedUnit}, "/")
	u := a.Usage[key]
	u.ServiceProviderName = f.ServiceProviderName
	u.ServiceName = f.ServiceName
	u.SkuId = f.SkuId
	u.ConsumedUnit = f.ConsumedUnit
	u.ConsumedQuantity += f.ConsumedQuantity
	u.BilledCost += f.BilledCost
	a.Usage[key] = u
}

func portfolioMeter(b portfolioBasis, h, w, seed int, id, owner string, a *portfolioAnalysis) int64 {
	var total int64
	add := func(service, category, sku, unit, purpose, resource string, quantity int64, cost int64, salt int, known bool) {
		total += cost
		if a == nil {
			return
		}
		var tags map[string]string
		if known && (seed+salt)%19 != 7 {
			tags = map[string]string{}
			if (seed+h+salt)%8 != 0 {
				tags["environment"] = []string{"production", "production", "staging", "development"}[(seed+salt)%4]
				if (seed+salt)%5 != 0 {
					tags["cost-center"] = "CC-" + owner
				}
				tags["application"] = id
				if purpose != "" {
					tags["purpose"] = purpose
				}
			}
		}
		a.record(portfolioFact{portfolioUsage{b.Name, service, sku, unit, quantity, cost}, category, resource, tags})
	}
	base := (int64(b.Amount[h])*int64(w) + 500) / 1000
	capacity := int64(max(1, w*(8+seed%8+h)/100))
	resource := func() string {
		if a == nil {
			return ""
		}
		if strings.HasPrefix(id, "W") {
			return id + "-" + b.ID
		}
		return fmt.Sprintf("%s-%s-%s", owner, id, b.ID)
	}
	switch b.ID {
	case "nebius":
		hours := max(1, (base+137)/275)
		add("GPU Compute", "Compute", "gpu-h100-sxm", "GPU-hour", "", "pool-"+resource(), int64(hours), hours*275, 0, b.HasTags)
	case "pinecone":
		purpose := ""
		if seed%3 != 0 {
			purpose = "rag"
		}
		add("Vector Database", "Databases", "Serverless-Read", "requests", purpose, "", max(1, (base+41)/82)*100000, max(1, (base+41)/82)*82, 0, b.HasTags)
	default:
		add(b.Service, b.Category, b.SKU, "", "", "", 0, base, 0, b.HasTags)
	}
	switch b.ID {
	case "aws", "azure", "gcp":
		blocks := max(1, capacity*int64(2+h)/4)
		sku := []string{"Mirae-Text-S", "Mirae-Reason", "Mirae-Embed"}[seed%3]
		rate := []int64{80, 320, 15}[seed%3]
		add("Model API", "AI and Machine Learning", sku, "tokens", "", "", int64(blocks)*1000000, blocks*rate, 1, true)
		add("Serverless AI", "AI and Machine Learning", "inference-on-demand", "requests", "", "", int64(capacity)*10000, capacity*95, 2, true)
		gpu := []string{"gpu-a100-80gb", "gpu-h100-80gb", "gpu-l40s"}[seed%3]
		price := []int64{195, 345, 99}[seed%3]
		hours := min(int64(2400+seed%1200+h*405), capacity)
		purpose := []string{"inference", "training"}[seed%2]
		add("GPU Instances", "Compute", gpu, "GPU-hour", purpose, "node-"+resource(), int64(hours), hours*price, 3, true)
	}
	return total
}
