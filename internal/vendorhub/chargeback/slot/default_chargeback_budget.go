package slot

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

// DefaultChargebackBudgetStatus where a default chargeback budget is in its life cycle.
type DefaultChargebackBudgetStatus string

const (
	DefaultChargebackBudgetStatusProposed  DefaultChargebackBudgetStatus = "proposed"
	DefaultChargebackBudgetStatusApproved  DefaultChargebackBudgetStatus = "approved"
	DefaultChargebackBudgetStatusRejected  DefaultChargebackBudgetStatus = "rejected"
	DefaultChargebackBudgetStatusWithdrawn DefaultChargebackBudgetStatus = "withdrawn"
)

// DefaultChargebackBudget is the record of a default chargeback budget and its current status.
type DefaultChargebackBudget struct {
	Code            string
	Title           string
	Locale          string
	EndsAt          int
	DurationMinutes int
	Status          DefaultChargebackBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultChargebackBudget) IsTerminal() bool {
	switch d.Status {
	case DefaultChargebackBudgetStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultChargebackBudget) CanMoveTo(next DefaultChargebackBudgetStatus) bool {
	switch d.Status {
	case DefaultChargebackBudgetStatusProposed:
		switch next {
		case DefaultChargebackBudgetStatusApproved, DefaultChargebackBudgetStatusWithdrawn:
			return true
		}
		return false
	case DefaultChargebackBudgetStatusApproved:
		switch next {
		case DefaultChargebackBudgetStatusWithdrawn:
			return true
		}
		return false
	case DefaultChargebackBudgetStatusRejected:
		return next == DefaultChargebackBudgetStatusWithdrawn
	}
	return false
}

func (d *DefaultChargebackBudget) MoveTo(next DefaultChargebackBudgetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default chargeback budget %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultChargebackBudget) Label() string {
	return fmt.Sprintf("%v %v", "default chargeback budget", d.Code)
}

func (d *DefaultChargebackBudget) NetValue() float64 {
	return math.Round((float64(d.EndsAt)-float64(d.DurationMinutes))*100) / 100
}

func (d *DefaultChargebackBudget) Copy() *DefaultChargebackBudget {
	return &DefaultChargebackBudget{
		Code:            d.Code,
		Title:           d.Title,
		Locale:          d.Locale,
		EndsAt:          d.EndsAt,
		DurationMinutes: d.DurationMinutes,
		Status:          d.Status,
	}
}

func (d *DefaultChargebackBudget) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDefaultChargebackBudget starts a default chargeback budget in status proposed.
func NewDefaultChargebackBudget(code string, title string) *DefaultChargebackBudget {
	return &DefaultChargebackBudget{
		Code:            code,
		Title:           title,
		Locale:          "",
		EndsAt:          0,
		DurationMinutes: 0,
		Status:          DefaultChargebackBudgetStatusProposed,
	}
}

// DefaultChargebackBudgetRule is a rule a default chargeback budget must pass. Check returns its problems, or
// none.
type DefaultChargebackBudgetRule interface {
	Check(item *DefaultChargebackBudget) []string
}

type DefaultChargebackBudgetTitleLengthRule struct {
	MaxLength int
}

var _ DefaultChargebackBudgetRule = (*DefaultChargebackBudgetTitleLengthRule)(nil)

func (d *DefaultChargebackBudgetTitleLengthRule) Check(item *DefaultChargebackBudget) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultChargebackBudgetDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ DefaultChargebackBudgetRule = (*DefaultChargebackBudgetDurationMinutesRangeRule)(nil)

func (d *DefaultChargebackBudgetDurationMinutesRangeRule) Check(item *DefaultChargebackBudget) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultChargebackBudgetRequiredLocaleRule struct {
	Message string
}

var _ DefaultChargebackBudgetRule = (*DefaultChargebackBudgetRequiredLocaleRule)(nil)

func (d *DefaultChargebackBudgetRequiredLocaleRule) Check(item *DefaultChargebackBudget) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultChargebackBudgetRequiredTitleRule struct {
	Message string
}

var _ DefaultChargebackBudgetRule = (*DefaultChargebackBudgetRequiredTitleRule)(nil)

func (d *DefaultChargebackBudgetRequiredTitleRule) Check(item *DefaultChargebackBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultChargebackBudgetValidator runs every rule of a default chargeback budget.
type DefaultChargebackBudgetValidator struct {
	Rules []DefaultChargebackBudgetRule
}

func (d *DefaultChargebackBudgetValidator) Validate(item *DefaultChargebackBudget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultChargebackBudgetValidator) RequireValid(item *DefaultChargebackBudget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultChargebackBudgetValidator) ValidateAll(items []*DefaultChargebackBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultChargebackBudgetValidator() *DefaultChargebackBudgetValidator {
	return &DefaultChargebackBudgetValidator{
		Rules: []DefaultChargebackBudgetRule{
			&DefaultChargebackBudgetTitleLengthRule{MaxLength: 16},
			&DefaultChargebackBudgetDurationMinutesRangeRule{Min: 32, Max: 3600},
			&DefaultChargebackBudgetRequiredLocaleRule{Message: "default chargeback budget needs a value"},
			&DefaultChargebackBudgetRequiredTitleRule{Message: "default chargeback budget needs an entry"},
		},
	}
}

// DefaultChargebackBudgetStore keeps default chargeback budgets by code.
type DefaultChargebackBudgetStore interface {
	Find(code string) (*DefaultChargebackBudget, bool)
	Save(item *DefaultChargebackBudget)
	Remove(code string) bool
	List() []*DefaultChargebackBudget
}

// MemoryDefaultChargebackBudgetStore keeps records in memory, in the order they were first saved.
type MemoryDefaultChargebackBudgetStore struct {
	Items map[string]*DefaultChargebackBudget
	Order []string
}

var _ DefaultChargebackBudgetStore = (*MemoryDefaultChargebackBudgetStore)(nil)

func (m *MemoryDefaultChargebackBudgetStore) Find(code string) (*DefaultChargebackBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultChargebackBudgetStore) Save(item *DefaultChargebackBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultChargebackBudgetStore) Remove(code string) bool {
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

func (m *MemoryDefaultChargebackBudgetStore) List() []*DefaultChargebackBudget {
	out := []*DefaultChargebackBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultChargebackBudgetStore() DefaultChargebackBudgetStore {
	return &MemoryDefaultChargebackBudgetStore{Items: map[string]*DefaultChargebackBudget{}, Order: []string{}}
}

// CachedDefaultChargebackBudgetStore serves reads from a short-lived cache in front of another store.
type CachedDefaultChargebackBudgetStore struct {
	Inner  DefaultChargebackBudgetStore
	Cache  *cache.TTLCache[*DefaultChargebackBudget]
	Hits   int
	Misses int
}

var _ DefaultChargebackBudgetStore = (*CachedDefaultChargebackBudgetStore)(nil)

func (c *CachedDefaultChargebackBudgetStore) Find(code string) (*DefaultChargebackBudget, bool) {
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

func (c *CachedDefaultChargebackBudgetStore) Save(item *DefaultChargebackBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultChargebackBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultChargebackBudgetStore) List() []*DefaultChargebackBudget {
	return c.Inner.List()
}

func NewCachedDefaultChargebackBudgetStore(inner DefaultChargebackBudgetStore, ttl int, clockValue clock.Clock) DefaultChargebackBudgetStore {
	return &CachedDefaultChargebackBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultChargebackBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultChargebackBudgetQuery selects default chargeback budgets. Empty fields match all.
type DefaultChargebackBudgetQuery struct {
	Locale             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (d *DefaultChargebackBudgetQuery) Matches(item *DefaultChargebackBudget) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.DurationMinutes < d.MinDurationMinutes {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultChargebackBudgetQuery) Apply(items []*DefaultChargebackBudget) []*DefaultChargebackBudget {
	matched := collections.Filter(items, func(candidate *DefaultChargebackBudget) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultChargebackBudgets(store DefaultChargebackBudgetStore, query *DefaultChargebackBudgetQuery) []*DefaultChargebackBudget {
	return query.Apply(store.List())
}

// DefaultChargebackBudgetModifier is one step of the default chargeback budget calculation.
type DefaultChargebackBudgetModifier interface {
	Describe() string
	Adjust(item *DefaultChargebackBudget, value float64) float64
}

type DefaultChargebackBudgetEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ DefaultChargebackBudgetModifier = (*DefaultChargebackBudgetEndsAtOffsetAdjuster)(nil)

func (d *DefaultChargebackBudgetEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", d.Weight)
}

func (d *DefaultChargebackBudgetEndsAtOffsetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	return value + float64(item.EndsAt)*d.Weight
}

type TieredDefaultChargebackBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultChargebackBudgetModifier = (*TieredDefaultChargebackBudgetAdjuster)(nil)

func (tdcba *TieredDefaultChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdcba.Bounds))
}

func (tdcba *TieredDefaultChargebackBudgetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	for index := range len(tdcba.Bounds) {
		if value <= tdcba.Bounds[index] && index < len(tdcba.Rates) {
			return value * tdcba.Rates[index]
		}
	}
	return value
}

type FlaggedDefaultChargebackBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultChargebackBudgetModifier = (*FlaggedDefaultChargebackBudgetAdjuster)(nil)

func (f *FlaggedDefaultChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultChargebackBudgetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDefaultChargebackBudgetAdjuster struct {
	Step float64
}

var _ DefaultChargebackBudgetModifier = (*RoundingDefaultChargebackBudgetAdjuster)(nil)

func (r *RoundingDefaultChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultChargebackBudgetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDefaultChargebackBudgetAdjuster struct {
	Percent float64
}

var _ DefaultChargebackBudgetModifier = (*PercentDefaultChargebackBudgetAdjuster)(nil)

func (p *PercentDefaultChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultChargebackBudgetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDefaultChargebackBudgetAdjuster struct {
	Minimum float64
}

var _ DefaultChargebackBudgetModifier = (*MinimumDefaultChargebackBudgetAdjuster)(nil)

func (m *MinimumDefaultChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultChargebackBudgetAdjuster) Adjust(item *DefaultChargebackBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultChargebackBudgetEngine runs the default chargeback budget steps in order and keeps a trace of each.
type DefaultChargebackBudgetEngine struct {
	Steps   []DefaultChargebackBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultChargebackBudgetEngine) Price(item *DefaultChargebackBudget) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultChargebackBudgetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultChargebackBudgetEngine) EvaluateAll(items []*DefaultChargebackBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultChargebackBudgetEngine(flagsValue *flags.Registry) *DefaultChargebackBudgetEngine {
	return &DefaultChargebackBudgetEngine{
		Steps: []DefaultChargebackBudgetModifier{
			&DefaultChargebackBudgetEndsAtOffsetAdjuster{Weight: 0.51},
			&TieredDefaultChargebackBudgetAdjuster{
				Bounds: []float64{1633.0, 1777.0, 6006.0, 9371.0},
				Rates:  []float64{1.2, 1.0, 1.15, 1.02},
			},
			&FlaggedDefaultChargebackBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "default-chargeback-budget-adaptive",
				Percent: -4.9,
			},
			&RoundingDefaultChargebackBudgetAdjuster{Step: 0.1},
			&PercentDefaultChargebackBudgetAdjuster{Percent: 16.3},
			&MinimumDefaultChargebackBudgetAdjuster{Minimum: 29.4},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 68734.4,
	}
}

// DefaultChargebackBudgetReport totals of default chargeback budgets by locale.
type DefaultChargebackBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultChargebackBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultChargebackBudgetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultChargebackBudgetReport(title string, items []*DefaultChargebackBudget, clockValue clock.Clock) *DefaultChargebackBudgetReport {
	groups := collections.GroupBy(items, func(entry *DefaultChargebackBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultChargebackBudget) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultChargebackBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultChargebackBudgetWorkflow moves default chargeback budgets through their life cycle and keeps a
// journal of what it did.
type DefaultChargebackBudgetWorkflow struct {
	Store     DefaultChargebackBudgetStore
	Validator *DefaultChargebackBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultChargebackBudgetEngine
}

func (d *DefaultChargebackBudgetWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultChargebackBudgetWorkflow) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default chargeback budget %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultChargebackBudgetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DefaultChargebackBudgetWorkflow) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default chargeback budget %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultChargebackBudgetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DefaultChargebackBudgetWorkflow) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default chargeback budget %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultChargebackBudgetWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultChargebackBudgetWorkflow(store DefaultChargebackBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultChargebackBudgetWorkflow {
	return &DefaultChargebackBudgetWorkflow{
		Store:     store,
		Validator: DefaultDefaultChargebackBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultChargebackBudgetEngine(flagsValue),
	}
}

func MergeDefaultChargebackBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDefaultChargebackBudget names the band a default chargeback budget score falls in.
func ClassifyDefaultChargebackBudget(score float64) string {
	if score < 36.6 {
		return "watch"
	}
	if score < 65.6 {
		return "minimal"
	}
	return "low"
}

func DefaultChargebackBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
