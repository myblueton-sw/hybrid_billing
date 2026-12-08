package intake

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type counted struct {
	kind     KeyKind
	document string
	source   string
	key      string
	row      row
	artifact string
}

type recordKey struct {
	kind     KeyKind
	document string
	key      string
}

type picture struct {
	missing     []string
	blockers    []Blocker
	behind      []string
	same        []string
	staging     int
	records     []counted
	sums        map[string]*exact
	content     string
	attribution string
}

func (a *artifact) live() bool {
	return a.state == Sealed && (a.original == nil || a.original.state == Sealed)
}

func (a *artifact) carries() bool {
	return a.spec.Role == Derived || a.spec.Holds != AwaitingExtraction
}

type policy struct {
	behind bool
	same   bool
}

func (l Limits) policy() policy { return policy{behind: !l.AllowBehind, same: !l.AllowSameBytes} }

func (l Limits) Recorded(off []string) Limits {
	l.AllowBehind, l.AllowSameBytes = false, false
	for _, name := range off {
		switch name {
		case PolicyBehind:
			l.AllowBehind = true
		case PolicySameBytes:
			l.AllowSameBytes = true
		}
	}
	return l
}

func (p policy) off() []string {
	var out []string
	if !p.behind {
		out = append(out, PolicyBehind)
	}
	if !p.same {
		out = append(out, PolicySameBytes)
	}
	return out
}

func (s *subject) picture(profile decimal.Profile, rules policy) picture {
	var pic picture
	type readable struct {
		doc  *document
		from *artifact
	}
	var readables []readable
	bytes := map[string]map[string]bool{}
	for _, doc := range s.documents {
		var counting uint64
		for _, a := range doc.artifacts {
			if a.state == Staging {
				pic.staging++
			}
			if !a.live() {
				continue
			}
			if a.unavailable {
				pic.missing = append(pic.missing, doc.id)
			}
			if a.spec.Revision > counting {
				counting = a.spec.Revision
			}
			if bytes[a.spec.Bytes] == nil {
				bytes[a.spec.Bytes] = map[string]bool{}
			}
			bytes[a.spec.Bytes][doc.id] = true
		}
		if counting < doc.highest {
			pic.behind = append(pic.behind, doc.id)
		}
		if counting == 0 {
			continue
		}
		var from *artifact
		differ := false
		for _, a := range doc.artifacts {
			if !a.live() || a.spec.Revision != counting || !a.carries() {
				continue
			}
			if from == nil {
				from = a
				continue
			}
			if a.digest != from.digest {
				differ = true
			}
			if a.sequence < from.sequence {
				from = a
			}
		}
		switch {
		case from == nil:
			pic.blockers = append(pic.blockers, Blocker{What: Unreadable, Document: doc.id})
		case differ:
			pic.blockers = append(pic.blockers, Blocker{What: InConflict, Document: doc.id})
		default:
			readables = append(readables, readable{doc, from})
		}
	}
	sort.Strings(pic.behind)
	for _, documents := range bytes {
		ids := make([]string, 0, len(documents))
		for id := range documents {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for first := 0; first < len(ids); first++ {
			for second := first + 1; second < len(ids); second++ {
				pic.same = append(pic.same, ids[first]+"+"+ids[second])
			}
		}
	}
	sort.Strings(pic.same)
	seen := map[string]bool{}
	unique := pic.same[:0]
	for _, pair := range pic.same {
		if !seen[pair] {
			seen[pair] = true
			unique = append(unique, pair)
		}
	}
	pic.same = unique
	sort.Strings(pic.missing)
	for index, id := range pic.missing {
		if index == 0 || pic.missing[index-1] != id {
			pic.blockers = append(pic.blockers, Blocker{What: BytesMissing, Document: id})
		}
	}
	if rules.behind {
		for _, id := range pic.behind {
			pic.blockers = append(pic.blockers, Blocker{What: DocumentBehind, Document: id})
		}
	}
	if rules.same {
		for _, pair := range pic.same {
			first, second, _ := strings.Cut(pair, "+")
			pic.blockers = append(pic.blockers, Blocker{What: SameBytesTwice, Document: first, HeldBy: second})
		}
	}
	sort.Slice(readables, func(i, j int) bool { return readables[i].from.sequence < readables[j].from.sequence })
	placed := map[recordKey]int{}
	conflicted := map[string]bool{}
	for _, read := range readables {
		for key, held := range read.from.rows {
			at := recordKey{kind: read.doc.kind, key: key}
			if read.doc.kind == LocatorKeys {
				at.document = read.doc.id
			}
			if index, taken := placed[at]; taken {
				if !pic.records[index].row.same(held) && !conflicted[key] {
					conflicted[key] = true
					pic.blockers = append(pic.blockers, Blocker{What: KeyConflict, Document: read.doc.id, Key: key, HeldBy: pic.records[index].source})
				}
				continue
			}
			placed[at] = len(pic.records)
			pic.records = append(pic.records, counted{kind: at.kind, document: at.document, source: read.doc.id, key: key, row: held, artifact: read.from.spec.ID})
		}
	}
	pic.sums = map[string]*exact{}
	for _, record := range pic.records {
		sum := pic.sums[record.row.currency]
		if sum == nil {
			sum = newExact()
			pic.sums[record.row.currency] = sum
		}
		sum.add(record.row.amount)
	}
	for currency, sum := range pic.sums {
		value, scale := sum.reduced()
		if _, err := decimal.New(profile, value, scale); err != nil {
			pic.blockers = append(pic.blockers, Blocker{What: SumOutside, Currency: currency})
		}
	}
	sortBlockers(pic.blockers)
	sort.Slice(pic.records, func(i, j int) bool {
		a, b := pic.records[i], pic.records[j]
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		if a.document != b.document {
			return a.document < b.document
		}
		return a.key < b.key
	})
	content, attribution := sha256.New(), sha256.New()
	for _, record := range pic.records {
		for _, field := range []string{string(record.kind), record.document, record.key, record.row.amount.String(), record.row.currency, record.row.digest} {
			put(content, field)
			put(attribution, field)
		}
		putEntry(content, record.row.entry)
		putEntry(attribution, record.row.entry)
		put(attribution, record.artifact)
	}
	pic.content = hex.EncodeToString(content.Sum(nil))
	pic.attribution = hex.EncodeToString(attribution.Sum(nil))
	return pic
}

func ContentDigest(records []ManifestRecord) string {
	sorted := append([]ManifestRecord(nil), records...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Document != b.Document {
			return a.Document < b.Document
		}
		return a.Key < b.Key
	})
	h := sha256.New()
	for _, record := range sorted {
		for _, field := range []string{string(record.Kind), record.Document, record.Key, record.Amount, record.Currency, record.Digest} {
			put(h, field)
		}
		putEntry(h, record.Entry)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (r *Registry) listed(items []string) Listed {
	shown := items
	if len(shown) > r.limits.Listed {
		shown = shown[:r.limits.Listed]
	}
	return Listed{Total: len(items), Items: append([]string(nil), shown...)}
}

func (r *Registry) bounded(blockers []Blocker) []Blocker {
	shown := blockers
	if len(shown) > r.limits.Listed {
		shown = shown[:r.limits.Listed]
	}
	return append([]Blocker(nil), shown...)
}

func (s *subject) current(profile decimal.Profile, rules policy) picture {
	if s.cache == nil {
		made := s.picture(profile, rules)
		s.cache = &made
	}
	return *s.cache
}

func sortBlockers(blockers []Blocker) {
	sort.Slice(blockers, func(i, j int) bool {
		a, b := blockers[i], blockers[j]
		if a.What != b.What {
			return a.What < b.What
		}
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		if a.Currency != b.Currency {
			return a.Currency < b.Currency
		}
		if a.Document != b.Document {
			return a.Document < b.Document
		}
		return a.Collection < b.Collection
	})
}

func (r *Registry) wouldRefuse(sub *subject, pic picture) string {
	var latest *manifest
	if len(sub.manifests) > 0 {
		latest = sub.manifests[len(sub.manifests)-1]
	}
	switch {
	case len(pic.blockers) > 0:
		return RefuseBlocked
	case latest != nil && latest.view.Attribution == pic.attribution:
		return RefuseNone
	case latest != nil && sub.unavailable(latest):
		return RefuseUnavailable
	case len(pic.records) == 0 && latest == nil:
		return RefuseEmptyFirst
	case len(sub.manifests)-sub.evicted >= r.limits.Manifests:
		return RefuseManifestLimit
	}
	return RefuseNone
}

func (r *Registry) subjectOf(at Subject) (*workspace, *subject) {
	ws := r.locked(at.WorkspaceID)
	if ws == nil {
		return nil, nil
	}
	sub := ws.subjects[at]
	if sub == nil {
		ws.mu.Unlock()
		return nil, nil
	}
	return ws, sub
}

func (r *Registry) Publish(at Subject, expected uint64) (Published, error) {
	now, ok := r.now()
	if !ok || !at.valid() {
		return Published{}, ErrInvalid
	}
	if at.Purpose == PurposeVMHistory {
		return Published{}, ErrRejected
	}
	ws, sub, pic, err := r.checked(at)
	if err != nil {
		return Published{}, err
	}
	defer ws.mu.Unlock()
	refusal := r.wouldRefuse(sub, pic)
	if refusal == RefuseBlocked {
		return Published{Blockers: r.bounded(pic.blockers), BlockerTotal: len(pic.blockers)}, ErrRejected
	}
	if len(sub.manifests) > 0 {
		if latest := sub.manifests[len(sub.manifests)-1]; latest.view.Attribution == pic.attribution {
			return Published{Number: latest.view.Number}, nil
		}
	}
	if expected != uint64(len(sub.manifests)) {
		return Published{}, ErrConflict
	}
	switch refusal {
	case RefuseUnavailable:
		return Published{}, ErrUnavailable
	case RefuseEmptyFirst:
		return Published{}, ErrRejected
	case RefuseManifestLimit:
		return Published{}, ErrLimit
	}
	made := &manifest{sums: texts(pic.sums), records: make([]ManifestRecord, len(pic.records))}
	for index, record := range pic.records {
		made.records[index] = ManifestRecord{Kind: record.kind, Document: record.document, Key: record.key, Amount: record.row.amount.String(),
			Currency: record.row.currency, Digest: record.row.digest, Artifact: record.artifact, Locator: record.row.locator, Entry: record.row.entry}
	}
	made.view = ManifestView{Subject: at, Number: expected + 1, Records: len(pic.records), Content: pic.content, Attribution: pic.attribution,
		Staging: pic.staging, Behind: r.listed(pic.behind), SameBytes: r.listed(pic.same), BlockingOff: r.limits.policy().off(), At: now,
		Evaluation: evaluationOf(ws, pic.records)}
	if len(sub.manifests) > 0 {
		sub.manifests[len(sub.manifests)-1].superseded = now
	}
	sub.manifests = append(sub.manifests, made)
	if err := r.note(Op{Kind: OpPublish, At: now, Subject: &at, Expected: expected, Content: pic.content, Attribution: pic.attribution}); err != nil {
		return Published{}, err
	}
	return Published{Number: made.view.Number, Written: true}, nil
}

func (r *Registry) Status(at Subject) (StatusView, error) {
	if _, ok := r.now(); !ok || !at.valid() {
		return StatusView{}, ErrInvalid
	}
	ws, sub, pic, err := r.checked(at)
	if err != nil {
		return StatusView{}, err
	}
	defer ws.mu.Unlock()
	view := StatusView{Latest: uint64(len(sub.manifests)), Blockers: r.bounded(pic.blockers), BlockerTotal: len(pic.blockers),
		Staging: pic.staging, Behind: r.listed(pic.behind), SameBytes: r.listed(pic.same), WouldRefuse: r.wouldRefuse(sub, pic), BlockingOff: r.limits.policy().off(),
		BytesUnavailable: len(sub.missingArtifacts())}
	if len(sub.manifests) > 0 {
		view.OriginalsUnavailable = sub.unavailable(sub.manifests[len(sub.manifests)-1])
	}
	switch {
	case len(pic.blockers) > 0:
		view.Differs = Blocked
	case len(sub.manifests) == 0:
		if len(pic.records) > 0 {
			view.Differs = DiffersContent
		}
	default:
		latest := sub.manifests[len(sub.manifests)-1].view
		if latest.Content != pic.content {
			view.Differs = DiffersContent
		} else if latest.Attribution != pic.attribution {
			view.Differs = DiffersAttribution
		}
	}
	return view, nil
}

func (r *Registry) manifest(at Subject, number uint64) (*workspace, *manifest, error) {
	if !at.valid() || number < 1 {
		return nil, nil, ErrInvalid
	}
	ws, sub := r.subjectOf(at)
	if sub == nil {
		return nil, nil, ErrNotFound
	}
	if number > uint64(len(sub.manifests)) {
		ws.mu.Unlock()
		return nil, nil, ErrNotFound
	}
	held := sub.manifests[number-1]
	if held.gone {
		ws.mu.Unlock()
		return nil, held, ErrEvicted
	}
	if sub.unavailable(held) {
		copied := *held
		copied.view.OriginalsUnavailable = true
		return ws, &copied, nil
	}
	return ws, held, nil
}

func (s *subject) missingArtifacts() map[string]bool {
	out := map[string]bool{}
	for _, doc := range s.documents {
		for _, a := range doc.artifacts {
			if a.unavailable || a.original != nil && a.original.unavailable {
				out[a.spec.ID] = true
			}
		}
	}
	return out
}

func (s *subject) unavailable(m *manifest) bool {
	missing := s.missingArtifacts()
	if len(missing) == 0 {
		return false
	}
	for _, record := range m.records {
		if missing[record.Artifact] {
			return true
		}
	}
	return false
}

func (r *Registry) Manifest(at Subject, number uint64) (ManifestView, error) {
	if _, ok := r.now(); !ok {
		return ManifestView{}, ErrInvalid
	}
	ws, held, err := r.manifest(at, number)
	if held != nil && err != nil {
		return held.view, err
	}
	if err != nil {
		return ManifestView{}, err
	}
	defer ws.mu.Unlock()
	view := held.view
	view.Sums = make(map[string]string, len(held.sums))
	for currency, sum := range held.sums {
		view.Sums[currency] = sum
	}
	view.Behind.Items = append([]string(nil), view.Behind.Items...)
	view.BlockingOff = append([]string(nil), view.BlockingOff...)
	view.SameBytes.Items = append([]string(nil), view.SameBytes.Items...)
	view.Evaluation = append([]string(nil), view.Evaluation...)
	return view, nil
}

func (r *Registry) Records(at Subject, number uint64, after, limit int) ([]ManifestRecord, error) {
	if _, ok := r.now(); !ok || after < 0 || limit < 1 || limit > r.limits.Page {
		return nil, ErrInvalid
	}
	ws, held, err := r.manifest(at, number)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	if after >= len(held.records) {
		return nil, nil
	}
	end := len(held.records)
	if limit < end-after {
		end = after + limit
	}
	return append([]ManifestRecord(nil), held.records[after:end]...), nil
}
