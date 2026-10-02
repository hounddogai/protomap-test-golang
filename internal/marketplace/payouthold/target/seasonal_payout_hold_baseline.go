package target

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalPayoutHoldBaselineStatus where a seasonal payout hold baseline is in its life cycle.
type SeasonalPayoutHoldBaselineStatus string

const (
	SeasonalPayoutHoldBaselineStatusRequested SeasonalPayoutHoldBaselineStatus = "requested"
	SeasonalPayoutHoldBaselineStatusGranted   SeasonalPayoutHoldBaselineStatus = "granted"
	SeasonalPayoutHoldBaselineStatusRevoked   SeasonalPayoutHoldBaselineStatus = "revoked"
	SeasonalPayoutHoldBaselineStatusExpired   SeasonalPayoutHoldBaselineStatus = "expired"
)

// SeasonalPayoutHoldBaseline is a seasonal payout hold baseline as the payout hold team keeps it.
type SeasonalPayoutHoldBaseline struct {
	Code         string
	Title        string
	Threshold    float64
	Description  string
	DiscountRate float64
	Timezone     string
	BatchSize    int
	TaxCode      string
	Status       SeasonalPayoutHoldBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalPayoutHoldBaseline) IsTerminal() bool {
	switch s.Status {
	case SeasonalPayoutHoldBaselineStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalPayoutHoldBaseline) CanMoveTo(next SeasonalPayoutHoldBaselineStatus) bool {
	switch s.Status {
	case SeasonalPayoutHoldBaselineStatusRequested:
		return next == SeasonalPayoutHoldBaselineStatusRevoked || next == SeasonalPayoutHoldBaselineStatusExpired
	case SeasonalPayoutHoldBaselineStatusGranted:
		return next == SeasonalPayoutHoldBaselineStatusRevoked || next == SeasonalPayoutHoldBaselineStatusExpired
	case SeasonalPayoutHoldBaselineStatusRevoked:
		switch next {
		case SeasonalPayoutHoldBaselineStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalPayoutHoldBaseline) MoveTo(next SeasonalPayoutHoldBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal payout hold baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalPayoutHoldBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SeasonalPayoutHoldBaseline) NetValue() float64 {
	return math.Round(s.Threshold*float64(s.BatchSize)*100) / 100
}

func (s *SeasonalPayoutHoldBaseline) Copy() *SeasonalPayoutHoldBaseline {
	return &SeasonalPayoutHoldBaseline{
		Code:         s.Code,
		Title:        s.Title,
		Threshold:    s.Threshold,
		Description:  s.Description,
		DiscountRate: s.DiscountRate,
		Timezone:     s.Timezone,
		BatchSize:    s.BatchSize,
		TaxCode:      s.TaxCode,
		Status:       s.Status,
	}
}

func (s *SeasonalPayoutHoldBaseline) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSeasonalPayoutHoldBaseline starts a seasonal payout hold baseline in status requested.
func NewSeasonalPayoutHoldBaseline(code string, title string) *SeasonalPayoutHoldBaseline {
	return &SeasonalPayoutHoldBaseline{
		Code:         code,
		Title:        title,
		Threshold:    0.0,
		Description:  "",
		DiscountRate: 0.0,
		Timezone:     "",
		BatchSize:    0,
		TaxCode:      "",
		Status:       SeasonalPayoutHoldBaselineStatusRequested,
	}
}

// SeasonalPayoutHoldBaselineStore keeps seasonal payout hold baselines by code.
type SeasonalPayoutHoldBaselineStore interface {
	Find(code string) (*SeasonalPayoutHoldBaseline, bool)
	Save(item *SeasonalPayoutHoldBaseline)
	Remove(code string) bool
	List() []*SeasonalPayoutHoldBaseline
}

// MemorySeasonalPayoutHoldBaselineStore keeps records in memory, in the order they were first saved.
type MemorySeasonalPayoutHoldBaselineStore struct {
	Items map[string]*SeasonalPayoutHoldBaseline
	Order []string
}

var _ SeasonalPayoutHoldBaselineStore = (*MemorySeasonalPayoutHoldBaselineStore)(nil)

func (m *MemorySeasonalPayoutHoldBaselineStore) Find(code string) (*SeasonalPayoutHoldBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalPayoutHoldBaselineStore) Save(item *SeasonalPayoutHoldBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalPayoutHoldBaselineStore) Remove(code string) bool {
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

func (m *MemorySeasonalPayoutHoldBaselineStore) List() []*SeasonalPayoutHoldBaseline {
	out := []*SeasonalPayoutHoldBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalPayoutHoldBaselineStore() SeasonalPayoutHoldBaselineStore {
	return &MemorySeasonalPayoutHoldBaselineStore{
		Items: map[string]*SeasonalPayoutHoldBaseline{},
		Order: []string{},
	}
}

// CachedSeasonalPayoutHoldBaselineStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalPayoutHoldBaselineStore struct {
	Inner  SeasonalPayoutHoldBaselineStore
	Cache  *cache.TTLCache[*SeasonalPayoutHoldBaseline]
	Hits   int
	Misses int
}

var _ SeasonalPayoutHoldBaselineStore = (*CachedSeasonalPayoutHoldBaselineStore)(nil)

func (c *CachedSeasonalPayoutHoldBaselineStore) Find(code string) (*SeasonalPayoutHoldBaseline, bool) {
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

func (c *CachedSeasonalPayoutHoldBaselineStore) Save(item *SeasonalPayoutHoldBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalPayoutHoldBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalPayoutHoldBaselineStore) List() []*SeasonalPayoutHoldBaseline {
	return c.Inner.List()
}

func NewCachedSeasonalPayoutHoldBaselineStore(inner SeasonalPayoutHoldBaselineStore, ttl int, clockValue clock.Clock) SeasonalPayoutHoldBaselineStore {
	return &CachedSeasonalPayoutHoldBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalPayoutHoldBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalPayoutHoldBaselineQuery selects seasonal payout hold baselines. Empty fields match all.
type SeasonalPayoutHoldBaselineQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *SeasonalPayoutHoldBaselineQuery) Matches(item *SeasonalPayoutHoldBaseline) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalPayoutHoldBaselineQuery) Apply(items []*SeasonalPayoutHoldBaseline) []*SeasonalPayoutHoldBaseline {
	matched := collections.Filter(items, func(candidate *SeasonalPayoutHoldBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalPayoutHoldBaselines(store SeasonalPayoutHoldBaselineStore, query *SeasonalPayoutHoldBaselineQuery) []*SeasonalPayoutHoldBaseline {
	return query.Apply(store.List())
}

// SeasonalPayoutHoldBaselineFactor is one step of the seasonal payout hold baseline calculation.
type SeasonalPayoutHoldBaselineFactor interface {
	Describe() string
	Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64
}

type FlaggedSeasonalPayoutHoldBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*FlaggedSeasonalPayoutHoldBaselineAdjuster)(nil)

func (f *FlaggedSeasonalPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalPayoutHoldBaselineAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSeasonalPayoutHoldBaselineAdjuster struct {
	Minimum float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*MinimumSeasonalPayoutHoldBaselineAdjuster)(nil)

func (m *MinimumSeasonalPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalPayoutHoldBaselineAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SeasonalPayoutHoldBaselineThresholdOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*SeasonalPayoutHoldBaselineThresholdOffsetAdjuster)(nil)

func (s *SeasonalPayoutHoldBaselineThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *SeasonalPayoutHoldBaselineThresholdOffsetAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	return value + item.Threshold*s.Weight
}

type PercentSeasonalPayoutHoldBaselineAdjuster struct {
	Percent float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*PercentSeasonalPayoutHoldBaselineAdjuster)(nil)

func (p *PercentSeasonalPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalPayoutHoldBaselineAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSeasonalPayoutHoldBaselineAdjuster struct {
	Cap float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*CapSeasonalPayoutHoldBaselineAdjuster)(nil)

func (c *CapSeasonalPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalPayoutHoldBaselineAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSeasonalPayoutHoldBaselineAdjuster struct {
	Step float64
}

var _ SeasonalPayoutHoldBaselineFactor = (*RoundingSeasonalPayoutHoldBaselineAdjuster)(nil)

func (r *RoundingSeasonalPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalPayoutHoldBaselineAdjuster) Adjust(item *SeasonalPayoutHoldBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// SeasonalPayoutHoldBaselineEngine runs the seasonal payout hold baseline steps in order and keeps a trace of
// each.
type SeasonalPayoutHoldBaselineEngine struct {
	Steps   []SeasonalPayoutHoldBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalPayoutHoldBaselineEngine) Price(item *SeasonalPayoutHoldBaseline) float64 {
	current := item.NetValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalPayoutHoldBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalPayoutHoldBaselineEngine) EvaluateAll(items []*SeasonalPayoutHoldBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalPayoutHoldBaselineEngine(flagsValue *flags.Registry) *SeasonalPayoutHoldBaselineEngine {
	return &SeasonalPayoutHoldBaselineEngine{
		Steps: []SeasonalPayoutHoldBaselineFactor{
			&FlaggedSeasonalPayoutHoldBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-payout-hold-baseline-seasonal",
				Percent: 4.5,
			},
			&MinimumSeasonalPayoutHoldBaselineAdjuster{Minimum: 37.9},
			&SeasonalPayoutHoldBaselineThresholdOffsetAdjuster{Weight: 1.89},
			&PercentSeasonalPayoutHoldBaselineAdjuster{Percent: 7.3},
			&CapSeasonalPayoutHoldBaselineAdjuster{Cap: 41255.0},
			&RoundingSeasonalPayoutHoldBaselineAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 91392.7,
	}
}

func SeasonalPayoutHoldBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalPayoutHoldBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeSeasonalPayoutHoldBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
