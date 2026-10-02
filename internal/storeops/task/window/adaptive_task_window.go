package window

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

// AdaptiveTaskWindowStatus where a adaptive task window is in its life cycle.
type AdaptiveTaskWindowStatus string

const (
	AdaptiveTaskWindowStatusCreated   AdaptiveTaskWindowStatus = "created"
	AdaptiveTaskWindowStatusValidated AdaptiveTaskWindowStatus = "validated"
	AdaptiveTaskWindowStatusPublished AdaptiveTaskWindowStatus = "published"
	AdaptiveTaskWindowStatusRetired   AdaptiveTaskWindowStatus = "retired"
)

// AdaptiveTaskWindow is a adaptive task window as the task team keeps it.
type AdaptiveTaskWindow struct {
	Code            string
	Name            string
	DurationMinutes int
	TaxCode         string
	GraceDays       int
	Weight          float64
	Threshold       float64
	Cost            float64
	Status          AdaptiveTaskWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveTaskWindow) IsTerminal() bool {
	switch a.Status {
	case AdaptiveTaskWindowStatusRetired:
		return true
	}
	return false
}

func (a *AdaptiveTaskWindow) CanMoveTo(next AdaptiveTaskWindowStatus) bool {
	switch a.Status {
	case AdaptiveTaskWindowStatusCreated:
		return next == AdaptiveTaskWindowStatusPublished || next == AdaptiveTaskWindowStatusRetired
	case AdaptiveTaskWindowStatusValidated:
		return next == AdaptiveTaskWindowStatusPublished || next == AdaptiveTaskWindowStatusRetired
	case AdaptiveTaskWindowStatusPublished:
		switch next {
		case AdaptiveTaskWindowStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveTaskWindow) MoveTo(next AdaptiveTaskWindowStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive task window %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveTaskWindow) Label() string {
	return fmt.Sprintf("%v %v", "adaptive task window", a.Code)
}

func (a *AdaptiveTaskWindow) WeightedVolume() float64 {
	return math.Round(a.Cost*a.Threshold*100) / 100
}

func (a *AdaptiveTaskWindow) Copy() *AdaptiveTaskWindow {
	return &AdaptiveTaskWindow{
		Code:            a.Code,
		Name:            a.Name,
		DurationMinutes: a.DurationMinutes,
		TaxCode:         a.TaxCode,
		GraceDays:       a.GraceDays,
		Weight:          a.Weight,
		Threshold:       a.Threshold,
		Cost:            a.Cost,
		Status:          a.Status,
	}
}

func (a *AdaptiveTaskWindow) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveTaskWindow starts a adaptive task window in status created.
func NewAdaptiveTaskWindow(code string, name string) *AdaptiveTaskWindow {
	return &AdaptiveTaskWindow{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		TaxCode:         "",
		GraceDays:       0,
		Weight:          0.0,
		Threshold:       0.0,
		Cost:            0.0,
		Status:          AdaptiveTaskWindowStatusCreated,
	}
}

// AdaptiveTaskWindowRule is a rule a adaptive task window must pass. Check returns its problems, or none.
type AdaptiveTaskWindowRule interface {
	Check(item *AdaptiveTaskWindow) []string
}

type AdaptiveTaskWindowThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowThresholdRangeRule)(nil)

func (a *AdaptiveTaskWindowThresholdRangeRule) Check(item *AdaptiveTaskWindow) []string {
	value := item.Threshold
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveTaskWindowCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowCodePrefixRule)(nil)

func (a *AdaptiveTaskWindowCodePrefixRule) Check(item *AdaptiveTaskWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveTaskWindowDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowDurationMinutesRangeRule)(nil)

func (a *AdaptiveTaskWindowDurationMinutesRangeRule) Check(item *AdaptiveTaskWindow) []string {
	value := item.DurationMinutes
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveTaskWindowRequiredNameRule struct {
	Message string
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowRequiredNameRule)(nil)

func (a *AdaptiveTaskWindowRequiredNameRule) Check(item *AdaptiveTaskWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveTaskWindowCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowCodeLengthRule)(nil)

func (a *AdaptiveTaskWindowCodeLengthRule) Check(item *AdaptiveTaskWindow) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTaskWindowGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveTaskWindowRule = (*AdaptiveTaskWindowGraceDaysRangeRule)(nil)

func (a *AdaptiveTaskWindowGraceDaysRangeRule) Check(item *AdaptiveTaskWindow) []string {
	value := item.GraceDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveTaskWindowValidator runs every rule of a adaptive task window.
type AdaptiveTaskWindowValidator struct {
	Rules []AdaptiveTaskWindowRule
}

func (a *AdaptiveTaskWindowValidator) Validate(item *AdaptiveTaskWindow) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveTaskWindowValidator) RequireValid(item *AdaptiveTaskWindow) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveTaskWindowValidator) ValidateAll(items []*AdaptiveTaskWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveTaskWindowValidator() *AdaptiveTaskWindowValidator {
	return &AdaptiveTaskWindowValidator{
		Rules: []AdaptiveTaskWindowRule{
			&AdaptiveTaskWindowThresholdRangeRule{Min: 3.3, Max: 3057.3},
			&AdaptiveTaskWindowCodePrefixRule{Prefix: "ACM"},
			&AdaptiveTaskWindowDurationMinutesRangeRule{Min: 120, Max: 3600},
			&AdaptiveTaskWindowRequiredNameRule{Message: "adaptive task window needs a value"},
			&AdaptiveTaskWindowCodeLengthRule{MaxLength: 80},
			&AdaptiveTaskWindowGraceDaysRangeRule{Min: 80, Max: 80},
		},
	}
}

// AdaptiveTaskWindowStep is one step of the adaptive task window calculation.
type AdaptiveTaskWindowStep interface {
	Describe() string
	Adjust(item *AdaptiveTaskWindow, value float64) float64
}

type AdaptiveTaskWindowCostOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveTaskWindowStep = (*AdaptiveTaskWindowCostOffsetAdjuster)(nil)

func (a *AdaptiveTaskWindowCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", a.Weight)
}

func (a *AdaptiveTaskWindowCostOffsetAdjuster) Adjust(item *AdaptiveTaskWindow, value float64) float64 {
	return value + item.Cost*a.Weight
}

type RoundingAdaptiveTaskWindowAdjuster struct {
	Step float64
}

var _ AdaptiveTaskWindowStep = (*RoundingAdaptiveTaskWindowAdjuster)(nil)

func (r *RoundingAdaptiveTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveTaskWindowAdjuster) Adjust(item *AdaptiveTaskWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptiveTaskWindowAdjuster struct {
	Minimum float64
}

var _ AdaptiveTaskWindowStep = (*MinimumAdaptiveTaskWindowAdjuster)(nil)

func (m *MinimumAdaptiveTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveTaskWindowAdjuster) Adjust(item *AdaptiveTaskWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAdaptiveTaskWindowAdjuster struct {
	Percent float64
}

var _ AdaptiveTaskWindowStep = (*PercentAdaptiveTaskWindowAdjuster)(nil)

func (p *PercentAdaptiveTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveTaskWindowAdjuster) Adjust(item *AdaptiveTaskWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveTaskWindowEngine runs the adaptive task window steps in order and keeps a trace of each.
type AdaptiveTaskWindowEngine struct {
	Steps   []AdaptiveTaskWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveTaskWindowEngine) Evaluate(item *AdaptiveTaskWindow) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveTaskWindowEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveTaskWindowEngine) EvaluateAll(items []*AdaptiveTaskWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveTaskWindowEngine() *AdaptiveTaskWindowEngine {
	return &AdaptiveTaskWindowEngine{
		Steps: []AdaptiveTaskWindowStep{
			&AdaptiveTaskWindowCostOffsetAdjuster{Weight: 0.91},
			&RoundingAdaptiveTaskWindowAdjuster{Step: 0.25},
			&MinimumAdaptiveTaskWindowAdjuster{Minimum: 37.8},
			&PercentAdaptiveTaskWindowAdjuster{Percent: -12.9},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 11883.5,
	}
}

// AdaptiveTaskWindowView how screens and exports show a adaptive task window.
type AdaptiveTaskWindowView struct {
	Code            string
	Name            string
	DurationMinutes string
	TaxCodeText     string
	GraceDaysText   string
	Weight          string
	Threshold       string
	Cost            string
	StatusLabel     string
}

func ToAdaptiveTaskWindowView(item *AdaptiveTaskWindow) *AdaptiveTaskWindowView {
	return &AdaptiveTaskWindowView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 80),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		TaxCodeText:     item.TaxCode,
		GraceDaysText:   strconv.Itoa(item.GraceDays),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveTaskWindowViews(items []*AdaptiveTaskWindow) []*AdaptiveTaskWindowView {
	views := []*AdaptiveTaskWindowView{}
	for _, item := range items {
		views = append(views, ToAdaptiveTaskWindowView(item))
	}
	return views
}

func SumAdaptiveTaskWindowView(view *AdaptiveTaskWindowView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedGraceDays) + parsedWeight, nil
}

func AdaptiveTaskWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// AdaptiveTaskWindowBudgetFit counts how many amounts fit in a budget of 70213.0, in order.
func AdaptiveTaskWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70213.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeAdaptiveTaskWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AdaptiveTaskWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
