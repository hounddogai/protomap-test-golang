package snapshot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceReviewStatus where a variance review is in its life cycle.
type VarianceReviewStatus string

const (
	VarianceReviewStatusCreated   VarianceReviewStatus = "created"
	VarianceReviewStatusValidated VarianceReviewStatus = "validated"
	VarianceReviewStatusPublished VarianceReviewStatus = "published"
	VarianceReviewStatusRetired   VarianceReviewStatus = "retired"
)

// VarianceReview is a variance review as the variance team keeps it.
type VarianceReview struct {
	Code         string
	Name         string
	Phone        string
	Checksum     string
	Attributes   map[string]string
	Segment      string
	DiscountRate float64
	Budget       float64
	Status       VarianceReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceReview) IsTerminal() bool {
	switch v.Status {
	case VarianceReviewStatusRetired:
		return true
	}
	return false
}

func (v *VarianceReview) CanMoveTo(next VarianceReviewStatus) bool {
	switch v.Status {
	case VarianceReviewStatusCreated:
		return next == VarianceReviewStatusValidated
	case VarianceReviewStatusValidated:
		return next == VarianceReviewStatusRetired
	case VarianceReviewStatusPublished:
		switch next {
		case VarianceReviewStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceReview) MoveTo(next VarianceReviewStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance review %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceReview) Label() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Name)
}

func (v *VarianceReview) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceReview) EffectiveExposure() float64 {
	return math.Round((v.Budget-v.DiscountRate)*100) / 100
}

func (v *VarianceReview) Copy() *VarianceReview {
	return &VarianceReview{
		Code:         v.Code,
		Name:         v.Name,
		Phone:        v.Phone,
		Checksum:     v.Checksum,
		Attributes:   v.Attributes,
		Segment:      v.Segment,
		DiscountRate: v.DiscountRate,
		Budget:       v.Budget,
		Status:       v.Status,
	}
}

func (v *VarianceReview) GroupKey() string {
	return text.Normalize(v.Segment)
}

// NewVarianceReview starts a variance review in status created.
func NewVarianceReview(code string, name string) *VarianceReview {
	return &VarianceReview{
		Code:         code,
		Name:         name,
		Phone:        "",
		Checksum:     "",
		Attributes:   map[string]string{},
		Segment:      "",
		DiscountRate: 0.0,
		Budget:       0.0,
		Status:       VarianceReviewStatusCreated,
	}
}

// VarianceReviewRule is a rule a variance review must pass. Check returns its problems, or none.
type VarianceReviewRule interface {
	Check(item *VarianceReview) []string
}

type VarianceReviewRequiredNameRule struct {
	Message string
}

var _ VarianceReviewRule = (*VarianceReviewRequiredNameRule)(nil)

func (v *VarianceReviewRequiredNameRule) Check(item *VarianceReview) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceReviewDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceReviewRule = (*VarianceReviewDiscountRateRangeRule)(nil)

func (v *VarianceReviewDiscountRateRangeRule) Check(item *VarianceReview) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceReviewNameLengthRule struct {
	MaxLength int
}

var _ VarianceReviewRule = (*VarianceReviewNameLengthRule)(nil)

func (v *VarianceReviewNameLengthRule) Check(item *VarianceReview) []string {
	size := len(item.Name)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceReviewAllowedSegmentRule struct {
	Allowed []string
}

var _ VarianceReviewRule = (*VarianceReviewAllowedSegmentRule)(nil)

func (v *VarianceReviewAllowedSegmentRule) Check(item *VarianceReview) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is duplicated", item.Segment)}
	}
	return []string{}
}

// VarianceReviewValidator runs every rule of a variance review.
type VarianceReviewValidator struct {
	Rules []VarianceReviewRule
}

func (v *VarianceReviewValidator) Validate(item *VarianceReview) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceReviewValidator) RequireValid(item *VarianceReview) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceReviewValidator) ValidateAll(items []*VarianceReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceReviewValidator() *VarianceReviewValidator {
	return &VarianceReviewValidator{
		Rules: []VarianceReviewRule{
			&VarianceReviewRequiredNameRule{Message: "variance review needs a value"},
			&VarianceReviewDiscountRateRangeRule{Min: 5.7, Max: 2263.2},
			&VarianceReviewNameLengthRule{MaxLength: 32},
			&VarianceReviewAllowedSegmentRule{Allowed: []string{"seasonal", "regional", "pending"}},
		},
	}
}

// VarianceReviewFactor is one step of the variance review calculation.
type VarianceReviewFactor interface {
	Describe() string
	Adjust(item *VarianceReview, value float64) float64
}

type RoundingVarianceReviewAdjuster struct {
	Step float64
}

var _ VarianceReviewFactor = (*RoundingVarianceReviewAdjuster)(nil)

func (r *RoundingVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceReviewAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedVarianceReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceReviewFactor = (*FlaggedVarianceReviewAdjuster)(nil)

func (f *FlaggedVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceReviewAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentVarianceReviewAdjuster struct {
	Percent float64
}

var _ VarianceReviewFactor = (*PercentVarianceReviewAdjuster)(nil)

func (p *PercentVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceReviewAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredVarianceReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ VarianceReviewFactor = (*TieredVarianceReviewAdjuster)(nil)

func (tvra *TieredVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tvra.Bounds))
}

func (tvra *TieredVarianceReviewAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	for index := range len(tvra.Bounds) {
		if value <= tvra.Bounds[index] && index < len(tvra.Rates) {
			return value * tvra.Rates[index]
		}
	}
	return value
}

type MinimumVarianceReviewAdjuster struct {
	Minimum float64
}

var _ VarianceReviewFactor = (*MinimumVarianceReviewAdjuster)(nil)

func (m *MinimumVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceReviewAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type VarianceReviewBudgetOffsetAdjuster struct {
	Weight float64
}

var _ VarianceReviewFactor = (*VarianceReviewBudgetOffsetAdjuster)(nil)

func (v *VarianceReviewBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", v.Weight)
}

func (v *VarianceReviewBudgetOffsetAdjuster) Adjust(item *VarianceReview, value float64) float64 {
	return value + item.Budget*v.Weight
}

// VarianceReviewEngine runs the variance review steps in order and keeps a trace of each.
type VarianceReviewEngine struct {
	Steps   []VarianceReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceReviewEngine) Price(item *VarianceReview) float64 {
	current := item.EffectiveExposure()
	v.Trace = []string{}
	for index := range len(v.Steps) {
		step := v.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			v.Trace = append(v.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < v.Floor {
		return v.Floor
	}
	if current > v.Ceiling {
		return v.Ceiling
	}
	return current
}

func (v *VarianceReviewEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceReviewEngine) EvaluateAll(items []*VarianceReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Price(item)
	}
	return results
}

func DefaultVarianceReviewEngine(flagsValue *flags.Registry) *VarianceReviewEngine {
	return &VarianceReviewEngine{
		Steps: []VarianceReviewFactor{
			&RoundingVarianceReviewAdjuster{Step: 0.1},
			&FlaggedVarianceReviewAdjuster{Flags: flagsValue, Flag: "variance-review-regional", Percent: 8.7},
			&PercentVarianceReviewAdjuster{Percent: -9.6},
			&TieredVarianceReviewAdjuster{
				Bounds: []float64{2287.0, 2639.0, 8189.0},
				Rates:  []float64{1.11, 1.1, 0.92},
			},
			&MinimumVarianceReviewAdjuster{Minimum: 32.4},
			&VarianceReviewBudgetOffsetAdjuster{Weight: 0.86},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 69811.8,
	}
}

// VarianceReviewView how screens and exports show a variance review.
type VarianceReviewView struct {
	Code             string
	NameText         string
	Phone            string
	Checksum         string
	Segment          string
	DiscountRateText string
	Budget           string
	StatusLabel      string
}

func ToVarianceReviewView(item *VarianceReview) *VarianceReviewView {
	return &VarianceReviewView{
		Code:             item.Code,
		NameText:         item.Name,
		Phone:            text.Truncate(item.Phone, 80),
		Checksum:         item.Checksum,
		Segment:          text.Truncate(item.Segment, 120),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceReviewViews(items []*VarianceReview) []*VarianceReviewView {
	views := []*VarianceReviewView{}
	for _, item := range items {
		views = append(views, ToVarianceReviewView(item))
	}
	return views
}

func SumVarianceReviewView(view *VarianceReviewView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedDiscountRate + parsedBudget, nil
}

func VarianceReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyVarianceReview names the band a variance review score falls in.
func ClassifyVarianceReview(score float64) string {
	if score < 24.3 {
		return "elevated"
	}
	if score < 28.2 {
		return "ok"
	}
	if score < 93.1 {
		return "high"
	}
	if score < 97.5 {
		return "low"
	}
	return "watch"
}

func VarianceReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
