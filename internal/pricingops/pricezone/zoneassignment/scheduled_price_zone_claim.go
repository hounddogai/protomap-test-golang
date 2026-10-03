package zoneassignment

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

// ScheduledPriceZoneClaimStatus where a scheduled price zone claim is in its life cycle.
type ScheduledPriceZoneClaimStatus string

const (
	ScheduledPriceZoneClaimStatusNew     ScheduledPriceZoneClaimStatus = "new"
	ScheduledPriceZoneClaimStatusQueued  ScheduledPriceZoneClaimStatus = "queued"
	ScheduledPriceZoneClaimStatusRunning ScheduledPriceZoneClaimStatus = "running"
	ScheduledPriceZoneClaimStatusDone    ScheduledPriceZoneClaimStatus = "done"
	ScheduledPriceZoneClaimStatusFailed  ScheduledPriceZoneClaimStatus = "failed"
)

// ScheduledPriceZoneClaim is the record of a scheduled price zone claim and its current status.
type ScheduledPriceZoneClaim struct {
	Code         string
	Name         string
	MarginRate   float64
	ExpiresAt    int
	Label        string
	TaxCode      string
	Sequence     int
	LeadTimeDays int
	Source       string
	Status       ScheduledPriceZoneClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPriceZoneClaim) IsTerminal() bool {
	switch s.Status {
	case ScheduledPriceZoneClaimStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledPriceZoneClaim) CanMoveTo(next ScheduledPriceZoneClaimStatus) bool {
	switch s.Status {
	case ScheduledPriceZoneClaimStatusNew:
		return next == ScheduledPriceZoneClaimStatusDone || next == ScheduledPriceZoneClaimStatusFailed
	case ScheduledPriceZoneClaimStatusQueued:
		switch next {
		case ScheduledPriceZoneClaimStatusDone, ScheduledPriceZoneClaimStatusFailed:
			return true
		}
		return false
	case ScheduledPriceZoneClaimStatusRunning:
		return next == ScheduledPriceZoneClaimStatusFailed
	case ScheduledPriceZoneClaimStatusDone:
		return next == ScheduledPriceZoneClaimStatusFailed
	}
	return false
}

func (s *ScheduledPriceZoneClaim) MoveTo(next ScheduledPriceZoneClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled price zone claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledPriceZoneClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledPriceZoneClaim) WeightedValue() float64 {
	return math.Round((float64(s.ExpiresAt)-float64(s.Sequence))*100) / 100
}

func (s *ScheduledPriceZoneClaim) Copy() *ScheduledPriceZoneClaim {
	return &ScheduledPriceZoneClaim{
		Code:         s.Code,
		Name:         s.Name,
		MarginRate:   s.MarginRate,
		ExpiresAt:    s.ExpiresAt,
		Label:        s.Label,
		TaxCode:      s.TaxCode,
		Sequence:     s.Sequence,
		LeadTimeDays: s.LeadTimeDays,
		Source:       s.Source,
		Status:       s.Status,
	}
}

func (s *ScheduledPriceZoneClaim) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledPriceZoneClaim starts a scheduled price zone claim in status new.
func NewScheduledPriceZoneClaim(code string, name string) *ScheduledPriceZoneClaim {
	return &ScheduledPriceZoneClaim{
		Code:         code,
		Name:         name,
		MarginRate:   0.0,
		ExpiresAt:    0,
		Label:        "",
		TaxCode:      "",
		Sequence:     0,
		LeadTimeDays: 0,
		Source:       "",
		Status:       ScheduledPriceZoneClaimStatusNew,
	}
}

// ScheduledPriceZoneClaimStore keeps scheduled price zone claims by code.
type ScheduledPriceZoneClaimStore interface {
	Find(code string) (*ScheduledPriceZoneClaim, bool)
	Save(item *ScheduledPriceZoneClaim)
	Remove(code string) bool
	List() []*ScheduledPriceZoneClaim
}

// MemoryScheduledPriceZoneClaimStore keeps records in memory, in the order they were first saved.
type MemoryScheduledPriceZoneClaimStore struct {
	Items map[string]*ScheduledPriceZoneClaim
	Order []string
}

var _ ScheduledPriceZoneClaimStore = (*MemoryScheduledPriceZoneClaimStore)(nil)

func (m *MemoryScheduledPriceZoneClaimStore) Find(code string) (*ScheduledPriceZoneClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledPriceZoneClaimStore) Save(item *ScheduledPriceZoneClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledPriceZoneClaimStore) Remove(code string) bool {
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

func (m *MemoryScheduledPriceZoneClaimStore) List() []*ScheduledPriceZoneClaim {
	out := []*ScheduledPriceZoneClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledPriceZoneClaimStore() ScheduledPriceZoneClaimStore {
	return &MemoryScheduledPriceZoneClaimStore{Items: map[string]*ScheduledPriceZoneClaim{}, Order: []string{}}
}

// CachedScheduledPriceZoneClaimStore serves reads from a short-lived cache in front of another store.
type CachedScheduledPriceZoneClaimStore struct {
	Inner  ScheduledPriceZoneClaimStore
	Cache  *cache.TTLCache[*ScheduledPriceZoneClaim]
	Hits   int
	Misses int
}

var _ ScheduledPriceZoneClaimStore = (*CachedScheduledPriceZoneClaimStore)(nil)

func (c *CachedScheduledPriceZoneClaimStore) Find(code string) (*ScheduledPriceZoneClaim, bool) {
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

func (c *CachedScheduledPriceZoneClaimStore) Save(item *ScheduledPriceZoneClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledPriceZoneClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledPriceZoneClaimStore) List() []*ScheduledPriceZoneClaim {
	return c.Inner.List()
}

func NewCachedScheduledPriceZoneClaimStore(inner ScheduledPriceZoneClaimStore, ttl int, clockValue clock.Clock) ScheduledPriceZoneClaimStore {
	return &CachedScheduledPriceZoneClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledPriceZoneClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledPriceZoneClaimQuery selects scheduled price zone claims. Empty fields match all.
type ScheduledPriceZoneClaimQuery struct {
	Source          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ScheduledPriceZoneClaimQuery) Matches(item *ScheduledPriceZoneClaim) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledPriceZoneClaimQuery) Apply(items []*ScheduledPriceZoneClaim) []*ScheduledPriceZoneClaim {
	matched := collections.Filter(items, func(candidate *ScheduledPriceZoneClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledPriceZoneClaims(store ScheduledPriceZoneClaimStore, query *ScheduledPriceZoneClaimQuery) []*ScheduledPriceZoneClaim {
	return query.Apply(store.List())
}

// ScheduledPriceZoneClaimFactor is one step of the scheduled price zone claim calculation.
type ScheduledPriceZoneClaimFactor interface {
	Describe() string
	Adjust(item *ScheduledPriceZoneClaim, value float64) float64
}

type SourceScheduledPriceZoneClaimAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledPriceZoneClaimFactor = (*SourceScheduledPriceZoneClaimAdjuster)(nil)

func (s *SourceScheduledPriceZoneClaimAdjuster) Describe() string {
	return "by source"
}

func (s *SourceScheduledPriceZoneClaimAdjuster) Adjust(item *ScheduledPriceZoneClaim, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingScheduledPriceZoneClaimAdjuster struct {
	Step float64
}

var _ ScheduledPriceZoneClaimFactor = (*RoundingScheduledPriceZoneClaimAdjuster)(nil)

func (r *RoundingScheduledPriceZoneClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledPriceZoneClaimAdjuster) Adjust(item *ScheduledPriceZoneClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumScheduledPriceZoneClaimAdjuster struct {
	Minimum float64
}

var _ ScheduledPriceZoneClaimFactor = (*MinimumScheduledPriceZoneClaimAdjuster)(nil)

func (m *MinimumScheduledPriceZoneClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledPriceZoneClaimAdjuster) Adjust(item *ScheduledPriceZoneClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScheduledPriceZoneClaimEngine runs the scheduled price zone claim steps in order and keeps a trace of each.
type ScheduledPriceZoneClaimEngine struct {
	Steps   []ScheduledPriceZoneClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledPriceZoneClaimEngine) Price(item *ScheduledPriceZoneClaim) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledPriceZoneClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledPriceZoneClaimEngine) EvaluateAll(items []*ScheduledPriceZoneClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledPriceZoneClaimEngine() *ScheduledPriceZoneClaimEngine {
	return &ScheduledPriceZoneClaimEngine{
		Steps: []ScheduledPriceZoneClaimFactor{
			&SourceScheduledPriceZoneClaimAdjuster{Factors: map[string]float64{"east": 1.09, "central": 0.89}},
			&RoundingScheduledPriceZoneClaimAdjuster{Step: 0.1},
			&MinimumScheduledPriceZoneClaimAdjuster{Minimum: 42.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 87864.1,
	}
}

// ScheduledPriceZoneClaimBudgetFit counts how many amounts fit in a budget of 46523.0, in order.
func ScheduledPriceZoneClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46523.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScheduledPriceZoneClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeScheduledPriceZoneClaimCode puts a scheduled price zone claim code in its canonical SPZC- form.
func NormalizeScheduledPriceZoneClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SPZC-") {
		return clean
	}
	return fmt.Sprintf("SPZC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyScheduledPriceZoneClaim names the band a scheduled price zone claim score falls in.
func ClassifyScheduledPriceZoneClaim(score float64) string {
	if score < 2.0 {
		return "minimal"
	}
	if score < 56.6 {
		return "medium"
	}
	if score < 83.1 {
		return "critical"
	}
	return "high"
}
