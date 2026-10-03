package slot

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedVarianceBatchStatus where a capped variance batch is in its life cycle.
type CappedVarianceBatchStatus string

const (
	CappedVarianceBatchStatusRequested CappedVarianceBatchStatus = "requested"
	CappedVarianceBatchStatusGranted   CappedVarianceBatchStatus = "granted"
	CappedVarianceBatchStatusRevoked   CappedVarianceBatchStatus = "revoked"
	CappedVarianceBatchStatusExpired   CappedVarianceBatchStatus = "expired"
)

// CappedVarianceBatch is one capped variance batch, with what the planners need to act on it.
type CappedVarianceBatch struct {
	Code      string
	Name      string
	Quantity  int
	PromoCode string
	VendorID  string
	Status    CappedVarianceBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedVarianceBatch) IsTerminal() bool {
	switch c.Status {
	case CappedVarianceBatchStatusExpired:
		return true
	}
	return false
}

func (c *CappedVarianceBatch) CanMoveTo(next CappedVarianceBatchStatus) bool {
	switch c.Status {
	case CappedVarianceBatchStatusRequested:
		return next == CappedVarianceBatchStatusRevoked || next == CappedVarianceBatchStatusExpired
	case CappedVarianceBatchStatusGranted:
		return next == CappedVarianceBatchStatusRevoked || next == CappedVarianceBatchStatusExpired
	case CappedVarianceBatchStatusRevoked:
		return next == CappedVarianceBatchStatusExpired
	}
	return false
}

func (c *CappedVarianceBatch) MoveTo(next CappedVarianceBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped variance batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedVarianceBatch) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CappedVarianceBatch) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *CappedVarianceBatch) Copy() *CappedVarianceBatch {
	return &CappedVarianceBatch{
		Code:      c.Code,
		Name:      c.Name,
		Quantity:  c.Quantity,
		PromoCode: c.PromoCode,
		VendorID:  c.VendorID,
		Status:    c.Status,
	}
}

func (c *CappedVarianceBatch) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedVarianceBatch starts a capped variance batch in status requested.
func NewCappedVarianceBatch(code string, name string) *CappedVarianceBatch {
	return &CappedVarianceBatch{
		Code:      code,
		Name:      name,
		Quantity:  0,
		PromoCode: "",
		VendorID:  "",
		Status:    CappedVarianceBatchStatusRequested,
	}
}

// CappedVarianceBatchRule is a rule a capped variance batch must pass. Check returns its problems, or none.
type CappedVarianceBatchRule interface {
	Check(item *CappedVarianceBatch) []string
}

type CappedVarianceBatchRequiredCodeRule struct {
	Message string
}

var _ CappedVarianceBatchRule = (*CappedVarianceBatchRequiredCodeRule)(nil)

func (c *CappedVarianceBatchRequiredCodeRule) Check(item *CappedVarianceBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedVarianceBatchRequiredPromoCodeRule struct {
	Message string
}

var _ CappedVarianceBatchRule = (*CappedVarianceBatchRequiredPromoCodeRule)(nil)

func (c *CappedVarianceBatchRequiredPromoCodeRule) Check(item *CappedVarianceBatch) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedVarianceBatchQuantityRangeRule struct {
	Min int
	Max int
}

var _ CappedVarianceBatchRule = (*CappedVarianceBatchQuantityRangeRule)(nil)

func (c *CappedVarianceBatchQuantityRangeRule) Check(item *CappedVarianceBatch) []string {
	value := item.Quantity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, c.Max))
	}
	return problems
}

type CappedVarianceBatchRequiredVendorIDRule struct {
	Message string
}

var _ CappedVarianceBatchRule = (*CappedVarianceBatchRequiredVendorIDRule)(nil)

func (c *CappedVarianceBatchRequiredVendorIDRule) Check(item *CappedVarianceBatch) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedVarianceBatchCodePrefixRule struct {
	Prefix string
}

var _ CappedVarianceBatchRule = (*CappedVarianceBatchCodePrefixRule)(nil)

func (c *CappedVarianceBatchCodePrefixRule) Check(item *CappedVarianceBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CappedVarianceBatchValidator runs every rule of a capped variance batch.
type CappedVarianceBatchValidator struct {
	Rules []CappedVarianceBatchRule
}

func (c *CappedVarianceBatchValidator) Validate(item *CappedVarianceBatch) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedVarianceBatchValidator) RequireValid(item *CappedVarianceBatch) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedVarianceBatchValidator) ValidateAll(items []*CappedVarianceBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedVarianceBatchValidator() *CappedVarianceBatchValidator {
	return &CappedVarianceBatchValidator{
		Rules: []CappedVarianceBatchRule{
			&CappedVarianceBatchRequiredCodeRule{Message: "capped variance batch needs an entry"},
			&CappedVarianceBatchRequiredPromoCodeRule{Message: "capped variance batch needs this field"},
			&CappedVarianceBatchQuantityRangeRule{Min: 120, Max: 1000},
			&CappedVarianceBatchRequiredVendorIDRule{Message: "capped variance batch needs a value"},
			&CappedVarianceBatchCodePrefixRule{Prefix: "Q"},
		},
	}
}

// CappedVarianceBatchStep is one step of the capped variance batch calculation.
type CappedVarianceBatchStep interface {
	Describe() string
	Adjust(item *CappedVarianceBatch, value float64) float64
}

type CapCappedVarianceBatchAdjuster struct {
	Cap float64
}

var _ CappedVarianceBatchStep = (*CapCappedVarianceBatchAdjuster)(nil)

func (c *CapCappedVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedVarianceBatchAdjuster) Adjust(item *CappedVarianceBatch, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCappedVarianceBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedVarianceBatchStep = (*FlaggedCappedVarianceBatchAdjuster)(nil)

func (f *FlaggedCappedVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedVarianceBatchAdjuster) Adjust(item *CappedVarianceBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentCappedVarianceBatchAdjuster struct {
	Percent float64
}

var _ CappedVarianceBatchStep = (*PercentCappedVarianceBatchAdjuster)(nil)

func (p *PercentCappedVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedVarianceBatchAdjuster) Adjust(item *CappedVarianceBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CappedVarianceBatchEngine runs the capped variance batch steps in order and keeps a trace of each.
type CappedVarianceBatchEngine struct {
	Steps   []CappedVarianceBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedVarianceBatchEngine) Evaluate(item *CappedVarianceBatch) float64 {
	current := item.MeasuredValue()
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

func (c *CappedVarianceBatchEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedVarianceBatchEngine) EvaluateAll(items []*CappedVarianceBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedVarianceBatchEngine(flagsValue *flags.Registry) *CappedVarianceBatchEngine {
	return &CappedVarianceBatchEngine{
		Steps: []CappedVarianceBatchStep{
			&CapCappedVarianceBatchAdjuster{Cap: 40393.0},
			&FlaggedCappedVarianceBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-variance-batch-rolling",
				Percent: -5.8,
			},
			&PercentCappedVarianceBatchAdjuster{Percent: -24.9},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 17927.7,
	}
}

func CappedVarianceBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func CappedVarianceBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedVarianceBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
