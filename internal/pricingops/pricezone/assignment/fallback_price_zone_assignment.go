// Package assignment holds the fallback price zone assignment records of pricingops's price zone work, and
// the rules, stores, and calculations around them.
package assignment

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

// FallbackPriceZoneAssignmentStatus where a fallback price zone assignment is in its life cycle.
type FallbackPriceZoneAssignmentStatus string

const (
	FallbackPriceZoneAssignmentStatusProposed  FallbackPriceZoneAssignmentStatus = "proposed"
	FallbackPriceZoneAssignmentStatusApproved  FallbackPriceZoneAssignmentStatus = "approved"
	FallbackPriceZoneAssignmentStatusRejected  FallbackPriceZoneAssignmentStatus = "rejected"
	FallbackPriceZoneAssignmentStatusWithdrawn FallbackPriceZoneAssignmentStatus = "withdrawn"
)

// FallbackPriceZoneAssignment is a fallback price zone assignment. Its code is unique within a tenant.
type FallbackPriceZoneAssignment struct {
	Code     string
	Name     string
	Revision int
	EndsAt   int
	Maximum  float64
	Status   FallbackPriceZoneAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPriceZoneAssignment) IsTerminal() bool {
	switch f.Status {
	case FallbackPriceZoneAssignmentStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackPriceZoneAssignment) CanMoveTo(next FallbackPriceZoneAssignmentStatus) bool {
	switch f.Status {
	case FallbackPriceZoneAssignmentStatusProposed:
		switch next {
		case FallbackPriceZoneAssignmentStatusApproved:
			return true
		}
		return false
	case FallbackPriceZoneAssignmentStatusApproved:
		switch next {
		case FallbackPriceZoneAssignmentStatusRejected, FallbackPriceZoneAssignmentStatusWithdrawn:
			return true
		}
		return false
	case FallbackPriceZoneAssignmentStatusRejected:
		switch next {
		case FallbackPriceZoneAssignmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPriceZoneAssignment) MoveTo(next FallbackPriceZoneAssignmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback price zone assignment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FallbackPriceZoneAssignment) Label() string {
	return fmt.Sprintf("%v %v", "fallback price zone assignment", f.Code)
}

func (f *FallbackPriceZoneAssignment) AdjustedExposure() float64 {
	return math.Round((f.Maximum-float64(f.Revision))*100) / 100
}

func (f *FallbackPriceZoneAssignment) Copy() *FallbackPriceZoneAssignment {
	return &FallbackPriceZoneAssignment{
		Code:     f.Code,
		Name:     f.Name,
		Revision: f.Revision,
		EndsAt:   f.EndsAt,
		Maximum:  f.Maximum,
		Status:   f.Status,
	}
}

func (f *FallbackPriceZoneAssignment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackPriceZoneAssignment starts a fallback price zone assignment in status proposed.
func NewFallbackPriceZoneAssignment(code string, name string) *FallbackPriceZoneAssignment {
	return &FallbackPriceZoneAssignment{
		Code:     code,
		Name:     name,
		Revision: 0,
		EndsAt:   0,
		Maximum:  0.0,
		Status:   FallbackPriceZoneAssignmentStatusProposed,
	}
}

// FallbackPriceZoneAssignmentRule is a rule a fallback price zone assignment must pass. Check returns its
// problems, or none.
type FallbackPriceZoneAssignmentRule interface {
	Check(item *FallbackPriceZoneAssignment) []string
}

type FallbackPriceZoneAssignmentRevisionRangeRule struct {
	Min int
	Max int
}

var _ FallbackPriceZoneAssignmentRule = (*FallbackPriceZoneAssignmentRevisionRangeRule)(nil)

func (f *FallbackPriceZoneAssignmentRevisionRangeRule) Check(item *FallbackPriceZoneAssignment) []string {
	value := item.Revision
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackPriceZoneAssignmentCodePrefixRule struct {
	Prefix string
}

var _ FallbackPriceZoneAssignmentRule = (*FallbackPriceZoneAssignmentCodePrefixRule)(nil)

func (f *FallbackPriceZoneAssignmentCodePrefixRule) Check(item *FallbackPriceZoneAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackPriceZoneAssignmentNameLengthRule struct {
	MaxLength int
}

var _ FallbackPriceZoneAssignmentRule = (*FallbackPriceZoneAssignmentNameLengthRule)(nil)

func (f *FallbackPriceZoneAssignmentNameLengthRule) Check(item *FallbackPriceZoneAssignment) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackPriceZoneAssignmentValidator runs every rule of a fallback price zone assignment.
type FallbackPriceZoneAssignmentValidator struct {
	Rules []FallbackPriceZoneAssignmentRule
}

func (f *FallbackPriceZoneAssignmentValidator) Validate(item *FallbackPriceZoneAssignment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackPriceZoneAssignmentValidator) RequireValid(item *FallbackPriceZoneAssignment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPriceZoneAssignmentValidator) ValidateAll(items []*FallbackPriceZoneAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPriceZoneAssignmentValidator() *FallbackPriceZoneAssignmentValidator {
	return &FallbackPriceZoneAssignmentValidator{
		Rules: []FallbackPriceZoneAssignmentRule{
			&FallbackPriceZoneAssignmentRevisionRangeRule{Min: 3600, Max: 86400},
			&FallbackPriceZoneAssignmentCodePrefixRule{Prefix: "Q"},
			&FallbackPriceZoneAssignmentNameLengthRule{MaxLength: 86400},
		},
	}
}

// FallbackPriceZoneAssignmentAdjuster is one step of the fallback price zone assignment calculation.
type FallbackPriceZoneAssignmentAdjuster interface {
	Describe() string
	Adjust(item *FallbackPriceZoneAssignment, value float64) float64
}

type FallbackPriceZoneAssignmentRevisionOffsetAdjuster struct {
	Weight float64
}

var _ FallbackPriceZoneAssignmentAdjuster = (*FallbackPriceZoneAssignmentRevisionOffsetAdjuster)(nil)

func (f *FallbackPriceZoneAssignmentRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", f.Weight)
}

func (f *FallbackPriceZoneAssignmentRevisionOffsetAdjuster) Adjust(item *FallbackPriceZoneAssignment, value float64) float64 {
	return value + float64(item.Revision)*f.Weight
}

type FlaggedFallbackPriceZoneAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackPriceZoneAssignmentAdjuster = (*FlaggedFallbackPriceZoneAssignmentAdjuster)(nil)

func (f *FlaggedFallbackPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackPriceZoneAssignmentAdjuster) Adjust(item *FallbackPriceZoneAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFallbackPriceZoneAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackPriceZoneAssignmentAdjuster = (*TieredFallbackPriceZoneAssignmentAdjuster)(nil)

func (tfpzaa *TieredFallbackPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpzaa.Bounds))
}

func (tfpzaa *TieredFallbackPriceZoneAssignmentAdjuster) Adjust(item *FallbackPriceZoneAssignment, value float64) float64 {
	for index := range len(tfpzaa.Bounds) {
		if value <= tfpzaa.Bounds[index] && index < len(tfpzaa.Rates) {
			return value * tfpzaa.Rates[index]
		}
	}
	return value
}

type PercentFallbackPriceZoneAssignmentAdjuster struct {
	Percent float64
}

var _ FallbackPriceZoneAssignmentAdjuster = (*PercentFallbackPriceZoneAssignmentAdjuster)(nil)

func (p *PercentFallbackPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackPriceZoneAssignmentAdjuster) Adjust(item *FallbackPriceZoneAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameFallbackPriceZoneAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackPriceZoneAssignmentAdjuster = (*NameFallbackPriceZoneAssignmentAdjuster)(nil)

func (n *NameFallbackPriceZoneAssignmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackPriceZoneAssignmentAdjuster) Adjust(item *FallbackPriceZoneAssignment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FallbackPriceZoneAssignmentEngine runs the fallback price zone assignment steps in order and keeps a trace
// of each.
type FallbackPriceZoneAssignmentEngine struct {
	Steps   []FallbackPriceZoneAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackPriceZoneAssignmentEngine) Price(item *FallbackPriceZoneAssignment) float64 {
	current := item.AdjustedExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackPriceZoneAssignmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackPriceZoneAssignmentEngine) EvaluateAll(items []*FallbackPriceZoneAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackPriceZoneAssignmentEngine(flagsValue *flags.Registry) *FallbackPriceZoneAssignmentEngine {
	return &FallbackPriceZoneAssignmentEngine{
		Steps: []FallbackPriceZoneAssignmentAdjuster{
			&FallbackPriceZoneAssignmentRevisionOffsetAdjuster{Weight: 0.72},
			&FlaggedFallbackPriceZoneAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-price-zone-assignment-batched",
				Percent: 8.5,
			},
			&TieredFallbackPriceZoneAssignmentAdjuster{
				Bounds: []float64{179.0, 1042.0, 2889.0},
				Rates:  []float64{0.86, 0.87, 0.93},
			},
			&PercentFallbackPriceZoneAssignmentAdjuster{Percent: 16.9},
			&NameFallbackPriceZoneAssignmentAdjuster{Factors: map[string]float64{"south": 1.08, "east": 1.15}},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 40752.8,
	}
}

// FallbackPriceZoneAssignmentBudgetFit counts how many amounts fit in a budget of 97088.0, in order.
func FallbackPriceZoneAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97088.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackPriceZoneAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyFallbackPriceZoneAssignment names the band a fallback price zone assignment score falls in.
func ClassifyFallbackPriceZoneAssignment(score float64) string {
	if score < 16.9 {
		return "low"
	}
	if score < 30.4 {
		return "elevated"
	}
	if score < 77.7 {
		return "ok"
	}
	if score < 89.7 {
		return "high"
	}
	return "medium"
}

// ProbeFallbackPriceZoneAssignment runs the default retry policy against a probe that succeeds late.
func ProbeFallbackPriceZoneAssignment() int {
	policy := retry.DefaultPolicy("fallback-price-zone-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
