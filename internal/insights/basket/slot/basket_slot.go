// Package slot holds the basket slot records of insights's basket work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketSlotStatus where a basket slot is in its life cycle.
type BasketSlotStatus string

const (
	BasketSlotStatusPlanned    BasketSlotStatus = "planned"
	BasketSlotStatusScheduled  BasketSlotStatus = "scheduled"
	BasketSlotStatusInProgress BasketSlotStatus = "in_progress"
	BasketSlotStatusCompleted  BasketSlotStatus = "completed"
	BasketSlotStatusCancelled  BasketSlotStatus = "cancelled"
)

// BasketSlot is the record of a basket slot and its current status.
type BasketSlot struct {
	Code         string
	Label        string
	Description  string
	ShelfCode    string
	Phone        string
	ContactEmail string
	Score        float64
	Status       BasketSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketSlot) IsTerminal() bool {
	switch b.Status {
	case BasketSlotStatusCancelled:
		return true
	}
	return false
}

func (b *BasketSlot) CanMoveTo(next BasketSlotStatus) bool {
	switch b.Status {
	case BasketSlotStatusPlanned:
		return next == BasketSlotStatusScheduled || next == BasketSlotStatusInProgress
	case BasketSlotStatusScheduled:
		switch next {
		case BasketSlotStatusInProgress, BasketSlotStatusCompleted:
			return true
		}
		return false
	case BasketSlotStatusInProgress:
		switch next {
		case BasketSlotStatusCompleted, BasketSlotStatusCancelled:
			return true
		}
		return false
	case BasketSlotStatusCompleted:
		return next == BasketSlotStatusCancelled
	}
	return false
}

func (b *BasketSlot) MoveTo(next BasketSlotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket slot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "basket slot", b.Code)
}

func (b *BasketSlot) MeasuredValue() float64 {
	return b.Score
}

func (b *BasketSlot) Copy() *BasketSlot {
	return &BasketSlot{
		Code:         b.Code,
		Label:        b.Label,
		Description:  b.Description,
		ShelfCode:    b.ShelfCode,
		Phone:        b.Phone,
		ContactEmail: b.ContactEmail,
		Score:        b.Score,
		Status:       b.Status,
	}
}

func (b *BasketSlot) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBasketSlot starts a basket slot in status planned.
func NewBasketSlot(code string, label string) *BasketSlot {
	return &BasketSlot{
		Code:         code,
		Label:        label,
		Description:  "",
		ShelfCode:    "",
		Phone:        "",
		ContactEmail: "",
		Score:        0.0,
		Status:       BasketSlotStatusPlanned,
	}
}

// BasketSlotRule is a rule a basket slot must pass. Check returns its problems, or none.
type BasketSlotRule interface {
	Check(item *BasketSlot) []string
}

type BasketSlotScoreRangeRule struct {
	Min float64
	Max float64
}

var _ BasketSlotRule = (*BasketSlotScoreRangeRule)(nil)

func (b *BasketSlotScoreRangeRule) Check(item *BasketSlot) []string {
	value := item.Score
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketSlotRequiredLabelRule struct {
	Message string
}

var _ BasketSlotRule = (*BasketSlotRequiredLabelRule)(nil)

func (b *BasketSlotRequiredLabelRule) Check(item *BasketSlot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketSlotAllowedPhoneRule struct {
	Allowed []string
}

var _ BasketSlotRule = (*BasketSlotAllowedPhoneRule)(nil)

func (b *BasketSlotAllowedPhoneRule) Check(item *BasketSlot) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is blocked", item.Phone)}
	}
	return []string{}
}

// BasketSlotValidator runs every rule of a basket slot.
type BasketSlotValidator struct {
	Rules []BasketSlotRule
}

func (b *BasketSlotValidator) Validate(item *BasketSlot) []string {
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

func (b *BasketSlotValidator) RequireValid(item *BasketSlot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketSlotValidator) ValidateAll(items []*BasketSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketSlotValidator() *BasketSlotValidator {
	return &BasketSlotValidator{
		Rules: []BasketSlotRule{
			&BasketSlotScoreRangeRule{Min: 1.7, Max: 2244.8},
			&BasketSlotRequiredLabelRule{Message: "basket slot needs an entry"},
			&BasketSlotAllowedPhoneRule{Allowed: []string{"batched", "pending", "legacy"}},
		},
	}
}

// BasketSlotStep is one step of the basket slot calculation.
type BasketSlotStep interface {
	Describe() string
	Adjust(item *BasketSlot, value float64) float64
}

type BasketSlotScoreOffsetAdjuster struct {
	Weight float64
}

var _ BasketSlotStep = (*BasketSlotScoreOffsetAdjuster)(nil)

func (b *BasketSlotScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", b.Weight)
}

func (b *BasketSlotScoreOffsetAdjuster) Adjust(item *BasketSlot, value float64) float64 {
	return value + item.Score*b.Weight
}

type PercentBasketSlotAdjuster struct {
	Percent float64
}

var _ BasketSlotStep = (*PercentBasketSlotAdjuster)(nil)

func (p *PercentBasketSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketSlotAdjuster) Adjust(item *BasketSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumBasketSlotAdjuster struct {
	Minimum float64
}

var _ BasketSlotStep = (*MinimumBasketSlotAdjuster)(nil)

func (m *MinimumBasketSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketSlotAdjuster) Adjust(item *BasketSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBasketSlotAdjuster struct {
	Step float64
}

var _ BasketSlotStep = (*RoundingBasketSlotAdjuster)(nil)

func (r *RoundingBasketSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketSlotAdjuster) Adjust(item *BasketSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelBasketSlotAdjuster struct {
	Factors map[string]float64
}

var _ BasketSlotStep = (*LabelBasketSlotAdjuster)(nil)

func (l *LabelBasketSlotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBasketSlotAdjuster) Adjust(item *BasketSlot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BasketSlotEngine runs the basket slot steps in order and keeps a trace of each.
type BasketSlotEngine struct {
	Steps   []BasketSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketSlotEngine) Run(item *BasketSlot) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketSlotEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketSlotEngine) EvaluateAll(items []*BasketSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBasketSlotEngine() *BasketSlotEngine {
	return &BasketSlotEngine{
		Steps: []BasketSlotStep{
			&BasketSlotScoreOffsetAdjuster{Weight: 1.22},
			&PercentBasketSlotAdjuster{Percent: -11.0},
			&MinimumBasketSlotAdjuster{Minimum: 21.7},
			&RoundingBasketSlotAdjuster{Step: 0.25},
			&LabelBasketSlotAdjuster{Factors: map[string]float64{"east": 1.18, "north": 1.11, "online": 0.96}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 73363.2,
	}
}

// BasketSlotView how screens and exports show a basket slot.
type BasketSlotView struct {
	Code            string
	Label           string
	DescriptionText string
	ShelfCodeText   string
	Phone           string
	ContactEmail    string
	Score           string
	StatusLabel     string
}

func ToBasketSlotView(item *BasketSlot) *BasketSlotView {
	return &BasketSlotView{
		Code:            item.Code,
		Label:           text.Truncate(item.Label, 40),
		DescriptionText: item.Description,
		ShelfCodeText:   item.ShelfCode,
		Phone:           text.Truncate(item.Phone, 120),
		ContactEmail:    item.ContactEmail,
		Score:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBasketSlotViews(items []*BasketSlot) []*BasketSlotView {
	views := []*BasketSlotView{}
	for _, item := range items {
		views = append(views, ToBasketSlotView(item))
	}
	return views
}

func SumBasketSlotView(view *BasketSlotView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func BasketSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeBasketSlot runs the default retry policy against a probe that succeeds late.
func ProbeBasketSlot() int {
	policy := retry.DefaultPolicy("basket-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BasketSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeBasketSlotCode puts a basket slot code in its canonical BS- form.
func NormalizeBasketSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BS-") {
		return clean
	}
	return fmt.Sprintf("BS-%v", strings.ReplaceAll(clean, " ", "-"))
}
