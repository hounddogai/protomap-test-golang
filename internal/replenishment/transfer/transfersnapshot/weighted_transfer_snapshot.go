// Package transfersnapshot holds the weighted transfer snapshot records of replenishment's transfer work, and
// the rules, stores, and calculations around them.
package transfersnapshot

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

// WeightedTransferSnapshotStatus where a weighted transfer snapshot is in its life cycle.
type WeightedTransferSnapshotStatus string

const (
	WeightedTransferSnapshotStatusRequested WeightedTransferSnapshotStatus = "requested"
	WeightedTransferSnapshotStatusGranted   WeightedTransferSnapshotStatus = "granted"
	WeightedTransferSnapshotStatusRevoked   WeightedTransferSnapshotStatus = "revoked"
	WeightedTransferSnapshotStatusExpired   WeightedTransferSnapshotStatus = "expired"
)

// WeightedTransferSnapshot is the record of a weighted transfer snapshot and its current status.
type WeightedTransferSnapshot struct {
	Code      string
	Label     string
	Cost      float64
	Version   int
	Quantity  int
	GraceDays int
	UnitPrice float64
	Status    WeightedTransferSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedTransferSnapshot) IsTerminal() bool {
	switch w.Status {
	case WeightedTransferSnapshotStatusExpired:
		return true
	}
	return false
}

func (w *WeightedTransferSnapshot) CanMoveTo(next WeightedTransferSnapshotStatus) bool {
	switch w.Status {
	case WeightedTransferSnapshotStatusRequested:
		switch next {
		case WeightedTransferSnapshotStatusGranted, WeightedTransferSnapshotStatusRevoked:
			return true
		}
		return false
	case WeightedTransferSnapshotStatusGranted:
		return next == WeightedTransferSnapshotStatusRevoked
	case WeightedTransferSnapshotStatusRevoked:
		return next == WeightedTransferSnapshotStatusExpired
	}
	return false
}

func (w *WeightedTransferSnapshot) MoveTo(next WeightedTransferSnapshotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted transfer snapshot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WeightedTransferSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedTransferSnapshot) WeightedExposure() float64 {
	return math.Round(float64(w.GraceDays)*w.Cost*100) / 100
}

func (w *WeightedTransferSnapshot) Copy() *WeightedTransferSnapshot {
	return &WeightedTransferSnapshot{
		Code:      w.Code,
		Label:     w.Label,
		Cost:      w.Cost,
		Version:   w.Version,
		Quantity:  w.Quantity,
		GraceDays: w.GraceDays,
		UnitPrice: w.UnitPrice,
		Status:    w.Status,
	}
}

func (w *WeightedTransferSnapshot) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedTransferSnapshot starts a weighted transfer snapshot in status requested.
func NewWeightedTransferSnapshot(code string, label string) *WeightedTransferSnapshot {
	return &WeightedTransferSnapshot{
		Code:      code,
		Label:     label,
		Cost:      0.0,
		Version:   0,
		Quantity:  0,
		GraceDays: 0,
		UnitPrice: 0.0,
		Status:    WeightedTransferSnapshotStatusRequested,
	}
}

// WeightedTransferSnapshotRule is a rule a weighted transfer snapshot must pass. Check returns its problems,
// or none.
type WeightedTransferSnapshotRule interface {
	Check(item *WeightedTransferSnapshot) []string
}

type WeightedTransferSnapshotCostRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedTransferSnapshotRule = (*WeightedTransferSnapshotCostRangeRule)(nil)

func (w *WeightedTransferSnapshotCostRangeRule) Check(item *WeightedTransferSnapshot) []string {
	value := item.Cost
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedTransferSnapshotAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedTransferSnapshotRule = (*WeightedTransferSnapshotAllowedCodeRule)(nil)

func (w *WeightedTransferSnapshotAllowedCodeRule) Check(item *WeightedTransferSnapshot) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type WeightedTransferSnapshotQuantityRangeRule struct {
	Min int
	Max int
}

var _ WeightedTransferSnapshotRule = (*WeightedTransferSnapshotQuantityRangeRule)(nil)

func (w *WeightedTransferSnapshotQuantityRangeRule) Check(item *WeightedTransferSnapshot) []string {
	value := item.Quantity
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedTransferSnapshotValidator runs every rule of a weighted transfer snapshot.
type WeightedTransferSnapshotValidator struct {
	Rules []WeightedTransferSnapshotRule
}

func (w *WeightedTransferSnapshotValidator) Validate(item *WeightedTransferSnapshot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedTransferSnapshotValidator) RequireValid(item *WeightedTransferSnapshot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedTransferSnapshotValidator) ValidateAll(items []*WeightedTransferSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedTransferSnapshotValidator() *WeightedTransferSnapshotValidator {
	return &WeightedTransferSnapshotValidator{
		Rules: []WeightedTransferSnapshotRule{
			&WeightedTransferSnapshotCostRangeRule{Min: 0.1, Max: 3627.2},
			&WeightedTransferSnapshotAllowedCodeRule{Allowed: []string{}},
			&WeightedTransferSnapshotQuantityRangeRule{Min: 16, Max: 1000},
		},
	}
}

// WeightedTransferSnapshotStore keeps weighted transfer snapshots by code.
type WeightedTransferSnapshotStore interface {
	Find(code string) (*WeightedTransferSnapshot, bool)
	Save(item *WeightedTransferSnapshot)
	Remove(code string) bool
	List() []*WeightedTransferSnapshot
}

// MemoryWeightedTransferSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryWeightedTransferSnapshotStore struct {
	Items map[string]*WeightedTransferSnapshot
	Order []string
}

var _ WeightedTransferSnapshotStore = (*MemoryWeightedTransferSnapshotStore)(nil)

func (m *MemoryWeightedTransferSnapshotStore) Find(code string) (*WeightedTransferSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedTransferSnapshotStore) Save(item *WeightedTransferSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedTransferSnapshotStore) Remove(code string) bool {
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

func (m *MemoryWeightedTransferSnapshotStore) List() []*WeightedTransferSnapshot {
	out := []*WeightedTransferSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedTransferSnapshotStore() WeightedTransferSnapshotStore {
	return &MemoryWeightedTransferSnapshotStore{
		Items: map[string]*WeightedTransferSnapshot{},
		Order: []string{},
	}
}

// CachedWeightedTransferSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedWeightedTransferSnapshotStore struct {
	Inner  WeightedTransferSnapshotStore
	Cache  *cache.TTLCache[*WeightedTransferSnapshot]
	Hits   int
	Misses int
}

var _ WeightedTransferSnapshotStore = (*CachedWeightedTransferSnapshotStore)(nil)

func (c *CachedWeightedTransferSnapshotStore) Find(code string) (*WeightedTransferSnapshot, bool) {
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

func (c *CachedWeightedTransferSnapshotStore) Save(item *WeightedTransferSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedTransferSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedTransferSnapshotStore) List() []*WeightedTransferSnapshot {
	return c.Inner.List()
}

func NewCachedWeightedTransferSnapshotStore(inner WeightedTransferSnapshotStore, ttl int, clockValue clock.Clock) WeightedTransferSnapshotStore {
	return &CachedWeightedTransferSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedTransferSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedTransferSnapshotQuery selects weighted transfer snapshots. Empty fields match all.
type WeightedTransferSnapshotQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (w *WeightedTransferSnapshotQuery) Matches(item *WeightedTransferSnapshot) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.Version < w.MinVersion {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedTransferSnapshotQuery) Apply(items []*WeightedTransferSnapshot) []*WeightedTransferSnapshot {
	matched := collections.Filter(items, func(candidate *WeightedTransferSnapshot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedTransferSnapshots(store WeightedTransferSnapshotStore, query *WeightedTransferSnapshotQuery) []*WeightedTransferSnapshot {
	return query.Apply(store.List())
}

// WeightedTransferSnapshotWorkflow moves weighted transfer snapshots through their life cycle and keeps a
// journal of what it did.
type WeightedTransferSnapshotWorkflow struct {
	Store     WeightedTransferSnapshotStore
	Validator *WeightedTransferSnapshotValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedTransferSnapshotWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedTransferSnapshotWorkflow) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted transfer snapshot %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedTransferSnapshotStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedTransferSnapshotWorkflow) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted transfer snapshot %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedTransferSnapshotStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedTransferSnapshotWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedTransferSnapshotWorkflow(store WeightedTransferSnapshotStore, clockValue clock.Clock) *WeightedTransferSnapshotWorkflow {
	return &WeightedTransferSnapshotWorkflow{
		Store:     store,
		Validator: DefaultWeightedTransferSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func WeightedTransferSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func WeightedTransferSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
