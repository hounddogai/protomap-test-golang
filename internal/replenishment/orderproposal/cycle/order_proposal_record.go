package cycle

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalRecordStatus where a order proposal record is in its life cycle.
type OrderProposalRecordStatus string

const (
	OrderProposalRecordStatusPlanned    OrderProposalRecordStatus = "planned"
	OrderProposalRecordStatusScheduled  OrderProposalRecordStatus = "scheduled"
	OrderProposalRecordStatusInProgress OrderProposalRecordStatus = "in_progress"
	OrderProposalRecordStatusCompleted  OrderProposalRecordStatus = "completed"
	OrderProposalRecordStatusCancelled  OrderProposalRecordStatus = "cancelled"
)

// OrderProposalRecord is a order proposal record as the order proposal team keeps it.
type OrderProposalRecord struct {
	Code            string
	Title           string
	Aisle           string
	DurationMinutes int
	Phone           string
	Source          string
	Status          OrderProposalRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalRecord) IsTerminal() bool {
	switch o.Status {
	case OrderProposalRecordStatusCancelled:
		return true
	}
	return false
}

func (o *OrderProposalRecord) CanMoveTo(next OrderProposalRecordStatus) bool {
	switch o.Status {
	case OrderProposalRecordStatusPlanned:
		switch next {
		case OrderProposalRecordStatusScheduled:
			return true
		}
		return false
	case OrderProposalRecordStatusScheduled:
		return next == OrderProposalRecordStatusCompleted
	case OrderProposalRecordStatusInProgress:
		return next == OrderProposalRecordStatusCompleted || next == OrderProposalRecordStatusCancelled
	case OrderProposalRecordStatusCompleted:
		return next == OrderProposalRecordStatusCancelled
	}
	return false
}

func (o *OrderProposalRecord) MoveTo(next OrderProposalRecordStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal record %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalRecord) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalRecord) MeasuredValue() float64 {
	return float64(o.DurationMinutes)
}

func (o *OrderProposalRecord) Copy() *OrderProposalRecord {
	return &OrderProposalRecord{
		Code:            o.Code,
		Title:           o.Title,
		Aisle:           o.Aisle,
		DurationMinutes: o.DurationMinutes,
		Phone:           o.Phone,
		Source:          o.Source,
		Status:          o.Status,
	}
}

func (o *OrderProposalRecord) GroupKey() string {
	return text.Normalize(o.Source)
}

// NewOrderProposalRecord starts a order proposal record in status planned.
func NewOrderProposalRecord(code string, title string) *OrderProposalRecord {
	return &OrderProposalRecord{
		Code:            code,
		Title:           title,
		Aisle:           "",
		DurationMinutes: 0,
		Phone:           "",
		Source:          "",
		Status:          OrderProposalRecordStatusPlanned,
	}
}

// OrderProposalRecordRule is a rule a order proposal record must pass. Check returns its problems, or none.
type OrderProposalRecordRule interface {
	Check(item *OrderProposalRecord) []string
}

type OrderProposalRecordCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalRecordRule = (*OrderProposalRecordCodePrefixRule)(nil)

func (o *OrderProposalRecordCodePrefixRule) Check(item *OrderProposalRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalRecordRequiredTitleRule struct {
	Message string
}

var _ OrderProposalRecordRule = (*OrderProposalRecordRequiredTitleRule)(nil)

func (o *OrderProposalRecordRequiredTitleRule) Check(item *OrderProposalRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalRecordPhoneLengthRule struct {
	MaxLength int
}

var _ OrderProposalRecordRule = (*OrderProposalRecordPhoneLengthRule)(nil)

func (o *OrderProposalRecordPhoneLengthRule) Check(item *OrderProposalRecord) []string {
	size := len(item.Phone)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OrderProposalRecordValidator runs every rule of a order proposal record.
type OrderProposalRecordValidator struct {
	Rules []OrderProposalRecordRule
}

func (o *OrderProposalRecordValidator) Validate(item *OrderProposalRecord) []string {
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

func (o *OrderProposalRecordValidator) RequireValid(item *OrderProposalRecord) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalRecordValidator) ValidateAll(items []*OrderProposalRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalRecordValidator() *OrderProposalRecordValidator {
	return &OrderProposalRecordValidator{
		Rules: []OrderProposalRecordRule{
			&OrderProposalRecordCodePrefixRule{Prefix: "OPS"},
			&OrderProposalRecordRequiredTitleRule{Message: "order proposal record needs an entry"},
			&OrderProposalRecordPhoneLengthRule{MaxLength: 1000},
		},
	}
}

// OrderProposalRecordStore keeps order proposal records by code.
type OrderProposalRecordStore interface {
	Find(code string) (*OrderProposalRecord, bool)
	Save(item *OrderProposalRecord)
	Remove(code string) bool
	List() []*OrderProposalRecord
}

// MemoryOrderProposalRecordStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalRecordStore struct {
	Items map[string]*OrderProposalRecord
	Order []string
}

var _ OrderProposalRecordStore = (*MemoryOrderProposalRecordStore)(nil)

func (m *MemoryOrderProposalRecordStore) Find(code string) (*OrderProposalRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalRecordStore) Save(item *OrderProposalRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalRecordStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalRecordStore) List() []*OrderProposalRecord {
	out := []*OrderProposalRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalRecordStore() OrderProposalRecordStore {
	return &MemoryOrderProposalRecordStore{Items: map[string]*OrderProposalRecord{}, Order: []string{}}
}

// CachedOrderProposalRecordStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalRecordStore struct {
	Inner  OrderProposalRecordStore
	Cache  *cache.TTLCache[*OrderProposalRecord]
	Hits   int
	Misses int
}

var _ OrderProposalRecordStore = (*CachedOrderProposalRecordStore)(nil)

func (c *CachedOrderProposalRecordStore) Find(code string) (*OrderProposalRecord, bool) {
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

func (c *CachedOrderProposalRecordStore) Save(item *OrderProposalRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalRecordStore) List() []*OrderProposalRecord {
	return c.Inner.List()
}

func NewCachedOrderProposalRecordStore(inner OrderProposalRecordStore, ttl int, clockValue clock.Clock) OrderProposalRecordStore {
	return &CachedOrderProposalRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalRecordQuery selects order proposal records. Empty fields match all.
type OrderProposalRecordQuery struct {
	Source             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (o *OrderProposalRecordQuery) Matches(item *OrderProposalRecord) bool {
	if o.Source != "" && text.Normalize(item.Source) != text.Normalize(o.Source) {
		return false
	}
	if item.DurationMinutes < o.MinDurationMinutes {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalRecordQuery) Apply(items []*OrderProposalRecord) []*OrderProposalRecord {
	matched := collections.Filter(items, func(candidate *OrderProposalRecord) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalRecords(store OrderProposalRecordStore, query *OrderProposalRecordQuery) []*OrderProposalRecord {
	return query.Apply(store.List())
}

// OrderProposalRecordCoordinator moves order proposal records through their life cycle and keeps a journal of
// what it did.
type OrderProposalRecordCoordinator struct {
	Store     OrderProposalRecordStore
	Validator *OrderProposalRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalRecordCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalRecordCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal record %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalRecordStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OrderProposalRecordCoordinator) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal record %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalRecordStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OrderProposalRecordCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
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

func NewOrderProposalRecordCoordinator(store OrderProposalRecordStore, clockValue clock.Clock) *OrderProposalRecordCoordinator {
	return &OrderProposalRecordCoordinator{
		Store:     store,
		Validator: DefaultOrderProposalRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeOrderProposalRecord runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalRecord() int {
	policy := retry.DefaultPolicy("order-proposal-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OrderProposalRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
