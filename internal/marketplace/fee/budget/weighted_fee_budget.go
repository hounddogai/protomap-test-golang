// Package budget holds the weighted fee budget records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package budget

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

// WeightedFeeBudgetStatus where a weighted fee budget is in its life cycle.
type WeightedFeeBudgetStatus string

const (
	WeightedFeeBudgetStatusCreated   WeightedFeeBudgetStatus = "created"
	WeightedFeeBudgetStatusValidated WeightedFeeBudgetStatus = "validated"
	WeightedFeeBudgetStatusPublished WeightedFeeBudgetStatus = "published"
	WeightedFeeBudgetStatusRetired   WeightedFeeBudgetStatus = "retired"
)

// WeightedFeeBudget is one weighted fee budget, with what the planners need to act on it.
type WeightedFeeBudget struct {
	Code       string
	Name       string
	Source     string
	Unit       string
	WindowDays int
	Sequence   int
	Visible    bool
	EndsAt     int
	Approved   bool
	Status     WeightedFeeBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedFeeBudget) IsTerminal() bool {
	switch w.Status {
	case WeightedFeeBudgetStatusRetired:
		return true
	}
	return false
}

func (w *WeightedFeeBudget) CanMoveTo(next WeightedFeeBudgetStatus) bool {
	switch w.Status {
	case WeightedFeeBudgetStatusCreated:
		switch next {
		case WeightedFeeBudgetStatusPublished:
			return true
		}
		return false
	case WeightedFeeBudgetStatusValidated:
		switch next {
		case WeightedFeeBudgetStatusPublished:
			return true
		}
		return false
	case WeightedFeeBudgetStatusPublished:
		return next == WeightedFeeBudgetStatusRetired
	}
	return false
}

func (w *WeightedFeeBudget) MoveTo(next WeightedFeeBudgetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted fee budget %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedFeeBudget) Label() string {
	return fmt.Sprintf("%v %v", "weighted fee budget", w.Code)
}

func (w *WeightedFeeBudget) ProjectedExposure() float64 {
	return math.Round(float64(w.EndsAt)*float64(w.Sequence)*100) / 100
}

func (w *WeightedFeeBudget) Copy() *WeightedFeeBudget {
	return &WeightedFeeBudget{
		Code:       w.Code,
		Name:       w.Name,
		Source:     w.Source,
		Unit:       w.Unit,
		WindowDays: w.WindowDays,
		Sequence:   w.Sequence,
		Visible:    w.Visible,
		EndsAt:     w.EndsAt,
		Approved:   w.Approved,
		Status:     w.Status,
	}
}

func (w *WeightedFeeBudget) GroupKey() string {
	return text.Normalize(w.Source)
}

// NewWeightedFeeBudget starts a weighted fee budget in status created.
func NewWeightedFeeBudget(code string, name string) *WeightedFeeBudget {
	return &WeightedFeeBudget{
		Code:       code,
		Name:       name,
		Source:     "",
		Unit:       "",
		WindowDays: 0,
		Sequence:   0,
		Visible:    false,
		EndsAt:     0,
		Approved:   false,
		Status:     WeightedFeeBudgetStatusCreated,
	}
}

// WeightedFeeBudgetRule is a rule a weighted fee budget must pass. Check returns its problems, or none.
type WeightedFeeBudgetRule interface {
	Check(item *WeightedFeeBudget) []string
}

type WeightedFeeBudgetRequiredCodeRule struct {
	Message string
}

var _ WeightedFeeBudgetRule = (*WeightedFeeBudgetRequiredCodeRule)(nil)

func (w *WeightedFeeBudgetRequiredCodeRule) Check(item *WeightedFeeBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedFeeBudgetAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedFeeBudgetRule = (*WeightedFeeBudgetAllowedCodeRule)(nil)

func (w *WeightedFeeBudgetAllowedCodeRule) Check(item *WeightedFeeBudget) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type WeightedFeeBudgetRequiredSourceRule struct {
	Message string
}

var _ WeightedFeeBudgetRule = (*WeightedFeeBudgetRequiredSourceRule)(nil)

func (w *WeightedFeeBudgetRequiredSourceRule) Check(item *WeightedFeeBudget) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedFeeBudgetCodeLengthRule struct {
	MaxLength int
}

var _ WeightedFeeBudgetRule = (*WeightedFeeBudgetCodeLengthRule)(nil)

func (w *WeightedFeeBudgetCodeLengthRule) Check(item *WeightedFeeBudget) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedFeeBudgetWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedFeeBudgetRule = (*WeightedFeeBudgetWindowDaysRangeRule)(nil)

func (w *WeightedFeeBudgetWindowDaysRangeRule) Check(item *WeightedFeeBudget) []string {
	value := item.WindowDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedFeeBudgetValidator runs every rule of a weighted fee budget.
type WeightedFeeBudgetValidator struct {
	Rules []WeightedFeeBudgetRule
}

func (w *WeightedFeeBudgetValidator) Validate(item *WeightedFeeBudget) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedFeeBudgetValidator) RequireValid(item *WeightedFeeBudget) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedFeeBudgetValidator) ValidateAll(items []*WeightedFeeBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedFeeBudgetValidator() *WeightedFeeBudgetValidator {
	return &WeightedFeeBudgetValidator{
		Rules: []WeightedFeeBudgetRule{
			&WeightedFeeBudgetRequiredCodeRule{Message: "weighted fee budget needs a value"},
			&WeightedFeeBudgetAllowedCodeRule{Allowed: []string{"regional", "regional"}},
			&WeightedFeeBudgetRequiredSourceRule{Message: "weighted fee budget needs this field"},
			&WeightedFeeBudgetCodeLengthRule{MaxLength: 1000},
			&WeightedFeeBudgetWindowDaysRangeRule{Min: 64, Max: 80},
		},
	}
}

// WeightedFeeBudgetStore keeps weighted fee budgets by code.
type WeightedFeeBudgetStore interface {
	Find(code string) (*WeightedFeeBudget, bool)
	Save(item *WeightedFeeBudget)
	Remove(code string) bool
	List() []*WeightedFeeBudget
}

// MemoryWeightedFeeBudgetStore keeps records in memory, in the order they were first saved.
type MemoryWeightedFeeBudgetStore struct {
	Items map[string]*WeightedFeeBudget
	Order []string
}

var _ WeightedFeeBudgetStore = (*MemoryWeightedFeeBudgetStore)(nil)

func (m *MemoryWeightedFeeBudgetStore) Find(code string) (*WeightedFeeBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedFeeBudgetStore) Save(item *WeightedFeeBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedFeeBudgetStore) Remove(code string) bool {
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

func (m *MemoryWeightedFeeBudgetStore) List() []*WeightedFeeBudget {
	out := []*WeightedFeeBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedFeeBudgetStore() WeightedFeeBudgetStore {
	return &MemoryWeightedFeeBudgetStore{Items: map[string]*WeightedFeeBudget{}, Order: []string{}}
}

// CachedWeightedFeeBudgetStore serves reads from a short-lived cache in front of another store.
type CachedWeightedFeeBudgetStore struct {
	Inner  WeightedFeeBudgetStore
	Cache  *cache.TTLCache[*WeightedFeeBudget]
	Hits   int
	Misses int
}

var _ WeightedFeeBudgetStore = (*CachedWeightedFeeBudgetStore)(nil)

func (c *CachedWeightedFeeBudgetStore) Find(code string) (*WeightedFeeBudget, bool) {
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

func (c *CachedWeightedFeeBudgetStore) Save(item *WeightedFeeBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedFeeBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedFeeBudgetStore) List() []*WeightedFeeBudget {
	return c.Inner.List()
}

func NewCachedWeightedFeeBudgetStore(inner WeightedFeeBudgetStore, ttl int, clockValue clock.Clock) WeightedFeeBudgetStore {
	return &CachedWeightedFeeBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedFeeBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedFeeBudgetQuery selects weighted fee budgets. Empty fields match all.
type WeightedFeeBudgetQuery struct {
	Source      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (w *WeightedFeeBudgetQuery) Matches(item *WeightedFeeBudget) bool {
	if w.Source != "" && text.Normalize(item.Source) != text.Normalize(w.Source) {
		return false
	}
	if item.Sequence < w.MinSequence {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedFeeBudgetQuery) Apply(items []*WeightedFeeBudget) []*WeightedFeeBudget {
	matched := collections.Filter(items, func(candidate *WeightedFeeBudget) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedFeeBudgets(store WeightedFeeBudgetStore, query *WeightedFeeBudgetQuery) []*WeightedFeeBudget {
	return query.Apply(store.List())
}

// WeightedFeeBudgetAdjuster is one step of the weighted fee budget calculation.
type WeightedFeeBudgetAdjuster interface {
	Describe() string
	Adjust(item *WeightedFeeBudget, value float64) float64
}

type CapWeightedFeeBudgetAdjuster struct {
	Cap float64
}

var _ WeightedFeeBudgetAdjuster = (*CapWeightedFeeBudgetAdjuster)(nil)

func (c *CapWeightedFeeBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedFeeBudgetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentWeightedFeeBudgetAdjuster struct {
	Percent float64
}

var _ WeightedFeeBudgetAdjuster = (*PercentWeightedFeeBudgetAdjuster)(nil)

func (p *PercentWeightedFeeBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedFeeBudgetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type WeightedFeeBudgetWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ WeightedFeeBudgetAdjuster = (*WeightedFeeBudgetWindowDaysOffsetAdjuster)(nil)

func (w *WeightedFeeBudgetWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", w.Weight)
}

func (w *WeightedFeeBudgetWindowDaysOffsetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	return value + float64(item.WindowDays)*w.Weight
}

type FlaggedWeightedFeeBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedFeeBudgetAdjuster = (*FlaggedWeightedFeeBudgetAdjuster)(nil)

func (f *FlaggedWeightedFeeBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedFeeBudgetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumWeightedFeeBudgetAdjuster struct {
	Minimum float64
}

var _ WeightedFeeBudgetAdjuster = (*MinimumWeightedFeeBudgetAdjuster)(nil)

func (m *MinimumWeightedFeeBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedFeeBudgetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWeightedFeeBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedFeeBudgetAdjuster = (*TieredWeightedFeeBudgetAdjuster)(nil)

func (twfba *TieredWeightedFeeBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twfba.Bounds))
}

func (twfba *TieredWeightedFeeBudgetAdjuster) Adjust(item *WeightedFeeBudget, value float64) float64 {
	for index := range len(twfba.Bounds) {
		if value <= twfba.Bounds[index] && index < len(twfba.Rates) {
			return value * twfba.Rates[index]
		}
	}
	return value
}

// WeightedFeeBudgetEngine runs the weighted fee budget steps in order and keeps a trace of each.
type WeightedFeeBudgetEngine struct {
	Steps   []WeightedFeeBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedFeeBudgetEngine) Compute(item *WeightedFeeBudget) float64 {
	current := item.ProjectedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedFeeBudgetEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedFeeBudgetEngine) EvaluateAll(items []*WeightedFeeBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedFeeBudgetEngine(flagsValue *flags.Registry) *WeightedFeeBudgetEngine {
	return &WeightedFeeBudgetEngine{
		Steps: []WeightedFeeBudgetAdjuster{
			&CapWeightedFeeBudgetAdjuster{Cap: 12777.0},
			&PercentWeightedFeeBudgetAdjuster{Percent: -9.2},
			&WeightedFeeBudgetWindowDaysOffsetAdjuster{Weight: 1.89},
			&FlaggedWeightedFeeBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-fee-budget-lenient",
				Percent: -8.4,
			},
			&MinimumWeightedFeeBudgetAdjuster{Minimum: 6.6},
			&TieredWeightedFeeBudgetAdjuster{
				Bounds: []float64{882.0, 5912.0, 6161.0, 7639.0},
				Rates:  []float64{1.03, 0.85, 0.95, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 51570.0,
	}
}

// WeightedFeeBudgetReport totals of weighted fee budgets by source.
type WeightedFeeBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedFeeBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedFeeBudgetReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedFeeBudgetReport(title string, items []*WeightedFeeBudget, clockValue clock.Clock) *WeightedFeeBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &WeightedFeeBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedFeeBudgetWorkflow moves weighted fee budgets through their life cycle and keeps a journal of what
// it did.
type WeightedFeeBudgetWorkflow struct {
	Store     WeightedFeeBudgetStore
	Validator *WeightedFeeBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedFeeBudgetEngine
}

func (w *WeightedFeeBudgetWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedFeeBudgetWorkflow) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted fee budget %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedFeeBudgetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (w *WeightedFeeBudgetWorkflow) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted fee budget %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedFeeBudgetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (w *WeightedFeeBudgetWorkflow) Score(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted fee budget %v not found", code)
	}
	result := w.Engine.Compute(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedFeeBudgetWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedFeeBudgetWorkflow(store WeightedFeeBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedFeeBudgetWorkflow {
	return &WeightedFeeBudgetWorkflow{
		Store:     store,
		Validator: DefaultWeightedFeeBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedFeeBudgetEngine(flagsValue),
	}
}

func WeightedFeeBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyWeightedFeeBudget names the band a weighted fee budget score falls in.
func ClassifyWeightedFeeBudget(score float64) string {
	if score < 1.7 {
		return "elevated"
	}
	if score < 2.9 {
		return "medium"
	}
	if score < 86.1 {
		return "watch"
	}
	if score < 97.6 {
		return "minimal"
	}
	return "low"
}

func WeightedFeeBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
