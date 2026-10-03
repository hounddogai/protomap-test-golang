package plan

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewTemplateStatus where a range review template is in its life cycle.
type RangeReviewTemplateStatus string

const (
	RangeReviewTemplateStatusProposed  RangeReviewTemplateStatus = "proposed"
	RangeReviewTemplateStatusApproved  RangeReviewTemplateStatus = "approved"
	RangeReviewTemplateStatusRejected  RangeReviewTemplateStatus = "rejected"
	RangeReviewTemplateStatusWithdrawn RangeReviewTemplateStatus = "withdrawn"
)

// RangeReviewTemplate is a range review template as the range review team keeps it.
type RangeReviewTemplate struct {
	Code      string
	Label     string
	Segment   string
	CreatedAt int
	OwnerID   string
	PackSize  int
	Score     float64
	Status    RangeReviewTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewTemplate) IsTerminal() bool {
	switch r.Status {
	case RangeReviewTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewTemplate) CanMoveTo(next RangeReviewTemplateStatus) bool {
	switch r.Status {
	case RangeReviewTemplateStatusProposed:
		return next == RangeReviewTemplateStatusWithdrawn
	case RangeReviewTemplateStatusApproved:
		switch next {
		case RangeReviewTemplateStatusRejected:
			return true
		}
		return false
	case RangeReviewTemplateStatusRejected:
		switch next {
		case RangeReviewTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewTemplate) MoveTo(next RangeReviewTemplateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review template %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "range review template", r.Code)
}

func (r *RangeReviewTemplate) WeightedVolume() float64 {
	return math.Round((float64(r.PackSize)-float64(r.CreatedAt))*100) / 100
}

func (r *RangeReviewTemplate) Copy() *RangeReviewTemplate {
	return &RangeReviewTemplate{
		Code:      r.Code,
		Label:     r.Label,
		Segment:   r.Segment,
		CreatedAt: r.CreatedAt,
		OwnerID:   r.OwnerID,
		PackSize:  r.PackSize,
		Score:     r.Score,
		Status:    r.Status,
	}
}

func (r *RangeReviewTemplate) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRangeReviewTemplate starts a range review template in status proposed.
func NewRangeReviewTemplate(code string, label string) *RangeReviewTemplate {
	return &RangeReviewTemplate{
		Code:      code,
		Label:     label,
		Segment:   "",
		CreatedAt: 0,
		OwnerID:   "",
		PackSize:  0,
		Score:     0.0,
		Status:    RangeReviewTemplateStatusProposed,
	}
}

// RangeReviewTemplateRule is a rule a range review template must pass. Check returns its problems, or none.
type RangeReviewTemplateRule interface {
	Check(item *RangeReviewTemplate) []string
}

type RangeReviewTemplateAllowedCodeRule struct {
	Allowed []string
}

var _ RangeReviewTemplateRule = (*RangeReviewTemplateAllowedCodeRule)(nil)

func (r *RangeReviewTemplateAllowedCodeRule) Check(item *RangeReviewTemplate) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type RangeReviewTemplateRequiredSegmentRule struct {
	Message string
}

var _ RangeReviewTemplateRule = (*RangeReviewTemplateRequiredSegmentRule)(nil)

func (r *RangeReviewTemplateRequiredSegmentRule) Check(item *RangeReviewTemplate) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewTemplateScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewTemplateRule = (*RangeReviewTemplateScoreRangeRule)(nil)

func (r *RangeReviewTemplateScoreRangeRule) Check(item *RangeReviewTemplate) []string {
	value := item.Score
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, r.Max))
	}
	return problems
}

// RangeReviewTemplateValidator runs every rule of a range review template.
type RangeReviewTemplateValidator struct {
	Rules []RangeReviewTemplateRule
}

func (r *RangeReviewTemplateValidator) Validate(item *RangeReviewTemplate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewTemplateValidator) RequireValid(item *RangeReviewTemplate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewTemplateValidator) ValidateAll(items []*RangeReviewTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewTemplateValidator() *RangeReviewTemplateValidator {
	return &RangeReviewTemplateValidator{
		Rules: []RangeReviewTemplateRule{
			&RangeReviewTemplateAllowedCodeRule{Allowed: []string{"adaptive", "lenient", "strict"}},
			&RangeReviewTemplateRequiredSegmentRule{Message: "range review template needs a value"},
			&RangeReviewTemplateScoreRangeRule{Min: 9.9, Max: 2462.6},
		},
	}
}

// RangeReviewTemplateStore keeps range review templates by code.
type RangeReviewTemplateStore interface {
	Find(code string) (*RangeReviewTemplate, bool)
	Save(item *RangeReviewTemplate)
	Remove(code string) bool
	List() []*RangeReviewTemplate
}

// MemoryRangeReviewTemplateStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewTemplateStore struct {
	Items map[string]*RangeReviewTemplate
	Order []string
}

var _ RangeReviewTemplateStore = (*MemoryRangeReviewTemplateStore)(nil)

func (m *MemoryRangeReviewTemplateStore) Find(code string) (*RangeReviewTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewTemplateStore) Save(item *RangeReviewTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewTemplateStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewTemplateStore) List() []*RangeReviewTemplate {
	out := []*RangeReviewTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewTemplateStore() RangeReviewTemplateStore {
	return &MemoryRangeReviewTemplateStore{Items: map[string]*RangeReviewTemplate{}, Order: []string{}}
}

// CachedRangeReviewTemplateStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewTemplateStore struct {
	Inner  RangeReviewTemplateStore
	Cache  *cache.TTLCache[*RangeReviewTemplate]
	Hits   int
	Misses int
}

var _ RangeReviewTemplateStore = (*CachedRangeReviewTemplateStore)(nil)

func (c *CachedRangeReviewTemplateStore) Find(code string) (*RangeReviewTemplate, bool) {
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

func (c *CachedRangeReviewTemplateStore) Save(item *RangeReviewTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewTemplateStore) List() []*RangeReviewTemplate {
	return c.Inner.List()
}

func NewCachedRangeReviewTemplateStore(inner RangeReviewTemplateStore, ttl int, clockValue clock.Clock) RangeReviewTemplateStore {
	return &CachedRangeReviewTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewTemplateQuery selects range review templates. Empty fields match all.
type RangeReviewTemplateQuery struct {
	Segment     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewTemplateQuery) Matches(item *RangeReviewTemplate) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewTemplateQuery) Apply(items []*RangeReviewTemplate) []*RangeReviewTemplate {
	matched := collections.Filter(items, func(candidate *RangeReviewTemplate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewTemplates(store RangeReviewTemplateStore, query *RangeReviewTemplateQuery) []*RangeReviewTemplate {
	return query.Apply(store.List())
}

// RangeReviewTemplateStep is one step of the range review template calculation.
type RangeReviewTemplateStep interface {
	Describe() string
	Adjust(item *RangeReviewTemplate, value float64) float64
}

type RoundingRangeReviewTemplateAdjuster struct {
	Step float64
}

var _ RangeReviewTemplateStep = (*RoundingRangeReviewTemplateAdjuster)(nil)

func (r *RoundingRangeReviewTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewTemplateAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRangeReviewTemplateAdjuster struct {
	Percent float64
}

var _ RangeReviewTemplateStep = (*PercentRangeReviewTemplateAdjuster)(nil)

func (p *PercentRangeReviewTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewTemplateAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RangeReviewTemplatePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewTemplateStep = (*RangeReviewTemplatePackSizeOffsetAdjuster)(nil)

func (r *RangeReviewTemplatePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", r.Weight)
}

func (r *RangeReviewTemplatePackSizeOffsetAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	return value + float64(item.PackSize)*r.Weight
}

type SegmentRangeReviewTemplateAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewTemplateStep = (*SegmentRangeReviewTemplateAdjuster)(nil)

func (s *SegmentRangeReviewTemplateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentRangeReviewTemplateAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRangeReviewTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewTemplateStep = (*TieredRangeReviewTemplateAdjuster)(nil)

func (trrta *TieredRangeReviewTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrta.Bounds))
}

func (trrta *TieredRangeReviewTemplateAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	for index := range len(trrta.Bounds) {
		if value <= trrta.Bounds[index] && index < len(trrta.Rates) {
			return value * trrta.Rates[index]
		}
	}
	return value
}

type FlaggedRangeReviewTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewTemplateStep = (*FlaggedRangeReviewTemplateAdjuster)(nil)

func (f *FlaggedRangeReviewTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewTemplateAdjuster) Adjust(item *RangeReviewTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RangeReviewTemplateEngine runs the range review template steps in order and keeps a trace of each.
type RangeReviewTemplateEngine struct {
	Steps   []RangeReviewTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewTemplateEngine) Price(item *RangeReviewTemplate) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewTemplateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewTemplateEngine) EvaluateAll(items []*RangeReviewTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewTemplateEngine(flagsValue *flags.Registry) *RangeReviewTemplateEngine {
	return &RangeReviewTemplateEngine{
		Steps: []RangeReviewTemplateStep{
			&RoundingRangeReviewTemplateAdjuster{Step: 5.0},
			&PercentRangeReviewTemplateAdjuster{Percent: 10.9},
			&RangeReviewTemplatePackSizeOffsetAdjuster{Weight: 1.05},
			&SegmentRangeReviewTemplateAdjuster{Factors: map[string]float64{"central": 0.79, "online": 1.11}},
			&TieredRangeReviewTemplateAdjuster{Bounds: []float64{6225.0, 6508.0}, Rates: []float64{0.99, 0.92}},
			&FlaggedRangeReviewTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-template-seasonal",
				Percent: -7.3,
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 62813.6,
	}
}

// RangeReviewTemplateView how screens and exports show a range review template.
type RangeReviewTemplateView struct {
	Code          string
	LabelText     string
	SegmentText   string
	CreatedAtText string
	OwnerIDText   string
	PackSize      string
	Score         string
	StatusLabel   string
}

func ToRangeReviewTemplateView(item *RangeReviewTemplate) *RangeReviewTemplateView {
	return &RangeReviewTemplateView{
		Code:          item.Code,
		LabelText:     item.Label,
		SegmentText:   text.Truncate(item.Segment, 80),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		OwnerIDText:   item.OwnerID,
		PackSize:      strconv.Itoa(item.PackSize),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewTemplateViews(items []*RangeReviewTemplate) []*RangeReviewTemplateView {
	views := []*RangeReviewTemplateView{}
	for _, item := range items {
		views = append(views, ToRangeReviewTemplateView(item))
	}
	return views
}

func SumRangeReviewTemplateView(view *RangeReviewTemplateView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedPackSize) + parsedScore, nil
}

func RangeReviewTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// RangeReviewTemplateBudgetFit counts how many amounts fit in a budget of 76017.0, in order.
func RangeReviewTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76017.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
