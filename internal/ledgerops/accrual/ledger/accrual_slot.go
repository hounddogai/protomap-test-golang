package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualSlotStatus where a accrual slot is in its life cycle.
type AccrualSlotStatus string

const (
	AccrualSlotStatusCreated   AccrualSlotStatus = "created"
	AccrualSlotStatusValidated AccrualSlotStatus = "validated"
	AccrualSlotStatusPublished AccrualSlotStatus = "published"
	AccrualSlotStatusRetired   AccrualSlotStatus = "retired"
)

// AccrualSlot is a accrual slot as the accrual team keeps it.
type AccrualSlot struct {
	Code      string
	Label     string
	Threshold float64
	Brand     string
	Name      string
	Status    AccrualSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualSlot) IsTerminal() bool {
	switch a.Status {
	case AccrualSlotStatusRetired:
		return true
	}
	return false
}

func (a *AccrualSlot) CanMoveTo(next AccrualSlotStatus) bool {
	switch a.Status {
	case AccrualSlotStatusCreated:
		return next == AccrualSlotStatusPublished || next == AccrualSlotStatusRetired
	case AccrualSlotStatusValidated:
		switch next {
		case AccrualSlotStatusPublished:
			return true
		}
		return false
	case AccrualSlotStatusPublished:
		return next == AccrualSlotStatusRetired
	}
	return false
}

func (a *AccrualSlot) MoveTo(next AccrualSlotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual slot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AccrualSlot) MeasuredValue() float64 {
	return a.Threshold
}

func (a *AccrualSlot) Copy() *AccrualSlot {
	return &AccrualSlot{
		Code:      a.Code,
		Label:     a.Label,
		Threshold: a.Threshold,
		Brand:     a.Brand,
		Name:      a.Name,
		Status:    a.Status,
	}
}

func (a *AccrualSlot) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualSlot starts a accrual slot in status created.
func NewAccrualSlot(code string, label string) *AccrualSlot {
	return &AccrualSlot{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		Brand:     "",
		Name:      "",
		Status:    AccrualSlotStatusCreated,
	}
}

// AccrualSlotRule is a rule a accrual slot must pass. Check returns its problems, or none.
type AccrualSlotRule interface {
	Check(item *AccrualSlot) []string
}

type AccrualSlotRequiredCodeRule struct {
	Message string
}

var _ AccrualSlotRule = (*AccrualSlotRequiredCodeRule)(nil)

func (a *AccrualSlotRequiredCodeRule) Check(item *AccrualSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualSlotThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualSlotRule = (*AccrualSlotThresholdRangeRule)(nil)

func (a *AccrualSlotThresholdRangeRule) Check(item *AccrualSlot) []string {
	value := item.Threshold
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualSlotRequiredNameRule struct {
	Message string
}

var _ AccrualSlotRule = (*AccrualSlotRequiredNameRule)(nil)

func (a *AccrualSlotRequiredNameRule) Check(item *AccrualSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualSlotValidator runs every rule of a accrual slot.
type AccrualSlotValidator struct {
	Rules []AccrualSlotRule
}

func (a *AccrualSlotValidator) Validate(item *AccrualSlot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualSlotValidator) RequireValid(item *AccrualSlot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualSlotValidator) ValidateAll(items []*AccrualSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualSlotValidator() *AccrualSlotValidator {
	return &AccrualSlotValidator{
		Rules: []AccrualSlotRule{
			&AccrualSlotRequiredCodeRule{Message: "accrual slot needs a value"},
			&AccrualSlotThresholdRangeRule{Min: 5.7, Max: 1565.3},
			&AccrualSlotRequiredNameRule{Message: "accrual slot needs this field"},
		},
	}
}

// AccrualSlotStore keeps accrual slots by code.
type AccrualSlotStore interface {
	Find(code string) (*AccrualSlot, bool)
	Save(item *AccrualSlot)
	Remove(code string) bool
	List() []*AccrualSlot
}

// MemoryAccrualSlotStore keeps records in memory, in the order they were first saved.
type MemoryAccrualSlotStore struct {
	Items map[string]*AccrualSlot
	Order []string
}

var _ AccrualSlotStore = (*MemoryAccrualSlotStore)(nil)

func (m *MemoryAccrualSlotStore) Find(code string) (*AccrualSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualSlotStore) Save(item *AccrualSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualSlotStore) Remove(code string) bool {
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

func (m *MemoryAccrualSlotStore) List() []*AccrualSlot {
	out := []*AccrualSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualSlotStore() AccrualSlotStore {
	return &MemoryAccrualSlotStore{Items: map[string]*AccrualSlot{}, Order: []string{}}
}

// CachedAccrualSlotStore serves reads from a short-lived cache in front of another store.
type CachedAccrualSlotStore struct {
	Inner  AccrualSlotStore
	Cache  *cache.TTLCache[*AccrualSlot]
	Hits   int
	Misses int
}

var _ AccrualSlotStore = (*CachedAccrualSlotStore)(nil)

func (c *CachedAccrualSlotStore) Find(code string) (*AccrualSlot, bool) {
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

func (c *CachedAccrualSlotStore) Save(item *AccrualSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualSlotStore) List() []*AccrualSlot {
	return c.Inner.List()
}

func NewCachedAccrualSlotStore(inner AccrualSlotStore, ttl int, clockValue clock.Clock) AccrualSlotStore {
	return &CachedAccrualSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualSlot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualSlotQuery selects accrual slots. Empty fields match all.
type AccrualSlotQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (a *AccrualSlotQuery) Matches(item *AccrualSlot) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Threshold < a.MinThreshold {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualSlotQuery) Apply(items []*AccrualSlot) []*AccrualSlot {
	matched := collections.Filter(items, func(candidate *AccrualSlot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualSlots(store AccrualSlotStore, query *AccrualSlotQuery) []*AccrualSlot {
	return query.Apply(store.List())
}

// AccrualSlotModifier is one step of the accrual slot calculation.
type AccrualSlotModifier interface {
	Describe() string
	Adjust(item *AccrualSlot, value float64) float64
}

type LabelAccrualSlotAdjuster struct {
	Factors map[string]float64
}

var _ AccrualSlotModifier = (*LabelAccrualSlotAdjuster)(nil)

func (l *LabelAccrualSlotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAccrualSlotAdjuster) Adjust(item *AccrualSlot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AccrualSlotThresholdOffsetAdjuster struct {
	Weight float64
}

var _ AccrualSlotModifier = (*AccrualSlotThresholdOffsetAdjuster)(nil)

func (a *AccrualSlotThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", a.Weight)
}

func (a *AccrualSlotThresholdOffsetAdjuster) Adjust(item *AccrualSlot, value float64) float64 {
	return value + item.Threshold*a.Weight
}

type PercentAccrualSlotAdjuster struct {
	Percent float64
}

var _ AccrualSlotModifier = (*PercentAccrualSlotAdjuster)(nil)

func (p *PercentAccrualSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualSlotAdjuster) Adjust(item *AccrualSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAccrualSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualSlotModifier = (*FlaggedAccrualSlotAdjuster)(nil)

func (f *FlaggedAccrualSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualSlotAdjuster) Adjust(item *AccrualSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAccrualSlotAdjuster struct {
	Step float64
}

var _ AccrualSlotModifier = (*RoundingAccrualSlotAdjuster)(nil)

func (r *RoundingAccrualSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualSlotAdjuster) Adjust(item *AccrualSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AccrualSlotEngine runs the accrual slot steps in order and keeps a trace of each.
type AccrualSlotEngine struct {
	Steps   []AccrualSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualSlotEngine) Compute(item *AccrualSlot) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualSlotEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualSlotEngine) EvaluateAll(items []*AccrualSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualSlotEngine(flagsValue *flags.Registry) *AccrualSlotEngine {
	return &AccrualSlotEngine{
		Steps: []AccrualSlotModifier{
			&LabelAccrualSlotAdjuster{Factors: map[string]float64{"retail": 1.25, "west": 1.15, "north": 1.21}},
			&AccrualSlotThresholdOffsetAdjuster{Weight: 0.74},
			&PercentAccrualSlotAdjuster{Percent: 4.8},
			&FlaggedAccrualSlotAdjuster{Flags: flagsValue, Flag: "accrual-slot-regional", Percent: 7.8},
			&RoundingAccrualSlotAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 96924.5,
	}
}

// AccrualSlotView how screens and exports show a accrual slot.
type AccrualSlotView struct {
	Code          string
	Label         string
	ThresholdText string
	Brand         string
	Name          string
	StatusLabel   string
}

func ToAccrualSlotView(item *AccrualSlot) *AccrualSlotView {
	return &AccrualSlotView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 80),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Brand:         item.Brand,
		Name:          item.Name,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualSlotViews(items []*AccrualSlot) []*AccrualSlotView {
	views := []*AccrualSlotView{}
	for _, item := range items {
		views = append(views, ToAccrualSlotView(item))
	}
	return views
}

func SumAccrualSlotView(view *AccrualSlotView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedThreshold, nil
}

// AccrualSlotReport totals of accrual slots by label.
type AccrualSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualSlotReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualSlotReport(title string, items []*AccrualSlot, clockValue clock.Clock) *AccrualSlotReport {
	groups := collections.GroupBy(items, func(entry *AccrualSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualSlot) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AccrualSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// AccrualSlotBudgetFit counts how many amounts fit in a budget of 34737.0, in order.
func AccrualSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34737.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
