package rule

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanQuotaStatus where a promo plan quota is in its life cycle.
type PromoPlanQuotaStatus string

const (
	PromoPlanQuotaStatusPlanned    PromoPlanQuotaStatus = "planned"
	PromoPlanQuotaStatusScheduled  PromoPlanQuotaStatus = "scheduled"
	PromoPlanQuotaStatusInProgress PromoPlanQuotaStatus = "in_progress"
	PromoPlanQuotaStatusCompleted  PromoPlanQuotaStatus = "completed"
	PromoPlanQuotaStatusCancelled  PromoPlanQuotaStatus = "cancelled"
)

// PromoPlanQuota is a promo plan quota. Its code is unique within a tenant.
type PromoPlanQuota struct {
	Code            string
	Label           string
	OwnerID         string
	DurationMinutes int
	Score           float64
	Sequence        int
	Revision        int
	GraceDays       int
	Weight          float64
	Region          string
	ShelfCode       string
	Status          PromoPlanQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanQuota) IsTerminal() bool {
	switch p.Status {
	case PromoPlanQuotaStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanQuota) CanMoveTo(next PromoPlanQuotaStatus) bool {
	switch p.Status {
	case PromoPlanQuotaStatusPlanned:
		switch next {
		case PromoPlanQuotaStatusCompleted:
			return true
		}
		return false
	case PromoPlanQuotaStatusScheduled:
		return next == PromoPlanQuotaStatusInProgress
	case PromoPlanQuotaStatusInProgress:
		switch next {
		case PromoPlanQuotaStatusCompleted, PromoPlanQuotaStatusCancelled:
			return true
		}
		return false
	case PromoPlanQuotaStatusCompleted:
		switch next {
		case PromoPlanQuotaStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanQuota) MoveTo(next PromoPlanQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PromoPlanQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "promo plan quota", p.Code)
}

func (p *PromoPlanQuota) NetValue() float64 {
	return math.Round((float64(p.Revision)-float64(p.DurationMinutes))*100) / 100
}

func (p *PromoPlanQuota) Copy() *PromoPlanQuota {
	return &PromoPlanQuota{
		Code:            p.Code,
		Label:           p.Label,
		OwnerID:         p.OwnerID,
		DurationMinutes: p.DurationMinutes,
		Score:           p.Score,
		Sequence:        p.Sequence,
		Revision:        p.Revision,
		GraceDays:       p.GraceDays,
		Weight:          p.Weight,
		Region:          p.Region,
		ShelfCode:       p.ShelfCode,
		Status:          p.Status,
	}
}

func (p *PromoPlanQuota) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPromoPlanQuota starts a promo plan quota in status planned.
func NewPromoPlanQuota(code string, label string) *PromoPlanQuota {
	return &PromoPlanQuota{
		Code:            code,
		Label:           label,
		OwnerID:         "",
		DurationMinutes: 0,
		Score:           0.0,
		Sequence:        0,
		Revision:        0,
		GraceDays:       0,
		Weight:          0.0,
		Region:          "",
		ShelfCode:       "",
		Status:          PromoPlanQuotaStatusPlanned,
	}
}

// PromoPlanQuotaRule is a rule a promo plan quota must pass. Check returns its problems, or none.
type PromoPlanQuotaRule interface {
	Check(item *PromoPlanQuota) []string
}

type PromoPlanQuotaRequiredLabelRule struct {
	Message string
}

var _ PromoPlanQuotaRule = (*PromoPlanQuotaRequiredLabelRule)(nil)

func (p *PromoPlanQuotaRequiredLabelRule) Check(item *PromoPlanQuota) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanQuotaRegionLengthRule struct {
	MaxLength int
}

var _ PromoPlanQuotaRule = (*PromoPlanQuotaRegionLengthRule)(nil)

func (p *PromoPlanQuotaRegionLengthRule) Check(item *PromoPlanQuota) []string {
	size := len(item.Region)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanQuotaRequiredCodeRule struct {
	Message string
}

var _ PromoPlanQuotaRule = (*PromoPlanQuotaRequiredCodeRule)(nil)

func (p *PromoPlanQuotaRequiredCodeRule) Check(item *PromoPlanQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanQuotaLabelLengthRule struct {
	MaxLength int
}

var _ PromoPlanQuotaRule = (*PromoPlanQuotaLabelLengthRule)(nil)

func (p *PromoPlanQuotaLabelLengthRule) Check(item *PromoPlanQuota) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanQuotaScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanQuotaRule = (*PromoPlanQuotaScoreRangeRule)(nil)

func (p *PromoPlanQuotaScoreRangeRule) Check(item *PromoPlanQuota) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

// PromoPlanQuotaValidator runs every rule of a promo plan quota.
type PromoPlanQuotaValidator struct {
	Rules []PromoPlanQuotaRule
}

func (p *PromoPlanQuotaValidator) Validate(item *PromoPlanQuota) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanQuotaValidator) RequireValid(item *PromoPlanQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanQuotaValidator) ValidateAll(items []*PromoPlanQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanQuotaValidator() *PromoPlanQuotaValidator {
	return &PromoPlanQuotaValidator{
		Rules: []PromoPlanQuotaRule{
			&PromoPlanQuotaRequiredLabelRule{Message: "promo plan quota needs this field"},
			&PromoPlanQuotaRegionLengthRule{MaxLength: 64},
			&PromoPlanQuotaRequiredCodeRule{Message: "promo plan quota needs a value"},
			&PromoPlanQuotaLabelLengthRule{MaxLength: 16},
			&PromoPlanQuotaScoreRangeRule{Min: 7.7, Max: 373.9},
		},
	}
}

// PromoPlanQuotaAdjuster is one step of the promo plan quota calculation.
type PromoPlanQuotaAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanQuota, value float64) float64
}

type RoundingPromoPlanQuotaAdjuster struct {
	Step float64
}

var _ PromoPlanQuotaAdjuster = (*RoundingPromoPlanQuotaAdjuster)(nil)

func (r *RoundingPromoPlanQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanQuotaAdjuster) Adjust(item *PromoPlanQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPromoPlanQuotaAdjuster struct {
	Cap float64
}

var _ PromoPlanQuotaAdjuster = (*CapPromoPlanQuotaAdjuster)(nil)

func (c *CapPromoPlanQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPromoPlanQuotaAdjuster) Adjust(item *PromoPlanQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PromoPlanQuotaWeightOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanQuotaAdjuster = (*PromoPlanQuotaWeightOffsetAdjuster)(nil)

func (p *PromoPlanQuotaWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", p.Weight)
}

func (p *PromoPlanQuotaWeightOffsetAdjuster) Adjust(item *PromoPlanQuota, value float64) float64 {
	return value + item.Weight*p.Weight
}

type FlaggedPromoPlanQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanQuotaAdjuster = (*FlaggedPromoPlanQuotaAdjuster)(nil)

func (f *FlaggedPromoPlanQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanQuotaAdjuster) Adjust(item *PromoPlanQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPromoPlanQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanQuotaAdjuster = (*TieredPromoPlanQuotaAdjuster)(nil)

func (tppqa *TieredPromoPlanQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppqa.Bounds))
}

func (tppqa *TieredPromoPlanQuotaAdjuster) Adjust(item *PromoPlanQuota, value float64) float64 {
	for index := range len(tppqa.Bounds) {
		if value <= tppqa.Bounds[index] && index < len(tppqa.Rates) {
			return value * tppqa.Rates[index]
		}
	}
	return value
}

// PromoPlanQuotaEngine runs the promo plan quota steps in order and keeps a trace of each.
type PromoPlanQuotaEngine struct {
	Steps   []PromoPlanQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanQuotaEngine) Run(item *PromoPlanQuota) float64 {
	current := item.NetValue()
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

func (p *PromoPlanQuotaEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanQuotaEngine) EvaluateAll(items []*PromoPlanQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanQuotaEngine(flagsValue *flags.Registry) *PromoPlanQuotaEngine {
	return &PromoPlanQuotaEngine{
		Steps: []PromoPlanQuotaAdjuster{
			&RoundingPromoPlanQuotaAdjuster{Step: 5.0},
			&CapPromoPlanQuotaAdjuster{Cap: 26674.0},
			&PromoPlanQuotaWeightOffsetAdjuster{Weight: 1.82},
			&FlaggedPromoPlanQuotaAdjuster{Flags: flagsValue, Flag: "promo-plan-quota-capped", Percent: 2.5},
			&TieredPromoPlanQuotaAdjuster{
				Bounds: []float64{5106.0, 6391.0, 7947.0},
				Rates:  []float64{0.94, 0.94, 0.82},
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 98684.0,
	}
}

// ClassifyPromoPlanQuota names the band a promo plan quota score falls in.
func ClassifyPromoPlanQuota(score float64) string {
	if score < 8.1 {
		return "watch"
	}
	if score < 60.0 {
		return "minimal"
	}
	if score < 76.2 {
		return "low"
	}
	if score < 98.3 {
		return "high"
	}
	return "critical"
}

// NormalizePromoPlanQuotaCode puts a promo plan quota code in its canonical PPQ- form.
func NormalizePromoPlanQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPQ-") {
		return clean
	}
	return fmt.Sprintf("PPQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PromoPlanQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
