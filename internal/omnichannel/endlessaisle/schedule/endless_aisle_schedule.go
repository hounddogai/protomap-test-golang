// Package schedule holds the endless aisle schedule records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleScheduleStatus where a endless aisle schedule is in its life cycle.
type EndlessAisleScheduleStatus string

const (
	EndlessAisleScheduleStatusProposed  EndlessAisleScheduleStatus = "proposed"
	EndlessAisleScheduleStatusApproved  EndlessAisleScheduleStatus = "approved"
	EndlessAisleScheduleStatusRejected  EndlessAisleScheduleStatus = "rejected"
	EndlessAisleScheduleStatusWithdrawn EndlessAisleScheduleStatus = "withdrawn"
)

// EndlessAisleSchedule is one endless aisle schedule, with what the planners need to act on it.
type EndlessAisleSchedule struct {
	Code       string
	Label      string
	Discount   float64
	Title      string
	BasketSize int
	Pinned     bool
	Country    string
	Margin     float64
	Phone      string
	ExpiresAt  int
	Status     EndlessAisleScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleSchedule) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (e *EndlessAisleSchedule) CanMoveTo(next EndlessAisleScheduleStatus) bool {
	switch e.Status {
	case EndlessAisleScheduleStatusProposed:
		return next == EndlessAisleScheduleStatusWithdrawn
	case EndlessAisleScheduleStatusApproved:
		switch next {
		case EndlessAisleScheduleStatusRejected, EndlessAisleScheduleStatusWithdrawn:
			return true
		}
		return false
	case EndlessAisleScheduleStatusRejected:
		switch next {
		case EndlessAisleScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleSchedule) MoveTo(next EndlessAisleScheduleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle schedule %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Label)
}

func (e *EndlessAisleSchedule) ProjectedVolume() float64 {
	return math.Round((float64(e.ExpiresAt)+float64(e.BasketSize))*100) / 100
}

func (e *EndlessAisleSchedule) Copy() *EndlessAisleSchedule {
	return &EndlessAisleSchedule{
		Code:       e.Code,
		Label:      e.Label,
		Discount:   e.Discount,
		Title:      e.Title,
		BasketSize: e.BasketSize,
		Pinned:     e.Pinned,
		Country:    e.Country,
		Margin:     e.Margin,
		Phone:      e.Phone,
		ExpiresAt:  e.ExpiresAt,
		Status:     e.Status,
	}
}

func (e *EndlessAisleSchedule) GroupKey() string {
	return text.Normalize(e.Country)
}

// NewEndlessAisleSchedule starts a endless aisle schedule in status proposed.
func NewEndlessAisleSchedule(code string, label string) *EndlessAisleSchedule {
	return &EndlessAisleSchedule{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		Title:      "",
		BasketSize: 0,
		Pinned:     false,
		Country:    "",
		Margin:     0.0,
		Phone:      "",
		ExpiresAt:  0,
		Status:     EndlessAisleScheduleStatusProposed,
	}
}

// EndlessAisleScheduleRule is a rule a endless aisle schedule must pass. Check returns its problems, or none.
type EndlessAisleScheduleRule interface {
	Check(item *EndlessAisleSchedule) []string
}

type EndlessAisleScheduleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleScheduleRule = (*EndlessAisleScheduleMarginRangeRule)(nil)

func (e *EndlessAisleScheduleMarginRangeRule) Check(item *EndlessAisleSchedule) []string {
	value := item.Margin
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleScheduleLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleScheduleRule = (*EndlessAisleScheduleLabelLengthRule)(nil)

func (e *EndlessAisleScheduleLabelLengthRule) Check(item *EndlessAisleSchedule) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleScheduleCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleScheduleRule = (*EndlessAisleScheduleCodePrefixRule)(nil)

func (e *EndlessAisleScheduleCodePrefixRule) Check(item *EndlessAisleSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleScheduleTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleScheduleRule = (*EndlessAisleScheduleTitleLengthRule)(nil)

func (e *EndlessAisleScheduleTitleLengthRule) Check(item *EndlessAisleSchedule) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleScheduleValidator runs every rule of a endless aisle schedule.
type EndlessAisleScheduleValidator struct {
	Rules []EndlessAisleScheduleRule
}

func (e *EndlessAisleScheduleValidator) Validate(item *EndlessAisleSchedule) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleScheduleValidator) RequireValid(item *EndlessAisleSchedule) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleScheduleValidator) ValidateAll(items []*EndlessAisleSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleScheduleValidator() *EndlessAisleScheduleValidator {
	return &EndlessAisleScheduleValidator{
		Rules: []EndlessAisleScheduleRule{
			&EndlessAisleScheduleMarginRangeRule{Min: 8.0, Max: 930.9},
			&EndlessAisleScheduleLabelLengthRule{MaxLength: 120},
			&EndlessAisleScheduleCodePrefixRule{Prefix: "ACM"},
			&EndlessAisleScheduleTitleLengthRule{MaxLength: 3600},
		},
	}
}

// EndlessAisleScheduleModifier is one step of the endless aisle schedule calculation.
type EndlessAisleScheduleModifier interface {
	Describe() string
	Adjust(item *EndlessAisleSchedule, value float64) float64
}

type FlaggedEndlessAisleScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleScheduleModifier = (*FlaggedEndlessAisleScheduleAdjuster)(nil)

func (f *FlaggedEndlessAisleScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleScheduleAdjuster) Adjust(item *EndlessAisleSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type EndlessAisleScheduleDiscountOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleScheduleModifier = (*EndlessAisleScheduleDiscountOffsetAdjuster)(nil)

func (e *EndlessAisleScheduleDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", e.Weight)
}

func (e *EndlessAisleScheduleDiscountOffsetAdjuster) Adjust(item *EndlessAisleSchedule, value float64) float64 {
	return value + item.Discount*e.Weight
}

type PercentEndlessAisleScheduleAdjuster struct {
	Percent float64
}

var _ EndlessAisleScheduleModifier = (*PercentEndlessAisleScheduleAdjuster)(nil)

func (p *PercentEndlessAisleScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleScheduleAdjuster) Adjust(item *EndlessAisleSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredEndlessAisleScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleScheduleModifier = (*TieredEndlessAisleScheduleAdjuster)(nil)

func (teasa *TieredEndlessAisleScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teasa.Bounds))
}

func (teasa *TieredEndlessAisleScheduleAdjuster) Adjust(item *EndlessAisleSchedule, value float64) float64 {
	for index := range len(teasa.Bounds) {
		if value <= teasa.Bounds[index] && index < len(teasa.Rates) {
			return value * teasa.Rates[index]
		}
	}
	return value
}

type CapEndlessAisleScheduleAdjuster struct {
	Cap float64
}

var _ EndlessAisleScheduleModifier = (*CapEndlessAisleScheduleAdjuster)(nil)

func (c *CapEndlessAisleScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleScheduleAdjuster) Adjust(item *EndlessAisleSchedule, value float64) float64 {
	return min(value, c.Cap)
}

// EndlessAisleScheduleEngine runs the endless aisle schedule steps in order and keeps a trace of each.
type EndlessAisleScheduleEngine struct {
	Steps   []EndlessAisleScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleScheduleEngine) Compute(item *EndlessAisleSchedule) float64 {
	current := item.ProjectedVolume()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleScheduleEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleScheduleEngine) EvaluateAll(items []*EndlessAisleSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAisleScheduleEngine(flagsValue *flags.Registry) *EndlessAisleScheduleEngine {
	return &EndlessAisleScheduleEngine{
		Steps: []EndlessAisleScheduleModifier{
			&FlaggedEndlessAisleScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-schedule-scheduled",
				Percent: 5.2,
			},
			&EndlessAisleScheduleDiscountOffsetAdjuster{Weight: 1.69},
			&PercentEndlessAisleScheduleAdjuster{Percent: -5.4},
			&TieredEndlessAisleScheduleAdjuster{
				Bounds: []float64{902.0, 3065.0, 5856.0},
				Rates:  []float64{0.91, 0.84, 1.14},
			},
			&CapEndlessAisleScheduleAdjuster{Cap: 38636.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 87165.7,
	}
}

// EndlessAisleScheduleView how screens and exports show a endless aisle schedule.
type EndlessAisleScheduleView struct {
	Code           string
	Label          string
	DiscountText   string
	Title          string
	BasketSizeText string
	PinnedText     string
	CountryText    string
	Margin         string
	PhoneText      string
	ExpiresAt      string
	StatusLabel    string
}

func ToEndlessAisleScheduleView(item *EndlessAisleSchedule) *EndlessAisleScheduleView {
	return &EndlessAisleScheduleView{
		Code:           item.Code,
		Label:          item.Label,
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Title:          item.Title,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		PinnedText:     fmt.Sprintf("%v", item.Pinned),
		CountryText:    item.Country,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		PhoneText:      item.Phone,
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleScheduleViews(items []*EndlessAisleSchedule) []*EndlessAisleScheduleView {
	views := []*EndlessAisleScheduleView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleScheduleView(item))
	}
	return views
}

func SumEndlessAisleScheduleView(view *EndlessAisleScheduleView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedDiscount + float64(parsedBasketSize) + parsedMargin, nil
}

// EndlessAisleScheduleBudgetFit counts how many amounts fit in a budget of 55845.0, in order.
func EndlessAisleScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55845.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeEndlessAisleScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
