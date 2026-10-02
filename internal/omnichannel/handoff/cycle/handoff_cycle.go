// Package cycle holds the handoff cycle records of omnichannel's handoff work, and the rules, stores, and
// calculations around them.
package cycle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffCycleStatus where a handoff cycle is in its life cycle.
type HandoffCycleStatus string

const (
	HandoffCycleStatusCreated   HandoffCycleStatus = "created"
	HandoffCycleStatusValidated HandoffCycleStatus = "validated"
	HandoffCycleStatusPublished HandoffCycleStatus = "published"
	HandoffCycleStatusRetired   HandoffCycleStatus = "retired"
)

// HandoffCycle is the record of a handoff cycle and its current status.
type HandoffCycle struct {
	Code       string
	Name       string
	FloorValue float64
	EndsAt     int
	Margin     float64
	MarginRate float64
	ExpiresAt  int
	UpdatedAt  int
	SKU        string
	Label      string
	Status     HandoffCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffCycle) IsTerminal() bool {
	switch h.Status {
	case HandoffCycleStatusRetired:
		return true
	}
	return false
}

func (h *HandoffCycle) CanMoveTo(next HandoffCycleStatus) bool {
	switch h.Status {
	case HandoffCycleStatusCreated:
		return next == HandoffCycleStatusValidated || next == HandoffCycleStatusPublished
	case HandoffCycleStatusValidated:
		switch next {
		case HandoffCycleStatusPublished:
			return true
		}
		return false
	case HandoffCycleStatusPublished:
		return next == HandoffCycleStatusRetired
	}
	return false
}

func (h *HandoffCycle) MoveTo(next HandoffCycleStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff cycle %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.EndsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffCycle) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Name)
}

func (h *HandoffCycle) AdjustedVolume() float64 {
	return math.Round((h.MarginRate-h.FloorValue)*100) / 100
}

func (h *HandoffCycle) Copy() *HandoffCycle {
	return &HandoffCycle{
		Code:       h.Code,
		Name:       h.Name,
		FloorValue: h.FloorValue,
		EndsAt:     h.EndsAt,
		Margin:     h.Margin,
		MarginRate: h.MarginRate,
		ExpiresAt:  h.ExpiresAt,
		UpdatedAt:  h.UpdatedAt,
		SKU:        h.SKU,
		Label:      h.Label,
		Status:     h.Status,
	}
}

func (h *HandoffCycle) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoffCycle starts a handoff cycle in status created.
func NewHandoffCycle(code string, name string) *HandoffCycle {
	return &HandoffCycle{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		EndsAt:     0,
		Margin:     0.0,
		MarginRate: 0.0,
		ExpiresAt:  0,
		UpdatedAt:  0,
		SKU:        "",
		Label:      "",
		Status:     HandoffCycleStatusCreated,
	}
}

// HandoffCycleRule is a rule a handoff cycle must pass. Check returns its problems, or none.
type HandoffCycleRule interface {
	Check(item *HandoffCycle) []string
}

type HandoffCycleRequiredSKURule struct {
	Message string
}

var _ HandoffCycleRule = (*HandoffCycleRequiredSKURule)(nil)

func (h *HandoffCycleRequiredSKURule) Check(item *HandoffCycle) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffCycleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffCycleRule = (*HandoffCycleMarginRangeRule)(nil)

func (h *HandoffCycleMarginRangeRule) Check(item *HandoffCycle) []string {
	value := item.Margin
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffCycleCodePrefixRule struct {
	Prefix string
}

var _ HandoffCycleRule = (*HandoffCycleCodePrefixRule)(nil)

func (h *HandoffCycleCodePrefixRule) Check(item *HandoffCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffCycleRequiredCodeRule struct {
	Message string
}

var _ HandoffCycleRule = (*HandoffCycleRequiredCodeRule)(nil)

func (h *HandoffCycleRequiredCodeRule) Check(item *HandoffCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffCycleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ HandoffCycleRule = (*HandoffCycleEndsAtRangeRule)(nil)

func (h *HandoffCycleEndsAtRangeRule) Check(item *HandoffCycle) []string {
	value := item.EndsAt
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, h.Max))
	}
	return problems
}

// HandoffCycleValidator runs every rule of a handoff cycle.
type HandoffCycleValidator struct {
	Rules []HandoffCycleRule
}

func (h *HandoffCycleValidator) Validate(item *HandoffCycle) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffCycleValidator) RequireValid(item *HandoffCycle) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffCycleValidator) ValidateAll(items []*HandoffCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffCycleValidator() *HandoffCycleValidator {
	return &HandoffCycleValidator{
		Rules: []HandoffCycleRule{
			&HandoffCycleRequiredSKURule{Message: "handoff cycle needs a value"},
			&HandoffCycleMarginRangeRule{Min: 7.1, Max: 3564.9},
			&HandoffCycleCodePrefixRule{Prefix: "OPS"},
			&HandoffCycleRequiredCodeRule{Message: "handoff cycle needs an entry"},
			&HandoffCycleEndsAtRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// HandoffCycleModifier is one step of the handoff cycle calculation.
type HandoffCycleModifier interface {
	Describe() string
	Adjust(item *HandoffCycle, value float64) float64
}

type PercentHandoffCycleAdjuster struct {
	Percent float64
}

var _ HandoffCycleModifier = (*PercentHandoffCycleAdjuster)(nil)

func (p *PercentHandoffCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffCycleAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoffCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffCycleModifier = (*TieredHandoffCycleAdjuster)(nil)

func (thca *TieredHandoffCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thca.Bounds))
}

func (thca *TieredHandoffCycleAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	for index := range len(thca.Bounds) {
		if value <= thca.Bounds[index] && index < len(thca.Rates) {
			return value * thca.Rates[index]
		}
	}
	return value
}

type NameHandoffCycleAdjuster struct {
	Factors map[string]float64
}

var _ HandoffCycleModifier = (*NameHandoffCycleAdjuster)(nil)

func (n *NameHandoffCycleAdjuster) Describe() string {
	return "by name"
}

func (n *NameHandoffCycleAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type HandoffCycleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ HandoffCycleModifier = (*HandoffCycleMarginRateOffsetAdjuster)(nil)

func (h *HandoffCycleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", h.Weight)
}

func (h *HandoffCycleMarginRateOffsetAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	return value + item.MarginRate*h.Weight
}

type MinimumHandoffCycleAdjuster struct {
	Minimum float64
}

var _ HandoffCycleModifier = (*MinimumHandoffCycleAdjuster)(nil)

func (m *MinimumHandoffCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffCycleAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapHandoffCycleAdjuster struct {
	Cap float64
}

var _ HandoffCycleModifier = (*CapHandoffCycleAdjuster)(nil)

func (c *CapHandoffCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffCycleAdjuster) Adjust(item *HandoffCycle, value float64) float64 {
	return min(value, c.Cap)
}

// HandoffCycleEngine runs the handoff cycle steps in order and keeps a trace of each.
type HandoffCycleEngine struct {
	Steps   []HandoffCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffCycleEngine) Compute(item *HandoffCycle) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffCycleEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffCycleEngine) EvaluateAll(items []*HandoffCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffCycleEngine() *HandoffCycleEngine {
	return &HandoffCycleEngine{
		Steps: []HandoffCycleModifier{
			&PercentHandoffCycleAdjuster{Percent: 7.6},
			&TieredHandoffCycleAdjuster{
				Bounds: []float64{1156.0, 1457.0, 4379.0},
				Rates:  []float64{1.07, 0.91, 0.97},
			},
			&NameHandoffCycleAdjuster{Factors: map[string]float64{"west": 1.03, "central": 1.18, "north": 1.07}},
			&HandoffCycleMarginRateOffsetAdjuster{Weight: 0.61},
			&MinimumHandoffCycleAdjuster{Minimum: 16.9},
			&CapHandoffCycleAdjuster{Cap: 30784.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 31665.5,
	}
}

// HandoffCycleView how screens and exports show a handoff cycle.
type HandoffCycleView struct {
	Code        string
	NameText    string
	FloorValue  string
	EndsAtText  string
	Margin      string
	MarginRate  string
	ExpiresAt   string
	UpdatedAt   string
	SKU         string
	Label       string
	StatusLabel string
}

func ToHandoffCycleView(item *HandoffCycle) *HandoffCycleView {
	return &HandoffCycleView{
		Code:        item.Code,
		NameText:    item.Name,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		EndsAtText:  strconv.Itoa(item.EndsAt),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		SKU:         item.SKU,
		Label:       item.Label,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffCycleViews(items []*HandoffCycle) []*HandoffCycleView {
	views := []*HandoffCycleView{}
	for _, item := range items {
		views = append(views, ToHandoffCycleView(item))
	}
	return views
}

func SumHandoffCycleView(view *HandoffCycleView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedFloorValue + float64(parsedEndsAt) + parsedMargin, nil
}

func HandoffCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeHandoffCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoffCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeHandoffCycleCode puts a handoff cycle code in its canonical HC- form.
func NormalizeHandoffCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HC-") {
		return clean
	}
	return fmt.Sprintf("HC-%v", strings.ReplaceAll(clean, " ", "-"))
}
