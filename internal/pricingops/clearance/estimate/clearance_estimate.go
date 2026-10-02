// Package estimate holds the clearance estimate records of pricingops's clearance work, and the rules,
// stores, and calculations around them.
package estimate

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceEstimateStatus where a clearance estimate is in its life cycle.
type ClearanceEstimateStatus string

const (
	ClearanceEstimateStatusOpen     ClearanceEstimateStatus = "open"
	ClearanceEstimateStatusInReview ClearanceEstimateStatus = "in_review"
	ClearanceEstimateStatusResolved ClearanceEstimateStatus = "resolved"
	ClearanceEstimateStatusReopened ClearanceEstimateStatus = "reopened"
	ClearanceEstimateStatusArchived ClearanceEstimateStatus = "archived"
)

// ClearanceEstimate is a clearance estimate as the clearance team keeps it.
type ClearanceEstimate struct {
	Code            string
	Name            string
	Amount          float64
	Channel         string
	Label           string
	Segment         string
	TaxCode         string
	ReorderPoint    int
	Ceiling         float64
	DurationMinutes int
	Phone           string
	Status          ClearanceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceEstimate) IsTerminal() bool {
	switch c.Status {
	case ClearanceEstimateStatusArchived:
		return true
	}
	return false
}

func (c *ClearanceEstimate) CanMoveTo(next ClearanceEstimateStatus) bool {
	switch c.Status {
	case ClearanceEstimateStatusOpen:
		switch next {
		case ClearanceEstimateStatusInReview:
			return true
		}
		return false
	case ClearanceEstimateStatusInReview:
		return next == ClearanceEstimateStatusReopened
	case ClearanceEstimateStatusResolved:
		switch next {
		case ClearanceEstimateStatusReopened, ClearanceEstimateStatusArchived:
			return true
		}
		return false
	case ClearanceEstimateStatusReopened:
		switch next {
		case ClearanceEstimateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceEstimate) MoveTo(next ClearanceEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ClearanceEstimate) NetVolume() float64 {
	return math.Round(c.Amount*float64(c.DurationMinutes)*100) / 100
}

func (c *ClearanceEstimate) Copy() *ClearanceEstimate {
	return &ClearanceEstimate{
		Code:            c.Code,
		Name:            c.Name,
		Amount:          c.Amount,
		Channel:         c.Channel,
		Label:           c.Label,
		Segment:         c.Segment,
		TaxCode:         c.TaxCode,
		ReorderPoint:    c.ReorderPoint,
		Ceiling:         c.Ceiling,
		DurationMinutes: c.DurationMinutes,
		Phone:           c.Phone,
		Status:          c.Status,
	}
}

func (c *ClearanceEstimate) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceEstimate starts a clearance estimate in status open.
func NewClearanceEstimate(code string, name string) *ClearanceEstimate {
	return &ClearanceEstimate{
		Code:            code,
		Name:            name,
		Amount:          0.0,
		Channel:         "",
		Label:           "",
		Segment:         "",
		TaxCode:         "",
		ReorderPoint:    0,
		Ceiling:         0.0,
		DurationMinutes: 0,
		Phone:           "",
		Status:          ClearanceEstimateStatusOpen,
	}
}

// ClearanceEstimateRule is a rule a clearance estimate must pass. Check returns its problems, or none.
type ClearanceEstimateRule interface {
	Check(item *ClearanceEstimate) []string
}

type ClearanceEstimateCodePrefixRule struct {
	Prefix string
}

var _ ClearanceEstimateRule = (*ClearanceEstimateCodePrefixRule)(nil)

func (c *ClearanceEstimateCodePrefixRule) Check(item *ClearanceEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearanceEstimateAllowedPhoneRule struct {
	Allowed []string
}

var _ ClearanceEstimateRule = (*ClearanceEstimateAllowedPhoneRule)(nil)

func (c *ClearanceEstimateAllowedPhoneRule) Check(item *ClearanceEstimate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is out of range", item.Phone)}
	}
	return []string{}
}

type ClearanceEstimateCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceEstimateRule = (*ClearanceEstimateCeilingRangeRule)(nil)

func (c *ClearanceEstimateCeilingRangeRule) Check(item *ClearanceEstimate) []string {
	value := item.Ceiling
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceEstimateRequiredChannelRule struct {
	Message string
}

var _ ClearanceEstimateRule = (*ClearanceEstimateRequiredChannelRule)(nil)

func (c *ClearanceEstimateRequiredChannelRule) Check(item *ClearanceEstimate) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceEstimateValidator runs every rule of a clearance estimate.
type ClearanceEstimateValidator struct {
	Rules []ClearanceEstimateRule
}

func (c *ClearanceEstimateValidator) Validate(item *ClearanceEstimate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearanceEstimateValidator) RequireValid(item *ClearanceEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceEstimateValidator) ValidateAll(items []*ClearanceEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceEstimateValidator() *ClearanceEstimateValidator {
	return &ClearanceEstimateValidator{
		Rules: []ClearanceEstimateRule{
			&ClearanceEstimateCodePrefixRule{Prefix: "X"},
			&ClearanceEstimateAllowedPhoneRule{Allowed: []string{}},
			&ClearanceEstimateCeilingRangeRule{Min: 3.7, Max: 2401.9},
			&ClearanceEstimateRequiredChannelRule{Message: "clearance estimate needs an entry"},
		},
	}
}

// ClearanceEstimateStep is one step of the clearance estimate calculation.
type ClearanceEstimateStep interface {
	Describe() string
	Adjust(item *ClearanceEstimate, value float64) float64
}

type FlaggedClearanceEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceEstimateStep = (*FlaggedClearanceEstimateAdjuster)(nil)

func (f *FlaggedClearanceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceEstimateAdjuster) Adjust(item *ClearanceEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ClearanceEstimateReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceEstimateStep = (*ClearanceEstimateReorderPointOffsetAdjuster)(nil)

func (c *ClearanceEstimateReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", c.Weight)
}

func (c *ClearanceEstimateReorderPointOffsetAdjuster) Adjust(item *ClearanceEstimate, value float64) float64 {
	return value + float64(item.ReorderPoint)*c.Weight
}

type CapClearanceEstimateAdjuster struct {
	Cap float64
}

var _ ClearanceEstimateStep = (*CapClearanceEstimateAdjuster)(nil)

func (c *CapClearanceEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceEstimateAdjuster) Adjust(item *ClearanceEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// ClearanceEstimateEngine runs the clearance estimate steps in order and keeps a trace of each.
type ClearanceEstimateEngine struct {
	Steps   []ClearanceEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceEstimateEngine) Evaluate(item *ClearanceEstimate) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearanceEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceEstimateEngine) EvaluateAll(items []*ClearanceEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClearanceEstimateEngine(flagsValue *flags.Registry) *ClearanceEstimateEngine {
	return &ClearanceEstimateEngine{
		Steps: []ClearanceEstimateStep{
			&FlaggedClearanceEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-estimate-default",
				Percent: 7.8,
			},
			&ClearanceEstimateReorderPointOffsetAdjuster{Weight: 1.02},
			&CapClearanceEstimateAdjuster{Cap: 35775.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 23189.9,
	}
}

// NormalizeClearanceEstimateCode puts a clearance estimate code in its canonical CE- form.
func NormalizeClearanceEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CE-") {
		return clean
	}
	return fmt.Sprintf("CE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClearanceEstimate names the band a clearance estimate score falls in.
func ClassifyClearanceEstimate(score float64) string {
	if score < 19.8 {
		return "medium"
	}
	if score < 85.0 {
		return "ok"
	}
	return "elevated"
}

// ProbeClearanceEstimate runs the default retry policy against a probe that succeeds late.
func ProbeClearanceEstimate() int {
	policy := retry.DefaultPolicy("clearance-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
