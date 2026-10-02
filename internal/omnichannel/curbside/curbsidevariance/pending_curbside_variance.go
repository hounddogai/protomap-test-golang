// Package curbsidevariance holds the pending curbside variance records of omnichannel's curbside work, and
// the rules, stores, and calculations around them.
package curbsidevariance

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingCurbsideVarianceStatus where a pending curbside variance is in its life cycle.
type PendingCurbsideVarianceStatus string

const (
	PendingCurbsideVarianceStatusCreated   PendingCurbsideVarianceStatus = "created"
	PendingCurbsideVarianceStatusValidated PendingCurbsideVarianceStatus = "validated"
	PendingCurbsideVarianceStatusPublished PendingCurbsideVarianceStatus = "published"
	PendingCurbsideVarianceStatusRetired   PendingCurbsideVarianceStatus = "retired"
)

// PendingCurbsideVariance is the record of a pending curbside variance and its current status.
type PendingCurbsideVariance struct {
	Code            string
	Label           string
	Title           string
	DurationMinutes int
	Score           float64
	Status          PendingCurbsideVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingCurbsideVariance) IsTerminal() bool {
	switch p.Status {
	case PendingCurbsideVarianceStatusRetired:
		return true
	}
	return false
}

func (p *PendingCurbsideVariance) CanMoveTo(next PendingCurbsideVarianceStatus) bool {
	switch p.Status {
	case PendingCurbsideVarianceStatusCreated:
		switch next {
		case PendingCurbsideVarianceStatusRetired:
			return true
		}
		return false
	case PendingCurbsideVarianceStatusValidated:
		return next == PendingCurbsideVarianceStatusRetired
	case PendingCurbsideVarianceStatusPublished:
		return next == PendingCurbsideVarianceStatusRetired
	}
	return false
}

func (p *PendingCurbsideVariance) MoveTo(next PendingCurbsideVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending curbside variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingCurbsideVariance) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PendingCurbsideVariance) NetExposure() float64 {
	return math.Round((p.Score+float64(p.DurationMinutes))*100) / 100
}

func (p *PendingCurbsideVariance) Copy() *PendingCurbsideVariance {
	return &PendingCurbsideVariance{
		Code:            p.Code,
		Label:           p.Label,
		Title:           p.Title,
		DurationMinutes: p.DurationMinutes,
		Score:           p.Score,
		Status:          p.Status,
	}
}

func (p *PendingCurbsideVariance) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingCurbsideVariance starts a pending curbside variance in status created.
func NewPendingCurbsideVariance(code string, label string) *PendingCurbsideVariance {
	return &PendingCurbsideVariance{
		Code:            code,
		Label:           label,
		Title:           "",
		DurationMinutes: 0,
		Score:           0.0,
		Status:          PendingCurbsideVarianceStatusCreated,
	}
}

// PendingCurbsideVarianceFactor is one step of the pending curbside variance calculation.
type PendingCurbsideVarianceFactor interface {
	Describe() string
	Adjust(item *PendingCurbsideVariance, value float64) float64
}

type MinimumPendingCurbsideVarianceAdjuster struct {
	Minimum float64
}

var _ PendingCurbsideVarianceFactor = (*MinimumPendingCurbsideVarianceAdjuster)(nil)

func (m *MinimumPendingCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingCurbsideVarianceAdjuster) Adjust(item *PendingCurbsideVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PendingCurbsideVarianceScoreOffsetAdjuster struct {
	Weight float64
}

var _ PendingCurbsideVarianceFactor = (*PendingCurbsideVarianceScoreOffsetAdjuster)(nil)

func (p *PendingCurbsideVarianceScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", p.Weight)
}

func (p *PendingCurbsideVarianceScoreOffsetAdjuster) Adjust(item *PendingCurbsideVariance, value float64) float64 {
	return value + item.Score*p.Weight
}

type CapPendingCurbsideVarianceAdjuster struct {
	Cap float64
}

var _ PendingCurbsideVarianceFactor = (*CapPendingCurbsideVarianceAdjuster)(nil)

func (c *CapPendingCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingCurbsideVarianceAdjuster) Adjust(item *PendingCurbsideVariance, value float64) float64 {
	return min(value, c.Cap)
}

type LabelPendingCurbsideVarianceAdjuster struct {
	Factors map[string]float64
}

var _ PendingCurbsideVarianceFactor = (*LabelPendingCurbsideVarianceAdjuster)(nil)

func (l *LabelPendingCurbsideVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingCurbsideVarianceAdjuster) Adjust(item *PendingCurbsideVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingCurbsideVarianceEngine runs the pending curbside variance steps in order and keeps a trace of each.
type PendingCurbsideVarianceEngine struct {
	Steps   []PendingCurbsideVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingCurbsideVarianceEngine) Evaluate(item *PendingCurbsideVariance) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingCurbsideVarianceEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingCurbsideVarianceEngine) EvaluateAll(items []*PendingCurbsideVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingCurbsideVarianceEngine() *PendingCurbsideVarianceEngine {
	return &PendingCurbsideVarianceEngine{
		Steps: []PendingCurbsideVarianceFactor{
			&MinimumPendingCurbsideVarianceAdjuster{Minimum: 21.3},
			&PendingCurbsideVarianceScoreOffsetAdjuster{Weight: 1.84},
			&CapPendingCurbsideVarianceAdjuster{Cap: 1408.0},
			&LabelPendingCurbsideVarianceAdjuster{Factors: map[string]float64{"retail": 0.99, "east": 1.13}},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 52476.0,
	}
}

// PendingCurbsideVarianceView how screens and exports show a pending curbside variance.
type PendingCurbsideVarianceView struct {
	Code            string
	Label           string
	Title           string
	DurationMinutes string
	ScoreText       string
	StatusLabel     string
}

func ToPendingCurbsideVarianceView(item *PendingCurbsideVariance) *PendingCurbsideVarianceView {
	return &PendingCurbsideVarianceView{
		Code:            item.Code,
		Label:           item.Label,
		Title:           text.Truncate(item.Title, 40),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ScoreText:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPendingCurbsideVarianceViews(items []*PendingCurbsideVariance) []*PendingCurbsideVarianceView {
	views := []*PendingCurbsideVarianceView{}
	for _, item := range items {
		views = append(views, ToPendingCurbsideVarianceView(item))
	}
	return views
}

func SumPendingCurbsideVarianceView(view *PendingCurbsideVarianceView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedScore, nil
}

func PendingCurbsideVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingCurbsideVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// PendingCurbsideVarianceBudgetFit counts how many amounts fit in a budget of 80137.0, in order.
func PendingCurbsideVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80137.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPendingCurbsideVariance names the band a pending curbside variance score falls in.
func ClassifyPendingCurbsideVariance(score float64) string {
	if score < 22.3 {
		return "high"
	}
	if score < 38.8 {
		return "ok"
	}
	if score < 51.3 {
		return "elevated"
	}
	if score < 62.2 {
		return "minimal"
	}
	return "low"
}
