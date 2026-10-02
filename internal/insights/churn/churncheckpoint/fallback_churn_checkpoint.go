// Package churncheckpoint holds the fallback churn checkpoint records of insights's churn work, and the
// rules, stores, and calculations around them.
package churncheckpoint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackChurnCheckpointStatus where a fallback churn checkpoint is in its life cycle.
type FallbackChurnCheckpointStatus string

const (
	FallbackChurnCheckpointStatusDraft     FallbackChurnCheckpointStatus = "draft"
	FallbackChurnCheckpointStatusPending   FallbackChurnCheckpointStatus = "pending"
	FallbackChurnCheckpointStatusActive    FallbackChurnCheckpointStatus = "active"
	FallbackChurnCheckpointStatusSuspended FallbackChurnCheckpointStatus = "suspended"
	FallbackChurnCheckpointStatusClosed    FallbackChurnCheckpointStatus = "closed"
)

// FallbackChurnCheckpoint is a fallback churn checkpoint as the churn team keeps it.
type FallbackChurnCheckpoint struct {
	Code         string
	Label        string
	Ceiling      float64
	LeadTimeDays int
	DiscountRate float64
	Rate         float64
	Threshold    float64
	PackSize     int
	ListPrice    float64
	Status       FallbackChurnCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackChurnCheckpoint) IsTerminal() bool {
	switch f.Status {
	case FallbackChurnCheckpointStatusClosed:
		return true
	}
	return false
}

func (f *FallbackChurnCheckpoint) CanMoveTo(next FallbackChurnCheckpointStatus) bool {
	switch f.Status {
	case FallbackChurnCheckpointStatusDraft:
		return next == FallbackChurnCheckpointStatusActive || next == FallbackChurnCheckpointStatusSuspended
	case FallbackChurnCheckpointStatusPending:
		switch next {
		case FallbackChurnCheckpointStatusActive, FallbackChurnCheckpointStatusSuspended:
			return true
		}
		return false
	case FallbackChurnCheckpointStatusActive:
		switch next {
		case FallbackChurnCheckpointStatusSuspended:
			return true
		}
		return false
	case FallbackChurnCheckpointStatusSuspended:
		return next == FallbackChurnCheckpointStatusClosed
	}
	return false
}

func (f *FallbackChurnCheckpoint) MoveTo(next FallbackChurnCheckpointStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback churn checkpoint %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackChurnCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FallbackChurnCheckpoint) WeightedLoad() float64 {
	return math.Round(f.Ceiling*f.ListPrice*100) / 100
}

func (f *FallbackChurnCheckpoint) Copy() *FallbackChurnCheckpoint {
	return &FallbackChurnCheckpoint{
		Code:         f.Code,
		Label:        f.Label,
		Ceiling:      f.Ceiling,
		LeadTimeDays: f.LeadTimeDays,
		DiscountRate: f.DiscountRate,
		Rate:         f.Rate,
		Threshold:    f.Threshold,
		PackSize:     f.PackSize,
		ListPrice:    f.ListPrice,
		Status:       f.Status,
	}
}

func (f *FallbackChurnCheckpoint) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackChurnCheckpoint starts a fallback churn checkpoint in status draft.
func NewFallbackChurnCheckpoint(code string, label string) *FallbackChurnCheckpoint {
	return &FallbackChurnCheckpoint{
		Code:         code,
		Label:        label,
		Ceiling:      0.0,
		LeadTimeDays: 0,
		DiscountRate: 0.0,
		Rate:         0.0,
		Threshold:    0.0,
		PackSize:     0,
		ListPrice:    0.0,
		Status:       FallbackChurnCheckpointStatusDraft,
	}
}

// FallbackChurnCheckpointStore keeps fallback churn checkpoints by code.
type FallbackChurnCheckpointStore interface {
	Find(code string) (*FallbackChurnCheckpoint, bool)
	Save(item *FallbackChurnCheckpoint)
	Remove(code string) bool
	List() []*FallbackChurnCheckpoint
}

// MemoryFallbackChurnCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryFallbackChurnCheckpointStore struct {
	Items map[string]*FallbackChurnCheckpoint
	Order []string
}

var _ FallbackChurnCheckpointStore = (*MemoryFallbackChurnCheckpointStore)(nil)

func (m *MemoryFallbackChurnCheckpointStore) Find(code string) (*FallbackChurnCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackChurnCheckpointStore) Save(item *FallbackChurnCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackChurnCheckpointStore) Remove(code string) bool {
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

func (m *MemoryFallbackChurnCheckpointStore) List() []*FallbackChurnCheckpoint {
	out := []*FallbackChurnCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackChurnCheckpointStore() FallbackChurnCheckpointStore {
	return &MemoryFallbackChurnCheckpointStore{Items: map[string]*FallbackChurnCheckpoint{}, Order: []string{}}
}

// CachedFallbackChurnCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedFallbackChurnCheckpointStore struct {
	Inner  FallbackChurnCheckpointStore
	Cache  *cache.TTLCache[*FallbackChurnCheckpoint]
	Hits   int
	Misses int
}

var _ FallbackChurnCheckpointStore = (*CachedFallbackChurnCheckpointStore)(nil)

func (c *CachedFallbackChurnCheckpointStore) Find(code string) (*FallbackChurnCheckpoint, bool) {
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

func (c *CachedFallbackChurnCheckpointStore) Save(item *FallbackChurnCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackChurnCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackChurnCheckpointStore) List() []*FallbackChurnCheckpoint {
	return c.Inner.List()
}

func NewCachedFallbackChurnCheckpointStore(inner FallbackChurnCheckpointStore, ttl int, clockValue clock.Clock) FallbackChurnCheckpointStore {
	return &CachedFallbackChurnCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackChurnCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackChurnCheckpointQuery selects fallback churn checkpoints. Empty fields match all.
type FallbackChurnCheckpointQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (f *FallbackChurnCheckpointQuery) Matches(item *FallbackChurnCheckpoint) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Ceiling < f.MinCeiling {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackChurnCheckpointQuery) Apply(items []*FallbackChurnCheckpoint) []*FallbackChurnCheckpoint {
	matched := collections.Filter(items, func(candidate *FallbackChurnCheckpoint) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackChurnCheckpoints(store FallbackChurnCheckpointStore, query *FallbackChurnCheckpointQuery) []*FallbackChurnCheckpoint {
	return query.Apply(store.List())
}

// FallbackChurnCheckpointFactor is one step of the fallback churn checkpoint calculation.
type FallbackChurnCheckpointFactor interface {
	Describe() string
	Adjust(item *FallbackChurnCheckpoint, value float64) float64
}

type TieredFallbackChurnCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackChurnCheckpointFactor = (*TieredFallbackChurnCheckpointAdjuster)(nil)

func (tfcca *TieredFallbackChurnCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfcca.Bounds))
}

func (tfcca *TieredFallbackChurnCheckpointAdjuster) Adjust(item *FallbackChurnCheckpoint, value float64) float64 {
	for index := range len(tfcca.Bounds) {
		if value <= tfcca.Bounds[index] && index < len(tfcca.Rates) {
			return value * tfcca.Rates[index]
		}
	}
	return value
}

type PercentFallbackChurnCheckpointAdjuster struct {
	Percent float64
}

var _ FallbackChurnCheckpointFactor = (*PercentFallbackChurnCheckpointAdjuster)(nil)

func (p *PercentFallbackChurnCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackChurnCheckpointAdjuster) Adjust(item *FallbackChurnCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingFallbackChurnCheckpointAdjuster struct {
	Step float64
}

var _ FallbackChurnCheckpointFactor = (*RoundingFallbackChurnCheckpointAdjuster)(nil)

func (r *RoundingFallbackChurnCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackChurnCheckpointAdjuster) Adjust(item *FallbackChurnCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelFallbackChurnCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ FallbackChurnCheckpointFactor = (*LabelFallbackChurnCheckpointAdjuster)(nil)

func (l *LabelFallbackChurnCheckpointAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFallbackChurnCheckpointAdjuster) Adjust(item *FallbackChurnCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FallbackChurnCheckpointEngine runs the fallback churn checkpoint steps in order and keeps a trace of each.
type FallbackChurnCheckpointEngine struct {
	Steps   []FallbackChurnCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackChurnCheckpointEngine) Price(item *FallbackChurnCheckpoint) float64 {
	current := item.WeightedLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackChurnCheckpointEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackChurnCheckpointEngine) EvaluateAll(items []*FallbackChurnCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackChurnCheckpointEngine() *FallbackChurnCheckpointEngine {
	return &FallbackChurnCheckpointEngine{
		Steps: []FallbackChurnCheckpointFactor{
			&TieredFallbackChurnCheckpointAdjuster{
				Bounds: []float64{8481.0, 8569.0},
				Rates:  []float64{1.17, 0.84},
			},
			&PercentFallbackChurnCheckpointAdjuster{Percent: -20.1},
			&RoundingFallbackChurnCheckpointAdjuster{Step: 0.5},
			&LabelFallbackChurnCheckpointAdjuster{Factors: map[string]float64{"west": 0.82, "online": 1.21}},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 6240.9,
	}
}

// FallbackChurnCheckpointView how screens and exports show a fallback churn checkpoint.
type FallbackChurnCheckpointView struct {
	Code             string
	Label            string
	CeilingText      string
	LeadTimeDaysText string
	DiscountRate     string
	Rate             string
	Threshold        string
	PackSize         string
	ListPriceText    string
	StatusLabel      string
}

func ToFallbackChurnCheckpointView(item *FallbackChurnCheckpoint) *FallbackChurnCheckpointView {
	return &FallbackChurnCheckpointView{
		Code:             item.Code,
		Label:            item.Label,
		CeilingText:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Rate:             strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		PackSize:         strconv.Itoa(item.PackSize),
		ListPriceText:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackChurnCheckpointViews(items []*FallbackChurnCheckpoint) []*FallbackChurnCheckpointView {
	views := []*FallbackChurnCheckpointView{}
	for _, item := range items {
		views = append(views, ToFallbackChurnCheckpointView(item))
	}
	return views
}

func SumFallbackChurnCheckpointView(view *FallbackChurnCheckpointView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedCeiling + float64(parsedLeadTimeDays) + parsedDiscountRate, nil
}

// ProbeFallbackChurnCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeFallbackChurnCheckpoint() int {
	policy := retry.DefaultPolicy("fallback-churn-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackChurnCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
