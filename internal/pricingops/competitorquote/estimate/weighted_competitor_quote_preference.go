package estimate

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedCompetitorQuotePreferenceStatus where a weighted competitor quote preference is in its life cycle.
type WeightedCompetitorQuotePreferenceStatus string

const (
	WeightedCompetitorQuotePreferenceStatusDraft     WeightedCompetitorQuotePreferenceStatus = "draft"
	WeightedCompetitorQuotePreferenceStatusPending   WeightedCompetitorQuotePreferenceStatus = "pending"
	WeightedCompetitorQuotePreferenceStatusActive    WeightedCompetitorQuotePreferenceStatus = "active"
	WeightedCompetitorQuotePreferenceStatusSuspended WeightedCompetitorQuotePreferenceStatus = "suspended"
	WeightedCompetitorQuotePreferenceStatusClosed    WeightedCompetitorQuotePreferenceStatus = "closed"
)

// WeightedCompetitorQuotePreference is one weighted competitor quote preference, with what the planners need
// to act on it.
type WeightedCompetitorQuotePreference struct {
	Code         string
	Label        string
	BasketSize   int
	Quantity     int
	Channel      string
	TaxCode      string
	StoreID      string
	LeadTimeDays int
	Tags         []string
	Reviewer     string
	PromoCode    string
	Status       WeightedCompetitorQuotePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCompetitorQuotePreference) IsTerminal() bool {
	switch w.Status {
	case WeightedCompetitorQuotePreferenceStatusClosed:
		return true
	}
	return false
}

func (w *WeightedCompetitorQuotePreference) CanMoveTo(next WeightedCompetitorQuotePreferenceStatus) bool {
	switch w.Status {
	case WeightedCompetitorQuotePreferenceStatusDraft:
		switch next {
		case WeightedCompetitorQuotePreferenceStatusSuspended, WeightedCompetitorQuotePreferenceStatusClosed:
			return true
		}
		return false
	case WeightedCompetitorQuotePreferenceStatusPending:
		switch next {
		case WeightedCompetitorQuotePreferenceStatusSuspended:
			return true
		}
		return false
	case WeightedCompetitorQuotePreferenceStatusActive:
		switch next {
		case WeightedCompetitorQuotePreferenceStatusSuspended, WeightedCompetitorQuotePreferenceStatusClosed:
			return true
		}
		return false
	case WeightedCompetitorQuotePreferenceStatusSuspended:
		switch next {
		case WeightedCompetitorQuotePreferenceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCompetitorQuotePreference) MoveTo(next WeightedCompetitorQuotePreferenceStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted competitor quote preference %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedCompetitorQuotePreference) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted competitor quote preference", w.Code)
}

func (w *WeightedCompetitorQuotePreference) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedCompetitorQuotePreference) ProjectedLoad() float64 {
	return math.Round(float64(w.Quantity)*float64(w.LeadTimeDays)*100) / 100
}

func (w *WeightedCompetitorQuotePreference) Copy() *WeightedCompetitorQuotePreference {
	return &WeightedCompetitorQuotePreference{
		Code:         w.Code,
		Label:        w.Label,
		BasketSize:   w.BasketSize,
		Quantity:     w.Quantity,
		Channel:      w.Channel,
		TaxCode:      w.TaxCode,
		StoreID:      w.StoreID,
		LeadTimeDays: w.LeadTimeDays,
		Tags:         w.Tags,
		Reviewer:     w.Reviewer,
		PromoCode:    w.PromoCode,
		Status:       w.Status,
	}
}

func (w *WeightedCompetitorQuotePreference) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWeightedCompetitorQuotePreference starts a weighted competitor quote preference in status draft.
func NewWeightedCompetitorQuotePreference(code string, label string) *WeightedCompetitorQuotePreference {
	return &WeightedCompetitorQuotePreference{
		Code:         code,
		Label:        label,
		BasketSize:   0,
		Quantity:     0,
		Channel:      "",
		TaxCode:      "",
		StoreID:      "",
		LeadTimeDays: 0,
		Tags:         []string{},
		Reviewer:     "",
		PromoCode:    "",
		Status:       WeightedCompetitorQuotePreferenceStatusDraft,
	}
}

// WeightedCompetitorQuotePreferenceRule is a rule a weighted competitor quote preference must pass. Check
// returns its problems, or none.
type WeightedCompetitorQuotePreferenceRule interface {
	Check(item *WeightedCompetitorQuotePreference) []string
}

type WeightedCompetitorQuotePreferenceCodePrefixRule struct {
	Prefix string
}

var _ WeightedCompetitorQuotePreferenceRule = (*WeightedCompetitorQuotePreferenceCodePrefixRule)(nil)

func (w *WeightedCompetitorQuotePreferenceCodePrefixRule) Check(item *WeightedCompetitorQuotePreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedCompetitorQuotePreferenceChannelLengthRule struct {
	MaxLength int
}

var _ WeightedCompetitorQuotePreferenceRule = (*WeightedCompetitorQuotePreferenceChannelLengthRule)(nil)

func (w *WeightedCompetitorQuotePreferenceChannelLengthRule) Check(item *WeightedCompetitorQuotePreference) []string {
	size := len(item.Channel)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedCompetitorQuotePreferenceLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedCompetitorQuotePreferenceRule = (*WeightedCompetitorQuotePreferenceLeadTimeDaysRangeRule)(nil)

func (w *WeightedCompetitorQuotePreferenceLeadTimeDaysRangeRule) Check(item *WeightedCompetitorQuotePreference) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedCompetitorQuotePreferenceValidator runs every rule of a weighted competitor quote preference.
type WeightedCompetitorQuotePreferenceValidator struct {
	Rules []WeightedCompetitorQuotePreferenceRule
}

func (w *WeightedCompetitorQuotePreferenceValidator) Validate(item *WeightedCompetitorQuotePreference) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedCompetitorQuotePreferenceValidator) RequireValid(item *WeightedCompetitorQuotePreference) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedCompetitorQuotePreferenceValidator) ValidateAll(items []*WeightedCompetitorQuotePreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedCompetitorQuotePreferenceValidator() *WeightedCompetitorQuotePreferenceValidator {
	return &WeightedCompetitorQuotePreferenceValidator{
		Rules: []WeightedCompetitorQuotePreferenceRule{
			&WeightedCompetitorQuotePreferenceCodePrefixRule{Prefix: "REF"},
			&WeightedCompetitorQuotePreferenceChannelLengthRule{MaxLength: 1000},
			&WeightedCompetitorQuotePreferenceLeadTimeDaysRangeRule{Min: 16, Max: 86400},
		},
	}
}

// WeightedCompetitorQuotePreferenceFactor is one step of the weighted competitor quote preference
// calculation.
type WeightedCompetitorQuotePreferenceFactor interface {
	Describe() string
	Adjust(item *WeightedCompetitorQuotePreference, value float64) float64
}

type ChannelWeightedCompetitorQuotePreferenceAdjuster struct {
	Factors map[string]float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*ChannelWeightedCompetitorQuotePreferenceAdjuster)(nil)

func (c *ChannelWeightedCompetitorQuotePreferenceAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelWeightedCompetitorQuotePreferenceAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedCompetitorQuotePreferenceBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*WeightedCompetitorQuotePreferenceBasketSizeOffsetAdjuster)(nil)

func (w *WeightedCompetitorQuotePreferenceBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", w.Weight)
}

func (w *WeightedCompetitorQuotePreferenceBasketSizeOffsetAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	return value + float64(item.BasketSize)*w.Weight
}

type PercentWeightedCompetitorQuotePreferenceAdjuster struct {
	Percent float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*PercentWeightedCompetitorQuotePreferenceAdjuster)(nil)

func (p *PercentWeightedCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedCompetitorQuotePreferenceAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedCompetitorQuotePreferenceAdjuster struct {
	Step float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*RoundingWeightedCompetitorQuotePreferenceAdjuster)(nil)

func (r *RoundingWeightedCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedCompetitorQuotePreferenceAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredWeightedCompetitorQuotePreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*TieredWeightedCompetitorQuotePreferenceAdjuster)(nil)

func (twcqpa *TieredWeightedCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twcqpa.Bounds))
}

func (twcqpa *TieredWeightedCompetitorQuotePreferenceAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	for index := range len(twcqpa.Bounds) {
		if value <= twcqpa.Bounds[index] && index < len(twcqpa.Rates) {
			return value * twcqpa.Rates[index]
		}
	}
	return value
}

type MinimumWeightedCompetitorQuotePreferenceAdjuster struct {
	Minimum float64
}

var _ WeightedCompetitorQuotePreferenceFactor = (*MinimumWeightedCompetitorQuotePreferenceAdjuster)(nil)

func (m *MinimumWeightedCompetitorQuotePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedCompetitorQuotePreferenceAdjuster) Adjust(item *WeightedCompetitorQuotePreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// WeightedCompetitorQuotePreferenceEngine runs the weighted competitor quote preference steps in order and
// keeps a trace of each.
type WeightedCompetitorQuotePreferenceEngine struct {
	Steps   []WeightedCompetitorQuotePreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedCompetitorQuotePreferenceEngine) Price(item *WeightedCompetitorQuotePreference) float64 {
	current := item.ProjectedLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedCompetitorQuotePreferenceEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedCompetitorQuotePreferenceEngine) EvaluateAll(items []*WeightedCompetitorQuotePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedCompetitorQuotePreferenceEngine() *WeightedCompetitorQuotePreferenceEngine {
	return &WeightedCompetitorQuotePreferenceEngine{
		Steps: []WeightedCompetitorQuotePreferenceFactor{
			&ChannelWeightedCompetitorQuotePreferenceAdjuster{Factors: map[string]float64{"east": 0.97}},
			&WeightedCompetitorQuotePreferenceBasketSizeOffsetAdjuster{Weight: 0.12},
			&PercentWeightedCompetitorQuotePreferenceAdjuster{Percent: 15.1},
			&RoundingWeightedCompetitorQuotePreferenceAdjuster{Step: 5.0},
			&TieredWeightedCompetitorQuotePreferenceAdjuster{
				Bounds: []float64{2683.0, 8141.0, 8885.0, 9732.0},
				Rates:  []float64{0.91, 0.9, 1.09, 0.99},
			},
			&MinimumWeightedCompetitorQuotePreferenceAdjuster{Minimum: 48.5},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 30187.8,
	}
}

// WeightedCompetitorQuotePreferenceView how screens and exports show a weighted competitor quote preference.
type WeightedCompetitorQuotePreferenceView struct {
	Code             string
	Label            string
	BasketSize       string
	Quantity         string
	Channel          string
	TaxCodeText      string
	StoreID          string
	LeadTimeDaysText string
	Reviewer         string
	PromoCode        string
	StatusLabel      string
}

func ToWeightedCompetitorQuotePreferenceView(item *WeightedCompetitorQuotePreference) *WeightedCompetitorQuotePreferenceView {
	return &WeightedCompetitorQuotePreferenceView{
		Code:             item.Code,
		Label:            item.Label,
		BasketSize:       strconv.Itoa(item.BasketSize),
		Quantity:         strconv.Itoa(item.Quantity),
		Channel:          item.Channel,
		TaxCodeText:      item.TaxCode,
		StoreID:          item.StoreID,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Reviewer:         item.Reviewer,
		PromoCode:        item.PromoCode,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedCompetitorQuotePreferenceViews(items []*WeightedCompetitorQuotePreference) []*WeightedCompetitorQuotePreferenceView {
	views := []*WeightedCompetitorQuotePreferenceView{}
	for _, item := range items {
		views = append(views, ToWeightedCompetitorQuotePreferenceView(item))
	}
	return views
}

func SumWeightedCompetitorQuotePreferenceView(view *WeightedCompetitorQuotePreferenceView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedQuantity) + float64(parsedLeadTimeDays), nil
}

func WeightedCompetitorQuotePreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WeightedCompetitorQuotePreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyWeightedCompetitorQuotePreference names the band a weighted competitor quote preference score falls
// in.
func ClassifyWeightedCompetitorQuotePreference(score float64) string {
	if score < 4.1 {
		return "critical"
	}
	if score < 20.9 {
		return "medium"
	}
	if score < 57.7 {
		return "high"
	}
	if score < 81.5 {
		return "ok"
	}
	return "low"
}

// ProbeWeightedCompetitorQuotePreference runs the default retry policy against a probe that succeeds late.
func ProbeWeightedCompetitorQuotePreference() int {
	policy := retry.DefaultPolicy("weighted-competitor-quote-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
