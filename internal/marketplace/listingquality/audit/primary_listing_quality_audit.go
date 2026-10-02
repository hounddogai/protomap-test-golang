package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryListingQualityAuditStatus where a primary listing quality audit is in its life cycle.
type PrimaryListingQualityAuditStatus string

const (
	PrimaryListingQualityAuditStatusProposed  PrimaryListingQualityAuditStatus = "proposed"
	PrimaryListingQualityAuditStatusApproved  PrimaryListingQualityAuditStatus = "approved"
	PrimaryListingQualityAuditStatusRejected  PrimaryListingQualityAuditStatus = "rejected"
	PrimaryListingQualityAuditStatusWithdrawn PrimaryListingQualityAuditStatus = "withdrawn"
)

// PrimaryListingQualityAudit is a primary listing quality audit. Its code is unique within a tenant.
type PrimaryListingQualityAudit struct {
	Code     string
	Label    string
	Cost     float64
	Ratio    float64
	PackSize int
	Status   PrimaryListingQualityAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryListingQualityAudit) IsTerminal() bool {
	switch p.Status {
	case PrimaryListingQualityAuditStatusWithdrawn:
		return true
	}
	return false
}

func (p *PrimaryListingQualityAudit) CanMoveTo(next PrimaryListingQualityAuditStatus) bool {
	switch p.Status {
	case PrimaryListingQualityAuditStatusProposed:
		switch next {
		case PrimaryListingQualityAuditStatusApproved, PrimaryListingQualityAuditStatusRejected:
			return true
		}
		return false
	case PrimaryListingQualityAuditStatusApproved:
		switch next {
		case PrimaryListingQualityAuditStatusRejected, PrimaryListingQualityAuditStatusWithdrawn:
			return true
		}
		return false
	case PrimaryListingQualityAuditStatusRejected:
		return next == PrimaryListingQualityAuditStatusWithdrawn
	}
	return false
}

func (p *PrimaryListingQualityAudit) MoveTo(next PrimaryListingQualityAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary listing quality audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryListingQualityAudit) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PrimaryListingQualityAudit) AdjustedExposure() float64 {
	return math.Round(float64(p.PackSize)*p.Ratio*100) / 100
}

func (p *PrimaryListingQualityAudit) Copy() *PrimaryListingQualityAudit {
	return &PrimaryListingQualityAudit{
		Code:     p.Code,
		Label:    p.Label,
		Cost:     p.Cost,
		Ratio:    p.Ratio,
		PackSize: p.PackSize,
		Status:   p.Status,
	}
}

func (p *PrimaryListingQualityAudit) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryListingQualityAudit starts a primary listing quality audit in status proposed.
func NewPrimaryListingQualityAudit(code string, label string) *PrimaryListingQualityAudit {
	return &PrimaryListingQualityAudit{
		Code:     code,
		Label:    label,
		Cost:     0.0,
		Ratio:    0.0,
		PackSize: 0,
		Status:   PrimaryListingQualityAuditStatusProposed,
	}
}

// PrimaryListingQualityAuditRule is a rule a primary listing quality audit must pass. Check returns its
// problems, or none.
type PrimaryListingQualityAuditRule interface {
	Check(item *PrimaryListingQualityAudit) []string
}

type PrimaryListingQualityAuditPackSizeRangeRule struct {
	Min int
	Max int
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditPackSizeRangeRule)(nil)

func (p *PrimaryListingQualityAuditPackSizeRangeRule) Check(item *PrimaryListingQualityAudit) []string {
	value := item.PackSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryListingQualityAuditCodePrefixRule struct {
	Prefix string
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditCodePrefixRule)(nil)

func (p *PrimaryListingQualityAuditCodePrefixRule) Check(item *PrimaryListingQualityAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryListingQualityAuditLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditLabelLengthRule)(nil)

func (p *PrimaryListingQualityAuditLabelLengthRule) Check(item *PrimaryListingQualityAudit) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryListingQualityAuditCostRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditCostRangeRule)(nil)

func (p *PrimaryListingQualityAuditCostRangeRule) Check(item *PrimaryListingQualityAudit) []string {
	value := item.Cost
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryListingQualityAuditRequiredLabelRule struct {
	Message string
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditRequiredLabelRule)(nil)

func (p *PrimaryListingQualityAuditRequiredLabelRule) Check(item *PrimaryListingQualityAudit) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryListingQualityAuditRequiredCodeRule struct {
	Message string
}

var _ PrimaryListingQualityAuditRule = (*PrimaryListingQualityAuditRequiredCodeRule)(nil)

func (p *PrimaryListingQualityAuditRequiredCodeRule) Check(item *PrimaryListingQualityAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryListingQualityAuditValidator runs every rule of a primary listing quality audit.
type PrimaryListingQualityAuditValidator struct {
	Rules []PrimaryListingQualityAuditRule
}

func (p *PrimaryListingQualityAuditValidator) Validate(item *PrimaryListingQualityAudit) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryListingQualityAuditValidator) RequireValid(item *PrimaryListingQualityAudit) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryListingQualityAuditValidator) ValidateAll(items []*PrimaryListingQualityAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryListingQualityAuditValidator() *PrimaryListingQualityAuditValidator {
	return &PrimaryListingQualityAuditValidator{
		Rules: []PrimaryListingQualityAuditRule{
			&PrimaryListingQualityAuditPackSizeRangeRule{Min: 32, Max: 80},
			&PrimaryListingQualityAuditCodePrefixRule{Prefix: "X"},
			&PrimaryListingQualityAuditLabelLengthRule{MaxLength: 255},
			&PrimaryListingQualityAuditCostRangeRule{Min: 0.4, Max: 4006.3},
			&PrimaryListingQualityAuditRequiredLabelRule{
				Message: "primary listing quality audit needs this field",
			},
			&PrimaryListingQualityAuditRequiredCodeRule{
				Message: "primary listing quality audit needs this field",
			},
		},
	}
}

// PrimaryListingQualityAuditFactor is one step of the primary listing quality audit calculation.
type PrimaryListingQualityAuditFactor interface {
	Describe() string
	Adjust(item *PrimaryListingQualityAudit, value float64) float64
}

type PercentPrimaryListingQualityAuditAdjuster struct {
	Percent float64
}

var _ PrimaryListingQualityAuditFactor = (*PercentPrimaryListingQualityAuditAdjuster)(nil)

func (p *PercentPrimaryListingQualityAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryListingQualityAuditAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPrimaryListingQualityAuditAdjuster struct {
	Cap float64
}

var _ PrimaryListingQualityAuditFactor = (*CapPrimaryListingQualityAuditAdjuster)(nil)

func (c *CapPrimaryListingQualityAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryListingQualityAuditAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPrimaryListingQualityAuditAdjuster struct {
	Minimum float64
}

var _ PrimaryListingQualityAuditFactor = (*MinimumPrimaryListingQualityAuditAdjuster)(nil)

func (m *MinimumPrimaryListingQualityAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryListingQualityAuditAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPrimaryListingQualityAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryListingQualityAuditFactor = (*TieredPrimaryListingQualityAuditAdjuster)(nil)

func (tplqaa *TieredPrimaryListingQualityAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplqaa.Bounds))
}

func (tplqaa *TieredPrimaryListingQualityAuditAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	for index := range len(tplqaa.Bounds) {
		if value <= tplqaa.Bounds[index] && index < len(tplqaa.Rates) {
			return value * tplqaa.Rates[index]
		}
	}
	return value
}

type PrimaryListingQualityAuditCostOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryListingQualityAuditFactor = (*PrimaryListingQualityAuditCostOffsetAdjuster)(nil)

func (p *PrimaryListingQualityAuditCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PrimaryListingQualityAuditCostOffsetAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	return value + item.Cost*p.Weight
}

type LabelPrimaryListingQualityAuditAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryListingQualityAuditFactor = (*LabelPrimaryListingQualityAuditAdjuster)(nil)

func (l *LabelPrimaryListingQualityAuditAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPrimaryListingQualityAuditAdjuster) Adjust(item *PrimaryListingQualityAudit, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PrimaryListingQualityAuditEngine runs the primary listing quality audit steps in order and keeps a trace of
// each.
type PrimaryListingQualityAuditEngine struct {
	Steps   []PrimaryListingQualityAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryListingQualityAuditEngine) Compute(item *PrimaryListingQualityAudit) float64 {
	current := item.AdjustedExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryListingQualityAuditEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryListingQualityAuditEngine) EvaluateAll(items []*PrimaryListingQualityAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryListingQualityAuditEngine() *PrimaryListingQualityAuditEngine {
	return &PrimaryListingQualityAuditEngine{
		Steps: []PrimaryListingQualityAuditFactor{
			&PercentPrimaryListingQualityAuditAdjuster{Percent: -8.4},
			&CapPrimaryListingQualityAuditAdjuster{Cap: 14653.0},
			&MinimumPrimaryListingQualityAuditAdjuster{Minimum: 27.2},
			&TieredPrimaryListingQualityAuditAdjuster{
				Bounds: []float64{2078.0, 2825.0, 5880.0},
				Rates:  []float64{0.95, 0.98, 0.86},
			},
			&PrimaryListingQualityAuditCostOffsetAdjuster{Weight: 1.89},
			&LabelPrimaryListingQualityAuditAdjuster{
				Factors: map[string]float64{"east": 0.83, "retail": 1.19, "online": 0.94},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 26672.6,
	}
}

// ProbePrimaryListingQualityAudit runs the default retry policy against a probe that succeeds late.
func ProbePrimaryListingQualityAudit() int {
	policy := retry.DefaultPolicy("primary-listing-quality-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PrimaryListingQualityAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// PrimaryListingQualityAuditBudgetFit counts how many amounts fit in a budget of 94544.0, in order.
func PrimaryListingQualityAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94544.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePrimaryListingQualityAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
