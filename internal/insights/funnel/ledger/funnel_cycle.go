package ledger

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

// FunnelCycleStatus where a funnel cycle is in its life cycle.
type FunnelCycleStatus string

const (
	FunnelCycleStatusOpen     FunnelCycleStatus = "open"
	FunnelCycleStatusInReview FunnelCycleStatus = "in_review"
	FunnelCycleStatusResolved FunnelCycleStatus = "resolved"
	FunnelCycleStatusReopened FunnelCycleStatus = "reopened"
	FunnelCycleStatusArchived FunnelCycleStatus = "archived"
)

// FunnelCycle is one funnel cycle, with what the planners need to act on it.
type FunnelCycle struct {
	Code         string
	Title        string
	Rate         float64
	LeadTimeDays int
	Currency     string
	Maximum      float64
	PromoCode    string
	Quantity     int
	Approved     bool
	Active       bool
	Status       FunnelCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelCycle) IsTerminal() bool {
	switch f.Status {
	case FunnelCycleStatusArchived:
		return true
	}
	return false
}

func (f *FunnelCycle) CanMoveTo(next FunnelCycleStatus) bool {
	switch f.Status {
	case FunnelCycleStatusOpen:
		return next == FunnelCycleStatusArchived
	case FunnelCycleStatusInReview:
		return next == FunnelCycleStatusArchived
	case FunnelCycleStatusResolved:
		switch next {
		case FunnelCycleStatusReopened:
			return true
		}
		return false
	case FunnelCycleStatusReopened:
		switch next {
		case FunnelCycleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelCycle) MoveTo(next FunnelCycleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel cycle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelCycle) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelCycle) WeightedValue() float64 {
	return math.Round((f.Rate+f.Maximum)*100) / 100
}

func (f *FunnelCycle) Copy() *FunnelCycle {
	return &FunnelCycle{
		Code:         f.Code,
		Title:        f.Title,
		Rate:         f.Rate,
		LeadTimeDays: f.LeadTimeDays,
		Currency:     f.Currency,
		Maximum:      f.Maximum,
		PromoCode:    f.PromoCode,
		Quantity:     f.Quantity,
		Approved:     f.Approved,
		Active:       f.Active,
		Status:       f.Status,
	}
}

func (f *FunnelCycle) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelCycle starts a funnel cycle in status open.
func NewFunnelCycle(code string, title string) *FunnelCycle {
	return &FunnelCycle{
		Code:         code,
		Title:        title,
		Rate:         0.0,
		LeadTimeDays: 0,
		Currency:     "",
		Maximum:      0.0,
		PromoCode:    "",
		Quantity:     0,
		Approved:     false,
		Active:       false,
		Status:       FunnelCycleStatusOpen,
	}
}

// FunnelCycleRule is a rule a funnel cycle must pass. Check returns its problems, or none.
type FunnelCycleRule interface {
	Check(item *FunnelCycle) []string
}

type FunnelCycleRequiredCurrencyRule struct {
	Message string
}

var _ FunnelCycleRule = (*FunnelCycleRequiredCurrencyRule)(nil)

func (f *FunnelCycleRequiredCurrencyRule) Check(item *FunnelCycle) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelCycleRateRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelCycleRule = (*FunnelCycleRateRangeRule)(nil)

func (f *FunnelCycleRateRangeRule) Check(item *FunnelCycle) []string {
	value := item.Rate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelCycleRequiredCodeRule struct {
	Message string
}

var _ FunnelCycleRule = (*FunnelCycleRequiredCodeRule)(nil)

func (f *FunnelCycleRequiredCodeRule) Check(item *FunnelCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelCycleRequiredTitleRule struct {
	Message string
}

var _ FunnelCycleRule = (*FunnelCycleRequiredTitleRule)(nil)

func (f *FunnelCycleRequiredTitleRule) Check(item *FunnelCycle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelCycleApprovedGuardRule struct {
	Limit float64
}

var _ FunnelCycleRule = (*FunnelCycleApprovedGuardRule)(nil)

func (f *FunnelCycleApprovedGuardRule) Check(item *FunnelCycle) []string {
	if item.Approved && item.Rate > f.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while approved", item.Rate, f.Limit)}
	}
	return []string{}
}

type FunnelCycleCodePrefixRule struct {
	Prefix string
}

var _ FunnelCycleRule = (*FunnelCycleCodePrefixRule)(nil)

func (f *FunnelCycleCodePrefixRule) Check(item *FunnelCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FunnelCycleValidator runs every rule of a funnel cycle.
type FunnelCycleValidator struct {
	Rules []FunnelCycleRule
}

func (f *FunnelCycleValidator) Validate(item *FunnelCycle) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelCycleValidator) RequireValid(item *FunnelCycle) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelCycleValidator) ValidateAll(items []*FunnelCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelCycleValidator() *FunnelCycleValidator {
	return &FunnelCycleValidator{
		Rules: []FunnelCycleRule{
			&FunnelCycleRequiredCurrencyRule{Message: "funnel cycle needs an entry"},
			&FunnelCycleRateRangeRule{Min: 6.4, Max: 2368.2},
			&FunnelCycleRequiredCodeRule{Message: "funnel cycle needs a value"},
			&FunnelCycleRequiredTitleRule{Message: "funnel cycle needs a value"},
			&FunnelCycleApprovedGuardRule{Limit: 1.7},
			&FunnelCycleCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// FunnelCycleStore keeps funnel cycles by code.
type FunnelCycleStore interface {
	Find(code string) (*FunnelCycle, bool)
	Save(item *FunnelCycle)
	Remove(code string) bool
	List() []*FunnelCycle
}

// MemoryFunnelCycleStore keeps records in memory, in the order they were first saved.
type MemoryFunnelCycleStore struct {
	Items map[string]*FunnelCycle
	Order []string
}

var _ FunnelCycleStore = (*MemoryFunnelCycleStore)(nil)

func (m *MemoryFunnelCycleStore) Find(code string) (*FunnelCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelCycleStore) Save(item *FunnelCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelCycleStore) Remove(code string) bool {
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

func (m *MemoryFunnelCycleStore) List() []*FunnelCycle {
	out := []*FunnelCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelCycleStore() FunnelCycleStore {
	return &MemoryFunnelCycleStore{Items: map[string]*FunnelCycle{}, Order: []string{}}
}

// CachedFunnelCycleStore serves reads from a short-lived cache in front of another store.
type CachedFunnelCycleStore struct {
	Inner  FunnelCycleStore
	Cache  *cache.TTLCache[*FunnelCycle]
	Hits   int
	Misses int
}

var _ FunnelCycleStore = (*CachedFunnelCycleStore)(nil)

func (c *CachedFunnelCycleStore) Find(code string) (*FunnelCycle, bool) {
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

func (c *CachedFunnelCycleStore) Save(item *FunnelCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelCycleStore) List() []*FunnelCycle {
	return c.Inner.List()
}

func NewCachedFunnelCycleStore(inner FunnelCycleStore, ttl int, clockValue clock.Clock) FunnelCycleStore {
	return &CachedFunnelCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelCycle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelCycleQuery selects funnel cycles. Empty fields match all.
type FunnelCycleQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (f *FunnelCycleQuery) Matches(item *FunnelCycle) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Maximum < f.MinMaximum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelCycleQuery) Apply(items []*FunnelCycle) []*FunnelCycle {
	matched := collections.Filter(items, func(candidate *FunnelCycle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelCycles(store FunnelCycleStore, query *FunnelCycleQuery) []*FunnelCycle {
	return query.Apply(store.List())
}

// ProbeFunnelCycle runs the default retry policy against a probe that succeeds late.
func ProbeFunnelCycle() int {
	policy := retry.DefaultPolicy("funnel-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FunnelCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FunnelCycleBudgetFit counts how many amounts fit in a budget of 18723.0, in order.
func FunnelCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18723.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FunnelCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
