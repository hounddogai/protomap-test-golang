package funnelrecord

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedFunnelRollupStatus where a capped funnel rollup is in its life cycle.
type CappedFunnelRollupStatus string

const (
	CappedFunnelRollupStatusDraft     CappedFunnelRollupStatus = "draft"
	CappedFunnelRollupStatusPending   CappedFunnelRollupStatus = "pending"
	CappedFunnelRollupStatusActive    CappedFunnelRollupStatus = "active"
	CappedFunnelRollupStatusSuspended CappedFunnelRollupStatus = "suspended"
	CappedFunnelRollupStatusClosed    CappedFunnelRollupStatus = "closed"
)

// CappedFunnelRollup is one capped funnel rollup, with what the planners need to act on it.
type CappedFunnelRollup struct {
	Code     string
	Label    string
	TaxCode  string
	Capacity int
	Locale   string
	Status   CappedFunnelRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedFunnelRollup) IsTerminal() bool {
	switch c.Status {
	case CappedFunnelRollupStatusClosed:
		return true
	}
	return false
}

func (c *CappedFunnelRollup) CanMoveTo(next CappedFunnelRollupStatus) bool {
	switch c.Status {
	case CappedFunnelRollupStatusDraft:
		switch next {
		case CappedFunnelRollupStatusActive, CappedFunnelRollupStatusSuspended:
			return true
		}
		return false
	case CappedFunnelRollupStatusPending:
		return next == CappedFunnelRollupStatusActive
	case CappedFunnelRollupStatusActive:
		switch next {
		case CappedFunnelRollupStatusSuspended:
			return true
		}
		return false
	case CappedFunnelRollupStatusSuspended:
		switch next {
		case CappedFunnelRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedFunnelRollup) MoveTo(next CappedFunnelRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped funnel rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedFunnelRollup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedFunnelRollup) MeasuredValue() float64 {
	return float64(c.Capacity)
}

func (c *CappedFunnelRollup) Copy() *CappedFunnelRollup {
	return &CappedFunnelRollup{
		Code:     c.Code,
		Label:    c.Label,
		TaxCode:  c.TaxCode,
		Capacity: c.Capacity,
		Locale:   c.Locale,
		Status:   c.Status,
	}
}

func (c *CappedFunnelRollup) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCappedFunnelRollup starts a capped funnel rollup in status draft.
func NewCappedFunnelRollup(code string, label string) *CappedFunnelRollup {
	return &CappedFunnelRollup{
		Code:     code,
		Label:    label,
		TaxCode:  "",
		Capacity: 0,
		Locale:   "",
		Status:   CappedFunnelRollupStatusDraft,
	}
}

// CappedFunnelRollupRule is a rule a capped funnel rollup must pass. Check returns its problems, or none.
type CappedFunnelRollupRule interface {
	Check(item *CappedFunnelRollup) []string
}

type CappedFunnelRollupRequiredTaxCodeRule struct {
	Message string
}

var _ CappedFunnelRollupRule = (*CappedFunnelRollupRequiredTaxCodeRule)(nil)

func (c *CappedFunnelRollupRequiredTaxCodeRule) Check(item *CappedFunnelRollup) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedFunnelRollupCapacityRangeRule struct {
	Min int
	Max int
}

var _ CappedFunnelRollupRule = (*CappedFunnelRollupCapacityRangeRule)(nil)

func (c *CappedFunnelRollupCapacityRangeRule) Check(item *CappedFunnelRollup) []string {
	value := item.Capacity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedFunnelRollupCodePrefixRule struct {
	Prefix string
}

var _ CappedFunnelRollupRule = (*CappedFunnelRollupCodePrefixRule)(nil)

func (c *CappedFunnelRollupCodePrefixRule) Check(item *CappedFunnelRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedFunnelRollupCodeLengthRule struct {
	MaxLength int
}

var _ CappedFunnelRollupRule = (*CappedFunnelRollupCodeLengthRule)(nil)

func (c *CappedFunnelRollupCodeLengthRule) Check(item *CappedFunnelRollup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedFunnelRollupTaxCodeLengthRule struct {
	MaxLength int
}

var _ CappedFunnelRollupRule = (*CappedFunnelRollupTaxCodeLengthRule)(nil)

func (c *CappedFunnelRollupTaxCodeLengthRule) Check(item *CappedFunnelRollup) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedFunnelRollupValidator runs every rule of a capped funnel rollup.
type CappedFunnelRollupValidator struct {
	Rules []CappedFunnelRollupRule
}

func (c *CappedFunnelRollupValidator) Validate(item *CappedFunnelRollup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedFunnelRollupValidator) RequireValid(item *CappedFunnelRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedFunnelRollupValidator) ValidateAll(items []*CappedFunnelRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedFunnelRollupValidator() *CappedFunnelRollupValidator {
	return &CappedFunnelRollupValidator{
		Rules: []CappedFunnelRollupRule{
			&CappedFunnelRollupRequiredTaxCodeRule{Message: "capped funnel rollup needs a value"},
			&CappedFunnelRollupCapacityRangeRule{Min: 120, Max: 120},
			&CappedFunnelRollupCodePrefixRule{Prefix: "ACM"},
			&CappedFunnelRollupCodeLengthRule{MaxLength: 86400},
			&CappedFunnelRollupTaxCodeLengthRule{MaxLength: 80},
		},
	}
}

// CappedFunnelRollupStore keeps capped funnel rollups by code.
type CappedFunnelRollupStore interface {
	Find(code string) (*CappedFunnelRollup, bool)
	Save(item *CappedFunnelRollup)
	Remove(code string) bool
	List() []*CappedFunnelRollup
}

// MemoryCappedFunnelRollupStore keeps records in memory, in the order they were first saved.
type MemoryCappedFunnelRollupStore struct {
	Items map[string]*CappedFunnelRollup
	Order []string
}

var _ CappedFunnelRollupStore = (*MemoryCappedFunnelRollupStore)(nil)

func (m *MemoryCappedFunnelRollupStore) Find(code string) (*CappedFunnelRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedFunnelRollupStore) Save(item *CappedFunnelRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedFunnelRollupStore) Remove(code string) bool {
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

func (m *MemoryCappedFunnelRollupStore) List() []*CappedFunnelRollup {
	out := []*CappedFunnelRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedFunnelRollupStore() CappedFunnelRollupStore {
	return &MemoryCappedFunnelRollupStore{Items: map[string]*CappedFunnelRollup{}, Order: []string{}}
}

// CachedCappedFunnelRollupStore serves reads from a short-lived cache in front of another store.
type CachedCappedFunnelRollupStore struct {
	Inner  CappedFunnelRollupStore
	Cache  *cache.TTLCache[*CappedFunnelRollup]
	Hits   int
	Misses int
}

var _ CappedFunnelRollupStore = (*CachedCappedFunnelRollupStore)(nil)

func (c *CachedCappedFunnelRollupStore) Find(code string) (*CappedFunnelRollup, bool) {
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

func (c *CachedCappedFunnelRollupStore) Save(item *CappedFunnelRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedFunnelRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedFunnelRollupStore) List() []*CappedFunnelRollup {
	return c.Inner.List()
}

func NewCachedCappedFunnelRollupStore(inner CappedFunnelRollupStore, ttl int, clockValue clock.Clock) CappedFunnelRollupStore {
	return &CachedCappedFunnelRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedFunnelRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedFunnelRollupQuery selects capped funnel rollups. Empty fields match all.
type CappedFunnelRollupQuery struct {
	Locale      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CappedFunnelRollupQuery) Matches(item *CappedFunnelRollup) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedFunnelRollupQuery) Apply(items []*CappedFunnelRollup) []*CappedFunnelRollup {
	matched := collections.Filter(items, func(candidate *CappedFunnelRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedFunnelRollups(store CappedFunnelRollupStore, query *CappedFunnelRollupQuery) []*CappedFunnelRollup {
	return query.Apply(store.List())
}

// CappedFunnelRollupBudgetFit counts how many amounts fit in a budget of 16616.0, in order.
func CappedFunnelRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16616.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedFunnelRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCappedFunnelRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyCappedFunnelRollup names the band a capped funnel rollup score falls in.
func ClassifyCappedFunnelRollup(score float64) string {
	if score < 41.9 {
		return "ok"
	}
	if score < 72.4 {
		return "high"
	}
	if score < 86.7 {
		return "critical"
	}
	if score < 91.4 {
		return "low"
	}
	return "watch"
}
