// Package tieredpreferenceestimate holds the scheduled preference estimate records of clienteling's
// preference work, and the rules, stores, and calculations around them.
package tieredpreferenceestimate

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPreferenceEstimateStatus where a scheduled preference estimate is in its life cycle.
type ScheduledPreferenceEstimateStatus string

const (
	ScheduledPreferenceEstimateStatusCreated   ScheduledPreferenceEstimateStatus = "created"
	ScheduledPreferenceEstimateStatusValidated ScheduledPreferenceEstimateStatus = "validated"
	ScheduledPreferenceEstimateStatusPublished ScheduledPreferenceEstimateStatus = "published"
	ScheduledPreferenceEstimateStatusRetired   ScheduledPreferenceEstimateStatus = "retired"
)

// ScheduledPreferenceEstimate is a scheduled preference estimate as the preference team keeps it.
type ScheduledPreferenceEstimate struct {
	Code       string
	Title      string
	Name       string
	ShelfCode  string
	Budget     float64
	FloorValue float64
	BasketSize int
	Status     ScheduledPreferenceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPreferenceEstimate) IsTerminal() bool {
	switch s.Status {
	case ScheduledPreferenceEstimateStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledPreferenceEstimate) CanMoveTo(next ScheduledPreferenceEstimateStatus) bool {
	switch s.Status {
	case ScheduledPreferenceEstimateStatusCreated:
		switch next {
		case ScheduledPreferenceEstimateStatusRetired:
			return true
		}
		return false
	case ScheduledPreferenceEstimateStatusValidated:
		switch next {
		case ScheduledPreferenceEstimateStatusPublished, ScheduledPreferenceEstimateStatusRetired:
			return true
		}
		return false
	case ScheduledPreferenceEstimateStatusPublished:
		return next == ScheduledPreferenceEstimateStatusRetired
	}
	return false
}

func (s *ScheduledPreferenceEstimate) MoveTo(next ScheduledPreferenceEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled preference estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledPreferenceEstimate) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScheduledPreferenceEstimate) WeightedExposure() float64 {
	return math.Round(s.Budget*s.FloorValue*100) / 100
}

func (s *ScheduledPreferenceEstimate) Copy() *ScheduledPreferenceEstimate {
	return &ScheduledPreferenceEstimate{
		Code:       s.Code,
		Title:      s.Title,
		Name:       s.Name,
		ShelfCode:  s.ShelfCode,
		Budget:     s.Budget,
		FloorValue: s.FloorValue,
		BasketSize: s.BasketSize,
		Status:     s.Status,
	}
}

func (s *ScheduledPreferenceEstimate) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledPreferenceEstimate starts a scheduled preference estimate in status created.
func NewScheduledPreferenceEstimate(code string, title string) *ScheduledPreferenceEstimate {
	return &ScheduledPreferenceEstimate{
		Code:       code,
		Title:      title,
		Name:       "",
		ShelfCode:  "",
		Budget:     0.0,
		FloorValue: 0.0,
		BasketSize: 0,
		Status:     ScheduledPreferenceEstimateStatusCreated,
	}
}

// ScheduledPreferenceEstimateRule is a rule a scheduled preference estimate must pass. Check returns its
// problems, or none.
type ScheduledPreferenceEstimateRule interface {
	Check(item *ScheduledPreferenceEstimate) []string
}

type ScheduledPreferenceEstimateRequiredTitleRule struct {
	Message string
}

var _ ScheduledPreferenceEstimateRule = (*ScheduledPreferenceEstimateRequiredTitleRule)(nil)

func (s *ScheduledPreferenceEstimateRequiredTitleRule) Check(item *ScheduledPreferenceEstimate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPreferenceEstimateNameLengthRule struct {
	MaxLength int
}

var _ ScheduledPreferenceEstimateRule = (*ScheduledPreferenceEstimateNameLengthRule)(nil)

func (s *ScheduledPreferenceEstimateNameLengthRule) Check(item *ScheduledPreferenceEstimate) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPreferenceEstimateCodePrefixRule struct {
	Prefix string
}

var _ ScheduledPreferenceEstimateRule = (*ScheduledPreferenceEstimateCodePrefixRule)(nil)

func (s *ScheduledPreferenceEstimateCodePrefixRule) Check(item *ScheduledPreferenceEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScheduledPreferenceEstimateValidator runs every rule of a scheduled preference estimate.
type ScheduledPreferenceEstimateValidator struct {
	Rules []ScheduledPreferenceEstimateRule
}

func (s *ScheduledPreferenceEstimateValidator) Validate(item *ScheduledPreferenceEstimate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledPreferenceEstimateValidator) RequireValid(item *ScheduledPreferenceEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPreferenceEstimateValidator) ValidateAll(items []*ScheduledPreferenceEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPreferenceEstimateValidator() *ScheduledPreferenceEstimateValidator {
	return &ScheduledPreferenceEstimateValidator{
		Rules: []ScheduledPreferenceEstimateRule{
			&ScheduledPreferenceEstimateRequiredTitleRule{
				Message: "scheduled preference estimate needs a value",
			},
			&ScheduledPreferenceEstimateNameLengthRule{MaxLength: 120},
			&ScheduledPreferenceEstimateCodePrefixRule{Prefix: "X"},
		},
	}
}

// ScheduledPreferenceEstimateAdjuster is one step of the scheduled preference estimate calculation.
type ScheduledPreferenceEstimateAdjuster interface {
	Describe() string
	Adjust(item *ScheduledPreferenceEstimate, value float64) float64
}

type RoundingScheduledPreferenceEstimateAdjuster struct {
	Step float64
}

var _ ScheduledPreferenceEstimateAdjuster = (*RoundingScheduledPreferenceEstimateAdjuster)(nil)

func (r *RoundingScheduledPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledPreferenceEstimateAdjuster) Adjust(item *ScheduledPreferenceEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapScheduledPreferenceEstimateAdjuster struct {
	Cap float64
}

var _ ScheduledPreferenceEstimateAdjuster = (*CapScheduledPreferenceEstimateAdjuster)(nil)

func (c *CapScheduledPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledPreferenceEstimateAdjuster) Adjust(item *ScheduledPreferenceEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type TitleScheduledPreferenceEstimateAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledPreferenceEstimateAdjuster = (*TitleScheduledPreferenceEstimateAdjuster)(nil)

func (tspea *TitleScheduledPreferenceEstimateAdjuster) Describe() string {
	return "by title"
}

func (tspea *TitleScheduledPreferenceEstimateAdjuster) Adjust(item *ScheduledPreferenceEstimate, value float64) float64 {
	factor, ok := tspea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScheduledPreferenceEstimateAdjuster struct {
	Percent float64
}

var _ ScheduledPreferenceEstimateAdjuster = (*PercentScheduledPreferenceEstimateAdjuster)(nil)

func (p *PercentScheduledPreferenceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledPreferenceEstimateAdjuster) Adjust(item *ScheduledPreferenceEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ScheduledPreferenceEstimateEngine runs the scheduled preference estimate steps in order and keeps a trace
// of each.
type ScheduledPreferenceEstimateEngine struct {
	Steps   []ScheduledPreferenceEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledPreferenceEstimateEngine) Run(item *ScheduledPreferenceEstimate) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledPreferenceEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledPreferenceEstimateEngine) EvaluateAll(items []*ScheduledPreferenceEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledPreferenceEstimateEngine() *ScheduledPreferenceEstimateEngine {
	return &ScheduledPreferenceEstimateEngine{
		Steps: []ScheduledPreferenceEstimateAdjuster{
			&RoundingScheduledPreferenceEstimateAdjuster{Step: 5.0},
			&CapScheduledPreferenceEstimateAdjuster{Cap: 42431.0},
			&TitleScheduledPreferenceEstimateAdjuster{Factors: map[string]float64{"north": 0.89}},
			&PercentScheduledPreferenceEstimateAdjuster{Percent: 23.1},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 6891.6,
	}
}

// ScheduledPreferenceEstimateView how screens and exports show a scheduled preference estimate.
type ScheduledPreferenceEstimateView struct {
	Code           string
	Title          string
	Name           string
	ShelfCode      string
	Budget         string
	FloorValue     string
	BasketSizeText string
	StatusLabel    string
}

func ToScheduledPreferenceEstimateView(item *ScheduledPreferenceEstimate) *ScheduledPreferenceEstimateView {
	return &ScheduledPreferenceEstimateView{
		Code:           item.Code,
		Title:          item.Title,
		Name:           text.Truncate(item.Name, 80),
		ShelfCode:      item.ShelfCode,
		Budget:         strconv.FormatFloat(item.Budget, 'f', 2, 64),
		FloorValue:     strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledPreferenceEstimateViews(items []*ScheduledPreferenceEstimate) []*ScheduledPreferenceEstimateView {
	views := []*ScheduledPreferenceEstimateView{}
	for _, item := range items {
		views = append(views, ToScheduledPreferenceEstimateView(item))
	}
	return views
}

func SumScheduledPreferenceEstimateView(view *ScheduledPreferenceEstimateView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedBudget + parsedFloorValue + float64(parsedBasketSize), nil
}

func ScheduledPreferenceEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ScheduledPreferenceEstimateBudgetFit counts how many amounts fit in a budget of 11960.0, in order.
func ScheduledPreferenceEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11960.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
