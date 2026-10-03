package rollup

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverPreferenceStatus where a handover preference is in its life cycle.
type HandoverPreferenceStatus string

const (
	HandoverPreferenceStatusNew     HandoverPreferenceStatus = "new"
	HandoverPreferenceStatusQueued  HandoverPreferenceStatus = "queued"
	HandoverPreferenceStatusRunning HandoverPreferenceStatus = "running"
	HandoverPreferenceStatusDone    HandoverPreferenceStatus = "done"
	HandoverPreferenceStatusFailed  HandoverPreferenceStatus = "failed"
)

// HandoverPreference is one handover preference, with what the planners need to act on it.
type HandoverPreference struct {
	Code       string
	Title      string
	MarginRate float64
	GraceDays  int
	Version    int
	Status     HandoverPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverPreference) IsTerminal() bool {
	switch h.Status {
	case HandoverPreferenceStatusFailed:
		return true
	}
	return false
}

func (h *HandoverPreference) CanMoveTo(next HandoverPreferenceStatus) bool {
	switch h.Status {
	case HandoverPreferenceStatusNew:
		return next == HandoverPreferenceStatusRunning || next == HandoverPreferenceStatusFailed
	case HandoverPreferenceStatusQueued:
		switch next {
		case HandoverPreferenceStatusRunning, HandoverPreferenceStatusFailed:
			return true
		}
		return false
	case HandoverPreferenceStatusRunning:
		switch next {
		case HandoverPreferenceStatusDone:
			return true
		}
		return false
	case HandoverPreferenceStatusDone:
		switch next {
		case HandoverPreferenceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverPreference) MoveTo(next HandoverPreferenceStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover preference %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Version += 1
	return nil
}

func (h *HandoverPreference) Label() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Title)
}

func (h *HandoverPreference) NetExposure() float64 {
	return math.Round(float64(h.GraceDays)*h.MarginRate*100) / 100
}

func (h *HandoverPreference) Copy() *HandoverPreference {
	return &HandoverPreference{
		Code:       h.Code,
		Title:      h.Title,
		MarginRate: h.MarginRate,
		GraceDays:  h.GraceDays,
		Version:    h.Version,
		Status:     h.Status,
	}
}

func (h *HandoverPreference) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoverPreference starts a handover preference in status new.
func NewHandoverPreference(code string, title string) *HandoverPreference {
	return &HandoverPreference{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		GraceDays:  0,
		Version:    0,
		Status:     HandoverPreferenceStatusNew,
	}
}

// HandoverPreferenceRule is a rule a handover preference must pass. Check returns its problems, or none.
type HandoverPreferenceRule interface {
	Check(item *HandoverPreference) []string
}

type HandoverPreferenceGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoverPreferenceRule = (*HandoverPreferenceGraceDaysRangeRule)(nil)

func (h *HandoverPreferenceGraceDaysRangeRule) Check(item *HandoverPreference) []string {
	value := item.GraceDays
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverPreferenceRequiredCodeRule struct {
	Message string
}

var _ HandoverPreferenceRule = (*HandoverPreferenceRequiredCodeRule)(nil)

func (h *HandoverPreferenceRequiredCodeRule) Check(item *HandoverPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverPreferenceMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverPreferenceRule = (*HandoverPreferenceMarginRateRangeRule)(nil)

func (h *HandoverPreferenceMarginRateRangeRule) Check(item *HandoverPreference) []string {
	value := item.MarginRate
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverPreferenceAllowedTitleRule struct {
	Allowed []string
}

var _ HandoverPreferenceRule = (*HandoverPreferenceAllowedTitleRule)(nil)

func (h *HandoverPreferenceAllowedTitleRule) Check(item *HandoverPreference) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

type HandoverPreferenceVersionRangeRule struct {
	Min int
	Max int
}

var _ HandoverPreferenceRule = (*HandoverPreferenceVersionRangeRule)(nil)

func (h *HandoverPreferenceVersionRangeRule) Check(item *HandoverPreference) []string {
	value := item.Version
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, h.Max))
	}
	return problems
}

// HandoverPreferenceValidator runs every rule of a handover preference.
type HandoverPreferenceValidator struct {
	Rules []HandoverPreferenceRule
}

func (h *HandoverPreferenceValidator) Validate(item *HandoverPreference) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverPreferenceValidator) RequireValid(item *HandoverPreference) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverPreferenceValidator) ValidateAll(items []*HandoverPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverPreferenceValidator() *HandoverPreferenceValidator {
	return &HandoverPreferenceValidator{
		Rules: []HandoverPreferenceRule{
			&HandoverPreferenceGraceDaysRangeRule{Min: 64, Max: 86400},
			&HandoverPreferenceRequiredCodeRule{Message: "handover preference needs an entry"},
			&HandoverPreferenceMarginRateRangeRule{Min: 3.0, Max: 4480.1},
			&HandoverPreferenceAllowedTitleRule{Allowed: []string{"capped", "global"}},
			&HandoverPreferenceVersionRangeRule{Min: 16, Max: 3600},
		},
	}
}

// HandoverPreferenceStep is one step of the handover preference calculation.
type HandoverPreferenceStep interface {
	Describe() string
	Adjust(item *HandoverPreference, value float64) float64
}

type TitleHandoverPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ HandoverPreferenceStep = (*TitleHandoverPreferenceAdjuster)(nil)

func (thpa *TitleHandoverPreferenceAdjuster) Describe() string {
	return "by title"
}

func (thpa *TitleHandoverPreferenceAdjuster) Adjust(item *HandoverPreference, value float64) float64 {
	factor, ok := thpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoverPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverPreferenceStep = (*FlaggedHandoverPreferenceAdjuster)(nil)

func (f *FlaggedHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverPreferenceAdjuster) Adjust(item *HandoverPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredHandoverPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverPreferenceStep = (*TieredHandoverPreferenceAdjuster)(nil)

func (thpa *TieredHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thpa.Bounds))
}

func (thpa *TieredHandoverPreferenceAdjuster) Adjust(item *HandoverPreference, value float64) float64 {
	for index := range len(thpa.Bounds) {
		if value <= thpa.Bounds[index] && index < len(thpa.Rates) {
			return value * thpa.Rates[index]
		}
	}
	return value
}

type CapHandoverPreferenceAdjuster struct {
	Cap float64
}

var _ HandoverPreferenceStep = (*CapHandoverPreferenceAdjuster)(nil)

func (c *CapHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverPreferenceAdjuster) Adjust(item *HandoverPreference, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingHandoverPreferenceAdjuster struct {
	Step float64
}

var _ HandoverPreferenceStep = (*RoundingHandoverPreferenceAdjuster)(nil)

func (r *RoundingHandoverPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverPreferenceAdjuster) Adjust(item *HandoverPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoverPreferenceEngine runs the handover preference steps in order and keeps a trace of each.
type HandoverPreferenceEngine struct {
	Steps   []HandoverPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverPreferenceEngine) Run(item *HandoverPreference) float64 {
	current := item.NetExposure()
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

func (h *HandoverPreferenceEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverPreferenceEngine) EvaluateAll(items []*HandoverPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoverPreferenceEngine(flagsValue *flags.Registry) *HandoverPreferenceEngine {
	return &HandoverPreferenceEngine{
		Steps: []HandoverPreferenceStep{
			&TitleHandoverPreferenceAdjuster{Factors: map[string]float64{"north": 1.33, "retail": 0.76}},
			&FlaggedHandoverPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "handover-preference-seasonal",
				Percent: 0.1,
			},
			&TieredHandoverPreferenceAdjuster{
				Bounds: []float64{876.0, 4838.0, 4962.0, 6199.0},
				Rates:  []float64{1.03, 1.04, 1.11, 0.96},
			},
			&CapHandoverPreferenceAdjuster{Cap: 17378.0},
			&RoundingHandoverPreferenceAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 12378.9,
	}
}

func HandoverPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeHandoverPreferenceCode puts a handover preference code in its canonical HP- form.
func NormalizeHandoverPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HP-") {
		return clean
	}
	return fmt.Sprintf("HP-%v", strings.ReplaceAll(clean, " ", "-"))
}
