package forecast

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleReviewStatus where a endless aisle review is in its life cycle.
type EndlessAisleReviewStatus string

const (
	EndlessAisleReviewStatusDraft     EndlessAisleReviewStatus = "draft"
	EndlessAisleReviewStatusPending   EndlessAisleReviewStatus = "pending"
	EndlessAisleReviewStatusActive    EndlessAisleReviewStatus = "active"
	EndlessAisleReviewStatusSuspended EndlessAisleReviewStatus = "suspended"
	EndlessAisleReviewStatusClosed    EndlessAisleReviewStatus = "closed"
)

// EndlessAisleReview is the record of a endless aisle review and its current status.
type EndlessAisleReview struct {
	Code         string
	Name         string
	FloorValue   float64
	Maximum      float64
	DiscountRate float64
	MarginRate   float64
	Segment      string
	Status       EndlessAisleReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleReview) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleReviewStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleReview) CanMoveTo(next EndlessAisleReviewStatus) bool {
	switch e.Status {
	case EndlessAisleReviewStatusDraft:
		return next == EndlessAisleReviewStatusSuspended || next == EndlessAisleReviewStatusClosed
	case EndlessAisleReviewStatusPending:
		return next == EndlessAisleReviewStatusActive || next == EndlessAisleReviewStatusSuspended
	case EndlessAisleReviewStatusActive:
		switch next {
		case EndlessAisleReviewStatusClosed:
			return true
		}
		return false
	case EndlessAisleReviewStatusSuspended:
		switch next {
		case EndlessAisleReviewStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleReview) MoveTo(next EndlessAisleReviewStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle review %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleReview) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle review", e.Code)
}

func (e *EndlessAisleReview) EffectiveLoad() float64 {
	return math.Round((e.DiscountRate-e.MarginRate)*100) / 100
}

func (e *EndlessAisleReview) Copy() *EndlessAisleReview {
	return &EndlessAisleReview{
		Code:         e.Code,
		Name:         e.Name,
		FloorValue:   e.FloorValue,
		Maximum:      e.Maximum,
		DiscountRate: e.DiscountRate,
		MarginRate:   e.MarginRate,
		Segment:      e.Segment,
		Status:       e.Status,
	}
}

func (e *EndlessAisleReview) GroupKey() string {
	return text.Normalize(e.Segment)
}

// NewEndlessAisleReview starts a endless aisle review in status draft.
func NewEndlessAisleReview(code string, name string) *EndlessAisleReview {
	return &EndlessAisleReview{
		Code:         code,
		Name:         name,
		FloorValue:   0.0,
		Maximum:      0.0,
		DiscountRate: 0.0,
		MarginRate:   0.0,
		Segment:      "",
		Status:       EndlessAisleReviewStatusDraft,
	}
}

// EndlessAisleReviewStore keeps endless aisle reviews by code.
type EndlessAisleReviewStore interface {
	Find(code string) (*EndlessAisleReview, bool)
	Save(item *EndlessAisleReview)
	Remove(code string) bool
	List() []*EndlessAisleReview
}

// MemoryEndlessAisleReviewStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleReviewStore struct {
	Items map[string]*EndlessAisleReview
	Order []string
}

var _ EndlessAisleReviewStore = (*MemoryEndlessAisleReviewStore)(nil)

func (m *MemoryEndlessAisleReviewStore) Find(code string) (*EndlessAisleReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleReviewStore) Save(item *EndlessAisleReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleReviewStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleReviewStore) List() []*EndlessAisleReview {
	out := []*EndlessAisleReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleReviewStore() EndlessAisleReviewStore {
	return &MemoryEndlessAisleReviewStore{Items: map[string]*EndlessAisleReview{}, Order: []string{}}
}

// CachedEndlessAisleReviewStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleReviewStore struct {
	Inner  EndlessAisleReviewStore
	Cache  *cache.TTLCache[*EndlessAisleReview]
	Hits   int
	Misses int
}

var _ EndlessAisleReviewStore = (*CachedEndlessAisleReviewStore)(nil)

func (c *CachedEndlessAisleReviewStore) Find(code string) (*EndlessAisleReview, bool) {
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

func (c *CachedEndlessAisleReviewStore) Save(item *EndlessAisleReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleReviewStore) List() []*EndlessAisleReview {
	return c.Inner.List()
}

func NewCachedEndlessAisleReviewStore(inner EndlessAisleReviewStore, ttl int, clockValue clock.Clock) EndlessAisleReviewStore {
	return &CachedEndlessAisleReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleReviewQuery selects endless aisle reviews. Empty fields match all.
type EndlessAisleReviewQuery struct {
	Segment       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (e *EndlessAisleReviewQuery) Matches(item *EndlessAisleReview) bool {
	if e.Segment != "" && text.Normalize(item.Segment) != text.Normalize(e.Segment) {
		return false
	}
	if item.MarginRate < e.MinMarginRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleReviewQuery) Apply(items []*EndlessAisleReview) []*EndlessAisleReview {
	matched := collections.Filter(items, func(candidate *EndlessAisleReview) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleReviews(store EndlessAisleReviewStore, query *EndlessAisleReviewQuery) []*EndlessAisleReview {
	return query.Apply(store.List())
}

// EndlessAisleReviewStep is one step of the endless aisle review calculation.
type EndlessAisleReviewStep interface {
	Describe() string
	Adjust(item *EndlessAisleReview, value float64) float64
}

type EndlessAisleReviewMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleReviewStep = (*EndlessAisleReviewMarginRateOffsetAdjuster)(nil)

func (e *EndlessAisleReviewMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", e.Weight)
}

func (e *EndlessAisleReviewMarginRateOffsetAdjuster) Adjust(item *EndlessAisleReview, value float64) float64 {
	return value + item.MarginRate*e.Weight
}

type FlaggedEndlessAisleReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleReviewStep = (*FlaggedEndlessAisleReviewAdjuster)(nil)

func (f *FlaggedEndlessAisleReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleReviewAdjuster) Adjust(item *EndlessAisleReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumEndlessAisleReviewAdjuster struct {
	Minimum float64
}

var _ EndlessAisleReviewStep = (*MinimumEndlessAisleReviewAdjuster)(nil)

func (m *MinimumEndlessAisleReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleReviewAdjuster) Adjust(item *EndlessAisleReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredEndlessAisleReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleReviewStep = (*TieredEndlessAisleReviewAdjuster)(nil)

func (teara *TieredEndlessAisleReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teara.Bounds))
}

func (teara *TieredEndlessAisleReviewAdjuster) Adjust(item *EndlessAisleReview, value float64) float64 {
	for index := range len(teara.Bounds) {
		if value <= teara.Bounds[index] && index < len(teara.Rates) {
			return value * teara.Rates[index]
		}
	}
	return value
}

// EndlessAisleReviewEngine runs the endless aisle review steps in order and keeps a trace of each.
type EndlessAisleReviewEngine struct {
	Steps   []EndlessAisleReviewStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleReviewEngine) Run(item *EndlessAisleReview) float64 {
	current := item.EffectiveLoad()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleReviewEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleReviewEngine) EvaluateAll(items []*EndlessAisleReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleReviewEngine(flagsValue *flags.Registry) *EndlessAisleReviewEngine {
	return &EndlessAisleReviewEngine{
		Steps: []EndlessAisleReviewStep{
			&EndlessAisleReviewMarginRateOffsetAdjuster{Weight: 0.83},
			&FlaggedEndlessAisleReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-review-tiered",
				Percent: 5.0,
			},
			&MinimumEndlessAisleReviewAdjuster{Minimum: 33.7},
			&TieredEndlessAisleReviewAdjuster{
				Bounds: []float64{4214.0, 4218.0, 9542.0, 9731.0},
				Rates:  []float64{1.08, 0.86, 1.01, 1.13},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 46566.1,
	}
}

// ProbeEndlessAisleReview runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleReview() int {
	policy := retry.DefaultPolicy("endless-aisle-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeEndlessAisleReviewCode puts a endless aisle review code in its canonical EAR- form.
func NormalizeEndlessAisleReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAR-") {
		return clean
	}
	return fmt.Sprintf("EAR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeEndlessAisleReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
