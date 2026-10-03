package digest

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

// ReconciliationMappingStatus where a reconciliation mapping is in its life cycle.
type ReconciliationMappingStatus string

const (
	ReconciliationMappingStatusProposed  ReconciliationMappingStatus = "proposed"
	ReconciliationMappingStatusApproved  ReconciliationMappingStatus = "approved"
	ReconciliationMappingStatusRejected  ReconciliationMappingStatus = "rejected"
	ReconciliationMappingStatusWithdrawn ReconciliationMappingStatus = "withdrawn"
)

// ReconciliationMapping is a reconciliation mapping as the reconciliation team keeps it.
type ReconciliationMapping struct {
	Code      string
	Label     string
	Amount    float64
	StoreID   string
	Approved  bool
	Region    string
	UpdatedAt int
	Status    ReconciliationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationMapping) IsTerminal() bool {
	switch r.Status {
	case ReconciliationMappingStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationMapping) CanMoveTo(next ReconciliationMappingStatus) bool {
	switch r.Status {
	case ReconciliationMappingStatusProposed:
		return next == ReconciliationMappingStatusApproved || next == ReconciliationMappingStatusRejected
	case ReconciliationMappingStatusApproved:
		return next == ReconciliationMappingStatusRejected
	case ReconciliationMappingStatusRejected:
		return next == ReconciliationMappingStatusWithdrawn
	}
	return false
}

func (r *ReconciliationMapping) MoveTo(next ReconciliationMappingStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation mapping %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationMapping) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *ReconciliationMapping) EffectiveValue() float64 {
	return math.Round(float64(r.UpdatedAt)*r.Amount*100) / 100
}

func (r *ReconciliationMapping) Copy() *ReconciliationMapping {
	return &ReconciliationMapping{
		Code:      r.Code,
		Label:     r.Label,
		Amount:    r.Amount,
		StoreID:   r.StoreID,
		Approved:  r.Approved,
		Region:    r.Region,
		UpdatedAt: r.UpdatedAt,
		Status:    r.Status,
	}
}

func (r *ReconciliationMapping) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewReconciliationMapping starts a reconciliation mapping in status proposed.
func NewReconciliationMapping(code string, label string) *ReconciliationMapping {
	return &ReconciliationMapping{
		Code:      code,
		Label:     label,
		Amount:    0.0,
		StoreID:   "",
		Approved:  false,
		Region:    "",
		UpdatedAt: 0,
		Status:    ReconciliationMappingStatusProposed,
	}
}

// ReconciliationMappingRule is a rule a reconciliation mapping must pass. Check returns its problems, or
// none.
type ReconciliationMappingRule interface {
	Check(item *ReconciliationMapping) []string
}

type ReconciliationMappingRegionLengthRule struct {
	MaxLength int
}

var _ ReconciliationMappingRule = (*ReconciliationMappingRegionLengthRule)(nil)

func (r *ReconciliationMappingRegionLengthRule) Check(item *ReconciliationMapping) []string {
	size := len(item.Region)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationMappingCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationMappingRule = (*ReconciliationMappingCodePrefixRule)(nil)

func (r *ReconciliationMappingCodePrefixRule) Check(item *ReconciliationMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type ReconciliationMappingApprovedGuardRule struct {
	Limit float64
}

var _ ReconciliationMappingRule = (*ReconciliationMappingApprovedGuardRule)(nil)

func (r *ReconciliationMappingApprovedGuardRule) Check(item *ReconciliationMapping) []string {
	if item.Approved && item.Amount > r.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while approved", item.Amount, r.Limit)}
	}
	return []string{}
}

type ReconciliationMappingRequiredLabelRule struct {
	Message string
}

var _ ReconciliationMappingRule = (*ReconciliationMappingRequiredLabelRule)(nil)

func (r *ReconciliationMappingRequiredLabelRule) Check(item *ReconciliationMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationMappingValidator runs every rule of a reconciliation mapping.
type ReconciliationMappingValidator struct {
	Rules []ReconciliationMappingRule
}

func (r *ReconciliationMappingValidator) Validate(item *ReconciliationMapping) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationMappingValidator) RequireValid(item *ReconciliationMapping) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationMappingValidator) ValidateAll(items []*ReconciliationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationMappingValidator() *ReconciliationMappingValidator {
	return &ReconciliationMappingValidator{
		Rules: []ReconciliationMappingRule{
			&ReconciliationMappingRegionLengthRule{MaxLength: 32},
			&ReconciliationMappingCodePrefixRule{Prefix: "X"},
			&ReconciliationMappingApprovedGuardRule{Limit: 1.7},
			&ReconciliationMappingRequiredLabelRule{Message: "reconciliation mapping needs an entry"},
		},
	}
}

// ReconciliationMappingStore keeps reconciliation mappings by code.
type ReconciliationMappingStore interface {
	Find(code string) (*ReconciliationMapping, bool)
	Save(item *ReconciliationMapping)
	Remove(code string) bool
	List() []*ReconciliationMapping
}

// MemoryReconciliationMappingStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationMappingStore struct {
	Items map[string]*ReconciliationMapping
	Order []string
}

var _ ReconciliationMappingStore = (*MemoryReconciliationMappingStore)(nil)

func (m *MemoryReconciliationMappingStore) Find(code string) (*ReconciliationMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationMappingStore) Save(item *ReconciliationMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationMappingStore) Remove(code string) bool {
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

func (m *MemoryReconciliationMappingStore) List() []*ReconciliationMapping {
	out := []*ReconciliationMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationMappingStore() ReconciliationMappingStore {
	return &MemoryReconciliationMappingStore{Items: map[string]*ReconciliationMapping{}, Order: []string{}}
}

// CachedReconciliationMappingStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationMappingStore struct {
	Inner  ReconciliationMappingStore
	Cache  *cache.TTLCache[*ReconciliationMapping]
	Hits   int
	Misses int
}

var _ ReconciliationMappingStore = (*CachedReconciliationMappingStore)(nil)

func (c *CachedReconciliationMappingStore) Find(code string) (*ReconciliationMapping, bool) {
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

func (c *CachedReconciliationMappingStore) Save(item *ReconciliationMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationMappingStore) List() []*ReconciliationMapping {
	return c.Inner.List()
}

func NewCachedReconciliationMappingStore(inner ReconciliationMappingStore, ttl int, clockValue clock.Clock) ReconciliationMappingStore {
	return &CachedReconciliationMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationMappingQuery selects reconciliation mappings. Empty fields match all.
type ReconciliationMappingQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (r *ReconciliationMappingQuery) Matches(item *ReconciliationMapping) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.Amount < r.MinAmount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationMappingQuery) Apply(items []*ReconciliationMapping) []*ReconciliationMapping {
	matched := collections.Filter(items, func(candidate *ReconciliationMapping) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationMappings(store ReconciliationMappingStore, query *ReconciliationMappingQuery) []*ReconciliationMapping {
	return query.Apply(store.List())
}

// ReconciliationMappingWorkflow moves reconciliation mappings through their life cycle and keeps a journal of
// what it did.
type ReconciliationMappingWorkflow struct {
	Store     ReconciliationMappingStore
	Validator *ReconciliationMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationMappingWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationMappingWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation mapping %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationMappingStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *ReconciliationMappingWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation mapping %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationMappingStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *ReconciliationMappingWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationMappingWorkflow(store ReconciliationMappingStore, clockValue clock.Clock) *ReconciliationMappingWorkflow {
	return &ReconciliationMappingWorkflow{
		Store:     store,
		Validator: DefaultReconciliationMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ReconciliationMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeReconciliationMappingCode puts a reconciliation mapping code in its canonical RM- form.
func NormalizeReconciliationMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RM-") {
		return clean
	}
	return fmt.Sprintf("RM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ReconciliationMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
