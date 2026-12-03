package vmhistory

import "errors"

const (
	SkipNotCollected    = "not_collected"
	SkipUnlabelled      = "unlabelled"
	SkipUnitDiffers     = "unit_differs"
	SkipIntervalDiffers = "interval_differs"
	SkipAssetUnknown    = "asset_unknown"
	SkipNotFormed       = "not_formed"

	maxGapIntervals = 3
)

type Translated struct {
	Facts   []Fact
	Skipped map[string]int
	Unknown []string
}

func (t *Translated) skip(reason string) {
	if t.Skipped == nil {
		t.Skipped = map[string]int{}
	}
	t.Skipped[reason]++
}

func InventoryFacts(items []SourceAsset, records []int) Translated {
	out := Translated{}
	for index, item := range items {
		stated := Asset{ID: item.ID, Kind: item.Kind, Created: item.Created.UTC().Round(0), Revision: 1, Origins: []Origin{{Collection: "c", Artifact: "a"}}}
		if uuidForm(item.InstanceUUID) {
			stated.InstanceUUID = item.InstanceUUID
		}
		if _, _, formed := assetForm(stated); !formed || index >= len(records) {
			out.skip(SkipNotFormed)
			continue
		}
		stated.Origins = nil
		out.Facts = append(out.Facts, Fact{Record: records[index], Asset: &stated})
	}
	return out
}

func (r *Registry) kindsOf(workspaceID, name string, items []SourceSample) map[string]AssetKind {
	kinds := map[string]AssetKind{}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return kinds
	}
	for _, item := range items {
		if held := home.assets[item.Asset]; held != nil {
			kinds[item.Asset] = held.spec.Kind
		}
	}
	return kinds
}

func (r *Registry) collectedLabel(item SourceSample) bool {
	for _, kind := range []AssetKind{Host, VM} {
		if label, err := r.Label(kind, item.Counter, item.Unit); err == nil && label.Collected {
			return true
		}
	}
	return false
}

func counterID(item SourceSample) string {
	if item.Instance == "" {
		return item.Asset + ":" + item.Counter
	}
	return item.Asset + ":" + item.Counter + ":" + item.Instance
}

func (r *Registry) counterOf(kind AssetKind, item SourceSample) (Counter, string) {
	label, err := r.Label(kind, item.Counter, item.Unit)
	switch {
	case errors.Is(err, ErrRejected):
		return Counter{}, SkipUnitDiffers
	case err != nil:
		return Counter{}, SkipUnlabelled
	case !label.Collected:
		return Counter{}, SkipNotCollected
	case item.Interval != label.Interval:
		return Counter{}, SkipIntervalDiffers
	}
	gap := min(r.limits.MaxGap, maxGapIntervals*label.Interval)
	stated := Counter{ID: counterID(item), Asset: item.Asset, Unit: label.Unit, MaxGap: gap, Quantity: Quantity(label.Quantity), Kind: CounterKind(label.Kind),
		Role: Role(label.Role), Interval: label.Interval}
	if !validID(stated.ID) || !stated.formed(r.limits) {
		return Counter{}, SkipNotFormed
	}
	return stated, ""
}

func (r *Registry) SampleFacts(workspaceID, name string, items []SourceSample, records []int) (Translated, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || len(records) != len(items) {
		return Translated{}, ErrInvalid
	}
	kinds := r.kindsOf(workspaceID, name, items)
	out := Translated{}
	series := map[string]*Series{}
	seen := map[string]map[int64]bool{}
	unknown := map[string]bool{}
	for index, item := range items {
		kind, known := kinds[item.Asset]
		if !known && !r.collectedLabel(item) {
			out.skip(SkipNotCollected)
			continue
		}
		if !known {
			out.skip(SkipAssetUnknown)
			if !unknown[item.Asset] {
				unknown[item.Asset] = true
				out.Unknown = append(out.Unknown, item.Asset)
			}
			continue
		}
		stated, reason := r.counterOf(kind, item)
		if reason != "" {
			out.skip(reason)
			continue
		}
		at := item.At.UTC().Round(0)
		if !instant(at) || !stated.aligned(at) || seen[stated.ID][at.Unix()] {
			out.skip(SkipNotFormed)
			continue
		}
		held := series[stated.ID]
		if held == nil {
			out.Facts = append(out.Facts, Fact{Record: records[index], Counter: &stated})
			held = &Series{Counter: stated.ID}
			series[stated.ID] = held
			seen[stated.ID] = map[int64]bool{}
			out.Facts = append(out.Facts, Fact{Series: held})
		}
		seen[stated.ID][at.Unix()] = true
		held.Samples = append(held.Samples, Sample{At: at.Unix(), Value: item.Value, Generation: 1, Revision: 1, Record: records[index]})
	}
	return out, nil
}
