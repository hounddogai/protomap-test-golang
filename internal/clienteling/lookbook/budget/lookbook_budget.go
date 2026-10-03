// Package budget holds the lookbook budget records of clienteling's lookbook work, and the rules, stores, and
// calculations around them.
package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookBudgetStatus where a lookbook budget is in its life cycle.
type LookbookBudgetStatus string

const (
	LookbookBudgetStatusProposed  LookbookBudgetStatus = "proposed"
	LookbookBudgetStatusApproved  LookbookBudgetStatus = "approved"
	LookbookBudgetStatusRejected  LookbookBudgetStatus = "rejected"
	LookbookBudgetStatusWithdrawn LookbookBudgetStatus = "withdrawn"
)

// LookbookBudget is a lookbook budget as the lookbook team keeps it.
type LookbookBudget struct {
	Code       string
	Title      string
	Aisle      string
	VendorID   string
	BasketSize int
	Budget     float64
	Visible    bool
	Country    string
	Status     LookbookBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookBudget) IsTerminal() bool {
	switch l.Status {
	case LookbookBudgetStatusWithdrawn:
		return true
	}
	return false
}

func (l *LookbookBudget) CanMoveTo(next LookbookBudgetStatus) bool {
	switch l.Status {
	case LookbookBudgetStatusProposed:
		return next == LookbookBudgetStatusApproved || next == LookbookBudgetStatusWithdrawn
	case LookbookBudgetStatusApproved:
		switch next {
		case LookbookBudgetStatusRejected, LookbookBudgetStatusWithdrawn:
			return true
		}
		return false
	case LookbookBudgetStatusRejected:
		return next == LookbookBudgetStatusWithdrawn
	}
	return false
}

func (l *LookbookBudget) MoveTo(next LookbookBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookBudget) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LookbookBudget) AdjustedTotal() float64 {
	return math.Round((float64(l.BasketSize)+l.Budget)*100) / 100
}

func (l *LookbookBudget) Copy() *LookbookBudget {
	return &LookbookBudget{
		Code:       l.Code,
		Title:      l.Title,
		Aisle:      l.Aisle,
		VendorID:   l.VendorID,
		BasketSize: l.BasketSize,
		Budget:     l.Budget,
		Visible:    l.Visible,
		Country:    l.Country,
		Status:     l.Status,
	}
}

func (l *LookbookBudget) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLookbookBudget starts a lookbook budget in status proposed.
func NewLookbookBudget(code string, title string) *LookbookBudget {
	return &LookbookBudget{
		Code:       code,
		Title:      title,
		Aisle:      "",
		VendorID:   "",
		BasketSize: 0,
		Budget:     0.0,
		Visible:    false,
		Country:    "",
		Status:     LookbookBudgetStatusProposed,
	}
}

// LookbookBudgetRule is a rule a lookbook budget must pass. Check returns its problems, or none.
type LookbookBudgetRule interface {
	Check(item *LookbookBudget) []string
}

type LookbookBudgetBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookBudgetRule = (*LookbookBudgetBudgetRangeRule)(nil)

func (l *LookbookBudgetBudgetRangeRule) Check(item *LookbookBudget) []string {
	value := item.Budget
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookBudgetCodeLengthRule struct {
	MaxLength int
}

var _ LookbookBudgetRule = (*LookbookBudgetCodeLengthRule)(nil)

func (l *LookbookBudgetCodeLengthRule) Check(item *LookbookBudget) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookBudgetVisibleGuardRule struct {
	Limit int
}

var _ LookbookBudgetRule = (*LookbookBudgetVisibleGuardRule)(nil)

func (l *LookbookBudgetVisibleGuardRule) Check(item *LookbookBudget) []string {
	if item.Visible && item.BasketSize > l.Limit {
		return []string{fmt.Sprintf("basket size %v exceeds %v while visible", item.BasketSize, l.Limit)}
	}
	return []string{}
}

// LookbookBudgetValidator runs every rule of a lookbook budget.
type LookbookBudgetValidator struct {
	Rules []LookbookBudgetRule
}

func (l *LookbookBudgetValidator) Validate(item *LookbookBudget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookBudgetValidator) RequireValid(item *LookbookBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookBudgetValidator) ValidateAll(items []*LookbookBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookBudgetValidator() *LookbookBudgetValidator {
	return &LookbookBudgetValidator{
		Rules: []LookbookBudgetRule{
			&LookbookBudgetBudgetRangeRule{Min: 8.7, Max: 535.9},
			&LookbookBudgetCodeLengthRule{MaxLength: 86400},
			&LookbookBudgetVisibleGuardRule{Limit: 16},
		},
	}
}

// LookbookBudgetStore keeps lookbook budgets by code.
type LookbookBudgetStore interface {
	Find(code string) (*LookbookBudget, bool)
	Save(item *LookbookBudget)
	Remove(code string) bool
	List() []*LookbookBudget
}

// MemoryLookbookBudgetStore keeps records in memory, in the order they were first saved.
type MemoryLookbookBudgetStore struct {
	Items map[string]*LookbookBudget
	Order []string
}

var _ LookbookBudgetStore = (*MemoryLookbookBudgetStore)(nil)

func (m *MemoryLookbookBudgetStore) Find(code string) (*LookbookBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookBudgetStore) Save(item *LookbookBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookBudgetStore) Remove(code string) bool {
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

func (m *MemoryLookbookBudgetStore) List() []*LookbookBudget {
	out := []*LookbookBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookBudgetStore() LookbookBudgetStore {
	return &MemoryLookbookBudgetStore{Items: map[string]*LookbookBudget{}, Order: []string{}}
}

// CachedLookbookBudgetStore serves reads from a short-lived cache in front of another store.
type CachedLookbookBudgetStore struct {
	Inner  LookbookBudgetStore
	Cache  *cache.TTLCache[*LookbookBudget]
	Hits   int
	Misses int
}

var _ LookbookBudgetStore = (*CachedLookbookBudgetStore)(nil)

func (c *CachedLookbookBudgetStore) Find(code string) (*LookbookBudget, bool) {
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

func (c *CachedLookbookBudgetStore) Save(item *LookbookBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookBudgetStore) List() []*LookbookBudget {
	return c.Inner.List()
}

func NewCachedLookbookBudgetStore(inner LookbookBudgetStore, ttl int, clockValue clock.Clock) LookbookBudgetStore {
	return &CachedLookbookBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookBudgetQuery selects lookbook budgets. Empty fields match all.
type LookbookBudgetQuery struct {
	Country   string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (l *LookbookBudgetQuery) Matches(item *LookbookBudget) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Budget < l.MinBudget {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookBudgetQuery) Apply(items []*LookbookBudget) []*LookbookBudget {
	matched := collections.Filter(items, func(candidate *LookbookBudget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookBudgets(store LookbookBudgetStore, query *LookbookBudgetQuery) []*LookbookBudget {
	return query.Apply(store.List())
}

// LookbookBudgetAdjuster is one step of the lookbook budget calculation.
type LookbookBudgetAdjuster interface {
	Describe() string
	Adjust(item *LookbookBudget, value float64) float64
}

type PercentLookbookBudgetAdjuster struct {
	Percent float64
}

var _ LookbookBudgetAdjuster = (*PercentLookbookBudgetAdjuster)(nil)

func (p *PercentLookbookBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookBudgetAdjuster) Adjust(item *LookbookBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLookbookBudgetAdjuster struct {
	Step float64
}

var _ LookbookBudgetAdjuster = (*RoundingLookbookBudgetAdjuster)(nil)

func (r *RoundingLookbookBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookBudgetAdjuster) Adjust(item *LookbookBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryLookbookBudgetAdjuster struct {
	Factors map[string]float64
}

var _ LookbookBudgetAdjuster = (*CountryLookbookBudgetAdjuster)(nil)

func (c *CountryLookbookBudgetAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLookbookBudgetAdjuster) Adjust(item *LookbookBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLookbookBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookBudgetAdjuster = (*TieredLookbookBudgetAdjuster)(nil)

func (tlba *TieredLookbookBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlba.Bounds))
}

func (tlba *TieredLookbookBudgetAdjuster) Adjust(item *LookbookBudget, value float64) float64 {
	for index := range len(tlba.Bounds) {
		if value <= tlba.Bounds[index] && index < len(tlba.Rates) {
			return value * tlba.Rates[index]
		}
	}
	return value
}

type LookbookBudgetBudgetOffsetAdjuster struct {
	Weight float64
}

var _ LookbookBudgetAdjuster = (*LookbookBudgetBudgetOffsetAdjuster)(nil)

func (l *LookbookBudgetBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", l.Weight)
}

func (l *LookbookBudgetBudgetOffsetAdjuster) Adjust(item *LookbookBudget, value float64) float64 {
	return value + item.Budget*l.Weight
}

// LookbookBudgetEngine runs the lookbook budget steps in order and keeps a trace of each.
type LookbookBudgetEngine struct {
	Steps   []LookbookBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookBudgetEngine) Price(item *LookbookBudget) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookBudgetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookBudgetEngine) EvaluateAll(items []*LookbookBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookBudgetEngine() *LookbookBudgetEngine {
	return &LookbookBudgetEngine{
		Steps: []LookbookBudgetAdjuster{
			&PercentLookbookBudgetAdjuster{Percent: -24.7},
			&RoundingLookbookBudgetAdjuster{Step: 0.5},
			&CountryLookbookBudgetAdjuster{
				Factors: map[string]float64{"north": 0.76, "online": 0.73, "west": 0.92},
			},
			&TieredLookbookBudgetAdjuster{Bounds: []float64{2374.0, 2659.0}, Rates: []float64{1.03, 0.99}},
			&LookbookBudgetBudgetOffsetAdjuster{Weight: 0.65},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 16979.4,
	}
}

func LookbookBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func LookbookBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeLookbookBudget runs the default retry policy against a probe that succeeds late.
func ProbeLookbookBudget() int {
	policy := retry.DefaultPolicy("lookbook-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LookbookBudgetBudgetFit counts how many amounts fit in a budget of 13353.0, in order.
func LookbookBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13353.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
