package target

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderEstimateStatus where a price ladder estimate is in its life cycle.
type PriceLadderEstimateStatus string

const (
	PriceLadderEstimateStatusDraft     PriceLadderEstimateStatus = "draft"
	PriceLadderEstimateStatusPending   PriceLadderEstimateStatus = "pending"
	PriceLadderEstimateStatusActive    PriceLadderEstimateStatus = "active"
	PriceLadderEstimateStatusSuspended PriceLadderEstimateStatus = "suspended"
	PriceLadderEstimateStatusClosed    PriceLadderEstimateStatus = "closed"
)

// PriceLadderEstimate is a price ladder estimate. Its code is unique within a tenant.
type PriceLadderEstimate struct {
	Code    string
	Label   string
	Maximum float64
	Source  string
	Tags    []string
	Locale  string
	Status  PriceLadderEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderEstimate) IsTerminal() bool {
	switch p.Status {
	case PriceLadderEstimateStatusClosed:
		return true
	}
	return false
}

func (p *PriceLadderEstimate) CanMoveTo(next PriceLadderEstimateStatus) bool {
	switch p.Status {
	case PriceLadderEstimateStatusDraft:
		return next == PriceLadderEstimateStatusPending
	case PriceLadderEstimateStatusPending:
		return next == PriceLadderEstimateStatusActive || next == PriceLadderEstimateStatusSuspended
	case PriceLadderEstimateStatusActive:
		return next == PriceLadderEstimateStatusSuspended || next == PriceLadderEstimateStatusClosed
	case PriceLadderEstimateStatusSuspended:
		return next == PriceLadderEstimateStatusClosed
	}
	return false
}

func (p *PriceLadderEstimate) MoveTo(next PriceLadderEstimateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder estimate %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "price ladder estimate", p.Code)
}

func (p *PriceLadderEstimate) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceLadderEstimate) MeasuredValue() float64 {
	return p.Maximum
}

func (p *PriceLadderEstimate) Copy() *PriceLadderEstimate {
	return &PriceLadderEstimate{
		Code:    p.Code,
		Label:   p.Label,
		Maximum: p.Maximum,
		Source:  p.Source,
		Tags:    p.Tags,
		Locale:  p.Locale,
		Status:  p.Status,
	}
}

func (p *PriceLadderEstimate) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceLadderEstimate starts a price ladder estimate in status draft.
func NewPriceLadderEstimate(code string, label string) *PriceLadderEstimate {
	return &PriceLadderEstimate{
		Code:    code,
		Label:   label,
		Maximum: 0.0,
		Source:  "",
		Tags:    []string{},
		Locale:  "",
		Status:  PriceLadderEstimateStatusDraft,
	}
}

// PriceLadderEstimateRule is a rule a price ladder estimate must pass. Check returns its problems, or none.
type PriceLadderEstimateRule interface {
	Check(item *PriceLadderEstimate) []string
}

type PriceLadderEstimateAllowedSourceRule struct {
	Allowed []string
}

var _ PriceLadderEstimateRule = (*PriceLadderEstimateAllowedSourceRule)(nil)

func (p *PriceLadderEstimateAllowedSourceRule) Check(item *PriceLadderEstimate) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is below minimum", item.Source)}
	}
	return []string{}
}

type PriceLadderEstimateRequiredLabelRule struct {
	Message string
}

var _ PriceLadderEstimateRule = (*PriceLadderEstimateRequiredLabelRule)(nil)

func (p *PriceLadderEstimateRequiredLabelRule) Check(item *PriceLadderEstimate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderEstimateTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PriceLadderEstimateRule = (*PriceLadderEstimateTagsLimitRule)(nil)

func (p *PriceLadderEstimateTagsLimitRule) Check(item *PriceLadderEstimate) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// PriceLadderEstimateValidator runs every rule of a price ladder estimate.
type PriceLadderEstimateValidator struct {
	Rules []PriceLadderEstimateRule
}

func (p *PriceLadderEstimateValidator) Validate(item *PriceLadderEstimate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderEstimateValidator) RequireValid(item *PriceLadderEstimate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderEstimateValidator) ValidateAll(items []*PriceLadderEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderEstimateValidator() *PriceLadderEstimateValidator {
	return &PriceLadderEstimateValidator{
		Rules: []PriceLadderEstimateRule{
			&PriceLadderEstimateAllowedSourceRule{Allowed: []string{"regional", "tiered"}},
			&PriceLadderEstimateRequiredLabelRule{Message: "price ladder estimate needs an entry"},
			&PriceLadderEstimateTagsLimitRule{MaxCount: 16, Banned: []string{"seasonal"}},
		},
	}
}

// PriceLadderEstimateView how screens and exports show a price ladder estimate.
type PriceLadderEstimateView struct {
	Code        string
	Label       string
	MaximumText string
	SourceText  string
	LocaleText  string
	StatusLabel string
}

func ToPriceLadderEstimateView(item *PriceLadderEstimate) *PriceLadderEstimateView {
	return &PriceLadderEstimateView{
		Code:        item.Code,
		Label:       item.Label,
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		SourceText:  text.Truncate(item.Source, 40),
		LocaleText:  item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderEstimateViews(items []*PriceLadderEstimate) []*PriceLadderEstimateView {
	views := []*PriceLadderEstimateView{}
	for _, item := range items {
		views = append(views, ToPriceLadderEstimateView(item))
	}
	return views
}

func SumPriceLadderEstimateView(view *PriceLadderEstimateView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

func PriceLadderEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func PriceLadderEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
