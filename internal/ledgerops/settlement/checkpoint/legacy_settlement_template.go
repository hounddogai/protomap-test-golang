package checkpoint

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacySettlementTemplateStatus where a legacy settlement template is in its life cycle.
type LegacySettlementTemplateStatus string

const (
	LegacySettlementTemplateStatusOpen     LegacySettlementTemplateStatus = "open"
	LegacySettlementTemplateStatusInReview LegacySettlementTemplateStatus = "in_review"
	LegacySettlementTemplateStatusResolved LegacySettlementTemplateStatus = "resolved"
	LegacySettlementTemplateStatusReopened LegacySettlementTemplateStatus = "reopened"
	LegacySettlementTemplateStatusArchived LegacySettlementTemplateStatus = "archived"
)

// LegacySettlementTemplate is one legacy settlement template, with what the planners need to act on it.
type LegacySettlementTemplate struct {
	Code      string
	Title     string
	Label     string
	StartsAt  int
	Threshold float64
	Timezone  string
	Priority  int
	Summary   string
	Status    LegacySettlementTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacySettlementTemplate) IsTerminal() bool {
	switch l.Status {
	case LegacySettlementTemplateStatusArchived:
		return true
	}
	return false
}

func (l *LegacySettlementTemplate) CanMoveTo(next LegacySettlementTemplateStatus) bool {
	switch l.Status {
	case LegacySettlementTemplateStatusOpen:
		return next == LegacySettlementTemplateStatusInReview || next == LegacySettlementTemplateStatusReopened
	case LegacySettlementTemplateStatusInReview:
		switch next {
		case LegacySettlementTemplateStatusResolved:
			return true
		}
		return false
	case LegacySettlementTemplateStatusResolved:
		switch next {
		case LegacySettlementTemplateStatusArchived:
			return true
		}
		return false
	case LegacySettlementTemplateStatusReopened:
		switch next {
		case LegacySettlementTemplateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LegacySettlementTemplate) MoveTo(next LegacySettlementTemplateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy settlement template %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacySettlementTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LegacySettlementTemplate) WeightedVolume() float64 {
	return math.Round((float64(l.StartsAt)-float64(l.Priority))*100) / 100
}

func (l *LegacySettlementTemplate) Copy() *LegacySettlementTemplate {
	return &LegacySettlementTemplate{
		Code:      l.Code,
		Title:     l.Title,
		Label:     l.Label,
		StartsAt:  l.StartsAt,
		Threshold: l.Threshold,
		Timezone:  l.Timezone,
		Priority:  l.Priority,
		Summary:   l.Summary,
		Status:    l.Status,
	}
}

func (l *LegacySettlementTemplate) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacySettlementTemplate starts a legacy settlement template in status open.
func NewLegacySettlementTemplate(code string, title string) *LegacySettlementTemplate {
	return &LegacySettlementTemplate{
		Code:      code,
		Title:     title,
		Label:     "",
		StartsAt:  0,
		Threshold: 0.0,
		Timezone:  "",
		Priority:  0,
		Summary:   "",
		Status:    LegacySettlementTemplateStatusOpen,
	}
}

// LegacySettlementTemplateModifier is one step of the legacy settlement template calculation.
type LegacySettlementTemplateModifier interface {
	Describe() string
	Adjust(item *LegacySettlementTemplate, value float64) float64
}

type CapLegacySettlementTemplateAdjuster struct {
	Cap float64
}

var _ LegacySettlementTemplateModifier = (*CapLegacySettlementTemplateAdjuster)(nil)

func (c *CapLegacySettlementTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacySettlementTemplateAdjuster) Adjust(item *LegacySettlementTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingLegacySettlementTemplateAdjuster struct {
	Step float64
}

var _ LegacySettlementTemplateModifier = (*RoundingLegacySettlementTemplateAdjuster)(nil)

func (r *RoundingLegacySettlementTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacySettlementTemplateAdjuster) Adjust(item *LegacySettlementTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLegacySettlementTemplateAdjuster struct {
	Minimum float64
}

var _ LegacySettlementTemplateModifier = (*MinimumLegacySettlementTemplateAdjuster)(nil)

func (m *MinimumLegacySettlementTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacySettlementTemplateAdjuster) Adjust(item *LegacySettlementTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LegacySettlementTemplateThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LegacySettlementTemplateModifier = (*LegacySettlementTemplateThresholdOffsetAdjuster)(nil)

func (l *LegacySettlementTemplateThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LegacySettlementTemplateThresholdOffsetAdjuster) Adjust(item *LegacySettlementTemplate, value float64) float64 {
	return value + item.Threshold*l.Weight
}

// LegacySettlementTemplateEngine runs the legacy settlement template steps in order and keeps a trace of
// each.
type LegacySettlementTemplateEngine struct {
	Steps   []LegacySettlementTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacySettlementTemplateEngine) Price(item *LegacySettlementTemplate) float64 {
	current := item.WeightedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacySettlementTemplateEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacySettlementTemplateEngine) EvaluateAll(items []*LegacySettlementTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacySettlementTemplateEngine() *LegacySettlementTemplateEngine {
	return &LegacySettlementTemplateEngine{
		Steps: []LegacySettlementTemplateModifier{
			&CapLegacySettlementTemplateAdjuster{Cap: 33273.0},
			&RoundingLegacySettlementTemplateAdjuster{Step: 0.1},
			&MinimumLegacySettlementTemplateAdjuster{Minimum: 47.9},
			&LegacySettlementTemplateThresholdOffsetAdjuster{Weight: 0.05},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 23728.3,
	}
}

// LegacySettlementTemplateView how screens and exports show a legacy settlement template.
type LegacySettlementTemplateView struct {
	Code          string
	Title         string
	Label         string
	StartsAt      string
	ThresholdText string
	Timezone      string
	Priority      string
	Summary       string
	StatusLabel   string
}

func ToLegacySettlementTemplateView(item *LegacySettlementTemplate) *LegacySettlementTemplateView {
	return &LegacySettlementTemplateView{
		Code:          text.Truncate(item.Code, 64),
		Title:         item.Title,
		Label:         item.Label,
		StartsAt:      strconv.Itoa(item.StartsAt),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Timezone:      item.Timezone,
		Priority:      strconv.Itoa(item.Priority),
		Summary:       text.Truncate(item.Summary, 80),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacySettlementTemplateViews(items []*LegacySettlementTemplate) []*LegacySettlementTemplateView {
	views := []*LegacySettlementTemplateView{}
	for _, item := range items {
		views = append(views, ToLegacySettlementTemplateView(item))
	}
	return views
}

func SumLegacySettlementTemplateView(view *LegacySettlementTemplateView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedStartsAt) + parsedThreshold + float64(parsedPriority), nil
}

func LegacySettlementTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// LegacySettlementTemplateBudgetFit counts how many amounts fit in a budget of 47830.0, in order.
func LegacySettlementTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47830.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
