package recorditem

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

// ScorecardReviewStatus where a scorecard review is in its life cycle.
type ScorecardReviewStatus string

const (
	ScorecardReviewStatusPlanned    ScorecardReviewStatus = "planned"
	ScorecardReviewStatusScheduled  ScorecardReviewStatus = "scheduled"
	ScorecardReviewStatusInProgress ScorecardReviewStatus = "in_progress"
	ScorecardReviewStatusCompleted  ScorecardReviewStatus = "completed"
	ScorecardReviewStatusCancelled  ScorecardReviewStatus = "cancelled"
)

// ScorecardReview is a scorecard review. Its code is unique within a tenant.
type ScorecardReview struct {
	Code       string
	Label      string
	Category   string
	TaxCode    string
	Phone      string
	Cost       float64
	Attributes map[string]string
	Attempts   int
	Segment    string
	Checksum   string
	BasketSize int
	Status     ScorecardReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardReview) IsTerminal() bool {
	switch s.Status {
	case ScorecardReviewStatusCancelled:
		return true
	}
	return false
}

func (s *ScorecardReview) CanMoveTo(next ScorecardReviewStatus) bool {
	switch s.Status {
	case ScorecardReviewStatusPlanned:
		switch next {
		case ScorecardReviewStatusScheduled, ScorecardReviewStatusCompleted:
			return true
		}
		return false
	case ScorecardReviewStatusScheduled:
		return next == ScorecardReviewStatusCancelled
	case ScorecardReviewStatusInProgress:
		switch next {
		case ScorecardReviewStatusCancelled:
			return true
		}
		return false
	case ScorecardReviewStatusCompleted:
		switch next {
		case ScorecardReviewStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardReview) MoveTo(next ScorecardReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardReview) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScorecardReview) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScorecardReview) WeightedExposure() float64 {
	return math.Round((float64(s.BasketSize)+s.Cost)*100) / 100
}

func (s *ScorecardReview) Copy() *ScorecardReview {
	return &ScorecardReview{
		Code:       s.Code,
		Label:      s.Label,
		Category:   s.Category,
		TaxCode:    s.TaxCode,
		Phone:      s.Phone,
		Cost:       s.Cost,
		Attributes: s.Attributes,
		Attempts:   s.Attempts,
		Segment:    s.Segment,
		Checksum:   s.Checksum,
		BasketSize: s.BasketSize,
		Status:     s.Status,
	}
}

func (s *ScorecardReview) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardReview starts a scorecard review in status planned.
func NewScorecardReview(code string, label string) *ScorecardReview {
	return &ScorecardReview{
		Code:       code,
		Label:      label,
		Category:   "",
		TaxCode:    "",
		Phone:      "",
		Cost:       0.0,
		Attributes: map[string]string{},
		Attempts:   0,
		Segment:    "",
		Checksum:   "",
		BasketSize: 0,
		Status:     ScorecardReviewStatusPlanned,
	}
}

// ScorecardReviewRule is a rule a scorecard review must pass. Check returns its problems, or none.
type ScorecardReviewRule interface {
	Check(item *ScorecardReview) []string
}

type ScorecardReviewTaxCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardReviewRule = (*ScorecardReviewTaxCodeLengthRule)(nil)

func (s *ScorecardReviewTaxCodeLengthRule) Check(item *ScorecardReview) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardReviewAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ScorecardReviewRule = (*ScorecardReviewAttemptsRangeRule)(nil)

func (s *ScorecardReviewAttemptsRangeRule) Check(item *ScorecardReview) []string {
	value := item.Attempts
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardReviewAllowedSegmentRule struct {
	Allowed []string
}

var _ ScorecardReviewRule = (*ScorecardReviewAllowedSegmentRule)(nil)

func (s *ScorecardReviewAllowedSegmentRule) Check(item *ScorecardReview) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is too long", item.Segment)}
	}
	return []string{}
}

type ScorecardReviewLabelLengthRule struct {
	MaxLength int
}

var _ ScorecardReviewRule = (*ScorecardReviewLabelLengthRule)(nil)

func (s *ScorecardReviewLabelLengthRule) Check(item *ScorecardReview) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardReviewValidator runs every rule of a scorecard review.
type ScorecardReviewValidator struct {
	Rules []ScorecardReviewRule
}

func (s *ScorecardReviewValidator) Validate(item *ScorecardReview) []string {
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

func (s *ScorecardReviewValidator) RequireValid(item *ScorecardReview) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardReviewValidator) ValidateAll(items []*ScorecardReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardReviewValidator() *ScorecardReviewValidator {
	return &ScorecardReviewValidator{
		Rules: []ScorecardReviewRule{
			&ScorecardReviewTaxCodeLengthRule{MaxLength: 86400},
			&ScorecardReviewAttemptsRangeRule{Min: 64, Max: 3600},
			&ScorecardReviewAllowedSegmentRule{Allowed: []string{"tiered", "rolling", "default"}},
			&ScorecardReviewLabelLengthRule{MaxLength: 64},
		},
	}
}

// ScorecardReviewStore keeps scorecard reviews by code.
type ScorecardReviewStore interface {
	Find(code string) (*ScorecardReview, bool)
	Save(item *ScorecardReview)
	Remove(code string) bool
	List() []*ScorecardReview
}

// MemoryScorecardReviewStore keeps records in memory, in the order they were first saved.
type MemoryScorecardReviewStore struct {
	Items map[string]*ScorecardReview
	Order []string
}

var _ ScorecardReviewStore = (*MemoryScorecardReviewStore)(nil)

func (m *MemoryScorecardReviewStore) Find(code string) (*ScorecardReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardReviewStore) Save(item *ScorecardReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardReviewStore) Remove(code string) bool {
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

func (m *MemoryScorecardReviewStore) List() []*ScorecardReview {
	out := []*ScorecardReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardReviewStore() ScorecardReviewStore {
	return &MemoryScorecardReviewStore{Items: map[string]*ScorecardReview{}, Order: []string{}}
}

// CachedScorecardReviewStore serves reads from a short-lived cache in front of another store.
type CachedScorecardReviewStore struct {
	Inner  ScorecardReviewStore
	Cache  *cache.TTLCache[*ScorecardReview]
	Hits   int
	Misses int
}

var _ ScorecardReviewStore = (*CachedScorecardReviewStore)(nil)

func (c *CachedScorecardReviewStore) Find(code string) (*ScorecardReview, bool) {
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

func (c *CachedScorecardReviewStore) Save(item *ScorecardReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardReviewStore) List() []*ScorecardReview {
	return c.Inner.List()
}

func NewCachedScorecardReviewStore(inner ScorecardReviewStore, ttl int, clockValue clock.Clock) ScorecardReviewStore {
	return &CachedScorecardReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardReviewQuery selects scorecard reviews. Empty fields match all.
type ScorecardReviewQuery struct {
	Category string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *ScorecardReviewQuery) Matches(item *ScorecardReview) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardReviewQuery) Apply(items []*ScorecardReview) []*ScorecardReview {
	matched := collections.Filter(items, func(candidate *ScorecardReview) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardReviews(store ScorecardReviewStore, query *ScorecardReviewQuery) []*ScorecardReview {
	return query.Apply(store.List())
}

// ScorecardReviewFactor is one step of the scorecard review calculation.
type ScorecardReviewFactor interface {
	Describe() string
	Adjust(item *ScorecardReview, value float64) float64
}

type RoundingScorecardReviewAdjuster struct {
	Step float64
}

var _ ScorecardReviewFactor = (*RoundingScorecardReviewAdjuster)(nil)

func (r *RoundingScorecardReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardReviewAdjuster) Adjust(item *ScorecardReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryScorecardReviewAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardReviewFactor = (*CategoryScorecardReviewAdjuster)(nil)

func (c *CategoryScorecardReviewAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryScorecardReviewAdjuster) Adjust(item *ScorecardReview, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ScorecardReviewAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardReviewFactor = (*ScorecardReviewAttemptsOffsetAdjuster)(nil)

func (s *ScorecardReviewAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", s.Weight)
}

func (s *ScorecardReviewAttemptsOffsetAdjuster) Adjust(item *ScorecardReview, value float64) float64 {
	return value + float64(item.Attempts)*s.Weight
}

type CapScorecardReviewAdjuster struct {
	Cap float64
}

var _ ScorecardReviewFactor = (*CapScorecardReviewAdjuster)(nil)

func (c *CapScorecardReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardReviewAdjuster) Adjust(item *ScorecardReview, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScorecardReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardReviewFactor = (*FlaggedScorecardReviewAdjuster)(nil)

func (f *FlaggedScorecardReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardReviewAdjuster) Adjust(item *ScorecardReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScorecardReviewEngine runs the scorecard review steps in order and keeps a trace of each.
type ScorecardReviewEngine struct {
	Steps   []ScorecardReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardReviewEngine) Run(item *ScorecardReview) float64 {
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

func (s *ScorecardReviewEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardReviewEngine) EvaluateAll(items []*ScorecardReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardReviewEngine(flagsValue *flags.Registry) *ScorecardReviewEngine {
	return &ScorecardReviewEngine{
		Steps: []ScorecardReviewFactor{
			&RoundingScorecardReviewAdjuster{Step: 0.5},
			&CategoryScorecardReviewAdjuster{Factors: map[string]float64{"central": 0.87}},
			&ScorecardReviewAttemptsOffsetAdjuster{Weight: 0.3},
			&CapScorecardReviewAdjuster{Cap: 2923.0},
			&FlaggedScorecardReviewAdjuster{Flags: flagsValue, Flag: "scorecard-review-default", Percent: 3.7},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 98490.6,
	}
}

// ScorecardReviewWorkflow moves scorecard reviews through their life cycle and keeps a journal of what it
// did.
type ScorecardReviewWorkflow struct {
	Store     ScorecardReviewStore
	Validator *ScorecardReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardReviewEngine
}

func (s *ScorecardReviewWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardReviewWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard review %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardReviewStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *ScorecardReviewWorkflow) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard review %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardReviewStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *ScorecardReviewWorkflow) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard review %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardReviewWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScorecardReviewWorkflow(store ScorecardReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScorecardReviewWorkflow {
	return &ScorecardReviewWorkflow{
		Store:     store,
		Validator: DefaultScorecardReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardReviewEngine(flagsValue),
	}
}

// NormalizeScorecardReviewCode puts a scorecard review code in its canonical SR- form.
func NormalizeScorecardReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyScorecardReview names the band a scorecard review score falls in.
func ClassifyScorecardReview(score float64) string {
	if score < 10.3 {
		return "elevated"
	}
	if score < 46.1 {
		return "critical"
	}
	if score < 81.1 {
		return "watch"
	}
	if score < 92.4 {
		return "ok"
	}
	return "low"
}

func ScorecardReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
