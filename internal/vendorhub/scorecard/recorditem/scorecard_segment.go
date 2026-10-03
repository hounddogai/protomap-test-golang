package recorditem

import (
	"fmt"
	"math"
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

// ScorecardSegmentStatus where a scorecard segment is in its life cycle.
type ScorecardSegmentStatus string

const (
	ScorecardSegmentStatusIdle     ScorecardSegmentStatus = "idle"
	ScorecardSegmentStatusWarming  ScorecardSegmentStatus = "warming"
	ScorecardSegmentStatusReady    ScorecardSegmentStatus = "ready"
	ScorecardSegmentStatusDraining ScorecardSegmentStatus = "draining"
	ScorecardSegmentStatusStopped  ScorecardSegmentStatus = "stopped"
)

// ScorecardSegment is the record of a scorecard segment and its current status.
type ScorecardSegment struct {
	Code         string
	Title        string
	Revision     int
	Summary      string
	Discount     float64
	ContactEmail string
	Status       ScorecardSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardSegment) IsTerminal() bool {
	switch s.Status {
	case ScorecardSegmentStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardSegment) CanMoveTo(next ScorecardSegmentStatus) bool {
	switch s.Status {
	case ScorecardSegmentStatusIdle:
		switch next {
		case ScorecardSegmentStatusStopped:
			return true
		}
		return false
	case ScorecardSegmentStatusWarming:
		return next == ScorecardSegmentStatusDraining
	case ScorecardSegmentStatusReady:
		return next == ScorecardSegmentStatusStopped
	case ScorecardSegmentStatusDraining:
		return next == ScorecardSegmentStatusStopped
	}
	return false
}

func (s *ScorecardSegment) MoveTo(next ScorecardSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ScorecardSegment) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScorecardSegment) WeightedExposure() float64 {
	return math.Round((s.Discount+float64(s.Revision))*100) / 100
}

func (s *ScorecardSegment) Copy() *ScorecardSegment {
	return &ScorecardSegment{
		Code:         s.Code,
		Title:        s.Title,
		Revision:     s.Revision,
		Summary:      s.Summary,
		Discount:     s.Discount,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *ScorecardSegment) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScorecardSegment starts a scorecard segment in status idle.
func NewScorecardSegment(code string, title string) *ScorecardSegment {
	return &ScorecardSegment{
		Code:         code,
		Title:        title,
		Revision:     0,
		Summary:      "",
		Discount:     0.0,
		ContactEmail: "",
		Status:       ScorecardSegmentStatusIdle,
	}
}

// ScorecardSegmentRule is a rule a scorecard segment must pass. Check returns its problems, or none.
type ScorecardSegmentRule interface {
	Check(item *ScorecardSegment) []string
}

type ScorecardSegmentCodePrefixRule struct {
	Prefix string
}

var _ ScorecardSegmentRule = (*ScorecardSegmentCodePrefixRule)(nil)

func (s *ScorecardSegmentCodePrefixRule) Check(item *ScorecardSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardSegmentRequiredTitleRule struct {
	Message string
}

var _ ScorecardSegmentRule = (*ScorecardSegmentRequiredTitleRule)(nil)

func (s *ScorecardSegmentRequiredTitleRule) Check(item *ScorecardSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardSegmentSummaryLengthRule struct {
	MaxLength int
}

var _ ScorecardSegmentRule = (*ScorecardSegmentSummaryLengthRule)(nil)

func (s *ScorecardSegmentSummaryLengthRule) Check(item *ScorecardSegment) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardSegmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardSegmentRule = (*ScorecardSegmentDiscountRangeRule)(nil)

func (s *ScorecardSegmentDiscountRangeRule) Check(item *ScorecardSegment) []string {
	value := item.Discount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ScorecardSegmentValidator runs every rule of a scorecard segment.
type ScorecardSegmentValidator struct {
	Rules []ScorecardSegmentRule
}

func (s *ScorecardSegmentValidator) Validate(item *ScorecardSegment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardSegmentValidator) RequireValid(item *ScorecardSegment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardSegmentValidator) ValidateAll(items []*ScorecardSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardSegmentValidator() *ScorecardSegmentValidator {
	return &ScorecardSegmentValidator{
		Rules: []ScorecardSegmentRule{
			&ScorecardSegmentCodePrefixRule{Prefix: "REF"},
			&ScorecardSegmentRequiredTitleRule{Message: "scorecard segment needs an entry"},
			&ScorecardSegmentSummaryLengthRule{MaxLength: 255},
			&ScorecardSegmentDiscountRangeRule{Min: 5.3, Max: 1534.8},
		},
	}
}

// ScorecardSegmentStore keeps scorecard segments by code.
type ScorecardSegmentStore interface {
	Find(code string) (*ScorecardSegment, bool)
	Save(item *ScorecardSegment)
	Remove(code string) bool
	List() []*ScorecardSegment
}

// MemoryScorecardSegmentStore keeps records in memory, in the order they were first saved.
type MemoryScorecardSegmentStore struct {
	Items map[string]*ScorecardSegment
	Order []string
}

var _ ScorecardSegmentStore = (*MemoryScorecardSegmentStore)(nil)

func (m *MemoryScorecardSegmentStore) Find(code string) (*ScorecardSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardSegmentStore) Save(item *ScorecardSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardSegmentStore) Remove(code string) bool {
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

func (m *MemoryScorecardSegmentStore) List() []*ScorecardSegment {
	out := []*ScorecardSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardSegmentStore() ScorecardSegmentStore {
	return &MemoryScorecardSegmentStore{Items: map[string]*ScorecardSegment{}, Order: []string{}}
}

// CachedScorecardSegmentStore serves reads from a short-lived cache in front of another store.
type CachedScorecardSegmentStore struct {
	Inner  ScorecardSegmentStore
	Cache  *cache.TTLCache[*ScorecardSegment]
	Hits   int
	Misses int
}

var _ ScorecardSegmentStore = (*CachedScorecardSegmentStore)(nil)

func (c *CachedScorecardSegmentStore) Find(code string) (*ScorecardSegment, bool) {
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

func (c *CachedScorecardSegmentStore) Save(item *ScorecardSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardSegmentStore) List() []*ScorecardSegment {
	return c.Inner.List()
}

func NewCachedScorecardSegmentStore(inner ScorecardSegmentStore, ttl int, clockValue clock.Clock) ScorecardSegmentStore {
	return &CachedScorecardSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardSegmentQuery selects scorecard segments. Empty fields match all.
type ScorecardSegmentQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ScorecardSegmentQuery) Matches(item *ScorecardSegment) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardSegmentQuery) Apply(items []*ScorecardSegment) []*ScorecardSegment {
	matched := collections.Filter(items, func(candidate *ScorecardSegment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardSegments(store ScorecardSegmentStore, query *ScorecardSegmentQuery) []*ScorecardSegment {
	return query.Apply(store.List())
}

// ScorecardSegmentAdjuster is one step of the scorecard segment calculation.
type ScorecardSegmentAdjuster interface {
	Describe() string
	Adjust(item *ScorecardSegment, value float64) float64
}

type PercentScorecardSegmentAdjuster struct {
	Percent float64
}

var _ ScorecardSegmentAdjuster = (*PercentScorecardSegmentAdjuster)(nil)

func (p *PercentScorecardSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardSegmentAdjuster) Adjust(item *ScorecardSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedScorecardSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardSegmentAdjuster = (*FlaggedScorecardSegmentAdjuster)(nil)

func (f *FlaggedScorecardSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardSegmentAdjuster) Adjust(item *ScorecardSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScorecardSegmentDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardSegmentAdjuster = (*ScorecardSegmentDiscountOffsetAdjuster)(nil)

func (s *ScorecardSegmentDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", s.Weight)
}

func (s *ScorecardSegmentDiscountOffsetAdjuster) Adjust(item *ScorecardSegment, value float64) float64 {
	return value + item.Discount*s.Weight
}

type TitleScorecardSegmentAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardSegmentAdjuster = (*TitleScorecardSegmentAdjuster)(nil)

func (tssa *TitleScorecardSegmentAdjuster) Describe() string {
	return "by title"
}

func (tssa *TitleScorecardSegmentAdjuster) Adjust(item *ScorecardSegment, value float64) float64 {
	factor, ok := tssa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScorecardSegmentAdjuster struct {
	Cap float64
}

var _ ScorecardSegmentAdjuster = (*CapScorecardSegmentAdjuster)(nil)

func (c *CapScorecardSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardSegmentAdjuster) Adjust(item *ScorecardSegment, value float64) float64 {
	return min(value, c.Cap)
}

// ScorecardSegmentEngine runs the scorecard segment steps in order and keeps a trace of each.
type ScorecardSegmentEngine struct {
	Steps   []ScorecardSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardSegmentEngine) Evaluate(item *ScorecardSegment) float64 {
	current := item.WeightedExposure()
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

func (s *ScorecardSegmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardSegmentEngine) EvaluateAll(items []*ScorecardSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardSegmentEngine(flagsValue *flags.Registry) *ScorecardSegmentEngine {
	return &ScorecardSegmentEngine{
		Steps: []ScorecardSegmentAdjuster{
			&PercentScorecardSegmentAdjuster{Percent: 6.2},
			&FlaggedScorecardSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-segment-rolling",
				Percent: -7.9,
			},
			&ScorecardSegmentDiscountOffsetAdjuster{Weight: 1.94},
			&TitleScorecardSegmentAdjuster{Factors: map[string]float64{"online": 1.32}},
			&CapScorecardSegmentAdjuster{Cap: 3023.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 67991.7,
	}
}

// ScorecardSegmentView how screens and exports show a scorecard segment.
type ScorecardSegmentView struct {
	Code             string
	Title            string
	Revision         string
	Summary          string
	Discount         string
	ContactEmailText string
	StatusLabel      string
}

func ToScorecardSegmentView(item *ScorecardSegment) *ScorecardSegmentView {
	return &ScorecardSegmentView{
		Code:             item.Code,
		Title:            text.Truncate(item.Title, 40),
		Revision:         strconv.Itoa(item.Revision),
		Summary:          item.Summary,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardSegmentViews(items []*ScorecardSegment) []*ScorecardSegmentView {
	views := []*ScorecardSegmentView{}
	for _, item := range items {
		views = append(views, ToScorecardSegmentView(item))
	}
	return views
}

func SumScorecardSegmentView(view *ScorecardSegmentView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedRevision) + parsedDiscount, nil
}

func ScorecardSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ScorecardSegmentBudgetFit counts how many amounts fit in a budget of 27674.0, in order.
func ScorecardSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27674.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeScorecardSegmentCode puts a scorecard segment code in its canonical SS- form.
func NormalizeScorecardSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyScorecardSegment names the band a scorecard segment score falls in.
func ClassifyScorecardSegment(score float64) string {
	if score < 15.5 {
		return "critical"
	}
	if score < 53.9 {
		return "minimal"
	}
	return "low"
}
