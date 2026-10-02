package agreement

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementMilestoneStatus where a settlement milestone is in its life cycle.
type SettlementMilestoneStatus string

const (
	SettlementMilestoneStatusPlanned    SettlementMilestoneStatus = "planned"
	SettlementMilestoneStatusScheduled  SettlementMilestoneStatus = "scheduled"
	SettlementMilestoneStatusInProgress SettlementMilestoneStatus = "in_progress"
	SettlementMilestoneStatusCompleted  SettlementMilestoneStatus = "completed"
	SettlementMilestoneStatusCancelled  SettlementMilestoneStatus = "cancelled"
)

// SettlementMilestone is the record of a settlement milestone and its current status.
type SettlementMilestone struct {
	Code       string
	Title      string
	Attributes map[string]string
	Segment    string
	Reviewer   string
	Timezone   string
	SKU        string
	Score      float64
	Status     SettlementMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementMilestone) IsTerminal() bool {
	switch s.Status {
	case SettlementMilestoneStatusCancelled:
		return true
	}
	return false
}

func (s *SettlementMilestone) CanMoveTo(next SettlementMilestoneStatus) bool {
	switch s.Status {
	case SettlementMilestoneStatusPlanned:
		return next == SettlementMilestoneStatusScheduled
	case SettlementMilestoneStatusScheduled:
		return next == SettlementMilestoneStatusInProgress
	case SettlementMilestoneStatusInProgress:
		return next == SettlementMilestoneStatusCompleted || next == SettlementMilestoneStatusCancelled
	case SettlementMilestoneStatusCompleted:
		return next == SettlementMilestoneStatusCancelled
	}
	return false
}

func (s *SettlementMilestone) MoveTo(next SettlementMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementMilestone) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *SettlementMilestone) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SettlementMilestone) MeasuredValue() float64 {
	return s.Score
}

func (s *SettlementMilestone) Copy() *SettlementMilestone {
	return &SettlementMilestone{
		Code:       s.Code,
		Title:      s.Title,
		Attributes: s.Attributes,
		Segment:    s.Segment,
		Reviewer:   s.Reviewer,
		Timezone:   s.Timezone,
		SKU:        s.SKU,
		Score:      s.Score,
		Status:     s.Status,
	}
}

func (s *SettlementMilestone) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSettlementMilestone starts a settlement milestone in status planned.
func NewSettlementMilestone(code string, title string) *SettlementMilestone {
	return &SettlementMilestone{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		Segment:    "",
		Reviewer:   "",
		Timezone:   "",
		SKU:        "",
		Score:      0.0,
		Status:     SettlementMilestoneStatusPlanned,
	}
}

// SettlementMilestoneRule is a rule a settlement milestone must pass. Check returns its problems, or none.
type SettlementMilestoneRule interface {
	Check(item *SettlementMilestone) []string
}

type SettlementMilestoneReviewerLengthRule struct {
	MaxLength int
}

var _ SettlementMilestoneRule = (*SettlementMilestoneReviewerLengthRule)(nil)

func (s *SettlementMilestoneReviewerLengthRule) Check(item *SettlementMilestone) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementMilestoneRequiredCodeRule struct {
	Message string
}

var _ SettlementMilestoneRule = (*SettlementMilestoneRequiredCodeRule)(nil)

func (s *SettlementMilestoneRequiredCodeRule) Check(item *SettlementMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementMilestoneAllowedSKURule struct {
	Allowed []string
}

var _ SettlementMilestoneRule = (*SettlementMilestoneAllowedSKURule)(nil)

func (s *SettlementMilestoneAllowedSKURule) Check(item *SettlementMilestone) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is above maximum", item.SKU)}
	}
	return []string{}
}

type SettlementMilestoneRequiredSegmentRule struct {
	Message string
}

var _ SettlementMilestoneRule = (*SettlementMilestoneRequiredSegmentRule)(nil)

func (s *SettlementMilestoneRequiredSegmentRule) Check(item *SettlementMilestone) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ SettlementMilestoneRule = (*SettlementMilestoneTitleLengthRule)(nil)

func (s *SettlementMilestoneTitleLengthRule) Check(item *SettlementMilestone) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementMilestoneScoreRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementMilestoneRule = (*SettlementMilestoneScoreRangeRule)(nil)

func (s *SettlementMilestoneScoreRangeRule) Check(item *SettlementMilestone) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementMilestoneValidator runs every rule of a settlement milestone.
type SettlementMilestoneValidator struct {
	Rules []SettlementMilestoneRule
}

func (s *SettlementMilestoneValidator) Validate(item *SettlementMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementMilestoneValidator) RequireValid(item *SettlementMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementMilestoneValidator) ValidateAll(items []*SettlementMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementMilestoneValidator() *SettlementMilestoneValidator {
	return &SettlementMilestoneValidator{
		Rules: []SettlementMilestoneRule{
			&SettlementMilestoneReviewerLengthRule{MaxLength: 86400},
			&SettlementMilestoneRequiredCodeRule{Message: "settlement milestone needs this field"},
			&SettlementMilestoneAllowedSKURule{Allowed: []string{}},
			&SettlementMilestoneRequiredSegmentRule{Message: "settlement milestone needs an entry"},
			&SettlementMilestoneTitleLengthRule{MaxLength: 86400},
			&SettlementMilestoneScoreRangeRule{Min: 2.5, Max: 935.1},
		},
	}
}

// SettlementMilestoneStore keeps settlement milestones by code.
type SettlementMilestoneStore interface {
	Find(code string) (*SettlementMilestone, bool)
	Save(item *SettlementMilestone)
	Remove(code string) bool
	List() []*SettlementMilestone
}

// MemorySettlementMilestoneStore keeps records in memory, in the order they were first saved.
type MemorySettlementMilestoneStore struct {
	Items map[string]*SettlementMilestone
	Order []string
}

var _ SettlementMilestoneStore = (*MemorySettlementMilestoneStore)(nil)

func (m *MemorySettlementMilestoneStore) Find(code string) (*SettlementMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementMilestoneStore) Save(item *SettlementMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementMilestoneStore) Remove(code string) bool {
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

func (m *MemorySettlementMilestoneStore) List() []*SettlementMilestone {
	out := []*SettlementMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementMilestoneStore() SettlementMilestoneStore {
	return &MemorySettlementMilestoneStore{Items: map[string]*SettlementMilestone{}, Order: []string{}}
}

// CachedSettlementMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedSettlementMilestoneStore struct {
	Inner  SettlementMilestoneStore
	Cache  *cache.TTLCache[*SettlementMilestone]
	Hits   int
	Misses int
}

var _ SettlementMilestoneStore = (*CachedSettlementMilestoneStore)(nil)

func (c *CachedSettlementMilestoneStore) Find(code string) (*SettlementMilestone, bool) {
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

func (c *CachedSettlementMilestoneStore) Save(item *SettlementMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementMilestoneStore) List() []*SettlementMilestone {
	return c.Inner.List()
}

func NewCachedSettlementMilestoneStore(inner SettlementMilestoneStore, ttl int, clockValue clock.Clock) SettlementMilestoneStore {
	return &CachedSettlementMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementMilestoneQuery selects settlement milestones. Empty fields match all.
type SettlementMilestoneQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *SettlementMilestoneQuery) Matches(item *SettlementMilestone) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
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

func (s *SettlementMilestoneQuery) Apply(items []*SettlementMilestone) []*SettlementMilestone {
	matched := collections.Filter(items, func(candidate *SettlementMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementMilestones(store SettlementMilestoneStore, query *SettlementMilestoneQuery) []*SettlementMilestone {
	return query.Apply(store.List())
}

// SettlementMilestoneModifier is one step of the settlement milestone calculation.
type SettlementMilestoneModifier interface {
	Describe() string
	Adjust(item *SettlementMilestone, value float64) float64
}

type TieredSettlementMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementMilestoneModifier = (*TieredSettlementMilestoneAdjuster)(nil)

func (tsma *TieredSettlementMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredSettlementMilestoneAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

type CapSettlementMilestoneAdjuster struct {
	Cap float64
}

var _ SettlementMilestoneModifier = (*CapSettlementMilestoneAdjuster)(nil)

func (c *CapSettlementMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementMilestoneAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSettlementMilestoneAdjuster struct {
	Step float64
}

var _ SettlementMilestoneModifier = (*RoundingSettlementMilestoneAdjuster)(nil)

func (r *RoundingSettlementMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementMilestoneAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentSettlementMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ SettlementMilestoneModifier = (*SegmentSettlementMilestoneAdjuster)(nil)

func (s *SegmentSettlementMilestoneAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentSettlementMilestoneAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSettlementMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementMilestoneModifier = (*FlaggedSettlementMilestoneAdjuster)(nil)

func (f *FlaggedSettlementMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementMilestoneAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SettlementMilestoneScoreOffsetAdjuster struct {
	Weight float64
}

var _ SettlementMilestoneModifier = (*SettlementMilestoneScoreOffsetAdjuster)(nil)

func (s *SettlementMilestoneScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *SettlementMilestoneScoreOffsetAdjuster) Adjust(item *SettlementMilestone, value float64) float64 {
	return value + item.Score*s.Weight
}

// SettlementMilestoneEngine runs the settlement milestone steps in order and keeps a trace of each.
type SettlementMilestoneEngine struct {
	Steps   []SettlementMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementMilestoneEngine) Run(item *SettlementMilestone) float64 {
	current := item.MeasuredValue()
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

func (s *SettlementMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementMilestoneEngine) EvaluateAll(items []*SettlementMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSettlementMilestoneEngine(flagsValue *flags.Registry) *SettlementMilestoneEngine {
	return &SettlementMilestoneEngine{
		Steps: []SettlementMilestoneModifier{
			&TieredSettlementMilestoneAdjuster{
				Bounds: []float64{857.0, 1660.0, 7693.0, 7818.0},
				Rates:  []float64{1.02, 1.16, 0.95, 0.84},
			},
			&CapSettlementMilestoneAdjuster{Cap: 34969.0},
			&RoundingSettlementMilestoneAdjuster{Step: 0.5},
			&SegmentSettlementMilestoneAdjuster{Factors: map[string]float64{"west": 1.04, "online": 0.99}},
			&FlaggedSettlementMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-milestone-seasonal",
				Percent: -9.8,
			},
			&SettlementMilestoneScoreOffsetAdjuster{Weight: 0.01},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 44575.6,
	}
}

// SettlementMilestoneView how screens and exports show a settlement milestone.
type SettlementMilestoneView struct {
	CodeText    string
	Title       string
	Segment     string
	Reviewer    string
	Timezone    string
	SKU         string
	Score       string
	StatusLabel string
}

func ToSettlementMilestoneView(item *SettlementMilestone) *SettlementMilestoneView {
	return &SettlementMilestoneView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 80),
		Segment:     item.Segment,
		Reviewer:    item.Reviewer,
		Timezone:    item.Timezone,
		SKU:         item.SKU,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementMilestoneViews(items []*SettlementMilestone) []*SettlementMilestoneView {
	views := []*SettlementMilestoneView{}
	for _, item := range items {
		views = append(views, ToSettlementMilestoneView(item))
	}
	return views
}

func SumSettlementMilestoneView(view *SettlementMilestoneView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func SettlementMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func SettlementMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifySettlementMilestone names the band a settlement milestone score falls in.
func ClassifySettlementMilestone(score float64) string {
	if score < 35.9 {
		return "medium"
	}
	if score < 87.5 {
		return "watch"
	}
	return "critical"
}

// NormalizeSettlementMilestoneCode puts a settlement milestone code in its canonical SM- form.
func NormalizeSettlementMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}
