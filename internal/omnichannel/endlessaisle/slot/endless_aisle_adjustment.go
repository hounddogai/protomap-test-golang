package slot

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

// EndlessAisleAdjustmentStatus where a endless aisle adjustment is in its life cycle.
type EndlessAisleAdjustmentStatus string

const (
	EndlessAisleAdjustmentStatusProposed  EndlessAisleAdjustmentStatus = "proposed"
	EndlessAisleAdjustmentStatusApproved  EndlessAisleAdjustmentStatus = "approved"
	EndlessAisleAdjustmentStatusRejected  EndlessAisleAdjustmentStatus = "rejected"
	EndlessAisleAdjustmentStatusWithdrawn EndlessAisleAdjustmentStatus = "withdrawn"
)

// EndlessAisleAdjustment is a endless aisle adjustment. Its code is unique within a tenant.
type EndlessAisleAdjustment struct {
	Code      string
	Name      string
	Category  string
	UnitPrice float64
	UpdatedAt int
	PromoCode string
	Ceiling   float64
	Status    EndlessAisleAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleAdjustment) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (e *EndlessAisleAdjustment) CanMoveTo(next EndlessAisleAdjustmentStatus) bool {
	switch e.Status {
	case EndlessAisleAdjustmentStatusProposed:
		return next == EndlessAisleAdjustmentStatusRejected
	case EndlessAisleAdjustmentStatusApproved:
		return next == EndlessAisleAdjustmentStatusRejected
	case EndlessAisleAdjustmentStatusRejected:
		switch next {
		case EndlessAisleAdjustmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleAdjustment) MoveTo(next EndlessAisleAdjustmentStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle adjustment %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *EndlessAisleAdjustment) AdjustedVolume() float64 {
	return math.Round((e.Ceiling-float64(e.UpdatedAt))*100) / 100
}

func (e *EndlessAisleAdjustment) Copy() *EndlessAisleAdjustment {
	return &EndlessAisleAdjustment{
		Code:      e.Code,
		Name:      e.Name,
		Category:  e.Category,
		UnitPrice: e.UnitPrice,
		UpdatedAt: e.UpdatedAt,
		PromoCode: e.PromoCode,
		Ceiling:   e.Ceiling,
		Status:    e.Status,
	}
}

func (e *EndlessAisleAdjustment) GroupKey() string {
	return text.Normalize(e.Category)
}

// NewEndlessAisleAdjustment starts a endless aisle adjustment in status proposed.
func NewEndlessAisleAdjustment(code string, name string) *EndlessAisleAdjustment {
	return &EndlessAisleAdjustment{
		Code:      code,
		Name:      name,
		Category:  "",
		UnitPrice: 0.0,
		UpdatedAt: 0,
		PromoCode: "",
		Ceiling:   0.0,
		Status:    EndlessAisleAdjustmentStatusProposed,
	}
}

// EndlessAisleAdjustmentRule is a rule a endless aisle adjustment must pass. Check returns its problems, or
// none.
type EndlessAisleAdjustmentRule interface {
	Check(item *EndlessAisleAdjustment) []string
}

type EndlessAisleAdjustmentPromoCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleAdjustmentRule = (*EndlessAisleAdjustmentPromoCodeLengthRule)(nil)

func (e *EndlessAisleAdjustmentPromoCodeLengthRule) Check(item *EndlessAisleAdjustment) []string {
	size := len(item.PromoCode)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleAdjustmentRequiredCategoryRule struct {
	Message string
}

var _ EndlessAisleAdjustmentRule = (*EndlessAisleAdjustmentRequiredCategoryRule)(nil)

func (e *EndlessAisleAdjustmentRequiredCategoryRule) Check(item *EndlessAisleAdjustment) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleAdjustmentUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleAdjustmentRule = (*EndlessAisleAdjustmentUpdatedAtRangeRule)(nil)

func (e *EndlessAisleAdjustmentUpdatedAtRangeRule) Check(item *EndlessAisleAdjustment) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleAdjustmentRequiredNameRule struct {
	Message string
}

var _ EndlessAisleAdjustmentRule = (*EndlessAisleAdjustmentRequiredNameRule)(nil)

func (e *EndlessAisleAdjustmentRequiredNameRule) Check(item *EndlessAisleAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAisleAdjustmentValidator runs every rule of a endless aisle adjustment.
type EndlessAisleAdjustmentValidator struct {
	Rules []EndlessAisleAdjustmentRule
}

func (e *EndlessAisleAdjustmentValidator) Validate(item *EndlessAisleAdjustment) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleAdjustmentValidator) RequireValid(item *EndlessAisleAdjustment) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleAdjustmentValidator) ValidateAll(items []*EndlessAisleAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleAdjustmentValidator() *EndlessAisleAdjustmentValidator {
	return &EndlessAisleAdjustmentValidator{
		Rules: []EndlessAisleAdjustmentRule{
			&EndlessAisleAdjustmentPromoCodeLengthRule{MaxLength: 255},
			&EndlessAisleAdjustmentRequiredCategoryRule{Message: "endless aisle adjustment needs a value"},
			&EndlessAisleAdjustmentUpdatedAtRangeRule{Min: 16, Max: 32},
			&EndlessAisleAdjustmentRequiredNameRule{Message: "endless aisle adjustment needs an entry"},
		},
	}
}

// EndlessAisleAdjustmentStore keeps endless aisle adjustments by code.
type EndlessAisleAdjustmentStore interface {
	Find(code string) (*EndlessAisleAdjustment, bool)
	Save(item *EndlessAisleAdjustment)
	Remove(code string) bool
	List() []*EndlessAisleAdjustment
}

// MemoryEndlessAisleAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleAdjustmentStore struct {
	Items map[string]*EndlessAisleAdjustment
	Order []string
}

var _ EndlessAisleAdjustmentStore = (*MemoryEndlessAisleAdjustmentStore)(nil)

func (m *MemoryEndlessAisleAdjustmentStore) Find(code string) (*EndlessAisleAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleAdjustmentStore) Save(item *EndlessAisleAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleAdjustmentStore) List() []*EndlessAisleAdjustment {
	out := []*EndlessAisleAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleAdjustmentStore() EndlessAisleAdjustmentStore {
	return &MemoryEndlessAisleAdjustmentStore{Items: map[string]*EndlessAisleAdjustment{}, Order: []string{}}
}

// CachedEndlessAisleAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleAdjustmentStore struct {
	Inner  EndlessAisleAdjustmentStore
	Cache  *cache.TTLCache[*EndlessAisleAdjustment]
	Hits   int
	Misses int
}

var _ EndlessAisleAdjustmentStore = (*CachedEndlessAisleAdjustmentStore)(nil)

func (c *CachedEndlessAisleAdjustmentStore) Find(code string) (*EndlessAisleAdjustment, bool) {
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

func (c *CachedEndlessAisleAdjustmentStore) Save(item *EndlessAisleAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleAdjustmentStore) List() []*EndlessAisleAdjustment {
	return c.Inner.List()
}

func NewCachedEndlessAisleAdjustmentStore(inner EndlessAisleAdjustmentStore, ttl int, clockValue clock.Clock) EndlessAisleAdjustmentStore {
	return &CachedEndlessAisleAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleAdjustmentQuery selects endless aisle adjustments. Empty fields match all.
type EndlessAisleAdjustmentQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (e *EndlessAisleAdjustmentQuery) Matches(item *EndlessAisleAdjustment) bool {
	if e.Category != "" && text.Normalize(item.Category) != text.Normalize(e.Category) {
		return false
	}
	if item.UnitPrice < e.MinUnitPrice {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleAdjustmentQuery) Apply(items []*EndlessAisleAdjustment) []*EndlessAisleAdjustment {
	matched := collections.Filter(items, func(candidate *EndlessAisleAdjustment) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleAdjustments(store EndlessAisleAdjustmentStore, query *EndlessAisleAdjustmentQuery) []*EndlessAisleAdjustment {
	return query.Apply(store.List())
}

// EndlessAisleAdjustmentService moves endless aisle adjustments through their life cycle and keeps a journal
// of what it did.
type EndlessAisleAdjustmentService struct {
	Store     EndlessAisleAdjustmentStore
	Validator *EndlessAisleAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleAdjustmentService) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleAdjustmentService) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle adjustment %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleAdjustmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (e *EndlessAisleAdjustmentService) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle adjustment %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleAdjustmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (e *EndlessAisleAdjustmentService) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewEndlessAisleAdjustmentService(store EndlessAisleAdjustmentStore, clockValue clock.Clock) *EndlessAisleAdjustmentService {
	return &EndlessAisleAdjustmentService{
		Store:     store,
		Validator: DefaultEndlessAisleAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func EndlessAisleAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func EndlessAisleAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
