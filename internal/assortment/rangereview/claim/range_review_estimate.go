package claim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewEstimateStatus where a range review estimate is in its life cycle.
type RangeReviewEstimateStatus string

const (
	RangeReviewEstimateStatusOpen     RangeReviewEstimateStatus = "open"
	RangeReviewEstimateStatusInReview RangeReviewEstimateStatus = "in_review"
	RangeReviewEstimateStatusResolved RangeReviewEstimateStatus = "resolved"
	RangeReviewEstimateStatusReopened RangeReviewEstimateStatus = "reopened"
	RangeReviewEstimateStatusArchived RangeReviewEstimateStatus = "archived"
)

// RangeReviewEstimate is a range review estimate as the range review team keeps it.
type RangeReviewEstimate struct {
	Code         string
	Title        string
	ContactEmail string
	Attributes   map[string]string
	Segment      string
	DiscountRate float64
	WindowDays   int
	Threshold    float64
	Status       RangeReviewEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewEstimate) IsTerminal() bool {
	switch r.Status {
	case RangeReviewEstimateStatusArchived:
		return true
	}
	return false
}

func (r *RangeReviewEstimate) CanMoveTo(next RangeReviewEstimateStatus) bool {
	switch r.Status {
	case RangeReviewEstimateStatusOpen:
		switch next {
		case RangeReviewEstimateStatusResolved, RangeReviewEstimateStatusArchived:
			return true
		}
		return false
	case RangeReviewEstimateStatusInReview:
		return next == RangeReviewEstimateStatusReopened
	case RangeReviewEstimateStatusResolved:
		return next == RangeReviewEstimateStatusReopened || next == RangeReviewEstimateStatusArchived
	case RangeReviewEstimateStatusReopened:
		switch next {
		case RangeReviewEstimateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewEstimate) MoveTo(next RangeReviewEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewEstimate) Label() string {
	return fmt.Sprintf("%v %v", "range review estimate", r.Code)
}

func (r *RangeReviewEstimate) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewEstimate) ProjectedExposure() float64 {
	return math.Round(r.Threshold*r.DiscountRate*100) / 100
}

func (r *RangeReviewEstimate) Copy() *RangeReviewEstimate {
	return &RangeReviewEstimate{
		Code:         r.Code,
		Title:        r.Title,
		ContactEmail: r.ContactEmail,
		Attributes:   r.Attributes,
		Segment:      r.Segment,
		DiscountRate: r.DiscountRate,
		WindowDays:   r.WindowDays,
		Threshold:    r.Threshold,
		Status:       r.Status,
	}
}

func (r *RangeReviewEstimate) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRangeReviewEstimate starts a range review estimate in status open.
func NewRangeReviewEstimate(code string, title string) *RangeReviewEstimate {
	return &RangeReviewEstimate{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		Attributes:   map[string]string{},
		Segment:      "",
		DiscountRate: 0.0,
		WindowDays:   0,
		Threshold:    0.0,
		Status:       RangeReviewEstimateStatusOpen,
	}
}

// RangeReviewEstimateRule is a rule a range review estimate must pass. Check returns its problems, or none.
type RangeReviewEstimateRule interface {
	Check(item *RangeReviewEstimate) []string
}

type RangeReviewEstimateCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewEstimateRule = (*RangeReviewEstimateCodePrefixRule)(nil)

func (r *RangeReviewEstimateCodePrefixRule) Check(item *RangeReviewEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewEstimateRequiredContactEmailRule struct {
	Message string
}

var _ RangeReviewEstimateRule = (*RangeReviewEstimateRequiredContactEmailRule)(nil)

func (r *RangeReviewEstimateRequiredContactEmailRule) Check(item *RangeReviewEstimate) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewEstimateDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewEstimateRule = (*RangeReviewEstimateDiscountRateRangeRule)(nil)

func (r *RangeReviewEstimateDiscountRateRangeRule) Check(item *RangeReviewEstimate) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, r.Max))
	}
	return problems
}

// RangeReviewEstimateValidator runs every rule of a range review estimate.
type RangeReviewEstimateValidator struct {
	Rules []RangeReviewEstimateRule
}

func (r *RangeReviewEstimateValidator) Validate(item *RangeReviewEstimate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewEstimateValidator) RequireValid(item *RangeReviewEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewEstimateValidator) ValidateAll(items []*RangeReviewEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewEstimateValidator() *RangeReviewEstimateValidator {
	return &RangeReviewEstimateValidator{
		Rules: []RangeReviewEstimateRule{
			&RangeReviewEstimateCodePrefixRule{Prefix: "OPS"},
			&RangeReviewEstimateRequiredContactEmailRule{Message: "range review estimate needs a value"},
			&RangeReviewEstimateDiscountRateRangeRule{Min: 6.2, Max: 1869.2},
		},
	}
}

// RangeReviewEstimateStore keeps range review estimates by code.
type RangeReviewEstimateStore interface {
	Find(code string) (*RangeReviewEstimate, bool)
	Save(item *RangeReviewEstimate)
	Remove(code string) bool
	List() []*RangeReviewEstimate
}

// MemoryRangeReviewEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewEstimateStore struct {
	Items map[string]*RangeReviewEstimate
	Order []string
}

var _ RangeReviewEstimateStore = (*MemoryRangeReviewEstimateStore)(nil)

func (m *MemoryRangeReviewEstimateStore) Find(code string) (*RangeReviewEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewEstimateStore) Save(item *RangeReviewEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewEstimateStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewEstimateStore) List() []*RangeReviewEstimate {
	out := []*RangeReviewEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewEstimateStore() RangeReviewEstimateStore {
	return &MemoryRangeReviewEstimateStore{Items: map[string]*RangeReviewEstimate{}, Order: []string{}}
}

// CachedRangeReviewEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewEstimateStore struct {
	Inner  RangeReviewEstimateStore
	Cache  *cache.TTLCache[*RangeReviewEstimate]
	Hits   int
	Misses int
}

var _ RangeReviewEstimateStore = (*CachedRangeReviewEstimateStore)(nil)

func (c *CachedRangeReviewEstimateStore) Find(code string) (*RangeReviewEstimate, bool) {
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

func (c *CachedRangeReviewEstimateStore) Save(item *RangeReviewEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewEstimateStore) List() []*RangeReviewEstimate {
	return c.Inner.List()
}

func NewCachedRangeReviewEstimateStore(inner RangeReviewEstimateStore, ttl int, clockValue clock.Clock) RangeReviewEstimateStore {
	return &CachedRangeReviewEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewEstimateQuery selects range review estimates. Empty fields match all.
type RangeReviewEstimateQuery struct {
	Segment      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (r *RangeReviewEstimateQuery) Matches(item *RangeReviewEstimate) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.Threshold < r.MinThreshold {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewEstimateQuery) Apply(items []*RangeReviewEstimate) []*RangeReviewEstimate {
	matched := collections.Filter(items, func(candidate *RangeReviewEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewEstimates(store RangeReviewEstimateStore, query *RangeReviewEstimateQuery) []*RangeReviewEstimate {
	return query.Apply(store.List())
}

// RangeReviewEstimateAdjuster is one step of the range review estimate calculation.
type RangeReviewEstimateAdjuster interface {
	Describe() string
	Adjust(item *RangeReviewEstimate, value float64) float64
}

type RoundingRangeReviewEstimateAdjuster struct {
	Step float64
}

var _ RangeReviewEstimateAdjuster = (*RoundingRangeReviewEstimateAdjuster)(nil)

func (r *RoundingRangeReviewEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewEstimateAdjuster) Adjust(item *RangeReviewEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentRangeReviewEstimateAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewEstimateAdjuster = (*SegmentRangeReviewEstimateAdjuster)(nil)

func (s *SegmentRangeReviewEstimateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentRangeReviewEstimateAdjuster) Adjust(item *RangeReviewEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumRangeReviewEstimateAdjuster struct {
	Minimum float64
}

var _ RangeReviewEstimateAdjuster = (*MinimumRangeReviewEstimateAdjuster)(nil)

func (m *MinimumRangeReviewEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewEstimateAdjuster) Adjust(item *RangeReviewEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RangeReviewEstimateEngine runs the range review estimate steps in order and keeps a trace of each.
type RangeReviewEstimateEngine struct {
	Steps   []RangeReviewEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewEstimateEngine) Run(item *RangeReviewEstimate) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewEstimateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewEstimateEngine) EvaluateAll(items []*RangeReviewEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRangeReviewEstimateEngine() *RangeReviewEstimateEngine {
	return &RangeReviewEstimateEngine{
		Steps: []RangeReviewEstimateAdjuster{
			&RoundingRangeReviewEstimateAdjuster{Step: 0.25},
			&SegmentRangeReviewEstimateAdjuster{Factors: map[string]float64{"east": 1.31}},
			&MinimumRangeReviewEstimateAdjuster{Minimum: 12.3},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 9361.7,
	}
}

// RangeReviewEstimateView how screens and exports show a range review estimate.
type RangeReviewEstimateView struct {
	Code         string
	Title        string
	ContactEmail string
	Segment      string
	DiscountRate string
	WindowDays   string
	Threshold    string
	StatusLabel  string
}

func ToRangeReviewEstimateView(item *RangeReviewEstimate) *RangeReviewEstimateView {
	return &RangeReviewEstimateView{
		Code:         item.Code,
		Title:        item.Title,
		ContactEmail: item.ContactEmail,
		Segment:      item.Segment,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		WindowDays:   strconv.Itoa(item.WindowDays),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewEstimateViews(items []*RangeReviewEstimate) []*RangeReviewEstimateView {
	views := []*RangeReviewEstimateView{}
	for _, item := range items {
		views = append(views, ToRangeReviewEstimateView(item))
	}
	return views
}

func SumRangeReviewEstimateView(view *RangeReviewEstimateView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedDiscountRate + float64(parsedWindowDays) + parsedThreshold, nil
}

func RangeReviewEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRangeReviewEstimate names the band a range review estimate score falls in.
func ClassifyRangeReviewEstimate(score float64) string {
	if score < 40.8 {
		return "watch"
	}
	if score < 51.6 {
		return "medium"
	}
	if score < 78.5 {
		return "critical"
	}
	if score < 98.4 {
		return "high"
	}
	return "ok"
}

// ProbeRangeReviewEstimate runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewEstimate() int {
	policy := retry.DefaultPolicy("range-review-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
