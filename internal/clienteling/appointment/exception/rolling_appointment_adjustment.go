package exception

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

// RollingAppointmentAdjustmentStatus where a rolling appointment adjustment is in its life cycle.
type RollingAppointmentAdjustmentStatus string

const (
	RollingAppointmentAdjustmentStatusOpen     RollingAppointmentAdjustmentStatus = "open"
	RollingAppointmentAdjustmentStatusInReview RollingAppointmentAdjustmentStatus = "in_review"
	RollingAppointmentAdjustmentStatusResolved RollingAppointmentAdjustmentStatus = "resolved"
	RollingAppointmentAdjustmentStatusReopened RollingAppointmentAdjustmentStatus = "reopened"
	RollingAppointmentAdjustmentStatusArchived RollingAppointmentAdjustmentStatus = "archived"
)

// RollingAppointmentAdjustment is a rolling appointment adjustment as the appointment team keeps it.
type RollingAppointmentAdjustment struct {
	Code       string
	Label      string
	Priority   int
	Threshold  float64
	Margin     float64
	Attributes map[string]string
	BatchSize  int
	Ratio      float64
	Region     string
	Revision   int
	Status     RollingAppointmentAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingAppointmentAdjustment) IsTerminal() bool {
	switch r.Status {
	case RollingAppointmentAdjustmentStatusArchived:
		return true
	}
	return false
}

func (r *RollingAppointmentAdjustment) CanMoveTo(next RollingAppointmentAdjustmentStatus) bool {
	switch r.Status {
	case RollingAppointmentAdjustmentStatusOpen:
		return next == RollingAppointmentAdjustmentStatusArchived
	case RollingAppointmentAdjustmentStatusInReview:
		switch next {
		case RollingAppointmentAdjustmentStatusReopened:
			return true
		}
		return false
	case RollingAppointmentAdjustmentStatusResolved:
		return next == RollingAppointmentAdjustmentStatusReopened
	case RollingAppointmentAdjustmentStatusReopened:
		switch next {
		case RollingAppointmentAdjustmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RollingAppointmentAdjustment) MoveTo(next RollingAppointmentAdjustmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling appointment adjustment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RollingAppointmentAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingAppointmentAdjustment) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingAppointmentAdjustment) EffectiveExposure() float64 {
	return math.Round((float64(r.Priority)+r.Threshold)*100) / 100
}

func (r *RollingAppointmentAdjustment) Copy() *RollingAppointmentAdjustment {
	return &RollingAppointmentAdjustment{
		Code:       r.Code,
		Label:      r.Label,
		Priority:   r.Priority,
		Threshold:  r.Threshold,
		Margin:     r.Margin,
		Attributes: r.Attributes,
		BatchSize:  r.BatchSize,
		Ratio:      r.Ratio,
		Region:     r.Region,
		Revision:   r.Revision,
		Status:     r.Status,
	}
}

func (r *RollingAppointmentAdjustment) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRollingAppointmentAdjustment starts a rolling appointment adjustment in status open.
func NewRollingAppointmentAdjustment(code string, label string) *RollingAppointmentAdjustment {
	return &RollingAppointmentAdjustment{
		Code:       code,
		Label:      label,
		Priority:   0,
		Threshold:  0.0,
		Margin:     0.0,
		Attributes: map[string]string{},
		BatchSize:  0,
		Ratio:      0.0,
		Region:     "",
		Revision:   0,
		Status:     RollingAppointmentAdjustmentStatusOpen,
	}
}

// RollingAppointmentAdjustmentRule is a rule a rolling appointment adjustment must pass. Check returns its
// problems, or none.
type RollingAppointmentAdjustmentRule interface {
	Check(item *RollingAppointmentAdjustment) []string
}

type RollingAppointmentAdjustmentRequiredLabelRule struct {
	Message string
}

var _ RollingAppointmentAdjustmentRule = (*RollingAppointmentAdjustmentRequiredLabelRule)(nil)

func (r *RollingAppointmentAdjustmentRequiredLabelRule) Check(item *RollingAppointmentAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingAppointmentAdjustmentBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RollingAppointmentAdjustmentRule = (*RollingAppointmentAdjustmentBatchSizeRangeRule)(nil)

func (r *RollingAppointmentAdjustmentBatchSizeRangeRule) Check(item *RollingAppointmentAdjustment) []string {
	value := item.BatchSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, r.Max))
	}
	return problems
}

type RollingAppointmentAdjustmentMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RollingAppointmentAdjustmentRule = (*RollingAppointmentAdjustmentMarginRangeRule)(nil)

func (r *RollingAppointmentAdjustmentMarginRangeRule) Check(item *RollingAppointmentAdjustment) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingAppointmentAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ RollingAppointmentAdjustmentRule = (*RollingAppointmentAdjustmentCodeLengthRule)(nil)

func (r *RollingAppointmentAdjustmentCodeLengthRule) Check(item *RollingAppointmentAdjustment) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingAppointmentAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ RollingAppointmentAdjustmentRule = (*RollingAppointmentAdjustmentLabelLengthRule)(nil)

func (r *RollingAppointmentAdjustmentLabelLengthRule) Check(item *RollingAppointmentAdjustment) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingAppointmentAdjustmentValidator runs every rule of a rolling appointment adjustment.
type RollingAppointmentAdjustmentValidator struct {
	Rules []RollingAppointmentAdjustmentRule
}

func (r *RollingAppointmentAdjustmentValidator) Validate(item *RollingAppointmentAdjustment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingAppointmentAdjustmentValidator) RequireValid(item *RollingAppointmentAdjustment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingAppointmentAdjustmentValidator) ValidateAll(items []*RollingAppointmentAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingAppointmentAdjustmentValidator() *RollingAppointmentAdjustmentValidator {
	return &RollingAppointmentAdjustmentValidator{
		Rules: []RollingAppointmentAdjustmentRule{
			&RollingAppointmentAdjustmentRequiredLabelRule{
				Message: "rolling appointment adjustment needs an entry",
			},
			&RollingAppointmentAdjustmentBatchSizeRangeRule{Min: 64, Max: 86400},
			&RollingAppointmentAdjustmentMarginRangeRule{Min: 1.5, Max: 2310.6},
			&RollingAppointmentAdjustmentCodeLengthRule{MaxLength: 32},
			&RollingAppointmentAdjustmentLabelLengthRule{MaxLength: 80},
		},
	}
}

// RollingAppointmentAdjustmentAdjuster is one step of the rolling appointment adjustment calculation.
type RollingAppointmentAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *RollingAppointmentAdjustment, value float64) float64
}

type RoundingRollingAppointmentAdjustmentAdjuster struct {
	Step float64
}

var _ RollingAppointmentAdjustmentAdjuster = (*RoundingRollingAppointmentAdjustmentAdjuster)(nil)

func (r *RoundingRollingAppointmentAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingAppointmentAdjustmentAdjuster) Adjust(item *RollingAppointmentAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumRollingAppointmentAdjustmentAdjuster struct {
	Minimum float64
}

var _ RollingAppointmentAdjustmentAdjuster = (*MinimumRollingAppointmentAdjustmentAdjuster)(nil)

func (m *MinimumRollingAppointmentAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingAppointmentAdjustmentAdjuster) Adjust(item *RollingAppointmentAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRollingAppointmentAdjustmentAdjuster struct {
	Percent float64
}

var _ RollingAppointmentAdjustmentAdjuster = (*PercentRollingAppointmentAdjustmentAdjuster)(nil)

func (p *PercentRollingAppointmentAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingAppointmentAdjustmentAdjuster) Adjust(item *RollingAppointmentAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RollingAppointmentAdjustmentEngine runs the rolling appointment adjustment steps in order and keeps a trace
// of each.
type RollingAppointmentAdjustmentEngine struct {
	Steps   []RollingAppointmentAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingAppointmentAdjustmentEngine) Compute(item *RollingAppointmentAdjustment) float64 {
	current := item.EffectiveExposure()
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

func (r *RollingAppointmentAdjustmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingAppointmentAdjustmentEngine) EvaluateAll(items []*RollingAppointmentAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingAppointmentAdjustmentEngine() *RollingAppointmentAdjustmentEngine {
	return &RollingAppointmentAdjustmentEngine{
		Steps: []RollingAppointmentAdjustmentAdjuster{
			&RoundingRollingAppointmentAdjustmentAdjuster{Step: 0.05},
			&MinimumRollingAppointmentAdjustmentAdjuster{Minimum: 13.7},
			&PercentRollingAppointmentAdjustmentAdjuster{Percent: -5.4},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 57248.0,
	}
}

// RollingAppointmentAdjustmentView how screens and exports show a rolling appointment adjustment.
type RollingAppointmentAdjustmentView struct {
	Code         string
	Label        string
	Priority     string
	Threshold    string
	Margin       string
	BatchSize    string
	RatioText    string
	Region       string
	RevisionText string
	StatusLabel  string
}

func ToRollingAppointmentAdjustmentView(item *RollingAppointmentAdjustment) *RollingAppointmentAdjustmentView {
	return &RollingAppointmentAdjustmentView{
		Code:         text.Truncate(item.Code, 80),
		Label:        item.Label,
		Priority:     strconv.Itoa(item.Priority),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Region:       item.Region,
		RevisionText: strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingAppointmentAdjustmentViews(items []*RollingAppointmentAdjustment) []*RollingAppointmentAdjustmentView {
	views := []*RollingAppointmentAdjustmentView{}
	for _, item := range items {
		views = append(views, ToRollingAppointmentAdjustmentView(item))
	}
	return views
}

func SumRollingAppointmentAdjustmentView(view *RollingAppointmentAdjustmentView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedPriority) + parsedThreshold + parsedMargin, nil
}

func RollingAppointmentAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRollingAppointmentAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingAppointmentAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
