// Package entry holds the reconciliation entry records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package entry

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

// ReconciliationEntryStatus where a reconciliation entry is in its life cycle.
type ReconciliationEntryStatus string

const (
	ReconciliationEntryStatusOpen     ReconciliationEntryStatus = "open"
	ReconciliationEntryStatusInReview ReconciliationEntryStatus = "in_review"
	ReconciliationEntryStatusResolved ReconciliationEntryStatus = "resolved"
	ReconciliationEntryStatusReopened ReconciliationEntryStatus = "reopened"
	ReconciliationEntryStatusArchived ReconciliationEntryStatus = "archived"
)

// ReconciliationEntry is a reconciliation entry. Its code is unique within a tenant.
type ReconciliationEntry struct {
	Code       string
	Name       string
	Amount     float64
	Margin     float64
	Discount   float64
	Summary    string
	Timezone   string
	ExpiresAt  int
	Weight     float64
	Attributes map[string]string
	Phone      string
	Status     ReconciliationEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationEntry) IsTerminal() bool {
	switch r.Status {
	case ReconciliationEntryStatusArchived:
		return true
	}
	return false
}

func (r *ReconciliationEntry) CanMoveTo(next ReconciliationEntryStatus) bool {
	switch r.Status {
	case ReconciliationEntryStatusOpen:
		switch next {
		case ReconciliationEntryStatusResolved, ReconciliationEntryStatusArchived:
			return true
		}
		return false
	case ReconciliationEntryStatusInReview:
		switch next {
		case ReconciliationEntryStatusReopened:
			return true
		}
		return false
	case ReconciliationEntryStatusResolved:
		return next == ReconciliationEntryStatusReopened
	case ReconciliationEntryStatusReopened:
		switch next {
		case ReconciliationEntryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationEntry) MoveTo(next ReconciliationEntryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation entry %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationEntry) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *ReconciliationEntry) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationEntry) WeightedExposure() float64 {
	return math.Round((r.Margin+r.Weight)*100) / 100
}

func (r *ReconciliationEntry) Copy() *ReconciliationEntry {
	return &ReconciliationEntry{
		Code:       r.Code,
		Name:       r.Name,
		Amount:     r.Amount,
		Margin:     r.Margin,
		Discount:   r.Discount,
		Summary:    r.Summary,
		Timezone:   r.Timezone,
		ExpiresAt:  r.ExpiresAt,
		Weight:     r.Weight,
		Attributes: r.Attributes,
		Phone:      r.Phone,
		Status:     r.Status,
	}
}

func (r *ReconciliationEntry) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationEntry starts a reconciliation entry in status open.
func NewReconciliationEntry(code string, name string) *ReconciliationEntry {
	return &ReconciliationEntry{
		Code:       code,
		Name:       name,
		Amount:     0.0,
		Margin:     0.0,
		Discount:   0.0,
		Summary:    "",
		Timezone:   "",
		ExpiresAt:  0,
		Weight:     0.0,
		Attributes: map[string]string{},
		Phone:      "",
		Status:     ReconciliationEntryStatusOpen,
	}
}

// ReconciliationEntryRule is a rule a reconciliation entry must pass. Check returns its problems, or none.
type ReconciliationEntryRule interface {
	Check(item *ReconciliationEntry) []string
}

type ReconciliationEntryNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationEntryRule = (*ReconciliationEntryNameLengthRule)(nil)

func (r *ReconciliationEntryNameLengthRule) Check(item *ReconciliationEntry) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationEntryAllowedCodeRule struct {
	Allowed []string
}

var _ ReconciliationEntryRule = (*ReconciliationEntryAllowedCodeRule)(nil)

func (r *ReconciliationEntryAllowedCodeRule) Check(item *ReconciliationEntry) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type ReconciliationEntryExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationEntryRule = (*ReconciliationEntryExpiresAtRangeRule)(nil)

func (r *ReconciliationEntryExpiresAtRangeRule) Check(item *ReconciliationEntry) []string {
	value := item.ExpiresAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationEntrySummaryLengthRule struct {
	MaxLength int
}

var _ ReconciliationEntryRule = (*ReconciliationEntrySummaryLengthRule)(nil)

func (r *ReconciliationEntrySummaryLengthRule) Check(item *ReconciliationEntry) []string {
	size := len(item.Summary)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationEntryCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationEntryRule = (*ReconciliationEntryCodePrefixRule)(nil)

func (r *ReconciliationEntryCodePrefixRule) Check(item *ReconciliationEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// ReconciliationEntryValidator runs every rule of a reconciliation entry.
type ReconciliationEntryValidator struct {
	Rules []ReconciliationEntryRule
}

func (r *ReconciliationEntryValidator) Validate(item *ReconciliationEntry) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationEntryValidator) RequireValid(item *ReconciliationEntry) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationEntryValidator) ValidateAll(items []*ReconciliationEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationEntryValidator() *ReconciliationEntryValidator {
	return &ReconciliationEntryValidator{
		Rules: []ReconciliationEntryRule{
			&ReconciliationEntryNameLengthRule{MaxLength: 80},
			&ReconciliationEntryAllowedCodeRule{Allowed: []string{"adaptive", "legacy"}},
			&ReconciliationEntryExpiresAtRangeRule{Min: 255, Max: 1000},
			&ReconciliationEntrySummaryLengthRule{MaxLength: 255},
			&ReconciliationEntryCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ReconciliationEntryStore keeps reconciliation entries by code.
type ReconciliationEntryStore interface {
	Find(code string) (*ReconciliationEntry, bool)
	Save(item *ReconciliationEntry)
	Remove(code string) bool
	List() []*ReconciliationEntry
}

// MemoryReconciliationEntryStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationEntryStore struct {
	Items map[string]*ReconciliationEntry
	Order []string
}

var _ ReconciliationEntryStore = (*MemoryReconciliationEntryStore)(nil)

func (m *MemoryReconciliationEntryStore) Find(code string) (*ReconciliationEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationEntryStore) Save(item *ReconciliationEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationEntryStore) Remove(code string) bool {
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

func (m *MemoryReconciliationEntryStore) List() []*ReconciliationEntry {
	out := []*ReconciliationEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationEntryStore() ReconciliationEntryStore {
	return &MemoryReconciliationEntryStore{Items: map[string]*ReconciliationEntry{}, Order: []string{}}
}

// CachedReconciliationEntryStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationEntryStore struct {
	Inner  ReconciliationEntryStore
	Cache  *cache.TTLCache[*ReconciliationEntry]
	Hits   int
	Misses int
}

var _ ReconciliationEntryStore = (*CachedReconciliationEntryStore)(nil)

func (c *CachedReconciliationEntryStore) Find(code string) (*ReconciliationEntry, bool) {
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

func (c *CachedReconciliationEntryStore) Save(item *ReconciliationEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationEntryStore) List() []*ReconciliationEntry {
	return c.Inner.List()
}

func NewCachedReconciliationEntryStore(inner ReconciliationEntryStore, ttl int, clockValue clock.Clock) ReconciliationEntryStore {
	return &CachedReconciliationEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationEntryQuery selects reconciliation entries. Empty fields match all.
type ReconciliationEntryQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (r *ReconciliationEntryQuery) Matches(item *ReconciliationEntry) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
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

func (r *ReconciliationEntryQuery) Apply(items []*ReconciliationEntry) []*ReconciliationEntry {
	matched := collections.Filter(items, func(candidate *ReconciliationEntry) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationEntries(store ReconciliationEntryStore, query *ReconciliationEntryQuery) []*ReconciliationEntry {
	return query.Apply(store.List())
}

// ReconciliationEntryFactor is one step of the reconciliation entry calculation.
type ReconciliationEntryFactor interface {
	Describe() string
	Adjust(item *ReconciliationEntry, value float64) float64
}

type CapReconciliationEntryAdjuster struct {
	Cap float64
}

var _ ReconciliationEntryFactor = (*CapReconciliationEntryAdjuster)(nil)

func (c *CapReconciliationEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationEntryAdjuster) Adjust(item *ReconciliationEntry, value float64) float64 {
	return min(value, c.Cap)
}

type PercentReconciliationEntryAdjuster struct {
	Percent float64
}

var _ ReconciliationEntryFactor = (*PercentReconciliationEntryAdjuster)(nil)

func (p *PercentReconciliationEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationEntryAdjuster) Adjust(item *ReconciliationEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredReconciliationEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationEntryFactor = (*TieredReconciliationEntryAdjuster)(nil)

func (trea *TieredReconciliationEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredReconciliationEntryAdjuster) Adjust(item *ReconciliationEntry, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

type MinimumReconciliationEntryAdjuster struct {
	Minimum float64
}

var _ ReconciliationEntryFactor = (*MinimumReconciliationEntryAdjuster)(nil)

func (m *MinimumReconciliationEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationEntryAdjuster) Adjust(item *ReconciliationEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ReconciliationEntryEngine runs the reconciliation entry steps in order and keeps a trace of each.
type ReconciliationEntryEngine struct {
	Steps   []ReconciliationEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationEntryEngine) Price(item *ReconciliationEntry) float64 {
	current := item.WeightedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationEntryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationEntryEngine) EvaluateAll(items []*ReconciliationEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationEntryEngine() *ReconciliationEntryEngine {
	return &ReconciliationEntryEngine{
		Steps: []ReconciliationEntryFactor{
			&CapReconciliationEntryAdjuster{Cap: 29555.0},
			&PercentReconciliationEntryAdjuster{Percent: -5.9},
			&TieredReconciliationEntryAdjuster{Bounds: []float64{8293.0, 9260.0}, Rates: []float64{1.12, 1.14}},
			&MinimumReconciliationEntryAdjuster{Minimum: 25.4},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 80743.2,
	}
}

// ReconciliationEntryService moves reconciliation entries through their life cycle and keeps a journal of
// what it did.
type ReconciliationEntryService struct {
	Store     ReconciliationEntryStore
	Validator *ReconciliationEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationEntryEngine
}

func (r *ReconciliationEntryService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationEntryService) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation entry %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationEntryStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *ReconciliationEntryService) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation entry %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationEntryStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *ReconciliationEntryService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation entry %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationEntryService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewReconciliationEntryService(store ReconciliationEntryStore, clockValue clock.Clock) *ReconciliationEntryService {
	return &ReconciliationEntryService{
		Store:     store,
		Validator: DefaultReconciliationEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationEntryEngine(),
	}
}

// NormalizeReconciliationEntryCode puts a reconciliation entry code in its canonical RE- form.
func NormalizeReconciliationEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RE-") {
		return clean
	}
	return fmt.Sprintf("RE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ReconciliationEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
