package disputeoverride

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

// DisputeAllocationStatus where a dispute allocation is in its life cycle.
type DisputeAllocationStatus string

const (
	DisputeAllocationStatusProposed  DisputeAllocationStatus = "proposed"
	DisputeAllocationStatusApproved  DisputeAllocationStatus = "approved"
	DisputeAllocationStatusRejected  DisputeAllocationStatus = "rejected"
	DisputeAllocationStatusWithdrawn DisputeAllocationStatus = "withdrawn"
)

// DisputeAllocation is a dispute allocation as the dispute team keeps it.
type DisputeAllocation struct {
	Code     string
	Label    string
	Aisle    string
	Sequence int
	Amount   float64
	Margin   float64
	Active   bool
	Status   DisputeAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeAllocation) IsTerminal() bool {
	switch d.Status {
	case DisputeAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (d *DisputeAllocation) CanMoveTo(next DisputeAllocationStatus) bool {
	switch d.Status {
	case DisputeAllocationStatusProposed:
		return next == DisputeAllocationStatusApproved || next == DisputeAllocationStatusRejected
	case DisputeAllocationStatusApproved:
		switch next {
		case DisputeAllocationStatusWithdrawn:
			return true
		}
		return false
	case DisputeAllocationStatusRejected:
		return next == DisputeAllocationStatusWithdrawn
	}
	return false
}

func (d *DisputeAllocation) MoveTo(next DisputeAllocationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute allocation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DisputeAllocation) AdjustedValue() float64 {
	return math.Round(d.Amount*d.Margin*100) / 100
}

func (d *DisputeAllocation) Copy() *DisputeAllocation {
	return &DisputeAllocation{
		Code:     d.Code,
		Label:    d.Label,
		Aisle:    d.Aisle,
		Sequence: d.Sequence,
		Amount:   d.Amount,
		Margin:   d.Margin,
		Active:   d.Active,
		Status:   d.Status,
	}
}

func (d *DisputeAllocation) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDisputeAllocation starts a dispute allocation in status proposed.
func NewDisputeAllocation(code string, label string) *DisputeAllocation {
	return &DisputeAllocation{
		Code:     code,
		Label:    label,
		Aisle:    "",
		Sequence: 0,
		Amount:   0.0,
		Margin:   0.0,
		Active:   false,
		Status:   DisputeAllocationStatusProposed,
	}
}

// DisputeAllocationRule is a rule a dispute allocation must pass. Check returns its problems, or none.
type DisputeAllocationRule interface {
	Check(item *DisputeAllocation) []string
}

type DisputeAllocationAllowedLabelRule struct {
	Allowed []string
}

var _ DisputeAllocationRule = (*DisputeAllocationAllowedLabelRule)(nil)

func (d *DisputeAllocationAllowedLabelRule) Check(item *DisputeAllocation) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is duplicated", item.Label)}
	}
	return []string{}
}

type DisputeAllocationAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeAllocationRule = (*DisputeAllocationAmountRangeRule)(nil)

func (d *DisputeAllocationAmountRangeRule) Check(item *DisputeAllocation) []string {
	value := item.Amount
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeAllocationActiveGuardRule struct {
	Limit int
}

var _ DisputeAllocationRule = (*DisputeAllocationActiveGuardRule)(nil)

func (d *DisputeAllocationActiveGuardRule) Check(item *DisputeAllocation) []string {
	if item.Active && item.Sequence > d.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while active", item.Sequence, d.Limit)}
	}
	return []string{}
}

// DisputeAllocationValidator runs every rule of a dispute allocation.
type DisputeAllocationValidator struct {
	Rules []DisputeAllocationRule
}

func (d *DisputeAllocationValidator) Validate(item *DisputeAllocation) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeAllocationValidator) RequireValid(item *DisputeAllocation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeAllocationValidator) ValidateAll(items []*DisputeAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeAllocationValidator() *DisputeAllocationValidator {
	return &DisputeAllocationValidator{
		Rules: []DisputeAllocationRule{
			&DisputeAllocationAllowedLabelRule{Allowed: []string{"regional", "weighted"}},
			&DisputeAllocationAmountRangeRule{Min: 7.3, Max: 1254.2},
			&DisputeAllocationActiveGuardRule{Limit: 3600},
		},
	}
}

// DisputeAllocationStore keeps dispute allocations by code.
type DisputeAllocationStore interface {
	Find(code string) (*DisputeAllocation, bool)
	Save(item *DisputeAllocation)
	Remove(code string) bool
	List() []*DisputeAllocation
}

// MemoryDisputeAllocationStore keeps records in memory, in the order they were first saved.
type MemoryDisputeAllocationStore struct {
	Items map[string]*DisputeAllocation
	Order []string
}

var _ DisputeAllocationStore = (*MemoryDisputeAllocationStore)(nil)

func (m *MemoryDisputeAllocationStore) Find(code string) (*DisputeAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeAllocationStore) Save(item *DisputeAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeAllocationStore) Remove(code string) bool {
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

func (m *MemoryDisputeAllocationStore) List() []*DisputeAllocation {
	out := []*DisputeAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeAllocationStore() DisputeAllocationStore {
	return &MemoryDisputeAllocationStore{Items: map[string]*DisputeAllocation{}, Order: []string{}}
}

// CachedDisputeAllocationStore serves reads from a short-lived cache in front of another store.
type CachedDisputeAllocationStore struct {
	Inner  DisputeAllocationStore
	Cache  *cache.TTLCache[*DisputeAllocation]
	Hits   int
	Misses int
}

var _ DisputeAllocationStore = (*CachedDisputeAllocationStore)(nil)

func (c *CachedDisputeAllocationStore) Find(code string) (*DisputeAllocation, bool) {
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

func (c *CachedDisputeAllocationStore) Save(item *DisputeAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeAllocationStore) List() []*DisputeAllocation {
	return c.Inner.List()
}

func NewCachedDisputeAllocationStore(inner DisputeAllocationStore, ttl int, clockValue clock.Clock) DisputeAllocationStore {
	return &CachedDisputeAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeAllocationQuery selects dispute allocations. Empty fields match all.
type DisputeAllocationQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (d *DisputeAllocationQuery) Matches(item *DisputeAllocation) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Amount < d.MinAmount {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeAllocationQuery) Apply(items []*DisputeAllocation) []*DisputeAllocation {
	matched := collections.Filter(items, func(candidate *DisputeAllocation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeAllocations(store DisputeAllocationStore, query *DisputeAllocationQuery) []*DisputeAllocation {
	return query.Apply(store.List())
}

// DisputeAllocationDesk moves dispute allocations through their life cycle and keeps a journal of what it
// did.
type DisputeAllocationDesk struct {
	Store     DisputeAllocationStore
	Validator *DisputeAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DisputeAllocationDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeAllocationDesk) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute allocation %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DisputeAllocationDesk) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute allocation %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DisputeAllocationDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeAllocationDesk(store DisputeAllocationStore, clockValue clock.Clock) *DisputeAllocationDesk {
	return &DisputeAllocationDesk{
		Store:     store,
		Validator: DefaultDisputeAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DisputeAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeDisputeAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DisputeAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// DisputeAllocationBudgetFit counts how many amounts fit in a budget of 50784.0, in order.
func DisputeAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50784.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
