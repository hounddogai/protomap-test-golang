// Package assignment holds the chargeback assignment records of vendorhub's chargeback work, and the rules,
// stores, and calculations around them.
package assignment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackAssignmentStatus where a chargeback assignment is in its life cycle.
type ChargebackAssignmentStatus string

const (
	ChargebackAssignmentStatusProposed  ChargebackAssignmentStatus = "proposed"
	ChargebackAssignmentStatusApproved  ChargebackAssignmentStatus = "approved"
	ChargebackAssignmentStatusRejected  ChargebackAssignmentStatus = "rejected"
	ChargebackAssignmentStatusWithdrawn ChargebackAssignmentStatus = "withdrawn"
)

// ChargebackAssignment is the record of a chargeback assignment and its current status.
type ChargebackAssignment struct {
	Code     string
	Title    string
	Revision int
	Amount   float64
	TaxCode  string
	Status   ChargebackAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackAssignment) IsTerminal() bool {
	switch c.Status {
	case ChargebackAssignmentStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackAssignment) CanMoveTo(next ChargebackAssignmentStatus) bool {
	switch c.Status {
	case ChargebackAssignmentStatusProposed:
		return next == ChargebackAssignmentStatusApproved || next == ChargebackAssignmentStatusRejected
	case ChargebackAssignmentStatusApproved:
		switch next {
		case ChargebackAssignmentStatusRejected, ChargebackAssignmentStatusWithdrawn:
			return true
		}
		return false
	case ChargebackAssignmentStatusRejected:
		switch next {
		case ChargebackAssignmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackAssignment) MoveTo(next ChargebackAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ChargebackAssignment) Label() string {
	return fmt.Sprintf("%v %v", "chargeback assignment", c.Code)
}

func (c *ChargebackAssignment) WeightedExposure() float64 {
	return math.Round((c.Amount+float64(c.Revision))*100) / 100
}

func (c *ChargebackAssignment) Copy() *ChargebackAssignment {
	return &ChargebackAssignment{
		Code:     c.Code,
		Title:    c.Title,
		Revision: c.Revision,
		Amount:   c.Amount,
		TaxCode:  c.TaxCode,
		Status:   c.Status,
	}
}

func (c *ChargebackAssignment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackAssignment starts a chargeback assignment in status proposed.
func NewChargebackAssignment(code string, title string) *ChargebackAssignment {
	return &ChargebackAssignment{
		Code:     code,
		Title:    title,
		Revision: 0,
		Amount:   0.0,
		TaxCode:  "",
		Status:   ChargebackAssignmentStatusProposed,
	}
}

// ChargebackAssignmentRule is a rule a chargeback assignment must pass. Check returns its problems, or none.
type ChargebackAssignmentRule interface {
	Check(item *ChargebackAssignment) []string
}

type ChargebackAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ ChargebackAssignmentRule = (*ChargebackAssignmentAllowedCodeRule)(nil)

func (c *ChargebackAssignmentAllowedCodeRule) Check(item *ChargebackAssignment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type ChargebackAssignmentRequiredCodeRule struct {
	Message string
}

var _ ChargebackAssignmentRule = (*ChargebackAssignmentRequiredCodeRule)(nil)

func (c *ChargebackAssignmentRequiredCodeRule) Check(item *ChargebackAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackAssignmentCodePrefixRule struct {
	Prefix string
}

var _ ChargebackAssignmentRule = (*ChargebackAssignmentCodePrefixRule)(nil)

func (c *ChargebackAssignmentCodePrefixRule) Check(item *ChargebackAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackAssignmentTaxCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackAssignmentRule = (*ChargebackAssignmentTaxCodeLengthRule)(nil)

func (c *ChargebackAssignmentTaxCodeLengthRule) Check(item *ChargebackAssignment) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackAssignmentValidator runs every rule of a chargeback assignment.
type ChargebackAssignmentValidator struct {
	Rules []ChargebackAssignmentRule
}

func (c *ChargebackAssignmentValidator) Validate(item *ChargebackAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackAssignmentValidator) RequireValid(item *ChargebackAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackAssignmentValidator) ValidateAll(items []*ChargebackAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackAssignmentValidator() *ChargebackAssignmentValidator {
	return &ChargebackAssignmentValidator{
		Rules: []ChargebackAssignmentRule{
			&ChargebackAssignmentAllowedCodeRule{Allowed: []string{}},
			&ChargebackAssignmentRequiredCodeRule{Message: "chargeback assignment needs a value"},
			&ChargebackAssignmentCodePrefixRule{Prefix: "OPS"},
			&ChargebackAssignmentTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// ChargebackAssignmentStep is one step of the chargeback assignment calculation.
type ChargebackAssignmentStep interface {
	Describe() string
	Adjust(item *ChargebackAssignment, value float64) float64
}

type CapChargebackAssignmentAdjuster struct {
	Cap float64
}

var _ ChargebackAssignmentStep = (*CapChargebackAssignmentAdjuster)(nil)

func (c *CapChargebackAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackAssignmentAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChargebackAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackAssignmentStep = (*TieredChargebackAssignmentAdjuster)(nil)

func (tcaa *TieredChargebackAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredChargebackAssignmentAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type RoundingChargebackAssignmentAdjuster struct {
	Step float64
}

var _ ChargebackAssignmentStep = (*RoundingChargebackAssignmentAdjuster)(nil)

func (r *RoundingChargebackAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackAssignmentAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChargebackAssignmentAdjuster struct {
	Minimum float64
}

var _ ChargebackAssignmentStep = (*MinimumChargebackAssignmentAdjuster)(nil)

func (m *MinimumChargebackAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackAssignmentAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChargebackAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackAssignmentStep = (*FlaggedChargebackAssignmentAdjuster)(nil)

func (f *FlaggedChargebackAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackAssignmentAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChargebackAssignmentAmountOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackAssignmentStep = (*ChargebackAssignmentAmountOffsetAdjuster)(nil)

func (c *ChargebackAssignmentAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", c.Weight)
}

func (c *ChargebackAssignmentAmountOffsetAdjuster) Adjust(item *ChargebackAssignment, value float64) float64 {
	return value + item.Amount*c.Weight
}

// ChargebackAssignmentEngine runs the chargeback assignment steps in order and keeps a trace of each.
type ChargebackAssignmentEngine struct {
	Steps   []ChargebackAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackAssignmentEngine) Run(item *ChargebackAssignment) float64 {
	current := item.WeightedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackAssignmentEngine) EvaluateAll(items []*ChargebackAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackAssignmentEngine(flagsValue *flags.Registry) *ChargebackAssignmentEngine {
	return &ChargebackAssignmentEngine{
		Steps: []ChargebackAssignmentStep{
			&CapChargebackAssignmentAdjuster{Cap: 23485.0},
			&TieredChargebackAssignmentAdjuster{
				Bounds: []float64{1199.0, 2302.0, 3374.0, 8517.0},
				Rates:  []float64{1.2, 0.93, 0.86, 0.99},
			},
			&RoundingChargebackAssignmentAdjuster{Step: 0.1},
			&MinimumChargebackAssignmentAdjuster{Minimum: 9.7},
			&FlaggedChargebackAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-assignment-seasonal",
				Percent: 4.0,
			},
			&ChargebackAssignmentAmountOffsetAdjuster{Weight: 1.96},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 54196.7,
	}
}

// ChargebackAssignmentView how screens and exports show a chargeback assignment.
type ChargebackAssignmentView struct {
	Code        string
	Title       string
	Revision    string
	Amount      string
	TaxCode     string
	StatusLabel string
}

func ToChargebackAssignmentView(item *ChargebackAssignment) *ChargebackAssignmentView {
	return &ChargebackAssignmentView{
		Code:        item.Code,
		Title:       item.Title,
		Revision:    strconv.Itoa(item.Revision),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		TaxCode:     item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackAssignmentViews(items []*ChargebackAssignment) []*ChargebackAssignmentView {
	views := []*ChargebackAssignmentView{}
	for _, item := range items {
		views = append(views, ToChargebackAssignmentView(item))
	}
	return views
}

func SumChargebackAssignmentView(view *ChargebackAssignmentView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedRevision) + parsedAmount, nil
}

func ChargebackAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func ChargebackAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ChargebackAssignmentBudgetFit counts how many amounts fit in a budget of 98330.0, in order.
func ChargebackAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98330.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChargebackAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
