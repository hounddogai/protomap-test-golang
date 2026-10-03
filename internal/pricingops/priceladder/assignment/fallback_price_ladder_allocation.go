package assignment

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

// FallbackPriceLadderAllocationStatus where a fallback price ladder allocation is in its life cycle.
type FallbackPriceLadderAllocationStatus string

const (
	FallbackPriceLadderAllocationStatusOpen     FallbackPriceLadderAllocationStatus = "open"
	FallbackPriceLadderAllocationStatusInReview FallbackPriceLadderAllocationStatus = "in_review"
	FallbackPriceLadderAllocationStatusResolved FallbackPriceLadderAllocationStatus = "resolved"
	FallbackPriceLadderAllocationStatusReopened FallbackPriceLadderAllocationStatus = "reopened"
	FallbackPriceLadderAllocationStatusArchived FallbackPriceLadderAllocationStatus = "archived"
)

// FallbackPriceLadderAllocation is a fallback price ladder allocation. Its code is unique within a tenant.
type FallbackPriceLadderAllocation struct {
	Code       string
	Name       string
	Segment    string
	Quantity   int
	Approved   bool
	MarginRate float64
	Unit       string
	Category   string
	Archived   bool
	OwnerID    string
	Status     FallbackPriceLadderAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPriceLadderAllocation) IsTerminal() bool {
	switch f.Status {
	case FallbackPriceLadderAllocationStatusArchived:
		return true
	}
	return false
}

func (f *FallbackPriceLadderAllocation) CanMoveTo(next FallbackPriceLadderAllocationStatus) bool {
	switch f.Status {
	case FallbackPriceLadderAllocationStatusOpen:
		return next == FallbackPriceLadderAllocationStatusArchived
	case FallbackPriceLadderAllocationStatusInReview:
		switch next {
		case FallbackPriceLadderAllocationStatusArchived:
			return true
		}
		return false
	case FallbackPriceLadderAllocationStatusResolved:
		switch next {
		case FallbackPriceLadderAllocationStatusArchived:
			return true
		}
		return false
	case FallbackPriceLadderAllocationStatusReopened:
		switch next {
		case FallbackPriceLadderAllocationStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPriceLadderAllocation) MoveTo(next FallbackPriceLadderAllocationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback price ladder allocation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackPriceLadderAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FallbackPriceLadderAllocation) NetValue() float64 {
	return math.Round((float64(f.Quantity)+f.MarginRate)*100) / 100
}

func (f *FallbackPriceLadderAllocation) Copy() *FallbackPriceLadderAllocation {
	return &FallbackPriceLadderAllocation{
		Code:       f.Code,
		Name:       f.Name,
		Segment:    f.Segment,
		Quantity:   f.Quantity,
		Approved:   f.Approved,
		MarginRate: f.MarginRate,
		Unit:       f.Unit,
		Category:   f.Category,
		Archived:   f.Archived,
		OwnerID:    f.OwnerID,
		Status:     f.Status,
	}
}

func (f *FallbackPriceLadderAllocation) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackPriceLadderAllocation starts a fallback price ladder allocation in status open.
func NewFallbackPriceLadderAllocation(code string, name string) *FallbackPriceLadderAllocation {
	return &FallbackPriceLadderAllocation{
		Code:       code,
		Name:       name,
		Segment:    "",
		Quantity:   0,
		Approved:   false,
		MarginRate: 0.0,
		Unit:       "",
		Category:   "",
		Archived:   false,
		OwnerID:    "",
		Status:     FallbackPriceLadderAllocationStatusOpen,
	}
}

// FallbackPriceLadderAllocationRule is a rule a fallback price ladder allocation must pass. Check returns its
// problems, or none.
type FallbackPriceLadderAllocationRule interface {
	Check(item *FallbackPriceLadderAllocation) []string
}

type FallbackPriceLadderAllocationApprovedGuardRule struct {
	Limit int
}

var _ FallbackPriceLadderAllocationRule = (*FallbackPriceLadderAllocationApprovedGuardRule)(nil)

func (f *FallbackPriceLadderAllocationApprovedGuardRule) Check(item *FallbackPriceLadderAllocation) []string {
	if item.Approved && item.Quantity > f.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while approved", item.Quantity, f.Limit)}
	}
	return []string{}
}

type FallbackPriceLadderAllocationNameLengthRule struct {
	MaxLength int
}

var _ FallbackPriceLadderAllocationRule = (*FallbackPriceLadderAllocationNameLengthRule)(nil)

func (f *FallbackPriceLadderAllocationNameLengthRule) Check(item *FallbackPriceLadderAllocation) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPriceLadderAllocationSegmentLengthRule struct {
	MaxLength int
}

var _ FallbackPriceLadderAllocationRule = (*FallbackPriceLadderAllocationSegmentLengthRule)(nil)

func (f *FallbackPriceLadderAllocationSegmentLengthRule) Check(item *FallbackPriceLadderAllocation) []string {
	size := len(item.Segment)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackPriceLadderAllocationValidator runs every rule of a fallback price ladder allocation.
type FallbackPriceLadderAllocationValidator struct {
	Rules []FallbackPriceLadderAllocationRule
}

func (f *FallbackPriceLadderAllocationValidator) Validate(item *FallbackPriceLadderAllocation) []string {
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

func (f *FallbackPriceLadderAllocationValidator) RequireValid(item *FallbackPriceLadderAllocation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPriceLadderAllocationValidator) ValidateAll(items []*FallbackPriceLadderAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPriceLadderAllocationValidator() *FallbackPriceLadderAllocationValidator {
	return &FallbackPriceLadderAllocationValidator{
		Rules: []FallbackPriceLadderAllocationRule{
			&FallbackPriceLadderAllocationApprovedGuardRule{Limit: 120},
			&FallbackPriceLadderAllocationNameLengthRule{MaxLength: 3600},
			&FallbackPriceLadderAllocationSegmentLengthRule{MaxLength: 255},
		},
	}
}

// FallbackPriceLadderAllocationStore keeps fallback price ladder allocations by code.
type FallbackPriceLadderAllocationStore interface {
	Find(code string) (*FallbackPriceLadderAllocation, bool)
	Save(item *FallbackPriceLadderAllocation)
	Remove(code string) bool
	List() []*FallbackPriceLadderAllocation
}

// MemoryFallbackPriceLadderAllocationStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPriceLadderAllocationStore struct {
	Items map[string]*FallbackPriceLadderAllocation
	Order []string
}

var _ FallbackPriceLadderAllocationStore = (*MemoryFallbackPriceLadderAllocationStore)(nil)

func (m *MemoryFallbackPriceLadderAllocationStore) Find(code string) (*FallbackPriceLadderAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPriceLadderAllocationStore) Save(item *FallbackPriceLadderAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPriceLadderAllocationStore) Remove(code string) bool {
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

func (m *MemoryFallbackPriceLadderAllocationStore) List() []*FallbackPriceLadderAllocation {
	out := []*FallbackPriceLadderAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPriceLadderAllocationStore() FallbackPriceLadderAllocationStore {
	return &MemoryFallbackPriceLadderAllocationStore{
		Items: map[string]*FallbackPriceLadderAllocation{},
		Order: []string{},
	}
}

// CachedFallbackPriceLadderAllocationStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPriceLadderAllocationStore struct {
	Inner  FallbackPriceLadderAllocationStore
	Cache  *cache.TTLCache[*FallbackPriceLadderAllocation]
	Hits   int
	Misses int
}

var _ FallbackPriceLadderAllocationStore = (*CachedFallbackPriceLadderAllocationStore)(nil)

func (c *CachedFallbackPriceLadderAllocationStore) Find(code string) (*FallbackPriceLadderAllocation, bool) {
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

func (c *CachedFallbackPriceLadderAllocationStore) Save(item *FallbackPriceLadderAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPriceLadderAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPriceLadderAllocationStore) List() []*FallbackPriceLadderAllocation {
	return c.Inner.List()
}

func NewCachedFallbackPriceLadderAllocationStore(inner FallbackPriceLadderAllocationStore, ttl int, clockValue clock.Clock) FallbackPriceLadderAllocationStore {
	return &CachedFallbackPriceLadderAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPriceLadderAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPriceLadderAllocationQuery selects fallback price ladder allocations. Empty fields match all.
type FallbackPriceLadderAllocationQuery struct {
	Segment       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (f *FallbackPriceLadderAllocationQuery) Matches(item *FallbackPriceLadderAllocation) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.MarginRate < f.MinMarginRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPriceLadderAllocationQuery) Apply(items []*FallbackPriceLadderAllocation) []*FallbackPriceLadderAllocation {
	matched := collections.Filter(items, func(candidate *FallbackPriceLadderAllocation) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPriceLadderAllocations(store FallbackPriceLadderAllocationStore, query *FallbackPriceLadderAllocationQuery) []*FallbackPriceLadderAllocation {
	return query.Apply(store.List())
}

// FallbackPriceLadderAllocationDesk moves fallback price ladder allocations through their life cycle and
// keeps a journal of what it did.
type FallbackPriceLadderAllocationDesk struct {
	Store     FallbackPriceLadderAllocationStore
	Validator *FallbackPriceLadderAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FallbackPriceLadderAllocationDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackPriceLadderAllocationDesk) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback price ladder allocation %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackPriceLadderAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FallbackPriceLadderAllocationDesk) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback price ladder allocation %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackPriceLadderAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FallbackPriceLadderAllocationDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackPriceLadderAllocationDesk(store FallbackPriceLadderAllocationStore, clockValue clock.Clock) *FallbackPriceLadderAllocationDesk {
	return &FallbackPriceLadderAllocationDesk{
		Store:     store,
		Validator: DefaultFallbackPriceLadderAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeFallbackPriceLadderAllocationCode puts a fallback price ladder allocation code in its canonical
// FPLA- form.
func NormalizeFallbackPriceLadderAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FPLA-") {
		return clean
	}
	return fmt.Sprintf("FPLA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFallbackPriceLadderAllocation runs the default retry policy against a probe that succeeds late.
func ProbeFallbackPriceLadderAllocation() int {
	policy := retry.DefaultPolicy("fallback-price-ladder-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FallbackPriceLadderAllocationBudgetFit counts how many amounts fit in a budget of 41823.0, in order.
func FallbackPriceLadderAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41823.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackPriceLadderAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
