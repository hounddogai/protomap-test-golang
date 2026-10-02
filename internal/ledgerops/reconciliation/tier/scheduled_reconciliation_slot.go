package tier

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledReconciliationSlotStatus where a scheduled reconciliation slot is in its life cycle.
type ScheduledReconciliationSlotStatus string

const (
	ScheduledReconciliationSlotStatusIdle     ScheduledReconciliationSlotStatus = "idle"
	ScheduledReconciliationSlotStatusWarming  ScheduledReconciliationSlotStatus = "warming"
	ScheduledReconciliationSlotStatusReady    ScheduledReconciliationSlotStatus = "ready"
	ScheduledReconciliationSlotStatusDraining ScheduledReconciliationSlotStatus = "draining"
	ScheduledReconciliationSlotStatusStopped  ScheduledReconciliationSlotStatus = "stopped"
)

// ScheduledReconciliationSlot is one scheduled reconciliation slot, with what the planners need to act on it.
type ScheduledReconciliationSlot struct {
	Code         string
	Label        string
	Capacity     int
	Retries      int
	DiscountRate float64
	Status       ScheduledReconciliationSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledReconciliationSlot) IsTerminal() bool {
	switch s.Status {
	case ScheduledReconciliationSlotStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledReconciliationSlot) CanMoveTo(next ScheduledReconciliationSlotStatus) bool {
	switch s.Status {
	case ScheduledReconciliationSlotStatusIdle:
		return next == ScheduledReconciliationSlotStatusReady
	case ScheduledReconciliationSlotStatusWarming:
		switch next {
		case ScheduledReconciliationSlotStatusStopped:
			return true
		}
		return false
	case ScheduledReconciliationSlotStatusReady:
		return next == ScheduledReconciliationSlotStatusDraining
	case ScheduledReconciliationSlotStatusDraining:
		switch next {
		case ScheduledReconciliationSlotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledReconciliationSlot) MoveTo(next ScheduledReconciliationSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled reconciliation slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledReconciliationSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScheduledReconciliationSlot) EffectiveTotal() float64 {
	return math.Round((s.DiscountRate+float64(s.Retries))*100) / 100
}

func (s *ScheduledReconciliationSlot) Copy() *ScheduledReconciliationSlot {
	return &ScheduledReconciliationSlot{
		Code:         s.Code,
		Label:        s.Label,
		Capacity:     s.Capacity,
		Retries:      s.Retries,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ScheduledReconciliationSlot) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledReconciliationSlot starts a scheduled reconciliation slot in status idle.
func NewScheduledReconciliationSlot(code string, label string) *ScheduledReconciliationSlot {
	return &ScheduledReconciliationSlot{
		Code:         code,
		Label:        label,
		Capacity:     0,
		Retries:      0,
		DiscountRate: 0.0,
		Status:       ScheduledReconciliationSlotStatusIdle,
	}
}

// ScheduledReconciliationSlotRule is a rule a scheduled reconciliation slot must pass. Check returns its
// problems, or none.
type ScheduledReconciliationSlotRule interface {
	Check(item *ScheduledReconciliationSlot) []string
}

type ScheduledReconciliationSlotCodePrefixRule struct {
	Prefix string
}

var _ ScheduledReconciliationSlotRule = (*ScheduledReconciliationSlotCodePrefixRule)(nil)

func (s *ScheduledReconciliationSlotCodePrefixRule) Check(item *ScheduledReconciliationSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledReconciliationSlotRequiredCodeRule struct {
	Message string
}

var _ ScheduledReconciliationSlotRule = (*ScheduledReconciliationSlotRequiredCodeRule)(nil)

func (s *ScheduledReconciliationSlotRequiredCodeRule) Check(item *ScheduledReconciliationSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledReconciliationSlotDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledReconciliationSlotRule = (*ScheduledReconciliationSlotDiscountRateRangeRule)(nil)

func (s *ScheduledReconciliationSlotDiscountRateRangeRule) Check(item *ScheduledReconciliationSlot) []string {
	value := item.DiscountRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledReconciliationSlotRequiredLabelRule struct {
	Message string
}

var _ ScheduledReconciliationSlotRule = (*ScheduledReconciliationSlotRequiredLabelRule)(nil)

func (s *ScheduledReconciliationSlotRequiredLabelRule) Check(item *ScheduledReconciliationSlot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledReconciliationSlotValidator runs every rule of a scheduled reconciliation slot.
type ScheduledReconciliationSlotValidator struct {
	Rules []ScheduledReconciliationSlotRule
}

func (s *ScheduledReconciliationSlotValidator) Validate(item *ScheduledReconciliationSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledReconciliationSlotValidator) RequireValid(item *ScheduledReconciliationSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledReconciliationSlotValidator) ValidateAll(items []*ScheduledReconciliationSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledReconciliationSlotValidator() *ScheduledReconciliationSlotValidator {
	return &ScheduledReconciliationSlotValidator{
		Rules: []ScheduledReconciliationSlotRule{
			&ScheduledReconciliationSlotCodePrefixRule{Prefix: "ACM"},
			&ScheduledReconciliationSlotRequiredCodeRule{Message: "scheduled reconciliation slot needs a value"},
			&ScheduledReconciliationSlotDiscountRateRangeRule{Min: 6.2, Max: 3750.8},
			&ScheduledReconciliationSlotRequiredLabelRule{
				Message: "scheduled reconciliation slot needs a value",
			},
		},
	}
}

// ScheduledReconciliationSlotModifier is one step of the scheduled reconciliation slot calculation.
type ScheduledReconciliationSlotModifier interface {
	Describe() string
	Adjust(item *ScheduledReconciliationSlot, value float64) float64
}

type TieredScheduledReconciliationSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledReconciliationSlotModifier = (*TieredScheduledReconciliationSlotAdjuster)(nil)

func (tsrsa *TieredScheduledReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrsa.Bounds))
}

func (tsrsa *TieredScheduledReconciliationSlotAdjuster) Adjust(item *ScheduledReconciliationSlot, value float64) float64 {
	for index := range len(tsrsa.Bounds) {
		if value <= tsrsa.Bounds[index] && index < len(tsrsa.Rates) {
			return value * tsrsa.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledReconciliationSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledReconciliationSlotModifier = (*FlaggedScheduledReconciliationSlotAdjuster)(nil)

func (f *FlaggedScheduledReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledReconciliationSlotAdjuster) Adjust(item *ScheduledReconciliationSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapScheduledReconciliationSlotAdjuster struct {
	Cap float64
}

var _ ScheduledReconciliationSlotModifier = (*CapScheduledReconciliationSlotAdjuster)(nil)

func (c *CapScheduledReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledReconciliationSlotAdjuster) Adjust(item *ScheduledReconciliationSlot, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledReconciliationSlotEngine runs the scheduled reconciliation slot steps in order and keeps a trace
// of each.
type ScheduledReconciliationSlotEngine struct {
	Steps   []ScheduledReconciliationSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledReconciliationSlotEngine) Compute(item *ScheduledReconciliationSlot) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledReconciliationSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledReconciliationSlotEngine) EvaluateAll(items []*ScheduledReconciliationSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledReconciliationSlotEngine(flagsValue *flags.Registry) *ScheduledReconciliationSlotEngine {
	return &ScheduledReconciliationSlotEngine{
		Steps: []ScheduledReconciliationSlotModifier{
			&TieredScheduledReconciliationSlotAdjuster{
				Bounds: []float64{2573.0, 9610.0},
				Rates:  []float64{1.14, 1.16},
			},
			&FlaggedScheduledReconciliationSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-reconciliation-slot-rolling",
				Percent: -4.9,
			},
			&CapScheduledReconciliationSlotAdjuster{Cap: 21898.0},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 99739.4,
	}
}

// ScheduledReconciliationSlotView how screens and exports show a scheduled reconciliation slot.
type ScheduledReconciliationSlotView struct {
	Code         string
	Label        string
	Capacity     string
	Retries      string
	DiscountRate string
	StatusLabel  string
}

func ToScheduledReconciliationSlotView(item *ScheduledReconciliationSlot) *ScheduledReconciliationSlotView {
	return &ScheduledReconciliationSlotView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 64),
		Capacity:     strconv.Itoa(item.Capacity),
		Retries:      strconv.Itoa(item.Retries),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledReconciliationSlotViews(items []*ScheduledReconciliationSlot) []*ScheduledReconciliationSlotView {
	views := []*ScheduledReconciliationSlotView{}
	for _, item := range items {
		views = append(views, ToScheduledReconciliationSlotView(item))
	}
	return views
}

func SumScheduledReconciliationSlotView(view *ScheduledReconciliationSlotView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedRetries) + parsedDiscountRate, nil
}

func MergeScheduledReconciliationSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeScheduledReconciliationSlotCode puts a scheduled reconciliation slot code in its canonical SRS-
// form.
func NormalizeScheduledReconciliationSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SRS-") {
		return clean
	}
	return fmt.Sprintf("SRS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledReconciliationSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ScheduledReconciliationSlotBudgetFit counts how many amounts fit in a budget of 80389.0, in order.
func ScheduledReconciliationSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80389.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
