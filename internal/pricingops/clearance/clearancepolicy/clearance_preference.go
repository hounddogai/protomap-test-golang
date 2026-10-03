package clearancepolicy

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearancePreferenceStatus where a clearance preference is in its life cycle.
type ClearancePreferenceStatus string

const (
	ClearancePreferenceStatusNew     ClearancePreferenceStatus = "new"
	ClearancePreferenceStatusQueued  ClearancePreferenceStatus = "queued"
	ClearancePreferenceStatusRunning ClearancePreferenceStatus = "running"
	ClearancePreferenceStatusDone    ClearancePreferenceStatus = "done"
	ClearancePreferenceStatusFailed  ClearancePreferenceStatus = "failed"
)

// ClearancePreference is a clearance preference as the clearance team keeps it.
type ClearancePreference struct {
	Code         string
	Name         string
	Locale       string
	EndsAt       int
	PackSize     int
	Margin       float64
	Approved     bool
	Threshold    float64
	ShelfCode    string
	BatchSize    int
	DiscountRate float64
	Status       ClearancePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearancePreference) IsTerminal() bool {
	switch c.Status {
	case ClearancePreferenceStatusFailed:
		return true
	}
	return false
}

func (c *ClearancePreference) CanMoveTo(next ClearancePreferenceStatus) bool {
	switch c.Status {
	case ClearancePreferenceStatusNew:
		return next == ClearancePreferenceStatusQueued || next == ClearancePreferenceStatusFailed
	case ClearancePreferenceStatusQueued:
		return next == ClearancePreferenceStatusDone
	case ClearancePreferenceStatusRunning:
		return next == ClearancePreferenceStatusFailed
	case ClearancePreferenceStatusDone:
		return next == ClearancePreferenceStatusFailed
	}
	return false
}

func (c *ClearancePreference) MoveTo(next ClearancePreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ClearancePreference) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ClearancePreference) WeightedTotal() float64 {
	return math.Round(c.Margin*float64(c.BatchSize)*100) / 100
}

func (c *ClearancePreference) Copy() *ClearancePreference {
	return &ClearancePreference{
		Code:         c.Code,
		Name:         c.Name,
		Locale:       c.Locale,
		EndsAt:       c.EndsAt,
		PackSize:     c.PackSize,
		Margin:       c.Margin,
		Approved:     c.Approved,
		Threshold:    c.Threshold,
		ShelfCode:    c.ShelfCode,
		BatchSize:    c.BatchSize,
		DiscountRate: c.DiscountRate,
		Status:       c.Status,
	}
}

func (c *ClearancePreference) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClearancePreference starts a clearance preference in status new.
func NewClearancePreference(code string, name string) *ClearancePreference {
	return &ClearancePreference{
		Code:         code,
		Name:         name,
		Locale:       "",
		EndsAt:       0,
		PackSize:     0,
		Margin:       0.0,
		Approved:     false,
		Threshold:    0.0,
		ShelfCode:    "",
		BatchSize:    0,
		DiscountRate: 0.0,
		Status:       ClearancePreferenceStatusNew,
	}
}

// ClearancePreferenceStore keeps clearance preferences by code.
type ClearancePreferenceStore interface {
	Find(code string) (*ClearancePreference, bool)
	Save(item *ClearancePreference)
	Remove(code string) bool
	List() []*ClearancePreference
}

// MemoryClearancePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryClearancePreferenceStore struct {
	Items map[string]*ClearancePreference
	Order []string
}

var _ ClearancePreferenceStore = (*MemoryClearancePreferenceStore)(nil)

func (m *MemoryClearancePreferenceStore) Find(code string) (*ClearancePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearancePreferenceStore) Save(item *ClearancePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearancePreferenceStore) Remove(code string) bool {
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

func (m *MemoryClearancePreferenceStore) List() []*ClearancePreference {
	out := []*ClearancePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearancePreferenceStore() ClearancePreferenceStore {
	return &MemoryClearancePreferenceStore{Items: map[string]*ClearancePreference{}, Order: []string{}}
}

// CachedClearancePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedClearancePreferenceStore struct {
	Inner  ClearancePreferenceStore
	Cache  *cache.TTLCache[*ClearancePreference]
	Hits   int
	Misses int
}

var _ ClearancePreferenceStore = (*CachedClearancePreferenceStore)(nil)

func (c *CachedClearancePreferenceStore) Find(code string) (*ClearancePreference, bool) {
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

func (c *CachedClearancePreferenceStore) Save(item *ClearancePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearancePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearancePreferenceStore) List() []*ClearancePreference {
	return c.Inner.List()
}

func NewCachedClearancePreferenceStore(inner ClearancePreferenceStore, ttl int, clockValue clock.Clock) ClearancePreferenceStore {
	return &CachedClearancePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearancePreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearancePreferenceQuery selects clearance preferences. Empty fields match all.
type ClearancePreferenceQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ClearancePreferenceQuery) Matches(item *ClearancePreference) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearancePreferenceQuery) Apply(items []*ClearancePreference) []*ClearancePreference {
	matched := collections.Filter(items, func(candidate *ClearancePreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearancePreferences(store ClearancePreferenceStore, query *ClearancePreferenceQuery) []*ClearancePreference {
	return query.Apply(store.List())
}

// ClearancePreferenceAdjuster is one step of the clearance preference calculation.
type ClearancePreferenceAdjuster interface {
	Describe() string
	Adjust(item *ClearancePreference, value float64) float64
}

type RoundingClearancePreferenceAdjuster struct {
	Step float64
}

var _ ClearancePreferenceAdjuster = (*RoundingClearancePreferenceAdjuster)(nil)

func (r *RoundingClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredClearancePreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearancePreferenceAdjuster = (*TieredClearancePreferenceAdjuster)(nil)

func (tcpa *TieredClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type CapClearancePreferenceAdjuster struct {
	Cap float64
}

var _ ClearancePreferenceAdjuster = (*CapClearancePreferenceAdjuster)(nil)

func (c *CapClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedClearancePreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearancePreferenceAdjuster = (*FlaggedClearancePreferenceAdjuster)(nil)

func (f *FlaggedClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumClearancePreferenceAdjuster struct {
	Minimum float64
}

var _ ClearancePreferenceAdjuster = (*MinimumClearancePreferenceAdjuster)(nil)

func (m *MinimumClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentClearancePreferenceAdjuster struct {
	Percent float64
}

var _ ClearancePreferenceAdjuster = (*PercentClearancePreferenceAdjuster)(nil)

func (p *PercentClearancePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearancePreferenceAdjuster) Adjust(item *ClearancePreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ClearancePreferenceEngine runs the clearance preference steps in order and keeps a trace of each.
type ClearancePreferenceEngine struct {
	Steps   []ClearancePreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearancePreferenceEngine) Run(item *ClearancePreference) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearancePreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearancePreferenceEngine) EvaluateAll(items []*ClearancePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearancePreferenceEngine(flagsValue *flags.Registry) *ClearancePreferenceEngine {
	return &ClearancePreferenceEngine{
		Steps: []ClearancePreferenceAdjuster{
			&RoundingClearancePreferenceAdjuster{Step: 0.05},
			&TieredClearancePreferenceAdjuster{Bounds: []float64{980.0, 2484.0}, Rates: []float64{1.16, 1.16}},
			&CapClearancePreferenceAdjuster{Cap: 24123.0},
			&FlaggedClearancePreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-preference-weighted",
				Percent: 7.7,
			},
			&MinimumClearancePreferenceAdjuster{Minimum: 7.4},
			&PercentClearancePreferenceAdjuster{Percent: -11.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 5615.7,
	}
}

// ProbeClearancePreference runs the default retry policy against a probe that succeeds late.
func ProbeClearancePreference() int {
	policy := retry.DefaultPolicy("clearance-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClearancePreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func MergeClearancePreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
