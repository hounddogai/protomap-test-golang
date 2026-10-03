package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingShrinkPreferenceStatus where a rolling shrink preference is in its life cycle.
type RollingShrinkPreferenceStatus string

const (
	RollingShrinkPreferenceStatusPlanned    RollingShrinkPreferenceStatus = "planned"
	RollingShrinkPreferenceStatusScheduled  RollingShrinkPreferenceStatus = "scheduled"
	RollingShrinkPreferenceStatusInProgress RollingShrinkPreferenceStatus = "in_progress"
	RollingShrinkPreferenceStatusCompleted  RollingShrinkPreferenceStatus = "completed"
	RollingShrinkPreferenceStatusCancelled  RollingShrinkPreferenceStatus = "cancelled"
)

// RollingShrinkPreference is a rolling shrink preference as the shrink team keeps it.
type RollingShrinkPreference struct {
	Code            string
	Title           string
	Currency        string
	Visible         bool
	Unit            string
	Phone           string
	Label           string
	DurationMinutes int
	Amount          float64
	Capacity        int
	Ratio           float64
	Status          RollingShrinkPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingShrinkPreference) IsTerminal() bool {
	switch r.Status {
	case RollingShrinkPreferenceStatusCancelled:
		return true
	}
	return false
}

func (r *RollingShrinkPreference) CanMoveTo(next RollingShrinkPreferenceStatus) bool {
	switch r.Status {
	case RollingShrinkPreferenceStatusPlanned:
		switch next {
		case RollingShrinkPreferenceStatusCompleted, RollingShrinkPreferenceStatusCancelled:
			return true
		}
		return false
	case RollingShrinkPreferenceStatusScheduled:
		return next == RollingShrinkPreferenceStatusCompleted
	case RollingShrinkPreferenceStatusInProgress:
		switch next {
		case RollingShrinkPreferenceStatusCancelled:
			return true
		}
		return false
	case RollingShrinkPreferenceStatusCompleted:
		switch next {
		case RollingShrinkPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RollingShrinkPreference) MoveTo(next RollingShrinkPreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling shrink preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingShrinkPreference) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RollingShrinkPreference) WeightedLoad() float64 {
	return math.Round((float64(r.DurationMinutes)-r.Amount)*100) / 100
}

func (r *RollingShrinkPreference) Copy() *RollingShrinkPreference {
	return &RollingShrinkPreference{
		Code:            r.Code,
		Title:           r.Title,
		Currency:        r.Currency,
		Visible:         r.Visible,
		Unit:            r.Unit,
		Phone:           r.Phone,
		Label:           r.Label,
		DurationMinutes: r.DurationMinutes,
		Amount:          r.Amount,
		Capacity:        r.Capacity,
		Ratio:           r.Ratio,
		Status:          r.Status,
	}
}

func (r *RollingShrinkPreference) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRollingShrinkPreference starts a rolling shrink preference in status planned.
func NewRollingShrinkPreference(code string, title string) *RollingShrinkPreference {
	return &RollingShrinkPreference{
		Code:            code,
		Title:           title,
		Currency:        "",
		Visible:         false,
		Unit:            "",
		Phone:           "",
		Label:           "",
		DurationMinutes: 0,
		Amount:          0.0,
		Capacity:        0,
		Ratio:           0.0,
		Status:          RollingShrinkPreferenceStatusPlanned,
	}
}

// RollingShrinkPreferenceRule is a rule a rolling shrink preference must pass. Check returns its problems, or
// none.
type RollingShrinkPreferenceRule interface {
	Check(item *RollingShrinkPreference) []string
}

type RollingShrinkPreferenceRatioRangeRule struct {
	Min float64
	Max float64
}

var _ RollingShrinkPreferenceRule = (*RollingShrinkPreferenceRatioRangeRule)(nil)

func (r *RollingShrinkPreferenceRatioRangeRule) Check(item *RollingShrinkPreference) []string {
	value := item.Ratio
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, r.Max))
	}
	return problems
}

type RollingShrinkPreferenceUnitLengthRule struct {
	MaxLength int
}

var _ RollingShrinkPreferenceRule = (*RollingShrinkPreferenceUnitLengthRule)(nil)

func (r *RollingShrinkPreferenceUnitLengthRule) Check(item *RollingShrinkPreference) []string {
	size := len(item.Unit)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingShrinkPreferenceRequiredTitleRule struct {
	Message string
}

var _ RollingShrinkPreferenceRule = (*RollingShrinkPreferenceRequiredTitleRule)(nil)

func (r *RollingShrinkPreferenceRequiredTitleRule) Check(item *RollingShrinkPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingShrinkPreferenceCodePrefixRule struct {
	Prefix string
}

var _ RollingShrinkPreferenceRule = (*RollingShrinkPreferenceCodePrefixRule)(nil)

func (r *RollingShrinkPreferenceCodePrefixRule) Check(item *RollingShrinkPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingShrinkPreferenceValidator runs every rule of a rolling shrink preference.
type RollingShrinkPreferenceValidator struct {
	Rules []RollingShrinkPreferenceRule
}

func (r *RollingShrinkPreferenceValidator) Validate(item *RollingShrinkPreference) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingShrinkPreferenceValidator) RequireValid(item *RollingShrinkPreference) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingShrinkPreferenceValidator) ValidateAll(items []*RollingShrinkPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingShrinkPreferenceValidator() *RollingShrinkPreferenceValidator {
	return &RollingShrinkPreferenceValidator{
		Rules: []RollingShrinkPreferenceRule{
			&RollingShrinkPreferenceRatioRangeRule{Min: 0.3, Max: 2669.9},
			&RollingShrinkPreferenceUnitLengthRule{MaxLength: 120},
			&RollingShrinkPreferenceRequiredTitleRule{Message: "rolling shrink preference needs this field"},
			&RollingShrinkPreferenceCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RollingShrinkPreferenceFactor is one step of the rolling shrink preference calculation.
type RollingShrinkPreferenceFactor interface {
	Describe() string
	Adjust(item *RollingShrinkPreference, value float64) float64
}

type RoundingRollingShrinkPreferenceAdjuster struct {
	Step float64
}

var _ RollingShrinkPreferenceFactor = (*RoundingRollingShrinkPreferenceAdjuster)(nil)

func (r *RoundingRollingShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingShrinkPreferenceAdjuster) Adjust(item *RollingShrinkPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRollingShrinkPreferenceAdjuster struct {
	Percent float64
}

var _ RollingShrinkPreferenceFactor = (*PercentRollingShrinkPreferenceAdjuster)(nil)

func (p *PercentRollingShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingShrinkPreferenceAdjuster) Adjust(item *RollingShrinkPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRollingShrinkPreferenceAdjuster struct {
	Minimum float64
}

var _ RollingShrinkPreferenceFactor = (*MinimumRollingShrinkPreferenceAdjuster)(nil)

func (m *MinimumRollingShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingShrinkPreferenceAdjuster) Adjust(item *RollingShrinkPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapRollingShrinkPreferenceAdjuster struct {
	Cap float64
}

var _ RollingShrinkPreferenceFactor = (*CapRollingShrinkPreferenceAdjuster)(nil)

func (c *CapRollingShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingShrinkPreferenceAdjuster) Adjust(item *RollingShrinkPreference, value float64) float64 {
	return min(value, c.Cap)
}

// RollingShrinkPreferenceEngine runs the rolling shrink preference steps in order and keeps a trace of each.
type RollingShrinkPreferenceEngine struct {
	Steps   []RollingShrinkPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingShrinkPreferenceEngine) Evaluate(item *RollingShrinkPreference) float64 {
	current := item.WeightedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingShrinkPreferenceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingShrinkPreferenceEngine) EvaluateAll(items []*RollingShrinkPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingShrinkPreferenceEngine() *RollingShrinkPreferenceEngine {
	return &RollingShrinkPreferenceEngine{
		Steps: []RollingShrinkPreferenceFactor{
			&RoundingRollingShrinkPreferenceAdjuster{Step: 5.0},
			&PercentRollingShrinkPreferenceAdjuster{Percent: 9.9},
			&MinimumRollingShrinkPreferenceAdjuster{Minimum: 29.9},
			&CapRollingShrinkPreferenceAdjuster{Cap: 29446.0},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 38803.5,
	}
}

// RollingShrinkPreferenceView how screens and exports show a rolling shrink preference.
type RollingShrinkPreferenceView struct {
	Code                string
	Title               string
	Currency            string
	Visible             string
	Unit                string
	Phone               string
	Label               string
	DurationMinutesText string
	Amount              string
	Capacity            string
	Ratio               string
	StatusLabel         string
}

func ToRollingShrinkPreferenceView(item *RollingShrinkPreference) *RollingShrinkPreferenceView {
	return &RollingShrinkPreferenceView{
		Code:                item.Code,
		Title:               item.Title,
		Currency:            item.Currency,
		Visible:             fmt.Sprintf("%v", item.Visible),
		Unit:                item.Unit,
		Phone:               item.Phone,
		Label:               item.Label,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Amount:              strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Capacity:            strconv.Itoa(item.Capacity),
		Ratio:               strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRollingShrinkPreferenceViews(items []*RollingShrinkPreference) []*RollingShrinkPreferenceView {
	views := []*RollingShrinkPreferenceView{}
	for _, item := range items {
		views = append(views, ToRollingShrinkPreferenceView(item))
	}
	return views
}

func SumRollingShrinkPreferenceView(view *RollingShrinkPreferenceView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedAmount + float64(parsedCapacity), nil
}

func MergeRollingShrinkPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyRollingShrinkPreference names the band a rolling shrink preference score falls in.
func ClassifyRollingShrinkPreference(score float64) string {
	if score < 30.7 {
		return "ok"
	}
	if score < 54.2 {
		return "critical"
	}
	return "watch"
}

func RollingShrinkPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func RollingShrinkPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
