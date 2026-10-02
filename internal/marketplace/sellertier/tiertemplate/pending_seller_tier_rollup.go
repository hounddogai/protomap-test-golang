package tiertemplate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingSellerTierRollupStatus where a pending seller tier rollup is in its life cycle.
type PendingSellerTierRollupStatus string

const (
	PendingSellerTierRollupStatusPlanned    PendingSellerTierRollupStatus = "planned"
	PendingSellerTierRollupStatusScheduled  PendingSellerTierRollupStatus = "scheduled"
	PendingSellerTierRollupStatusInProgress PendingSellerTierRollupStatus = "in_progress"
	PendingSellerTierRollupStatusCompleted  PendingSellerTierRollupStatus = "completed"
	PendingSellerTierRollupStatusCancelled  PendingSellerTierRollupStatus = "cancelled"
)

// PendingSellerTierRollup is the record of a pending seller tier rollup and its current status.
type PendingSellerTierRollup struct {
	Code      string
	Label     string
	Amount    float64
	Discount  float64
	Notes     string
	Ratio     float64
	Budget    float64
	Visible   bool
	Threshold float64
	Approved  bool
	Status    PendingSellerTierRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingSellerTierRollup) IsTerminal() bool {
	switch p.Status {
	case PendingSellerTierRollupStatusCancelled:
		return true
	}
	return false
}

func (p *PendingSellerTierRollup) CanMoveTo(next PendingSellerTierRollupStatus) bool {
	switch p.Status {
	case PendingSellerTierRollupStatusPlanned:
		return next == PendingSellerTierRollupStatusScheduled || next == PendingSellerTierRollupStatusInProgress
	case PendingSellerTierRollupStatusScheduled:
		return next == PendingSellerTierRollupStatusInProgress
	case PendingSellerTierRollupStatusInProgress:
		return next == PendingSellerTierRollupStatusCompleted || next == PendingSellerTierRollupStatusCancelled
	case PendingSellerTierRollupStatusCompleted:
		switch next {
		case PendingSellerTierRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PendingSellerTierRollup) MoveTo(next PendingSellerTierRollupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending seller tier rollup %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingSellerTierRollup) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingSellerTierRollup) ProjectedExposure() float64 {
	return math.Round((p.Budget-p.Threshold)*100) / 100
}

func (p *PendingSellerTierRollup) Copy() *PendingSellerTierRollup {
	return &PendingSellerTierRollup{
		Code:      p.Code,
		Label:     p.Label,
		Amount:    p.Amount,
		Discount:  p.Discount,
		Notes:     p.Notes,
		Ratio:     p.Ratio,
		Budget:    p.Budget,
		Visible:   p.Visible,
		Threshold: p.Threshold,
		Approved:  p.Approved,
		Status:    p.Status,
	}
}

func (p *PendingSellerTierRollup) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingSellerTierRollup starts a pending seller tier rollup in status planned.
func NewPendingSellerTierRollup(code string, label string) *PendingSellerTierRollup {
	return &PendingSellerTierRollup{
		Code:      code,
		Label:     label,
		Amount:    0.0,
		Discount:  0.0,
		Notes:     "",
		Ratio:     0.0,
		Budget:    0.0,
		Visible:   false,
		Threshold: 0.0,
		Approved:  false,
		Status:    PendingSellerTierRollupStatusPlanned,
	}
}

// PendingSellerTierRollupRule is a rule a pending seller tier rollup must pass. Check returns its problems,
// or none.
type PendingSellerTierRollupRule interface {
	Check(item *PendingSellerTierRollup) []string
}

type PendingSellerTierRollupCodePrefixRule struct {
	Prefix string
}

var _ PendingSellerTierRollupRule = (*PendingSellerTierRollupCodePrefixRule)(nil)

func (p *PendingSellerTierRollupCodePrefixRule) Check(item *PendingSellerTierRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingSellerTierRollupDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PendingSellerTierRollupRule = (*PendingSellerTierRollupDiscountRangeRule)(nil)

func (p *PendingSellerTierRollupDiscountRangeRule) Check(item *PendingSellerTierRollup) []string {
	value := item.Discount
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingSellerTierRollupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PendingSellerTierRollupRule = (*PendingSellerTierRollupBudgetRangeRule)(nil)

func (p *PendingSellerTierRollupBudgetRangeRule) Check(item *PendingSellerTierRollup) []string {
	value := item.Budget
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, p.Max))
	}
	return problems
}

type PendingSellerTierRollupRequiredCodeRule struct {
	Message string
}

var _ PendingSellerTierRollupRule = (*PendingSellerTierRollupRequiredCodeRule)(nil)

func (p *PendingSellerTierRollupRequiredCodeRule) Check(item *PendingSellerTierRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingSellerTierRollupValidator runs every rule of a pending seller tier rollup.
type PendingSellerTierRollupValidator struct {
	Rules []PendingSellerTierRollupRule
}

func (p *PendingSellerTierRollupValidator) Validate(item *PendingSellerTierRollup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingSellerTierRollupValidator) RequireValid(item *PendingSellerTierRollup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingSellerTierRollupValidator) ValidateAll(items []*PendingSellerTierRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingSellerTierRollupValidator() *PendingSellerTierRollupValidator {
	return &PendingSellerTierRollupValidator{
		Rules: []PendingSellerTierRollupRule{
			&PendingSellerTierRollupCodePrefixRule{Prefix: "Q"},
			&PendingSellerTierRollupDiscountRangeRule{Min: 7.3, Max: 3357.2},
			&PendingSellerTierRollupBudgetRangeRule{Min: 5.9, Max: 4979.4},
			&PendingSellerTierRollupRequiredCodeRule{Message: "pending seller tier rollup needs this field"},
		},
	}
}

// PendingSellerTierRollupStore keeps pending seller tier rollups by code.
type PendingSellerTierRollupStore interface {
	Find(code string) (*PendingSellerTierRollup, bool)
	Save(item *PendingSellerTierRollup)
	Remove(code string) bool
	List() []*PendingSellerTierRollup
}

// MemoryPendingSellerTierRollupStore keeps records in memory, in the order they were first saved.
type MemoryPendingSellerTierRollupStore struct {
	Items map[string]*PendingSellerTierRollup
	Order []string
}

var _ PendingSellerTierRollupStore = (*MemoryPendingSellerTierRollupStore)(nil)

func (m *MemoryPendingSellerTierRollupStore) Find(code string) (*PendingSellerTierRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingSellerTierRollupStore) Save(item *PendingSellerTierRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingSellerTierRollupStore) Remove(code string) bool {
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

func (m *MemoryPendingSellerTierRollupStore) List() []*PendingSellerTierRollup {
	out := []*PendingSellerTierRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingSellerTierRollupStore() PendingSellerTierRollupStore {
	return &MemoryPendingSellerTierRollupStore{Items: map[string]*PendingSellerTierRollup{}, Order: []string{}}
}

// CachedPendingSellerTierRollupStore serves reads from a short-lived cache in front of another store.
type CachedPendingSellerTierRollupStore struct {
	Inner  PendingSellerTierRollupStore
	Cache  *cache.TTLCache[*PendingSellerTierRollup]
	Hits   int
	Misses int
}

var _ PendingSellerTierRollupStore = (*CachedPendingSellerTierRollupStore)(nil)

func (c *CachedPendingSellerTierRollupStore) Find(code string) (*PendingSellerTierRollup, bool) {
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

func (c *CachedPendingSellerTierRollupStore) Save(item *PendingSellerTierRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingSellerTierRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingSellerTierRollupStore) List() []*PendingSellerTierRollup {
	return c.Inner.List()
}

func NewCachedPendingSellerTierRollupStore(inner PendingSellerTierRollupStore, ttl int, clockValue clock.Clock) PendingSellerTierRollupStore {
	return &CachedPendingSellerTierRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingSellerTierRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingSellerTierRollupQuery selects pending seller tier rollups. Empty fields match all.
type PendingSellerTierRollupQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (p *PendingSellerTierRollupQuery) Matches(item *PendingSellerTierRollup) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Threshold < p.MinThreshold {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingSellerTierRollupQuery) Apply(items []*PendingSellerTierRollup) []*PendingSellerTierRollup {
	matched := collections.Filter(items, func(candidate *PendingSellerTierRollup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingSellerTierRollups(store PendingSellerTierRollupStore, query *PendingSellerTierRollupQuery) []*PendingSellerTierRollup {
	return query.Apply(store.List())
}

// PendingSellerTierRollupFactor is one step of the pending seller tier rollup calculation.
type PendingSellerTierRollupFactor interface {
	Describe() string
	Adjust(item *PendingSellerTierRollup, value float64) float64
}

type PercentPendingSellerTierRollupAdjuster struct {
	Percent float64
}

var _ PendingSellerTierRollupFactor = (*PercentPendingSellerTierRollupAdjuster)(nil)

func (p *PercentPendingSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingSellerTierRollupAdjuster) Adjust(item *PendingSellerTierRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelPendingSellerTierRollupAdjuster struct {
	Factors map[string]float64
}

var _ PendingSellerTierRollupFactor = (*LabelPendingSellerTierRollupAdjuster)(nil)

func (l *LabelPendingSellerTierRollupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingSellerTierRollupAdjuster) Adjust(item *PendingSellerTierRollup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPendingSellerTierRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingSellerTierRollupFactor = (*TieredPendingSellerTierRollupAdjuster)(nil)

func (tpstra *TieredPendingSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpstra.Bounds))
}

func (tpstra *TieredPendingSellerTierRollupAdjuster) Adjust(item *PendingSellerTierRollup, value float64) float64 {
	for index := range len(tpstra.Bounds) {
		if value <= tpstra.Bounds[index] && index < len(tpstra.Rates) {
			return value * tpstra.Rates[index]
		}
	}
	return value
}

type RoundingPendingSellerTierRollupAdjuster struct {
	Step float64
}

var _ PendingSellerTierRollupFactor = (*RoundingPendingSellerTierRollupAdjuster)(nil)

func (r *RoundingPendingSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingSellerTierRollupAdjuster) Adjust(item *PendingSellerTierRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPendingSellerTierRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingSellerTierRollupFactor = (*FlaggedPendingSellerTierRollupAdjuster)(nil)

func (f *FlaggedPendingSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingSellerTierRollupAdjuster) Adjust(item *PendingSellerTierRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PendingSellerTierRollupEngine runs the pending seller tier rollup steps in order and keeps a trace of each.
type PendingSellerTierRollupEngine struct {
	Steps   []PendingSellerTierRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingSellerTierRollupEngine) Evaluate(item *PendingSellerTierRollup) float64 {
	current := item.ProjectedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingSellerTierRollupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingSellerTierRollupEngine) EvaluateAll(items []*PendingSellerTierRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingSellerTierRollupEngine(flagsValue *flags.Registry) *PendingSellerTierRollupEngine {
	return &PendingSellerTierRollupEngine{
		Steps: []PendingSellerTierRollupFactor{
			&PercentPendingSellerTierRollupAdjuster{Percent: 13.3},
			&LabelPendingSellerTierRollupAdjuster{
				Factors: map[string]float64{"west": 1.23, "retail": 1.2, "north": 1.39},
			},
			&TieredPendingSellerTierRollupAdjuster{
				Bounds: []float64{3231.0, 6235.0, 9821.0},
				Rates:  []float64{0.87, 1.03, 0.8},
			},
			&RoundingPendingSellerTierRollupAdjuster{Step: 0.1},
			&FlaggedPendingSellerTierRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-seller-tier-rollup-pending",
				Percent: 2.9,
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 58832.7,
	}
}

// PendingSellerTierRollupReport totals of pending seller tier rollups by label.
type PendingSellerTierRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingSellerTierRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingSellerTierRollupReport) Render() string {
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

func BuildPendingSellerTierRollupReport(title string, items []*PendingSellerTierRollup, clockValue clock.Clock) *PendingSellerTierRollupReport {
	groups := collections.GroupBy(items, func(entry *PendingSellerTierRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingSellerTierRollup) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingSellerTierRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingSellerTierRollupWorkflow moves pending seller tier rollups through their life cycle and keeps a
// journal of what it did.
type PendingSellerTierRollupWorkflow struct {
	Store     PendingSellerTierRollupStore
	Validator *PendingSellerTierRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingSellerTierRollupEngine
}

func (p *PendingSellerTierRollupWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingSellerTierRollupWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending seller tier rollup %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingSellerTierRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PendingSellerTierRollupWorkflow) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending seller tier rollup %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingSellerTierRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PendingSellerTierRollupWorkflow) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending seller tier rollup %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingSellerTierRollupWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingSellerTierRollupWorkflow(store PendingSellerTierRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingSellerTierRollupWorkflow {
	return &PendingSellerTierRollupWorkflow{
		Store:     store,
		Validator: DefaultPendingSellerTierRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingSellerTierRollupEngine(flagsValue),
	}
}

func MergePendingSellerTierRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePendingSellerTierRollup runs the default retry policy against a probe that succeeds late.
func ProbePendingSellerTierRollup() int {
	policy := retry.DefaultPolicy("pending-seller-tier-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PendingSellerTierRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
