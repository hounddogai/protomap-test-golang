package schedule

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingChargebackTemplateStatus where a pending chargeback template is in its life cycle.
type PendingChargebackTemplateStatus string

const (
	PendingChargebackTemplateStatusDraft     PendingChargebackTemplateStatus = "draft"
	PendingChargebackTemplateStatusPending   PendingChargebackTemplateStatus = "pending"
	PendingChargebackTemplateStatusActive    PendingChargebackTemplateStatus = "active"
	PendingChargebackTemplateStatusSuspended PendingChargebackTemplateStatus = "suspended"
	PendingChargebackTemplateStatusClosed    PendingChargebackTemplateStatus = "closed"
)

// PendingChargebackTemplate is a pending chargeback template. Its code is unique within a tenant.
type PendingChargebackTemplate struct {
	Code        string
	Title       string
	Rate        float64
	Label       string
	Cost        float64
	ExternalRef string
	Archived    bool
	VendorID    string
	Status      PendingChargebackTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingChargebackTemplate) IsTerminal() bool {
	switch p.Status {
	case PendingChargebackTemplateStatusClosed:
		return true
	}
	return false
}

func (p *PendingChargebackTemplate) CanMoveTo(next PendingChargebackTemplateStatus) bool {
	switch p.Status {
	case PendingChargebackTemplateStatusDraft:
		return next == PendingChargebackTemplateStatusPending || next == PendingChargebackTemplateStatusClosed
	case PendingChargebackTemplateStatusPending:
		return next == PendingChargebackTemplateStatusActive || next == PendingChargebackTemplateStatusSuspended
	case PendingChargebackTemplateStatusActive:
		switch next {
		case PendingChargebackTemplateStatusSuspended, PendingChargebackTemplateStatusClosed:
			return true
		}
		return false
	case PendingChargebackTemplateStatusSuspended:
		switch next {
		case PendingChargebackTemplateStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingChargebackTemplate) MoveTo(next PendingChargebackTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending chargeback template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingChargebackTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PendingChargebackTemplate) WeightedExposure() float64 {
	return math.Round((p.Cost-p.Rate)*100) / 100
}

func (p *PendingChargebackTemplate) Copy() *PendingChargebackTemplate {
	return &PendingChargebackTemplate{
		Code:        p.Code,
		Title:       p.Title,
		Rate:        p.Rate,
		Label:       p.Label,
		Cost:        p.Cost,
		ExternalRef: p.ExternalRef,
		Archived:    p.Archived,
		VendorID:    p.VendorID,
		Status:      p.Status,
	}
}

func (p *PendingChargebackTemplate) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingChargebackTemplate starts a pending chargeback template in status draft.
func NewPendingChargebackTemplate(code string, title string) *PendingChargebackTemplate {
	return &PendingChargebackTemplate{
		Code:        code,
		Title:       title,
		Rate:        0.0,
		Label:       "",
		Cost:        0.0,
		ExternalRef: "",
		Archived:    false,
		VendorID:    "",
		Status:      PendingChargebackTemplateStatusDraft,
	}
}

// PendingChargebackTemplateRule is a rule a pending chargeback template must pass. Check returns its
// problems, or none.
type PendingChargebackTemplateRule interface {
	Check(item *PendingChargebackTemplate) []string
}

type PendingChargebackTemplateRequiredExternalRefRule struct {
	Message string
}

var _ PendingChargebackTemplateRule = (*PendingChargebackTemplateRequiredExternalRefRule)(nil)

func (p *PendingChargebackTemplateRequiredExternalRefRule) Check(item *PendingChargebackTemplate) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingChargebackTemplateTitleLengthRule struct {
	MaxLength int
}

var _ PendingChargebackTemplateRule = (*PendingChargebackTemplateTitleLengthRule)(nil)

func (p *PendingChargebackTemplateTitleLengthRule) Check(item *PendingChargebackTemplate) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingChargebackTemplateCodeLengthRule struct {
	MaxLength int
}

var _ PendingChargebackTemplateRule = (*PendingChargebackTemplateCodeLengthRule)(nil)

func (p *PendingChargebackTemplateCodeLengthRule) Check(item *PendingChargebackTemplate) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingChargebackTemplateValidator runs every rule of a pending chargeback template.
type PendingChargebackTemplateValidator struct {
	Rules []PendingChargebackTemplateRule
}

func (p *PendingChargebackTemplateValidator) Validate(item *PendingChargebackTemplate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingChargebackTemplateValidator) RequireValid(item *PendingChargebackTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingChargebackTemplateValidator) ValidateAll(items []*PendingChargebackTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingChargebackTemplateValidator() *PendingChargebackTemplateValidator {
	return &PendingChargebackTemplateValidator{
		Rules: []PendingChargebackTemplateRule{
			&PendingChargebackTemplateRequiredExternalRefRule{
				Message: "pending chargeback template needs an entry",
			},
			&PendingChargebackTemplateTitleLengthRule{MaxLength: 3600},
			&PendingChargebackTemplateCodeLengthRule{MaxLength: 3600},
		},
	}
}

// PendingChargebackTemplateFactor is one step of the pending chargeback template calculation.
type PendingChargebackTemplateFactor interface {
	Describe() string
	Adjust(item *PendingChargebackTemplate, value float64) float64
}

type FlaggedPendingChargebackTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingChargebackTemplateFactor = (*FlaggedPendingChargebackTemplateAdjuster)(nil)

func (f *FlaggedPendingChargebackTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingChargebackTemplateAdjuster) Adjust(item *PendingChargebackTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPendingChargebackTemplateAdjuster struct {
	Step float64
}

var _ PendingChargebackTemplateFactor = (*RoundingPendingChargebackTemplateAdjuster)(nil)

func (r *RoundingPendingChargebackTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingChargebackTemplateAdjuster) Adjust(item *PendingChargebackTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PendingChargebackTemplateCostOffsetAdjuster struct {
	Weight float64
}

var _ PendingChargebackTemplateFactor = (*PendingChargebackTemplateCostOffsetAdjuster)(nil)

func (p *PendingChargebackTemplateCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PendingChargebackTemplateCostOffsetAdjuster) Adjust(item *PendingChargebackTemplate, value float64) float64 {
	return value + item.Cost*p.Weight
}

type PercentPendingChargebackTemplateAdjuster struct {
	Percent float64
}

var _ PendingChargebackTemplateFactor = (*PercentPendingChargebackTemplateAdjuster)(nil)

func (p *PercentPendingChargebackTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingChargebackTemplateAdjuster) Adjust(item *PendingChargebackTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PendingChargebackTemplateEngine runs the pending chargeback template steps in order and keeps a trace of
// each.
type PendingChargebackTemplateEngine struct {
	Steps   []PendingChargebackTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingChargebackTemplateEngine) Compute(item *PendingChargebackTemplate) float64 {
	current := item.WeightedExposure()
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

func (p *PendingChargebackTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingChargebackTemplateEngine) EvaluateAll(items []*PendingChargebackTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingChargebackTemplateEngine(flagsValue *flags.Registry) *PendingChargebackTemplateEngine {
	return &PendingChargebackTemplateEngine{
		Steps: []PendingChargebackTemplateFactor{
			&FlaggedPendingChargebackTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-chargeback-template-strict",
				Percent: -5.9,
			},
			&RoundingPendingChargebackTemplateAdjuster{Step: 0.5},
			&PendingChargebackTemplateCostOffsetAdjuster{Weight: 1.58},
			&PercentPendingChargebackTemplateAdjuster{Percent: -5.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 57059.5,
	}
}

// PendingChargebackTemplateView how screens and exports show a pending chargeback template.
type PendingChargebackTemplateView struct {
	Code        string
	Title       string
	RateText    string
	Label       string
	Cost        string
	ExternalRef string
	Archived    string
	VendorID    string
	StatusLabel string
}

func ToPendingChargebackTemplateView(item *PendingChargebackTemplate) *PendingChargebackTemplateView {
	return &PendingChargebackTemplateView{
		Code:        item.Code,
		Title:       item.Title,
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Label:       item.Label,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ExternalRef: item.ExternalRef,
		Archived:    fmt.Sprintf("%v", item.Archived),
		VendorID:    item.VendorID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingChargebackTemplateViews(items []*PendingChargebackTemplate) []*PendingChargebackTemplateView {
	views := []*PendingChargebackTemplateView{}
	for _, item := range items {
		views = append(views, ToPendingChargebackTemplateView(item))
	}
	return views
}

func SumPendingChargebackTemplateView(view *PendingChargebackTemplateView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedRate + parsedCost, nil
}

func PendingChargebackTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PendingChargebackTemplateBudgetFit counts how many amounts fit in a budget of 97027.0, in order.
func PendingChargebackTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97027.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPendingChargebackTemplate names the band a pending chargeback template score falls in.
func ClassifyPendingChargebackTemplate(score float64) string {
	if score < 57.5 {
		return "medium"
	}
	if score < 70.4 {
		return "ok"
	}
	return "high"
}
