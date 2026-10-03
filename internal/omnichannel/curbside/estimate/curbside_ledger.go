package estimate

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

// CurbsideLedgerStatus where a curbside ledger is in its life cycle.
type CurbsideLedgerStatus string

const (
	CurbsideLedgerStatusOpen     CurbsideLedgerStatus = "open"
	CurbsideLedgerStatusInReview CurbsideLedgerStatus = "in_review"
	CurbsideLedgerStatusResolved CurbsideLedgerStatus = "resolved"
	CurbsideLedgerStatusReopened CurbsideLedgerStatus = "reopened"
	CurbsideLedgerStatusArchived CurbsideLedgerStatus = "archived"
)

// CurbsideLedger is one curbside ledger, with what the planners need to act on it.
type CurbsideLedger struct {
	Code       string
	Label      string
	Archived   bool
	Cost       float64
	Approved   bool
	StoreID    string
	Unit       string
	BasketSize int
	ListPrice  float64
	UnitPrice  float64
	Status     CurbsideLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideLedger) IsTerminal() bool {
	switch c.Status {
	case CurbsideLedgerStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideLedger) CanMoveTo(next CurbsideLedgerStatus) bool {
	switch c.Status {
	case CurbsideLedgerStatusOpen:
		return next == CurbsideLedgerStatusInReview
	case CurbsideLedgerStatusInReview:
		switch next {
		case CurbsideLedgerStatusResolved, CurbsideLedgerStatusReopened:
			return true
		}
		return false
	case CurbsideLedgerStatusResolved:
		switch next {
		case CurbsideLedgerStatusReopened, CurbsideLedgerStatusArchived:
			return true
		}
		return false
	case CurbsideLedgerStatusReopened:
		return next == CurbsideLedgerStatusArchived
	}
	return false
}

func (c *CurbsideLedger) MoveTo(next CurbsideLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideLedger) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CurbsideLedger) WeightedExposure() float64 {
	return math.Round((c.ListPrice+c.Cost)*100) / 100
}

func (c *CurbsideLedger) Copy() *CurbsideLedger {
	return &CurbsideLedger{
		Code:       c.Code,
		Label:      c.Label,
		Archived:   c.Archived,
		Cost:       c.Cost,
		Approved:   c.Approved,
		StoreID:    c.StoreID,
		Unit:       c.Unit,
		BasketSize: c.BasketSize,
		ListPrice:  c.ListPrice,
		UnitPrice:  c.UnitPrice,
		Status:     c.Status,
	}
}

func (c *CurbsideLedger) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCurbsideLedger starts a curbside ledger in status open.
func NewCurbsideLedger(code string, label string) *CurbsideLedger {
	return &CurbsideLedger{
		Code:       code,
		Label:      label,
		Archived:   false,
		Cost:       0.0,
		Approved:   false,
		StoreID:    "",
		Unit:       "",
		BasketSize: 0,
		ListPrice:  0.0,
		UnitPrice:  0.0,
		Status:     CurbsideLedgerStatusOpen,
	}
}

// CurbsideLedgerRule is a rule a curbside ledger must pass. Check returns its problems, or none.
type CurbsideLedgerRule interface {
	Check(item *CurbsideLedger) []string
}

type CurbsideLedgerCodePrefixRule struct {
	Prefix string
}

var _ CurbsideLedgerRule = (*CurbsideLedgerCodePrefixRule)(nil)

func (c *CurbsideLedgerCodePrefixRule) Check(item *CurbsideLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CurbsideLedgerListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideLedgerRule = (*CurbsideLedgerListPriceRangeRule)(nil)

func (c *CurbsideLedgerListPriceRangeRule) Check(item *CurbsideLedger) []string {
	value := item.ListPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideLedgerRequiredCodeRule struct {
	Message string
}

var _ CurbsideLedgerRule = (*CurbsideLedgerRequiredCodeRule)(nil)

func (c *CurbsideLedgerRequiredCodeRule) Check(item *CurbsideLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideLedgerValidator runs every rule of a curbside ledger.
type CurbsideLedgerValidator struct {
	Rules []CurbsideLedgerRule
}

func (c *CurbsideLedgerValidator) Validate(item *CurbsideLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideLedgerValidator) RequireValid(item *CurbsideLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideLedgerValidator) ValidateAll(items []*CurbsideLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideLedgerValidator() *CurbsideLedgerValidator {
	return &CurbsideLedgerValidator{
		Rules: []CurbsideLedgerRule{
			&CurbsideLedgerCodePrefixRule{Prefix: "REF"},
			&CurbsideLedgerListPriceRangeRule{Min: 0.9, Max: 3214.9},
			&CurbsideLedgerRequiredCodeRule{Message: "curbside ledger needs this field"},
		},
	}
}

// CurbsideLedgerStore keeps curbside ledgers by code.
type CurbsideLedgerStore interface {
	Find(code string) (*CurbsideLedger, bool)
	Save(item *CurbsideLedger)
	Remove(code string) bool
	List() []*CurbsideLedger
}

// MemoryCurbsideLedgerStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideLedgerStore struct {
	Items map[string]*CurbsideLedger
	Order []string
}

var _ CurbsideLedgerStore = (*MemoryCurbsideLedgerStore)(nil)

func (m *MemoryCurbsideLedgerStore) Find(code string) (*CurbsideLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideLedgerStore) Save(item *CurbsideLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideLedgerStore) Remove(code string) bool {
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

func (m *MemoryCurbsideLedgerStore) List() []*CurbsideLedger {
	out := []*CurbsideLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideLedgerStore() CurbsideLedgerStore {
	return &MemoryCurbsideLedgerStore{Items: map[string]*CurbsideLedger{}, Order: []string{}}
}

// CachedCurbsideLedgerStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideLedgerStore struct {
	Inner  CurbsideLedgerStore
	Cache  *cache.TTLCache[*CurbsideLedger]
	Hits   int
	Misses int
}

var _ CurbsideLedgerStore = (*CachedCurbsideLedgerStore)(nil)

func (c *CachedCurbsideLedgerStore) Find(code string) (*CurbsideLedger, bool) {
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

func (c *CachedCurbsideLedgerStore) Save(item *CurbsideLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideLedgerStore) List() []*CurbsideLedger {
	return c.Inner.List()
}

func NewCachedCurbsideLedgerStore(inner CurbsideLedgerStore, ttl int, clockValue clock.Clock) CurbsideLedgerStore {
	return &CachedCurbsideLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideLedgerQuery selects curbside ledgers. Empty fields match all.
type CurbsideLedgerQuery struct {
	Unit         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (c *CurbsideLedgerQuery) Matches(item *CurbsideLedger) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.ListPrice < c.MinListPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideLedgerQuery) Apply(items []*CurbsideLedger) []*CurbsideLedger {
	matched := collections.Filter(items, func(candidate *CurbsideLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideLedgers(store CurbsideLedgerStore, query *CurbsideLedgerQuery) []*CurbsideLedger {
	return query.Apply(store.List())
}

// CurbsideLedgerCoordinator moves curbside ledgers through their life cycle and keeps a journal of what it
// did.
type CurbsideLedgerCoordinator struct {
	Store     CurbsideLedgerStore
	Validator *CurbsideLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideLedgerCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideLedgerCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside ledger %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideLedgerStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CurbsideLedgerCoordinator) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside ledger %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideLedgerStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CurbsideLedgerCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideLedgerCoordinator(store CurbsideLedgerStore, clockValue clock.Clock) *CurbsideLedgerCoordinator {
	return &CurbsideLedgerCoordinator{
		Store:     store,
		Validator: DefaultCurbsideLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCurbsideLedger names the band a curbside ledger score falls in.
func ClassifyCurbsideLedger(score float64) string {
	if score < 11.8 {
		return "elevated"
	}
	if score < 14.5 {
		return "low"
	}
	if score < 21.7 {
		return "watch"
	}
	if score < 62.3 {
		return "medium"
	}
	return "ok"
}

// CurbsideLedgerBudgetFit counts how many amounts fit in a budget of 99171.0, in order.
func CurbsideLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99171.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CurbsideLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
