// Package plan holds the accrual plan records of ledgerops's accrual work, and the rules, stores, and
// calculations around them.
package plan

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualPlanStatus where a accrual plan is in its life cycle.
type AccrualPlanStatus string

const (
	AccrualPlanStatusCreated   AccrualPlanStatus = "created"
	AccrualPlanStatusValidated AccrualPlanStatus = "validated"
	AccrualPlanStatusPublished AccrualPlanStatus = "published"
	AccrualPlanStatusRetired   AccrualPlanStatus = "retired"
)

// AccrualPlan is a accrual plan as the accrual team keeps it.
type AccrualPlan struct {
	Code         string
	Label        string
	Score        float64
	Aisle        string
	SKU          string
	Attempts     int
	Margin       float64
	Summary      string
	ContactEmail string
	Status       AccrualPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualPlan) IsTerminal() bool {
	switch a.Status {
	case AccrualPlanStatusRetired:
		return true
	}
	return false
}

func (a *AccrualPlan) CanMoveTo(next AccrualPlanStatus) bool {
	switch a.Status {
	case AccrualPlanStatusCreated:
		switch next {
		case AccrualPlanStatusValidated:
			return true
		}
		return false
	case AccrualPlanStatusValidated:
		return next == AccrualPlanStatusRetired
	case AccrualPlanStatusPublished:
		switch next {
		case AccrualPlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualPlan) MoveTo(next AccrualPlanStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual plan %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualPlan) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AccrualPlan) EffectiveExposure() float64 {
	return math.Round(float64(a.Attempts)*a.Margin*100) / 100
}

func (a *AccrualPlan) Copy() *AccrualPlan {
	return &AccrualPlan{
		Code:         a.Code,
		Label:        a.Label,
		Score:        a.Score,
		Aisle:        a.Aisle,
		SKU:          a.SKU,
		Attempts:     a.Attempts,
		Margin:       a.Margin,
		Summary:      a.Summary,
		ContactEmail: a.ContactEmail,
		Status:       a.Status,
	}
}

func (a *AccrualPlan) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualPlan starts a accrual plan in status created.
func NewAccrualPlan(code string, label string) *AccrualPlan {
	return &AccrualPlan{
		Code:         code,
		Label:        label,
		Score:        0.0,
		Aisle:        "",
		SKU:          "",
		Attempts:     0,
		Margin:       0.0,
		Summary:      "",
		ContactEmail: "",
		Status:       AccrualPlanStatusCreated,
	}
}

// AccrualPlanRule is a rule a accrual plan must pass. Check returns its problems, or none.
type AccrualPlanRule interface {
	Check(item *AccrualPlan) []string
}

type AccrualPlanRequiredSKURule struct {
	Message string
}

var _ AccrualPlanRule = (*AccrualPlanRequiredSKURule)(nil)

func (a *AccrualPlanRequiredSKURule) Check(item *AccrualPlan) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualPlanCodeLengthRule struct {
	MaxLength int
}

var _ AccrualPlanRule = (*AccrualPlanCodeLengthRule)(nil)

func (a *AccrualPlanCodeLengthRule) Check(item *AccrualPlan) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualPlanMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualPlanRule = (*AccrualPlanMarginRangeRule)(nil)

func (a *AccrualPlanMarginRangeRule) Check(item *AccrualPlan) []string {
	value := item.Margin
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualPlanValidator runs every rule of a accrual plan.
type AccrualPlanValidator struct {
	Rules []AccrualPlanRule
}

func (a *AccrualPlanValidator) Validate(item *AccrualPlan) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualPlanValidator) RequireValid(item *AccrualPlan) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualPlanValidator) ValidateAll(items []*AccrualPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualPlanValidator() *AccrualPlanValidator {
	return &AccrualPlanValidator{
		Rules: []AccrualPlanRule{
			&AccrualPlanRequiredSKURule{Message: "accrual plan needs an entry"},
			&AccrualPlanCodeLengthRule{MaxLength: 1000},
			&AccrualPlanMarginRangeRule{Min: 4.0, Max: 3989.6},
		},
	}
}

// AccrualPlanStore keeps accrual plans by code.
type AccrualPlanStore interface {
	Find(code string) (*AccrualPlan, bool)
	Save(item *AccrualPlan)
	Remove(code string) bool
	List() []*AccrualPlan
}

// MemoryAccrualPlanStore keeps records in memory, in the order they were first saved.
type MemoryAccrualPlanStore struct {
	Items map[string]*AccrualPlan
	Order []string
}

var _ AccrualPlanStore = (*MemoryAccrualPlanStore)(nil)

func (m *MemoryAccrualPlanStore) Find(code string) (*AccrualPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualPlanStore) Save(item *AccrualPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualPlanStore) Remove(code string) bool {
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

func (m *MemoryAccrualPlanStore) List() []*AccrualPlan {
	out := []*AccrualPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualPlanStore() AccrualPlanStore {
	return &MemoryAccrualPlanStore{Items: map[string]*AccrualPlan{}, Order: []string{}}
}

// CachedAccrualPlanStore serves reads from a short-lived cache in front of another store.
type CachedAccrualPlanStore struct {
	Inner  AccrualPlanStore
	Cache  *cache.TTLCache[*AccrualPlan]
	Hits   int
	Misses int
}

var _ AccrualPlanStore = (*CachedAccrualPlanStore)(nil)

func (c *CachedAccrualPlanStore) Find(code string) (*AccrualPlan, bool) {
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

func (c *CachedAccrualPlanStore) Save(item *AccrualPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualPlanStore) List() []*AccrualPlan {
	return c.Inner.List()
}

func NewCachedAccrualPlanStore(inner AccrualPlanStore, ttl int, clockValue clock.Clock) AccrualPlanStore {
	return &CachedAccrualPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualPlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualPlanQuery selects accrual plans. Empty fields match all.
type AccrualPlanQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (a *AccrualPlanQuery) Matches(item *AccrualPlan) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Attempts < a.MinAttempts {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualPlanQuery) Apply(items []*AccrualPlan) []*AccrualPlan {
	matched := collections.Filter(items, func(candidate *AccrualPlan) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualPlans(store AccrualPlanStore, query *AccrualPlanQuery) []*AccrualPlan {
	return query.Apply(store.List())
}

func MergeAccrualPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// AccrualPlanBudgetFit counts how many amounts fit in a budget of 27269.0, in order.
func AccrualPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27269.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
