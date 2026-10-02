package bundle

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

// CashDrawerBatchStatus where a cash drawer batch is in its life cycle.
type CashDrawerBatchStatus string

const (
	CashDrawerBatchStatusOpen     CashDrawerBatchStatus = "open"
	CashDrawerBatchStatusInReview CashDrawerBatchStatus = "in_review"
	CashDrawerBatchStatusResolved CashDrawerBatchStatus = "resolved"
	CashDrawerBatchStatusReopened CashDrawerBatchStatus = "reopened"
	CashDrawerBatchStatusArchived CashDrawerBatchStatus = "archived"
)

// CashDrawerBatch is a cash drawer batch. Its code is unique within a tenant.
type CashDrawerBatch struct {
	Code      string
	Name      string
	Minimum   float64
	Attempts  int
	ListPrice float64
	Budget    float64
	Category  string
	Status    CashDrawerBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerBatch) IsTerminal() bool {
	switch c.Status {
	case CashDrawerBatchStatusArchived:
		return true
	}
	return false
}

func (c *CashDrawerBatch) CanMoveTo(next CashDrawerBatchStatus) bool {
	switch c.Status {
	case CashDrawerBatchStatusOpen:
		switch next {
		case CashDrawerBatchStatusInReview, CashDrawerBatchStatusArchived:
			return true
		}
		return false
	case CashDrawerBatchStatusInReview:
		return next == CashDrawerBatchStatusResolved
	case CashDrawerBatchStatusResolved:
		switch next {
		case CashDrawerBatchStatusReopened:
			return true
		}
		return false
	case CashDrawerBatchStatusReopened:
		switch next {
		case CashDrawerBatchStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerBatch) MoveTo(next CashDrawerBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerBatch) Label() string {
	return fmt.Sprintf("%v %v", "cash drawer batch", c.Code)
}

func (c *CashDrawerBatch) EffectiveTotal() float64 {
	return math.Round(c.Minimum*c.ListPrice*100) / 100
}

func (c *CashDrawerBatch) Copy() *CashDrawerBatch {
	return &CashDrawerBatch{
		Code:      c.Code,
		Name:      c.Name,
		Minimum:   c.Minimum,
		Attempts:  c.Attempts,
		ListPrice: c.ListPrice,
		Budget:    c.Budget,
		Category:  c.Category,
		Status:    c.Status,
	}
}

func (c *CashDrawerBatch) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCashDrawerBatch starts a cash drawer batch in status open.
func NewCashDrawerBatch(code string, name string) *CashDrawerBatch {
	return &CashDrawerBatch{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		Attempts:  0,
		ListPrice: 0.0,
		Budget:    0.0,
		Category:  "",
		Status:    CashDrawerBatchStatusOpen,
	}
}

// CashDrawerBatchRule is a rule a cash drawer batch must pass. Check returns its problems, or none.
type CashDrawerBatchRule interface {
	Check(item *CashDrawerBatch) []string
}

type CashDrawerBatchAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerBatchRule = (*CashDrawerBatchAttemptsRangeRule)(nil)

func (c *CashDrawerBatchAttemptsRangeRule) Check(item *CashDrawerBatch) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerBatchNameLengthRule struct {
	MaxLength int
}

var _ CashDrawerBatchRule = (*CashDrawerBatchNameLengthRule)(nil)

func (c *CashDrawerBatchNameLengthRule) Check(item *CashDrawerBatch) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerBatchBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerBatchRule = (*CashDrawerBatchBudgetRangeRule)(nil)

func (c *CashDrawerBatchBudgetRangeRule) Check(item *CashDrawerBatch) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerBatchCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerBatchRule = (*CashDrawerBatchCodeLengthRule)(nil)

func (c *CashDrawerBatchCodeLengthRule) Check(item *CashDrawerBatch) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerBatchValidator runs every rule of a cash drawer batch.
type CashDrawerBatchValidator struct {
	Rules []CashDrawerBatchRule
}

func (c *CashDrawerBatchValidator) Validate(item *CashDrawerBatch) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerBatchValidator) RequireValid(item *CashDrawerBatch) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerBatchValidator) ValidateAll(items []*CashDrawerBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerBatchValidator() *CashDrawerBatchValidator {
	return &CashDrawerBatchValidator{
		Rules: []CashDrawerBatchRule{
			&CashDrawerBatchAttemptsRangeRule{Min: 32, Max: 3600},
			&CashDrawerBatchNameLengthRule{MaxLength: 1000},
			&CashDrawerBatchBudgetRangeRule{Min: 9.2, Max: 4212.8},
			&CashDrawerBatchCodeLengthRule{MaxLength: 80},
		},
	}
}

// CashDrawerBatchStore keeps cash drawer batches by code.
type CashDrawerBatchStore interface {
	Find(code string) (*CashDrawerBatch, bool)
	Save(item *CashDrawerBatch)
	Remove(code string) bool
	List() []*CashDrawerBatch
}

// MemoryCashDrawerBatchStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerBatchStore struct {
	Items map[string]*CashDrawerBatch
	Order []string
}

var _ CashDrawerBatchStore = (*MemoryCashDrawerBatchStore)(nil)

func (m *MemoryCashDrawerBatchStore) Find(code string) (*CashDrawerBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerBatchStore) Save(item *CashDrawerBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerBatchStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerBatchStore) List() []*CashDrawerBatch {
	out := []*CashDrawerBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerBatchStore() CashDrawerBatchStore {
	return &MemoryCashDrawerBatchStore{Items: map[string]*CashDrawerBatch{}, Order: []string{}}
}

// CachedCashDrawerBatchStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerBatchStore struct {
	Inner  CashDrawerBatchStore
	Cache  *cache.TTLCache[*CashDrawerBatch]
	Hits   int
	Misses int
}

var _ CashDrawerBatchStore = (*CachedCashDrawerBatchStore)(nil)

func (c *CachedCashDrawerBatchStore) Find(code string) (*CashDrawerBatch, bool) {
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

func (c *CachedCashDrawerBatchStore) Save(item *CashDrawerBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerBatchStore) List() []*CashDrawerBatch {
	return c.Inner.List()
}

func NewCachedCashDrawerBatchStore(inner CashDrawerBatchStore, ttl int, clockValue clock.Clock) CashDrawerBatchStore {
	return &CachedCashDrawerBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerBatchQuery selects cash drawer batches. Empty fields match all.
type CashDrawerBatchQuery struct {
	Category   string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CashDrawerBatchQuery) Matches(item *CashDrawerBatch) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerBatchQuery) Apply(items []*CashDrawerBatch) []*CashDrawerBatch {
	matched := collections.Filter(items, func(candidate *CashDrawerBatch) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerBatches(store CashDrawerBatchStore, query *CashDrawerBatchQuery) []*CashDrawerBatch {
	return query.Apply(store.List())
}

func CashDrawerBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// CashDrawerBatchBudgetFit counts how many amounts fit in a budget of 68740.0, in order.
func CashDrawerBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68740.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
