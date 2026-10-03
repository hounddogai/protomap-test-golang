package score

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationAdjustmentStatus where a reconciliation adjustment is in its life cycle.
type ReconciliationAdjustmentStatus string

const (
	ReconciliationAdjustmentStatusPlanned    ReconciliationAdjustmentStatus = "planned"
	ReconciliationAdjustmentStatusScheduled  ReconciliationAdjustmentStatus = "scheduled"
	ReconciliationAdjustmentStatusInProgress ReconciliationAdjustmentStatus = "in_progress"
	ReconciliationAdjustmentStatusCompleted  ReconciliationAdjustmentStatus = "completed"
	ReconciliationAdjustmentStatusCancelled  ReconciliationAdjustmentStatus = "cancelled"
)

// ReconciliationAdjustment is a reconciliation adjustment. Its code is unique within a tenant.
type ReconciliationAdjustment struct {
	Code         string
	Label        string
	ReorderPoint int
	DiscountRate float64
	OwnerID      string
	MarginRate   float64
	StartsAt     int
	Approved     bool
	Name         string
	Status       ReconciliationAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationAdjustment) IsTerminal() bool {
	switch r.Status {
	case ReconciliationAdjustmentStatusCancelled:
		return true
	}
	return false
}

func (r *ReconciliationAdjustment) CanMoveTo(next ReconciliationAdjustmentStatus) bool {
	switch r.Status {
	case ReconciliationAdjustmentStatusPlanned:
		return next == ReconciliationAdjustmentStatusInProgress
	case ReconciliationAdjustmentStatusScheduled:
		return next == ReconciliationAdjustmentStatusInProgress || next == ReconciliationAdjustmentStatusCancelled
	case ReconciliationAdjustmentStatusInProgress:
		switch next {
		case ReconciliationAdjustmentStatusCompleted, ReconciliationAdjustmentStatusCancelled:
			return true
		}
		return false
	case ReconciliationAdjustmentStatusCompleted:
		switch next {
		case ReconciliationAdjustmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationAdjustment) MoveTo(next ReconciliationAdjustmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation adjustment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "reconciliation adjustment", r.Code)
}

func (r *ReconciliationAdjustment) AdjustedValue() float64 {
	return math.Round(float64(r.StartsAt)*float64(r.ReorderPoint)*100) / 100
}

func (r *ReconciliationAdjustment) Copy() *ReconciliationAdjustment {
	return &ReconciliationAdjustment{
		Code:         r.Code,
		Label:        r.Label,
		ReorderPoint: r.ReorderPoint,
		DiscountRate: r.DiscountRate,
		OwnerID:      r.OwnerID,
		MarginRate:   r.MarginRate,
		StartsAt:     r.StartsAt,
		Approved:     r.Approved,
		Name:         r.Name,
		Status:       r.Status,
	}
}

func (r *ReconciliationAdjustment) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewReconciliationAdjustment starts a reconciliation adjustment in status planned.
func NewReconciliationAdjustment(code string, label string) *ReconciliationAdjustment {
	return &ReconciliationAdjustment{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		DiscountRate: 0.0,
		OwnerID:      "",
		MarginRate:   0.0,
		StartsAt:     0,
		Approved:     false,
		Name:         "",
		Status:       ReconciliationAdjustmentStatusPlanned,
	}
}

// ReconciliationAdjustmentRule is a rule a reconciliation adjustment must pass. Check returns its problems,
// or none.
type ReconciliationAdjustmentRule interface {
	Check(item *ReconciliationAdjustment) []string
}

type ReconciliationAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ ReconciliationAdjustmentRule = (*ReconciliationAdjustmentLabelLengthRule)(nil)

func (r *ReconciliationAdjustmentLabelLengthRule) Check(item *ReconciliationAdjustment) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAdjustmentRequiredNameRule struct {
	Message string
}

var _ ReconciliationAdjustmentRule = (*ReconciliationAdjustmentRequiredNameRule)(nil)

func (r *ReconciliationAdjustmentRequiredNameRule) Check(item *ReconciliationAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationAdjustmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationAdjustmentRule = (*ReconciliationAdjustmentMarginRateRangeRule)(nil)

func (r *ReconciliationAdjustmentMarginRateRangeRule) Check(item *ReconciliationAdjustment) []string {
	value := item.MarginRate
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationAdjustmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationAdjustmentRule = (*ReconciliationAdjustmentStartsAtRangeRule)(nil)

func (r *ReconciliationAdjustmentStartsAtRangeRule) Check(item *ReconciliationAdjustment) []string {
	value := item.StartsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// ReconciliationAdjustmentValidator runs every rule of a reconciliation adjustment.
type ReconciliationAdjustmentValidator struct {
	Rules []ReconciliationAdjustmentRule
}

func (r *ReconciliationAdjustmentValidator) Validate(item *ReconciliationAdjustment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationAdjustmentValidator) RequireValid(item *ReconciliationAdjustment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationAdjustmentValidator) ValidateAll(items []*ReconciliationAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationAdjustmentValidator() *ReconciliationAdjustmentValidator {
	return &ReconciliationAdjustmentValidator{
		Rules: []ReconciliationAdjustmentRule{
			&ReconciliationAdjustmentLabelLengthRule{MaxLength: 86400},
			&ReconciliationAdjustmentRequiredNameRule{Message: "reconciliation adjustment needs a value"},
			&ReconciliationAdjustmentMarginRateRangeRule{Min: 8.8, Max: 3613.5},
			&ReconciliationAdjustmentStartsAtRangeRule{Min: 16, Max: 64},
		},
	}
}

// ReconciliationAdjustmentFactor is one step of the reconciliation adjustment calculation.
type ReconciliationAdjustmentFactor interface {
	Describe() string
	Adjust(item *ReconciliationAdjustment, value float64) float64
}

type LabelReconciliationAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationAdjustmentFactor = (*LabelReconciliationAdjustmentAdjuster)(nil)

func (l *LabelReconciliationAdjustmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelReconciliationAdjustmentAdjuster) Adjust(item *ReconciliationAdjustment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredReconciliationAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationAdjustmentFactor = (*TieredReconciliationAdjustmentAdjuster)(nil)

func (traa *TieredReconciliationAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(traa.Bounds))
}

func (traa *TieredReconciliationAdjustmentAdjuster) Adjust(item *ReconciliationAdjustment, value float64) float64 {
	for index := range len(traa.Bounds) {
		if value <= traa.Bounds[index] && index < len(traa.Rates) {
			return value * traa.Rates[index]
		}
	}
	return value
}

type PercentReconciliationAdjustmentAdjuster struct {
	Percent float64
}

var _ ReconciliationAdjustmentFactor = (*PercentReconciliationAdjustmentAdjuster)(nil)

func (p *PercentReconciliationAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationAdjustmentAdjuster) Adjust(item *ReconciliationAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ReconciliationAdjustmentEngine runs the reconciliation adjustment steps in order and keeps a trace of each.
type ReconciliationAdjustmentEngine struct {
	Steps   []ReconciliationAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationAdjustmentEngine) Price(item *ReconciliationAdjustment) float64 {
	current := item.AdjustedValue()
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

func (r *ReconciliationAdjustmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationAdjustmentEngine) EvaluateAll(items []*ReconciliationAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationAdjustmentEngine() *ReconciliationAdjustmentEngine {
	return &ReconciliationAdjustmentEngine{
		Steps: []ReconciliationAdjustmentFactor{
			&LabelReconciliationAdjustmentAdjuster{Factors: map[string]float64{"central": 1.3}},
			&TieredReconciliationAdjustmentAdjuster{
				Bounds: []float64{629.0, 4060.0, 7726.0, 8268.0},
				Rates:  []float64{0.87, 1.05, 0.93, 0.8},
			},
			&PercentReconciliationAdjustmentAdjuster{Percent: -17.6},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 98403.9,
	}
}

// ReconciliationAdjustmentView how screens and exports show a reconciliation adjustment.
type ReconciliationAdjustmentView struct {
	Code           string
	Label          string
	ReorderPoint   string
	DiscountRate   string
	OwnerID        string
	MarginRateText string
	StartsAt       string
	Approved       string
	Name           string
	StatusLabel    string
}

func ToReconciliationAdjustmentView(item *ReconciliationAdjustment) *ReconciliationAdjustmentView {
	return &ReconciliationAdjustmentView{
		Code:           text.Truncate(item.Code, 64),
		Label:          item.Label,
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		OwnerID:        text.Truncate(item.OwnerID, 80),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StartsAt:       strconv.Itoa(item.StartsAt),
		Approved:       fmt.Sprintf("%v", item.Approved),
		Name:           item.Name,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationAdjustmentViews(items []*ReconciliationAdjustment) []*ReconciliationAdjustmentView {
	views := []*ReconciliationAdjustmentView{}
	for _, item := range items {
		views = append(views, ToReconciliationAdjustmentView(item))
	}
	return views
}

func SumReconciliationAdjustmentView(view *ReconciliationAdjustmentView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedReorderPoint) + parsedDiscountRate + parsedMarginRate, nil
}

// ClassifyReconciliationAdjustment names the band a reconciliation adjustment score falls in.
func ClassifyReconciliationAdjustment(scoreValue float64) string {
	if scoreValue < 18.8 {
		return "elevated"
	}
	if scoreValue < 35.1 {
		return "high"
	}
	if scoreValue < 39.9 {
		return "minimal"
	}
	if scoreValue < 48.3 {
		return "medium"
	}
	return "critical"
}

// ProbeReconciliationAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationAdjustment() int {
	policy := retry.DefaultPolicy("reconciliation-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeReconciliationAdjustmentCode puts a reconciliation adjustment code in its canonical RA- form.
func NormalizeReconciliationAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RA-") {
		return clean
	}
	return fmt.Sprintf("RA-%v", strings.ReplaceAll(clean, " ", "-"))
}
