// Package baseline holds the weighted price ladder baseline records of pricingops's price ladder work, and
// the rules, stores, and calculations around them.
package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedPriceLadderBaselineStatus where a weighted price ladder baseline is in its life cycle.
type WeightedPriceLadderBaselineStatus string

const (
	WeightedPriceLadderBaselineStatusDraft     WeightedPriceLadderBaselineStatus = "draft"
	WeightedPriceLadderBaselineStatusPending   WeightedPriceLadderBaselineStatus = "pending"
	WeightedPriceLadderBaselineStatusActive    WeightedPriceLadderBaselineStatus = "active"
	WeightedPriceLadderBaselineStatusSuspended WeightedPriceLadderBaselineStatus = "suspended"
	WeightedPriceLadderBaselineStatusClosed    WeightedPriceLadderBaselineStatus = "closed"
)

// WeightedPriceLadderBaseline is the record of a weighted price ladder baseline and its current status.
type WeightedPriceLadderBaseline struct {
	Code       string
	Name       string
	Cost       float64
	GraceDays  int
	WindowDays int
	Status     WeightedPriceLadderBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPriceLadderBaseline) IsTerminal() bool {
	switch w.Status {
	case WeightedPriceLadderBaselineStatusClosed:
		return true
	}
	return false
}

func (w *WeightedPriceLadderBaseline) CanMoveTo(next WeightedPriceLadderBaselineStatus) bool {
	switch w.Status {
	case WeightedPriceLadderBaselineStatusDraft:
		switch next {
		case WeightedPriceLadderBaselineStatusSuspended, WeightedPriceLadderBaselineStatusClosed:
			return true
		}
		return false
	case WeightedPriceLadderBaselineStatusPending:
		return next == WeightedPriceLadderBaselineStatusSuspended
	case WeightedPriceLadderBaselineStatusActive:
		return next == WeightedPriceLadderBaselineStatusSuspended || next == WeightedPriceLadderBaselineStatusClosed
	case WeightedPriceLadderBaselineStatusSuspended:
		return next == WeightedPriceLadderBaselineStatusClosed
	}
	return false
}

func (w *WeightedPriceLadderBaseline) MoveTo(next WeightedPriceLadderBaselineStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted price ladder baseline %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedPriceLadderBaseline) Label() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Name)
}

func (w *WeightedPriceLadderBaseline) EffectiveVolume() float64 {
	return math.Round((w.Cost-float64(w.GraceDays))*100) / 100
}

func (w *WeightedPriceLadderBaseline) Copy() *WeightedPriceLadderBaseline {
	return &WeightedPriceLadderBaseline{
		Code:       w.Code,
		Name:       w.Name,
		Cost:       w.Cost,
		GraceDays:  w.GraceDays,
		WindowDays: w.WindowDays,
		Status:     w.Status,
	}
}

func (w *WeightedPriceLadderBaseline) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedPriceLadderBaseline starts a weighted price ladder baseline in status draft.
func NewWeightedPriceLadderBaseline(code string, name string) *WeightedPriceLadderBaseline {
	return &WeightedPriceLadderBaseline{
		Code:       code,
		Name:       name,
		Cost:       0.0,
		GraceDays:  0,
		WindowDays: 0,
		Status:     WeightedPriceLadderBaselineStatusDraft,
	}
}

// WeightedPriceLadderBaselineRule is a rule a weighted price ladder baseline must pass. Check returns its
// problems, or none.
type WeightedPriceLadderBaselineRule interface {
	Check(item *WeightedPriceLadderBaseline) []string
}

type WeightedPriceLadderBaselineRequiredNameRule struct {
	Message string
}

var _ WeightedPriceLadderBaselineRule = (*WeightedPriceLadderBaselineRequiredNameRule)(nil)

func (w *WeightedPriceLadderBaselineRequiredNameRule) Check(item *WeightedPriceLadderBaseline) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedPriceLadderBaselineCodePrefixRule struct {
	Prefix string
}

var _ WeightedPriceLadderBaselineRule = (*WeightedPriceLadderBaselineCodePrefixRule)(nil)

func (w *WeightedPriceLadderBaselineCodePrefixRule) Check(item *WeightedPriceLadderBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedPriceLadderBaselineWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedPriceLadderBaselineRule = (*WeightedPriceLadderBaselineWindowDaysRangeRule)(nil)

func (w *WeightedPriceLadderBaselineWindowDaysRangeRule) Check(item *WeightedPriceLadderBaseline) []string {
	value := item.WindowDays
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedPriceLadderBaselineGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedPriceLadderBaselineRule = (*WeightedPriceLadderBaselineGraceDaysRangeRule)(nil)

func (w *WeightedPriceLadderBaselineGraceDaysRangeRule) Check(item *WeightedPriceLadderBaseline) []string {
	value := item.GraceDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedPriceLadderBaselineCostRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPriceLadderBaselineRule = (*WeightedPriceLadderBaselineCostRangeRule)(nil)

func (w *WeightedPriceLadderBaselineCostRangeRule) Check(item *WeightedPriceLadderBaseline) []string {
	value := item.Cost
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedPriceLadderBaselineValidator runs every rule of a weighted price ladder baseline.
type WeightedPriceLadderBaselineValidator struct {
	Rules []WeightedPriceLadderBaselineRule
}

func (w *WeightedPriceLadderBaselineValidator) Validate(item *WeightedPriceLadderBaseline) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedPriceLadderBaselineValidator) RequireValid(item *WeightedPriceLadderBaseline) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPriceLadderBaselineValidator) ValidateAll(items []*WeightedPriceLadderBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPriceLadderBaselineValidator() *WeightedPriceLadderBaselineValidator {
	return &WeightedPriceLadderBaselineValidator{
		Rules: []WeightedPriceLadderBaselineRule{
			&WeightedPriceLadderBaselineRequiredNameRule{
				Message: "weighted price ladder baseline needs this field",
			},
			&WeightedPriceLadderBaselineCodePrefixRule{Prefix: "X"},
			&WeightedPriceLadderBaselineWindowDaysRangeRule{Min: 16, Max: 3600},
			&WeightedPriceLadderBaselineGraceDaysRangeRule{Min: 32, Max: 120},
			&WeightedPriceLadderBaselineCostRangeRule{Min: 6.3, Max: 1985.0},
		},
	}
}

// WeightedPriceLadderBaselineStore keeps weighted price ladder baselines by code.
type WeightedPriceLadderBaselineStore interface {
	Find(code string) (*WeightedPriceLadderBaseline, bool)
	Save(item *WeightedPriceLadderBaseline)
	Remove(code string) bool
	List() []*WeightedPriceLadderBaseline
}

// MemoryWeightedPriceLadderBaselineStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPriceLadderBaselineStore struct {
	Items map[string]*WeightedPriceLadderBaseline
	Order []string
}

var _ WeightedPriceLadderBaselineStore = (*MemoryWeightedPriceLadderBaselineStore)(nil)

func (m *MemoryWeightedPriceLadderBaselineStore) Find(code string) (*WeightedPriceLadderBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPriceLadderBaselineStore) Save(item *WeightedPriceLadderBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPriceLadderBaselineStore) Remove(code string) bool {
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

func (m *MemoryWeightedPriceLadderBaselineStore) List() []*WeightedPriceLadderBaseline {
	out := []*WeightedPriceLadderBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPriceLadderBaselineStore() WeightedPriceLadderBaselineStore {
	return &MemoryWeightedPriceLadderBaselineStore{
		Items: map[string]*WeightedPriceLadderBaseline{},
		Order: []string{},
	}
}

// CachedWeightedPriceLadderBaselineStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPriceLadderBaselineStore struct {
	Inner  WeightedPriceLadderBaselineStore
	Cache  *cache.TTLCache[*WeightedPriceLadderBaseline]
	Hits   int
	Misses int
}

var _ WeightedPriceLadderBaselineStore = (*CachedWeightedPriceLadderBaselineStore)(nil)

func (c *CachedWeightedPriceLadderBaselineStore) Find(code string) (*WeightedPriceLadderBaseline, bool) {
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

func (c *CachedWeightedPriceLadderBaselineStore) Save(item *WeightedPriceLadderBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPriceLadderBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPriceLadderBaselineStore) List() []*WeightedPriceLadderBaseline {
	return c.Inner.List()
}

func NewCachedWeightedPriceLadderBaselineStore(inner WeightedPriceLadderBaselineStore, ttl int, clockValue clock.Clock) WeightedPriceLadderBaselineStore {
	return &CachedWeightedPriceLadderBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPriceLadderBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPriceLadderBaselineQuery selects weighted price ladder baselines. Empty fields match all.
type WeightedPriceLadderBaselineQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (w *WeightedPriceLadderBaselineQuery) Matches(item *WeightedPriceLadderBaseline) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.WindowDays < w.MinWindowDays {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPriceLadderBaselineQuery) Apply(items []*WeightedPriceLadderBaseline) []*WeightedPriceLadderBaseline {
	matched := collections.Filter(items, func(candidate *WeightedPriceLadderBaseline) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPriceLadderBaselines(store WeightedPriceLadderBaselineStore, query *WeightedPriceLadderBaselineQuery) []*WeightedPriceLadderBaseline {
	return query.Apply(store.List())
}

// WeightedPriceLadderBaselineCoordinator moves weighted price ladder baselines through their life cycle and
// keeps a journal of what it did.
type WeightedPriceLadderBaselineCoordinator struct {
	Store     WeightedPriceLadderBaselineStore
	Validator *WeightedPriceLadderBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedPriceLadderBaselineCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedPriceLadderBaselineCoordinator) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted price ladder baseline %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedPriceLadderBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WeightedPriceLadderBaselineCoordinator) Complete(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted price ladder baseline %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedPriceLadderBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WeightedPriceLadderBaselineCoordinator) Audit(cutoff int) int {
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

func NewWeightedPriceLadderBaselineCoordinator(store WeightedPriceLadderBaselineStore, clockValue clock.Clock) *WeightedPriceLadderBaselineCoordinator {
	return &WeightedPriceLadderBaselineCoordinator{
		Store:     store,
		Validator: DefaultWeightedPriceLadderBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeWeightedPriceLadderBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WeightedPriceLadderBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
