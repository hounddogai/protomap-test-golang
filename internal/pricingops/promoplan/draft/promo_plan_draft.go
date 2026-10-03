// Package draft holds the promo plan draft records of pricingops's promo plan work, and the rules, stores,
// and calculations around them.
package draft

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanDraftStatus where a promo plan draft is in its life cycle.
type PromoPlanDraftStatus string

const (
	PromoPlanDraftStatusOpen     PromoPlanDraftStatus = "open"
	PromoPlanDraftStatusInReview PromoPlanDraftStatus = "in_review"
	PromoPlanDraftStatusResolved PromoPlanDraftStatus = "resolved"
	PromoPlanDraftStatusReopened PromoPlanDraftStatus = "reopened"
	PromoPlanDraftStatusArchived PromoPlanDraftStatus = "archived"
)

// PromoPlanDraft is a promo plan draft. Its code is unique within a tenant.
type PromoPlanDraft struct {
	Code            string
	Label           string
	DurationMinutes int
	Country         string
	Source          string
	DiscountRate    float64
	ExpiresAt       int
	Rate            float64
	Maximum         float64
	Ceiling         float64
	Status          PromoPlanDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanDraft) IsTerminal() bool {
	switch p.Status {
	case PromoPlanDraftStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanDraft) CanMoveTo(next PromoPlanDraftStatus) bool {
	switch p.Status {
	case PromoPlanDraftStatusOpen:
		return next == PromoPlanDraftStatusResolved || next == PromoPlanDraftStatusArchived
	case PromoPlanDraftStatusInReview:
		return next == PromoPlanDraftStatusReopened || next == PromoPlanDraftStatusArchived
	case PromoPlanDraftStatusResolved:
		switch next {
		case PromoPlanDraftStatusReopened:
			return true
		}
		return false
	case PromoPlanDraftStatusReopened:
		switch next {
		case PromoPlanDraftStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanDraft) MoveTo(next PromoPlanDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanDraft) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PromoPlanDraft) NetValue() float64 {
	return math.Round(p.Rate*float64(p.DurationMinutes)*100) / 100
}

func (p *PromoPlanDraft) Copy() *PromoPlanDraft {
	return &PromoPlanDraft{
		Code:            p.Code,
		Label:           p.Label,
		DurationMinutes: p.DurationMinutes,
		Country:         p.Country,
		Source:          p.Source,
		DiscountRate:    p.DiscountRate,
		ExpiresAt:       p.ExpiresAt,
		Rate:            p.Rate,
		Maximum:         p.Maximum,
		Ceiling:         p.Ceiling,
		Status:          p.Status,
	}
}

func (p *PromoPlanDraft) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPromoPlanDraft starts a promo plan draft in status open.
func NewPromoPlanDraft(code string, label string) *PromoPlanDraft {
	return &PromoPlanDraft{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Country:         "",
		Source:          "",
		DiscountRate:    0.0,
		ExpiresAt:       0,
		Rate:            0.0,
		Maximum:         0.0,
		Ceiling:         0.0,
		Status:          PromoPlanDraftStatusOpen,
	}
}

// PromoPlanDraftRule is a rule a promo plan draft must pass. Check returns its problems, or none.
type PromoPlanDraftRule interface {
	Check(item *PromoPlanDraft) []string
}

type PromoPlanDraftDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanDraftRule = (*PromoPlanDraftDurationMinutesRangeRule)(nil)

func (p *PromoPlanDraftDurationMinutesRangeRule) Check(item *PromoPlanDraft) []string {
	value := item.DurationMinutes
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanDraftExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanDraftRule = (*PromoPlanDraftExpiresAtRangeRule)(nil)

func (p *PromoPlanDraftExpiresAtRangeRule) Check(item *PromoPlanDraft) []string {
	value := item.ExpiresAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanDraftDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanDraftRule = (*PromoPlanDraftDiscountRateRangeRule)(nil)

func (p *PromoPlanDraftDiscountRateRangeRule) Check(item *PromoPlanDraft) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanDraftCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanDraftRule = (*PromoPlanDraftCodeLengthRule)(nil)

func (p *PromoPlanDraftCodeLengthRule) Check(item *PromoPlanDraft) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanDraftCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanDraftRule = (*PromoPlanDraftCodePrefixRule)(nil)

func (p *PromoPlanDraftCodePrefixRule) Check(item *PromoPlanDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanDraftRequiredSourceRule struct {
	Message string
}

var _ PromoPlanDraftRule = (*PromoPlanDraftRequiredSourceRule)(nil)

func (p *PromoPlanDraftRequiredSourceRule) Check(item *PromoPlanDraft) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanDraftValidator runs every rule of a promo plan draft.
type PromoPlanDraftValidator struct {
	Rules []PromoPlanDraftRule
}

func (p *PromoPlanDraftValidator) Validate(item *PromoPlanDraft) []string {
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

func (p *PromoPlanDraftValidator) RequireValid(item *PromoPlanDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanDraftValidator) ValidateAll(items []*PromoPlanDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanDraftValidator() *PromoPlanDraftValidator {
	return &PromoPlanDraftValidator{
		Rules: []PromoPlanDraftRule{
			&PromoPlanDraftDurationMinutesRangeRule{Min: 16, Max: 86400},
			&PromoPlanDraftExpiresAtRangeRule{Min: 80, Max: 120},
			&PromoPlanDraftDiscountRateRangeRule{Min: 2.4, Max: 916.2},
			&PromoPlanDraftCodeLengthRule{MaxLength: 32},
			&PromoPlanDraftCodePrefixRule{Prefix: "REF"},
			&PromoPlanDraftRequiredSourceRule{Message: "promo plan draft needs a value"},
		},
	}
}

// PromoPlanDraftModifier is one step of the promo plan draft calculation.
type PromoPlanDraftModifier interface {
	Describe() string
	Adjust(item *PromoPlanDraft, value float64) float64
}

type MinimumPromoPlanDraftAdjuster struct {
	Minimum float64
}

var _ PromoPlanDraftModifier = (*MinimumPromoPlanDraftAdjuster)(nil)

func (m *MinimumPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanDraftAdjuster) Adjust(item *PromoPlanDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPromoPlanDraftAdjuster struct {
	Percent float64
}

var _ PromoPlanDraftModifier = (*PercentPromoPlanDraftAdjuster)(nil)

func (p *PercentPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanDraftAdjuster) Adjust(item *PromoPlanDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PromoPlanDraftCeilingOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanDraftModifier = (*PromoPlanDraftCeilingOffsetAdjuster)(nil)

func (p *PromoPlanDraftCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", p.Weight)
}

func (p *PromoPlanDraftCeilingOffsetAdjuster) Adjust(item *PromoPlanDraft, value float64) float64 {
	return value + item.Ceiling*p.Weight
}

type CountryPromoPlanDraftAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanDraftModifier = (*CountryPromoPlanDraftAdjuster)(nil)

func (c *CountryPromoPlanDraftAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPromoPlanDraftAdjuster) Adjust(item *PromoPlanDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PromoPlanDraftEngine runs the promo plan draft steps in order and keeps a trace of each.
type PromoPlanDraftEngine struct {
	Steps   []PromoPlanDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanDraftEngine) Price(item *PromoPlanDraft) float64 {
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

func (p *PromoPlanDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanDraftEngine) EvaluateAll(items []*PromoPlanDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPromoPlanDraftEngine() *PromoPlanDraftEngine {
	return &PromoPlanDraftEngine{
		Steps: []PromoPlanDraftModifier{
			&MinimumPromoPlanDraftAdjuster{Minimum: 31.0},
			&PercentPromoPlanDraftAdjuster{Percent: 20.7},
			&PromoPlanDraftCeilingOffsetAdjuster{Weight: 1.75},
			&CountryPromoPlanDraftAdjuster{Factors: map[string]float64{"central": 1.31}},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 82892.8,
	}
}

// PromoPlanDraftView how screens and exports show a promo plan draft.
type PromoPlanDraftView struct {
	Code             string
	Label            string
	DurationMinutes  string
	Country          string
	Source           string
	DiscountRateText string
	ExpiresAt        string
	RateText         string
	Maximum          string
	Ceiling          string
	StatusLabel      string
}

func ToPromoPlanDraftView(item *PromoPlanDraft) *PromoPlanDraftView {
	return &PromoPlanDraftView{
		Code:             item.Code,
		Label:            item.Label,
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		Country:          item.Country,
		Source:           item.Source,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanDraftViews(items []*PromoPlanDraft) []*PromoPlanDraftView {
	views := []*PromoPlanDraftView{}
	for _, item := range items {
		views = append(views, ToPromoPlanDraftView(item))
	}
	return views
}

func SumPromoPlanDraftView(view *PromoPlanDraftView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedDiscountRate + float64(parsedExpiresAt), nil
}

// PromoPlanDraftBudgetFit counts how many amounts fit in a budget of 28820.0, in order.
func PromoPlanDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 28820.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePromoPlanDraftCode puts a promo plan draft code in its canonical PPD- form.
func NormalizePromoPlanDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPD-") {
		return clean
	}
	return fmt.Sprintf("PPD-%v", strings.ReplaceAll(clean, " ", "-"))
}
