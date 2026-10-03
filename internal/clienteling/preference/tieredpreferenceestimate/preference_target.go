package tieredpreferenceestimate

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

// PreferenceTargetStatus where a preference target is in its life cycle.
type PreferenceTargetStatus string

const (
	PreferenceTargetStatusPlanned    PreferenceTargetStatus = "planned"
	PreferenceTargetStatusScheduled  PreferenceTargetStatus = "scheduled"
	PreferenceTargetStatusInProgress PreferenceTargetStatus = "in_progress"
	PreferenceTargetStatusCompleted  PreferenceTargetStatus = "completed"
	PreferenceTargetStatusCancelled  PreferenceTargetStatus = "cancelled"
)

// PreferenceTarget is a preference target as the preference team keeps it.
type PreferenceTarget struct {
	Code         string
	Label        string
	ContactEmail string
	StoreID      string
	Ratio        float64
	BasketSize   int
	Status       PreferenceTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceTarget) IsTerminal() bool {
	switch p.Status {
	case PreferenceTargetStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceTarget) CanMoveTo(next PreferenceTargetStatus) bool {
	switch p.Status {
	case PreferenceTargetStatusPlanned:
		switch next {
		case PreferenceTargetStatusCompleted:
			return true
		}
		return false
	case PreferenceTargetStatusScheduled:
		switch next {
		case PreferenceTargetStatusCompleted, PreferenceTargetStatusCancelled:
			return true
		}
		return false
	case PreferenceTargetStatusInProgress:
		return next == PreferenceTargetStatusCompleted || next == PreferenceTargetStatusCancelled
	case PreferenceTargetStatusCompleted:
		return next == PreferenceTargetStatusCancelled
	}
	return false
}

func (p *PreferenceTarget) MoveTo(next PreferenceTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceTarget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PreferenceTarget) EffectiveVolume() float64 {
	return math.Round(p.Ratio*float64(p.BasketSize)*100) / 100
}

func (p *PreferenceTarget) Copy() *PreferenceTarget {
	return &PreferenceTarget{
		Code:         p.Code,
		Label:        p.Label,
		ContactEmail: p.ContactEmail,
		StoreID:      p.StoreID,
		Ratio:        p.Ratio,
		BasketSize:   p.BasketSize,
		Status:       p.Status,
	}
}

func (p *PreferenceTarget) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPreferenceTarget starts a preference target in status planned.
func NewPreferenceTarget(code string, label string) *PreferenceTarget {
	return &PreferenceTarget{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		StoreID:      "",
		Ratio:        0.0,
		BasketSize:   0,
		Status:       PreferenceTargetStatusPlanned,
	}
}

// PreferenceTargetRule is a rule a preference target must pass. Check returns its problems, or none.
type PreferenceTargetRule interface {
	Check(item *PreferenceTarget) []string
}

type PreferenceTargetRequiredLabelRule struct {
	Message string
}

var _ PreferenceTargetRule = (*PreferenceTargetRequiredLabelRule)(nil)

func (p *PreferenceTargetRequiredLabelRule) Check(item *PreferenceTarget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceTargetRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceTargetRule = (*PreferenceTargetRatioRangeRule)(nil)

func (p *PreferenceTargetRatioRangeRule) Check(item *PreferenceTarget) []string {
	value := item.Ratio
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceTargetBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PreferenceTargetRule = (*PreferenceTargetBasketSizeRangeRule)(nil)

func (p *PreferenceTargetBasketSizeRangeRule) Check(item *PreferenceTarget) []string {
	value := item.BasketSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceTargetRequiredCodeRule struct {
	Message string
}

var _ PreferenceTargetRule = (*PreferenceTargetRequiredCodeRule)(nil)

func (p *PreferenceTargetRequiredCodeRule) Check(item *PreferenceTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceTargetStoreIDLengthRule struct {
	MaxLength int
}

var _ PreferenceTargetRule = (*PreferenceTargetStoreIDLengthRule)(nil)

func (p *PreferenceTargetStoreIDLengthRule) Check(item *PreferenceTarget) []string {
	size := len(item.StoreID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceTargetValidator runs every rule of a preference target.
type PreferenceTargetValidator struct {
	Rules []PreferenceTargetRule
}

func (p *PreferenceTargetValidator) Validate(item *PreferenceTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceTargetValidator) RequireValid(item *PreferenceTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceTargetValidator) ValidateAll(items []*PreferenceTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceTargetValidator() *PreferenceTargetValidator {
	return &PreferenceTargetValidator{
		Rules: []PreferenceTargetRule{
			&PreferenceTargetRequiredLabelRule{Message: "preference target needs a value"},
			&PreferenceTargetRatioRangeRule{Min: 3.9, Max: 3738.3},
			&PreferenceTargetBasketSizeRangeRule{Min: 64, Max: 255},
			&PreferenceTargetRequiredCodeRule{Message: "preference target needs a value"},
			&PreferenceTargetStoreIDLengthRule{MaxLength: 3600},
		},
	}
}

// PreferenceTargetStore keeps preference targets by code.
type PreferenceTargetStore interface {
	Find(code string) (*PreferenceTarget, bool)
	Save(item *PreferenceTarget)
	Remove(code string) bool
	List() []*PreferenceTarget
}

// MemoryPreferenceTargetStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceTargetStore struct {
	Items map[string]*PreferenceTarget
	Order []string
}

var _ PreferenceTargetStore = (*MemoryPreferenceTargetStore)(nil)

func (m *MemoryPreferenceTargetStore) Find(code string) (*PreferenceTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceTargetStore) Save(item *PreferenceTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceTargetStore) Remove(code string) bool {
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

func (m *MemoryPreferenceTargetStore) List() []*PreferenceTarget {
	out := []*PreferenceTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceTargetStore() PreferenceTargetStore {
	return &MemoryPreferenceTargetStore{Items: map[string]*PreferenceTarget{}, Order: []string{}}
}

// CachedPreferenceTargetStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceTargetStore struct {
	Inner  PreferenceTargetStore
	Cache  *cache.TTLCache[*PreferenceTarget]
	Hits   int
	Misses int
}

var _ PreferenceTargetStore = (*CachedPreferenceTargetStore)(nil)

func (c *CachedPreferenceTargetStore) Find(code string) (*PreferenceTarget, bool) {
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

func (c *CachedPreferenceTargetStore) Save(item *PreferenceTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceTargetStore) List() []*PreferenceTarget {
	return c.Inner.List()
}

func NewCachedPreferenceTargetStore(inner PreferenceTargetStore, ttl int, clockValue clock.Clock) PreferenceTargetStore {
	return &CachedPreferenceTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceTargetQuery selects preference targets. Empty fields match all.
type PreferenceTargetQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PreferenceTargetQuery) Matches(item *PreferenceTarget) bool {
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

func (p *PreferenceTargetQuery) Apply(items []*PreferenceTarget) []*PreferenceTarget {
	matched := collections.Filter(items, func(candidate *PreferenceTarget) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceTargets(store PreferenceTargetStore, query *PreferenceTargetQuery) []*PreferenceTarget {
	return query.Apply(store.List())
}

// PreferenceTargetStep is one step of the preference target calculation.
type PreferenceTargetStep interface {
	Describe() string
	Adjust(item *PreferenceTarget, value float64) float64
}

type PreferenceTargetRatioOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceTargetStep = (*PreferenceTargetRatioOffsetAdjuster)(nil)

func (p *PreferenceTargetRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", p.Weight)
}

func (p *PreferenceTargetRatioOffsetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	return value + item.Ratio*p.Weight
}

type LabelPreferenceTargetAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceTargetStep = (*LabelPreferenceTargetAdjuster)(nil)

func (l *LabelPreferenceTargetAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPreferenceTargetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPreferenceTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceTargetStep = (*FlaggedPreferenceTargetAdjuster)(nil)

func (f *FlaggedPreferenceTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceTargetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPreferenceTargetAdjuster struct {
	Percent float64
}

var _ PreferenceTargetStep = (*PercentPreferenceTargetAdjuster)(nil)

func (p *PercentPreferenceTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceTargetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPreferenceTargetAdjuster struct {
	Minimum float64
}

var _ PreferenceTargetStep = (*MinimumPreferenceTargetAdjuster)(nil)

func (m *MinimumPreferenceTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceTargetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPreferenceTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceTargetStep = (*TieredPreferenceTargetAdjuster)(nil)

func (tpta *TieredPreferenceTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpta.Bounds))
}

func (tpta *TieredPreferenceTargetAdjuster) Adjust(item *PreferenceTarget, value float64) float64 {
	for index := range len(tpta.Bounds) {
		if value <= tpta.Bounds[index] && index < len(tpta.Rates) {
			return value * tpta.Rates[index]
		}
	}
	return value
}

// PreferenceTargetEngine runs the preference target steps in order and keeps a trace of each.
type PreferenceTargetEngine struct {
	Steps   []PreferenceTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceTargetEngine) Price(item *PreferenceTarget) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferenceTargetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceTargetEngine) EvaluateAll(items []*PreferenceTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPreferenceTargetEngine(flagsValue *flags.Registry) *PreferenceTargetEngine {
	return &PreferenceTargetEngine{
		Steps: []PreferenceTargetStep{
			&PreferenceTargetRatioOffsetAdjuster{Weight: 1.96},
			&LabelPreferenceTargetAdjuster{Factors: map[string]float64{"north": 1.03}},
			&FlaggedPreferenceTargetAdjuster{Flags: flagsValue, Flag: "preference-target-default", Percent: 6.9},
			&PercentPreferenceTargetAdjuster{Percent: 7.1},
			&MinimumPreferenceTargetAdjuster{Minimum: 4.4},
			&TieredPreferenceTargetAdjuster{
				Bounds: []float64{17.0, 2342.0, 3702.0, 7831.0},
				Rates:  []float64{0.95, 1.18, 1.11, 1.11},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 7581.7,
	}
}

// PreferenceTargetReport totals of preference targets by label.
type PreferenceTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceTargetReport) Render() string {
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

func BuildPreferenceTargetReport(title string, items []*PreferenceTarget, clockValue clock.Clock) *PreferenceTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &PreferenceTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PreferenceTargetWorkflow moves preference targets through their life cycle and keeps a journal of what it
// did.
type PreferenceTargetWorkflow struct {
	Store     PreferenceTargetStore
	Validator *PreferenceTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferenceTargetEngine
}

func (p *PreferenceTargetWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceTargetWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference target %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceTargetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PreferenceTargetWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference target %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceTargetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PreferenceTargetWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference target %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferenceTargetWorkflow) Scan(cutoff int) int {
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

func NewPreferenceTargetWorkflow(store PreferenceTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferenceTargetWorkflow {
	return &PreferenceTargetWorkflow{
		Store:     store,
		Validator: DefaultPreferenceTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferenceTargetEngine(flagsValue),
	}
}

func PreferenceTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// PreferenceTargetBudgetFit counts how many amounts fit in a budget of 7827.0, in order.
func PreferenceTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7827.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePreferenceTarget runs the default retry policy against a probe that succeeds late.
func ProbePreferenceTarget() int {
	policy := retry.DefaultPolicy("preference-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
