package assignment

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

// SeasonalTaskSegmentStatus where a seasonal task segment is in its life cycle.
type SeasonalTaskSegmentStatus string

const (
	SeasonalTaskSegmentStatusRequested SeasonalTaskSegmentStatus = "requested"
	SeasonalTaskSegmentStatusGranted   SeasonalTaskSegmentStatus = "granted"
	SeasonalTaskSegmentStatusRevoked   SeasonalTaskSegmentStatus = "revoked"
	SeasonalTaskSegmentStatusExpired   SeasonalTaskSegmentStatus = "expired"
)

// SeasonalTaskSegment is one seasonal task segment, with what the planners need to act on it.
type SeasonalTaskSegment struct {
	Code       string
	Label      string
	Source     string
	FloorValue float64
	WindowDays int
	Status     SeasonalTaskSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalTaskSegment) IsTerminal() bool {
	switch s.Status {
	case SeasonalTaskSegmentStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalTaskSegment) CanMoveTo(next SeasonalTaskSegmentStatus) bool {
	switch s.Status {
	case SeasonalTaskSegmentStatusRequested:
		return next == SeasonalTaskSegmentStatusGranted
	case SeasonalTaskSegmentStatusGranted:
		return next == SeasonalTaskSegmentStatusRevoked || next == SeasonalTaskSegmentStatusExpired
	case SeasonalTaskSegmentStatusRevoked:
		switch next {
		case SeasonalTaskSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalTaskSegment) MoveTo(next SeasonalTaskSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal task segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalTaskSegment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *SeasonalTaskSegment) NetExposure() float64 {
	return math.Round((s.FloorValue-float64(s.WindowDays))*100) / 100
}

func (s *SeasonalTaskSegment) Copy() *SeasonalTaskSegment {
	return &SeasonalTaskSegment{
		Code:       s.Code,
		Label:      s.Label,
		Source:     s.Source,
		FloorValue: s.FloorValue,
		WindowDays: s.WindowDays,
		Status:     s.Status,
	}
}

func (s *SeasonalTaskSegment) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSeasonalTaskSegment starts a seasonal task segment in status requested.
func NewSeasonalTaskSegment(code string, label string) *SeasonalTaskSegment {
	return &SeasonalTaskSegment{
		Code:       code,
		Label:      label,
		Source:     "",
		FloorValue: 0.0,
		WindowDays: 0,
		Status:     SeasonalTaskSegmentStatusRequested,
	}
}

// SeasonalTaskSegmentRule is a rule a seasonal task segment must pass. Check returns its problems, or none.
type SeasonalTaskSegmentRule interface {
	Check(item *SeasonalTaskSegment) []string
}

type SeasonalTaskSegmentCodePrefixRule struct {
	Prefix string
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentCodePrefixRule)(nil)

func (s *SeasonalTaskSegmentCodePrefixRule) Check(item *SeasonalTaskSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalTaskSegmentFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentFloorValueRangeRule)(nil)

func (s *SeasonalTaskSegmentFloorValueRangeRule) Check(item *SeasonalTaskSegment) []string {
	value := item.FloorValue
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalTaskSegmentLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentLabelLengthRule)(nil)

func (s *SeasonalTaskSegmentLabelLengthRule) Check(item *SeasonalTaskSegment) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalTaskSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentAllowedCodeRule)(nil)

func (s *SeasonalTaskSegmentAllowedCodeRule) Check(item *SeasonalTaskSegment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type SeasonalTaskSegmentWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentWindowDaysRangeRule)(nil)

func (s *SeasonalTaskSegmentWindowDaysRangeRule) Check(item *SeasonalTaskSegment) []string {
	value := item.WindowDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalTaskSegmentRequiredSourceRule struct {
	Message string
}

var _ SeasonalTaskSegmentRule = (*SeasonalTaskSegmentRequiredSourceRule)(nil)

func (s *SeasonalTaskSegmentRequiredSourceRule) Check(item *SeasonalTaskSegment) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalTaskSegmentValidator runs every rule of a seasonal task segment.
type SeasonalTaskSegmentValidator struct {
	Rules []SeasonalTaskSegmentRule
}

func (s *SeasonalTaskSegmentValidator) Validate(item *SeasonalTaskSegment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalTaskSegmentValidator) RequireValid(item *SeasonalTaskSegment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalTaskSegmentValidator) ValidateAll(items []*SeasonalTaskSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalTaskSegmentValidator() *SeasonalTaskSegmentValidator {
	return &SeasonalTaskSegmentValidator{
		Rules: []SeasonalTaskSegmentRule{
			&SeasonalTaskSegmentCodePrefixRule{Prefix: "Q"},
			&SeasonalTaskSegmentFloorValueRangeRule{Min: 3.4, Max: 1968.8},
			&SeasonalTaskSegmentLabelLengthRule{MaxLength: 255},
			&SeasonalTaskSegmentAllowedCodeRule{Allowed: []string{"pending"}},
			&SeasonalTaskSegmentWindowDaysRangeRule{Min: 16, Max: 86400},
			&SeasonalTaskSegmentRequiredSourceRule{Message: "seasonal task segment needs this field"},
		},
	}
}

// SeasonalTaskSegmentStore keeps seasonal task segments by code.
type SeasonalTaskSegmentStore interface {
	Find(code string) (*SeasonalTaskSegment, bool)
	Save(item *SeasonalTaskSegment)
	Remove(code string) bool
	List() []*SeasonalTaskSegment
}

// MemorySeasonalTaskSegmentStore keeps records in memory, in the order they were first saved.
type MemorySeasonalTaskSegmentStore struct {
	Items map[string]*SeasonalTaskSegment
	Order []string
}

var _ SeasonalTaskSegmentStore = (*MemorySeasonalTaskSegmentStore)(nil)

func (m *MemorySeasonalTaskSegmentStore) Find(code string) (*SeasonalTaskSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalTaskSegmentStore) Save(item *SeasonalTaskSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalTaskSegmentStore) Remove(code string) bool {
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

func (m *MemorySeasonalTaskSegmentStore) List() []*SeasonalTaskSegment {
	out := []*SeasonalTaskSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalTaskSegmentStore() SeasonalTaskSegmentStore {
	return &MemorySeasonalTaskSegmentStore{Items: map[string]*SeasonalTaskSegment{}, Order: []string{}}
}

// CachedSeasonalTaskSegmentStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalTaskSegmentStore struct {
	Inner  SeasonalTaskSegmentStore
	Cache  *cache.TTLCache[*SeasonalTaskSegment]
	Hits   int
	Misses int
}

var _ SeasonalTaskSegmentStore = (*CachedSeasonalTaskSegmentStore)(nil)

func (c *CachedSeasonalTaskSegmentStore) Find(code string) (*SeasonalTaskSegment, bool) {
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

func (c *CachedSeasonalTaskSegmentStore) Save(item *SeasonalTaskSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalTaskSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalTaskSegmentStore) List() []*SeasonalTaskSegment {
	return c.Inner.List()
}

func NewCachedSeasonalTaskSegmentStore(inner SeasonalTaskSegmentStore, ttl int, clockValue clock.Clock) SeasonalTaskSegmentStore {
	return &CachedSeasonalTaskSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalTaskSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalTaskSegmentQuery selects seasonal task segments. Empty fields match all.
type SeasonalTaskSegmentQuery struct {
	Source        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *SeasonalTaskSegmentQuery) Matches(item *SeasonalTaskSegment) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.WindowDays < s.MinWindowDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalTaskSegmentQuery) Apply(items []*SeasonalTaskSegment) []*SeasonalTaskSegment {
	matched := collections.Filter(items, func(candidate *SeasonalTaskSegment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalTaskSegments(store SeasonalTaskSegmentStore, query *SeasonalTaskSegmentQuery) []*SeasonalTaskSegment {
	return query.Apply(store.List())
}

// SeasonalTaskSegmentAdjuster is one step of the seasonal task segment calculation.
type SeasonalTaskSegmentAdjuster interface {
	Describe() string
	Adjust(item *SeasonalTaskSegment, value float64) float64
}

type PercentSeasonalTaskSegmentAdjuster struct {
	Percent float64
}

var _ SeasonalTaskSegmentAdjuster = (*PercentSeasonalTaskSegmentAdjuster)(nil)

func (p *PercentSeasonalTaskSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalTaskSegmentAdjuster) Adjust(item *SeasonalTaskSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SeasonalTaskSegmentFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalTaskSegmentAdjuster = (*SeasonalTaskSegmentFloorValueOffsetAdjuster)(nil)

func (s *SeasonalTaskSegmentFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *SeasonalTaskSegmentFloorValueOffsetAdjuster) Adjust(item *SeasonalTaskSegment, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type TieredSeasonalTaskSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalTaskSegmentAdjuster = (*TieredSeasonalTaskSegmentAdjuster)(nil)

func (tstsa *TieredSeasonalTaskSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstsa.Bounds))
}

func (tstsa *TieredSeasonalTaskSegmentAdjuster) Adjust(item *SeasonalTaskSegment, value float64) float64 {
	for index := range len(tstsa.Bounds) {
		if value <= tstsa.Bounds[index] && index < len(tstsa.Rates) {
			return value * tstsa.Rates[index]
		}
	}
	return value
}

type CapSeasonalTaskSegmentAdjuster struct {
	Cap float64
}

var _ SeasonalTaskSegmentAdjuster = (*CapSeasonalTaskSegmentAdjuster)(nil)

func (c *CapSeasonalTaskSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalTaskSegmentAdjuster) Adjust(item *SeasonalTaskSegment, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSeasonalTaskSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalTaskSegmentAdjuster = (*FlaggedSeasonalTaskSegmentAdjuster)(nil)

func (f *FlaggedSeasonalTaskSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalTaskSegmentAdjuster) Adjust(item *SeasonalTaskSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SeasonalTaskSegmentEngine runs the seasonal task segment steps in order and keeps a trace of each.
type SeasonalTaskSegmentEngine struct {
	Steps   []SeasonalTaskSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalTaskSegmentEngine) Run(item *SeasonalTaskSegment) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalTaskSegmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalTaskSegmentEngine) EvaluateAll(items []*SeasonalTaskSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSeasonalTaskSegmentEngine(flagsValue *flags.Registry) *SeasonalTaskSegmentEngine {
	return &SeasonalTaskSegmentEngine{
		Steps: []SeasonalTaskSegmentAdjuster{
			&PercentSeasonalTaskSegmentAdjuster{Percent: 12.0},
			&SeasonalTaskSegmentFloorValueOffsetAdjuster{Weight: 1.43},
			&TieredSeasonalTaskSegmentAdjuster{
				Bounds: []float64{1612.0, 7978.0, 9784.0},
				Rates:  []float64{0.94, 1.17, 1.05},
			},
			&CapSeasonalTaskSegmentAdjuster{Cap: 46718.0},
			&FlaggedSeasonalTaskSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-task-segment-capped",
				Percent: 7.1,
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 26003.5,
	}
}

// ProbeSeasonalTaskSegment runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalTaskSegment() int {
	policy := retry.DefaultPolicy("seasonal-task-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySeasonalTaskSegment names the band a seasonal task segment score falls in.
func ClassifySeasonalTaskSegment(score float64) string {
	if score < 6.3 {
		return "minimal"
	}
	if score < 33.2 {
		return "critical"
	}
	if score < 55.3 {
		return "watch"
	}
	if score < 70.7 {
		return "elevated"
	}
	return "high"
}

func SeasonalTaskSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeSeasonalTaskSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
