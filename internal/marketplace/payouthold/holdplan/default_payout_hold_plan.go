// Package holdplan holds the default payout hold plan records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package holdplan

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPayoutHoldPlanStatus where a default payout hold plan is in its life cycle.
type DefaultPayoutHoldPlanStatus string

const (
	DefaultPayoutHoldPlanStatusProposed  DefaultPayoutHoldPlanStatus = "proposed"
	DefaultPayoutHoldPlanStatusApproved  DefaultPayoutHoldPlanStatus = "approved"
	DefaultPayoutHoldPlanStatusRejected  DefaultPayoutHoldPlanStatus = "rejected"
	DefaultPayoutHoldPlanStatusWithdrawn DefaultPayoutHoldPlanStatus = "withdrawn"
)

// DefaultPayoutHoldPlan is one default payout hold plan, with what the planners need to act on it.
type DefaultPayoutHoldPlan struct {
	Code            string
	Label           string
	Amount          float64
	PackSize        int
	ExpiresAt       int
	Active          bool
	Locale          string
	ContactEmail    string
	Rate            float64
	Sequence        int
	DurationMinutes int
	Status          DefaultPayoutHoldPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPayoutHoldPlan) IsTerminal() bool {
	switch d.Status {
	case DefaultPayoutHoldPlanStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultPayoutHoldPlan) CanMoveTo(next DefaultPayoutHoldPlanStatus) bool {
	switch d.Status {
	case DefaultPayoutHoldPlanStatusProposed:
		switch next {
		case DefaultPayoutHoldPlanStatusApproved, DefaultPayoutHoldPlanStatusRejected:
			return true
		}
		return false
	case DefaultPayoutHoldPlanStatusApproved:
		switch next {
		case DefaultPayoutHoldPlanStatusRejected, DefaultPayoutHoldPlanStatusWithdrawn:
			return true
		}
		return false
	case DefaultPayoutHoldPlanStatusRejected:
		return next == DefaultPayoutHoldPlanStatusWithdrawn
	}
	return false
}

func (d *DefaultPayoutHoldPlan) MoveTo(next DefaultPayoutHoldPlanStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default payout hold plan %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPayoutHoldPlan) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default payout hold plan", d.Code)
}

func (d *DefaultPayoutHoldPlan) NetTotal() float64 {
	return math.Round(float64(d.PackSize)*d.Amount*100) / 100
}

func (d *DefaultPayoutHoldPlan) Copy() *DefaultPayoutHoldPlan {
	return &DefaultPayoutHoldPlan{
		Code:            d.Code,
		Label:           d.Label,
		Amount:          d.Amount,
		PackSize:        d.PackSize,
		ExpiresAt:       d.ExpiresAt,
		Active:          d.Active,
		Locale:          d.Locale,
		ContactEmail:    d.ContactEmail,
		Rate:            d.Rate,
		Sequence:        d.Sequence,
		DurationMinutes: d.DurationMinutes,
		Status:          d.Status,
	}
}

func (d *DefaultPayoutHoldPlan) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDefaultPayoutHoldPlan starts a default payout hold plan in status proposed.
func NewDefaultPayoutHoldPlan(code string, label string) *DefaultPayoutHoldPlan {
	return &DefaultPayoutHoldPlan{
		Code:            code,
		Label:           label,
		Amount:          0.0,
		PackSize:        0,
		ExpiresAt:       0,
		Active:          false,
		Locale:          "",
		ContactEmail:    "",
		Rate:            0.0,
		Sequence:        0,
		DurationMinutes: 0,
		Status:          DefaultPayoutHoldPlanStatusProposed,
	}
}

// DefaultPayoutHoldPlanRule is a rule a default payout hold plan must pass. Check returns its problems, or
// none.
type DefaultPayoutHoldPlanRule interface {
	Check(item *DefaultPayoutHoldPlan) []string
}

type DefaultPayoutHoldPlanActiveGuardRule struct {
	Limit float64
}

var _ DefaultPayoutHoldPlanRule = (*DefaultPayoutHoldPlanActiveGuardRule)(nil)

func (d *DefaultPayoutHoldPlanActiveGuardRule) Check(item *DefaultPayoutHoldPlan) []string {
	if item.Active && item.Amount > d.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while active", item.Amount, d.Limit)}
	}
	return []string{}
}

type DefaultPayoutHoldPlanLabelLengthRule struct {
	MaxLength int
}

var _ DefaultPayoutHoldPlanRule = (*DefaultPayoutHoldPlanLabelLengthRule)(nil)

func (d *DefaultPayoutHoldPlanLabelLengthRule) Check(item *DefaultPayoutHoldPlan) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPayoutHoldPlanCodeLengthRule struct {
	MaxLength int
}

var _ DefaultPayoutHoldPlanRule = (*DefaultPayoutHoldPlanCodeLengthRule)(nil)

func (d *DefaultPayoutHoldPlanCodeLengthRule) Check(item *DefaultPayoutHoldPlan) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPayoutHoldPlanRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultPayoutHoldPlanRule = (*DefaultPayoutHoldPlanRateRangeRule)(nil)

func (d *DefaultPayoutHoldPlanRateRangeRule) Check(item *DefaultPayoutHoldPlan) []string {
	value := item.Rate
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultPayoutHoldPlanPackSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultPayoutHoldPlanRule = (*DefaultPayoutHoldPlanPackSizeRangeRule)(nil)

func (d *DefaultPayoutHoldPlanPackSizeRangeRule) Check(item *DefaultPayoutHoldPlan) []string {
	value := item.PackSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultPayoutHoldPlanValidator runs every rule of a default payout hold plan.
type DefaultPayoutHoldPlanValidator struct {
	Rules []DefaultPayoutHoldPlanRule
}

func (d *DefaultPayoutHoldPlanValidator) Validate(item *DefaultPayoutHoldPlan) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPayoutHoldPlanValidator) RequireValid(item *DefaultPayoutHoldPlan) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPayoutHoldPlanValidator) ValidateAll(items []*DefaultPayoutHoldPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPayoutHoldPlanValidator() *DefaultPayoutHoldPlanValidator {
	return &DefaultPayoutHoldPlanValidator{
		Rules: []DefaultPayoutHoldPlanRule{
			&DefaultPayoutHoldPlanActiveGuardRule{Limit: 6.4},
			&DefaultPayoutHoldPlanLabelLengthRule{MaxLength: 80},
			&DefaultPayoutHoldPlanCodeLengthRule{MaxLength: 16},
			&DefaultPayoutHoldPlanRateRangeRule{Min: 9.4, Max: 322.7},
			&DefaultPayoutHoldPlanPackSizeRangeRule{Min: 255, Max: 1000},
		},
	}
}

// DefaultPayoutHoldPlanFactor is one step of the default payout hold plan calculation.
type DefaultPayoutHoldPlanFactor interface {
	Describe() string
	Adjust(item *DefaultPayoutHoldPlan, value float64) float64
}

type TieredDefaultPayoutHoldPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPayoutHoldPlanFactor = (*TieredDefaultPayoutHoldPlanAdjuster)(nil)

func (tdphpa *TieredDefaultPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdphpa.Bounds))
}

func (tdphpa *TieredDefaultPayoutHoldPlanAdjuster) Adjust(item *DefaultPayoutHoldPlan, value float64) float64 {
	for index := range len(tdphpa.Bounds) {
		if value <= tdphpa.Bounds[index] && index < len(tdphpa.Rates) {
			return value * tdphpa.Rates[index]
		}
	}
	return value
}

type FlaggedDefaultPayoutHoldPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPayoutHoldPlanFactor = (*FlaggedDefaultPayoutHoldPlanAdjuster)(nil)

func (f *FlaggedDefaultPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPayoutHoldPlanAdjuster) Adjust(item *DefaultPayoutHoldPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDefaultPayoutHoldPlanAdjuster struct {
	Minimum float64
}

var _ DefaultPayoutHoldPlanFactor = (*MinimumDefaultPayoutHoldPlanAdjuster)(nil)

func (m *MinimumDefaultPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultPayoutHoldPlanAdjuster) Adjust(item *DefaultPayoutHoldPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDefaultPayoutHoldPlanAdjuster struct {
	Cap float64
}

var _ DefaultPayoutHoldPlanFactor = (*CapDefaultPayoutHoldPlanAdjuster)(nil)

func (c *CapDefaultPayoutHoldPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPayoutHoldPlanAdjuster) Adjust(item *DefaultPayoutHoldPlan, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultPayoutHoldPlanEngine runs the default payout hold plan steps in order and keeps a trace of each.
type DefaultPayoutHoldPlanEngine struct {
	Steps   []DefaultPayoutHoldPlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPayoutHoldPlanEngine) Run(item *DefaultPayoutHoldPlan) float64 {
	current := item.NetTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultPayoutHoldPlanEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPayoutHoldPlanEngine) EvaluateAll(items []*DefaultPayoutHoldPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultPayoutHoldPlanEngine(flagsValue *flags.Registry) *DefaultPayoutHoldPlanEngine {
	return &DefaultPayoutHoldPlanEngine{
		Steps: []DefaultPayoutHoldPlanFactor{
			&TieredDefaultPayoutHoldPlanAdjuster{
				Bounds: []float64{288.0, 6500.0, 9404.0},
				Rates:  []float64{0.93, 1.1, 0.88},
			},
			&FlaggedDefaultPayoutHoldPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "default-payout-hold-plan-primary",
				Percent: -8.5,
			},
			&MinimumDefaultPayoutHoldPlanAdjuster{Minimum: 21.3},
			&CapDefaultPayoutHoldPlanAdjuster{Cap: 8597.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 27966.6,
	}
}

// ProbeDefaultPayoutHoldPlan runs the default retry policy against a probe that succeeds late.
func ProbeDefaultPayoutHoldPlan() int {
	policy := retry.DefaultPolicy("default-payout-hold-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDefaultPayoutHoldPlan names the band a default payout hold plan score falls in.
func ClassifyDefaultPayoutHoldPlan(score float64) string {
	if score < 54.1 {
		return "ok"
	}
	if score < 55.0 {
		return "medium"
	}
	if score < 69.3 {
		return "elevated"
	}
	if score < 82.7 {
		return "watch"
	}
	return "minimal"
}

// NormalizeDefaultPayoutHoldPlanCode puts a default payout hold plan code in its canonical DPHP- form.
func NormalizeDefaultPayoutHoldPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DPHP-") {
		return clean
	}
	return fmt.Sprintf("DPHP-%v", strings.ReplaceAll(clean, " ", "-"))
}
