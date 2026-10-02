package batchedmarkdownwindow

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownRollupStatus where a markdown rollup is in its life cycle.
type MarkdownRollupStatus string

const (
	MarkdownRollupStatusDraft     MarkdownRollupStatus = "draft"
	MarkdownRollupStatusPending   MarkdownRollupStatus = "pending"
	MarkdownRollupStatusActive    MarkdownRollupStatus = "active"
	MarkdownRollupStatusSuspended MarkdownRollupStatus = "suspended"
	MarkdownRollupStatusClosed    MarkdownRollupStatus = "closed"
)

// MarkdownRollup is a markdown rollup as the markdown team keeps it.
type MarkdownRollup struct {
	Code         string
	Title        string
	GraceDays    int
	LeadTimeDays int
	Name         string
	Ratio        float64
	ExpiresAt    int
	Status       MarkdownRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownRollup) IsTerminal() bool {
	switch m.Status {
	case MarkdownRollupStatusClosed:
		return true
	}
	return false
}

func (m *MarkdownRollup) CanMoveTo(next MarkdownRollupStatus) bool {
	switch m.Status {
	case MarkdownRollupStatusDraft:
		switch next {
		case MarkdownRollupStatusSuspended:
			return true
		}
		return false
	case MarkdownRollupStatusPending:
		switch next {
		case MarkdownRollupStatusSuspended, MarkdownRollupStatusClosed:
			return true
		}
		return false
	case MarkdownRollupStatusActive:
		return next == MarkdownRollupStatusClosed
	case MarkdownRollupStatusSuspended:
		return next == MarkdownRollupStatusClosed
	}
	return false
}

func (m *MarkdownRollup) MoveTo(next MarkdownRollupStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown rollup %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownRollup) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Title)
}

func (m *MarkdownRollup) NetTotal() float64 {
	return math.Round(float64(m.GraceDays)*m.Ratio*100) / 100
}

func (m *MarkdownRollup) Copy() *MarkdownRollup {
	return &MarkdownRollup{
		Code:         m.Code,
		Title:        m.Title,
		GraceDays:    m.GraceDays,
		LeadTimeDays: m.LeadTimeDays,
		Name:         m.Name,
		Ratio:        m.Ratio,
		ExpiresAt:    m.ExpiresAt,
		Status:       m.Status,
	}
}

func (m *MarkdownRollup) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewMarkdownRollup starts a markdown rollup in status draft.
func NewMarkdownRollup(code string, title string) *MarkdownRollup {
	return &MarkdownRollup{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		LeadTimeDays: 0,
		Name:         "",
		Ratio:        0.0,
		ExpiresAt:    0,
		Status:       MarkdownRollupStatusDraft,
	}
}

// MarkdownRollupRule is a rule a markdown rollup must pass. Check returns its problems, or none.
type MarkdownRollupRule interface {
	Check(item *MarkdownRollup) []string
}

type MarkdownRollupGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ MarkdownRollupRule = (*MarkdownRollupGraceDaysRangeRule)(nil)

func (m *MarkdownRollupGraceDaysRangeRule) Check(item *MarkdownRollup) []string {
	value := item.GraceDays
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownRollupCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownRollupRule = (*MarkdownRollupCodeLengthRule)(nil)

func (m *MarkdownRollupCodeLengthRule) Check(item *MarkdownRollup) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownRollupNameLengthRule struct {
	MaxLength int
}

var _ MarkdownRollupRule = (*MarkdownRollupNameLengthRule)(nil)

func (m *MarkdownRollupNameLengthRule) Check(item *MarkdownRollup) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownRollupAllowedTitleRule struct {
	Allowed []string
}

var _ MarkdownRollupRule = (*MarkdownRollupAllowedTitleRule)(nil)

func (m *MarkdownRollupAllowedTitleRule) Check(item *MarkdownRollup) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is below minimum", item.Title)}
	}
	return []string{}
}

// MarkdownRollupValidator runs every rule of a markdown rollup.
type MarkdownRollupValidator struct {
	Rules []MarkdownRollupRule
}

func (m *MarkdownRollupValidator) Validate(item *MarkdownRollup) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownRollupValidator) RequireValid(item *MarkdownRollup) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownRollupValidator) ValidateAll(items []*MarkdownRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownRollupValidator() *MarkdownRollupValidator {
	return &MarkdownRollupValidator{
		Rules: []MarkdownRollupRule{
			&MarkdownRollupGraceDaysRangeRule{Min: 16, Max: 64},
			&MarkdownRollupCodeLengthRule{MaxLength: 255},
			&MarkdownRollupNameLengthRule{MaxLength: 255},
			&MarkdownRollupAllowedTitleRule{Allowed: []string{"legacy"}},
		},
	}
}

// MarkdownRollupStep is one step of the markdown rollup calculation.
type MarkdownRollupStep interface {
	Describe() string
	Adjust(item *MarkdownRollup, value float64) float64
}

type MinimumMarkdownRollupAdjuster struct {
	Minimum float64
}

var _ MarkdownRollupStep = (*MinimumMarkdownRollupAdjuster)(nil)

func (m *MinimumMarkdownRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownRollupAdjuster) Adjust(item *MarkdownRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentMarkdownRollupAdjuster struct {
	Percent float64
}

var _ MarkdownRollupStep = (*PercentMarkdownRollupAdjuster)(nil)

func (p *PercentMarkdownRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownRollupAdjuster) Adjust(item *MarkdownRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleMarkdownRollupAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownRollupStep = (*TitleMarkdownRollupAdjuster)(nil)

func (tmra *TitleMarkdownRollupAdjuster) Describe() string {
	return "by title"
}

func (tmra *TitleMarkdownRollupAdjuster) Adjust(item *MarkdownRollup, value float64) float64 {
	factor, ok := tmra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// MarkdownRollupEngine runs the markdown rollup steps in order and keeps a trace of each.
type MarkdownRollupEngine struct {
	Steps   []MarkdownRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownRollupEngine) Evaluate(item *MarkdownRollup) float64 {
	current := item.NetTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownRollupEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownRollupEngine) EvaluateAll(items []*MarkdownRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownRollupEngine() *MarkdownRollupEngine {
	return &MarkdownRollupEngine{
		Steps: []MarkdownRollupStep{
			&MinimumMarkdownRollupAdjuster{Minimum: 2.5},
			&PercentMarkdownRollupAdjuster{Percent: -7.4},
			&TitleMarkdownRollupAdjuster{
				Factors: map[string]float64{"south": 1.0, "online": 0.79, "west": 1.05},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 34849.5,
	}
}

// MarkdownRollupView how screens and exports show a markdown rollup.
type MarkdownRollupView struct {
	Code         string
	Title        string
	GraceDays    string
	LeadTimeDays string
	Name         string
	RatioText    string
	ExpiresAt    string
	StatusLabel  string
}

func ToMarkdownRollupView(item *MarkdownRollup) *MarkdownRollupView {
	return &MarkdownRollupView{
		Code:         item.Code,
		Title:        item.Title,
		GraceDays:    strconv.Itoa(item.GraceDays),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Name:         item.Name,
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownRollupViews(items []*MarkdownRollup) []*MarkdownRollupView {
	views := []*MarkdownRollupView{}
	for _, item := range items {
		views = append(views, ToMarkdownRollupView(item))
	}
	return views
}

func SumMarkdownRollupView(view *MarkdownRollupView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedLeadTimeDays) + parsedRatio, nil
}

func MergeMarkdownRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func MarkdownRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// MarkdownRollupBudgetFit counts how many amounts fit in a budget of 92708.0, in order.
func MarkdownRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92708.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
