package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleCycleStatus where a endless aisle cycle is in its life cycle.
type EndlessAisleCycleStatus string

const (
	EndlessAisleCycleStatusDraft     EndlessAisleCycleStatus = "draft"
	EndlessAisleCycleStatusPending   EndlessAisleCycleStatus = "pending"
	EndlessAisleCycleStatusActive    EndlessAisleCycleStatus = "active"
	EndlessAisleCycleStatusSuspended EndlessAisleCycleStatus = "suspended"
	EndlessAisleCycleStatusClosed    EndlessAisleCycleStatus = "closed"
)

// EndlessAisleCycle is one endless aisle cycle, with what the planners need to act on it.
type EndlessAisleCycle struct {
	Code     string
	Label    string
	Priority int
	Archived bool
	VendorID string
	Discount float64
	Version  int
	EndsAt   int
	Status   EndlessAisleCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleCycle) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleCycleStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleCycle) CanMoveTo(next EndlessAisleCycleStatus) bool {
	switch e.Status {
	case EndlessAisleCycleStatusDraft:
		return next == EndlessAisleCycleStatusActive
	case EndlessAisleCycleStatusPending:
		return next == EndlessAisleCycleStatusSuspended || next == EndlessAisleCycleStatusClosed
	case EndlessAisleCycleStatusActive:
		return next == EndlessAisleCycleStatusSuspended || next == EndlessAisleCycleStatusClosed
	case EndlessAisleCycleStatusSuspended:
		return next == EndlessAisleCycleStatusClosed
	}
	return false
}

func (e *EndlessAisleCycle) MoveTo(next EndlessAisleCycleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle cycle %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.EndsAt = int(time.Now().Unix())
	e.Version += 1
	return nil
}

func (e *EndlessAisleCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Label)
}

func (e *EndlessAisleCycle) EffectiveValue() float64 {
	return math.Round((float64(e.Priority)+e.Discount)*100) / 100
}

func (e *EndlessAisleCycle) Copy() *EndlessAisleCycle {
	return &EndlessAisleCycle{
		Code:     e.Code,
		Label:    e.Label,
		Priority: e.Priority,
		Archived: e.Archived,
		VendorID: e.VendorID,
		Discount: e.Discount,
		Version:  e.Version,
		EndsAt:   e.EndsAt,
		Status:   e.Status,
	}
}

func (e *EndlessAisleCycle) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAisleCycle starts a endless aisle cycle in status draft.
func NewEndlessAisleCycle(code string, label string) *EndlessAisleCycle {
	return &EndlessAisleCycle{
		Code:     code,
		Label:    label,
		Priority: 0,
		Archived: false,
		VendorID: "",
		Discount: 0.0,
		Version:  0,
		EndsAt:   0,
		Status:   EndlessAisleCycleStatusDraft,
	}
}

// EndlessAisleCycleRule is a rule a endless aisle cycle must pass. Check returns its problems, or none.
type EndlessAisleCycleRule interface {
	Check(item *EndlessAisleCycle) []string
}

type EndlessAisleCycleAllowedLabelRule struct {
	Allowed []string
}

var _ EndlessAisleCycleRule = (*EndlessAisleCycleAllowedLabelRule)(nil)

func (e *EndlessAisleCycleAllowedLabelRule) Check(item *EndlessAisleCycle) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type EndlessAisleCycleVendorIDLengthRule struct {
	MaxLength int
}

var _ EndlessAisleCycleRule = (*EndlessAisleCycleVendorIDLengthRule)(nil)

func (e *EndlessAisleCycleVendorIDLengthRule) Check(item *EndlessAisleCycle) []string {
	size := len(item.VendorID)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleCycleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleCycleRule = (*EndlessAisleCycleDiscountRangeRule)(nil)

func (e *EndlessAisleCycleDiscountRangeRule) Check(item *EndlessAisleCycle) []string {
	value := item.Discount
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleCycleVersionRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleCycleRule = (*EndlessAisleCycleVersionRangeRule)(nil)

func (e *EndlessAisleCycleVersionRangeRule) Check(item *EndlessAisleCycle) []string {
	value := item.Version
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleCyclePriorityRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleCycleRule = (*EndlessAisleCyclePriorityRangeRule)(nil)

func (e *EndlessAisleCyclePriorityRangeRule) Check(item *EndlessAisleCycle) []string {
	value := item.Priority
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleCycleValidator runs every rule of a endless aisle cycle.
type EndlessAisleCycleValidator struct {
	Rules []EndlessAisleCycleRule
}

func (e *EndlessAisleCycleValidator) Validate(item *EndlessAisleCycle) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleCycleValidator) RequireValid(item *EndlessAisleCycle) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleCycleValidator) ValidateAll(items []*EndlessAisleCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleCycleValidator() *EndlessAisleCycleValidator {
	return &EndlessAisleCycleValidator{
		Rules: []EndlessAisleCycleRule{
			&EndlessAisleCycleAllowedLabelRule{Allowed: []string{}},
			&EndlessAisleCycleVendorIDLengthRule{MaxLength: 120},
			&EndlessAisleCycleDiscountRangeRule{Min: 0.8, Max: 2612.8},
			&EndlessAisleCycleVersionRangeRule{Min: 80, Max: 120},
			&EndlessAisleCyclePriorityRangeRule{Min: 86400, Max: 86400},
		},
	}
}

// EndlessAisleCycleStore keeps endless aisle cycles by code.
type EndlessAisleCycleStore interface {
	Find(code string) (*EndlessAisleCycle, bool)
	Save(item *EndlessAisleCycle)
	Remove(code string) bool
	List() []*EndlessAisleCycle
}

// MemoryEndlessAisleCycleStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleCycleStore struct {
	Items map[string]*EndlessAisleCycle
	Order []string
}

var _ EndlessAisleCycleStore = (*MemoryEndlessAisleCycleStore)(nil)

func (m *MemoryEndlessAisleCycleStore) Find(code string) (*EndlessAisleCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleCycleStore) Save(item *EndlessAisleCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleCycleStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleCycleStore) List() []*EndlessAisleCycle {
	out := []*EndlessAisleCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleCycleStore() EndlessAisleCycleStore {
	return &MemoryEndlessAisleCycleStore{Items: map[string]*EndlessAisleCycle{}, Order: []string{}}
}

// CachedEndlessAisleCycleStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleCycleStore struct {
	Inner  EndlessAisleCycleStore
	Cache  *cache.TTLCache[*EndlessAisleCycle]
	Hits   int
	Misses int
}

var _ EndlessAisleCycleStore = (*CachedEndlessAisleCycleStore)(nil)

func (c *CachedEndlessAisleCycleStore) Find(code string) (*EndlessAisleCycle, bool) {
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

func (c *CachedEndlessAisleCycleStore) Save(item *EndlessAisleCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleCycleStore) List() []*EndlessAisleCycle {
	return c.Inner.List()
}

func NewCachedEndlessAisleCycleStore(inner EndlessAisleCycleStore, ttl int, clockValue clock.Clock) EndlessAisleCycleStore {
	return &CachedEndlessAisleCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleCycleQuery selects endless aisle cycles. Empty fields match all.
type EndlessAisleCycleQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (e *EndlessAisleCycleQuery) Matches(item *EndlessAisleCycle) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.Discount < e.MinDiscount {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleCycleQuery) Apply(items []*EndlessAisleCycle) []*EndlessAisleCycle {
	matched := collections.Filter(items, func(candidate *EndlessAisleCycle) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleCycles(store EndlessAisleCycleStore, query *EndlessAisleCycleQuery) []*EndlessAisleCycle {
	return query.Apply(store.List())
}

// EndlessAisleCycleWorkflow moves endless aisle cycles through their life cycle and keeps a journal of what
// it did.
type EndlessAisleCycleWorkflow struct {
	Store     EndlessAisleCycleStore
	Validator *EndlessAisleCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleCycleWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleCycleWorkflow) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle cycle %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleCycleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (e *EndlessAisleCycleWorkflow) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle cycle %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleCycleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (e *EndlessAisleCycleWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleCycleWorkflow(store EndlessAisleCycleStore, clockValue clock.Clock) *EndlessAisleCycleWorkflow {
	return &EndlessAisleCycleWorkflow{
		Store:     store,
		Validator: DefaultEndlessAisleCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func EndlessAisleCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeEndlessAisleCycleCode puts a endless aisle cycle code in its canonical EAC- form.
func NormalizeEndlessAisleCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAC-") {
		return clean
	}
	return fmt.Sprintf("EAC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// EndlessAisleCycleBudgetFit counts how many amounts fit in a budget of 44418.0, in order.
func EndlessAisleCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44418.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
