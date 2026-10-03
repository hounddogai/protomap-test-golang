package rule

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

// RollingForecastRunBudgetStatus where a rolling forecast run budget is in its life cycle.
type RollingForecastRunBudgetStatus string

const (
	RollingForecastRunBudgetStatusIdle     RollingForecastRunBudgetStatus = "idle"
	RollingForecastRunBudgetStatusWarming  RollingForecastRunBudgetStatus = "warming"
	RollingForecastRunBudgetStatusReady    RollingForecastRunBudgetStatus = "ready"
	RollingForecastRunBudgetStatusDraining RollingForecastRunBudgetStatus = "draining"
	RollingForecastRunBudgetStatusStopped  RollingForecastRunBudgetStatus = "stopped"
)

// RollingForecastRunBudget is the record of a rolling forecast run budget and its current status.
type RollingForecastRunBudget struct {
	Code      string
	Name      string
	Aisle     string
	VendorID  string
	GraceDays int
	Visible   bool
	Timezone  string
	Status    RollingForecastRunBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingForecastRunBudget) IsTerminal() bool {
	switch r.Status {
	case RollingForecastRunBudgetStatusStopped:
		return true
	}
	return false
}

func (r *RollingForecastRunBudget) CanMoveTo(next RollingForecastRunBudgetStatus) bool {
	switch r.Status {
	case RollingForecastRunBudgetStatusIdle:
		return next == RollingForecastRunBudgetStatusWarming || next == RollingForecastRunBudgetStatusDraining
	case RollingForecastRunBudgetStatusWarming:
		switch next {
		case RollingForecastRunBudgetStatusReady:
			return true
		}
		return false
	case RollingForecastRunBudgetStatusReady:
		return next == RollingForecastRunBudgetStatusDraining || next == RollingForecastRunBudgetStatusStopped
	case RollingForecastRunBudgetStatusDraining:
		return next == RollingForecastRunBudgetStatusStopped
	}
	return false
}

func (r *RollingForecastRunBudget) MoveTo(next RollingForecastRunBudgetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling forecast run budget %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingForecastRunBudget) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingForecastRunBudget) MeasuredValue() float64 {
	return float64(r.GraceDays)
}

func (r *RollingForecastRunBudget) Copy() *RollingForecastRunBudget {
	return &RollingForecastRunBudget{
		Code:      r.Code,
		Name:      r.Name,
		Aisle:     r.Aisle,
		VendorID:  r.VendorID,
		GraceDays: r.GraceDays,
		Visible:   r.Visible,
		Timezone:  r.Timezone,
		Status:    r.Status,
	}
}

func (r *RollingForecastRunBudget) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingForecastRunBudget starts a rolling forecast run budget in status idle.
func NewRollingForecastRunBudget(code string, name string) *RollingForecastRunBudget {
	return &RollingForecastRunBudget{
		Code:      code,
		Name:      name,
		Aisle:     "",
		VendorID:  "",
		GraceDays: 0,
		Visible:   false,
		Timezone:  "",
		Status:    RollingForecastRunBudgetStatusIdle,
	}
}

// RollingForecastRunBudgetRule is a rule a rolling forecast run budget must pass. Check returns its problems,
// or none.
type RollingForecastRunBudgetRule interface {
	Check(item *RollingForecastRunBudget) []string
}

type RollingForecastRunBudgetVisibleGuardRule struct {
	Limit int
}

var _ RollingForecastRunBudgetRule = (*RollingForecastRunBudgetVisibleGuardRule)(nil)

func (r *RollingForecastRunBudgetVisibleGuardRule) Check(item *RollingForecastRunBudget) []string {
	if item.Visible && item.GraceDays > r.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while visible", item.GraceDays, r.Limit)}
	}
	return []string{}
}

type RollingForecastRunBudgetRequiredAisleRule struct {
	Message string
}

var _ RollingForecastRunBudgetRule = (*RollingForecastRunBudgetRequiredAisleRule)(nil)

func (r *RollingForecastRunBudgetRequiredAisleRule) Check(item *RollingForecastRunBudget) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingForecastRunBudgetGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingForecastRunBudgetRule = (*RollingForecastRunBudgetGraceDaysRangeRule)(nil)

func (r *RollingForecastRunBudgetGraceDaysRangeRule) Check(item *RollingForecastRunBudget) []string {
	value := item.GraceDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, r.Max))
	}
	return problems
}

type RollingForecastRunBudgetRequiredNameRule struct {
	Message string
}

var _ RollingForecastRunBudgetRule = (*RollingForecastRunBudgetRequiredNameRule)(nil)

func (r *RollingForecastRunBudgetRequiredNameRule) Check(item *RollingForecastRunBudget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingForecastRunBudgetVendorIDLengthRule struct {
	MaxLength int
}

var _ RollingForecastRunBudgetRule = (*RollingForecastRunBudgetVendorIDLengthRule)(nil)

func (r *RollingForecastRunBudgetVendorIDLengthRule) Check(item *RollingForecastRunBudget) []string {
	size := len(item.VendorID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingForecastRunBudgetValidator runs every rule of a rolling forecast run budget.
type RollingForecastRunBudgetValidator struct {
	Rules []RollingForecastRunBudgetRule
}

func (r *RollingForecastRunBudgetValidator) Validate(item *RollingForecastRunBudget) []string {
	problems := []string{}
	for _, ruleValue := range r.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingForecastRunBudgetValidator) RequireValid(item *RollingForecastRunBudget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingForecastRunBudgetValidator) ValidateAll(items []*RollingForecastRunBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingForecastRunBudgetValidator() *RollingForecastRunBudgetValidator {
	return &RollingForecastRunBudgetValidator{
		Rules: []RollingForecastRunBudgetRule{
			&RollingForecastRunBudgetVisibleGuardRule{Limit: 1000},
			&RollingForecastRunBudgetRequiredAisleRule{Message: "rolling forecast run budget needs a value"},
			&RollingForecastRunBudgetGraceDaysRangeRule{Min: 16, Max: 3600},
			&RollingForecastRunBudgetRequiredNameRule{Message: "rolling forecast run budget needs an entry"},
			&RollingForecastRunBudgetVendorIDLengthRule{MaxLength: 1000},
		},
	}
}

// RollingForecastRunBudgetStore keeps rolling forecast run budgets by code.
type RollingForecastRunBudgetStore interface {
	Find(code string) (*RollingForecastRunBudget, bool)
	Save(item *RollingForecastRunBudget)
	Remove(code string) bool
	List() []*RollingForecastRunBudget
}

// MemoryRollingForecastRunBudgetStore keeps records in memory, in the order they were first saved.
type MemoryRollingForecastRunBudgetStore struct {
	Items map[string]*RollingForecastRunBudget
	Order []string
}

var _ RollingForecastRunBudgetStore = (*MemoryRollingForecastRunBudgetStore)(nil)

func (m *MemoryRollingForecastRunBudgetStore) Find(code string) (*RollingForecastRunBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingForecastRunBudgetStore) Save(item *RollingForecastRunBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingForecastRunBudgetStore) Remove(code string) bool {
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

func (m *MemoryRollingForecastRunBudgetStore) List() []*RollingForecastRunBudget {
	out := []*RollingForecastRunBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingForecastRunBudgetStore() RollingForecastRunBudgetStore {
	return &MemoryRollingForecastRunBudgetStore{
		Items: map[string]*RollingForecastRunBudget{},
		Order: []string{},
	}
}

// CachedRollingForecastRunBudgetStore serves reads from a short-lived cache in front of another store.
type CachedRollingForecastRunBudgetStore struct {
	Inner  RollingForecastRunBudgetStore
	Cache  *cache.TTLCache[*RollingForecastRunBudget]
	Hits   int
	Misses int
}

var _ RollingForecastRunBudgetStore = (*CachedRollingForecastRunBudgetStore)(nil)

func (c *CachedRollingForecastRunBudgetStore) Find(code string) (*RollingForecastRunBudget, bool) {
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

func (c *CachedRollingForecastRunBudgetStore) Save(item *RollingForecastRunBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingForecastRunBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingForecastRunBudgetStore) List() []*RollingForecastRunBudget {
	return c.Inner.List()
}

func NewCachedRollingForecastRunBudgetStore(inner RollingForecastRunBudgetStore, ttl int, clockValue clock.Clock) RollingForecastRunBudgetStore {
	return &CachedRollingForecastRunBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingForecastRunBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingForecastRunBudgetQuery selects rolling forecast run budgets. Empty fields match all.
type RollingForecastRunBudgetQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RollingForecastRunBudgetQuery) Matches(item *RollingForecastRunBudget) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingForecastRunBudgetQuery) Apply(items []*RollingForecastRunBudget) []*RollingForecastRunBudget {
	matched := collections.Filter(items, func(candidate *RollingForecastRunBudget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingForecastRunBudgets(store RollingForecastRunBudgetStore, query *RollingForecastRunBudgetQuery) []*RollingForecastRunBudget {
	return query.Apply(store.List())
}

// RollingForecastRunBudgetStep is one step of the rolling forecast run budget calculation.
type RollingForecastRunBudgetStep interface {
	Describe() string
	Adjust(item *RollingForecastRunBudget, value float64) float64
}

type NameRollingForecastRunBudgetAdjuster struct {
	Factors map[string]float64
}

var _ RollingForecastRunBudgetStep = (*NameRollingForecastRunBudgetAdjuster)(nil)

func (n *NameRollingForecastRunBudgetAdjuster) Describe() string {
	return "by name"
}

func (n *NameRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRollingForecastRunBudgetAdjuster struct {
	Cap float64
}

var _ RollingForecastRunBudgetStep = (*CapRollingForecastRunBudgetAdjuster)(nil)

func (c *CapRollingForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRollingForecastRunBudgetAdjuster struct {
	Percent float64
}

var _ RollingForecastRunBudgetStep = (*PercentRollingForecastRunBudgetAdjuster)(nil)

func (p *PercentRollingForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRollingForecastRunBudgetAdjuster struct {
	Step float64
}

var _ RollingForecastRunBudgetStep = (*RoundingRollingForecastRunBudgetAdjuster)(nil)

func (r *RoundingRollingForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRollingForecastRunBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingForecastRunBudgetStep = (*FlaggedRollingForecastRunBudgetAdjuster)(nil)

func (f *FlaggedRollingForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRollingForecastRunBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingForecastRunBudgetStep = (*TieredRollingForecastRunBudgetAdjuster)(nil)

func (trfrba *TieredRollingForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trfrba.Bounds))
}

func (trfrba *TieredRollingForecastRunBudgetAdjuster) Adjust(item *RollingForecastRunBudget, value float64) float64 {
	for index := range len(trfrba.Bounds) {
		if value <= trfrba.Bounds[index] && index < len(trfrba.Rates) {
			return value * trfrba.Rates[index]
		}
	}
	return value
}

// RollingForecastRunBudgetEngine runs the rolling forecast run budget steps in order and keeps a trace of
// each.
type RollingForecastRunBudgetEngine struct {
	Steps   []RollingForecastRunBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingForecastRunBudgetEngine) Evaluate(item *RollingForecastRunBudget) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingForecastRunBudgetEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingForecastRunBudgetEngine) EvaluateAll(items []*RollingForecastRunBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingForecastRunBudgetEngine(flagsValue *flags.Registry) *RollingForecastRunBudgetEngine {
	return &RollingForecastRunBudgetEngine{
		Steps: []RollingForecastRunBudgetStep{
			&NameRollingForecastRunBudgetAdjuster{Factors: map[string]float64{"north": 1.24, "central": 1.05}},
			&CapRollingForecastRunBudgetAdjuster{Cap: 19520.0},
			&PercentRollingForecastRunBudgetAdjuster{Percent: 5.6},
			&RoundingRollingForecastRunBudgetAdjuster{Step: 1.0},
			&FlaggedRollingForecastRunBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-forecast-run-budget-capped",
				Percent: -4.7,
			},
			&TieredRollingForecastRunBudgetAdjuster{
				Bounds: []float64{172.0, 4499.0},
				Rates:  []float64{0.89, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 74713.8,
	}
}

// RollingForecastRunBudgetReport totals of rolling forecast run budgets by name.
type RollingForecastRunBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingForecastRunBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingForecastRunBudgetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingForecastRunBudgetReport(title string, items []*RollingForecastRunBudget, clockValue clock.Clock) *RollingForecastRunBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &RollingForecastRunBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingForecastRunBudgetManager moves rolling forecast run budgets through their life cycle and keeps a
// journal of what it did.
type RollingForecastRunBudgetManager struct {
	Store     RollingForecastRunBudgetStore
	Validator *RollingForecastRunBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingForecastRunBudgetEngine
}

func (r *RollingForecastRunBudgetManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingForecastRunBudgetManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling forecast run budget %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingForecastRunBudgetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RollingForecastRunBudgetManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling forecast run budget %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingForecastRunBudgetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RollingForecastRunBudgetManager) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling forecast run budget %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingForecastRunBudgetManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingForecastRunBudgetManager(store RollingForecastRunBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingForecastRunBudgetManager {
	return &RollingForecastRunBudgetManager{
		Store:     store,
		Validator: DefaultRollingForecastRunBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingForecastRunBudgetEngine(flagsValue),
	}
}

// ClassifyRollingForecastRunBudget names the band a rolling forecast run budget score falls in.
func ClassifyRollingForecastRunBudget(score float64) string {
	if score < 8.8 {
		return "medium"
	}
	if score < 48.3 {
		return "high"
	}
	if score < 66.2 {
		return "critical"
	}
	return "low"
}

// ProbeRollingForecastRunBudget runs the default retry policy against a probe that succeeds late.
func ProbeRollingForecastRunBudget() int {
	policy := retry.DefaultPolicy("rolling-forecast-run-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RollingForecastRunBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRollingForecastRunBudgetCode puts a rolling forecast run budget code in its canonical RFRB- form.
func NormalizeRollingForecastRunBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RFRB-") {
		return clean
	}
	return fmt.Sprintf("RFRB-%v", strings.ReplaceAll(clean, " ", "-"))
}
