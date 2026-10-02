package ledger

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalScheduleStatus where a order proposal schedule is in its life cycle.
type OrderProposalScheduleStatus string

const (
	OrderProposalScheduleStatusDraft     OrderProposalScheduleStatus = "draft"
	OrderProposalScheduleStatusPending   OrderProposalScheduleStatus = "pending"
	OrderProposalScheduleStatusActive    OrderProposalScheduleStatus = "active"
	OrderProposalScheduleStatusSuspended OrderProposalScheduleStatus = "suspended"
	OrderProposalScheduleStatusClosed    OrderProposalScheduleStatus = "closed"
)

// OrderProposalSchedule is the record of a order proposal schedule and its current status.
type OrderProposalSchedule struct {
	Code         string
	Title        string
	UpdatedAt    int
	ListPrice    float64
	Margin       float64
	Quantity     int
	DiscountRate float64
	Minimum      float64
	ContactEmail string
	Timezone     string
	Ratio        float64
	Status       OrderProposalScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalSchedule) IsTerminal() bool {
	switch o.Status {
	case OrderProposalScheduleStatusClosed:
		return true
	}
	return false
}

func (o *OrderProposalSchedule) CanMoveTo(next OrderProposalScheduleStatus) bool {
	switch o.Status {
	case OrderProposalScheduleStatusDraft:
		switch next {
		case OrderProposalScheduleStatusActive, OrderProposalScheduleStatusSuspended:
			return true
		}
		return false
	case OrderProposalScheduleStatusPending:
		switch next {
		case OrderProposalScheduleStatusActive, OrderProposalScheduleStatusClosed:
			return true
		}
		return false
	case OrderProposalScheduleStatusActive:
		return next == OrderProposalScheduleStatusSuspended || next == OrderProposalScheduleStatusClosed
	case OrderProposalScheduleStatusSuspended:
		return next == OrderProposalScheduleStatusClosed
	}
	return false
}

func (o *OrderProposalSchedule) MoveTo(next OrderProposalScheduleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal schedule %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Title)
}

func (o *OrderProposalSchedule) WeightedTotal() float64 {
	return math.Round((float64(o.UpdatedAt)+float64(o.Quantity))*100) / 100
}

func (o *OrderProposalSchedule) Copy() *OrderProposalSchedule {
	return &OrderProposalSchedule{
		Code:         o.Code,
		Title:        o.Title,
		UpdatedAt:    o.UpdatedAt,
		ListPrice:    o.ListPrice,
		Margin:       o.Margin,
		Quantity:     o.Quantity,
		DiscountRate: o.DiscountRate,
		Minimum:      o.Minimum,
		ContactEmail: o.ContactEmail,
		Timezone:     o.Timezone,
		Ratio:        o.Ratio,
		Status:       o.Status,
	}
}

func (o *OrderProposalSchedule) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalSchedule starts a order proposal schedule in status draft.
func NewOrderProposalSchedule(code string, title string) *OrderProposalSchedule {
	return &OrderProposalSchedule{
		Code:         code,
		Title:        title,
		UpdatedAt:    0,
		ListPrice:    0.0,
		Margin:       0.0,
		Quantity:     0,
		DiscountRate: 0.0,
		Minimum:      0.0,
		ContactEmail: "",
		Timezone:     "",
		Ratio:        0.0,
		Status:       OrderProposalScheduleStatusDraft,
	}
}

// OrderProposalScheduleRule is a rule a order proposal schedule must pass. Check returns its problems, or
// none.
type OrderProposalScheduleRule interface {
	Check(item *OrderProposalSchedule) []string
}

type OrderProposalScheduleRequiredTimezoneRule struct {
	Message string
}

var _ OrderProposalScheduleRule = (*OrderProposalScheduleRequiredTimezoneRule)(nil)

func (o *OrderProposalScheduleRequiredTimezoneRule) Check(item *OrderProposalSchedule) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalScheduleRequiredCodeRule struct {
	Message string
}

var _ OrderProposalScheduleRule = (*OrderProposalScheduleRequiredCodeRule)(nil)

func (o *OrderProposalScheduleRequiredCodeRule) Check(item *OrderProposalSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalScheduleTitleLengthRule struct {
	MaxLength int
}

var _ OrderProposalScheduleRule = (*OrderProposalScheduleTitleLengthRule)(nil)

func (o *OrderProposalScheduleTitleLengthRule) Check(item *OrderProposalSchedule) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OrderProposalScheduleValidator runs every rule of a order proposal schedule.
type OrderProposalScheduleValidator struct {
	Rules []OrderProposalScheduleRule
}

func (o *OrderProposalScheduleValidator) Validate(item *OrderProposalSchedule) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalScheduleValidator) RequireValid(item *OrderProposalSchedule) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalScheduleValidator) ValidateAll(items []*OrderProposalSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalScheduleValidator() *OrderProposalScheduleValidator {
	return &OrderProposalScheduleValidator{
		Rules: []OrderProposalScheduleRule{
			&OrderProposalScheduleRequiredTimezoneRule{Message: "order proposal schedule needs a value"},
			&OrderProposalScheduleRequiredCodeRule{Message: "order proposal schedule needs this field"},
			&OrderProposalScheduleTitleLengthRule{MaxLength: 32},
		},
	}
}

// OrderProposalScheduleStep is one step of the order proposal schedule calculation.
type OrderProposalScheduleStep interface {
	Describe() string
	Adjust(item *OrderProposalSchedule, value float64) float64
}

type TieredOrderProposalScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalScheduleStep = (*TieredOrderProposalScheduleAdjuster)(nil)

func (topsa *TieredOrderProposalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topsa.Bounds))
}

func (topsa *TieredOrderProposalScheduleAdjuster) Adjust(item *OrderProposalSchedule, value float64) float64 {
	for index := range len(topsa.Bounds) {
		if value <= topsa.Bounds[index] && index < len(topsa.Rates) {
			return value * topsa.Rates[index]
		}
	}
	return value
}

type MinimumOrderProposalScheduleAdjuster struct {
	Minimum float64
}

var _ OrderProposalScheduleStep = (*MinimumOrderProposalScheduleAdjuster)(nil)

func (m *MinimumOrderProposalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalScheduleAdjuster) Adjust(item *OrderProposalSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOrderProposalScheduleAdjuster struct {
	Step float64
}

var _ OrderProposalScheduleStep = (*RoundingOrderProposalScheduleAdjuster)(nil)

func (r *RoundingOrderProposalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalScheduleAdjuster) Adjust(item *OrderProposalSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentOrderProposalScheduleAdjuster struct {
	Percent float64
}

var _ OrderProposalScheduleStep = (*PercentOrderProposalScheduleAdjuster)(nil)

func (p *PercentOrderProposalScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalScheduleAdjuster) Adjust(item *OrderProposalSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OrderProposalScheduleEngine runs the order proposal schedule steps in order and keeps a trace of each.
type OrderProposalScheduleEngine struct {
	Steps   []OrderProposalScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalScheduleEngine) Run(item *OrderProposalSchedule) float64 {
	current := item.WeightedTotal()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalScheduleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalScheduleEngine) EvaluateAll(items []*OrderProposalSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOrderProposalScheduleEngine() *OrderProposalScheduleEngine {
	return &OrderProposalScheduleEngine{
		Steps: []OrderProposalScheduleStep{
			&TieredOrderProposalScheduleAdjuster{
				Bounds: []float64{626.0, 1179.0, 1303.0, 5187.0},
				Rates:  []float64{0.94, 1.16, 1.01, 0.83},
			},
			&MinimumOrderProposalScheduleAdjuster{Minimum: 23.4},
			&RoundingOrderProposalScheduleAdjuster{Step: 0.5},
			&PercentOrderProposalScheduleAdjuster{Percent: 11.6},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 96985.8,
	}
}

// NormalizeOrderProposalScheduleCode puts a order proposal schedule code in its canonical OPS- form.
func NormalizeOrderProposalScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPS-") {
		return clean
	}
	return fmt.Sprintf("OPS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OrderProposalScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
