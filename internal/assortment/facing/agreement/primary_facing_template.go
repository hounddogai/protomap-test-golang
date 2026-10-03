package agreement

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryFacingTemplateStatus where a primary facing template is in its life cycle.
type PrimaryFacingTemplateStatus string

const (
	PrimaryFacingTemplateStatusDraft     PrimaryFacingTemplateStatus = "draft"
	PrimaryFacingTemplateStatusPending   PrimaryFacingTemplateStatus = "pending"
	PrimaryFacingTemplateStatusActive    PrimaryFacingTemplateStatus = "active"
	PrimaryFacingTemplateStatusSuspended PrimaryFacingTemplateStatus = "suspended"
	PrimaryFacingTemplateStatusClosed    PrimaryFacingTemplateStatus = "closed"
)

// PrimaryFacingTemplate is one primary facing template, with what the planners need to act on it.
type PrimaryFacingTemplate struct {
	Code         string
	Label        string
	Phone        string
	ExternalRef  string
	Active       bool
	DiscountRate float64
	Aisle        string
	Capacity     int
	Retries      int
	Score        float64
	Status       PrimaryFacingTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryFacingTemplate) IsTerminal() bool {
	switch p.Status {
	case PrimaryFacingTemplateStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryFacingTemplate) CanMoveTo(next PrimaryFacingTemplateStatus) bool {
	switch p.Status {
	case PrimaryFacingTemplateStatusDraft:
		switch next {
		case PrimaryFacingTemplateStatusPending, PrimaryFacingTemplateStatusClosed:
			return true
		}
		return false
	case PrimaryFacingTemplateStatusPending:
		switch next {
		case PrimaryFacingTemplateStatusActive, PrimaryFacingTemplateStatusClosed:
			return true
		}
		return false
	case PrimaryFacingTemplateStatusActive:
		return next == PrimaryFacingTemplateStatusSuspended || next == PrimaryFacingTemplateStatusClosed
	case PrimaryFacingTemplateStatusSuspended:
		return next == PrimaryFacingTemplateStatusClosed
	}
	return false
}

func (p *PrimaryFacingTemplate) MoveTo(next PrimaryFacingTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary facing template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryFacingTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryFacingTemplate) ProjectedTotal() float64 {
	return math.Round((p.DiscountRate+p.Score)*100) / 100
}

func (p *PrimaryFacingTemplate) Copy() *PrimaryFacingTemplate {
	return &PrimaryFacingTemplate{
		Code:         p.Code,
		Label:        p.Label,
		Phone:        p.Phone,
		ExternalRef:  p.ExternalRef,
		Active:       p.Active,
		DiscountRate: p.DiscountRate,
		Aisle:        p.Aisle,
		Capacity:     p.Capacity,
		Retries:      p.Retries,
		Score:        p.Score,
		Status:       p.Status,
	}
}

func (p *PrimaryFacingTemplate) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryFacingTemplate starts a primary facing template in status draft.
func NewPrimaryFacingTemplate(code string, label string) *PrimaryFacingTemplate {
	return &PrimaryFacingTemplate{
		Code:         code,
		Label:        label,
		Phone:        "",
		ExternalRef:  "",
		Active:       false,
		DiscountRate: 0.0,
		Aisle:        "",
		Capacity:     0,
		Retries:      0,
		Score:        0.0,
		Status:       PrimaryFacingTemplateStatusDraft,
	}
}

// PrimaryFacingTemplateRule is a rule a primary facing template must pass. Check returns its problems, or
// none.
type PrimaryFacingTemplateRule interface {
	Check(item *PrimaryFacingTemplate) []string
}

type PrimaryFacingTemplateRequiredPhoneRule struct {
	Message string
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplateRequiredPhoneRule)(nil)

func (p *PrimaryFacingTemplateRequiredPhoneRule) Check(item *PrimaryFacingTemplate) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryFacingTemplateCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplateCodeLengthRule)(nil)

func (p *PrimaryFacingTemplateCodeLengthRule) Check(item *PrimaryFacingTemplate) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryFacingTemplateDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplateDiscountRateRangeRule)(nil)

func (p *PrimaryFacingTemplateDiscountRateRangeRule) Check(item *PrimaryFacingTemplate) []string {
	value := item.DiscountRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryFacingTemplatePhoneLengthRule struct {
	MaxLength int
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplatePhoneLengthRule)(nil)

func (p *PrimaryFacingTemplatePhoneLengthRule) Check(item *PrimaryFacingTemplate) []string {
	size := len(item.Phone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryFacingTemplateRequiredLabelRule struct {
	Message string
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplateRequiredLabelRule)(nil)

func (p *PrimaryFacingTemplateRequiredLabelRule) Check(item *PrimaryFacingTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryFacingTemplateRetriesRangeRule struct {
	Min int
	Max int
}

var _ PrimaryFacingTemplateRule = (*PrimaryFacingTemplateRetriesRangeRule)(nil)

func (p *PrimaryFacingTemplateRetriesRangeRule) Check(item *PrimaryFacingTemplate) []string {
	value := item.Retries
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryFacingTemplateValidator runs every rule of a primary facing template.
type PrimaryFacingTemplateValidator struct {
	Rules []PrimaryFacingTemplateRule
}

func (p *PrimaryFacingTemplateValidator) Validate(item *PrimaryFacingTemplate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryFacingTemplateValidator) RequireValid(item *PrimaryFacingTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryFacingTemplateValidator) ValidateAll(items []*PrimaryFacingTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryFacingTemplateValidator() *PrimaryFacingTemplateValidator {
	return &PrimaryFacingTemplateValidator{
		Rules: []PrimaryFacingTemplateRule{
			&PrimaryFacingTemplateRequiredPhoneRule{Message: "primary facing template needs an entry"},
			&PrimaryFacingTemplateCodeLengthRule{MaxLength: 16},
			&PrimaryFacingTemplateDiscountRateRangeRule{Min: 9.7, Max: 4331.5},
			&PrimaryFacingTemplatePhoneLengthRule{MaxLength: 1000},
			&PrimaryFacingTemplateRequiredLabelRule{Message: "primary facing template needs this field"},
			&PrimaryFacingTemplateRetriesRangeRule{Min: 32, Max: 3600},
		},
	}
}

// PrimaryFacingTemplateModifier is one step of the primary facing template calculation.
type PrimaryFacingTemplateModifier interface {
	Describe() string
	Adjust(item *PrimaryFacingTemplate, value float64) float64
}

type CapPrimaryFacingTemplateAdjuster struct {
	Cap float64
}

var _ PrimaryFacingTemplateModifier = (*CapPrimaryFacingTemplateAdjuster)(nil)

func (c *CapPrimaryFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryFacingTemplateAdjuster) Adjust(item *PrimaryFacingTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPrimaryFacingTemplateAdjuster struct {
	Step float64
}

var _ PrimaryFacingTemplateModifier = (*RoundingPrimaryFacingTemplateAdjuster)(nil)

func (r *RoundingPrimaryFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryFacingTemplateAdjuster) Adjust(item *PrimaryFacingTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPrimaryFacingTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryFacingTemplateModifier = (*TieredPrimaryFacingTemplateAdjuster)(nil)

func (tpfta *TieredPrimaryFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpfta.Bounds))
}

func (tpfta *TieredPrimaryFacingTemplateAdjuster) Adjust(item *PrimaryFacingTemplate, value float64) float64 {
	for index := range len(tpfta.Bounds) {
		if value <= tpfta.Bounds[index] && index < len(tpfta.Rates) {
			return value * tpfta.Rates[index]
		}
	}
	return value
}

// PrimaryFacingTemplateEngine runs the primary facing template steps in order and keeps a trace of each.
type PrimaryFacingTemplateEngine struct {
	Steps   []PrimaryFacingTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryFacingTemplateEngine) Compute(item *PrimaryFacingTemplate) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryFacingTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryFacingTemplateEngine) EvaluateAll(items []*PrimaryFacingTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryFacingTemplateEngine() *PrimaryFacingTemplateEngine {
	return &PrimaryFacingTemplateEngine{
		Steps: []PrimaryFacingTemplateModifier{
			&CapPrimaryFacingTemplateAdjuster{Cap: 27968.0},
			&RoundingPrimaryFacingTemplateAdjuster{Step: 5.0},
			&TieredPrimaryFacingTemplateAdjuster{
				Bounds: []float64{829.0, 4116.0, 5660.0, 7038.0},
				Rates:  []float64{1.19, 0.97, 0.83, 1.07},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 48734.6,
	}
}

// PrimaryFacingTemplateView how screens and exports show a primary facing template.
type PrimaryFacingTemplateView struct {
	Code         string
	Label        string
	Phone        string
	ExternalRef  string
	Active       string
	DiscountRate string
	Aisle        string
	Capacity     string
	Retries      string
	ScoreText    string
	StatusLabel  string
}

func ToPrimaryFacingTemplateView(item *PrimaryFacingTemplate) *PrimaryFacingTemplateView {
	return &PrimaryFacingTemplateView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		Phone:        item.Phone,
		ExternalRef:  item.ExternalRef,
		Active:       fmt.Sprintf("%v", item.Active),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Aisle:        item.Aisle,
		Capacity:     strconv.Itoa(item.Capacity),
		Retries:      strconv.Itoa(item.Retries),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryFacingTemplateViews(items []*PrimaryFacingTemplate) []*PrimaryFacingTemplateView {
	views := []*PrimaryFacingTemplateView{}
	for _, item := range items {
		views = append(views, ToPrimaryFacingTemplateView(item))
	}
	return views
}

func SumPrimaryFacingTemplateView(view *PrimaryFacingTemplateView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedDiscountRate + float64(parsedCapacity) + float64(parsedRetries), nil
}

func PrimaryFacingTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PrimaryFacingTemplateBudgetFit counts how many amounts fit in a budget of 5108.0, in order.
func PrimaryFacingTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5108.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
