// Package baseline holds the reconciliation baseline records of ledgerops's reconciliation work, and the
// rules, stores, and calculations around them.
package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationBaselineStatus where a reconciliation baseline is in its life cycle.
type ReconciliationBaselineStatus string

const (
	ReconciliationBaselineStatusProposed  ReconciliationBaselineStatus = "proposed"
	ReconciliationBaselineStatusApproved  ReconciliationBaselineStatus = "approved"
	ReconciliationBaselineStatusRejected  ReconciliationBaselineStatus = "rejected"
	ReconciliationBaselineStatusWithdrawn ReconciliationBaselineStatus = "withdrawn"
)

// ReconciliationBaseline is the record of a reconciliation baseline and its current status.
type ReconciliationBaseline struct {
	Code       string
	Label      string
	Notes      string
	Channel    string
	MarginRate float64
	Status     ReconciliationBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationBaseline) IsTerminal() bool {
	switch r.Status {
	case ReconciliationBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationBaseline) CanMoveTo(next ReconciliationBaselineStatus) bool {
	switch r.Status {
	case ReconciliationBaselineStatusProposed:
		return next == ReconciliationBaselineStatusWithdrawn
	case ReconciliationBaselineStatusApproved:
		return next == ReconciliationBaselineStatusRejected || next == ReconciliationBaselineStatusWithdrawn
	case ReconciliationBaselineStatusRejected:
		return next == ReconciliationBaselineStatusWithdrawn
	}
	return false
}

func (r *ReconciliationBaseline) MoveTo(next ReconciliationBaselineStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation baseline %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *ReconciliationBaseline) MeasuredValue() float64 {
	return r.MarginRate
}

func (r *ReconciliationBaseline) Copy() *ReconciliationBaseline {
	return &ReconciliationBaseline{
		Code:       r.Code,
		Label:      r.Label,
		Notes:      r.Notes,
		Channel:    r.Channel,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *ReconciliationBaseline) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewReconciliationBaseline starts a reconciliation baseline in status proposed.
func NewReconciliationBaseline(code string, label string) *ReconciliationBaseline {
	return &ReconciliationBaseline{
		Code:       code,
		Label:      label,
		Notes:      "",
		Channel:    "",
		MarginRate: 0.0,
		Status:     ReconciliationBaselineStatusProposed,
	}
}

// ReconciliationBaselineStore keeps reconciliation baselines by code.
type ReconciliationBaselineStore interface {
	Find(code string) (*ReconciliationBaseline, bool)
	Save(item *ReconciliationBaseline)
	Remove(code string) bool
	List() []*ReconciliationBaseline
}

// MemoryReconciliationBaselineStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationBaselineStore struct {
	Items map[string]*ReconciliationBaseline
	Order []string
}

var _ ReconciliationBaselineStore = (*MemoryReconciliationBaselineStore)(nil)

func (m *MemoryReconciliationBaselineStore) Find(code string) (*ReconciliationBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationBaselineStore) Save(item *ReconciliationBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationBaselineStore) Remove(code string) bool {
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

func (m *MemoryReconciliationBaselineStore) List() []*ReconciliationBaseline {
	out := []*ReconciliationBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationBaselineStore() ReconciliationBaselineStore {
	return &MemoryReconciliationBaselineStore{Items: map[string]*ReconciliationBaseline{}, Order: []string{}}
}

// CachedReconciliationBaselineStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationBaselineStore struct {
	Inner  ReconciliationBaselineStore
	Cache  *cache.TTLCache[*ReconciliationBaseline]
	Hits   int
	Misses int
}

var _ ReconciliationBaselineStore = (*CachedReconciliationBaselineStore)(nil)

func (c *CachedReconciliationBaselineStore) Find(code string) (*ReconciliationBaseline, bool) {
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

func (c *CachedReconciliationBaselineStore) Save(item *ReconciliationBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationBaselineStore) List() []*ReconciliationBaseline {
	return c.Inner.List()
}

func NewCachedReconciliationBaselineStore(inner ReconciliationBaselineStore, ttl int, clockValue clock.Clock) ReconciliationBaselineStore {
	return &CachedReconciliationBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationBaselineQuery selects reconciliation baselines. Empty fields match all.
type ReconciliationBaselineQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *ReconciliationBaselineQuery) Matches(item *ReconciliationBaseline) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationBaselineQuery) Apply(items []*ReconciliationBaseline) []*ReconciliationBaseline {
	matched := collections.Filter(items, func(candidate *ReconciliationBaseline) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationBaselines(store ReconciliationBaselineStore, query *ReconciliationBaselineQuery) []*ReconciliationBaseline {
	return query.Apply(store.List())
}

// ReconciliationBaselineFactor is one step of the reconciliation baseline calculation.
type ReconciliationBaselineFactor interface {
	Describe() string
	Adjust(item *ReconciliationBaseline, value float64) float64
}

type FlaggedReconciliationBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationBaselineFactor = (*FlaggedReconciliationBaselineAdjuster)(nil)

func (f *FlaggedReconciliationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationBaselineAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelReconciliationBaselineAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationBaselineFactor = (*ChannelReconciliationBaselineAdjuster)(nil)

func (c *ChannelReconciliationBaselineAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelReconciliationBaselineAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumReconciliationBaselineAdjuster struct {
	Minimum float64
}

var _ ReconciliationBaselineFactor = (*MinimumReconciliationBaselineAdjuster)(nil)

func (m *MinimumReconciliationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationBaselineAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ReconciliationBaselineMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationBaselineFactor = (*ReconciliationBaselineMarginRateOffsetAdjuster)(nil)

func (r *ReconciliationBaselineMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", r.Weight)
}

func (r *ReconciliationBaselineMarginRateOffsetAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	return value + item.MarginRate*r.Weight
}

type TieredReconciliationBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationBaselineFactor = (*TieredReconciliationBaselineAdjuster)(nil)

func (trba *TieredReconciliationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trba.Bounds))
}

func (trba *TieredReconciliationBaselineAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	for index := range len(trba.Bounds) {
		if value <= trba.Bounds[index] && index < len(trba.Rates) {
			return value * trba.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationBaselineAdjuster struct {
	Step float64
}

var _ ReconciliationBaselineFactor = (*RoundingReconciliationBaselineAdjuster)(nil)

func (r *RoundingReconciliationBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationBaselineAdjuster) Adjust(item *ReconciliationBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ReconciliationBaselineEngine runs the reconciliation baseline steps in order and keeps a trace of each.
type ReconciliationBaselineEngine struct {
	Steps   []ReconciliationBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationBaselineEngine) Price(item *ReconciliationBaseline) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationBaselineEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationBaselineEngine) EvaluateAll(items []*ReconciliationBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationBaselineEngine(flagsValue *flags.Registry) *ReconciliationBaselineEngine {
	return &ReconciliationBaselineEngine{
		Steps: []ReconciliationBaselineFactor{
			&FlaggedReconciliationBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-baseline-seasonal",
				Percent: -3.9,
			},
			&ChannelReconciliationBaselineAdjuster{Factors: map[string]float64{"online": 0.71, "west": 1.29}},
			&MinimumReconciliationBaselineAdjuster{Minimum: 3.0},
			&ReconciliationBaselineMarginRateOffsetAdjuster{Weight: 1.0},
			&TieredReconciliationBaselineAdjuster{Bounds: []float64{519.0, 5409.0}, Rates: []float64{1.17, 1.0}},
			&RoundingReconciliationBaselineAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 40846.6,
	}
}

// ReconciliationBaselineView how screens and exports show a reconciliation baseline.
type ReconciliationBaselineView struct {
	Code           string
	Label          string
	NotesText      string
	Channel        string
	MarginRateText string
	StatusLabel    string
}

func ToReconciliationBaselineView(item *ReconciliationBaseline) *ReconciliationBaselineView {
	return &ReconciliationBaselineView{
		Code:           item.Code,
		Label:          item.Label,
		NotesText:      item.Notes,
		Channel:        item.Channel,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationBaselineViews(items []*ReconciliationBaseline) []*ReconciliationBaselineView {
	views := []*ReconciliationBaselineView{}
	for _, item := range items {
		views = append(views, ToReconciliationBaselineView(item))
	}
	return views
}

func SumReconciliationBaselineView(view *ReconciliationBaselineView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedMarginRate, nil
}

func ReconciliationBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyReconciliationBaseline names the band a reconciliation baseline score falls in.
func ClassifyReconciliationBaseline(score float64) string {
	if score < 13.9 {
		return "ok"
	}
	if score < 56.1 {
		return "medium"
	}
	if score < 78.3 {
		return "watch"
	}
	if score < 97.8 {
		return "critical"
	}
	return "high"
}

func ReconciliationBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeReconciliationBaseline runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationBaseline() int {
	policy := retry.DefaultPolicy("reconciliation-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
