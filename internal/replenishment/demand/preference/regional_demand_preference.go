// Package preference holds the regional demand preference records of replenishment's demand work, and the
// rules, stores, and calculations around them.
package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalDemandPreferenceStatus where a regional demand preference is in its life cycle.
type RegionalDemandPreferenceStatus string

const (
	RegionalDemandPreferenceStatusCreated   RegionalDemandPreferenceStatus = "created"
	RegionalDemandPreferenceStatusValidated RegionalDemandPreferenceStatus = "validated"
	RegionalDemandPreferenceStatusPublished RegionalDemandPreferenceStatus = "published"
	RegionalDemandPreferenceStatusRetired   RegionalDemandPreferenceStatus = "retired"
)

// RegionalDemandPreference is one regional demand preference, with what the planners need to act on it.
type RegionalDemandPreference struct {
	Code       string
	Label      string
	Attempts   int
	Attributes map[string]string
	ExpiresAt  int
	Status     RegionalDemandPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalDemandPreference) IsTerminal() bool {
	switch r.Status {
	case RegionalDemandPreferenceStatusRetired:
		return true
	}
	return false
}

func (r *RegionalDemandPreference) CanMoveTo(next RegionalDemandPreferenceStatus) bool {
	switch r.Status {
	case RegionalDemandPreferenceStatusCreated:
		return next == RegionalDemandPreferenceStatusRetired
	case RegionalDemandPreferenceStatusValidated:
		switch next {
		case RegionalDemandPreferenceStatusPublished, RegionalDemandPreferenceStatusRetired:
			return true
		}
		return false
	case RegionalDemandPreferenceStatusPublished:
		switch next {
		case RegionalDemandPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalDemandPreference) MoveTo(next RegionalDemandPreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional demand preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalDemandPreference) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RegionalDemandPreference) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalDemandPreference) AdjustedVolume() float64 {
	return math.Round((float64(r.Attempts)+float64(r.ExpiresAt))*100) / 100
}

func (r *RegionalDemandPreference) Copy() *RegionalDemandPreference {
	return &RegionalDemandPreference{
		Code:       r.Code,
		Label:      r.Label,
		Attempts:   r.Attempts,
		Attributes: r.Attributes,
		ExpiresAt:  r.ExpiresAt,
		Status:     r.Status,
	}
}

func (r *RegionalDemandPreference) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalDemandPreference starts a regional demand preference in status created.
func NewRegionalDemandPreference(code string, label string) *RegionalDemandPreference {
	return &RegionalDemandPreference{
		Code:       code,
		Label:      label,
		Attempts:   0,
		Attributes: map[string]string{},
		ExpiresAt:  0,
		Status:     RegionalDemandPreferenceStatusCreated,
	}
}

// RegionalDemandPreferenceStore keeps regional demand preferences by code.
type RegionalDemandPreferenceStore interface {
	Find(code string) (*RegionalDemandPreference, bool)
	Save(item *RegionalDemandPreference)
	Remove(code string) bool
	List() []*RegionalDemandPreference
}

// MemoryRegionalDemandPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryRegionalDemandPreferenceStore struct {
	Items map[string]*RegionalDemandPreference
	Order []string
}

var _ RegionalDemandPreferenceStore = (*MemoryRegionalDemandPreferenceStore)(nil)

func (m *MemoryRegionalDemandPreferenceStore) Find(code string) (*RegionalDemandPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalDemandPreferenceStore) Save(item *RegionalDemandPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalDemandPreferenceStore) Remove(code string) bool {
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

func (m *MemoryRegionalDemandPreferenceStore) List() []*RegionalDemandPreference {
	out := []*RegionalDemandPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalDemandPreferenceStore() RegionalDemandPreferenceStore {
	return &MemoryRegionalDemandPreferenceStore{
		Items: map[string]*RegionalDemandPreference{},
		Order: []string{},
	}
}

// CachedRegionalDemandPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedRegionalDemandPreferenceStore struct {
	Inner  RegionalDemandPreferenceStore
	Cache  *cache.TTLCache[*RegionalDemandPreference]
	Hits   int
	Misses int
}

var _ RegionalDemandPreferenceStore = (*CachedRegionalDemandPreferenceStore)(nil)

func (c *CachedRegionalDemandPreferenceStore) Find(code string) (*RegionalDemandPreference, bool) {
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

func (c *CachedRegionalDemandPreferenceStore) Save(item *RegionalDemandPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalDemandPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalDemandPreferenceStore) List() []*RegionalDemandPreference {
	return c.Inner.List()
}

func NewCachedRegionalDemandPreferenceStore(inner RegionalDemandPreferenceStore, ttl int, clockValue clock.Clock) RegionalDemandPreferenceStore {
	return &CachedRegionalDemandPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalDemandPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalDemandPreferenceQuery selects regional demand preferences. Empty fields match all.
type RegionalDemandPreferenceQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (r *RegionalDemandPreferenceQuery) Matches(item *RegionalDemandPreference) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.ExpiresAt < r.MinExpiresAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalDemandPreferenceQuery) Apply(items []*RegionalDemandPreference) []*RegionalDemandPreference {
	matched := collections.Filter(items, func(candidate *RegionalDemandPreference) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalDemandPreferences(store RegionalDemandPreferenceStore, query *RegionalDemandPreferenceQuery) []*RegionalDemandPreference {
	return query.Apply(store.List())
}

// RegionalDemandPreferenceStep is one step of the regional demand preference calculation.
type RegionalDemandPreferenceStep interface {
	Describe() string
	Adjust(item *RegionalDemandPreference, value float64) float64
}

type RoundingRegionalDemandPreferenceAdjuster struct {
	Step float64
}

var _ RegionalDemandPreferenceStep = (*RoundingRegionalDemandPreferenceAdjuster)(nil)

func (r *RoundingRegionalDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalDemandPreferenceAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumRegionalDemandPreferenceAdjuster struct {
	Minimum float64
}

var _ RegionalDemandPreferenceStep = (*MinimumRegionalDemandPreferenceAdjuster)(nil)

func (m *MinimumRegionalDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalDemandPreferenceAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapRegionalDemandPreferenceAdjuster struct {
	Cap float64
}

var _ RegionalDemandPreferenceStep = (*CapRegionalDemandPreferenceAdjuster)(nil)

func (c *CapRegionalDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalDemandPreferenceAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRegionalDemandPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalDemandPreferenceStep = (*TieredRegionalDemandPreferenceAdjuster)(nil)

func (trdpa *TieredRegionalDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trdpa.Bounds))
}

func (trdpa *TieredRegionalDemandPreferenceAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	for index := range len(trdpa.Bounds) {
		if value <= trdpa.Bounds[index] && index < len(trdpa.Rates) {
			return value * trdpa.Rates[index]
		}
	}
	return value
}

type LabelRegionalDemandPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ RegionalDemandPreferenceStep = (*LabelRegionalDemandPreferenceAdjuster)(nil)

func (l *LabelRegionalDemandPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRegionalDemandPreferenceAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RegionalDemandPreferenceExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ RegionalDemandPreferenceStep = (*RegionalDemandPreferenceExpiresAtOffsetAdjuster)(nil)

func (r *RegionalDemandPreferenceExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", r.Weight)
}

func (r *RegionalDemandPreferenceExpiresAtOffsetAdjuster) Adjust(item *RegionalDemandPreference, value float64) float64 {
	return value + float64(item.ExpiresAt)*r.Weight
}

// RegionalDemandPreferenceEngine runs the regional demand preference steps in order and keeps a trace of
// each.
type RegionalDemandPreferenceEngine struct {
	Steps   []RegionalDemandPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalDemandPreferenceEngine) Evaluate(item *RegionalDemandPreference) float64 {
	current := item.AdjustedVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalDemandPreferenceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalDemandPreferenceEngine) EvaluateAll(items []*RegionalDemandPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalDemandPreferenceEngine() *RegionalDemandPreferenceEngine {
	return &RegionalDemandPreferenceEngine{
		Steps: []RegionalDemandPreferenceStep{
			&RoundingRegionalDemandPreferenceAdjuster{Step: 0.5},
			&MinimumRegionalDemandPreferenceAdjuster{Minimum: 24.8},
			&CapRegionalDemandPreferenceAdjuster{Cap: 33984.0},
			&TieredRegionalDemandPreferenceAdjuster{
				Bounds: []float64{3531.0, 7029.0, 7528.0},
				Rates:  []float64{0.98, 1.14, 0.81},
			},
			&LabelRegionalDemandPreferenceAdjuster{Factors: map[string]float64{"east": 0.93, "north": 0.73}},
			&RegionalDemandPreferenceExpiresAtOffsetAdjuster{Weight: 0.99},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 70640.8,
	}
}

func RegionalDemandPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func RegionalDemandPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
