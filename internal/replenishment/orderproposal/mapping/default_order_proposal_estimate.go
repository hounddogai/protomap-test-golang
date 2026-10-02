package mapping

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultOrderProposalEstimateStatus where a default order proposal estimate is in its life cycle.
type DefaultOrderProposalEstimateStatus string

const (
	DefaultOrderProposalEstimateStatusProposed  DefaultOrderProposalEstimateStatus = "proposed"
	DefaultOrderProposalEstimateStatusApproved  DefaultOrderProposalEstimateStatus = "approved"
	DefaultOrderProposalEstimateStatusRejected  DefaultOrderProposalEstimateStatus = "rejected"
	DefaultOrderProposalEstimateStatusWithdrawn DefaultOrderProposalEstimateStatus = "withdrawn"
)

// DefaultOrderProposalEstimate is one default order proposal estimate, with what the planners need to act on
// it.
type DefaultOrderProposalEstimate struct {
	Code       string
	Title      string
	Attributes map[string]string
	Checksum   string
	SKU        string
	Threshold  float64
	Region     string
	Status     DefaultOrderProposalEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultOrderProposalEstimate) IsTerminal() bool {
	switch d.Status {
	case DefaultOrderProposalEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultOrderProposalEstimate) CanMoveTo(next DefaultOrderProposalEstimateStatus) bool {
	switch d.Status {
	case DefaultOrderProposalEstimateStatusProposed:
		return next == DefaultOrderProposalEstimateStatusWithdrawn
	case DefaultOrderProposalEstimateStatusApproved:
		switch next {
		case DefaultOrderProposalEstimateStatusRejected, DefaultOrderProposalEstimateStatusWithdrawn:
			return true
		}
		return false
	case DefaultOrderProposalEstimateStatusRejected:
		return next == DefaultOrderProposalEstimateStatusWithdrawn
	}
	return false
}

func (d *DefaultOrderProposalEstimate) MoveTo(next DefaultOrderProposalEstimateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default order proposal estimate %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultOrderProposalEstimate) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultOrderProposalEstimate) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DefaultOrderProposalEstimate) MeasuredValue() float64 {
	return d.Threshold
}

func (d *DefaultOrderProposalEstimate) Copy() *DefaultOrderProposalEstimate {
	return &DefaultOrderProposalEstimate{
		Code:       d.Code,
		Title:      d.Title,
		Attributes: d.Attributes,
		Checksum:   d.Checksum,
		SKU:        d.SKU,
		Threshold:  d.Threshold,
		Region:     d.Region,
		Status:     d.Status,
	}
}

func (d *DefaultOrderProposalEstimate) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultOrderProposalEstimate starts a default order proposal estimate in status proposed.
func NewDefaultOrderProposalEstimate(code string, title string) *DefaultOrderProposalEstimate {
	return &DefaultOrderProposalEstimate{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		Checksum:   "",
		SKU:        "",
		Threshold:  0.0,
		Region:     "",
		Status:     DefaultOrderProposalEstimateStatusProposed,
	}
}

// DefaultOrderProposalEstimateRule is a rule a default order proposal estimate must pass. Check returns its
// problems, or none.
type DefaultOrderProposalEstimateRule interface {
	Check(item *DefaultOrderProposalEstimate) []string
}

type DefaultOrderProposalEstimateRequiredSKURule struct {
	Message string
}

var _ DefaultOrderProposalEstimateRule = (*DefaultOrderProposalEstimateRequiredSKURule)(nil)

func (d *DefaultOrderProposalEstimateRequiredSKURule) Check(item *DefaultOrderProposalEstimate) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultOrderProposalEstimateCodePrefixRule struct {
	Prefix string
}

var _ DefaultOrderProposalEstimateRule = (*DefaultOrderProposalEstimateCodePrefixRule)(nil)

func (d *DefaultOrderProposalEstimateCodePrefixRule) Check(item *DefaultOrderProposalEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultOrderProposalEstimateTitleLengthRule struct {
	MaxLength int
}

var _ DefaultOrderProposalEstimateRule = (*DefaultOrderProposalEstimateTitleLengthRule)(nil)

func (d *DefaultOrderProposalEstimateTitleLengthRule) Check(item *DefaultOrderProposalEstimate) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultOrderProposalEstimateValidator runs every rule of a default order proposal estimate.
type DefaultOrderProposalEstimateValidator struct {
	Rules []DefaultOrderProposalEstimateRule
}

func (d *DefaultOrderProposalEstimateValidator) Validate(item *DefaultOrderProposalEstimate) []string {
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

func (d *DefaultOrderProposalEstimateValidator) RequireValid(item *DefaultOrderProposalEstimate) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultOrderProposalEstimateValidator) ValidateAll(items []*DefaultOrderProposalEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultOrderProposalEstimateValidator() *DefaultOrderProposalEstimateValidator {
	return &DefaultOrderProposalEstimateValidator{
		Rules: []DefaultOrderProposalEstimateRule{
			&DefaultOrderProposalEstimateRequiredSKURule{
				Message: "default order proposal estimate needs an entry",
			},
			&DefaultOrderProposalEstimateCodePrefixRule{Prefix: "OPS"},
			&DefaultOrderProposalEstimateTitleLengthRule{MaxLength: 64},
		},
	}
}

// DefaultOrderProposalEstimateModifier is one step of the default order proposal estimate calculation.
type DefaultOrderProposalEstimateModifier interface {
	Describe() string
	Adjust(item *DefaultOrderProposalEstimate, value float64) float64
}

type TieredDefaultOrderProposalEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultOrderProposalEstimateModifier = (*TieredDefaultOrderProposalEstimateAdjuster)(nil)

func (tdopea *TieredDefaultOrderProposalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdopea.Bounds))
}

func (tdopea *TieredDefaultOrderProposalEstimateAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	for index := range len(tdopea.Bounds) {
		if value <= tdopea.Bounds[index] && index < len(tdopea.Rates) {
			return value * tdopea.Rates[index]
		}
	}
	return value
}

type CapDefaultOrderProposalEstimateAdjuster struct {
	Cap float64
}

var _ DefaultOrderProposalEstimateModifier = (*CapDefaultOrderProposalEstimateAdjuster)(nil)

func (c *CapDefaultOrderProposalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultOrderProposalEstimateAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDefaultOrderProposalEstimateAdjuster struct {
	Percent float64
}

var _ DefaultOrderProposalEstimateModifier = (*PercentDefaultOrderProposalEstimateAdjuster)(nil)

func (p *PercentDefaultOrderProposalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultOrderProposalEstimateAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDefaultOrderProposalEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultOrderProposalEstimateModifier = (*FlaggedDefaultOrderProposalEstimateAdjuster)(nil)

func (f *FlaggedDefaultOrderProposalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultOrderProposalEstimateAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDefaultOrderProposalEstimateAdjuster struct {
	Step float64
}

var _ DefaultOrderProposalEstimateModifier = (*RoundingDefaultOrderProposalEstimateAdjuster)(nil)

func (r *RoundingDefaultOrderProposalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultOrderProposalEstimateAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DefaultOrderProposalEstimateThresholdOffsetAdjuster struct {
	Weight float64
}

var _ DefaultOrderProposalEstimateModifier = (*DefaultOrderProposalEstimateThresholdOffsetAdjuster)(nil)

func (d *DefaultOrderProposalEstimateThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", d.Weight)
}

func (d *DefaultOrderProposalEstimateThresholdOffsetAdjuster) Adjust(item *DefaultOrderProposalEstimate, value float64) float64 {
	return value + item.Threshold*d.Weight
}

// DefaultOrderProposalEstimateEngine runs the default order proposal estimate steps in order and keeps a
// trace of each.
type DefaultOrderProposalEstimateEngine struct {
	Steps   []DefaultOrderProposalEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultOrderProposalEstimateEngine) Price(item *DefaultOrderProposalEstimate) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultOrderProposalEstimateEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultOrderProposalEstimateEngine) EvaluateAll(items []*DefaultOrderProposalEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultOrderProposalEstimateEngine(flagsValue *flags.Registry) *DefaultOrderProposalEstimateEngine {
	return &DefaultOrderProposalEstimateEngine{
		Steps: []DefaultOrderProposalEstimateModifier{
			&TieredDefaultOrderProposalEstimateAdjuster{
				Bounds: []float64{4980.0, 6685.0, 8010.0},
				Rates:  []float64{1.08, 0.93, 0.99},
			},
			&CapDefaultOrderProposalEstimateAdjuster{Cap: 27838.0},
			&PercentDefaultOrderProposalEstimateAdjuster{Percent: 12.4},
			&FlaggedDefaultOrderProposalEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "default-order-proposal-estimate-regional",
				Percent: 7.4,
			},
			&RoundingDefaultOrderProposalEstimateAdjuster{Step: 0.05},
			&DefaultOrderProposalEstimateThresholdOffsetAdjuster{Weight: 0.48},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 96743.6,
	}
}

// DefaultOrderProposalEstimateView how screens and exports show a default order proposal estimate.
type DefaultOrderProposalEstimateView struct {
	Code        string
	TitleText   string
	Checksum    string
	SKUText     string
	Threshold   string
	RegionText  string
	StatusLabel string
}

func ToDefaultOrderProposalEstimateView(item *DefaultOrderProposalEstimate) *DefaultOrderProposalEstimateView {
	return &DefaultOrderProposalEstimateView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 80),
		Checksum:    item.Checksum,
		SKUText:     item.SKU,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		RegionText:  item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultOrderProposalEstimateViews(items []*DefaultOrderProposalEstimate) []*DefaultOrderProposalEstimateView {
	views := []*DefaultOrderProposalEstimateView{}
	for _, item := range items {
		views = append(views, ToDefaultOrderProposalEstimateView(item))
	}
	return views
}

func SumDefaultOrderProposalEstimateView(view *DefaultOrderProposalEstimateView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedThreshold, nil
}

func DefaultOrderProposalEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeDefaultOrderProposalEstimate runs the default retry policy against a probe that succeeds late.
func ProbeDefaultOrderProposalEstimate() int {
	policy := retry.DefaultPolicy("default-order-proposal-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
