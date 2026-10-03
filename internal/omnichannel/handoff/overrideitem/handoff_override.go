// Package overrideitem holds the handoff override records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
package overrideitem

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

// HandoffOverrideStatus where a handoff override is in its life cycle.
type HandoffOverrideStatus string

const (
	HandoffOverrideStatusPlanned    HandoffOverrideStatus = "planned"
	HandoffOverrideStatusScheduled  HandoffOverrideStatus = "scheduled"
	HandoffOverrideStatusInProgress HandoffOverrideStatus = "in_progress"
	HandoffOverrideStatusCompleted  HandoffOverrideStatus = "completed"
	HandoffOverrideStatusCancelled  HandoffOverrideStatus = "cancelled"
)

// HandoffOverride is one handoff override, with what the planners need to act on it.
type HandoffOverride struct {
	Code            string
	Label           string
	ListPrice       float64
	DurationMinutes int
	Cost            float64
	Status          HandoffOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffOverride) IsTerminal() bool {
	switch h.Status {
	case HandoffOverrideStatusCancelled:
		return true
	}
	return false
}

func (h *HandoffOverride) CanMoveTo(next HandoffOverrideStatus) bool {
	switch h.Status {
	case HandoffOverrideStatusPlanned:
		switch next {
		case HandoffOverrideStatusScheduled, HandoffOverrideStatusCancelled:
			return true
		}
		return false
	case HandoffOverrideStatusScheduled:
		return next == HandoffOverrideStatusInProgress || next == HandoffOverrideStatusCompleted
	case HandoffOverrideStatusInProgress:
		switch next {
		case HandoffOverrideStatusCancelled:
			return true
		}
		return false
	case HandoffOverrideStatusCompleted:
		return next == HandoffOverrideStatusCancelled
	}
	return false
}

func (h *HandoffOverride) MoveTo(next HandoffOverrideStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff override %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffOverride) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Label)
}

func (h *HandoffOverride) NetExposure() float64 {
	return math.Round((h.ListPrice+float64(h.DurationMinutes))*100) / 100
}

func (h *HandoffOverride) Copy() *HandoffOverride {
	return &HandoffOverride{
		Code:            h.Code,
		Label:           h.Label,
		ListPrice:       h.ListPrice,
		DurationMinutes: h.DurationMinutes,
		Cost:            h.Cost,
		Status:          h.Status,
	}
}

func (h *HandoffOverride) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoffOverride starts a handoff override in status planned.
func NewHandoffOverride(code string, label string) *HandoffOverride {
	return &HandoffOverride{
		Code:            code,
		Label:           label,
		ListPrice:       0.0,
		DurationMinutes: 0,
		Cost:            0.0,
		Status:          HandoffOverrideStatusPlanned,
	}
}

// HandoffOverrideRule is a rule a handoff override must pass. Check returns its problems, or none.
type HandoffOverrideRule interface {
	Check(item *HandoffOverride) []string
}

type HandoffOverrideRequiredCodeRule struct {
	Message string
}

var _ HandoffOverrideRule = (*HandoffOverrideRequiredCodeRule)(nil)

func (h *HandoffOverrideRequiredCodeRule) Check(item *HandoffOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffOverrideRequiredLabelRule struct {
	Message string
}

var _ HandoffOverrideRule = (*HandoffOverrideRequiredLabelRule)(nil)

func (h *HandoffOverrideRequiredLabelRule) Check(item *HandoffOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffOverrideLabelLengthRule struct {
	MaxLength int
}

var _ HandoffOverrideRule = (*HandoffOverrideLabelLengthRule)(nil)

func (h *HandoffOverrideLabelLengthRule) Check(item *HandoffOverride) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffOverrideListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffOverrideRule = (*HandoffOverrideListPriceRangeRule)(nil)

func (h *HandoffOverrideListPriceRangeRule) Check(item *HandoffOverride) []string {
	value := item.ListPrice
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffOverrideCodePrefixRule struct {
	Prefix string
}

var _ HandoffOverrideRule = (*HandoffOverrideCodePrefixRule)(nil)

func (h *HandoffOverrideCodePrefixRule) Check(item *HandoffOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

// HandoffOverrideValidator runs every rule of a handoff override.
type HandoffOverrideValidator struct {
	Rules []HandoffOverrideRule
}

func (h *HandoffOverrideValidator) Validate(item *HandoffOverride) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffOverrideValidator) RequireValid(item *HandoffOverride) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffOverrideValidator) ValidateAll(items []*HandoffOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffOverrideValidator() *HandoffOverrideValidator {
	return &HandoffOverrideValidator{
		Rules: []HandoffOverrideRule{
			&HandoffOverrideRequiredCodeRule{Message: "handoff override needs an entry"},
			&HandoffOverrideRequiredLabelRule{Message: "handoff override needs this field"},
			&HandoffOverrideLabelLengthRule{MaxLength: 3600},
			&HandoffOverrideListPriceRangeRule{Min: 8.4, Max: 2588.3},
			&HandoffOverrideCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// HandoffOverrideModifier is one step of the handoff override calculation.
type HandoffOverrideModifier interface {
	Describe() string
	Adjust(item *HandoffOverride, value float64) float64
}

type HandoffOverrideListPriceOffsetAdjuster struct {
	Weight float64
}

var _ HandoffOverrideModifier = (*HandoffOverrideListPriceOffsetAdjuster)(nil)

func (h *HandoffOverrideListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", h.Weight)
}

func (h *HandoffOverrideListPriceOffsetAdjuster) Adjust(item *HandoffOverride, value float64) float64 {
	return value + item.ListPrice*h.Weight
}

type LabelHandoffOverrideAdjuster struct {
	Factors map[string]float64
}

var _ HandoffOverrideModifier = (*LabelHandoffOverrideAdjuster)(nil)

func (l *LabelHandoffOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelHandoffOverrideAdjuster) Adjust(item *HandoffOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredHandoffOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffOverrideModifier = (*TieredHandoffOverrideAdjuster)(nil)

func (thoa *TieredHandoffOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thoa.Bounds))
}

func (thoa *TieredHandoffOverrideAdjuster) Adjust(item *HandoffOverride, value float64) float64 {
	for index := range len(thoa.Bounds) {
		if value <= thoa.Bounds[index] && index < len(thoa.Rates) {
			return value * thoa.Rates[index]
		}
	}
	return value
}

type FlaggedHandoffOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffOverrideModifier = (*FlaggedHandoffOverrideAdjuster)(nil)

func (f *FlaggedHandoffOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffOverrideAdjuster) Adjust(item *HandoffOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// HandoffOverrideEngine runs the handoff override steps in order and keeps a trace of each.
type HandoffOverrideEngine struct {
	Steps   []HandoffOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffOverrideEngine) Run(item *HandoffOverride) float64 {
	current := item.NetExposure()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffOverrideEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffOverrideEngine) EvaluateAll(items []*HandoffOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffOverrideEngine(flagsValue *flags.Registry) *HandoffOverrideEngine {
	return &HandoffOverrideEngine{
		Steps: []HandoffOverrideModifier{
			&HandoffOverrideListPriceOffsetAdjuster{Weight: 1.46},
			&LabelHandoffOverrideAdjuster{Factors: map[string]float64{"north": 1.23, "west": 1.19}},
			&TieredHandoffOverrideAdjuster{
				Bounds: []float64{4961.0, 5438.0, 9956.0},
				Rates:  []float64{1.17, 0.88, 0.81},
			},
			&FlaggedHandoffOverrideAdjuster{Flags: flagsValue, Flag: "handoff-override-scheduled", Percent: 2.0},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 76000.9,
	}
}

func HandoffOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoffOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeHandoffOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoffOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
