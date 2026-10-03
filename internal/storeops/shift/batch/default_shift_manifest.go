package batch

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultShiftManifestStatus where a default shift manifest is in its life cycle.
type DefaultShiftManifestStatus string

const (
	DefaultShiftManifestStatusPlanned    DefaultShiftManifestStatus = "planned"
	DefaultShiftManifestStatusScheduled  DefaultShiftManifestStatus = "scheduled"
	DefaultShiftManifestStatusInProgress DefaultShiftManifestStatus = "in_progress"
	DefaultShiftManifestStatusCompleted  DefaultShiftManifestStatus = "completed"
	DefaultShiftManifestStatusCancelled  DefaultShiftManifestStatus = "cancelled"
)

// DefaultShiftManifest is a default shift manifest. Its code is unique within a tenant.
type DefaultShiftManifest struct {
	Code         string
	Label        string
	DiscountRate float64
	Amount       float64
	Revision     int
	Status       DefaultShiftManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultShiftManifest) IsTerminal() bool {
	switch d.Status {
	case DefaultShiftManifestStatusCancelled:
		return true
	}
	return false
}

func (d *DefaultShiftManifest) CanMoveTo(next DefaultShiftManifestStatus) bool {
	switch d.Status {
	case DefaultShiftManifestStatusPlanned:
		return next == DefaultShiftManifestStatusCompleted || next == DefaultShiftManifestStatusCancelled
	case DefaultShiftManifestStatusScheduled:
		return next == DefaultShiftManifestStatusCancelled
	case DefaultShiftManifestStatusInProgress:
		switch next {
		case DefaultShiftManifestStatusCompleted, DefaultShiftManifestStatusCancelled:
			return true
		}
		return false
	case DefaultShiftManifestStatusCompleted:
		switch next {
		case DefaultShiftManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultShiftManifest) MoveTo(next DefaultShiftManifestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default shift manifest %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DefaultShiftManifest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DefaultShiftManifest) EffectiveValue() float64 {
	return math.Round((d.DiscountRate-d.Amount)*100) / 100
}

func (d *DefaultShiftManifest) Copy() *DefaultShiftManifest {
	return &DefaultShiftManifest{
		Code:         d.Code,
		Label:        d.Label,
		DiscountRate: d.DiscountRate,
		Amount:       d.Amount,
		Revision:     d.Revision,
		Status:       d.Status,
	}
}

func (d *DefaultShiftManifest) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultShiftManifest starts a default shift manifest in status planned.
func NewDefaultShiftManifest(code string, label string) *DefaultShiftManifest {
	return &DefaultShiftManifest{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Amount:       0.0,
		Revision:     0,
		Status:       DefaultShiftManifestStatusPlanned,
	}
}

// DefaultShiftManifestRule is a rule a default shift manifest must pass. Check returns its problems, or none.
type DefaultShiftManifestRule interface {
	Check(item *DefaultShiftManifest) []string
}

type DefaultShiftManifestLabelLengthRule struct {
	MaxLength int
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestLabelLengthRule)(nil)

func (d *DefaultShiftManifestLabelLengthRule) Check(item *DefaultShiftManifest) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultShiftManifestRequiredLabelRule struct {
	Message string
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestRequiredLabelRule)(nil)

func (d *DefaultShiftManifestRequiredLabelRule) Check(item *DefaultShiftManifest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultShiftManifestAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestAmountRangeRule)(nil)

func (d *DefaultShiftManifestAmountRangeRule) Check(item *DefaultShiftManifest) []string {
	value := item.Amount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultShiftManifestCodeLengthRule struct {
	MaxLength int
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestCodeLengthRule)(nil)

func (d *DefaultShiftManifestCodeLengthRule) Check(item *DefaultShiftManifest) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultShiftManifestRevisionRangeRule struct {
	Min int
	Max int
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestRevisionRangeRule)(nil)

func (d *DefaultShiftManifestRevisionRangeRule) Check(item *DefaultShiftManifest) []string {
	value := item.Revision
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultShiftManifestDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultShiftManifestRule = (*DefaultShiftManifestDiscountRateRangeRule)(nil)

func (d *DefaultShiftManifestDiscountRateRangeRule) Check(item *DefaultShiftManifest) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultShiftManifestValidator runs every rule of a default shift manifest.
type DefaultShiftManifestValidator struct {
	Rules []DefaultShiftManifestRule
}

func (d *DefaultShiftManifestValidator) Validate(item *DefaultShiftManifest) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultShiftManifestValidator) RequireValid(item *DefaultShiftManifest) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultShiftManifestValidator) ValidateAll(items []*DefaultShiftManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultShiftManifestValidator() *DefaultShiftManifestValidator {
	return &DefaultShiftManifestValidator{
		Rules: []DefaultShiftManifestRule{
			&DefaultShiftManifestLabelLengthRule{MaxLength: 64},
			&DefaultShiftManifestRequiredLabelRule{Message: "default shift manifest needs an entry"},
			&DefaultShiftManifestAmountRangeRule{Min: 3.5, Max: 253.4},
			&DefaultShiftManifestCodeLengthRule{MaxLength: 16},
			&DefaultShiftManifestRevisionRangeRule{Min: 32, Max: 120},
			&DefaultShiftManifestDiscountRateRangeRule{Min: 9.2, Max: 287.7},
		},
	}
}

// DefaultShiftManifestModifier is one step of the default shift manifest calculation.
type DefaultShiftManifestModifier interface {
	Describe() string
	Adjust(item *DefaultShiftManifest, value float64) float64
}

type PercentDefaultShiftManifestAdjuster struct {
	Percent float64
}

var _ DefaultShiftManifestModifier = (*PercentDefaultShiftManifestAdjuster)(nil)

func (p *PercentDefaultShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultShiftManifestAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelDefaultShiftManifestAdjuster struct {
	Factors map[string]float64
}

var _ DefaultShiftManifestModifier = (*LabelDefaultShiftManifestAdjuster)(nil)

func (l *LabelDefaultShiftManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultShiftManifestAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDefaultShiftManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultShiftManifestModifier = (*FlaggedDefaultShiftManifestAdjuster)(nil)

func (f *FlaggedDefaultShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultShiftManifestAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDefaultShiftManifestAdjuster struct {
	Cap float64
}

var _ DefaultShiftManifestModifier = (*CapDefaultShiftManifestAdjuster)(nil)

func (c *CapDefaultShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultShiftManifestAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultShiftManifestAdjuster struct {
	Step float64
}

var _ DefaultShiftManifestModifier = (*RoundingDefaultShiftManifestAdjuster)(nil)

func (r *RoundingDefaultShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultShiftManifestAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DefaultShiftManifestDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ DefaultShiftManifestModifier = (*DefaultShiftManifestDiscountRateOffsetAdjuster)(nil)

func (d *DefaultShiftManifestDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", d.Weight)
}

func (d *DefaultShiftManifestDiscountRateOffsetAdjuster) Adjust(item *DefaultShiftManifest, value float64) float64 {
	return value + item.DiscountRate*d.Weight
}

// DefaultShiftManifestEngine runs the default shift manifest steps in order and keeps a trace of each.
type DefaultShiftManifestEngine struct {
	Steps   []DefaultShiftManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultShiftManifestEngine) Price(item *DefaultShiftManifest) float64 {
	current := item.EffectiveValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultShiftManifestEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultShiftManifestEngine) EvaluateAll(items []*DefaultShiftManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultShiftManifestEngine(flagsValue *flags.Registry) *DefaultShiftManifestEngine {
	return &DefaultShiftManifestEngine{
		Steps: []DefaultShiftManifestModifier{
			&PercentDefaultShiftManifestAdjuster{Percent: 13.9},
			&LabelDefaultShiftManifestAdjuster{
				Factors: map[string]float64{"east": 0.84, "south": 1.02, "retail": 1.39},
			},
			&FlaggedDefaultShiftManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "default-shift-manifest-capped",
				Percent: 5.7,
			},
			&CapDefaultShiftManifestAdjuster{Cap: 11892.0},
			&RoundingDefaultShiftManifestAdjuster{Step: 1.0},
			&DefaultShiftManifestDiscountRateOffsetAdjuster{Weight: 0.15},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 21710.5,
	}
}

func DefaultShiftManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// DefaultShiftManifestBudgetFit counts how many amounts fit in a budget of 92959.0, in order.
func DefaultShiftManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92959.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
