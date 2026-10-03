// Package segment holds the capped variance segment records of ledgerops's variance work, and the rules,
// stores, and calculations around them.
package segment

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

// CappedVarianceSegmentStatus where a capped variance segment is in its life cycle.
type CappedVarianceSegmentStatus string

const (
	CappedVarianceSegmentStatusDraft     CappedVarianceSegmentStatus = "draft"
	CappedVarianceSegmentStatusPending   CappedVarianceSegmentStatus = "pending"
	CappedVarianceSegmentStatusActive    CappedVarianceSegmentStatus = "active"
	CappedVarianceSegmentStatusSuspended CappedVarianceSegmentStatus = "suspended"
	CappedVarianceSegmentStatusClosed    CappedVarianceSegmentStatus = "closed"
)

// CappedVarianceSegment is the record of a capped variance segment and its current status.
type CappedVarianceSegment struct {
	Code       string
	Name       string
	Weight     float64
	Amount     float64
	Unit       string
	Brand      string
	Attributes map[string]string
	Limit      int
	Score      float64
	ExpiresAt  int
	EndsAt     int
	Status     CappedVarianceSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedVarianceSegment) IsTerminal() bool {
	switch c.Status {
	case CappedVarianceSegmentStatusClosed:
		return true
	}
	return false
}

func (c *CappedVarianceSegment) CanMoveTo(next CappedVarianceSegmentStatus) bool {
	switch c.Status {
	case CappedVarianceSegmentStatusDraft:
		return next == CappedVarianceSegmentStatusActive
	case CappedVarianceSegmentStatusPending:
		switch next {
		case CappedVarianceSegmentStatusClosed:
			return true
		}
		return false
	case CappedVarianceSegmentStatusActive:
		return next == CappedVarianceSegmentStatusSuspended || next == CappedVarianceSegmentStatusClosed
	case CappedVarianceSegmentStatusSuspended:
		return next == CappedVarianceSegmentStatusClosed
	}
	return false
}

func (c *CappedVarianceSegment) MoveTo(next CappedVarianceSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped variance segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CappedVarianceSegment) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CappedVarianceSegment) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedVarianceSegment) WeightedExposure() float64 {
	return math.Round((float64(c.ExpiresAt)+c.Score)*100) / 100
}

func (c *CappedVarianceSegment) Copy() *CappedVarianceSegment {
	return &CappedVarianceSegment{
		Code:       c.Code,
		Name:       c.Name,
		Weight:     c.Weight,
		Amount:     c.Amount,
		Unit:       c.Unit,
		Brand:      c.Brand,
		Attributes: c.Attributes,
		Limit:      c.Limit,
		Score:      c.Score,
		ExpiresAt:  c.ExpiresAt,
		EndsAt:     c.EndsAt,
		Status:     c.Status,
	}
}

func (c *CappedVarianceSegment) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedVarianceSegment starts a capped variance segment in status draft.
func NewCappedVarianceSegment(code string, name string) *CappedVarianceSegment {
	return &CappedVarianceSegment{
		Code:       code,
		Name:       name,
		Weight:     0.0,
		Amount:     0.0,
		Unit:       "",
		Brand:      "",
		Attributes: map[string]string{},
		Limit:      0,
		Score:      0.0,
		ExpiresAt:  0,
		EndsAt:     0,
		Status:     CappedVarianceSegmentStatusDraft,
	}
}

// CappedVarianceSegmentRule is a rule a capped variance segment must pass. Check returns its problems, or
// none.
type CappedVarianceSegmentRule interface {
	Check(item *CappedVarianceSegment) []string
}

type CappedVarianceSegmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ CappedVarianceSegmentRule = (*CappedVarianceSegmentScoreRangeRule)(nil)

func (c *CappedVarianceSegmentScoreRangeRule) Check(item *CappedVarianceSegment) []string {
	value := item.Score
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, c.Max))
	}
	return problems
}

type CappedVarianceSegmentRequiredNameRule struct {
	Message string
}

var _ CappedVarianceSegmentRule = (*CappedVarianceSegmentRequiredNameRule)(nil)

func (c *CappedVarianceSegmentRequiredNameRule) Check(item *CappedVarianceSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedVarianceSegmentRequiredCodeRule struct {
	Message string
}

var _ CappedVarianceSegmentRule = (*CappedVarianceSegmentRequiredCodeRule)(nil)

func (c *CappedVarianceSegmentRequiredCodeRule) Check(item *CappedVarianceSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedVarianceSegmentValidator runs every rule of a capped variance segment.
type CappedVarianceSegmentValidator struct {
	Rules []CappedVarianceSegmentRule
}

func (c *CappedVarianceSegmentValidator) Validate(item *CappedVarianceSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedVarianceSegmentValidator) RequireValid(item *CappedVarianceSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedVarianceSegmentValidator) ValidateAll(items []*CappedVarianceSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedVarianceSegmentValidator() *CappedVarianceSegmentValidator {
	return &CappedVarianceSegmentValidator{
		Rules: []CappedVarianceSegmentRule{
			&CappedVarianceSegmentScoreRangeRule{Min: 4.2, Max: 4484.1},
			&CappedVarianceSegmentRequiredNameRule{Message: "capped variance segment needs an entry"},
			&CappedVarianceSegmentRequiredCodeRule{Message: "capped variance segment needs an entry"},
		},
	}
}

// CappedVarianceSegmentStore keeps capped variance segments by code.
type CappedVarianceSegmentStore interface {
	Find(code string) (*CappedVarianceSegment, bool)
	Save(item *CappedVarianceSegment)
	Remove(code string) bool
	List() []*CappedVarianceSegment
}

// MemoryCappedVarianceSegmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedVarianceSegmentStore struct {
	Items map[string]*CappedVarianceSegment
	Order []string
}

var _ CappedVarianceSegmentStore = (*MemoryCappedVarianceSegmentStore)(nil)

func (m *MemoryCappedVarianceSegmentStore) Find(code string) (*CappedVarianceSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedVarianceSegmentStore) Save(item *CappedVarianceSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedVarianceSegmentStore) Remove(code string) bool {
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

func (m *MemoryCappedVarianceSegmentStore) List() []*CappedVarianceSegment {
	out := []*CappedVarianceSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedVarianceSegmentStore() CappedVarianceSegmentStore {
	return &MemoryCappedVarianceSegmentStore{Items: map[string]*CappedVarianceSegment{}, Order: []string{}}
}

// CachedCappedVarianceSegmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedVarianceSegmentStore struct {
	Inner  CappedVarianceSegmentStore
	Cache  *cache.TTLCache[*CappedVarianceSegment]
	Hits   int
	Misses int
}

var _ CappedVarianceSegmentStore = (*CachedCappedVarianceSegmentStore)(nil)

func (c *CachedCappedVarianceSegmentStore) Find(code string) (*CappedVarianceSegment, bool) {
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

func (c *CachedCappedVarianceSegmentStore) Save(item *CappedVarianceSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedVarianceSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedVarianceSegmentStore) List() []*CappedVarianceSegment {
	return c.Inner.List()
}

func NewCachedCappedVarianceSegmentStore(inner CappedVarianceSegmentStore, ttl int, clockValue clock.Clock) CappedVarianceSegmentStore {
	return &CachedCappedVarianceSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedVarianceSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedVarianceSegmentQuery selects capped variance segments. Empty fields match all.
type CappedVarianceSegmentQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CappedVarianceSegmentQuery) Matches(item *CappedVarianceSegment) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedVarianceSegmentQuery) Apply(items []*CappedVarianceSegment) []*CappedVarianceSegment {
	matched := collections.Filter(items, func(candidate *CappedVarianceSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedVarianceSegments(store CappedVarianceSegmentStore, query *CappedVarianceSegmentQuery) []*CappedVarianceSegment {
	return query.Apply(store.List())
}

// CappedVarianceSegmentModifier is one step of the capped variance segment calculation.
type CappedVarianceSegmentModifier interface {
	Describe() string
	Adjust(item *CappedVarianceSegment, value float64) float64
}

type UnitCappedVarianceSegmentAdjuster struct {
	Factors map[string]float64
}

var _ CappedVarianceSegmentModifier = (*UnitCappedVarianceSegmentAdjuster)(nil)

func (u *UnitCappedVarianceSegmentAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCappedVarianceSegmentAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCappedVarianceSegmentAdjuster struct {
	Minimum float64
}

var _ CappedVarianceSegmentModifier = (*MinimumCappedVarianceSegmentAdjuster)(nil)

func (m *MinimumCappedVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedVarianceSegmentAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCappedVarianceSegmentAdjuster struct {
	Percent float64
}

var _ CappedVarianceSegmentModifier = (*PercentCappedVarianceSegmentAdjuster)(nil)

func (p *PercentCappedVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedVarianceSegmentAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CappedVarianceSegmentExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ CappedVarianceSegmentModifier = (*CappedVarianceSegmentExpiresAtOffsetAdjuster)(nil)

func (c *CappedVarianceSegmentExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", c.Weight)
}

func (c *CappedVarianceSegmentExpiresAtOffsetAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	return value + float64(item.ExpiresAt)*c.Weight
}

type TieredCappedVarianceSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedVarianceSegmentModifier = (*TieredCappedVarianceSegmentAdjuster)(nil)

func (tcvsa *TieredCappedVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcvsa.Bounds))
}

func (tcvsa *TieredCappedVarianceSegmentAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	for index := range len(tcvsa.Bounds) {
		if value <= tcvsa.Bounds[index] && index < len(tcvsa.Rates) {
			return value * tcvsa.Rates[index]
		}
	}
	return value
}

type FlaggedCappedVarianceSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedVarianceSegmentModifier = (*FlaggedCappedVarianceSegmentAdjuster)(nil)

func (f *FlaggedCappedVarianceSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedVarianceSegmentAdjuster) Adjust(item *CappedVarianceSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CappedVarianceSegmentEngine runs the capped variance segment steps in order and keeps a trace of each.
type CappedVarianceSegmentEngine struct {
	Steps   []CappedVarianceSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedVarianceSegmentEngine) Price(item *CappedVarianceSegment) float64 {
	current := item.WeightedExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedVarianceSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedVarianceSegmentEngine) EvaluateAll(items []*CappedVarianceSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedVarianceSegmentEngine(flagsValue *flags.Registry) *CappedVarianceSegmentEngine {
	return &CappedVarianceSegmentEngine{
		Steps: []CappedVarianceSegmentModifier{
			&UnitCappedVarianceSegmentAdjuster{Factors: map[string]float64{"online": 0.97, "east": 1.16}},
			&MinimumCappedVarianceSegmentAdjuster{Minimum: 11.3},
			&PercentCappedVarianceSegmentAdjuster{Percent: 4.4},
			&CappedVarianceSegmentExpiresAtOffsetAdjuster{Weight: 1.9},
			&TieredCappedVarianceSegmentAdjuster{
				Bounds: []float64{2744.0, 4486.0, 6216.0, 6772.0},
				Rates:  []float64{1.08, 0.83, 0.98, 1.13},
			},
			&FlaggedCappedVarianceSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-variance-segment-pending",
				Percent: 7.0,
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 95335.7,
	}
}

func CappedVarianceSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCappedVarianceSegment runs the default retry policy against a probe that succeeds late.
func ProbeCappedVarianceSegment() int {
	policy := retry.DefaultPolicy("capped-variance-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CappedVarianceSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
