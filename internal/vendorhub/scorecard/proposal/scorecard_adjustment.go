package proposal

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

// ScorecardAdjustmentStatus where a scorecard adjustment is in its life cycle.
type ScorecardAdjustmentStatus string

const (
	ScorecardAdjustmentStatusDraft     ScorecardAdjustmentStatus = "draft"
	ScorecardAdjustmentStatusPending   ScorecardAdjustmentStatus = "pending"
	ScorecardAdjustmentStatusActive    ScorecardAdjustmentStatus = "active"
	ScorecardAdjustmentStatusSuspended ScorecardAdjustmentStatus = "suspended"
	ScorecardAdjustmentStatusClosed    ScorecardAdjustmentStatus = "closed"
)

// ScorecardAdjustment is a scorecard adjustment as the scorecard team keeps it.
type ScorecardAdjustment struct {
	Code       string
	Title      string
	MarginRate float64
	Score      float64
	Approved   bool
	Archived   bool
	Status     ScorecardAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardAdjustment) IsTerminal() bool {
	switch s.Status {
	case ScorecardAdjustmentStatusClosed:
		return true
	}
	return false
}

func (s *ScorecardAdjustment) CanMoveTo(next ScorecardAdjustmentStatus) bool {
	switch s.Status {
	case ScorecardAdjustmentStatusDraft:
		switch next {
		case ScorecardAdjustmentStatusActive, ScorecardAdjustmentStatusClosed:
			return true
		}
		return false
	case ScorecardAdjustmentStatusPending:
		return next == ScorecardAdjustmentStatusActive || next == ScorecardAdjustmentStatusClosed
	case ScorecardAdjustmentStatusActive:
		return next == ScorecardAdjustmentStatusSuspended
	case ScorecardAdjustmentStatusSuspended:
		switch next {
		case ScorecardAdjustmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardAdjustment) MoveTo(next ScorecardAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScorecardAdjustment) NetLoad() float64 {
	return math.Round((s.Score+s.MarginRate)*100) / 100
}

func (s *ScorecardAdjustment) Copy() *ScorecardAdjustment {
	return &ScorecardAdjustment{
		Code:       s.Code,
		Title:      s.Title,
		MarginRate: s.MarginRate,
		Score:      s.Score,
		Approved:   s.Approved,
		Archived:   s.Archived,
		Status:     s.Status,
	}
}

func (s *ScorecardAdjustment) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScorecardAdjustment starts a scorecard adjustment in status draft.
func NewScorecardAdjustment(code string, title string) *ScorecardAdjustment {
	return &ScorecardAdjustment{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		Score:      0.0,
		Approved:   false,
		Archived:   false,
		Status:     ScorecardAdjustmentStatusDraft,
	}
}

// ScorecardAdjustmentRule is a rule a scorecard adjustment must pass. Check returns its problems, or none.
type ScorecardAdjustmentRule interface {
	Check(item *ScorecardAdjustment) []string
}

type ScorecardAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardAdjustmentRule = (*ScorecardAdjustmentTitleLengthRule)(nil)

func (s *ScorecardAdjustmentTitleLengthRule) Check(item *ScorecardAdjustment) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardAdjustmentRequiredCodeRule struct {
	Message string
}

var _ ScorecardAdjustmentRule = (*ScorecardAdjustmentRequiredCodeRule)(nil)

func (s *ScorecardAdjustmentRequiredCodeRule) Check(item *ScorecardAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardAdjustmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardAdjustmentRule = (*ScorecardAdjustmentMarginRateRangeRule)(nil)

func (s *ScorecardAdjustmentMarginRateRangeRule) Check(item *ScorecardAdjustment) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardAdjustmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardAdjustmentRule = (*ScorecardAdjustmentScoreRangeRule)(nil)

func (s *ScorecardAdjustmentScoreRangeRule) Check(item *ScorecardAdjustment) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardAdjustmentApprovedGuardRule struct {
	Limit float64
}

var _ ScorecardAdjustmentRule = (*ScorecardAdjustmentApprovedGuardRule)(nil)

func (s *ScorecardAdjustmentApprovedGuardRule) Check(item *ScorecardAdjustment) []string {
	if item.Approved && item.MarginRate > s.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while approved", item.MarginRate, s.Limit)}
	}
	return []string{}
}

// ScorecardAdjustmentValidator runs every rule of a scorecard adjustment.
type ScorecardAdjustmentValidator struct {
	Rules []ScorecardAdjustmentRule
}

func (s *ScorecardAdjustmentValidator) Validate(item *ScorecardAdjustment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScorecardAdjustmentValidator) RequireValid(item *ScorecardAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardAdjustmentValidator) ValidateAll(items []*ScorecardAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardAdjustmentValidator() *ScorecardAdjustmentValidator {
	return &ScorecardAdjustmentValidator{
		Rules: []ScorecardAdjustmentRule{
			&ScorecardAdjustmentTitleLengthRule{MaxLength: 16},
			&ScorecardAdjustmentRequiredCodeRule{Message: "scorecard adjustment needs an entry"},
			&ScorecardAdjustmentMarginRateRangeRule{Min: 3.2, Max: 3368.0},
			&ScorecardAdjustmentScoreRangeRule{Min: 1.5, Max: 3164.1},
			&ScorecardAdjustmentApprovedGuardRule{Limit: 2.6},
		},
	}
}

// ScorecardAdjustmentStore keeps scorecard adjustments by code.
type ScorecardAdjustmentStore interface {
	Find(code string) (*ScorecardAdjustment, bool)
	Save(item *ScorecardAdjustment)
	Remove(code string) bool
	List() []*ScorecardAdjustment
}

// MemoryScorecardAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryScorecardAdjustmentStore struct {
	Items map[string]*ScorecardAdjustment
	Order []string
}

var _ ScorecardAdjustmentStore = (*MemoryScorecardAdjustmentStore)(nil)

func (m *MemoryScorecardAdjustmentStore) Find(code string) (*ScorecardAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardAdjustmentStore) Save(item *ScorecardAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryScorecardAdjustmentStore) List() []*ScorecardAdjustment {
	out := []*ScorecardAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardAdjustmentStore() ScorecardAdjustmentStore {
	return &MemoryScorecardAdjustmentStore{Items: map[string]*ScorecardAdjustment{}, Order: []string{}}
}

// CachedScorecardAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedScorecardAdjustmentStore struct {
	Inner  ScorecardAdjustmentStore
	Cache  *cache.TTLCache[*ScorecardAdjustment]
	Hits   int
	Misses int
}

var _ ScorecardAdjustmentStore = (*CachedScorecardAdjustmentStore)(nil)

func (c *CachedScorecardAdjustmentStore) Find(code string) (*ScorecardAdjustment, bool) {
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

func (c *CachedScorecardAdjustmentStore) Save(item *ScorecardAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardAdjustmentStore) List() []*ScorecardAdjustment {
	return c.Inner.List()
}

func NewCachedScorecardAdjustmentStore(inner ScorecardAdjustmentStore, ttl int, clockValue clock.Clock) ScorecardAdjustmentStore {
	return &CachedScorecardAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardAdjustmentQuery selects scorecard adjustments. Empty fields match all.
type ScorecardAdjustmentQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *ScorecardAdjustmentQuery) Matches(item *ScorecardAdjustment) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardAdjustmentQuery) Apply(items []*ScorecardAdjustment) []*ScorecardAdjustment {
	matched := collections.Filter(items, func(candidate *ScorecardAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardAdjustments(store ScorecardAdjustmentStore, query *ScorecardAdjustmentQuery) []*ScorecardAdjustment {
	return query.Apply(store.List())
}

// ScorecardAdjustmentModifier is one step of the scorecard adjustment calculation.
type ScorecardAdjustmentModifier interface {
	Describe() string
	Adjust(item *ScorecardAdjustment, value float64) float64
}

type PercentScorecardAdjustmentAdjuster struct {
	Percent float64
}

var _ ScorecardAdjustmentModifier = (*PercentScorecardAdjustmentAdjuster)(nil)

func (p *PercentScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardAdjustmentAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredScorecardAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardAdjustmentModifier = (*TieredScorecardAdjustmentAdjuster)(nil)

func (tsaa *TieredScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaa.Bounds))
}

func (tsaa *TieredScorecardAdjustmentAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	for index := range len(tsaa.Bounds) {
		if value <= tsaa.Bounds[index] && index < len(tsaa.Rates) {
			return value * tsaa.Rates[index]
		}
	}
	return value
}

type RoundingScorecardAdjustmentAdjuster struct {
	Step float64
}

var _ ScorecardAdjustmentModifier = (*RoundingScorecardAdjustmentAdjuster)(nil)

func (r *RoundingScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardAdjustmentAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleScorecardAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardAdjustmentModifier = (*TitleScorecardAdjustmentAdjuster)(nil)

func (tsaa *TitleScorecardAdjustmentAdjuster) Describe() string {
	return "by title"
}

func (tsaa *TitleScorecardAdjustmentAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	factor, ok := tsaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedScorecardAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardAdjustmentModifier = (*FlaggedScorecardAdjustmentAdjuster)(nil)

func (f *FlaggedScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardAdjustmentAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScorecardAdjustmentScoreOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardAdjustmentModifier = (*ScorecardAdjustmentScoreOffsetAdjuster)(nil)

func (s *ScorecardAdjustmentScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *ScorecardAdjustmentScoreOffsetAdjuster) Adjust(item *ScorecardAdjustment, value float64) float64 {
	return value + item.Score*s.Weight
}

// ScorecardAdjustmentEngine runs the scorecard adjustment steps in order and keeps a trace of each.
type ScorecardAdjustmentEngine struct {
	Steps   []ScorecardAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardAdjustmentEngine) Evaluate(item *ScorecardAdjustment) float64 {
	current := item.NetLoad()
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

func (s *ScorecardAdjustmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardAdjustmentEngine) EvaluateAll(items []*ScorecardAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardAdjustmentEngine(flagsValue *flags.Registry) *ScorecardAdjustmentEngine {
	return &ScorecardAdjustmentEngine{
		Steps: []ScorecardAdjustmentModifier{
			&PercentScorecardAdjustmentAdjuster{Percent: -13.8},
			&TieredScorecardAdjustmentAdjuster{
				Bounds: []float64{1966.0, 5110.0, 7531.0},
				Rates:  []float64{0.99, 1.2, 0.93},
			},
			&RoundingScorecardAdjustmentAdjuster{Step: 0.5},
			&TitleScorecardAdjustmentAdjuster{Factors: map[string]float64{"west": 1.05, "online": 0.85}},
			&FlaggedScorecardAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-adjustment-fallback",
				Percent: -1.1,
			},
			&ScorecardAdjustmentScoreOffsetAdjuster{Weight: 1.59},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 90759.6,
	}
}

func MergeScorecardAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScorecardAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func ScorecardAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScorecardAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
