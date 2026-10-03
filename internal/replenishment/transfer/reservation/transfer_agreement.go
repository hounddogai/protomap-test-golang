package reservation

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferAgreementStatus where a transfer agreement is in its life cycle.
type TransferAgreementStatus string

const (
	TransferAgreementStatusNew     TransferAgreementStatus = "new"
	TransferAgreementStatusQueued  TransferAgreementStatus = "queued"
	TransferAgreementStatusRunning TransferAgreementStatus = "running"
	TransferAgreementStatusDone    TransferAgreementStatus = "done"
	TransferAgreementStatusFailed  TransferAgreementStatus = "failed"
)

// TransferAgreement is a transfer agreement. Its code is unique within a tenant.
type TransferAgreement struct {
	Code      string
	Title     string
	Version   int
	Aisle     string
	VendorID  string
	Retries   int
	UnitPrice float64
	Tags      []string
	Status    TransferAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TransferAgreement) IsTerminal() bool {
	switch ta.Status {
	case TransferAgreementStatusFailed:
		return true
	}
	return false
}

func (ta *TransferAgreement) CanMoveTo(next TransferAgreementStatus) bool {
	switch ta.Status {
	case TransferAgreementStatusNew:
		switch next {
		case TransferAgreementStatusRunning, TransferAgreementStatusFailed:
			return true
		}
		return false
	case TransferAgreementStatusQueued:
		return next == TransferAgreementStatusDone
	case TransferAgreementStatusRunning:
		return next == TransferAgreementStatusFailed
	case TransferAgreementStatusDone:
		return next == TransferAgreementStatusFailed
	}
	return false
}

func (ta *TransferAgreement) MoveTo(next TransferAgreementStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("transfer agreement %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	ta.Version += 1
	return nil
}

func (ta *TransferAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", ta.Code, ta.Title)
}

func (ta *TransferAgreement) HasTag(tag string) bool {
	for _, candidate := range ta.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (ta *TransferAgreement) EffectiveExposure() float64 {
	return math.Round((float64(ta.Version)+ta.UnitPrice)*100) / 100
}

func (ta *TransferAgreement) Copy() *TransferAgreement {
	return &TransferAgreement{
		Code:      ta.Code,
		Title:     ta.Title,
		Version:   ta.Version,
		Aisle:     ta.Aisle,
		VendorID:  ta.VendorID,
		Retries:   ta.Retries,
		UnitPrice: ta.UnitPrice,
		Tags:      ta.Tags,
		Status:    ta.Status,
	}
}

func (ta *TransferAgreement) GroupKey() string {
	return text.Normalize(ta.Title)
}

// NewTransferAgreement starts a transfer agreement in status new.
func NewTransferAgreement(code string, title string) *TransferAgreement {
	return &TransferAgreement{
		Code:      code,
		Title:     title,
		Version:   0,
		Aisle:     "",
		VendorID:  "",
		Retries:   0,
		UnitPrice: 0.0,
		Tags:      []string{},
		Status:    TransferAgreementStatusNew,
	}
}

// TransferAgreementRule is a rule a transfer agreement must pass. Check returns its problems, or none.
type TransferAgreementRule interface {
	Check(item *TransferAgreement) []string
}

type TransferAgreementCodePrefixRule struct {
	Prefix string
}

var _ TransferAgreementRule = (*TransferAgreementCodePrefixRule)(nil)

func (tacpr *TransferAgreementCodePrefixRule) Check(item *TransferAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tacpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tacpr.Prefix)}
	}
	return []string{}
}

type TransferAgreementTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ TransferAgreementRule = (*TransferAgreementTagsLimitRule)(nil)

func (tatlr *TransferAgreementTagsLimitRule) Check(item *TransferAgreement) []string {
	problems := []string{}
	if len(item.Tags) > tatlr.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), tatlr.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(tatlr.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type TransferAgreementRequiredTitleRule struct {
	Message string
}

var _ TransferAgreementRule = (*TransferAgreementRequiredTitleRule)(nil)

func (tartr *TransferAgreementRequiredTitleRule) Check(item *TransferAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tartr.Message}
	}
	return []string{}
}

// TransferAgreementValidator runs every rule of a transfer agreement.
type TransferAgreementValidator struct {
	Rules []TransferAgreementRule
}

func (tav *TransferAgreementValidator) Validate(item *TransferAgreement) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (tav *TransferAgreementValidator) RequireValid(item *TransferAgreement) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TransferAgreementValidator) ValidateAll(items []*TransferAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferAgreementValidator() *TransferAgreementValidator {
	return &TransferAgreementValidator{
		Rules: []TransferAgreementRule{
			&TransferAgreementCodePrefixRule{Prefix: "ACM"},
			&TransferAgreementTagsLimitRule{MaxCount: 32, Banned: []string{"batched", "weighted", "pending"}},
			&TransferAgreementRequiredTitleRule{Message: "transfer agreement needs a value"},
		},
	}
}

// TransferAgreementStore keeps transfer agreements by code.
type TransferAgreementStore interface {
	Find(code string) (*TransferAgreement, bool)
	Save(item *TransferAgreement)
	Remove(code string) bool
	List() []*TransferAgreement
}

// MemoryTransferAgreementStore keeps records in memory, in the order they were first saved.
type MemoryTransferAgreementStore struct {
	Items map[string]*TransferAgreement
	Order []string
}

var _ TransferAgreementStore = (*MemoryTransferAgreementStore)(nil)

func (m *MemoryTransferAgreementStore) Find(code string) (*TransferAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferAgreementStore) Save(item *TransferAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferAgreementStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryTransferAgreementStore) List() []*TransferAgreement {
	out := []*TransferAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferAgreementStore() TransferAgreementStore {
	return &MemoryTransferAgreementStore{Items: map[string]*TransferAgreement{}, Order: []string{}}
}

// CachedTransferAgreementStore serves reads from a short-lived cache in front of another store.
type CachedTransferAgreementStore struct {
	Inner  TransferAgreementStore
	Cache  *cache.TTLCache[*TransferAgreement]
	Hits   int
	Misses int
}

var _ TransferAgreementStore = (*CachedTransferAgreementStore)(nil)

func (c *CachedTransferAgreementStore) Find(code string) (*TransferAgreement, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedTransferAgreementStore) Save(item *TransferAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferAgreementStore) List() []*TransferAgreement {
	return c.Inner.List()
}

func NewCachedTransferAgreementStore(inner TransferAgreementStore, ttl int, clockValue clock.Clock) TransferAgreementStore {
	return &CachedTransferAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferAgreementQuery selects transfer agreements. Empty fields match all.
type TransferAgreementQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (taq *TransferAgreementQuery) Matches(item *TransferAgreement) bool {
	if taq.Title != "" && text.Normalize(item.Title) != text.Normalize(taq.Title) {
		return false
	}
	if item.UnitPrice < taq.MinUnitPrice {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TransferAgreementQuery) Apply(items []*TransferAgreement) []*TransferAgreement {
	matched := collections.Filter(items, func(candidate *TransferAgreement) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTransferAgreements(store TransferAgreementStore, query *TransferAgreementQuery) []*TransferAgreement {
	return query.Apply(store.List())
}

// TransferAgreementFactor is one step of the transfer agreement calculation.
type TransferAgreementFactor interface {
	Describe() string
	Adjust(item *TransferAgreement, value float64) float64
}

type RoundingTransferAgreementAdjuster struct {
	Step float64
}

var _ TransferAgreementFactor = (*RoundingTransferAgreementAdjuster)(nil)

func (r *RoundingTransferAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferAgreementAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TransferAgreementRetriesOffsetAdjuster struct {
	Weight float64
}

var _ TransferAgreementFactor = (*TransferAgreementRetriesOffsetAdjuster)(nil)

func (taroa *TransferAgreementRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", taroa.Weight)
}

func (taroa *TransferAgreementRetriesOffsetAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	return value + float64(item.Retries)*taroa.Weight
}

type TitleTransferAgreementAdjuster struct {
	Factors map[string]float64
}

var _ TransferAgreementFactor = (*TitleTransferAgreementAdjuster)(nil)

func (ttaa *TitleTransferAgreementAdjuster) Describe() string {
	return "by title"
}

func (ttaa *TitleTransferAgreementAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	factor, ok := ttaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapTransferAgreementAdjuster struct {
	Cap float64
}

var _ TransferAgreementFactor = (*CapTransferAgreementAdjuster)(nil)

func (c *CapTransferAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferAgreementAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTransferAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferAgreementFactor = (*TieredTransferAgreementAdjuster)(nil)

func (ttaa *TieredTransferAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttaa.Bounds))
}

func (ttaa *TieredTransferAgreementAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	for index := range len(ttaa.Bounds) {
		if value <= ttaa.Bounds[index] && index < len(ttaa.Rates) {
			return value * ttaa.Rates[index]
		}
	}
	return value
}

type PercentTransferAgreementAdjuster struct {
	Percent float64
}

var _ TransferAgreementFactor = (*PercentTransferAgreementAdjuster)(nil)

func (p *PercentTransferAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferAgreementAdjuster) Adjust(item *TransferAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TransferAgreementEngine runs the transfer agreement steps in order and keeps a trace of each.
type TransferAgreementEngine struct {
	Steps   []TransferAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TransferAgreementEngine) Compute(item *TransferAgreement) float64 {
	current := item.EffectiveExposure()
	tae.Trace = []string{}
	for index := range len(tae.Steps) {
		step := tae.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tae.Trace = append(tae.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tae.Floor {
		return tae.Floor
	}
	if current > tae.Ceiling {
		return tae.Ceiling
	}
	return current
}

func (tae *TransferAgreementEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TransferAgreementEngine) EvaluateAll(items []*TransferAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Compute(item)
	}
	return results
}

func DefaultTransferAgreementEngine() *TransferAgreementEngine {
	return &TransferAgreementEngine{
		Steps: []TransferAgreementFactor{
			&RoundingTransferAgreementAdjuster{Step: 0.5},
			&TransferAgreementRetriesOffsetAdjuster{Weight: 1.19},
			&TitleTransferAgreementAdjuster{Factors: map[string]float64{"south": 1.13, "online": 0.98}},
			&CapTransferAgreementAdjuster{Cap: 21252.0},
			&TieredTransferAgreementAdjuster{
				Bounds: []float64{1293.0, 2894.0, 6455.0, 7105.0},
				Rates:  []float64{1.08, 0.83, 1.16, 0.98},
			},
			&PercentTransferAgreementAdjuster{Percent: -21.2},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 67258.5,
	}
}

// TransferAgreementReport totals of transfer agreements by title.
type TransferAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TransferAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TransferAgreementReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferAgreementReport(title string, items []*TransferAgreement, clockValue clock.Clock) *TransferAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &TransferAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyTransferAgreement names the band a transfer agreement score falls in.
func ClassifyTransferAgreement(score float64) string {
	if score < 28.6 {
		return "elevated"
	}
	if score < 64.3 {
		return "ok"
	}
	return "critical"
}

func TransferAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TransferAgreementBudgetFit counts how many amounts fit in a budget of 45411.0, in order.
func TransferAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45411.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TransferAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
