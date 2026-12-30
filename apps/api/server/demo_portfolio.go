package server

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

var portfolioPeriods = []string{"2025-11", "2025-12", "2026-01", "2026-02"}

type portfolioBasis struct {
	Service, Category, SKU string
	HasTags                bool
	ID, Name               string
	Amount                 [4]int
}

var portfolioCatalog = sync.OnceValues(func() ([]portfolioBasis, error) {
	out := []portfolioBasis{}
	for _, p := range demoload.FocusProfiles() {
		if !eligibleCycle(p.ID) {
			continue
		}
		item := portfolioBasis{ID: p.ID, Name: p.Name}
		for j, period := range portfolioPeriods {
			d, err := p.SampleMonth(period)
			if err != nil {
				return nil, err
			}
			line, err := allocateReceipt(p, period, cycleReceipt{p.Account(), p.ID, period, p.Version, cycleDigest(p.Columns()), d}, "auto")
			if err != nil || line.Cost <= 0 {
				return nil, errSimulation
			}
			item.Amount[j] = line.Cost
			for k, c := range p.Columns() {
				switch c.Name {
				case "ServiceName":
					item.Service = d.Rows[0][k]
				case "ServiceCategory":
					item.Category = d.Rows[0][k]
				case "SkuId":
					item.SKU = d.Rows[0][k]
				case "Tags":
					item.HasTags = true
				}
			}
		}
		out = append(out, item)
	}
	if len(out) != 19 {
		return nil, errSimulation
	}
	return out, nil
})

type portfolioMoney struct {
	Cost, Prior, Budget, Charge, Margin, Transfer int64
}

func (m *portfolioMoney) add(a portfolioMoney) {
	m.Cost += a.Cost
	m.Prior += a.Prior
	m.Budget += a.Budget
	m.Charge += a.Charge
	m.Margin += a.Margin
	m.Transfer += a.Transfer
}

type portfolioUnit struct {
	ID, Name, Division string
}
type portfolioRow struct {
	portfolioMoney
	portfolioUnit
	Status, Manager, Document string
	Services, Contracts, Rate int
}
type portfolioService struct {
	portfolioMoney
	ID, Name, Owner, Provider, Account, Contract string
}
type portfolioView struct {
	Directory *directoryOptions        `json:",omitempty"`
	Applied   map[string]appliedPolicy `json:",omitempty"`
	Managed   map[string]bool          `json:",omitempty"`
	Internal  *internalStatus          `json:",omitempty"`
	Saved     *scopeBook               `json:",omitempty"`
	portfolioReport
	Analysis                             portfolioAnalysis
	Profile, Month, Role                 string
	Revision, Total, Matches, Page, Size int
	Summary                              portfolioMoney
	States                               map[string]int
	Rows                                 []portfolioRow
	Units                                []portfolioUnit
	Providers                            []portfolioService
	Assignments                          []portfolioService
	Detail                               *portfolioRow
	Lines                                []portfolioService
}
type portfolioQuery struct {
	Documents                                               bool
	Provider, Account, Service, Customer                    string
	Slice                                                   bool
	Sources                                                 bool
	Profile, Month, Scope, ID, Search, State, Manager, Sort string
	Page                                                    int
}

var portfolioProfiles = []string{"msp", "single_enterprise", "group", "personal"}
var portfolioTeams = []string{"Commerce", "Payments", "Growth", "Core API", "Cloud Ops", "Data Lab", "Mobile", "Customer Care", "Design", "Security", "Finance", "People",
	"Marketplace", "Fulfillment", "Loyalty", "Data Platform", "SRE", "Developer Tools", "Web", "Personalization", "CRM", "Audit", "Procurement", "Legal",
	"ML Platform", "Search", "AI Safety", "Model Training", "AI Research", "Vision",
	"Treasury", "Fraud Detection", "Risk Analytics", "Compliance", "Card Services", "Accounting",
	"Edge Networks", "Data Centers", "Cloud Security", "Storage", "Connectivity", "Business Continuity",
	"Supply Chain", "Factories", "IoT", "Quality", "Robotics", "Planning"}
var portfolioDivisions = []string{"Business", "Engineering", "Experience", "Operations", "Intelligence", "Financial", "Infrastructure", "Industrial"}

func portfolioDivision(j int) string {
	if j < 24 {
		return portfolioDivisions[j%12/3]
	}
	return portfolioDivisions[j/6]
}

var portfolioAffiliates = []string{"Mirae Retail", "Mirae Logistics", "Mirae Mobility", "Mirae Foods", "Mirae Digital", "Mirae Energy", "Mirae Capital", "Mirae Networks"}
var portfolioApps = func() []string {
	a := []string{"Storefront", "Payment Gateway", "Campaigns", "API Platform", "Observability", "Data Warehouse", "Mobile App", "Helpdesk", "Design Studio", "Identity", "ERP", "HR Portal", "Shared DNS", "Shared DNS", "Shared DNS", "Shared Analytics", "Shared Analytics", "Shared Analytics"}
	for len(a) < 96 {
		j := len(a)
		team := portfolioTeams[j%48]
		if j < 48 {
			a = append(a, team+" Platform")
		} else {
			a = append(a, team+" Insights")
		}
	}
	return a
}()

func portfolioCustomer(n int) string {
	first := []string{"Arbor", "Beacon", "Cedar", "Dawn", "Elm", "Fern", "Grove", "Halo", "Indigo", "Jade"}
	second := []string{"Bay", "Hills", "Valley", "Harbor", "Light", "Peak", "Fields", "Point", "North", "Stone"}
	sector := []string{"Retail", "Bank", "Labs", "Media", "Logistics", "Travel", "Energy", "Health", "Networks", "Systems"}
	i := n - 1
	return first[i%10] + " " + second[i/10%10] + " " + sector[i/100]
}
func portfolioUnits(profile, role string) []portfolioUnit {
	var a []portfolioUnit
	switch profile {
	case "msp":
		for n := 1; n <= 1000; n++ {
			a = append(a, portfolioUnit{fmt.Sprintf("C%04d", n), portfolioCustomer(n), ""})
		}
	case "single_enterprise":
		for j, name := range portfolioTeams {
			if role == "division" && portfolioDivision(j) != "Business" || role == "team" && j != 0 {
				continue
			}
			a = append(a, portfolioUnit{fmt.Sprintf("T%02d", j+1), name, portfolioDivision(j)})
		}
	case "group":
		for j, name := range portfolioAffiliates {
			a = append(a, portfolioUnit{fmt.Sprintf("G%02d", j+1), name, "Mirae Group"})
		}
	case "personal":
		for j, name := range []string{"Production", "Sandbox", "Studio"} {
			a = append(a, portfolioUnit{fmt.Sprintf("A%02d", j+1), name, ""})
		}
	}
	return a
}
func portfolioRole(actor string) string {
	switch actor {
	case SampleAdmin:
		return "all"
	case SampleAdmin2:
		return "division"
	case SampleAdmin3:
		return "team"
	}
	return ""
}
func portfolioOwner(j int, month string, mapping portfolioMapping) string {
	if month == cyclePeriods[1] && mapping.Owners[j] != "" {
		return mapping.Owners[j]
	}
	return fmt.Sprintf("T%02d", portfolioDefaultTeam(j)+1)
}
func portfolioDefaultTeam(j int) int {
	if j < 18 {
		return j % 12
	}
	if j < 48 {
		return j
	}
	return j % 48
}
func portfolioRows(profile string, month int, u portfolioUnit, mapping portfolioMapping, basis []portfolioBasis, analysis *portfolioAnalysis) (portfolioRow, []portfolioService) {
	n := 0
	fmt.Sscanf(u.ID[1:], "%d", &n)
	row := portfolioRow{portfolioUnit: u, Status: "issued"}
	lines := []portfolioService{}
	emit := func(j int, id, name string, weight func(int) int) {
		b := basis[j%len(basis)]
		if analysis != nil && analysis.collect != nil {
			analysis.collect(b, j, id, name, weight)
			return
		}
		money := portfolioMoney{}
		for h := 0; h <= month; h++ {
			w := weight(h)
			if w <= 0 {
				continue
			}
			var a *portfolioAnalysis
			if h == month {
				a = analysis
			}
			seed := n*23 + j*7
			if profile == "single_enterprise" {
				seed = j * 7
			}
			value := portfolioMeter(b, h, w, seed, id, u.ID, a)
			if analysis != nil {
				analysis.History[h].Cost += value
			}
			if h == month {
				money.Cost = value
				money.Charge = value
			}
			if h == month-1 {
				money.Prior = value
			}
		}
		if money.Cost == 0 && money.Prior == 0 {
			return
		}
		amount := money.Cost
		contract := ""
		if profile == "msp" {
			contract = fmt.Sprintf("%s-%02d", u.ID, len(lines)%row.Contracts+1)
			money.Margin = (amount*int64(row.Rate) + 50) / 100
			money.Charge += money.Margin
		}
		if profile == "group" {
			money.Transfer = (amount*15 + 50) / 100
		}
		row.portfolioMoney.add(money)
		lines = append(lines, portfolioService{money, id, name, u.ID, b.ID, u.ID + "-" + b.ID, contract})
	}
	switch profile {
	case "msp":
		row.Manager = fmt.Sprintf("OPS-%02d", 1+(n-1)%10)
		row.Rate = 6 + n%10
		row.Contracts = 1 + n%3
		for j := 0; j < 4+n%5; j++ {
			k := (n*7 + j*3) % len(basis)
			base := 50 + (n*17+j*23)%260
			emit(k, basis[k].ID, basis[k].Name, func(h int) int {
				if h == 3 && n%23 == 0 {
					return base * 8
				}
				return base * (80 + 5*h + (j+n+h*3)%17) / 25
			})
		}
		if month == 3 {
			switch {
			case n%53 == 0:
				row.Status = "mapping"
			case n%37 == 0:
				row.Status = "contract"
			case n%23 == 0:
				row.Status = "review"
			case n%7 == 0:
				row.Status = "ready"
			}
		}
	case "single_enterprise":
		for j, name := range portfolioApps {
			for k := 0; k < 3; k++ {
				emit(j*3+k, fmt.Sprintf("W%02d", j+1), name, func(h int) int {
					if portfolioOwner(j, portfolioPeriods[h], mapping) != u.ID {
						return 0
					}
					factor := 75 + h*9 + (j*13+h*3)%24
					if j >= 24 && j < 30 && h >= 2 {
						factor *= 2
					}
					return (90 + j%9*23) * factor * 10
				})
			}
		}
		row.Budget = 62500000 + 18750000*int64(n%5)
	case "group", "personal":
		count := 9
		if profile == "personal" {
			count = 4
		}
		for j := 0; j < count; j++ {
			k := (n*3 + j) % len(basis)
			emit(k, basis[k].ID, basis[k].Name, func(h int) int {
				if profile == "personal" {
					return 12 + n*4 + j + h
				}
				return (125 + n*17 + j*8) * (84 + h*8 + (n+j)%16) * 10
			})
		}
		row.Budget = 150000000 + 12000000*int64(n)
		if profile == "personal" {
			row.Budget = 3500 + 1400*int64(n)
		}
	}
	if profile != "msp" {
		row.Status = "normal"
		if row.Cost > row.Budget {
			row.Status = "over"
		}
	}
	for _, line := range lines {
		if line.Cost > 0 {
			row.Services++
		}
	}
	if profile == "msp" && row.Status == "issued" || profile != "msp" && month < 3 {
		row.Document = portfolioPeriods[month] + "-" + u.ID
	}
	return row, lines
}
func portfolioRead(q portfolioQuery, actor string, mapping portfolioMapping) (portfolioView, error) {
	role := portfolioRole(actor)
	v := portfolioView{Role: role, Profile: q.Profile, Month: q.Month, Page: q.Page, Size: 20, States: map[string]int{}, Rows: []portfolioRow{}}
	month := slices.Index(portfolioPeriods, q.Month)
	if role == "" || role != "all" && q.Profile != "single_enterprise" {
		return v, errPortfolioDenied
	}
	if month < 0 || !slices.Contains(portfolioProfiles, q.Profile) || q.Page < 1 || q.Page > 50 || len(q.Search) > 100 || !slices.Contains([]string{"", "cost", "name", "growth", "id"}, q.Sort) {
		return v, errSimulation
	}
	basis, err := portfolioCatalog()
	if err != nil {
		return v, err
	}
	enterprise := q.Profile == "single_enterprise"
	if enterprise {
		v.Size = len(portfolioTeams)
	}
	if enterprise && role == "all" {
		v.Revision = mapping.Revision
	}
	v.Analysis = newPortfolioAnalysis(month)
	units := portfolioUnits(q.Profile, role)
	if q.Profile != "msp" {
		v.Units = units
	}
	providers := map[string]portfolioService{}
	apps := map[string]portfolioService{}
	results := []portfolioRow{}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	for _, u := range units {
		if q.Scope != "" && u.Division != q.Scope && u.ID != q.Scope {
			continue
		}
		var analysis *portfolioAnalysis
		if q.ID == "" || q.ID == u.ID {
			analysis = &v.Analysis
		}
		row, lines := portfolioRows(q.Profile, month, u, mapping, basis, analysis)
		v.Total++
		v.Summary.add(row.portfolioMoney)
		v.States[row.Status]++
		if q.ID == row.ID {
			v.Detail = &row
			v.Lines = lines
		}
		if q.ID == "" || q.ID == u.ID {
			for _, line := range lines {
				b := providers[line.Provider]
				b.ID = line.Provider
				b.portfolioMoney.add(line.portfolioMoney)
				providers[line.Provider] = b
				if enterprise {
					x := apps[line.ID]
					x.ID = line.ID
					x.Name = line.Name
					if line.Cost > 0 {
						x.Owner = u.ID
					}
					x.portfolioMoney.add(line.portfolioMoney)
					apps[line.ID] = x
				}
			}
		}
		if q.Manager != "" && row.Manager != q.Manager || q.State != "" && q.State != row.Status || !strings.Contains(strings.ToLower(u.ID+" "+u.Name+" "+u.Division+" "+row.Document), search) {
			continue
		}
		results = append(results, row)
	}
	if v.Total == 0 || q.ID != "" && v.Detail == nil {
		return v, errPortfolioDenied
	}
	v.Analysis.finish()
	for _, item := range basis {
		if b, ok := providers[item.ID]; ok {
			b.Name = item.Name
			v.Providers = append(v.Providers, b)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(apps)) {
		v.Assignments = append(v.Assignments, apps[id])
	}
	slices.SortStableFunc(v.Providers, func(a, b portfolioService) int { return cmp.Compare(b.Cost, a.Cost) })
	v.paginate(q, results)
	return v, nil
}
func (v *portfolioView) paginate(q portfolioQuery, results []portfolioRow) {
	slices.SortStableFunc(results, func(a, b portfolioRow) int {
		switch q.Sort {
		case "cost":
			return cmp.Compare(b.Cost, a.Cost)
		case "growth":
			return cmp.Compare(b.Cost-b.Prior, a.Cost-a.Prior)
		case "name":
			return strings.Compare(a.Name, b.Name)
		case "id":
			return strings.Compare(a.ID, b.ID)
		}
		order := []string{"mapping", "contract", "review", "over", "ready", "normal", "issued"}
		return slices.Index(order, a.Status) - slices.Index(order, b.Status)
	})
	v.Matches = len(results)
	from := min((q.Page-1)*v.Size, len(results))
	v.Rows = results[from:min(from+v.Size, len(results))]
}
