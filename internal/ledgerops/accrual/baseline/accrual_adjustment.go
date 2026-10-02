package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualAdjustmentStatus where a accrual adjustment is in its life cycle.
type AccrualAdjustmentStatus string

const (
	AccrualAdjustmentStatusDraft     AccrualAdjustmentStatus = "draft"
	AccrualAdjustmentStatusPending   AccrualAdjustmentStatus = "pending"
	AccrualAdjustmentStatusActive    AccrualAdjustmentStatus = "active"
	AccrualAdjustmentStatusSuspended AccrualAdjustmentStatus = "suspended"
	AccrualAdjustmentStatusClosed    AccrualAdjustmentStatus = "closed"
)

// AccrualAdjustment is a accrual adjustment as the accrual team keeps it.
type AccrualAdjustment struct {
	Code      string
	Name      string
	ExpiresAt int
	Revision  int
	Rate      float64
	Budget    float64
	Timezone  string
	Brand     string
	Threshold float64
	Priority  int
	Status    AccrualAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualAdjustment) IsTerminal() bool {
	switch a.Status {
	case AccrualAdjustmentStatusClosed:
		return true
	}
	return false
}

func (a *AccrualAdjustment) CanMoveTo(next AccrualAdjustmentStatus) bool {
	switch a.Status {
	case AccrualAdjustmentStatusDraft:
		switch next {
		case AccrualAdjustmentStatusActive:
			return true
		}
		return false
	case AccrualAdjustmentStatusPending:
		return next == AccrualAdjustmentStatusSuspended || next == AccrualAdjustmentStatusClosed
	case AccrualAdjustmentStatusActive:
		return next == AccrualAdjustmentStatusSuspended || next == AccrualAdjustmentStatusClosed
	case AccrualAdjustmentStatusSuspended:
		return next == AccrualAdjustmentStatusClosed
	}
	return false
}

func (a *AccrualAdjustment) MoveTo(next AccrualAdjustmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual adjustment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	a.Revision += 1
	return nil
}

func (a *AccrualAdjustment) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AccrualAdjustment) ProjectedTotal() float64 {
	return math.Round((a.Threshold+a.Rate)*100) / 100
}

func (a *AccrualAdjustment) Copy() *AccrualAdjustment {
	return &AccrualAdjustment{
		Code:      a.Code,
		Name:      a.Name,
		ExpiresAt: a.ExpiresAt,
		Revision:  a.Revision,
		Rate:      a.Rate,
		Budget:    a.Budget,
		Timezone:  a.Timezone,
		Brand:     a.Brand,
		Threshold: a.Threshold,
		Priority:  a.Priority,
		Status:    a.Status,
	}
}

func (a *AccrualAdjustment) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAccrualAdjustment starts a accrual adjustment in status draft.
func NewAccrualAdjustment(code string, name string) *AccrualAdjustment {
	return &AccrualAdjustment{
		Code:      code,
		Name:      name,
		ExpiresAt: 0,
		Revision:  0,
		Rate:      0.0,
		Budget:    0.0,
		Timezone:  "",
		Brand:     "",
		Threshold: 0.0,
		Priority:  0,
		Status:    AccrualAdjustmentStatusDraft,
	}
}

// AccrualAdjustmentRule is a rule a accrual adjustment must pass. Check returns its problems, or none.
type AccrualAdjustmentRule interface {
	Check(item *AccrualAdjustment) []string
}

type AccrualAdjustmentRequiredTimezoneRule struct {
	Message string
}

var _ AccrualAdjustmentRule = (*AccrualAdjustmentRequiredTimezoneRule)(nil)

func (a *AccrualAdjustmentRequiredTimezoneRule) Check(item *AccrualAdjustment) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualAdjustmentRequiredNameRule struct {
	Message string
}

var _ AccrualAdjustmentRule = (*AccrualAdjustmentRequiredNameRule)(nil)

func (a *AccrualAdjustmentRequiredNameRule) Check(item *AccrualAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ AccrualAdjustmentRule = (*AccrualAdjustmentCodePrefixRule)(nil)

func (a *AccrualAdjustmentCodePrefixRule) Check(item *AccrualAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualAdjustmentRequiredCodeRule struct {
	Message string
}

var _ AccrualAdjustmentRule = (*AccrualAdjustmentRequiredCodeRule)(nil)

func (a *AccrualAdjustmentRequiredCodeRule) Check(item *AccrualAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualAdjustmentAllowedNameRule struct {
	Allowed []string
}

var _ AccrualAdjustmentRule = (*AccrualAdjustmentAllowedNameRule)(nil)

func (a *AccrualAdjustmentAllowedNameRule) Check(item *AccrualAdjustment) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

// AccrualAdjustmentValidator runs every rule of a accrual adjustment.
type AccrualAdjustmentValidator struct {
	Rules []AccrualAdjustmentRule
}

func (a *AccrualAdjustmentValidator) Validate(item *AccrualAdjustment) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualAdjustmentValidator) RequireValid(item *AccrualAdjustment) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualAdjustmentValidator) ValidateAll(items []*AccrualAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualAdjustmentValidator() *AccrualAdjustmentValidator {
	return &AccrualAdjustmentValidator{
		Rules: []AccrualAdjustmentRule{
			&AccrualAdjustmentRequiredTimezoneRule{Message: "accrual adjustment needs an entry"},
			&AccrualAdjustmentRequiredNameRule{Message: "accrual adjustment needs this field"},
			&AccrualAdjustmentCodePrefixRule{Prefix: "REF"},
			&AccrualAdjustmentRequiredCodeRule{Message: "accrual adjustment needs an entry"},
			&AccrualAdjustmentAllowedNameRule{Allowed: []string{"lenient", "scheduled", "default"}},
		},
	}
}

// AccrualAdjustmentStep is one step of the accrual adjustment calculation.
type AccrualAdjustmentStep interface {
	Describe() string
	Adjust(item *AccrualAdjustment, value float64) float64
}

type TieredAccrualAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualAdjustmentStep = (*TieredAccrualAdjustmentAdjuster)(nil)

func (taaa *TieredAccrualAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taaa.Bounds))
}

func (taaa *TieredAccrualAdjustmentAdjuster) Adjust(item *AccrualAdjustment, value float64) float64 {
	for index := range len(taaa.Bounds) {
		if value <= taaa.Bounds[index] && index < len(taaa.Rates) {
			return value * taaa.Rates[index]
		}
	}
	return value
}

type PercentAccrualAdjustmentAdjuster struct {
	Percent float64
}

var _ AccrualAdjustmentStep = (*PercentAccrualAdjustmentAdjuster)(nil)

func (p *PercentAccrualAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualAdjustmentAdjuster) Adjust(item *AccrualAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAccrualAdjustmentAdjuster struct {
	Step float64
}

var _ AccrualAdjustmentStep = (*RoundingAccrualAdjustmentAdjuster)(nil)

func (r *RoundingAccrualAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualAdjustmentAdjuster) Adjust(item *AccrualAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AccrualAdjustmentEngine runs the accrual adjustment steps in order and keeps a trace of each.
type AccrualAdjustmentEngine struct {
	Steps   []AccrualAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualAdjustmentEngine) Run(item *AccrualAdjustment) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualAdjustmentEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualAdjustmentEngine) EvaluateAll(items []*AccrualAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAccrualAdjustmentEngine() *AccrualAdjustmentEngine {
	return &AccrualAdjustmentEngine{
		Steps: []AccrualAdjustmentStep{
			&TieredAccrualAdjustmentAdjuster{Bounds: []float64{3035.0, 9574.0}, Rates: []float64{0.87, 0.92}},
			&PercentAccrualAdjustmentAdjuster{Percent: -8.9},
			&RoundingAccrualAdjustmentAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 48947.0,
	}
}

// AccrualAdjustmentView how screens and exports show a accrual adjustment.
type AccrualAdjustmentView struct {
	CodeText    string
	NameText    string
	ExpiresAt   string
	Revision    string
	RateText    string
	Budget      string
	Timezone    string
	BrandText   string
	Threshold   string
	Priority    string
	StatusLabel string
}

func ToAccrualAdjustmentView(item *AccrualAdjustment) *AccrualAdjustmentView {
	return &AccrualAdjustmentView{
		CodeText:    item.Code,
		NameText:    item.Name,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Revision:    strconv.Itoa(item.Revision),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 64),
		BrandText:   item.Brand,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Priority:    strconv.Itoa(item.Priority),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualAdjustmentViews(items []*AccrualAdjustment) []*AccrualAdjustmentView {
	views := []*AccrualAdjustmentView{}
	for _, item := range items {
		views = append(views, ToAccrualAdjustmentView(item))
	}
	return views
}

func SumAccrualAdjustmentView(view *AccrualAdjustmentView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedRevision) + parsedRate, nil
}

func AccrualAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyAccrualAdjustment names the band a accrual adjustment score falls in.
func ClassifyAccrualAdjustment(score float64) string {
	if score < 10.1 {
		return "critical"
	}
	if score < 22.2 {
		return "minimal"
	}
	if score < 62.9 {
		return "elevated"
	}
	if score < 94.8 {
		return "watch"
	}
	return "medium"
}

func MergeAccrualAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAccrualAdjustmentCode puts a accrual adjustment code in its canonical AA- form.
func NormalizeAccrualAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AA-") {
		return clean
	}
	return fmt.Sprintf("AA-%v", strings.ReplaceAll(clean, " ", "-"))
}
