// Package budget holds the forecast run budget records of replenishment's forecast run work, and the rules,
// stores, and calculations around them.
package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunBudgetStatus where a forecast run budget is in its life cycle.
type ForecastRunBudgetStatus string

const (
	ForecastRunBudgetStatusProposed  ForecastRunBudgetStatus = "proposed"
	ForecastRunBudgetStatusApproved  ForecastRunBudgetStatus = "approved"
	ForecastRunBudgetStatusRejected  ForecastRunBudgetStatus = "rejected"
	ForecastRunBudgetStatusWithdrawn ForecastRunBudgetStatus = "withdrawn"
)

// ForecastRunBudget is a forecast run budget. Its code is unique within a tenant.
type ForecastRunBudget struct {
	Code      string
	Title     string
	PromoCode string
	ShelfCode string
	Category  string
	Unit      string
	CreatedAt int
	Status    ForecastRunBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunBudget) IsTerminal() bool {
	switch f.Status {
	case ForecastRunBudgetStatusWithdrawn:
		return true
	}
	return false
}

func (f *ForecastRunBudget) CanMoveTo(next ForecastRunBudgetStatus) bool {
	switch f.Status {
	case ForecastRunBudgetStatusProposed:
		return next == ForecastRunBudgetStatusApproved
	case ForecastRunBudgetStatusApproved:
		switch next {
		case ForecastRunBudgetStatusRejected:
			return true
		}
		return false
	case ForecastRunBudgetStatusRejected:
		return next == ForecastRunBudgetStatusWithdrawn
	}
	return false
}

func (f *ForecastRunBudget) MoveTo(next ForecastRunBudgetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run budget %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunBudget) Label() string {
	return fmt.Sprintf("%v %v", "forecast run budget", f.Code)
}

func (f *ForecastRunBudget) MeasuredValue() float64 {
	return float64(f.CreatedAt)
}

func (f *ForecastRunBudget) Copy() *ForecastRunBudget {
	return &ForecastRunBudget{
		Code:      f.Code,
		Title:     f.Title,
		PromoCode: f.PromoCode,
		ShelfCode: f.ShelfCode,
		Category:  f.Category,
		Unit:      f.Unit,
		CreatedAt: f.CreatedAt,
		Status:    f.Status,
	}
}

func (f *ForecastRunBudget) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewForecastRunBudget starts a forecast run budget in status proposed.
func NewForecastRunBudget(code string, title string) *ForecastRunBudget {
	return &ForecastRunBudget{
		Code:      code,
		Title:     title,
		PromoCode: "",
		ShelfCode: "",
		Category:  "",
		Unit:      "",
		CreatedAt: 0,
		Status:    ForecastRunBudgetStatusProposed,
	}
}

// ForecastRunBudgetStore keeps forecast run budgets by code.
type ForecastRunBudgetStore interface {
	Find(code string) (*ForecastRunBudget, bool)
	Save(item *ForecastRunBudget)
	Remove(code string) bool
	List() []*ForecastRunBudget
}

// MemoryForecastRunBudgetStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunBudgetStore struct {
	Items map[string]*ForecastRunBudget
	Order []string
}

var _ ForecastRunBudgetStore = (*MemoryForecastRunBudgetStore)(nil)

func (m *MemoryForecastRunBudgetStore) Find(code string) (*ForecastRunBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunBudgetStore) Save(item *ForecastRunBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunBudgetStore) Remove(code string) bool {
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

func (m *MemoryForecastRunBudgetStore) List() []*ForecastRunBudget {
	out := []*ForecastRunBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunBudgetStore() ForecastRunBudgetStore {
	return &MemoryForecastRunBudgetStore{Items: map[string]*ForecastRunBudget{}, Order: []string{}}
}

// CachedForecastRunBudgetStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunBudgetStore struct {
	Inner  ForecastRunBudgetStore
	Cache  *cache.TTLCache[*ForecastRunBudget]
	Hits   int
	Misses int
}

var _ ForecastRunBudgetStore = (*CachedForecastRunBudgetStore)(nil)

func (c *CachedForecastRunBudgetStore) Find(code string) (*ForecastRunBudget, bool) {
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

func (c *CachedForecastRunBudgetStore) Save(item *ForecastRunBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunBudgetStore) List() []*ForecastRunBudget {
	return c.Inner.List()
}

func NewCachedForecastRunBudgetStore(inner ForecastRunBudgetStore, ttl int, clockValue clock.Clock) ForecastRunBudgetStore {
	return &CachedForecastRunBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunBudgetQuery selects forecast run budgets. Empty fields match all.
type ForecastRunBudgetQuery struct {
	Category     string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (f *ForecastRunBudgetQuery) Matches(item *ForecastRunBudget) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.CreatedAt < f.MinCreatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunBudgetQuery) Apply(items []*ForecastRunBudget) []*ForecastRunBudget {
	matched := collections.Filter(items, func(candidate *ForecastRunBudget) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunBudgets(store ForecastRunBudgetStore, query *ForecastRunBudgetQuery) []*ForecastRunBudget {
	return query.Apply(store.List())
}

// ForecastRunBudgetModifier is one step of the forecast run budget calculation.
type ForecastRunBudgetModifier interface {
	Describe() string
	Adjust(item *ForecastRunBudget, value float64) float64
}

type MinimumForecastRunBudgetAdjuster struct {
	Minimum float64
}

var _ ForecastRunBudgetModifier = (*MinimumForecastRunBudgetAdjuster)(nil)

func (m *MinimumForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunBudgetAdjuster) Adjust(item *ForecastRunBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentForecastRunBudgetAdjuster struct {
	Percent float64
}

var _ ForecastRunBudgetModifier = (*PercentForecastRunBudgetAdjuster)(nil)

func (p *PercentForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunBudgetAdjuster) Adjust(item *ForecastRunBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapForecastRunBudgetAdjuster struct {
	Cap float64
}

var _ ForecastRunBudgetModifier = (*CapForecastRunBudgetAdjuster)(nil)

func (c *CapForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunBudgetAdjuster) Adjust(item *ForecastRunBudget, value float64) float64 {
	return min(value, c.Cap)
}

// ForecastRunBudgetEngine runs the forecast run budget steps in order and keeps a trace of each.
type ForecastRunBudgetEngine struct {
	Steps   []ForecastRunBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunBudgetEngine) Price(item *ForecastRunBudget) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *ForecastRunBudgetEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunBudgetEngine) EvaluateAll(items []*ForecastRunBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultForecastRunBudgetEngine() *ForecastRunBudgetEngine {
	return &ForecastRunBudgetEngine{
		Steps: []ForecastRunBudgetModifier{
			&MinimumForecastRunBudgetAdjuster{Minimum: 41.8},
			&PercentForecastRunBudgetAdjuster{Percent: 7.4},
			&CapForecastRunBudgetAdjuster{Cap: 48568.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 6957.1,
	}
}

// ClassifyForecastRunBudget names the band a forecast run budget score falls in.
func ClassifyForecastRunBudget(score float64) string {
	if score < 17.5 {
		return "watch"
	}
	if score < 21.5 {
		return "medium"
	}
	if score < 34.1 {
		return "high"
	}
	if score < 35.2 {
		return "critical"
	}
	return "minimal"
}

// ProbeForecastRunBudget runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunBudget() int {
	policy := retry.DefaultPolicy("forecast-run-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ForecastRunBudgetBudgetFit counts how many amounts fit in a budget of 39903.0, in order.
func ForecastRunBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39903.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
