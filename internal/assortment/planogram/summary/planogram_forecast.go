package summary

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramForecastStatus where a planogram forecast is in its life cycle.
type PlanogramForecastStatus string

const (
	PlanogramForecastStatusPlanned    PlanogramForecastStatus = "planned"
	PlanogramForecastStatusScheduled  PlanogramForecastStatus = "scheduled"
	PlanogramForecastStatusInProgress PlanogramForecastStatus = "in_progress"
	PlanogramForecastStatusCompleted  PlanogramForecastStatus = "completed"
	PlanogramForecastStatusCancelled  PlanogramForecastStatus = "cancelled"
)

// PlanogramForecast is one planogram forecast, with what the planners need to act on it.
type PlanogramForecast struct {
	Code            string
	Label           string
	Ratio           float64
	Locale          string
	ExpiresAt       int
	UpdatedAt       int
	Weight          float64
	Score           float64
	DurationMinutes int
	PackSize        int
	Status          PlanogramForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramForecast) IsTerminal() bool {
	switch p.Status {
	case PlanogramForecastStatusCancelled:
		return true
	}
	return false
}

func (p *PlanogramForecast) CanMoveTo(next PlanogramForecastStatus) bool {
	switch p.Status {
	case PlanogramForecastStatusPlanned:
		switch next {
		case PlanogramForecastStatusInProgress:
			return true
		}
		return false
	case PlanogramForecastStatusScheduled:
		return next == PlanogramForecastStatusCompleted
	case PlanogramForecastStatusInProgress:
		return next == PlanogramForecastStatusCancelled
	case PlanogramForecastStatusCompleted:
		return next == PlanogramForecastStatusCancelled
	}
	return false
}

func (p *PlanogramForecast) MoveTo(next PlanogramForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "planogram forecast", p.Code)
}

func (p *PlanogramForecast) WeightedVolume() float64 {
	return math.Round((p.Score+p.Weight)*100) / 100
}

func (p *PlanogramForecast) Copy() *PlanogramForecast {
	return &PlanogramForecast{
		Code:            p.Code,
		Label:           p.Label,
		Ratio:           p.Ratio,
		Locale:          p.Locale,
		ExpiresAt:       p.ExpiresAt,
		UpdatedAt:       p.UpdatedAt,
		Weight:          p.Weight,
		Score:           p.Score,
		DurationMinutes: p.DurationMinutes,
		PackSize:        p.PackSize,
		Status:          p.Status,
	}
}

func (p *PlanogramForecast) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPlanogramForecast starts a planogram forecast in status planned.
func NewPlanogramForecast(code string, label string) *PlanogramForecast {
	return &PlanogramForecast{
		Code:            code,
		Label:           label,
		Ratio:           0.0,
		Locale:          "",
		ExpiresAt:       0,
		UpdatedAt:       0,
		Weight:          0.0,
		Score:           0.0,
		DurationMinutes: 0,
		PackSize:        0,
		Status:          PlanogramForecastStatusPlanned,
	}
}

// PlanogramForecastRule is a rule a planogram forecast must pass. Check returns its problems, or none.
type PlanogramForecastRule interface {
	Check(item *PlanogramForecast) []string
}

type PlanogramForecastUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ PlanogramForecastRule = (*PlanogramForecastUpdatedAtRangeRule)(nil)

func (p *PlanogramForecastUpdatedAtRangeRule) Check(item *PlanogramForecast) []string {
	value := item.UpdatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramForecastExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PlanogramForecastRule = (*PlanogramForecastExpiresAtRangeRule)(nil)

func (p *PlanogramForecastExpiresAtRangeRule) Check(item *PlanogramForecast) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramForecastCodePrefixRule struct {
	Prefix string
}

var _ PlanogramForecastRule = (*PlanogramForecastCodePrefixRule)(nil)

func (p *PlanogramForecastCodePrefixRule) Check(item *PlanogramForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramForecastWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramForecastRule = (*PlanogramForecastWeightRangeRule)(nil)

func (p *PlanogramForecastWeightRangeRule) Check(item *PlanogramForecast) []string {
	value := item.Weight
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, p.Max))
	}
	return problems
}

// PlanogramForecastValidator runs every rule of a planogram forecast.
type PlanogramForecastValidator struct {
	Rules []PlanogramForecastRule
}

func (p *PlanogramForecastValidator) Validate(item *PlanogramForecast) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramForecastValidator) RequireValid(item *PlanogramForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramForecastValidator) ValidateAll(items []*PlanogramForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramForecastValidator() *PlanogramForecastValidator {
	return &PlanogramForecastValidator{
		Rules: []PlanogramForecastRule{
			&PlanogramForecastUpdatedAtRangeRule{Min: 32, Max: 86400},
			&PlanogramForecastExpiresAtRangeRule{Min: 80, Max: 1000},
			&PlanogramForecastCodePrefixRule{Prefix: "OPS"},
			&PlanogramForecastWeightRangeRule{Min: 9.4, Max: 1924.8},
		},
	}
}

// PlanogramForecastView how screens and exports show a planogram forecast.
type PlanogramForecastView struct {
	Code            string
	LabelText       string
	Ratio           string
	Locale          string
	ExpiresAt       string
	UpdatedAt       string
	WeightText      string
	Score           string
	DurationMinutes string
	PackSize        string
	StatusLabel     string
}

func ToPlanogramForecastView(item *PlanogramForecast) *PlanogramForecastView {
	return &PlanogramForecastView{
		Code:            text.Truncate(item.Code, 120),
		LabelText:       item.Label,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Locale:          item.Locale,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		WeightText:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Score:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PackSize:        strconv.Itoa(item.PackSize),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramForecastViews(items []*PlanogramForecast) []*PlanogramForecastView {
	views := []*PlanogramForecastView{}
	for _, item := range items {
		views = append(views, ToPlanogramForecastView(item))
	}
	return views
}

func SumPlanogramForecastView(view *PlanogramForecastView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRatio + float64(parsedExpiresAt) + float64(parsedUpdatedAt), nil
}

func PlanogramForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ProbePlanogramForecast runs the default retry policy against a probe that succeeds late.
func ProbePlanogramForecast() int {
	policy := retry.DefaultPolicy("planogram-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PlanogramForecastBudgetFit counts how many amounts fit in a budget of 23138.0, in order.
func PlanogramForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23138.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
