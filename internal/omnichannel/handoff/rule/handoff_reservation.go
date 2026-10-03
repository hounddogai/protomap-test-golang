package rule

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

// HandoffReservationStatus where a handoff reservation is in its life cycle.
type HandoffReservationStatus string

const (
	HandoffReservationStatusProposed  HandoffReservationStatus = "proposed"
	HandoffReservationStatusApproved  HandoffReservationStatus = "approved"
	HandoffReservationStatusRejected  HandoffReservationStatus = "rejected"
	HandoffReservationStatusWithdrawn HandoffReservationStatus = "withdrawn"
)

// HandoffReservation is a handoff reservation as the handoff team keeps it.
type HandoffReservation struct {
	Code            string
	Label           string
	StartsAt        int
	Visible         bool
	GraceDays       int
	DurationMinutes int
	Tags            []string
	Rate            float64
	Status          HandoffReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffReservation) IsTerminal() bool {
	switch h.Status {
	case HandoffReservationStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoffReservation) CanMoveTo(next HandoffReservationStatus) bool {
	switch h.Status {
	case HandoffReservationStatusProposed:
		switch next {
		case HandoffReservationStatusApproved:
			return true
		}
		return false
	case HandoffReservationStatusApproved:
		switch next {
		case HandoffReservationStatusRejected, HandoffReservationStatusWithdrawn:
			return true
		}
		return false
	case HandoffReservationStatusRejected:
		switch next {
		case HandoffReservationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffReservation) MoveTo(next HandoffReservationStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff reservation %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff reservation", h.Code)
}

func (h *HandoffReservation) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoffReservation) NetValue() float64 {
	return math.Round(h.Rate*float64(h.GraceDays)*100) / 100
}

func (h *HandoffReservation) Copy() *HandoffReservation {
	return &HandoffReservation{
		Code:            h.Code,
		Label:           h.Label,
		StartsAt:        h.StartsAt,
		Visible:         h.Visible,
		GraceDays:       h.GraceDays,
		DurationMinutes: h.DurationMinutes,
		Tags:            h.Tags,
		Rate:            h.Rate,
		Status:          h.Status,
	}
}

func (h *HandoffReservation) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoffReservation starts a handoff reservation in status proposed.
func NewHandoffReservation(code string, label string) *HandoffReservation {
	return &HandoffReservation{
		Code:            code,
		Label:           label,
		StartsAt:        0,
		Visible:         false,
		GraceDays:       0,
		DurationMinutes: 0,
		Tags:            []string{},
		Rate:            0.0,
		Status:          HandoffReservationStatusProposed,
	}
}

// HandoffReservationRule is a rule a handoff reservation must pass. Check returns its problems, or none.
type HandoffReservationRule interface {
	Check(item *HandoffReservation) []string
}

type HandoffReservationStartsAtRangeRule struct {
	Min int
	Max int
}

var _ HandoffReservationRule = (*HandoffReservationStartsAtRangeRule)(nil)

func (h *HandoffReservationStartsAtRangeRule) Check(item *HandoffReservation) []string {
	value := item.StartsAt
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffReservationDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ HandoffReservationRule = (*HandoffReservationDurationMinutesRangeRule)(nil)

func (h *HandoffReservationDurationMinutesRangeRule) Check(item *HandoffReservation) []string {
	value := item.DurationMinutes
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffReservationCodeLengthRule struct {
	MaxLength int
}

var _ HandoffReservationRule = (*HandoffReservationCodeLengthRule)(nil)

func (h *HandoffReservationCodeLengthRule) Check(item *HandoffReservation) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffReservationRequiredLabelRule struct {
	Message string
}

var _ HandoffReservationRule = (*HandoffReservationRequiredLabelRule)(nil)

func (h *HandoffReservationRequiredLabelRule) Check(item *HandoffReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffReservationRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffReservationRule = (*HandoffReservationRateRangeRule)(nil)

func (h *HandoffReservationRateRangeRule) Check(item *HandoffReservation) []string {
	value := item.Rate
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffReservationLabelLengthRule struct {
	MaxLength int
}

var _ HandoffReservationRule = (*HandoffReservationLabelLengthRule)(nil)

func (h *HandoffReservationLabelLengthRule) Check(item *HandoffReservation) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffReservationValidator runs every rule of a handoff reservation.
type HandoffReservationValidator struct {
	Rules []HandoffReservationRule
}

func (h *HandoffReservationValidator) Validate(item *HandoffReservation) []string {
	problems := []string{}
	for _, ruleValue := range h.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (h *HandoffReservationValidator) RequireValid(item *HandoffReservation) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffReservationValidator) ValidateAll(items []*HandoffReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffReservationValidator() *HandoffReservationValidator {
	return &HandoffReservationValidator{
		Rules: []HandoffReservationRule{
			&HandoffReservationStartsAtRangeRule{Min: 64, Max: 86400},
			&HandoffReservationDurationMinutesRangeRule{Min: 16, Max: 32},
			&HandoffReservationCodeLengthRule{MaxLength: 16},
			&HandoffReservationRequiredLabelRule{Message: "handoff reservation needs a value"},
			&HandoffReservationRateRangeRule{Min: 0.8, Max: 2656.1},
			&HandoffReservationLabelLengthRule{MaxLength: 86400},
		},
	}
}

// HandoffReservationModifier is one step of the handoff reservation calculation.
type HandoffReservationModifier interface {
	Describe() string
	Adjust(item *HandoffReservation, value float64) float64
}

type FlaggedHandoffReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffReservationModifier = (*FlaggedHandoffReservationAdjuster)(nil)

func (f *FlaggedHandoffReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffReservationAdjuster) Adjust(item *HandoffReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type HandoffReservationGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ HandoffReservationModifier = (*HandoffReservationGraceDaysOffsetAdjuster)(nil)

func (h *HandoffReservationGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", h.Weight)
}

func (h *HandoffReservationGraceDaysOffsetAdjuster) Adjust(item *HandoffReservation, value float64) float64 {
	return value + float64(item.GraceDays)*h.Weight
}

type RoundingHandoffReservationAdjuster struct {
	Step float64
}

var _ HandoffReservationModifier = (*RoundingHandoffReservationAdjuster)(nil)

func (r *RoundingHandoffReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffReservationAdjuster) Adjust(item *HandoffReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoffReservationEngine runs the handoff reservation steps in order and keeps a trace of each.
type HandoffReservationEngine struct {
	Steps   []HandoffReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffReservationEngine) Evaluate(item *HandoffReservation) float64 {
	current := item.NetValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffReservationEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffReservationEngine) EvaluateAll(items []*HandoffReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoffReservationEngine(flagsValue *flags.Registry) *HandoffReservationEngine {
	return &HandoffReservationEngine{
		Steps: []HandoffReservationModifier{
			&FlaggedHandoffReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "handoff-reservation-tiered",
				Percent: 2.7,
			},
			&HandoffReservationGraceDaysOffsetAdjuster{Weight: 1.99},
			&RoundingHandoffReservationAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 2030.0,
	}
}

// ProbeHandoffReservation runs the default retry policy against a probe that succeeds late.
func ProbeHandoffReservation() int {
	policy := retry.DefaultPolicy("handoff-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyHandoffReservation names the band a handoff reservation score falls in.
func ClassifyHandoffReservation(score float64) string {
	if score < 11.1 {
		return "high"
	}
	if score < 66.9 {
		return "medium"
	}
	if score < 71.7 {
		return "minimal"
	}
	if score < 87.1 {
		return "elevated"
	}
	return "ok"
}
