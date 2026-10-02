package chargebackpreference

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackReservationStatus where a chargeback reservation is in its life cycle.
type ChargebackReservationStatus string

const (
	ChargebackReservationStatusRequested ChargebackReservationStatus = "requested"
	ChargebackReservationStatusGranted   ChargebackReservationStatus = "granted"
	ChargebackReservationStatusRevoked   ChargebackReservationStatus = "revoked"
	ChargebackReservationStatusExpired   ChargebackReservationStatus = "expired"
)

// ChargebackReservation is a chargeback reservation as the chargeback team keeps it.
type ChargebackReservation struct {
	Code         string
	Label        string
	Attributes   map[string]string
	LeadTimeDays int
	OwnerID      string
	Status       ChargebackReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackReservation) IsTerminal() bool {
	switch c.Status {
	case ChargebackReservationStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackReservation) CanMoveTo(next ChargebackReservationStatus) bool {
	switch c.Status {
	case ChargebackReservationStatusRequested:
		return next == ChargebackReservationStatusGranted || next == ChargebackReservationStatusRevoked
	case ChargebackReservationStatusGranted:
		return next == ChargebackReservationStatusRevoked || next == ChargebackReservationStatusExpired
	case ChargebackReservationStatusRevoked:
		return next == ChargebackReservationStatusExpired
	}
	return false
}

func (c *ChargebackReservation) MoveTo(next ChargebackReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ChargebackReservation) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ChargebackReservation) MeasuredValue() float64 {
	return float64(c.LeadTimeDays)
}

func (c *ChargebackReservation) Copy() *ChargebackReservation {
	return &ChargebackReservation{
		Code:         c.Code,
		Label:        c.Label,
		Attributes:   c.Attributes,
		LeadTimeDays: c.LeadTimeDays,
		OwnerID:      c.OwnerID,
		Status:       c.Status,
	}
}

func (c *ChargebackReservation) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackReservation starts a chargeback reservation in status requested.
func NewChargebackReservation(code string, label string) *ChargebackReservation {
	return &ChargebackReservation{
		Code:         code,
		Label:        label,
		Attributes:   map[string]string{},
		LeadTimeDays: 0,
		OwnerID:      "",
		Status:       ChargebackReservationStatusRequested,
	}
}

// ChargebackReservationRule is a rule a chargeback reservation must pass. Check returns its problems, or
// none.
type ChargebackReservationRule interface {
	Check(item *ChargebackReservation) []string
}

type ChargebackReservationRequiredOwnerIDRule struct {
	Message string
}

var _ ChargebackReservationRule = (*ChargebackReservationRequiredOwnerIDRule)(nil)

func (c *ChargebackReservationRequiredOwnerIDRule) Check(item *ChargebackReservation) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackReservationOwnerIDLengthRule struct {
	MaxLength int
}

var _ ChargebackReservationRule = (*ChargebackReservationOwnerIDLengthRule)(nil)

func (c *ChargebackReservationOwnerIDLengthRule) Check(item *ChargebackReservation) []string {
	size := len(item.OwnerID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackReservationRequiredLabelRule struct {
	Message string
}

var _ ChargebackReservationRule = (*ChargebackReservationRequiredLabelRule)(nil)

func (c *ChargebackReservationRequiredLabelRule) Check(item *ChargebackReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackReservationLabelLengthRule struct {
	MaxLength int
}

var _ ChargebackReservationRule = (*ChargebackReservationLabelLengthRule)(nil)

func (c *ChargebackReservationLabelLengthRule) Check(item *ChargebackReservation) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackReservationCodePrefixRule struct {
	Prefix string
}

var _ ChargebackReservationRule = (*ChargebackReservationCodePrefixRule)(nil)

func (c *ChargebackReservationCodePrefixRule) Check(item *ChargebackReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackReservationCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackReservationRule = (*ChargebackReservationCodeLengthRule)(nil)

func (c *ChargebackReservationCodeLengthRule) Check(item *ChargebackReservation) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackReservationValidator runs every rule of a chargeback reservation.
type ChargebackReservationValidator struct {
	Rules []ChargebackReservationRule
}

func (c *ChargebackReservationValidator) Validate(item *ChargebackReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackReservationValidator) RequireValid(item *ChargebackReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackReservationValidator) ValidateAll(items []*ChargebackReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackReservationValidator() *ChargebackReservationValidator {
	return &ChargebackReservationValidator{
		Rules: []ChargebackReservationRule{
			&ChargebackReservationRequiredOwnerIDRule{Message: "chargeback reservation needs an entry"},
			&ChargebackReservationOwnerIDLengthRule{MaxLength: 255},
			&ChargebackReservationRequiredLabelRule{Message: "chargeback reservation needs a value"},
			&ChargebackReservationLabelLengthRule{MaxLength: 16},
			&ChargebackReservationCodePrefixRule{Prefix: "Q"},
			&ChargebackReservationCodeLengthRule{MaxLength: 16},
		},
	}
}

// ChargebackReservationAdjuster is one step of the chargeback reservation calculation.
type ChargebackReservationAdjuster interface {
	Describe() string
	Adjust(item *ChargebackReservation, value float64) float64
}

type MinimumChargebackReservationAdjuster struct {
	Minimum float64
}

var _ ChargebackReservationAdjuster = (*MinimumChargebackReservationAdjuster)(nil)

func (m *MinimumChargebackReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackReservationAdjuster) Adjust(item *ChargebackReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredChargebackReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackReservationAdjuster = (*TieredChargebackReservationAdjuster)(nil)

func (tcra *TieredChargebackReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredChargebackReservationAdjuster) Adjust(item *ChargebackReservation, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type ChargebackReservationLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackReservationAdjuster = (*ChargebackReservationLeadTimeDaysOffsetAdjuster)(nil)

func (c *ChargebackReservationLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", c.Weight)
}

func (c *ChargebackReservationLeadTimeDaysOffsetAdjuster) Adjust(item *ChargebackReservation, value float64) float64 {
	return value + float64(item.LeadTimeDays)*c.Weight
}

type PercentChargebackReservationAdjuster struct {
	Percent float64
}

var _ ChargebackReservationAdjuster = (*PercentChargebackReservationAdjuster)(nil)

func (p *PercentChargebackReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackReservationAdjuster) Adjust(item *ChargebackReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChargebackReservationEngine runs the chargeback reservation steps in order and keeps a trace of each.
type ChargebackReservationEngine struct {
	Steps   []ChargebackReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackReservationEngine) Compute(item *ChargebackReservation) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackReservationEngine) EvaluateAll(items []*ChargebackReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackReservationEngine() *ChargebackReservationEngine {
	return &ChargebackReservationEngine{
		Steps: []ChargebackReservationAdjuster{
			&MinimumChargebackReservationAdjuster{Minimum: 41.8},
			&TieredChargebackReservationAdjuster{
				Bounds: []float64{7588.0, 8438.0, 8580.0},
				Rates:  []float64{0.95, 0.96, 0.86},
			},
			&ChargebackReservationLeadTimeDaysOffsetAdjuster{Weight: 0.47},
			&PercentChargebackReservationAdjuster{Percent: -4.2},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 59086.5,
	}
}

// ClassifyChargebackReservation names the band a chargeback reservation score falls in.
func ClassifyChargebackReservation(score float64) string {
	if score < 12.1 {
		return "low"
	}
	if score < 15.3 {
		return "ok"
	}
	if score < 25.4 {
		return "minimal"
	}
	if score < 76.0 {
		return "elevated"
	}
	return "medium"
}

// NormalizeChargebackReservationCode puts a chargeback reservation code in its canonical CR- form.
func NormalizeChargebackReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ChargebackReservationBudgetFit counts how many amounts fit in a budget of 59795.0, in order.
func ChargebackReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59795.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
