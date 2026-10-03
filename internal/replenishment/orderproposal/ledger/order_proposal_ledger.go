// Package ledger holds the order proposal ledger records of replenishment's order proposal work, and the
// rules, stores, and calculations around them.
package ledger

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

// OrderProposalLedgerStatus where a order proposal ledger is in its life cycle.
type OrderProposalLedgerStatus string

const (
	OrderProposalLedgerStatusCreated   OrderProposalLedgerStatus = "created"
	OrderProposalLedgerStatusValidated OrderProposalLedgerStatus = "validated"
	OrderProposalLedgerStatusPublished OrderProposalLedgerStatus = "published"
	OrderProposalLedgerStatusRetired   OrderProposalLedgerStatus = "retired"
)

// OrderProposalLedger is a order proposal ledger as the order proposal team keeps it.
type OrderProposalLedger struct {
	Code     string
	Label    string
	Maximum  float64
	Name     string
	Weight   float64
	EndsAt   int
	Ceiling  float64
	Priority int
	Summary  string
	StartsAt int
	Sequence int
	Status   OrderProposalLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalLedger) IsTerminal() bool {
	switch o.Status {
	case OrderProposalLedgerStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalLedger) CanMoveTo(next OrderProposalLedgerStatus) bool {
	switch o.Status {
	case OrderProposalLedgerStatusCreated:
		switch next {
		case OrderProposalLedgerStatusRetired:
			return true
		}
		return false
	case OrderProposalLedgerStatusValidated:
		return next == OrderProposalLedgerStatusPublished || next == OrderProposalLedgerStatusRetired
	case OrderProposalLedgerStatusPublished:
		return next == OrderProposalLedgerStatusRetired
	}
	return false
}

func (o *OrderProposalLedger) MoveTo(next OrderProposalLedgerStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal ledger %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.EndsAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Label)
}

func (o *OrderProposalLedger) ProjectedValue() float64 {
	return math.Round((o.Ceiling-float64(o.StartsAt))*100) / 100
}

func (o *OrderProposalLedger) Copy() *OrderProposalLedger {
	return &OrderProposalLedger{
		Code:     o.Code,
		Label:    o.Label,
		Maximum:  o.Maximum,
		Name:     o.Name,
		Weight:   o.Weight,
		EndsAt:   o.EndsAt,
		Ceiling:  o.Ceiling,
		Priority: o.Priority,
		Summary:  o.Summary,
		StartsAt: o.StartsAt,
		Sequence: o.Sequence,
		Status:   o.Status,
	}
}

func (o *OrderProposalLedger) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOrderProposalLedger starts a order proposal ledger in status created.
func NewOrderProposalLedger(code string, label string) *OrderProposalLedger {
	return &OrderProposalLedger{
		Code:     code,
		Label:    label,
		Maximum:  0.0,
		Name:     "",
		Weight:   0.0,
		EndsAt:   0,
		Ceiling:  0.0,
		Priority: 0,
		Summary:  "",
		StartsAt: 0,
		Sequence: 0,
		Status:   OrderProposalLedgerStatusCreated,
	}
}

// OrderProposalLedgerRule is a rule a order proposal ledger must pass. Check returns its problems, or none.
type OrderProposalLedgerRule interface {
	Check(item *OrderProposalLedger) []string
}

type OrderProposalLedgerSummaryLengthRule struct {
	MaxLength int
}

var _ OrderProposalLedgerRule = (*OrderProposalLedgerSummaryLengthRule)(nil)

func (o *OrderProposalLedgerSummaryLengthRule) Check(item *OrderProposalLedger) []string {
	size := len(item.Summary)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalLedgerWeightRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalLedgerRule = (*OrderProposalLedgerWeightRangeRule)(nil)

func (o *OrderProposalLedgerWeightRangeRule) Check(item *OrderProposalLedger) []string {
	value := item.Weight
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalLedgerRequiredNameRule struct {
	Message string
}

var _ OrderProposalLedgerRule = (*OrderProposalLedgerRequiredNameRule)(nil)

func (o *OrderProposalLedgerRequiredNameRule) Check(item *OrderProposalLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalLedgerCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalLedgerRule = (*OrderProposalLedgerCodePrefixRule)(nil)

func (o *OrderProposalLedgerCodePrefixRule) Check(item *OrderProposalLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalLedgerRequiredCodeRule struct {
	Message string
}

var _ OrderProposalLedgerRule = (*OrderProposalLedgerRequiredCodeRule)(nil)

func (o *OrderProposalLedgerRequiredCodeRule) Check(item *OrderProposalLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalLedgerValidator runs every rule of a order proposal ledger.
type OrderProposalLedgerValidator struct {
	Rules []OrderProposalLedgerRule
}

func (o *OrderProposalLedgerValidator) Validate(item *OrderProposalLedger) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalLedgerValidator) RequireValid(item *OrderProposalLedger) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalLedgerValidator) ValidateAll(items []*OrderProposalLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalLedgerValidator() *OrderProposalLedgerValidator {
	return &OrderProposalLedgerValidator{
		Rules: []OrderProposalLedgerRule{
			&OrderProposalLedgerSummaryLengthRule{MaxLength: 1000},
			&OrderProposalLedgerWeightRangeRule{Min: 0.8, Max: 3419.7},
			&OrderProposalLedgerRequiredNameRule{Message: "order proposal ledger needs this field"},
			&OrderProposalLedgerCodePrefixRule{Prefix: "OPS"},
			&OrderProposalLedgerRequiredCodeRule{Message: "order proposal ledger needs this field"},
		},
	}
}

// OrderProposalLedgerStore keeps order proposal ledgers by code.
type OrderProposalLedgerStore interface {
	Find(code string) (*OrderProposalLedger, bool)
	Save(item *OrderProposalLedger)
	Remove(code string) bool
	List() []*OrderProposalLedger
}

// MemoryOrderProposalLedgerStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalLedgerStore struct {
	Items map[string]*OrderProposalLedger
	Order []string
}

var _ OrderProposalLedgerStore = (*MemoryOrderProposalLedgerStore)(nil)

func (m *MemoryOrderProposalLedgerStore) Find(code string) (*OrderProposalLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalLedgerStore) Save(item *OrderProposalLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalLedgerStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalLedgerStore) List() []*OrderProposalLedger {
	out := []*OrderProposalLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalLedgerStore() OrderProposalLedgerStore {
	return &MemoryOrderProposalLedgerStore{Items: map[string]*OrderProposalLedger{}, Order: []string{}}
}

// CachedOrderProposalLedgerStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalLedgerStore struct {
	Inner  OrderProposalLedgerStore
	Cache  *cache.TTLCache[*OrderProposalLedger]
	Hits   int
	Misses int
}

var _ OrderProposalLedgerStore = (*CachedOrderProposalLedgerStore)(nil)

func (c *CachedOrderProposalLedgerStore) Find(code string) (*OrderProposalLedger, bool) {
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

func (c *CachedOrderProposalLedgerStore) Save(item *OrderProposalLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalLedgerStore) List() []*OrderProposalLedger {
	return c.Inner.List()
}

func NewCachedOrderProposalLedgerStore(inner OrderProposalLedgerStore, ttl int, clockValue clock.Clock) OrderProposalLedgerStore {
	return &CachedOrderProposalLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalLedgerQuery selects order proposal ledgers. Empty fields match all.
type OrderProposalLedgerQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (o *OrderProposalLedgerQuery) Matches(item *OrderProposalLedger) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Priority < o.MinPriority {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalLedgerQuery) Apply(items []*OrderProposalLedger) []*OrderProposalLedger {
	matched := collections.Filter(items, func(candidate *OrderProposalLedger) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalLedgers(store OrderProposalLedgerStore, query *OrderProposalLedgerQuery) []*OrderProposalLedger {
	return query.Apply(store.List())
}

// OrderProposalLedgerManager moves order proposal ledgers through their life cycle and keeps a journal of
// what it did.
type OrderProposalLedgerManager struct {
	Store     OrderProposalLedgerStore
	Validator *OrderProposalLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalLedgerManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalLedgerManager) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal ledger %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OrderProposalLedgerManager) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal ledger %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OrderProposalLedgerManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalLedgerManager(store OrderProposalLedgerStore, clockValue clock.Clock) *OrderProposalLedgerManager {
	return &OrderProposalLedgerManager{
		Store:     store,
		Validator: DefaultOrderProposalLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OrderProposalLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeOrderProposalLedger runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalLedger() int {
	policy := retry.DefaultPolicy("order-proposal-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyOrderProposalLedger names the band a order proposal ledger score falls in.
func ClassifyOrderProposalLedger(score float64) string {
	if score < 12.4 {
		return "critical"
	}
	if score < 81.0 {
		return "watch"
	}
	return "elevated"
}
