package digest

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

// RangeReviewProfileStatus where a range review profile is in its life cycle.
type RangeReviewProfileStatus string

const (
	RangeReviewProfileStatusIdle     RangeReviewProfileStatus = "idle"
	RangeReviewProfileStatusWarming  RangeReviewProfileStatus = "warming"
	RangeReviewProfileStatusReady    RangeReviewProfileStatus = "ready"
	RangeReviewProfileStatusDraining RangeReviewProfileStatus = "draining"
	RangeReviewProfileStatusStopped  RangeReviewProfileStatus = "stopped"
)

// RangeReviewProfile is one range review profile, with what the planners need to act on it.
type RangeReviewProfile struct {
	Code            string
	Title           string
	Aisle           string
	DurationMinutes int
	MarginRate      float64
	Ceiling         float64
	Capacity        int
	Status          RangeReviewProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewProfile) IsTerminal() bool {
	switch r.Status {
	case RangeReviewProfileStatusStopped:
		return true
	}
	return false
}

func (r *RangeReviewProfile) CanMoveTo(next RangeReviewProfileStatus) bool {
	switch r.Status {
	case RangeReviewProfileStatusIdle:
		return next == RangeReviewProfileStatusWarming
	case RangeReviewProfileStatusWarming:
		switch next {
		case RangeReviewProfileStatusDraining:
			return true
		}
		return false
	case RangeReviewProfileStatusReady:
		switch next {
		case RangeReviewProfileStatusStopped:
			return true
		}
		return false
	case RangeReviewProfileStatusDraining:
		return next == RangeReviewProfileStatusStopped
	}
	return false
}

func (r *RangeReviewProfile) MoveTo(next RangeReviewProfileStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review profile %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewProfile) Label() string {
	return fmt.Sprintf("%v %v", "range review profile", r.Code)
}

func (r *RangeReviewProfile) NetValue() float64 {
	return math.Round(float64(r.Capacity)*r.Ceiling*100) / 100
}

func (r *RangeReviewProfile) Copy() *RangeReviewProfile {
	return &RangeReviewProfile{
		Code:            r.Code,
		Title:           r.Title,
		Aisle:           r.Aisle,
		DurationMinutes: r.DurationMinutes,
		MarginRate:      r.MarginRate,
		Ceiling:         r.Ceiling,
		Capacity:        r.Capacity,
		Status:          r.Status,
	}
}

func (r *RangeReviewProfile) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewProfile starts a range review profile in status idle.
func NewRangeReviewProfile(code string, title string) *RangeReviewProfile {
	return &RangeReviewProfile{
		Code:            code,
		Title:           title,
		Aisle:           "",
		DurationMinutes: 0,
		MarginRate:      0.0,
		Ceiling:         0.0,
		Capacity:        0,
		Status:          RangeReviewProfileStatusIdle,
	}
}

// RangeReviewProfileStore keeps range review profiles by code.
type RangeReviewProfileStore interface {
	Find(code string) (*RangeReviewProfile, bool)
	Save(item *RangeReviewProfile)
	Remove(code string) bool
	List() []*RangeReviewProfile
}

// MemoryRangeReviewProfileStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewProfileStore struct {
	Items map[string]*RangeReviewProfile
	Order []string
}

var _ RangeReviewProfileStore = (*MemoryRangeReviewProfileStore)(nil)

func (m *MemoryRangeReviewProfileStore) Find(code string) (*RangeReviewProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewProfileStore) Save(item *RangeReviewProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewProfileStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewProfileStore) List() []*RangeReviewProfile {
	out := []*RangeReviewProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewProfileStore() RangeReviewProfileStore {
	return &MemoryRangeReviewProfileStore{Items: map[string]*RangeReviewProfile{}, Order: []string{}}
}

// CachedRangeReviewProfileStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewProfileStore struct {
	Inner  RangeReviewProfileStore
	Cache  *cache.TTLCache[*RangeReviewProfile]
	Hits   int
	Misses int
}

var _ RangeReviewProfileStore = (*CachedRangeReviewProfileStore)(nil)

func (c *CachedRangeReviewProfileStore) Find(code string) (*RangeReviewProfile, bool) {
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

func (c *CachedRangeReviewProfileStore) Save(item *RangeReviewProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewProfileStore) List() []*RangeReviewProfile {
	return c.Inner.List()
}

func NewCachedRangeReviewProfileStore(inner RangeReviewProfileStore, ttl int, clockValue clock.Clock) RangeReviewProfileStore {
	return &CachedRangeReviewProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewProfileQuery selects range review profiles. Empty fields match all.
type RangeReviewProfileQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RangeReviewProfileQuery) Matches(item *RangeReviewProfile) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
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

func (r *RangeReviewProfileQuery) Apply(items []*RangeReviewProfile) []*RangeReviewProfile {
	matched := collections.Filter(items, func(candidate *RangeReviewProfile) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewProfiles(store RangeReviewProfileStore, query *RangeReviewProfileQuery) []*RangeReviewProfile {
	return query.Apply(store.List())
}

// RangeReviewProfileFactor is one step of the range review profile calculation.
type RangeReviewProfileFactor interface {
	Describe() string
	Adjust(item *RangeReviewProfile, value float64) float64
}

type FlaggedRangeReviewProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewProfileFactor = (*FlaggedRangeReviewProfileAdjuster)(nil)

func (f *FlaggedRangeReviewProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewProfileAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleRangeReviewProfileAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewProfileFactor = (*TitleRangeReviewProfileAdjuster)(nil)

func (trrpa *TitleRangeReviewProfileAdjuster) Describe() string {
	return "by title"
}

func (trrpa *TitleRangeReviewProfileAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	factor, ok := trrpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RangeReviewProfileMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewProfileFactor = (*RangeReviewProfileMarginRateOffsetAdjuster)(nil)

func (r *RangeReviewProfileMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", r.Weight)
}

func (r *RangeReviewProfileMarginRateOffsetAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	return value + item.MarginRate*r.Weight
}

type MinimumRangeReviewProfileAdjuster struct {
	Minimum float64
}

var _ RangeReviewProfileFactor = (*MinimumRangeReviewProfileAdjuster)(nil)

func (m *MinimumRangeReviewProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewProfileAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRangeReviewProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewProfileFactor = (*TieredRangeReviewProfileAdjuster)(nil)

func (trrpa *TieredRangeReviewProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrpa.Bounds))
}

func (trrpa *TieredRangeReviewProfileAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	for index := range len(trrpa.Bounds) {
		if value <= trrpa.Bounds[index] && index < len(trrpa.Rates) {
			return value * trrpa.Rates[index]
		}
	}
	return value
}

type CapRangeReviewProfileAdjuster struct {
	Cap float64
}

var _ RangeReviewProfileFactor = (*CapRangeReviewProfileAdjuster)(nil)

func (c *CapRangeReviewProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewProfileAdjuster) Adjust(item *RangeReviewProfile, value float64) float64 {
	return min(value, c.Cap)
}

// RangeReviewProfileEngine runs the range review profile steps in order and keeps a trace of each.
type RangeReviewProfileEngine struct {
	Steps   []RangeReviewProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewProfileEngine) Price(item *RangeReviewProfile) float64 {
	current := item.NetValue()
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

func (r *RangeReviewProfileEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewProfileEngine) EvaluateAll(items []*RangeReviewProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewProfileEngine(flagsValue *flags.Registry) *RangeReviewProfileEngine {
	return &RangeReviewProfileEngine{
		Steps: []RangeReviewProfileFactor{
			&FlaggedRangeReviewProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-profile-tiered",
				Percent: -7.1,
			},
			&TitleRangeReviewProfileAdjuster{
				Factors: map[string]float64{"retail": 0.8, "east": 0.91, "south": 1.33},
			},
			&RangeReviewProfileMarginRateOffsetAdjuster{Weight: 1.42},
			&MinimumRangeReviewProfileAdjuster{Minimum: 47.8},
			&TieredRangeReviewProfileAdjuster{
				Bounds: []float64{75.0, 5069.0, 7055.0, 7193.0},
				Rates:  []float64{0.86, 0.86, 0.82, 1.19},
			},
			&CapRangeReviewProfileAdjuster{Cap: 14028.0},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 90645.5,
	}
}

// ProbeRangeReviewProfile runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewProfile() int {
	policy := retry.DefaultPolicy("range-review-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RangeReviewProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RangeReviewProfileBudgetFit counts how many amounts fit in a budget of 20020.0, in order.
func RangeReviewProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20020.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
