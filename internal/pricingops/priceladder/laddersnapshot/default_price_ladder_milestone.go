package laddersnapshot

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPriceLadderMilestoneStatus where a default price ladder milestone is in its life cycle.
type DefaultPriceLadderMilestoneStatus string

const (
	DefaultPriceLadderMilestoneStatusDraft     DefaultPriceLadderMilestoneStatus = "draft"
	DefaultPriceLadderMilestoneStatusPending   DefaultPriceLadderMilestoneStatus = "pending"
	DefaultPriceLadderMilestoneStatusActive    DefaultPriceLadderMilestoneStatus = "active"
	DefaultPriceLadderMilestoneStatusSuspended DefaultPriceLadderMilestoneStatus = "suspended"
	DefaultPriceLadderMilestoneStatusClosed    DefaultPriceLadderMilestoneStatus = "closed"
)

// DefaultPriceLadderMilestone is a default price ladder milestone. Its code is unique within a tenant.
type DefaultPriceLadderMilestone struct {
	Code         string
	Title        string
	Attempts     int
	Amount       float64
	Checksum     string
	FloorValue   float64
	ReorderPoint int
	GraceDays    int
	Reviewer     string
	Rate         float64
	Status       DefaultPriceLadderMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPriceLadderMilestone) IsTerminal() bool {
	switch d.Status {
	case DefaultPriceLadderMilestoneStatusClosed:
		return true
	}
	return false
}

func (d *DefaultPriceLadderMilestone) CanMoveTo(next DefaultPriceLadderMilestoneStatus) bool {
	switch d.Status {
	case DefaultPriceLadderMilestoneStatusDraft:
		return next == DefaultPriceLadderMilestoneStatusSuspended
	case DefaultPriceLadderMilestoneStatusPending:
		return next == DefaultPriceLadderMilestoneStatusSuspended || next == DefaultPriceLadderMilestoneStatusClosed
	case DefaultPriceLadderMilestoneStatusActive:
		switch next {
		case DefaultPriceLadderMilestoneStatusSuspended:
			return true
		}
		return false
	case DefaultPriceLadderMilestoneStatusSuspended:
		return next == DefaultPriceLadderMilestoneStatusClosed
	}
	return false
}

func (d *DefaultPriceLadderMilestone) MoveTo(next DefaultPriceLadderMilestoneStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default price ladder milestone %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultPriceLadderMilestone) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DefaultPriceLadderMilestone) AdjustedValue() float64 {
	return math.Round((d.FloorValue+d.Rate)*100) / 100
}

func (d *DefaultPriceLadderMilestone) Copy() *DefaultPriceLadderMilestone {
	return &DefaultPriceLadderMilestone{
		Code:         d.Code,
		Title:        d.Title,
		Attempts:     d.Attempts,
		Amount:       d.Amount,
		Checksum:     d.Checksum,
		FloorValue:   d.FloorValue,
		ReorderPoint: d.ReorderPoint,
		GraceDays:    d.GraceDays,
		Reviewer:     d.Reviewer,
		Rate:         d.Rate,
		Status:       d.Status,
	}
}

func (d *DefaultPriceLadderMilestone) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultPriceLadderMilestone starts a default price ladder milestone in status draft.
func NewDefaultPriceLadderMilestone(code string, title string) *DefaultPriceLadderMilestone {
	return &DefaultPriceLadderMilestone{
		Code:         code,
		Title:        title,
		Attempts:     0,
		Amount:       0.0,
		Checksum:     "",
		FloorValue:   0.0,
		ReorderPoint: 0,
		GraceDays:    0,
		Reviewer:     "",
		Rate:         0.0,
		Status:       DefaultPriceLadderMilestoneStatusDraft,
	}
}

// DefaultPriceLadderMilestoneRule is a rule a default price ladder milestone must pass. Check returns its
// problems, or none.
type DefaultPriceLadderMilestoneRule interface {
	Check(item *DefaultPriceLadderMilestone) []string
}

type DefaultPriceLadderMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneTitleLengthRule)(nil)

func (d *DefaultPriceLadderMilestoneTitleLengthRule) Check(item *DefaultPriceLadderMilestone) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPriceLadderMilestoneRequiredChecksumRule struct {
	Message string
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneRequiredChecksumRule)(nil)

func (d *DefaultPriceLadderMilestoneRequiredChecksumRule) Check(item *DefaultPriceLadderMilestone) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPriceLadderMilestoneRequiredCodeRule struct {
	Message string
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneRequiredCodeRule)(nil)

func (d *DefaultPriceLadderMilestoneRequiredCodeRule) Check(item *DefaultPriceLadderMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPriceLadderMilestoneReorderPointRangeRule struct {
	Min int
	Max int
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneReorderPointRangeRule)(nil)

func (d *DefaultPriceLadderMilestoneReorderPointRangeRule) Check(item *DefaultPriceLadderMilestone) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultPriceLadderMilestoneRequiredReviewerRule struct {
	Message string
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneRequiredReviewerRule)(nil)

func (d *DefaultPriceLadderMilestoneRequiredReviewerRule) Check(item *DefaultPriceLadderMilestone) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPriceLadderMilestoneCodePrefixRule struct {
	Prefix string
}

var _ DefaultPriceLadderMilestoneRule = (*DefaultPriceLadderMilestoneCodePrefixRule)(nil)

func (d *DefaultPriceLadderMilestoneCodePrefixRule) Check(item *DefaultPriceLadderMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultPriceLadderMilestoneValidator runs every rule of a default price ladder milestone.
type DefaultPriceLadderMilestoneValidator struct {
	Rules []DefaultPriceLadderMilestoneRule
}

func (d *DefaultPriceLadderMilestoneValidator) Validate(item *DefaultPriceLadderMilestone) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPriceLadderMilestoneValidator) RequireValid(item *DefaultPriceLadderMilestone) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPriceLadderMilestoneValidator) ValidateAll(items []*DefaultPriceLadderMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPriceLadderMilestoneValidator() *DefaultPriceLadderMilestoneValidator {
	return &DefaultPriceLadderMilestoneValidator{
		Rules: []DefaultPriceLadderMilestoneRule{
			&DefaultPriceLadderMilestoneTitleLengthRule{MaxLength: 16},
			&DefaultPriceLadderMilestoneRequiredChecksumRule{
				Message: "default price ladder milestone needs a value",
			},
			&DefaultPriceLadderMilestoneRequiredCodeRule{
				Message: "default price ladder milestone needs this field",
			},
			&DefaultPriceLadderMilestoneReorderPointRangeRule{Min: 16, Max: 3600},
			&DefaultPriceLadderMilestoneRequiredReviewerRule{
				Message: "default price ladder milestone needs a value",
			},
			&DefaultPriceLadderMilestoneCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// DefaultPriceLadderMilestoneStep is one step of the default price ladder milestone calculation.
type DefaultPriceLadderMilestoneStep interface {
	Describe() string
	Adjust(item *DefaultPriceLadderMilestone, value float64) float64
}

type CapDefaultPriceLadderMilestoneAdjuster struct {
	Cap float64
}

var _ DefaultPriceLadderMilestoneStep = (*CapDefaultPriceLadderMilestoneAdjuster)(nil)

func (c *CapDefaultPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPriceLadderMilestoneAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type DefaultPriceLadderMilestoneRateOffsetAdjuster struct {
	Weight float64
}

var _ DefaultPriceLadderMilestoneStep = (*DefaultPriceLadderMilestoneRateOffsetAdjuster)(nil)

func (d *DefaultPriceLadderMilestoneRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", d.Weight)
}

func (d *DefaultPriceLadderMilestoneRateOffsetAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	return value + item.Rate*d.Weight
}

type TitleDefaultPriceLadderMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ DefaultPriceLadderMilestoneStep = (*TitleDefaultPriceLadderMilestoneAdjuster)(nil)

func (tdplma *TitleDefaultPriceLadderMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tdplma *TitleDefaultPriceLadderMilestoneAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	factor, ok := tdplma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDefaultPriceLadderMilestoneAdjuster struct {
	Step float64
}

var _ DefaultPriceLadderMilestoneStep = (*RoundingDefaultPriceLadderMilestoneAdjuster)(nil)

func (r *RoundingDefaultPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPriceLadderMilestoneAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDefaultPriceLadderMilestoneAdjuster struct {
	Percent float64
}

var _ DefaultPriceLadderMilestoneStep = (*PercentDefaultPriceLadderMilestoneAdjuster)(nil)

func (p *PercentDefaultPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultPriceLadderMilestoneAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDefaultPriceLadderMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPriceLadderMilestoneStep = (*FlaggedDefaultPriceLadderMilestoneAdjuster)(nil)

func (f *FlaggedDefaultPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPriceLadderMilestoneAdjuster) Adjust(item *DefaultPriceLadderMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DefaultPriceLadderMilestoneEngine runs the default price ladder milestone steps in order and keeps a trace
// of each.
type DefaultPriceLadderMilestoneEngine struct {
	Steps   []DefaultPriceLadderMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPriceLadderMilestoneEngine) Evaluate(item *DefaultPriceLadderMilestone) float64 {
	current := item.AdjustedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultPriceLadderMilestoneEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPriceLadderMilestoneEngine) EvaluateAll(items []*DefaultPriceLadderMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultPriceLadderMilestoneEngine(flagsValue *flags.Registry) *DefaultPriceLadderMilestoneEngine {
	return &DefaultPriceLadderMilestoneEngine{
		Steps: []DefaultPriceLadderMilestoneStep{
			&CapDefaultPriceLadderMilestoneAdjuster{Cap: 34905.0},
			&DefaultPriceLadderMilestoneRateOffsetAdjuster{Weight: 0.59},
			&TitleDefaultPriceLadderMilestoneAdjuster{Factors: map[string]float64{"online": 0.72}},
			&RoundingDefaultPriceLadderMilestoneAdjuster{Step: 0.5},
			&PercentDefaultPriceLadderMilestoneAdjuster{Percent: -24.2},
			&FlaggedDefaultPriceLadderMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "default-price-ladder-milestone-legacy",
				Percent: 3.8,
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 84542.6,
	}
}

// DefaultPriceLadderMilestoneView how screens and exports show a default price ladder milestone.
type DefaultPriceLadderMilestoneView struct {
	Code           string
	TitleText      string
	Attempts       string
	Amount         string
	ChecksumText   string
	FloorValueText string
	ReorderPoint   string
	GraceDaysText  string
	Reviewer       string
	RateText       string
	StatusLabel    string
}

func ToDefaultPriceLadderMilestoneView(item *DefaultPriceLadderMilestone) *DefaultPriceLadderMilestoneView {
	return &DefaultPriceLadderMilestoneView{
		Code:           text.Truncate(item.Code, 80),
		TitleText:      text.Truncate(item.Title, 120),
		Attempts:       strconv.Itoa(item.Attempts),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ChecksumText:   item.Checksum,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		Reviewer:       item.Reviewer,
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPriceLadderMilestoneViews(items []*DefaultPriceLadderMilestone) []*DefaultPriceLadderMilestoneView {
	views := []*DefaultPriceLadderMilestoneView{}
	for _, item := range items {
		views = append(views, ToDefaultPriceLadderMilestoneView(item))
	}
	return views
}

func SumDefaultPriceLadderMilestoneView(view *DefaultPriceLadderMilestoneView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedAttempts) + parsedAmount + parsedFloorValue, nil
}

// ProbeDefaultPriceLadderMilestone runs the default retry policy against a probe that succeeds late.
func ProbeDefaultPriceLadderMilestone() int {
	policy := retry.DefaultPolicy("default-price-ladder-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDefaultPriceLadderMilestoneCode puts a default price ladder milestone code in its canonical DPLM-
// form.
func NormalizeDefaultPriceLadderMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DPLM-") {
		return clean
	}
	return fmt.Sprintf("DPLM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultPriceLadderMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
