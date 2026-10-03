package slot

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

// LenientMarkdownLedgerStatus where a lenient markdown ledger is in its life cycle.
type LenientMarkdownLedgerStatus string

const (
	LenientMarkdownLedgerStatusIdle     LenientMarkdownLedgerStatus = "idle"
	LenientMarkdownLedgerStatusWarming  LenientMarkdownLedgerStatus = "warming"
	LenientMarkdownLedgerStatusReady    LenientMarkdownLedgerStatus = "ready"
	LenientMarkdownLedgerStatusDraining LenientMarkdownLedgerStatus = "draining"
	LenientMarkdownLedgerStatusStopped  LenientMarkdownLedgerStatus = "stopped"
)

// LenientMarkdownLedger is a lenient markdown ledger. Its code is unique within a tenant.
type LenientMarkdownLedger struct {
	Code         string
	Name         string
	Rate         float64
	ReorderPoint int
	WindowDays   int
	Channel      string
	Notes        string
	Archived     bool
	Status       LenientMarkdownLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientMarkdownLedger) IsTerminal() bool {
	switch l.Status {
	case LenientMarkdownLedgerStatusStopped:
		return true
	}
	return false
}

func (l *LenientMarkdownLedger) CanMoveTo(next LenientMarkdownLedgerStatus) bool {
	switch l.Status {
	case LenientMarkdownLedgerStatusIdle:
		switch next {
		case LenientMarkdownLedgerStatusWarming:
			return true
		}
		return false
	case LenientMarkdownLedgerStatusWarming:
		switch next {
		case LenientMarkdownLedgerStatusStopped:
			return true
		}
		return false
	case LenientMarkdownLedgerStatusReady:
		return next == LenientMarkdownLedgerStatusDraining || next == LenientMarkdownLedgerStatusStopped
	case LenientMarkdownLedgerStatusDraining:
		return next == LenientMarkdownLedgerStatusStopped
	}
	return false
}

func (l *LenientMarkdownLedger) MoveTo(next LenientMarkdownLedgerStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient markdown ledger %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientMarkdownLedger) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LenientMarkdownLedger) EffectiveLoad() float64 {
	return math.Round(l.Rate*float64(l.ReorderPoint)*100) / 100
}

func (l *LenientMarkdownLedger) Copy() *LenientMarkdownLedger {
	return &LenientMarkdownLedger{
		Code:         l.Code,
		Name:         l.Name,
		Rate:         l.Rate,
		ReorderPoint: l.ReorderPoint,
		WindowDays:   l.WindowDays,
		Channel:      l.Channel,
		Notes:        l.Notes,
		Archived:     l.Archived,
		Status:       l.Status,
	}
}

func (l *LenientMarkdownLedger) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLenientMarkdownLedger starts a lenient markdown ledger in status idle.
func NewLenientMarkdownLedger(code string, name string) *LenientMarkdownLedger {
	return &LenientMarkdownLedger{
		Code:         code,
		Name:         name,
		Rate:         0.0,
		ReorderPoint: 0,
		WindowDays:   0,
		Channel:      "",
		Notes:        "",
		Archived:     false,
		Status:       LenientMarkdownLedgerStatusIdle,
	}
}

// LenientMarkdownLedgerRule is a rule a lenient markdown ledger must pass. Check returns its problems, or
// none.
type LenientMarkdownLedgerRule interface {
	Check(item *LenientMarkdownLedger) []string
}

type LenientMarkdownLedgerRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientMarkdownLedgerRule = (*LenientMarkdownLedgerRateRangeRule)(nil)

func (l *LenientMarkdownLedgerRateRangeRule) Check(item *LenientMarkdownLedger) []string {
	value := item.Rate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientMarkdownLedgerRequiredCodeRule struct {
	Message string
}

var _ LenientMarkdownLedgerRule = (*LenientMarkdownLedgerRequiredCodeRule)(nil)

func (l *LenientMarkdownLedgerRequiredCodeRule) Check(item *LenientMarkdownLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientMarkdownLedgerArchivedGuardRule struct {
	Limit float64
}

var _ LenientMarkdownLedgerRule = (*LenientMarkdownLedgerArchivedGuardRule)(nil)

func (l *LenientMarkdownLedgerArchivedGuardRule) Check(item *LenientMarkdownLedger) []string {
	if item.Archived && item.Rate > l.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while archived", item.Rate, l.Limit)}
	}
	return []string{}
}

type LenientMarkdownLedgerReorderPointRangeRule struct {
	Min int
	Max int
}

var _ LenientMarkdownLedgerRule = (*LenientMarkdownLedgerReorderPointRangeRule)(nil)

func (l *LenientMarkdownLedgerReorderPointRangeRule) Check(item *LenientMarkdownLedger) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, l.Max))
	}
	return problems
}

// LenientMarkdownLedgerValidator runs every rule of a lenient markdown ledger.
type LenientMarkdownLedgerValidator struct {
	Rules []LenientMarkdownLedgerRule
}

func (l *LenientMarkdownLedgerValidator) Validate(item *LenientMarkdownLedger) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientMarkdownLedgerValidator) RequireValid(item *LenientMarkdownLedger) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientMarkdownLedgerValidator) ValidateAll(items []*LenientMarkdownLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientMarkdownLedgerValidator() *LenientMarkdownLedgerValidator {
	return &LenientMarkdownLedgerValidator{
		Rules: []LenientMarkdownLedgerRule{
			&LenientMarkdownLedgerRateRangeRule{Min: 5.5, Max: 2357.0},
			&LenientMarkdownLedgerRequiredCodeRule{Message: "lenient markdown ledger needs this field"},
			&LenientMarkdownLedgerArchivedGuardRule{Limit: 2.2},
			&LenientMarkdownLedgerReorderPointRangeRule{Min: 32, Max: 255},
		},
	}
}

// LenientMarkdownLedgerStore keeps lenient markdown ledgers by code.
type LenientMarkdownLedgerStore interface {
	Find(code string) (*LenientMarkdownLedger, bool)
	Save(item *LenientMarkdownLedger)
	Remove(code string) bool
	List() []*LenientMarkdownLedger
}

// MemoryLenientMarkdownLedgerStore keeps records in memory, in the order they were first saved.
type MemoryLenientMarkdownLedgerStore struct {
	Items map[string]*LenientMarkdownLedger
	Order []string
}

var _ LenientMarkdownLedgerStore = (*MemoryLenientMarkdownLedgerStore)(nil)

func (m *MemoryLenientMarkdownLedgerStore) Find(code string) (*LenientMarkdownLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientMarkdownLedgerStore) Save(item *LenientMarkdownLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientMarkdownLedgerStore) Remove(code string) bool {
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

func (m *MemoryLenientMarkdownLedgerStore) List() []*LenientMarkdownLedger {
	out := []*LenientMarkdownLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientMarkdownLedgerStore() LenientMarkdownLedgerStore {
	return &MemoryLenientMarkdownLedgerStore{Items: map[string]*LenientMarkdownLedger{}, Order: []string{}}
}

// CachedLenientMarkdownLedgerStore serves reads from a short-lived cache in front of another store.
type CachedLenientMarkdownLedgerStore struct {
	Inner  LenientMarkdownLedgerStore
	Cache  *cache.TTLCache[*LenientMarkdownLedger]
	Hits   int
	Misses int
}

var _ LenientMarkdownLedgerStore = (*CachedLenientMarkdownLedgerStore)(nil)

func (c *CachedLenientMarkdownLedgerStore) Find(code string) (*LenientMarkdownLedger, bool) {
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

func (c *CachedLenientMarkdownLedgerStore) Save(item *LenientMarkdownLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientMarkdownLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientMarkdownLedgerStore) List() []*LenientMarkdownLedger {
	return c.Inner.List()
}

func NewCachedLenientMarkdownLedgerStore(inner LenientMarkdownLedgerStore, ttl int, clockValue clock.Clock) LenientMarkdownLedgerStore {
	return &CachedLenientMarkdownLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientMarkdownLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientMarkdownLedgerQuery selects lenient markdown ledgers. Empty fields match all.
type LenientMarkdownLedgerQuery struct {
	Channel         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *LenientMarkdownLedgerQuery) Matches(item *LenientMarkdownLedger) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientMarkdownLedgerQuery) Apply(items []*LenientMarkdownLedger) []*LenientMarkdownLedger {
	matched := collections.Filter(items, func(candidate *LenientMarkdownLedger) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientMarkdownLedgers(store LenientMarkdownLedgerStore, query *LenientMarkdownLedgerQuery) []*LenientMarkdownLedger {
	return query.Apply(store.List())
}

// LenientMarkdownLedgerStep is one step of the lenient markdown ledger calculation.
type LenientMarkdownLedgerStep interface {
	Describe() string
	Adjust(item *LenientMarkdownLedger, value float64) float64
}

type LenientMarkdownLedgerReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ LenientMarkdownLedgerStep = (*LenientMarkdownLedgerReorderPointOffsetAdjuster)(nil)

func (l *LenientMarkdownLedgerReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", l.Weight)
}

func (l *LenientMarkdownLedgerReorderPointOffsetAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	return value + float64(item.ReorderPoint)*l.Weight
}

type FlaggedLenientMarkdownLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientMarkdownLedgerStep = (*FlaggedLenientMarkdownLedgerAdjuster)(nil)

func (f *FlaggedLenientMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientMarkdownLedgerAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelLenientMarkdownLedgerAdjuster struct {
	Factors map[string]float64
}

var _ LenientMarkdownLedgerStep = (*ChannelLenientMarkdownLedgerAdjuster)(nil)

func (c *ChannelLenientMarkdownLedgerAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLenientMarkdownLedgerAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientMarkdownLedgerAdjuster struct {
	Minimum float64
}

var _ LenientMarkdownLedgerStep = (*MinimumLenientMarkdownLedgerAdjuster)(nil)

func (m *MinimumLenientMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientMarkdownLedgerAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingLenientMarkdownLedgerAdjuster struct {
	Step float64
}

var _ LenientMarkdownLedgerStep = (*RoundingLenientMarkdownLedgerAdjuster)(nil)

func (r *RoundingLenientMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientMarkdownLedgerAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLenientMarkdownLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientMarkdownLedgerStep = (*TieredLenientMarkdownLedgerAdjuster)(nil)

func (tlmla *TieredLenientMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlmla.Bounds))
}

func (tlmla *TieredLenientMarkdownLedgerAdjuster) Adjust(item *LenientMarkdownLedger, value float64) float64 {
	for index := range len(tlmla.Bounds) {
		if value <= tlmla.Bounds[index] && index < len(tlmla.Rates) {
			return value * tlmla.Rates[index]
		}
	}
	return value
}

// LenientMarkdownLedgerEngine runs the lenient markdown ledger steps in order and keeps a trace of each.
type LenientMarkdownLedgerEngine struct {
	Steps   []LenientMarkdownLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientMarkdownLedgerEngine) Evaluate(item *LenientMarkdownLedger) float64 {
	current := item.EffectiveLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientMarkdownLedgerEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientMarkdownLedgerEngine) EvaluateAll(items []*LenientMarkdownLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientMarkdownLedgerEngine(flagsValue *flags.Registry) *LenientMarkdownLedgerEngine {
	return &LenientMarkdownLedgerEngine{
		Steps: []LenientMarkdownLedgerStep{
			&LenientMarkdownLedgerReorderPointOffsetAdjuster{Weight: 0.43},
			&FlaggedLenientMarkdownLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-markdown-ledger-batched",
				Percent: -0.6,
			},
			&ChannelLenientMarkdownLedgerAdjuster{Factors: map[string]float64{"south": 0.81, "retail": 1.01}},
			&MinimumLenientMarkdownLedgerAdjuster{Minimum: 11.6},
			&RoundingLenientMarkdownLedgerAdjuster{Step: 1.0},
			&TieredLenientMarkdownLedgerAdjuster{
				Bounds: []float64{3019.0, 7990.0, 9332.0},
				Rates:  []float64{1.06, 0.94, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 98177.1,
	}
}

// LenientMarkdownLedgerReport totals of lenient markdown ledgers by channel.
type LenientMarkdownLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientMarkdownLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientMarkdownLedgerReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientMarkdownLedgerReport(title string, items []*LenientMarkdownLedger, clockValue clock.Clock) *LenientMarkdownLedgerReport {
	groups := collections.GroupBy(items, func(entry *LenientMarkdownLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientMarkdownLedger) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientMarkdownLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientMarkdownLedgerBudgetFit counts how many amounts fit in a budget of 70492.0, in order.
func LenientMarkdownLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70492.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLenientMarkdownLedger names the band a lenient markdown ledger score falls in.
func ClassifyLenientMarkdownLedger(score float64) string {
	if score < 25.2 {
		return "critical"
	}
	if score < 32.4 {
		return "ok"
	}
	return "high"
}
