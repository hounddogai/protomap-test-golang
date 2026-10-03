package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceAgreementStatus where a clearance agreement is in its life cycle.
type ClearanceAgreementStatus string

const (
	ClearanceAgreementStatusPlanned    ClearanceAgreementStatus = "planned"
	ClearanceAgreementStatusScheduled  ClearanceAgreementStatus = "scheduled"
	ClearanceAgreementStatusInProgress ClearanceAgreementStatus = "in_progress"
	ClearanceAgreementStatusCompleted  ClearanceAgreementStatus = "completed"
	ClearanceAgreementStatusCancelled  ClearanceAgreementStatus = "cancelled"
)

// ClearanceAgreement is a clearance agreement as the clearance team keeps it.
type ClearanceAgreement struct {
	Code    string
	Title   string
	TaxCode string
	Channel string
	EndsAt  int
	Label   string
	Status  ClearanceAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceAgreement) IsTerminal() bool {
	switch c.Status {
	case ClearanceAgreementStatusCancelled:
		return true
	}
	return false
}

func (c *ClearanceAgreement) CanMoveTo(next ClearanceAgreementStatus) bool {
	switch c.Status {
	case ClearanceAgreementStatusPlanned:
		switch next {
		case ClearanceAgreementStatusCancelled:
			return true
		}
		return false
	case ClearanceAgreementStatusScheduled:
		switch next {
		case ClearanceAgreementStatusCompleted, ClearanceAgreementStatusCancelled:
			return true
		}
		return false
	case ClearanceAgreementStatusInProgress:
		switch next {
		case ClearanceAgreementStatusCancelled:
			return true
		}
		return false
	case ClearanceAgreementStatusCompleted:
		return next == ClearanceAgreementStatusCancelled
	}
	return false
}

func (c *ClearanceAgreement) MoveTo(next ClearanceAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *ClearanceAgreement) MeasuredValue() float64 {
	return float64(c.EndsAt)
}

func (c *ClearanceAgreement) Copy() *ClearanceAgreement {
	return &ClearanceAgreement{
		Code:    c.Code,
		Title:   c.Title,
		TaxCode: c.TaxCode,
		Channel: c.Channel,
		EndsAt:  c.EndsAt,
		Label:   c.Label,
		Status:  c.Status,
	}
}

func (c *ClearanceAgreement) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceAgreement starts a clearance agreement in status planned.
func NewClearanceAgreement(code string, title string) *ClearanceAgreement {
	return &ClearanceAgreement{
		Code:    code,
		Title:   title,
		TaxCode: "",
		Channel: "",
		EndsAt:  0,
		Label:   "",
		Status:  ClearanceAgreementStatusPlanned,
	}
}

// ClearanceAgreementRule is a rule a clearance agreement must pass. Check returns its problems, or none.
type ClearanceAgreementRule interface {
	Check(item *ClearanceAgreement) []string
}

type ClearanceAgreementRequiredCodeRule struct {
	Message string
}

var _ ClearanceAgreementRule = (*ClearanceAgreementRequiredCodeRule)(nil)

func (c *ClearanceAgreementRequiredCodeRule) Check(item *ClearanceAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAgreementTaxCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceAgreementRule = (*ClearanceAgreementTaxCodeLengthRule)(nil)

func (c *ClearanceAgreementTaxCodeLengthRule) Check(item *ClearanceAgreement) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceAgreementCodePrefixRule struct {
	Prefix string
}

var _ ClearanceAgreementRule = (*ClearanceAgreementCodePrefixRule)(nil)

func (c *ClearanceAgreementCodePrefixRule) Check(item *ClearanceAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearanceAgreementEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ClearanceAgreementRule = (*ClearanceAgreementEndsAtRangeRule)(nil)

func (c *ClearanceAgreementEndsAtRangeRule) Check(item *ClearanceAgreement) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

// ClearanceAgreementValidator runs every rule of a clearance agreement.
type ClearanceAgreementValidator struct {
	Rules []ClearanceAgreementRule
}

func (c *ClearanceAgreementValidator) Validate(item *ClearanceAgreement) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearanceAgreementValidator) RequireValid(item *ClearanceAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceAgreementValidator) ValidateAll(items []*ClearanceAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceAgreementValidator() *ClearanceAgreementValidator {
	return &ClearanceAgreementValidator{
		Rules: []ClearanceAgreementRule{
			&ClearanceAgreementRequiredCodeRule{Message: "clearance agreement needs an entry"},
			&ClearanceAgreementTaxCodeLengthRule{MaxLength: 1000},
			&ClearanceAgreementCodePrefixRule{Prefix: "ACM"},
			&ClearanceAgreementEndsAtRangeRule{Min: 16, Max: 16},
		},
	}
}

// ClearanceAgreementFactor is one step of the clearance agreement calculation.
type ClearanceAgreementFactor interface {
	Describe() string
	Adjust(item *ClearanceAgreement, value float64) float64
}

type PercentClearanceAgreementAdjuster struct {
	Percent float64
}

var _ ClearanceAgreementFactor = (*PercentClearanceAgreementAdjuster)(nil)

func (p *PercentClearanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceAgreementAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredClearanceAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceAgreementFactor = (*TieredClearanceAgreementAdjuster)(nil)

func (tcaa *TieredClearanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredClearanceAgreementAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type ClearanceAgreementEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceAgreementFactor = (*ClearanceAgreementEndsAtOffsetAdjuster)(nil)

func (c *ClearanceAgreementEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", c.Weight)
}

func (c *ClearanceAgreementEndsAtOffsetAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	return value + float64(item.EndsAt)*c.Weight
}

type CapClearanceAgreementAdjuster struct {
	Cap float64
}

var _ ClearanceAgreementFactor = (*CapClearanceAgreementAdjuster)(nil)

func (c *CapClearanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceAgreementAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClearanceAgreementAdjuster struct {
	Step float64
}

var _ ClearanceAgreementFactor = (*RoundingClearanceAgreementAdjuster)(nil)

func (r *RoundingClearanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceAgreementAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClearanceAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceAgreementFactor = (*FlaggedClearanceAgreementAdjuster)(nil)

func (f *FlaggedClearanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceAgreementAdjuster) Adjust(item *ClearanceAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ClearanceAgreementEngine runs the clearance agreement steps in order and keeps a trace of each.
type ClearanceAgreementEngine struct {
	Steps   []ClearanceAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceAgreementEngine) Price(item *ClearanceAgreement) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceAgreementEngine) EvaluateAll(items []*ClearanceAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceAgreementEngine(flagsValue *flags.Registry) *ClearanceAgreementEngine {
	return &ClearanceAgreementEngine{
		Steps: []ClearanceAgreementFactor{
			&PercentClearanceAgreementAdjuster{Percent: -6.6},
			&TieredClearanceAgreementAdjuster{Bounds: []float64{4481.0, 6054.0}, Rates: []float64{1.01, 0.84}},
			&ClearanceAgreementEndsAtOffsetAdjuster{Weight: 1.58},
			&CapClearanceAgreementAdjuster{Cap: 21648.0},
			&RoundingClearanceAgreementAdjuster{Step: 0.5},
			&FlaggedClearanceAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-agreement-batched",
				Percent: -3.0,
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 81327.1,
	}
}

// ClearanceAgreementView how screens and exports show a clearance agreement.
type ClearanceAgreementView struct {
	CodeText    string
	Title       string
	TaxCode     string
	Channel     string
	EndsAt      string
	Label       string
	StatusLabel string
}

func ToClearanceAgreementView(item *ClearanceAgreement) *ClearanceAgreementView {
	return &ClearanceAgreementView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 64),
		TaxCode:     item.TaxCode,
		Channel:     item.Channel,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Label:       item.Label,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceAgreementViews(items []*ClearanceAgreement) []*ClearanceAgreementView {
	views := []*ClearanceAgreementView{}
	for _, item := range items {
		views = append(views, ToClearanceAgreementView(item))
	}
	return views
}

func SumClearanceAgreementView(view *ClearanceAgreementView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

func MergeClearanceAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClearanceAgreement names the band a clearance agreement score falls in.
func ClassifyClearanceAgreement(score float64) string {
	if score < 42.0 {
		return "medium"
	}
	if score < 96.3 {
		return "high"
	}
	return "critical"
}

func ClearanceAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeClearanceAgreement runs the default retry policy against a probe that succeeds late.
func ProbeClearanceAgreement() int {
	policy := retry.DefaultPolicy("clearance-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
