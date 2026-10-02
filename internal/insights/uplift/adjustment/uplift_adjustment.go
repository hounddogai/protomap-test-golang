// Package adjustment holds the uplift adjustment records of insights's uplift work, and the rules, stores,
// and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftAdjustmentStatus where a uplift adjustment is in its life cycle.
type UpliftAdjustmentStatus string

const (
	UpliftAdjustmentStatusProposed  UpliftAdjustmentStatus = "proposed"
	UpliftAdjustmentStatusApproved  UpliftAdjustmentStatus = "approved"
	UpliftAdjustmentStatusRejected  UpliftAdjustmentStatus = "rejected"
	UpliftAdjustmentStatusWithdrawn UpliftAdjustmentStatus = "withdrawn"
)

// UpliftAdjustment is a uplift adjustment. Its code is unique within a tenant.
type UpliftAdjustment struct {
	Code     string
	Label    string
	Attempts int
	Weight   float64
	Name     string
	Priority int
	Retries  int
	PackSize int
	Ratio    float64
	Status   UpliftAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftAdjustment) IsTerminal() bool {
	switch u.Status {
	case UpliftAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftAdjustment) CanMoveTo(next UpliftAdjustmentStatus) bool {
	switch u.Status {
	case UpliftAdjustmentStatusProposed:
		return next == UpliftAdjustmentStatusApproved
	case UpliftAdjustmentStatusApproved:
		switch next {
		case UpliftAdjustmentStatusRejected, UpliftAdjustmentStatusWithdrawn:
			return true
		}
		return false
	case UpliftAdjustmentStatusRejected:
		switch next {
		case UpliftAdjustmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftAdjustment) MoveTo(next UpliftAdjustmentStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift adjustment %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Label)
}

func (u *UpliftAdjustment) WeightedVolume() float64 {
	return math.Round(u.Weight*float64(u.Priority)*100) / 100
}

func (u *UpliftAdjustment) Copy() *UpliftAdjustment {
	return &UpliftAdjustment{
		Code:     u.Code,
		Label:    u.Label,
		Attempts: u.Attempts,
		Weight:   u.Weight,
		Name:     u.Name,
		Priority: u.Priority,
		Retries:  u.Retries,
		PackSize: u.PackSize,
		Ratio:    u.Ratio,
		Status:   u.Status,
	}
}

func (u *UpliftAdjustment) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftAdjustment starts a uplift adjustment in status proposed.
func NewUpliftAdjustment(code string, label string) *UpliftAdjustment {
	return &UpliftAdjustment{
		Code:     code,
		Label:    label,
		Attempts: 0,
		Weight:   0.0,
		Name:     "",
		Priority: 0,
		Retries:  0,
		PackSize: 0,
		Ratio:    0.0,
		Status:   UpliftAdjustmentStatusProposed,
	}
}

// UpliftAdjustmentRule is a rule a uplift adjustment must pass. Check returns its problems, or none.
type UpliftAdjustmentRule interface {
	Check(item *UpliftAdjustment) []string
}

type UpliftAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ UpliftAdjustmentRule = (*UpliftAdjustmentCodePrefixRule)(nil)

func (u *UpliftAdjustmentCodePrefixRule) Check(item *UpliftAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftAdjustmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ UpliftAdjustmentRule = (*UpliftAdjustmentRetriesRangeRule)(nil)

func (u *UpliftAdjustmentRetriesRangeRule) Check(item *UpliftAdjustment) []string {
	value := item.Retries
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ UpliftAdjustmentRule = (*UpliftAdjustmentLabelLengthRule)(nil)

func (u *UpliftAdjustmentLabelLengthRule) Check(item *UpliftAdjustment) []string {
	size := len(item.Label)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftAdjustmentRequiredLabelRule struct {
	Message string
}

var _ UpliftAdjustmentRule = (*UpliftAdjustmentRequiredLabelRule)(nil)

func (u *UpliftAdjustmentRequiredLabelRule) Check(item *UpliftAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ UpliftAdjustmentRule = (*UpliftAdjustmentNameLengthRule)(nil)

func (u *UpliftAdjustmentNameLengthRule) Check(item *UpliftAdjustment) []string {
	size := len(item.Name)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftAdjustmentValidator runs every rule of a uplift adjustment.
type UpliftAdjustmentValidator struct {
	Rules []UpliftAdjustmentRule
}

func (u *UpliftAdjustmentValidator) Validate(item *UpliftAdjustment) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftAdjustmentValidator) RequireValid(item *UpliftAdjustment) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftAdjustmentValidator) ValidateAll(items []*UpliftAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftAdjustmentValidator() *UpliftAdjustmentValidator {
	return &UpliftAdjustmentValidator{
		Rules: []UpliftAdjustmentRule{
			&UpliftAdjustmentCodePrefixRule{Prefix: "X"},
			&UpliftAdjustmentRetriesRangeRule{Min: 16, Max: 32},
			&UpliftAdjustmentLabelLengthRule{MaxLength: 120},
			&UpliftAdjustmentRequiredLabelRule{Message: "uplift adjustment needs a value"},
			&UpliftAdjustmentNameLengthRule{MaxLength: 1000},
		},
	}
}

// UpliftAdjustmentStep is one step of the uplift adjustment calculation.
type UpliftAdjustmentStep interface {
	Describe() string
	Adjust(item *UpliftAdjustment, value float64) float64
}

type MinimumUpliftAdjustmentAdjuster struct {
	Minimum float64
}

var _ UpliftAdjustmentStep = (*MinimumUpliftAdjustmentAdjuster)(nil)

func (m *MinimumUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftAdjustmentAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingUpliftAdjustmentAdjuster struct {
	Step float64
}

var _ UpliftAdjustmentStep = (*RoundingUpliftAdjustmentAdjuster)(nil)

func (r *RoundingUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftAdjustmentAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UpliftAdjustmentRatioOffsetAdjuster struct {
	Weight float64
}

var _ UpliftAdjustmentStep = (*UpliftAdjustmentRatioOffsetAdjuster)(nil)

func (u *UpliftAdjustmentRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", u.Weight)
}

func (u *UpliftAdjustmentRatioOffsetAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	return value + item.Ratio*u.Weight
}

type TieredUpliftAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftAdjustmentStep = (*TieredUpliftAdjustmentAdjuster)(nil)

func (tuaa *TieredUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuaa.Bounds))
}

func (tuaa *TieredUpliftAdjustmentAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	for index := range len(tuaa.Bounds) {
		if value <= tuaa.Bounds[index] && index < len(tuaa.Rates) {
			return value * tuaa.Rates[index]
		}
	}
	return value
}

type FlaggedUpliftAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftAdjustmentStep = (*FlaggedUpliftAdjustmentAdjuster)(nil)

func (f *FlaggedUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftAdjustmentAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentUpliftAdjustmentAdjuster struct {
	Percent float64
}

var _ UpliftAdjustmentStep = (*PercentUpliftAdjustmentAdjuster)(nil)

func (p *PercentUpliftAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftAdjustmentAdjuster) Adjust(item *UpliftAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// UpliftAdjustmentEngine runs the uplift adjustment steps in order and keeps a trace of each.
type UpliftAdjustmentEngine struct {
	Steps   []UpliftAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftAdjustmentEngine) Run(item *UpliftAdjustment) float64 {
	current := item.WeightedVolume()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftAdjustmentEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftAdjustmentEngine) EvaluateAll(items []*UpliftAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftAdjustmentEngine(flagsValue *flags.Registry) *UpliftAdjustmentEngine {
	return &UpliftAdjustmentEngine{
		Steps: []UpliftAdjustmentStep{
			&MinimumUpliftAdjustmentAdjuster{Minimum: 10.5},
			&RoundingUpliftAdjustmentAdjuster{Step: 0.5},
			&UpliftAdjustmentRatioOffsetAdjuster{Weight: 0.77},
			&TieredUpliftAdjustmentAdjuster{
				Bounds: []float64{239.0, 1909.0, 4181.0},
				Rates:  []float64{0.89, 1.13, 0.99},
			},
			&FlaggedUpliftAdjustmentAdjuster{Flags: flagsValue, Flag: "uplift-adjustment-tiered", Percent: 9.1},
			&PercentUpliftAdjustmentAdjuster{Percent: 7.6},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 98521.4,
	}
}

func UpliftAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeUpliftAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifyUpliftAdjustment names the band a uplift adjustment score falls in.
func ClassifyUpliftAdjustment(score float64) string {
	if score < 34.7 {
		return "low"
	}
	if score < 68.5 {
		return "ok"
	}
	if score < 93.1 {
		return "watch"
	}
	return "elevated"
}
