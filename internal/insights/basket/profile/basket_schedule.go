package profile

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

// BasketScheduleStatus where a basket schedule is in its life cycle.
type BasketScheduleStatus string

const (
	BasketScheduleStatusNew     BasketScheduleStatus = "new"
	BasketScheduleStatusQueued  BasketScheduleStatus = "queued"
	BasketScheduleStatusRunning BasketScheduleStatus = "running"
	BasketScheduleStatusDone    BasketScheduleStatus = "done"
	BasketScheduleStatusFailed  BasketScheduleStatus = "failed"
)

// BasketSchedule is a basket schedule. Its code is unique within a tenant.
type BasketSchedule struct {
	Code       string
	Label      string
	MarginRate float64
	BasketSize int
	SKU        string
	Status     BasketScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketSchedule) IsTerminal() bool {
	switch b.Status {
	case BasketScheduleStatusFailed:
		return true
	}
	return false
}

func (b *BasketSchedule) CanMoveTo(next BasketScheduleStatus) bool {
	switch b.Status {
	case BasketScheduleStatusNew:
		switch next {
		case BasketScheduleStatusDone:
			return true
		}
		return false
	case BasketScheduleStatusQueued:
		switch next {
		case BasketScheduleStatusDone:
			return true
		}
		return false
	case BasketScheduleStatusRunning:
		return next == BasketScheduleStatusDone || next == BasketScheduleStatusFailed
	case BasketScheduleStatusDone:
		switch next {
		case BasketScheduleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BasketSchedule) MoveTo(next BasketScheduleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket schedule %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BasketSchedule) WeightedValue() float64 {
	return math.Round((b.MarginRate+float64(b.BasketSize))*100) / 100
}

func (b *BasketSchedule) Copy() *BasketSchedule {
	return &BasketSchedule{
		Code:       b.Code,
		Label:      b.Label,
		MarginRate: b.MarginRate,
		BasketSize: b.BasketSize,
		SKU:        b.SKU,
		Status:     b.Status,
	}
}

func (b *BasketSchedule) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBasketSchedule starts a basket schedule in status new.
func NewBasketSchedule(code string, label string) *BasketSchedule {
	return &BasketSchedule{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		BasketSize: 0,
		SKU:        "",
		Status:     BasketScheduleStatusNew,
	}
}

// BasketScheduleRule is a rule a basket schedule must pass. Check returns its problems, or none.
type BasketScheduleRule interface {
	Check(item *BasketSchedule) []string
}

type BasketScheduleSKULengthRule struct {
	MaxLength int
}

var _ BasketScheduleRule = (*BasketScheduleSKULengthRule)(nil)

func (b *BasketScheduleSKULengthRule) Check(item *BasketSchedule) []string {
	size := len(item.SKU)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketScheduleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ BasketScheduleRule = (*BasketScheduleMarginRateRangeRule)(nil)

func (b *BasketScheduleMarginRateRangeRule) Check(item *BasketSchedule) []string {
	value := item.MarginRate
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, b.Max))
	}
	return problems
}

type BasketScheduleRequiredCodeRule struct {
	Message string
}

var _ BasketScheduleRule = (*BasketScheduleRequiredCodeRule)(nil)

func (b *BasketScheduleRequiredCodeRule) Check(item *BasketSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketScheduleLabelLengthRule struct {
	MaxLength int
}

var _ BasketScheduleRule = (*BasketScheduleLabelLengthRule)(nil)

func (b *BasketScheduleLabelLengthRule) Check(item *BasketSchedule) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketScheduleBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ BasketScheduleRule = (*BasketScheduleBasketSizeRangeRule)(nil)

func (b *BasketScheduleBasketSizeRangeRule) Check(item *BasketSchedule) []string {
	value := item.BasketSize
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketScheduleRequiredLabelRule struct {
	Message string
}

var _ BasketScheduleRule = (*BasketScheduleRequiredLabelRule)(nil)

func (b *BasketScheduleRequiredLabelRule) Check(item *BasketSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketScheduleValidator runs every rule of a basket schedule.
type BasketScheduleValidator struct {
	Rules []BasketScheduleRule
}

func (b *BasketScheduleValidator) Validate(item *BasketSchedule) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketScheduleValidator) RequireValid(item *BasketSchedule) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketScheduleValidator) ValidateAll(items []*BasketSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketScheduleValidator() *BasketScheduleValidator {
	return &BasketScheduleValidator{
		Rules: []BasketScheduleRule{
			&BasketScheduleSKULengthRule{MaxLength: 120},
			&BasketScheduleMarginRateRangeRule{Min: 1.7, Max: 3130.9},
			&BasketScheduleRequiredCodeRule{Message: "basket schedule needs a value"},
			&BasketScheduleLabelLengthRule{MaxLength: 3600},
			&BasketScheduleBasketSizeRangeRule{Min: 16, Max: 64},
			&BasketScheduleRequiredLabelRule{Message: "basket schedule needs a value"},
		},
	}
}

// BasketScheduleAdjuster is one step of the basket schedule calculation.
type BasketScheduleAdjuster interface {
	Describe() string
	Adjust(item *BasketSchedule, value float64) float64
}

type RoundingBasketScheduleAdjuster struct {
	Step float64
}

var _ BasketScheduleAdjuster = (*RoundingBasketScheduleAdjuster)(nil)

func (r *RoundingBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketScheduleAdjuster) Adjust(item *BasketSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedBasketScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketScheduleAdjuster = (*FlaggedBasketScheduleAdjuster)(nil)

func (f *FlaggedBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketScheduleAdjuster) Adjust(item *BasketSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumBasketScheduleAdjuster struct {
	Minimum float64
}

var _ BasketScheduleAdjuster = (*MinimumBasketScheduleAdjuster)(nil)

func (m *MinimumBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketScheduleAdjuster) Adjust(item *BasketSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type BasketScheduleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ BasketScheduleAdjuster = (*BasketScheduleMarginRateOffsetAdjuster)(nil)

func (b *BasketScheduleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", b.Weight)
}

func (b *BasketScheduleMarginRateOffsetAdjuster) Adjust(item *BasketSchedule, value float64) float64 {
	return value + item.MarginRate*b.Weight
}

// BasketScheduleEngine runs the basket schedule steps in order and keeps a trace of each.
type BasketScheduleEngine struct {
	Steps   []BasketScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketScheduleEngine) Price(item *BasketSchedule) float64 {
	current := item.WeightedValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketScheduleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketScheduleEngine) EvaluateAll(items []*BasketSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketScheduleEngine(flagsValue *flags.Registry) *BasketScheduleEngine {
	return &BasketScheduleEngine{
		Steps: []BasketScheduleAdjuster{
			&RoundingBasketScheduleAdjuster{Step: 0.25},
			&FlaggedBasketScheduleAdjuster{Flags: flagsValue, Flag: "basket-schedule-legacy", Percent: 8.4},
			&MinimumBasketScheduleAdjuster{Minimum: 1.7},
			&BasketScheduleMarginRateOffsetAdjuster{Weight: 1.72},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 90765.3,
	}
}

// BasketScheduleBudgetFit counts how many amounts fit in a budget of 80401.0, in order.
func BasketScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80401.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBasketScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
