package summary

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPlanogramAgreementStatus where a lenient planogram agreement is in its life cycle.
type LenientPlanogramAgreementStatus string

const (
	LenientPlanogramAgreementStatusPlanned    LenientPlanogramAgreementStatus = "planned"
	LenientPlanogramAgreementStatusScheduled  LenientPlanogramAgreementStatus = "scheduled"
	LenientPlanogramAgreementStatusInProgress LenientPlanogramAgreementStatus = "in_progress"
	LenientPlanogramAgreementStatusCompleted  LenientPlanogramAgreementStatus = "completed"
	LenientPlanogramAgreementStatusCancelled  LenientPlanogramAgreementStatus = "cancelled"
)

// LenientPlanogramAgreement is a lenient planogram agreement. Its code is unique within a tenant.
type LenientPlanogramAgreement struct {
	Code     string
	Title    string
	Notes    string
	Tags     []string
	Category string
	Quantity int
	Status   LenientPlanogramAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPlanogramAgreement) IsTerminal() bool {
	switch l.Status {
	case LenientPlanogramAgreementStatusCancelled:
		return true
	}
	return false
}

func (l *LenientPlanogramAgreement) CanMoveTo(next LenientPlanogramAgreementStatus) bool {
	switch l.Status {
	case LenientPlanogramAgreementStatusPlanned:
		switch next {
		case LenientPlanogramAgreementStatusCompleted, LenientPlanogramAgreementStatusCancelled:
			return true
		}
		return false
	case LenientPlanogramAgreementStatusScheduled:
		switch next {
		case LenientPlanogramAgreementStatusCompleted:
			return true
		}
		return false
	case LenientPlanogramAgreementStatusInProgress:
		return next == LenientPlanogramAgreementStatusCancelled
	case LenientPlanogramAgreementStatusCompleted:
		switch next {
		case LenientPlanogramAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPlanogramAgreement) MoveTo(next LenientPlanogramAgreementStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient planogram agreement %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientPlanogramAgreement) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LenientPlanogramAgreement) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LenientPlanogramAgreement) MeasuredValue() float64 {
	return float64(l.Quantity)
}

func (l *LenientPlanogramAgreement) Copy() *LenientPlanogramAgreement {
	return &LenientPlanogramAgreement{
		Code:     l.Code,
		Title:    l.Title,
		Notes:    l.Notes,
		Tags:     l.Tags,
		Category: l.Category,
		Quantity: l.Quantity,
		Status:   l.Status,
	}
}

func (l *LenientPlanogramAgreement) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLenientPlanogramAgreement starts a lenient planogram agreement in status planned.
func NewLenientPlanogramAgreement(code string, title string) *LenientPlanogramAgreement {
	return &LenientPlanogramAgreement{
		Code:     code,
		Title:    title,
		Notes:    "",
		Tags:     []string{},
		Category: "",
		Quantity: 0,
		Status:   LenientPlanogramAgreementStatusPlanned,
	}
}

// LenientPlanogramAgreementRule is a rule a lenient planogram agreement must pass. Check returns its
// problems, or none.
type LenientPlanogramAgreementRule interface {
	Check(item *LenientPlanogramAgreement) []string
}

type LenientPlanogramAgreementQuantityRangeRule struct {
	Min int
	Max int
}

var _ LenientPlanogramAgreementRule = (*LenientPlanogramAgreementQuantityRangeRule)(nil)

func (l *LenientPlanogramAgreementQuantityRangeRule) Check(item *LenientPlanogramAgreement) []string {
	value := item.Quantity
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientPlanogramAgreementRequiredNotesRule struct {
	Message string
}

var _ LenientPlanogramAgreementRule = (*LenientPlanogramAgreementRequiredNotesRule)(nil)

func (l *LenientPlanogramAgreementRequiredNotesRule) Check(item *LenientPlanogramAgreement) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPlanogramAgreementCategoryLengthRule struct {
	MaxLength int
}

var _ LenientPlanogramAgreementRule = (*LenientPlanogramAgreementCategoryLengthRule)(nil)

func (l *LenientPlanogramAgreementCategoryLengthRule) Check(item *LenientPlanogramAgreement) []string {
	size := len(item.Category)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientPlanogramAgreementValidator runs every rule of a lenient planogram agreement.
type LenientPlanogramAgreementValidator struct {
	Rules []LenientPlanogramAgreementRule
}

func (l *LenientPlanogramAgreementValidator) Validate(item *LenientPlanogramAgreement) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientPlanogramAgreementValidator) RequireValid(item *LenientPlanogramAgreement) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPlanogramAgreementValidator) ValidateAll(items []*LenientPlanogramAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPlanogramAgreementValidator() *LenientPlanogramAgreementValidator {
	return &LenientPlanogramAgreementValidator{
		Rules: []LenientPlanogramAgreementRule{
			&LenientPlanogramAgreementQuantityRangeRule{Min: 64, Max: 80},
			&LenientPlanogramAgreementRequiredNotesRule{Message: "lenient planogram agreement needs this field"},
			&LenientPlanogramAgreementCategoryLengthRule{MaxLength: 1000},
		},
	}
}

// LenientPlanogramAgreementAdjuster is one step of the lenient planogram agreement calculation.
type LenientPlanogramAgreementAdjuster interface {
	Describe() string
	Adjust(item *LenientPlanogramAgreement, value float64) float64
}

type MinimumLenientPlanogramAgreementAdjuster struct {
	Minimum float64
}

var _ LenientPlanogramAgreementAdjuster = (*MinimumLenientPlanogramAgreementAdjuster)(nil)

func (m *MinimumLenientPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientPlanogramAgreementAdjuster) Adjust(item *LenientPlanogramAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLenientPlanogramAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPlanogramAgreementAdjuster = (*TieredLenientPlanogramAgreementAdjuster)(nil)

func (tlpaa *TieredLenientPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpaa.Bounds))
}

func (tlpaa *TieredLenientPlanogramAgreementAdjuster) Adjust(item *LenientPlanogramAgreement, value float64) float64 {
	for index := range len(tlpaa.Bounds) {
		if value <= tlpaa.Bounds[index] && index < len(tlpaa.Rates) {
			return value * tlpaa.Rates[index]
		}
	}
	return value
}

type LenientPlanogramAgreementQuantityOffsetAdjuster struct {
	Weight float64
}

var _ LenientPlanogramAgreementAdjuster = (*LenientPlanogramAgreementQuantityOffsetAdjuster)(nil)

func (l *LenientPlanogramAgreementQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", l.Weight)
}

func (l *LenientPlanogramAgreementQuantityOffsetAdjuster) Adjust(item *LenientPlanogramAgreement, value float64) float64 {
	return value + float64(item.Quantity)*l.Weight
}

type CategoryLenientPlanogramAgreementAdjuster struct {
	Factors map[string]float64
}

var _ LenientPlanogramAgreementAdjuster = (*CategoryLenientPlanogramAgreementAdjuster)(nil)

func (c *CategoryLenientPlanogramAgreementAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLenientPlanogramAgreementAdjuster) Adjust(item *LenientPlanogramAgreement, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LenientPlanogramAgreementEngine runs the lenient planogram agreement steps in order and keeps a trace of
// each.
type LenientPlanogramAgreementEngine struct {
	Steps   []LenientPlanogramAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPlanogramAgreementEngine) Evaluate(item *LenientPlanogramAgreement) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientPlanogramAgreementEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPlanogramAgreementEngine) EvaluateAll(items []*LenientPlanogramAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientPlanogramAgreementEngine() *LenientPlanogramAgreementEngine {
	return &LenientPlanogramAgreementEngine{
		Steps: []LenientPlanogramAgreementAdjuster{
			&MinimumLenientPlanogramAgreementAdjuster{Minimum: 25.4},
			&TieredLenientPlanogramAgreementAdjuster{
				Bounds: []float64{307.0, 3972.0, 4594.0, 8555.0},
				Rates:  []float64{0.88, 0.82, 0.86, 1.04},
			},
			&LenientPlanogramAgreementQuantityOffsetAdjuster{Weight: 1.26},
			&CategoryLenientPlanogramAgreementAdjuster{Factors: map[string]float64{"retail": 0.87}},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 2217.0,
	}
}

// ClassifyLenientPlanogramAgreement names the band a lenient planogram agreement score falls in.
func ClassifyLenientPlanogramAgreement(score float64) string {
	if score < 56.9 {
		return "high"
	}
	if score < 58.8 {
		return "low"
	}
	if score < 98.3 {
		return "medium"
	}
	return "watch"
}

func LenientPlanogramAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
