package draft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualBudgetStatus where a accrual budget is in its life cycle.
type AccrualBudgetStatus string

const (
	AccrualBudgetStatusPlanned    AccrualBudgetStatus = "planned"
	AccrualBudgetStatusScheduled  AccrualBudgetStatus = "scheduled"
	AccrualBudgetStatusInProgress AccrualBudgetStatus = "in_progress"
	AccrualBudgetStatusCompleted  AccrualBudgetStatus = "completed"
	AccrualBudgetStatusCancelled  AccrualBudgetStatus = "cancelled"
)

// AccrualBudget is the record of a accrual budget and its current status.
type AccrualBudget struct {
	Code      string
	Label     string
	Brand     string
	Budget    float64
	Ratio     float64
	BatchSize int
	Status    AccrualBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualBudget) IsTerminal() bool {
	switch a.Status {
	case AccrualBudgetStatusCancelled:
		return true
	}
	return false
}

func (a *AccrualBudget) CanMoveTo(next AccrualBudgetStatus) bool {
	switch a.Status {
	case AccrualBudgetStatusPlanned:
		return next == AccrualBudgetStatusScheduled || next == AccrualBudgetStatusCompleted
	case AccrualBudgetStatusScheduled:
		return next == AccrualBudgetStatusCancelled
	case AccrualBudgetStatusInProgress:
		switch next {
		case AccrualBudgetStatusCancelled:
			return true
		}
		return false
	case AccrualBudgetStatusCompleted:
		return next == AccrualBudgetStatusCancelled
	}
	return false
}

func (a *AccrualBudget) MoveTo(next AccrualBudgetStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual budget %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualBudget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual budget", a.Code)
}

func (a *AccrualBudget) AdjustedLoad() float64 {
	return math.Round((a.Budget-a.Ratio)*100) / 100
}

func (a *AccrualBudget) Copy() *AccrualBudget {
	return &AccrualBudget{
		Code:      a.Code,
		Label:     a.Label,
		Brand:     a.Brand,
		Budget:    a.Budget,
		Ratio:     a.Ratio,
		BatchSize: a.BatchSize,
		Status:    a.Status,
	}
}

func (a *AccrualBudget) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualBudget starts a accrual budget in status planned.
func NewAccrualBudget(code string, label string) *AccrualBudget {
	return &AccrualBudget{
		Code:      code,
		Label:     label,
		Brand:     "",
		Budget:    0.0,
		Ratio:     0.0,
		BatchSize: 0,
		Status:    AccrualBudgetStatusPlanned,
	}
}

// AccrualBudgetRule is a rule a accrual budget must pass. Check returns its problems, or none.
type AccrualBudgetRule interface {
	Check(item *AccrualBudget) []string
}

type AccrualBudgetCodeLengthRule struct {
	MaxLength int
}

var _ AccrualBudgetRule = (*AccrualBudgetCodeLengthRule)(nil)

func (a *AccrualBudgetCodeLengthRule) Check(item *AccrualBudget) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualBudgetCodePrefixRule struct {
	Prefix string
}

var _ AccrualBudgetRule = (*AccrualBudgetCodePrefixRule)(nil)

func (a *AccrualBudgetCodePrefixRule) Check(item *AccrualBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualBudgetRequiredLabelRule struct {
	Message string
}

var _ AccrualBudgetRule = (*AccrualBudgetRequiredLabelRule)(nil)

func (a *AccrualBudgetRequiredLabelRule) Check(item *AccrualBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualBudgetBrandLengthRule struct {
	MaxLength int
}

var _ AccrualBudgetRule = (*AccrualBudgetBrandLengthRule)(nil)

func (a *AccrualBudgetBrandLengthRule) Check(item *AccrualBudget) []string {
	size := len(item.Brand)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualBudgetRequiredCodeRule struct {
	Message string
}

var _ AccrualBudgetRule = (*AccrualBudgetRequiredCodeRule)(nil)

func (a *AccrualBudgetRequiredCodeRule) Check(item *AccrualBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualBudgetValidator runs every rule of a accrual budget.
type AccrualBudgetValidator struct {
	Rules []AccrualBudgetRule
}

func (a *AccrualBudgetValidator) Validate(item *AccrualBudget) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualBudgetValidator) RequireValid(item *AccrualBudget) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualBudgetValidator) ValidateAll(items []*AccrualBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualBudgetValidator() *AccrualBudgetValidator {
	return &AccrualBudgetValidator{
		Rules: []AccrualBudgetRule{
			&AccrualBudgetCodeLengthRule{MaxLength: 120},
			&AccrualBudgetCodePrefixRule{Prefix: "OPS"},
			&AccrualBudgetRequiredLabelRule{Message: "accrual budget needs this field"},
			&AccrualBudgetBrandLengthRule{MaxLength: 120},
			&AccrualBudgetRequiredCodeRule{Message: "accrual budget needs an entry"},
		},
	}
}

// AccrualBudgetStep is one step of the accrual budget calculation.
type AccrualBudgetStep interface {
	Describe() string
	Adjust(item *AccrualBudget, value float64) float64
}

type MinimumAccrualBudgetAdjuster struct {
	Minimum float64
}

var _ AccrualBudgetStep = (*MinimumAccrualBudgetAdjuster)(nil)

func (m *MinimumAccrualBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualBudgetAdjuster) Adjust(item *AccrualBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAccrualBudgetAdjuster struct {
	Percent float64
}

var _ AccrualBudgetStep = (*PercentAccrualBudgetAdjuster)(nil)

func (p *PercentAccrualBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualBudgetAdjuster) Adjust(item *AccrualBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAccrualBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualBudgetStep = (*TieredAccrualBudgetAdjuster)(nil)

func (taba *TieredAccrualBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taba.Bounds))
}

func (taba *TieredAccrualBudgetAdjuster) Adjust(item *AccrualBudget, value float64) float64 {
	for index := range len(taba.Bounds) {
		if value <= taba.Bounds[index] && index < len(taba.Rates) {
			return value * taba.Rates[index]
		}
	}
	return value
}

// AccrualBudgetEngine runs the accrual budget steps in order and keeps a trace of each.
type AccrualBudgetEngine struct {
	Steps   []AccrualBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualBudgetEngine) Compute(item *AccrualBudget) float64 {
	current := item.AdjustedLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualBudgetEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualBudgetEngine) EvaluateAll(items []*AccrualBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualBudgetEngine() *AccrualBudgetEngine {
	return &AccrualBudgetEngine{
		Steps: []AccrualBudgetStep{
			&MinimumAccrualBudgetAdjuster{Minimum: 14.9},
			&PercentAccrualBudgetAdjuster{Percent: 1.4},
			&TieredAccrualBudgetAdjuster{
				Bounds: []float64{1843.0, 7546.0, 7922.0},
				Rates:  []float64{0.89, 1.11, 1.11},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 7431.0,
	}
}

// AccrualBudgetView how screens and exports show a accrual budget.
type AccrualBudgetView struct {
	Code        string
	Label       string
	Brand       string
	Budget      string
	Ratio       string
	BatchSize   string
	StatusLabel string
}

func ToAccrualBudgetView(item *AccrualBudget) *AccrualBudgetView {
	return &AccrualBudgetView{
		Code:        item.Code,
		Label:       item.Label,
		Brand:       item.Brand,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualBudgetViews(items []*AccrualBudget) []*AccrualBudgetView {
	views := []*AccrualBudgetView{}
	for _, item := range items {
		views = append(views, ToAccrualBudgetView(item))
	}
	return views
}

func SumAccrualBudgetView(view *AccrualBudgetView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedBudget + parsedRatio + float64(parsedBatchSize), nil
}

func MergeAccrualBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAccrualBudget runs the default retry policy against a probe that succeeds late.
func ProbeAccrualBudget() int {
	policy := retry.DefaultPolicy("accrual-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
