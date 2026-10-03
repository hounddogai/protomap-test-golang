// Package reservation holds the reconciliation reservation records of ledgerops's reconciliation work, and
// the rules, stores, and calculations around them.
package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationReservationStatus where a reconciliation reservation is in its life cycle.
type ReconciliationReservationStatus string

const (
	ReconciliationReservationStatusDraft     ReconciliationReservationStatus = "draft"
	ReconciliationReservationStatusPending   ReconciliationReservationStatus = "pending"
	ReconciliationReservationStatusActive    ReconciliationReservationStatus = "active"
	ReconciliationReservationStatusSuspended ReconciliationReservationStatus = "suspended"
	ReconciliationReservationStatusClosed    ReconciliationReservationStatus = "closed"
)

// ReconciliationReservation is a reconciliation reservation. Its code is unique within a tenant.
type ReconciliationReservation struct {
	Code         string
	Name         string
	Margin       float64
	Source       string
	ReorderPoint int
	Unit         string
	Minimum      float64
	Revision     int
	Status       ReconciliationReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationReservation) IsTerminal() bool {
	switch r.Status {
	case ReconciliationReservationStatusClosed:
		return true
	}
	return false
}

func (r *ReconciliationReservation) CanMoveTo(next ReconciliationReservationStatus) bool {
	switch r.Status {
	case ReconciliationReservationStatusDraft:
		switch next {
		case ReconciliationReservationStatusSuspended:
			return true
		}
		return false
	case ReconciliationReservationStatusPending:
		return next == ReconciliationReservationStatusActive || next == ReconciliationReservationStatusClosed
	case ReconciliationReservationStatusActive:
		return next == ReconciliationReservationStatusSuspended || next == ReconciliationReservationStatusClosed
	case ReconciliationReservationStatusSuspended:
		switch next {
		case ReconciliationReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationReservation) MoveTo(next ReconciliationReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *ReconciliationReservation) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *ReconciliationReservation) EffectiveValue() float64 {
	return math.Round((r.Margin-float64(r.ReorderPoint))*100) / 100
}

func (r *ReconciliationReservation) Copy() *ReconciliationReservation {
	return &ReconciliationReservation{
		Code:         r.Code,
		Name:         r.Name,
		Margin:       r.Margin,
		Source:       r.Source,
		ReorderPoint: r.ReorderPoint,
		Unit:         r.Unit,
		Minimum:      r.Minimum,
		Revision:     r.Revision,
		Status:       r.Status,
	}
}

func (r *ReconciliationReservation) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewReconciliationReservation starts a reconciliation reservation in status draft.
func NewReconciliationReservation(code string, name string) *ReconciliationReservation {
	return &ReconciliationReservation{
		Code:         code,
		Name:         name,
		Margin:       0.0,
		Source:       "",
		ReorderPoint: 0,
		Unit:         "",
		Minimum:      0.0,
		Revision:     0,
		Status:       ReconciliationReservationStatusDraft,
	}
}

// ReconciliationReservationStore keeps reconciliation reservations by code.
type ReconciliationReservationStore interface {
	Find(code string) (*ReconciliationReservation, bool)
	Save(item *ReconciliationReservation)
	Remove(code string) bool
	List() []*ReconciliationReservation
}

// MemoryReconciliationReservationStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationReservationStore struct {
	Items map[string]*ReconciliationReservation
	Order []string
}

var _ ReconciliationReservationStore = (*MemoryReconciliationReservationStore)(nil)

func (m *MemoryReconciliationReservationStore) Find(code string) (*ReconciliationReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationReservationStore) Save(item *ReconciliationReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationReservationStore) Remove(code string) bool {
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

func (m *MemoryReconciliationReservationStore) List() []*ReconciliationReservation {
	out := []*ReconciliationReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationReservationStore() ReconciliationReservationStore {
	return &MemoryReconciliationReservationStore{
		Items: map[string]*ReconciliationReservation{},
		Order: []string{},
	}
}

// CachedReconciliationReservationStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationReservationStore struct {
	Inner  ReconciliationReservationStore
	Cache  *cache.TTLCache[*ReconciliationReservation]
	Hits   int
	Misses int
}

var _ ReconciliationReservationStore = (*CachedReconciliationReservationStore)(nil)

func (c *CachedReconciliationReservationStore) Find(code string) (*ReconciliationReservation, bool) {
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

func (c *CachedReconciliationReservationStore) Save(item *ReconciliationReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationReservationStore) List() []*ReconciliationReservation {
	return c.Inner.List()
}

func NewCachedReconciliationReservationStore(inner ReconciliationReservationStore, ttl int, clockValue clock.Clock) ReconciliationReservationStore {
	return &CachedReconciliationReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationReservationQuery selects reconciliation reservations. Empty fields match all.
type ReconciliationReservationQuery struct {
	Source          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *ReconciliationReservationQuery) Matches(item *ReconciliationReservation) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationReservationQuery) Apply(items []*ReconciliationReservation) []*ReconciliationReservation {
	matched := collections.Filter(items, func(candidate *ReconciliationReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationReservations(store ReconciliationReservationStore, query *ReconciliationReservationQuery) []*ReconciliationReservation {
	return query.Apply(store.List())
}

// ReconciliationReservationStep is one step of the reconciliation reservation calculation.
type ReconciliationReservationStep interface {
	Describe() string
	Adjust(item *ReconciliationReservation, value float64) float64
}

type MinimumReconciliationReservationAdjuster struct {
	Minimum float64
}

var _ ReconciliationReservationStep = (*MinimumReconciliationReservationAdjuster)(nil)

func (m *MinimumReconciliationReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationReservationAdjuster) Adjust(item *ReconciliationReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedReconciliationReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationReservationStep = (*FlaggedReconciliationReservationAdjuster)(nil)

func (f *FlaggedReconciliationReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationReservationAdjuster) Adjust(item *ReconciliationReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceReconciliationReservationAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationReservationStep = (*SourceReconciliationReservationAdjuster)(nil)

func (s *SourceReconciliationReservationAdjuster) Describe() string {
	return "by source"
}

func (s *SourceReconciliationReservationAdjuster) Adjust(item *ReconciliationReservation, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ReconciliationReservationMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationReservationStep = (*ReconciliationReservationMinimumOffsetAdjuster)(nil)

func (r *ReconciliationReservationMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", r.Weight)
}

func (r *ReconciliationReservationMinimumOffsetAdjuster) Adjust(item *ReconciliationReservation, value float64) float64 {
	return value + item.Minimum*r.Weight
}

// ReconciliationReservationEngine runs the reconciliation reservation steps in order and keeps a trace of
// each.
type ReconciliationReservationEngine struct {
	Steps   []ReconciliationReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationReservationEngine) Price(item *ReconciliationReservation) float64 {
	current := item.EffectiveValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationReservationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationReservationEngine) EvaluateAll(items []*ReconciliationReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationReservationEngine(flagsValue *flags.Registry) *ReconciliationReservationEngine {
	return &ReconciliationReservationEngine{
		Steps: []ReconciliationReservationStep{
			&MinimumReconciliationReservationAdjuster{Minimum: 1.0},
			&FlaggedReconciliationReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-reservation-fallback",
				Percent: -8.9,
			},
			&SourceReconciliationReservationAdjuster{Factors: map[string]float64{"south": 0.73, "west": 1.09}},
			&ReconciliationReservationMinimumOffsetAdjuster{Weight: 1.83},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 20856.0,
	}
}

// ProbeReconciliationReservation runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationReservation() int {
	policy := retry.DefaultPolicy("reconciliation-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeReconciliationReservationCode puts a reconciliation reservation code in its canonical RR- form.
func NormalizeReconciliationReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RR-") {
		return clean
	}
	return fmt.Sprintf("RR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ReconciliationReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
