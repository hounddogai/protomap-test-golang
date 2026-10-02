// Package group holds the forecast run group records of replenishment's forecast run work, and the rules,
// stores, and calculations around them.
package group

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunGroupStatus where a forecast run group is in its life cycle.
type ForecastRunGroupStatus string

const (
	ForecastRunGroupStatusIdle     ForecastRunGroupStatus = "idle"
	ForecastRunGroupStatusWarming  ForecastRunGroupStatus = "warming"
	ForecastRunGroupStatusReady    ForecastRunGroupStatus = "ready"
	ForecastRunGroupStatusDraining ForecastRunGroupStatus = "draining"
	ForecastRunGroupStatusStopped  ForecastRunGroupStatus = "stopped"
)

// ForecastRunGroup is one forecast run group, with what the planners need to act on it.
type ForecastRunGroup struct {
	Code      string
	Label     string
	Margin    float64
	PromoCode string
	VendorID  string
	Timezone  string
	Locale    string
	StartsAt  int
	Channel   string
	Status    ForecastRunGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunGroup) IsTerminal() bool {
	switch f.Status {
	case ForecastRunGroupStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunGroup) CanMoveTo(next ForecastRunGroupStatus) bool {
	switch f.Status {
	case ForecastRunGroupStatusIdle:
		return next == ForecastRunGroupStatusWarming || next == ForecastRunGroupStatusDraining
	case ForecastRunGroupStatusWarming:
		return next == ForecastRunGroupStatusReady || next == ForecastRunGroupStatusStopped
	case ForecastRunGroupStatusReady:
		switch next {
		case ForecastRunGroupStatusStopped:
			return true
		}
		return false
	case ForecastRunGroupStatusDraining:
		switch next {
		case ForecastRunGroupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunGroup) MoveTo(next ForecastRunGroupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run group %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunGroup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *ForecastRunGroup) AdjustedTotal() float64 {
	return math.Round(float64(f.StartsAt)*f.Margin*100) / 100
}

func (f *ForecastRunGroup) Copy() *ForecastRunGroup {
	return &ForecastRunGroup{
		Code:      f.Code,
		Label:     f.Label,
		Margin:    f.Margin,
		PromoCode: f.PromoCode,
		VendorID:  f.VendorID,
		Timezone:  f.Timezone,
		Locale:    f.Locale,
		StartsAt:  f.StartsAt,
		Channel:   f.Channel,
		Status:    f.Status,
	}
}

func (f *ForecastRunGroup) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewForecastRunGroup starts a forecast run group in status idle.
func NewForecastRunGroup(code string, label string) *ForecastRunGroup {
	return &ForecastRunGroup{
		Code:      code,
		Label:     label,
		Margin:    0.0,
		PromoCode: "",
		VendorID:  "",
		Timezone:  "",
		Locale:    "",
		StartsAt:  0,
		Channel:   "",
		Status:    ForecastRunGroupStatusIdle,
	}
}

// ForecastRunGroupRule is a rule a forecast run group must pass. Check returns its problems, or none.
type ForecastRunGroupRule interface {
	Check(item *ForecastRunGroup) []string
}

type ForecastRunGroupCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunGroupRule = (*ForecastRunGroupCodePrefixRule)(nil)

func (f *ForecastRunGroupCodePrefixRule) Check(item *ForecastRunGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunGroupStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunGroupRule = (*ForecastRunGroupStartsAtRangeRule)(nil)

func (f *ForecastRunGroupStartsAtRangeRule) Check(item *ForecastRunGroup) []string {
	value := item.StartsAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunGroupAllowedLabelRule struct {
	Allowed []string
}

var _ ForecastRunGroupRule = (*ForecastRunGroupAllowedLabelRule)(nil)

func (f *ForecastRunGroupAllowedLabelRule) Check(item *ForecastRunGroup) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

// ForecastRunGroupValidator runs every rule of a forecast run group.
type ForecastRunGroupValidator struct {
	Rules []ForecastRunGroupRule
}

func (f *ForecastRunGroupValidator) Validate(item *ForecastRunGroup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunGroupValidator) RequireValid(item *ForecastRunGroup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunGroupValidator) ValidateAll(items []*ForecastRunGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunGroupValidator() *ForecastRunGroupValidator {
	return &ForecastRunGroupValidator{
		Rules: []ForecastRunGroupRule{
			&ForecastRunGroupCodePrefixRule{Prefix: "REF"},
			&ForecastRunGroupStartsAtRangeRule{Min: 16, Max: 80},
			&ForecastRunGroupAllowedLabelRule{Allowed: []string{"pending", "global"}},
		},
	}
}

// ForecastRunGroupStep is one step of the forecast run group calculation.
type ForecastRunGroupStep interface {
	Describe() string
	Adjust(item *ForecastRunGroup, value float64) float64
}

type CapForecastRunGroupAdjuster struct {
	Cap float64
}

var _ ForecastRunGroupStep = (*CapForecastRunGroupAdjuster)(nil)

func (c *CapForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunGroupAdjuster) Adjust(item *ForecastRunGroup, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleForecastRunGroupAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunGroupStep = (*LocaleForecastRunGroupAdjuster)(nil)

func (l *LocaleForecastRunGroupAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleForecastRunGroupAdjuster) Adjust(item *ForecastRunGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedForecastRunGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunGroupStep = (*FlaggedForecastRunGroupAdjuster)(nil)

func (f *FlaggedForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunGroupAdjuster) Adjust(item *ForecastRunGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ForecastRunGroupMarginOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunGroupStep = (*ForecastRunGroupMarginOffsetAdjuster)(nil)

func (f *ForecastRunGroupMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", f.Weight)
}

func (f *ForecastRunGroupMarginOffsetAdjuster) Adjust(item *ForecastRunGroup, value float64) float64 {
	return value + item.Margin*f.Weight
}

type PercentForecastRunGroupAdjuster struct {
	Percent float64
}

var _ ForecastRunGroupStep = (*PercentForecastRunGroupAdjuster)(nil)

func (p *PercentForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunGroupAdjuster) Adjust(item *ForecastRunGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ForecastRunGroupEngine runs the forecast run group steps in order and keeps a trace of each.
type ForecastRunGroupEngine struct {
	Steps   []ForecastRunGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunGroupEngine) Evaluate(item *ForecastRunGroup) float64 {
	current := item.AdjustedTotal()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *ForecastRunGroupEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunGroupEngine) EvaluateAll(items []*ForecastRunGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultForecastRunGroupEngine(flagsValue *flags.Registry) *ForecastRunGroupEngine {
	return &ForecastRunGroupEngine{
		Steps: []ForecastRunGroupStep{
			&CapForecastRunGroupAdjuster{Cap: 12616.0},
			&LocaleForecastRunGroupAdjuster{Factors: map[string]float64{"central": 0.9, "east": 1.39}},
			&FlaggedForecastRunGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-group-regional",
				Percent: -8.6,
			},
			&ForecastRunGroupMarginOffsetAdjuster{Weight: 0.88},
			&PercentForecastRunGroupAdjuster{Percent: 5.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 77054.8,
	}
}

func ForecastRunGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func ForecastRunGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyForecastRunGroup names the band a forecast run group score falls in.
func ClassifyForecastRunGroup(score float64) string {
	if score < 76.4 {
		return "minimal"
	}
	if score < 97.6 {
		return "high"
	}
	return "ok"
}

func MergeForecastRunGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
