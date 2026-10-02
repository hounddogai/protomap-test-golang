package policy

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedUpliftSummaryStatus where a weighted uplift summary is in its life cycle.
type WeightedUpliftSummaryStatus string

const (
	WeightedUpliftSummaryStatusDraft     WeightedUpliftSummaryStatus = "draft"
	WeightedUpliftSummaryStatusPending   WeightedUpliftSummaryStatus = "pending"
	WeightedUpliftSummaryStatusActive    WeightedUpliftSummaryStatus = "active"
	WeightedUpliftSummaryStatusSuspended WeightedUpliftSummaryStatus = "suspended"
	WeightedUpliftSummaryStatusClosed    WeightedUpliftSummaryStatus = "closed"
)

// WeightedUpliftSummary is the record of a weighted uplift summary and its current status.
type WeightedUpliftSummary struct {
	Code      string
	Name      string
	Approved  bool
	Minimum   float64
	ShelfCode string
	VendorID  string
	Status    WeightedUpliftSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedUpliftSummary) IsTerminal() bool {
	switch w.Status {
	case WeightedUpliftSummaryStatusClosed:
		return true
	}
	return false
}

func (w *WeightedUpliftSummary) CanMoveTo(next WeightedUpliftSummaryStatus) bool {
	switch w.Status {
	case WeightedUpliftSummaryStatusDraft:
		return next == WeightedUpliftSummaryStatusClosed
	case WeightedUpliftSummaryStatusPending:
		switch next {
		case WeightedUpliftSummaryStatusActive, WeightedUpliftSummaryStatusSuspended:
			return true
		}
		return false
	case WeightedUpliftSummaryStatusActive:
		switch next {
		case WeightedUpliftSummaryStatusSuspended:
			return true
		}
		return false
	case WeightedUpliftSummaryStatusSuspended:
		switch next {
		case WeightedUpliftSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedUpliftSummary) MoveTo(next WeightedUpliftSummaryStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted uplift summary %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedUpliftSummary) Label() string {
	return fmt.Sprintf("%v %v", "weighted uplift summary", w.Code)
}

func (w *WeightedUpliftSummary) MeasuredValue() float64 {
	return w.Minimum
}

func (w *WeightedUpliftSummary) Copy() *WeightedUpliftSummary {
	return &WeightedUpliftSummary{
		Code:      w.Code,
		Name:      w.Name,
		Approved:  w.Approved,
		Minimum:   w.Minimum,
		ShelfCode: w.ShelfCode,
		VendorID:  w.VendorID,
		Status:    w.Status,
	}
}

func (w *WeightedUpliftSummary) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedUpliftSummary starts a weighted uplift summary in status draft.
func NewWeightedUpliftSummary(code string, name string) *WeightedUpliftSummary {
	return &WeightedUpliftSummary{
		Code:      code,
		Name:      name,
		Approved:  false,
		Minimum:   0.0,
		ShelfCode: "",
		VendorID:  "",
		Status:    WeightedUpliftSummaryStatusDraft,
	}
}

// WeightedUpliftSummaryRule is a rule a weighted uplift summary must pass. Check returns its problems, or
// none.
type WeightedUpliftSummaryRule interface {
	Check(item *WeightedUpliftSummary) []string
}

type WeightedUpliftSummaryRequiredCodeRule struct {
	Message string
}

var _ WeightedUpliftSummaryRule = (*WeightedUpliftSummaryRequiredCodeRule)(nil)

func (w *WeightedUpliftSummaryRequiredCodeRule) Check(item *WeightedUpliftSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedUpliftSummaryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedUpliftSummaryRule = (*WeightedUpliftSummaryMinimumRangeRule)(nil)

func (w *WeightedUpliftSummaryMinimumRangeRule) Check(item *WeightedUpliftSummary) []string {
	value := item.Minimum
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedUpliftSummaryAllowedVendorIDRule struct {
	Allowed []string
}

var _ WeightedUpliftSummaryRule = (*WeightedUpliftSummaryAllowedVendorIDRule)(nil)

func (w *WeightedUpliftSummaryAllowedVendorIDRule) Check(item *WeightedUpliftSummary) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is out of range", item.VendorID)}
	}
	return []string{}
}

type WeightedUpliftSummaryRequiredShelfCodeRule struct {
	Message string
}

var _ WeightedUpliftSummaryRule = (*WeightedUpliftSummaryRequiredShelfCodeRule)(nil)

func (w *WeightedUpliftSummaryRequiredShelfCodeRule) Check(item *WeightedUpliftSummary) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedUpliftSummaryValidator runs every rule of a weighted uplift summary.
type WeightedUpliftSummaryValidator struct {
	Rules []WeightedUpliftSummaryRule
}

func (w *WeightedUpliftSummaryValidator) Validate(item *WeightedUpliftSummary) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedUpliftSummaryValidator) RequireValid(item *WeightedUpliftSummary) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedUpliftSummaryValidator) ValidateAll(items []*WeightedUpliftSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedUpliftSummaryValidator() *WeightedUpliftSummaryValidator {
	return &WeightedUpliftSummaryValidator{
		Rules: []WeightedUpliftSummaryRule{
			&WeightedUpliftSummaryRequiredCodeRule{Message: "weighted uplift summary needs this field"},
			&WeightedUpliftSummaryMinimumRangeRule{Min: 7.5, Max: 1244.9},
			&WeightedUpliftSummaryAllowedVendorIDRule{Allowed: []string{}},
			&WeightedUpliftSummaryRequiredShelfCodeRule{Message: "weighted uplift summary needs a value"},
		},
	}
}

// WeightedUpliftSummaryStore keeps weighted uplift summaries by code.
type WeightedUpliftSummaryStore interface {
	Find(code string) (*WeightedUpliftSummary, bool)
	Save(item *WeightedUpliftSummary)
	Remove(code string) bool
	List() []*WeightedUpliftSummary
}

// MemoryWeightedUpliftSummaryStore keeps records in memory, in the order they were first saved.
type MemoryWeightedUpliftSummaryStore struct {
	Items map[string]*WeightedUpliftSummary
	Order []string
}

var _ WeightedUpliftSummaryStore = (*MemoryWeightedUpliftSummaryStore)(nil)

func (m *MemoryWeightedUpliftSummaryStore) Find(code string) (*WeightedUpliftSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedUpliftSummaryStore) Save(item *WeightedUpliftSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedUpliftSummaryStore) Remove(code string) bool {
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

func (m *MemoryWeightedUpliftSummaryStore) List() []*WeightedUpliftSummary {
	out := []*WeightedUpliftSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedUpliftSummaryStore() WeightedUpliftSummaryStore {
	return &MemoryWeightedUpliftSummaryStore{Items: map[string]*WeightedUpliftSummary{}, Order: []string{}}
}

// CachedWeightedUpliftSummaryStore serves reads from a short-lived cache in front of another store.
type CachedWeightedUpliftSummaryStore struct {
	Inner  WeightedUpliftSummaryStore
	Cache  *cache.TTLCache[*WeightedUpliftSummary]
	Hits   int
	Misses int
}

var _ WeightedUpliftSummaryStore = (*CachedWeightedUpliftSummaryStore)(nil)

func (c *CachedWeightedUpliftSummaryStore) Find(code string) (*WeightedUpliftSummary, bool) {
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

func (c *CachedWeightedUpliftSummaryStore) Save(item *WeightedUpliftSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedUpliftSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedUpliftSummaryStore) List() []*WeightedUpliftSummary {
	return c.Inner.List()
}

func NewCachedWeightedUpliftSummaryStore(inner WeightedUpliftSummaryStore, ttl int, clockValue clock.Clock) WeightedUpliftSummaryStore {
	return &CachedWeightedUpliftSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedUpliftSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedUpliftSummaryQuery selects weighted uplift summaries. Empty fields match all.
type WeightedUpliftSummaryQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (w *WeightedUpliftSummaryQuery) Matches(item *WeightedUpliftSummary) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.Minimum < w.MinMinimum {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedUpliftSummaryQuery) Apply(items []*WeightedUpliftSummary) []*WeightedUpliftSummary {
	matched := collections.Filter(items, func(candidate *WeightedUpliftSummary) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedUpliftSummaries(store WeightedUpliftSummaryStore, query *WeightedUpliftSummaryQuery) []*WeightedUpliftSummary {
	return query.Apply(store.List())
}

// WeightedUpliftSummaryStep is one step of the weighted uplift summary calculation.
type WeightedUpliftSummaryStep interface {
	Describe() string
	Adjust(item *WeightedUpliftSummary, value float64) float64
}

type NameWeightedUpliftSummaryAdjuster struct {
	Factors map[string]float64
}

var _ WeightedUpliftSummaryStep = (*NameWeightedUpliftSummaryAdjuster)(nil)

func (n *NameWeightedUpliftSummaryAdjuster) Describe() string {
	return "by name"
}

func (n *NameWeightedUpliftSummaryAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWeightedUpliftSummaryAdjuster struct {
	Percent float64
}

var _ WeightedUpliftSummaryStep = (*PercentWeightedUpliftSummaryAdjuster)(nil)

func (p *PercentWeightedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedUpliftSummaryAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredWeightedUpliftSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedUpliftSummaryStep = (*TieredWeightedUpliftSummaryAdjuster)(nil)

func (twusa *TieredWeightedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twusa.Bounds))
}

func (twusa *TieredWeightedUpliftSummaryAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	for index := range len(twusa.Bounds) {
		if value <= twusa.Bounds[index] && index < len(twusa.Rates) {
			return value * twusa.Rates[index]
		}
	}
	return value
}

type WeightedUpliftSummaryMinimumOffsetAdjuster struct {
	Weight float64
}

var _ WeightedUpliftSummaryStep = (*WeightedUpliftSummaryMinimumOffsetAdjuster)(nil)

func (w *WeightedUpliftSummaryMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", w.Weight)
}

func (w *WeightedUpliftSummaryMinimumOffsetAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	return value + item.Minimum*w.Weight
}

type MinimumWeightedUpliftSummaryAdjuster struct {
	Minimum float64
}

var _ WeightedUpliftSummaryStep = (*MinimumWeightedUpliftSummaryAdjuster)(nil)

func (m *MinimumWeightedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedUpliftSummaryAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingWeightedUpliftSummaryAdjuster struct {
	Step float64
}

var _ WeightedUpliftSummaryStep = (*RoundingWeightedUpliftSummaryAdjuster)(nil)

func (r *RoundingWeightedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedUpliftSummaryAdjuster) Adjust(item *WeightedUpliftSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedUpliftSummaryEngine runs the weighted uplift summary steps in order and keeps a trace of each.
type WeightedUpliftSummaryEngine struct {
	Steps   []WeightedUpliftSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedUpliftSummaryEngine) Compute(item *WeightedUpliftSummary) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedUpliftSummaryEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedUpliftSummaryEngine) EvaluateAll(items []*WeightedUpliftSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedUpliftSummaryEngine() *WeightedUpliftSummaryEngine {
	return &WeightedUpliftSummaryEngine{
		Steps: []WeightedUpliftSummaryStep{
			&NameWeightedUpliftSummaryAdjuster{Factors: map[string]float64{"north": 0.73, "online": 0.9}},
			&PercentWeightedUpliftSummaryAdjuster{Percent: -22.4},
			&TieredWeightedUpliftSummaryAdjuster{
				Bounds: []float64{6372.0, 6561.0, 8652.0},
				Rates:  []float64{1.1, 1.13, 1.15},
			},
			&WeightedUpliftSummaryMinimumOffsetAdjuster{Weight: 1.88},
			&MinimumWeightedUpliftSummaryAdjuster{Minimum: 16.3},
			&RoundingWeightedUpliftSummaryAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 64748.5,
	}
}

// WeightedUpliftSummaryCoordinator moves weighted uplift summaries through their life cycle and keeps a
// journal of what it did.
type WeightedUpliftSummaryCoordinator struct {
	Store     WeightedUpliftSummaryStore
	Validator *WeightedUpliftSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedUpliftSummaryEngine
}

func (w *WeightedUpliftSummaryCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedUpliftSummaryCoordinator) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted uplift summary %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedUpliftSummaryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WeightedUpliftSummaryCoordinator) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted uplift summary %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedUpliftSummaryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WeightedUpliftSummaryCoordinator) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted uplift summary %v not found", code)
	}
	result := w.Engine.Compute(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedUpliftSummaryCoordinator) Audit(cutoff int) int {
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

func NewWeightedUpliftSummaryCoordinator(store WeightedUpliftSummaryStore, clockValue clock.Clock) *WeightedUpliftSummaryCoordinator {
	return &WeightedUpliftSummaryCoordinator{
		Store:     store,
		Validator: DefaultWeightedUpliftSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedUpliftSummaryEngine(),
	}
}

// ProbeWeightedUpliftSummary runs the default retry policy against a probe that succeeds late.
func ProbeWeightedUpliftSummary() int {
	policyValue := retry.DefaultPolicy("weighted-uplift-summary")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedUpliftSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
