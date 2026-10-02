// Package budget holds the allocation budget records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package budget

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

// AllocationBudgetStatus where a allocation budget is in its life cycle.
type AllocationBudgetStatus string

const (
	AllocationBudgetStatusNew     AllocationBudgetStatus = "new"
	AllocationBudgetStatusQueued  AllocationBudgetStatus = "queued"
	AllocationBudgetStatusRunning AllocationBudgetStatus = "running"
	AllocationBudgetStatusDone    AllocationBudgetStatus = "done"
	AllocationBudgetStatusFailed  AllocationBudgetStatus = "failed"
)

// AllocationBudget is the record of a allocation budget and its current status.
type AllocationBudget struct {
	Code       string
	Title      string
	PromoCode  string
	Priority   int
	Timezone   string
	Rate       float64
	MarginRate float64
	Retries    int
	Approved   bool
	Budget     float64
	Pinned     bool
	Status     AllocationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationBudget) IsTerminal() bool {
	switch a.Status {
	case AllocationBudgetStatusFailed:
		return true
	}
	return false
}

func (a *AllocationBudget) CanMoveTo(next AllocationBudgetStatus) bool {
	switch a.Status {
	case AllocationBudgetStatusNew:
		switch next {
		case AllocationBudgetStatusRunning, AllocationBudgetStatusFailed:
			return true
		}
		return false
	case AllocationBudgetStatusQueued:
		switch next {
		case AllocationBudgetStatusRunning, AllocationBudgetStatusDone:
			return true
		}
		return false
	case AllocationBudgetStatusRunning:
		switch next {
		case AllocationBudgetStatusDone, AllocationBudgetStatusFailed:
			return true
		}
		return false
	case AllocationBudgetStatusDone:
		switch next {
		case AllocationBudgetStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationBudget) MoveTo(next AllocationBudgetStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation budget %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationBudget) Label() string {
	return fmt.Sprintf("%v %v", "allocation budget", a.Code)
}

func (a *AllocationBudget) NetExposure() float64 {
	return math.Round((a.MarginRate-a.Budget)*100) / 100
}

func (a *AllocationBudget) Copy() *AllocationBudget {
	return &AllocationBudget{
		Code:       a.Code,
		Title:      a.Title,
		PromoCode:  a.PromoCode,
		Priority:   a.Priority,
		Timezone:   a.Timezone,
		Rate:       a.Rate,
		MarginRate: a.MarginRate,
		Retries:    a.Retries,
		Approved:   a.Approved,
		Budget:     a.Budget,
		Pinned:     a.Pinned,
		Status:     a.Status,
	}
}

func (a *AllocationBudget) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAllocationBudget starts a allocation budget in status new.
func NewAllocationBudget(code string, title string) *AllocationBudget {
	return &AllocationBudget{
		Code:       code,
		Title:      title,
		PromoCode:  "",
		Priority:   0,
		Timezone:   "",
		Rate:       0.0,
		MarginRate: 0.0,
		Retries:    0,
		Approved:   false,
		Budget:     0.0,
		Pinned:     false,
		Status:     AllocationBudgetStatusNew,
	}
}

// AllocationBudgetRule is a rule a allocation budget must pass. Check returns its problems, or none.
type AllocationBudgetRule interface {
	Check(item *AllocationBudget) []string
}

type AllocationBudgetRequiredPromoCodeRule struct {
	Message string
}

var _ AllocationBudgetRule = (*AllocationBudgetRequiredPromoCodeRule)(nil)

func (a *AllocationBudgetRequiredPromoCodeRule) Check(item *AllocationBudget) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationBudgetTitleLengthRule struct {
	MaxLength int
}

var _ AllocationBudgetRule = (*AllocationBudgetTitleLengthRule)(nil)

func (a *AllocationBudgetTitleLengthRule) Check(item *AllocationBudget) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationBudgetPriorityRangeRule struct {
	Min int
	Max int
}

var _ AllocationBudgetRule = (*AllocationBudgetPriorityRangeRule)(nil)

func (a *AllocationBudgetPriorityRangeRule) Check(item *AllocationBudget) []string {
	value := item.Priority
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationBudgetAllowedTitleRule struct {
	Allowed []string
}

var _ AllocationBudgetRule = (*AllocationBudgetAllowedTitleRule)(nil)

func (a *AllocationBudgetAllowedTitleRule) Check(item *AllocationBudget) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is duplicated", item.Title)}
	}
	return []string{}
}

type AllocationBudgetRequiredTitleRule struct {
	Message string
}

var _ AllocationBudgetRule = (*AllocationBudgetRequiredTitleRule)(nil)

func (a *AllocationBudgetRequiredTitleRule) Check(item *AllocationBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationBudgetValidator runs every rule of a allocation budget.
type AllocationBudgetValidator struct {
	Rules []AllocationBudgetRule
}

func (a *AllocationBudgetValidator) Validate(item *AllocationBudget) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationBudgetValidator) RequireValid(item *AllocationBudget) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationBudgetValidator) ValidateAll(items []*AllocationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationBudgetValidator() *AllocationBudgetValidator {
	return &AllocationBudgetValidator{
		Rules: []AllocationBudgetRule{
			&AllocationBudgetRequiredPromoCodeRule{Message: "allocation budget needs this field"},
			&AllocationBudgetTitleLengthRule{MaxLength: 1000},
			&AllocationBudgetPriorityRangeRule{Min: 120, Max: 3600},
			&AllocationBudgetAllowedTitleRule{Allowed: []string{"tiered", "tiered"}},
			&AllocationBudgetRequiredTitleRule{Message: "allocation budget needs a value"},
		},
	}
}

// AllocationBudgetStore keeps allocation budgets by code.
type AllocationBudgetStore interface {
	Find(code string) (*AllocationBudget, bool)
	Save(item *AllocationBudget)
	Remove(code string) bool
	List() []*AllocationBudget
}

// MemoryAllocationBudgetStore keeps records in memory, in the order they were first saved.
type MemoryAllocationBudgetStore struct {
	Items map[string]*AllocationBudget
	Order []string
}

var _ AllocationBudgetStore = (*MemoryAllocationBudgetStore)(nil)

func (m *MemoryAllocationBudgetStore) Find(code string) (*AllocationBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationBudgetStore) Save(item *AllocationBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationBudgetStore) Remove(code string) bool {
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

func (m *MemoryAllocationBudgetStore) List() []*AllocationBudget {
	out := []*AllocationBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationBudgetStore() AllocationBudgetStore {
	return &MemoryAllocationBudgetStore{Items: map[string]*AllocationBudget{}, Order: []string{}}
}

// CachedAllocationBudgetStore serves reads from a short-lived cache in front of another store.
type CachedAllocationBudgetStore struct {
	Inner  AllocationBudgetStore
	Cache  *cache.TTLCache[*AllocationBudget]
	Hits   int
	Misses int
}

var _ AllocationBudgetStore = (*CachedAllocationBudgetStore)(nil)

func (c *CachedAllocationBudgetStore) Find(code string) (*AllocationBudget, bool) {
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

func (c *CachedAllocationBudgetStore) Save(item *AllocationBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationBudgetStore) List() []*AllocationBudget {
	return c.Inner.List()
}

func NewCachedAllocationBudgetStore(inner AllocationBudgetStore, ttl int, clockValue clock.Clock) AllocationBudgetStore {
	return &CachedAllocationBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationBudgetQuery selects allocation budgets. Empty fields match all.
type AllocationBudgetQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (a *AllocationBudgetQuery) Matches(item *AllocationBudget) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Budget < a.MinBudget {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationBudgetQuery) Apply(items []*AllocationBudget) []*AllocationBudget {
	matched := collections.Filter(items, func(candidate *AllocationBudget) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationBudgets(store AllocationBudgetStore, query *AllocationBudgetQuery) []*AllocationBudget {
	return query.Apply(store.List())
}

// AllocationBudgetModifier is one step of the allocation budget calculation.
type AllocationBudgetModifier interface {
	Describe() string
	Adjust(item *AllocationBudget, value float64) float64
}

type TitleAllocationBudgetAdjuster struct {
	Factors map[string]float64
}

var _ AllocationBudgetModifier = (*TitleAllocationBudgetAdjuster)(nil)

func (taba *TitleAllocationBudgetAdjuster) Describe() string {
	return "by title"
}

func (taba *TitleAllocationBudgetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	factor, ok := taba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAllocationBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationBudgetModifier = (*FlaggedAllocationBudgetAdjuster)(nil)

func (f *FlaggedAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationBudgetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAllocationBudgetAdjuster struct {
	Step float64
}

var _ AllocationBudgetModifier = (*RoundingAllocationBudgetAdjuster)(nil)

func (r *RoundingAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationBudgetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type AllocationBudgetRetriesOffsetAdjuster struct {
	Weight float64
}

var _ AllocationBudgetModifier = (*AllocationBudgetRetriesOffsetAdjuster)(nil)

func (a *AllocationBudgetRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", a.Weight)
}

func (a *AllocationBudgetRetriesOffsetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	return value + float64(item.Retries)*a.Weight
}

type PercentAllocationBudgetAdjuster struct {
	Percent float64
}

var _ AllocationBudgetModifier = (*PercentAllocationBudgetAdjuster)(nil)

func (p *PercentAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationBudgetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumAllocationBudgetAdjuster struct {
	Minimum float64
}

var _ AllocationBudgetModifier = (*MinimumAllocationBudgetAdjuster)(nil)

func (m *MinimumAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationBudgetAdjuster) Adjust(item *AllocationBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AllocationBudgetEngine runs the allocation budget steps in order and keeps a trace of each.
type AllocationBudgetEngine struct {
	Steps   []AllocationBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationBudgetEngine) Evaluate(item *AllocationBudget) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationBudgetEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationBudgetEngine) EvaluateAll(items []*AllocationBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAllocationBudgetEngine(flagsValue *flags.Registry) *AllocationBudgetEngine {
	return &AllocationBudgetEngine{
		Steps: []AllocationBudgetModifier{
			&TitleAllocationBudgetAdjuster{Factors: map[string]float64{"north": 1.07, "central": 0.77}},
			&FlaggedAllocationBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-budget-lenient",
				Percent: -0.7,
			},
			&RoundingAllocationBudgetAdjuster{Step: 5.0},
			&AllocationBudgetRetriesOffsetAdjuster{Weight: 0.38},
			&PercentAllocationBudgetAdjuster{Percent: 14.4},
			&MinimumAllocationBudgetAdjuster{Minimum: 0.8},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 27215.9,
	}
}

// AllocationBudgetView how screens and exports show a allocation budget.
type AllocationBudgetView struct {
	CodeText    string
	TitleText   string
	PromoCode   string
	Priority    string
	Timezone    string
	Rate        string
	MarginRate  string
	RetriesText string
	Approved    string
	Budget      string
	PinnedText  string
	StatusLabel string
}

func ToAllocationBudgetView(item *AllocationBudget) *AllocationBudgetView {
	return &AllocationBudgetView{
		CodeText:    item.Code,
		TitleText:   item.Title,
		PromoCode:   item.PromoCode,
		Priority:    strconv.Itoa(item.Priority),
		Timezone:    item.Timezone,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		RetriesText: strconv.Itoa(item.Retries),
		Approved:    fmt.Sprintf("%v", item.Approved),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationBudgetViews(items []*AllocationBudget) []*AllocationBudgetView {
	views := []*AllocationBudgetView{}
	for _, item := range items {
		views = append(views, ToAllocationBudgetView(item))
	}
	return views
}

func SumAllocationBudgetView(view *AllocationBudgetView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedPriority) + parsedRate + parsedMarginRate, nil
}

// AllocationBudgetReport totals of allocation budgets by title.
type AllocationBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationBudgetReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAllocationBudgetReport(title string, items []*AllocationBudget, clockValue clock.Clock) *AllocationBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &AllocationBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AllocationBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func AllocationBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
