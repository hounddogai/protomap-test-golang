package draft

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldBatchStatus where a payout hold batch is in its life cycle.
type PayoutHoldBatchStatus string

const (
	PayoutHoldBatchStatusPlanned    PayoutHoldBatchStatus = "planned"
	PayoutHoldBatchStatusScheduled  PayoutHoldBatchStatus = "scheduled"
	PayoutHoldBatchStatusInProgress PayoutHoldBatchStatus = "in_progress"
	PayoutHoldBatchStatusCompleted  PayoutHoldBatchStatus = "completed"
	PayoutHoldBatchStatusCancelled  PayoutHoldBatchStatus = "cancelled"
)

// PayoutHoldBatch is a payout hold batch. Its code is unique within a tenant.
type PayoutHoldBatch struct {
	Code       string
	Label      string
	Ratio      float64
	MarginRate float64
	CreatedAt  int
	Cost       float64
	Weight     float64
	Checksum   string
	Margin     float64
	Status     PayoutHoldBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldBatch) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldBatchStatusCancelled:
		return true
	}
	return false
}

func (p *PayoutHoldBatch) CanMoveTo(next PayoutHoldBatchStatus) bool {
	switch p.Status {
	case PayoutHoldBatchStatusPlanned:
		switch next {
		case PayoutHoldBatchStatusInProgress:
			return true
		}
		return false
	case PayoutHoldBatchStatusScheduled:
		switch next {
		case PayoutHoldBatchStatusCompleted, PayoutHoldBatchStatusCancelled:
			return true
		}
		return false
	case PayoutHoldBatchStatusInProgress:
		switch next {
		case PayoutHoldBatchStatusCompleted:
			return true
		}
		return false
	case PayoutHoldBatchStatusCompleted:
		return next == PayoutHoldBatchStatusCancelled
	}
	return false
}

func (p *PayoutHoldBatch) MoveTo(next PayoutHoldBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "payout hold batch", p.Code)
}

func (p *PayoutHoldBatch) WeightedExposure() float64 {
	return math.Round((p.Margin+p.Weight)*100) / 100
}

func (p *PayoutHoldBatch) Copy() *PayoutHoldBatch {
	return &PayoutHoldBatch{
		Code:       p.Code,
		Label:      p.Label,
		Ratio:      p.Ratio,
		MarginRate: p.MarginRate,
		CreatedAt:  p.CreatedAt,
		Cost:       p.Cost,
		Weight:     p.Weight,
		Checksum:   p.Checksum,
		Margin:     p.Margin,
		Status:     p.Status,
	}
}

func (p *PayoutHoldBatch) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldBatch starts a payout hold batch in status planned.
func NewPayoutHoldBatch(code string, label string) *PayoutHoldBatch {
	return &PayoutHoldBatch{
		Code:       code,
		Label:      label,
		Ratio:      0.0,
		MarginRate: 0.0,
		CreatedAt:  0,
		Cost:       0.0,
		Weight:     0.0,
		Checksum:   "",
		Margin:     0.0,
		Status:     PayoutHoldBatchStatusPlanned,
	}
}

// PayoutHoldBatchRule is a rule a payout hold batch must pass. Check returns its problems, or none.
type PayoutHoldBatchRule interface {
	Check(item *PayoutHoldBatch) []string
}

type PayoutHoldBatchLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchLabelLengthRule)(nil)

func (p *PayoutHoldBatchLabelLengthRule) Check(item *PayoutHoldBatch) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldBatchAllowedLabelRule struct {
	Allowed []string
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchAllowedLabelRule)(nil)

func (p *PayoutHoldBatchAllowedLabelRule) Check(item *PayoutHoldBatch) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type PayoutHoldBatchCostRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchCostRangeRule)(nil)

func (p *PayoutHoldBatchCostRangeRule) Check(item *PayoutHoldBatch) []string {
	value := item.Cost
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldBatchCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchCodeLengthRule)(nil)

func (p *PayoutHoldBatchCodeLengthRule) Check(item *PayoutHoldBatch) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldBatchRequiredChecksumRule struct {
	Message string
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchRequiredChecksumRule)(nil)

func (p *PayoutHoldBatchRequiredChecksumRule) Check(item *PayoutHoldBatch) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldBatchRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldBatchRule = (*PayoutHoldBatchRatioRangeRule)(nil)

func (p *PayoutHoldBatchRatioRangeRule) Check(item *PayoutHoldBatch) []string {
	value := item.Ratio
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PayoutHoldBatchValidator runs every rule of a payout hold batch.
type PayoutHoldBatchValidator struct {
	Rules []PayoutHoldBatchRule
}

func (p *PayoutHoldBatchValidator) Validate(item *PayoutHoldBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldBatchValidator) RequireValid(item *PayoutHoldBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldBatchValidator) ValidateAll(items []*PayoutHoldBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldBatchValidator() *PayoutHoldBatchValidator {
	return &PayoutHoldBatchValidator{
		Rules: []PayoutHoldBatchRule{
			&PayoutHoldBatchLabelLengthRule{MaxLength: 16},
			&PayoutHoldBatchAllowedLabelRule{Allowed: []string{}},
			&PayoutHoldBatchCostRangeRule{Min: 5.2, Max: 3509.4},
			&PayoutHoldBatchCodeLengthRule{MaxLength: 255},
			&PayoutHoldBatchRequiredChecksumRule{Message: "payout hold batch needs this field"},
			&PayoutHoldBatchRatioRangeRule{Min: 7.3, Max: 4461.7},
		},
	}
}

// PayoutHoldBatchStore keeps payout hold batches by code.
type PayoutHoldBatchStore interface {
	Find(code string) (*PayoutHoldBatch, bool)
	Save(item *PayoutHoldBatch)
	Remove(code string) bool
	List() []*PayoutHoldBatch
}

// MemoryPayoutHoldBatchStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldBatchStore struct {
	Items map[string]*PayoutHoldBatch
	Order []string
}

var _ PayoutHoldBatchStore = (*MemoryPayoutHoldBatchStore)(nil)

func (m *MemoryPayoutHoldBatchStore) Find(code string) (*PayoutHoldBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldBatchStore) Save(item *PayoutHoldBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldBatchStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldBatchStore) List() []*PayoutHoldBatch {
	out := []*PayoutHoldBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldBatchStore() PayoutHoldBatchStore {
	return &MemoryPayoutHoldBatchStore{Items: map[string]*PayoutHoldBatch{}, Order: []string{}}
}

// CachedPayoutHoldBatchStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldBatchStore struct {
	Inner  PayoutHoldBatchStore
	Cache  *cache.TTLCache[*PayoutHoldBatch]
	Hits   int
	Misses int
}

var _ PayoutHoldBatchStore = (*CachedPayoutHoldBatchStore)(nil)

func (c *CachedPayoutHoldBatchStore) Find(code string) (*PayoutHoldBatch, bool) {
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

func (c *CachedPayoutHoldBatchStore) Save(item *PayoutHoldBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldBatchStore) List() []*PayoutHoldBatch {
	return c.Inner.List()
}

func NewCachedPayoutHoldBatchStore(inner PayoutHoldBatchStore, ttl int, clockValue clock.Clock) PayoutHoldBatchStore {
	return &CachedPayoutHoldBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldBatchQuery selects payout hold batches. Empty fields match all.
type PayoutHoldBatchQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldBatchQuery) Matches(item *PayoutHoldBatch) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldBatchQuery) Apply(items []*PayoutHoldBatch) []*PayoutHoldBatch {
	matched := collections.Filter(items, func(candidate *PayoutHoldBatch) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldBatches(store PayoutHoldBatchStore, query *PayoutHoldBatchQuery) []*PayoutHoldBatch {
	return query.Apply(store.List())
}

// PayoutHoldBatchAdjuster is one step of the payout hold batch calculation.
type PayoutHoldBatchAdjuster interface {
	Describe() string
	Adjust(item *PayoutHoldBatch, value float64) float64
}

type TieredPayoutHoldBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldBatchAdjuster = (*TieredPayoutHoldBatchAdjuster)(nil)

func (tphba *TieredPayoutHoldBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphba.Bounds))
}

func (tphba *TieredPayoutHoldBatchAdjuster) Adjust(item *PayoutHoldBatch, value float64) float64 {
	for index := range len(tphba.Bounds) {
		if value <= tphba.Bounds[index] && index < len(tphba.Rates) {
			return value * tphba.Rates[index]
		}
	}
	return value
}

type FlaggedPayoutHoldBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldBatchAdjuster = (*FlaggedPayoutHoldBatchAdjuster)(nil)

func (f *FlaggedPayoutHoldBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldBatchAdjuster) Adjust(item *PayoutHoldBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPayoutHoldBatchAdjuster struct {
	Step float64
}

var _ PayoutHoldBatchAdjuster = (*RoundingPayoutHoldBatchAdjuster)(nil)

func (r *RoundingPayoutHoldBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldBatchAdjuster) Adjust(item *PayoutHoldBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPayoutHoldBatchAdjuster struct {
	Percent float64
}

var _ PayoutHoldBatchAdjuster = (*PercentPayoutHoldBatchAdjuster)(nil)

func (p *PercentPayoutHoldBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldBatchAdjuster) Adjust(item *PayoutHoldBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPayoutHoldBatchAdjuster struct {
	Cap float64
}

var _ PayoutHoldBatchAdjuster = (*CapPayoutHoldBatchAdjuster)(nil)

func (c *CapPayoutHoldBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldBatchAdjuster) Adjust(item *PayoutHoldBatch, value float64) float64 {
	return min(value, c.Cap)
}

// PayoutHoldBatchEngine runs the payout hold batch steps in order and keeps a trace of each.
type PayoutHoldBatchEngine struct {
	Steps   []PayoutHoldBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldBatchEngine) Price(item *PayoutHoldBatch) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldBatchEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldBatchEngine) EvaluateAll(items []*PayoutHoldBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPayoutHoldBatchEngine(flagsValue *flags.Registry) *PayoutHoldBatchEngine {
	return &PayoutHoldBatchEngine{
		Steps: []PayoutHoldBatchAdjuster{
			&TieredPayoutHoldBatchAdjuster{Bounds: []float64{3240.0, 4393.0}, Rates: []float64{1.18, 0.95}},
			&FlaggedPayoutHoldBatchAdjuster{Flags: flagsValue, Flag: "payout-hold-batch-legacy", Percent: 1.6},
			&RoundingPayoutHoldBatchAdjuster{Step: 5.0},
			&PercentPayoutHoldBatchAdjuster{Percent: 13.0},
			&CapPayoutHoldBatchAdjuster{Cap: 15469.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 84099.0,
	}
}

// PayoutHoldBatchReport totals of payout hold batches by label.
type PayoutHoldBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldBatchReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldBatchReport(title string, items []*PayoutHoldBatch, clockValue clock.Clock) *PayoutHoldBatchReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldBatch) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergePayoutHoldBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PayoutHoldBatchBudgetFit counts how many amounts fit in a budget of 94157.0, in order.
func PayoutHoldBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94157.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
