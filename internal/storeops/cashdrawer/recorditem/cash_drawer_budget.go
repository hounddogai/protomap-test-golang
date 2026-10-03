package recorditem

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerBudgetStatus where a cash drawer budget is in its life cycle.
type CashDrawerBudgetStatus string

const (
	CashDrawerBudgetStatusDraft     CashDrawerBudgetStatus = "draft"
	CashDrawerBudgetStatusPending   CashDrawerBudgetStatus = "pending"
	CashDrawerBudgetStatusActive    CashDrawerBudgetStatus = "active"
	CashDrawerBudgetStatusSuspended CashDrawerBudgetStatus = "suspended"
	CashDrawerBudgetStatusClosed    CashDrawerBudgetStatus = "closed"
)

// CashDrawerBudget is a cash drawer budget as the cash drawer team keeps it.
type CashDrawerBudget struct {
	Code      string
	Label     string
	Aisle     string
	Tags      []string
	Checksum  string
	CreatedAt int
	Phone     string
	Locale    string
	Status    CashDrawerBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerBudget) IsTerminal() bool {
	switch c.Status {
	case CashDrawerBudgetStatusClosed:
		return true
	}
	return false
}

func (c *CashDrawerBudget) CanMoveTo(next CashDrawerBudgetStatus) bool {
	switch c.Status {
	case CashDrawerBudgetStatusDraft:
		return next == CashDrawerBudgetStatusSuspended
	case CashDrawerBudgetStatusPending:
		return next == CashDrawerBudgetStatusSuspended
	case CashDrawerBudgetStatusActive:
		return next == CashDrawerBudgetStatusSuspended
	case CashDrawerBudgetStatusSuspended:
		switch next {
		case CashDrawerBudgetStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerBudget) MoveTo(next CashDrawerBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CashDrawerBudget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CashDrawerBudget) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CashDrawerBudget) MeasuredValue() float64 {
	return float64(c.CreatedAt)
}

func (c *CashDrawerBudget) Copy() *CashDrawerBudget {
	return &CashDrawerBudget{
		Code:      c.Code,
		Label:     c.Label,
		Aisle:     c.Aisle,
		Tags:      c.Tags,
		Checksum:  c.Checksum,
		CreatedAt: c.CreatedAt,
		Phone:     c.Phone,
		Locale:    c.Locale,
		Status:    c.Status,
	}
}

func (c *CashDrawerBudget) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCashDrawerBudget starts a cash drawer budget in status draft.
func NewCashDrawerBudget(code string, label string) *CashDrawerBudget {
	return &CashDrawerBudget{
		Code:      code,
		Label:     label,
		Aisle:     "",
		Tags:      []string{},
		Checksum:  "",
		CreatedAt: 0,
		Phone:     "",
		Locale:    "",
		Status:    CashDrawerBudgetStatusDraft,
	}
}

// CashDrawerBudgetRule is a rule a cash drawer budget must pass. Check returns its problems, or none.
type CashDrawerBudgetRule interface {
	Check(item *CashDrawerBudget) []string
}

type CashDrawerBudgetRequiredCodeRule struct {
	Message string
}

var _ CashDrawerBudgetRule = (*CashDrawerBudgetRequiredCodeRule)(nil)

func (c *CashDrawerBudgetRequiredCodeRule) Check(item *CashDrawerBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerBudgetChecksumLengthRule struct {
	MaxLength int
}

var _ CashDrawerBudgetRule = (*CashDrawerBudgetChecksumLengthRule)(nil)

func (c *CashDrawerBudgetChecksumLengthRule) Check(item *CashDrawerBudget) []string {
	size := len(item.Checksum)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerBudgetCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerBudgetRule = (*CashDrawerBudgetCreatedAtRangeRule)(nil)

func (c *CashDrawerBudgetCreatedAtRangeRule) Check(item *CashDrawerBudget) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, c.Max))
	}
	return problems
}

// CashDrawerBudgetValidator runs every rule of a cash drawer budget.
type CashDrawerBudgetValidator struct {
	Rules []CashDrawerBudgetRule
}

func (c *CashDrawerBudgetValidator) Validate(item *CashDrawerBudget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerBudgetValidator) RequireValid(item *CashDrawerBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerBudgetValidator) ValidateAll(items []*CashDrawerBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerBudgetValidator() *CashDrawerBudgetValidator {
	return &CashDrawerBudgetValidator{
		Rules: []CashDrawerBudgetRule{
			&CashDrawerBudgetRequiredCodeRule{Message: "cash drawer budget needs this field"},
			&CashDrawerBudgetChecksumLengthRule{MaxLength: 1000},
			&CashDrawerBudgetCreatedAtRangeRule{Min: 32, Max: 80},
		},
	}
}

// CashDrawerBudgetStore keeps cash drawer budgets by code.
type CashDrawerBudgetStore interface {
	Find(code string) (*CashDrawerBudget, bool)
	Save(item *CashDrawerBudget)
	Remove(code string) bool
	List() []*CashDrawerBudget
}

// MemoryCashDrawerBudgetStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerBudgetStore struct {
	Items map[string]*CashDrawerBudget
	Order []string
}

var _ CashDrawerBudgetStore = (*MemoryCashDrawerBudgetStore)(nil)

func (m *MemoryCashDrawerBudgetStore) Find(code string) (*CashDrawerBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerBudgetStore) Save(item *CashDrawerBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerBudgetStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerBudgetStore) List() []*CashDrawerBudget {
	out := []*CashDrawerBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerBudgetStore() CashDrawerBudgetStore {
	return &MemoryCashDrawerBudgetStore{Items: map[string]*CashDrawerBudget{}, Order: []string{}}
}

// CachedCashDrawerBudgetStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerBudgetStore struct {
	Inner  CashDrawerBudgetStore
	Cache  *cache.TTLCache[*CashDrawerBudget]
	Hits   int
	Misses int
}

var _ CashDrawerBudgetStore = (*CachedCashDrawerBudgetStore)(nil)

func (c *CachedCashDrawerBudgetStore) Find(code string) (*CashDrawerBudget, bool) {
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

func (c *CachedCashDrawerBudgetStore) Save(item *CashDrawerBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerBudgetStore) List() []*CashDrawerBudget {
	return c.Inner.List()
}

func NewCachedCashDrawerBudgetStore(inner CashDrawerBudgetStore, ttl int, clockValue clock.Clock) CashDrawerBudgetStore {
	return &CachedCashDrawerBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerBudgetQuery selects cash drawer budgets. Empty fields match all.
type CashDrawerBudgetQuery struct {
	Locale       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CashDrawerBudgetQuery) Matches(item *CashDrawerBudget) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerBudgetQuery) Apply(items []*CashDrawerBudget) []*CashDrawerBudget {
	matched := collections.Filter(items, func(candidate *CashDrawerBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerBudgets(store CashDrawerBudgetStore, query *CashDrawerBudgetQuery) []*CashDrawerBudget {
	return query.Apply(store.List())
}

func CashDrawerBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeCashDrawerBudgetCode puts a cash drawer budget code in its canonical CDB- form.
func NormalizeCashDrawerBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDB-") {
		return clean
	}
	return fmt.Sprintf("CDB-%v", strings.ReplaceAll(clean, " ", "-"))
}
