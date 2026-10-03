// Package score holds the legacy outreach score records of clienteling's outreach work, and the rules,
// stores, and calculations around them.
package score

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyOutreachScoreStatus where a legacy outreach score is in its life cycle.
type LegacyOutreachScoreStatus string

const (
	LegacyOutreachScoreStatusPlanned    LegacyOutreachScoreStatus = "planned"
	LegacyOutreachScoreStatusScheduled  LegacyOutreachScoreStatus = "scheduled"
	LegacyOutreachScoreStatusInProgress LegacyOutreachScoreStatus = "in_progress"
	LegacyOutreachScoreStatusCompleted  LegacyOutreachScoreStatus = "completed"
	LegacyOutreachScoreStatusCancelled  LegacyOutreachScoreStatus = "cancelled"
)

// LegacyOutreachScore is one legacy outreach score, with what the planners need to act on it.
type LegacyOutreachScore struct {
	Code         string
	Label        string
	Channel      string
	LeadTimeDays int
	Capacity     int
	Limit        int
	Threshold    float64
	Reviewer     string
	Checksum     string
	Brand        string
	Status       LegacyOutreachScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyOutreachScore) IsTerminal() bool {
	switch l.Status {
	case LegacyOutreachScoreStatusCancelled:
		return true
	}
	return false
}

func (l *LegacyOutreachScore) CanMoveTo(next LegacyOutreachScoreStatus) bool {
	switch l.Status {
	case LegacyOutreachScoreStatusPlanned:
		switch next {
		case LegacyOutreachScoreStatusInProgress:
			return true
		}
		return false
	case LegacyOutreachScoreStatusScheduled:
		return next == LegacyOutreachScoreStatusInProgress || next == LegacyOutreachScoreStatusCompleted
	case LegacyOutreachScoreStatusInProgress:
		return next == LegacyOutreachScoreStatusCompleted
	case LegacyOutreachScoreStatusCompleted:
		switch next {
		case LegacyOutreachScoreStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyOutreachScore) MoveTo(next LegacyOutreachScoreStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy outreach score %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyOutreachScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "legacy outreach score", l.Code)
}

func (l *LegacyOutreachScore) NetLoad() float64 {
	return math.Round((float64(l.Limit)-l.Threshold)*100) / 100
}

func (l *LegacyOutreachScore) Copy() *LegacyOutreachScore {
	return &LegacyOutreachScore{
		Code:         l.Code,
		Label:        l.Label,
		Channel:      l.Channel,
		LeadTimeDays: l.LeadTimeDays,
		Capacity:     l.Capacity,
		Limit:        l.Limit,
		Threshold:    l.Threshold,
		Reviewer:     l.Reviewer,
		Checksum:     l.Checksum,
		Brand:        l.Brand,
		Status:       l.Status,
	}
}

func (l *LegacyOutreachScore) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyOutreachScore starts a legacy outreach score in status planned.
func NewLegacyOutreachScore(code string, label string) *LegacyOutreachScore {
	return &LegacyOutreachScore{
		Code:         code,
		Label:        label,
		Channel:      "",
		LeadTimeDays: 0,
		Capacity:     0,
		Limit:        0,
		Threshold:    0.0,
		Reviewer:     "",
		Checksum:     "",
		Brand:        "",
		Status:       LegacyOutreachScoreStatusPlanned,
	}
}

// LegacyOutreachScoreRule is a rule a legacy outreach score must pass. Check returns its problems, or none.
type LegacyOutreachScoreRule interface {
	Check(item *LegacyOutreachScore) []string
}

type LegacyOutreachScoreReviewerLengthRule struct {
	MaxLength int
}

var _ LegacyOutreachScoreRule = (*LegacyOutreachScoreReviewerLengthRule)(nil)

func (l *LegacyOutreachScoreReviewerLengthRule) Check(item *LegacyOutreachScore) []string {
	size := len(item.Reviewer)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyOutreachScoreRequiredCodeRule struct {
	Message string
}

var _ LegacyOutreachScoreRule = (*LegacyOutreachScoreRequiredCodeRule)(nil)

func (l *LegacyOutreachScoreRequiredCodeRule) Check(item *LegacyOutreachScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyOutreachScoreLabelLengthRule struct {
	MaxLength int
}

var _ LegacyOutreachScoreRule = (*LegacyOutreachScoreLabelLengthRule)(nil)

func (l *LegacyOutreachScoreLabelLengthRule) Check(item *LegacyOutreachScore) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyOutreachScoreValidator runs every rule of a legacy outreach score.
type LegacyOutreachScoreValidator struct {
	Rules []LegacyOutreachScoreRule
}

func (l *LegacyOutreachScoreValidator) Validate(item *LegacyOutreachScore) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyOutreachScoreValidator) RequireValid(item *LegacyOutreachScore) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyOutreachScoreValidator) ValidateAll(items []*LegacyOutreachScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyOutreachScoreValidator() *LegacyOutreachScoreValidator {
	return &LegacyOutreachScoreValidator{
		Rules: []LegacyOutreachScoreRule{
			&LegacyOutreachScoreReviewerLengthRule{MaxLength: 86400},
			&LegacyOutreachScoreRequiredCodeRule{Message: "legacy outreach score needs this field"},
			&LegacyOutreachScoreLabelLengthRule{MaxLength: 80},
		},
	}
}

// LegacyOutreachScoreModifier is one step of the legacy outreach score calculation.
type LegacyOutreachScoreModifier interface {
	Describe() string
	Adjust(item *LegacyOutreachScore, value float64) float64
}

type RoundingLegacyOutreachScoreAdjuster struct {
	Step float64
}

var _ LegacyOutreachScoreModifier = (*RoundingLegacyOutreachScoreAdjuster)(nil)

func (r *RoundingLegacyOutreachScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyOutreachScoreAdjuster) Adjust(item *LegacyOutreachScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLegacyOutreachScoreAdjuster struct {
	Percent float64
}

var _ LegacyOutreachScoreModifier = (*PercentLegacyOutreachScoreAdjuster)(nil)

func (p *PercentLegacyOutreachScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyOutreachScoreAdjuster) Adjust(item *LegacyOutreachScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLegacyOutreachScoreAdjuster struct {
	Minimum float64
}

var _ LegacyOutreachScoreModifier = (*MinimumLegacyOutreachScoreAdjuster)(nil)

func (m *MinimumLegacyOutreachScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyOutreachScoreAdjuster) Adjust(item *LegacyOutreachScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LegacyOutreachScoreEngine runs the legacy outreach score steps in order and keeps a trace of each.
type LegacyOutreachScoreEngine struct {
	Steps   []LegacyOutreachScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyOutreachScoreEngine) Run(item *LegacyOutreachScore) float64 {
	current := item.NetLoad()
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

func (l *LegacyOutreachScoreEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyOutreachScoreEngine) EvaluateAll(items []*LegacyOutreachScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyOutreachScoreEngine() *LegacyOutreachScoreEngine {
	return &LegacyOutreachScoreEngine{
		Steps: []LegacyOutreachScoreModifier{
			&RoundingLegacyOutreachScoreAdjuster{Step: 0.1},
			&PercentLegacyOutreachScoreAdjuster{Percent: 18.1},
			&MinimumLegacyOutreachScoreAdjuster{Minimum: 34.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 69709.8,
	}
}

// LegacyOutreachScoreView how screens and exports show a legacy outreach score.
type LegacyOutreachScoreView struct {
	Code             string
	Label            string
	Channel          string
	LeadTimeDaysText string
	Capacity         string
	Limit            string
	Threshold        string
	Reviewer         string
	ChecksumText     string
	Brand            string
	StatusLabel      string
}

func ToLegacyOutreachScoreView(item *LegacyOutreachScore) *LegacyOutreachScoreView {
	return &LegacyOutreachScoreView{
		Code:             text.Truncate(item.Code, 80),
		Label:            item.Label,
		Channel:          text.Truncate(item.Channel, 120),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Capacity:         strconv.Itoa(item.Capacity),
		Limit:            strconv.Itoa(item.Limit),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Reviewer:         item.Reviewer,
		ChecksumText:     item.Checksum,
		Brand:            item.Brand,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyOutreachScoreViews(items []*LegacyOutreachScore) []*LegacyOutreachScoreView {
	views := []*LegacyOutreachScoreView{}
	for _, item := range items {
		views = append(views, ToLegacyOutreachScoreView(item))
	}
	return views
}

func SumLegacyOutreachScoreView(view *LegacyOutreachScoreView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedCapacity) + float64(parsedLimit), nil
}

// LegacyOutreachScoreBudgetFit counts how many amounts fit in a budget of 42550.0, in order.
func LegacyOutreachScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42550.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLegacyOutreachScore names the band a legacy outreach score score falls in.
func ClassifyLegacyOutreachScore(scoreValue float64) string {
	if scoreValue < 78.5 {
		return "medium"
	}
	if scoreValue < 86.0 {
		return "watch"
	}
	return "minimal"
}
