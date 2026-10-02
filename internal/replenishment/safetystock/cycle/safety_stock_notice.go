package cycle

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockNoticeStatus where a safety stock notice is in its life cycle.
type SafetyStockNoticeStatus string

const (
	SafetyStockNoticeStatusPlanned    SafetyStockNoticeStatus = "planned"
	SafetyStockNoticeStatusScheduled  SafetyStockNoticeStatus = "scheduled"
	SafetyStockNoticeStatusInProgress SafetyStockNoticeStatus = "in_progress"
	SafetyStockNoticeStatusCompleted  SafetyStockNoticeStatus = "completed"
	SafetyStockNoticeStatusCancelled  SafetyStockNoticeStatus = "cancelled"
)

// SafetyStockNotice is a safety stock notice. Its code is unique within a tenant.
type SafetyStockNotice struct {
	Code     string
	Label    string
	Approved bool
	Score    float64
	Aisle    string
	Reviewer string
	StoreID  string
	Status   SafetyStockNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockNotice) IsTerminal() bool {
	switch s.Status {
	case SafetyStockNoticeStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockNotice) CanMoveTo(next SafetyStockNoticeStatus) bool {
	switch s.Status {
	case SafetyStockNoticeStatusPlanned:
		switch next {
		case SafetyStockNoticeStatusScheduled, SafetyStockNoticeStatusInProgress:
			return true
		}
		return false
	case SafetyStockNoticeStatusScheduled:
		return next == SafetyStockNoticeStatusCompleted || next == SafetyStockNoticeStatusCancelled
	case SafetyStockNoticeStatusInProgress:
		return next == SafetyStockNoticeStatusCancelled
	case SafetyStockNoticeStatusCompleted:
		return next == SafetyStockNoticeStatusCancelled
	}
	return false
}

func (s *SafetyStockNotice) MoveTo(next SafetyStockNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockNotice) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SafetyStockNotice) MeasuredValue() float64 {
	return s.Score
}

func (s *SafetyStockNotice) Copy() *SafetyStockNotice {
	return &SafetyStockNotice{
		Code:     s.Code,
		Label:    s.Label,
		Approved: s.Approved,
		Score:    s.Score,
		Aisle:    s.Aisle,
		Reviewer: s.Reviewer,
		StoreID:  s.StoreID,
		Status:   s.Status,
	}
}

func (s *SafetyStockNotice) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockNotice starts a safety stock notice in status planned.
func NewSafetyStockNotice(code string, label string) *SafetyStockNotice {
	return &SafetyStockNotice{
		Code:     code,
		Label:    label,
		Approved: false,
		Score:    0.0,
		Aisle:    "",
		Reviewer: "",
		StoreID:  "",
		Status:   SafetyStockNoticeStatusPlanned,
	}
}

// SafetyStockNoticeRule is a rule a safety stock notice must pass. Check returns its problems, or none.
type SafetyStockNoticeRule interface {
	Check(item *SafetyStockNotice) []string
}

type SafetyStockNoticeRequiredAisleRule struct {
	Message string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeRequiredAisleRule)(nil)

func (s *SafetyStockNoticeRequiredAisleRule) Check(item *SafetyStockNotice) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockNoticeCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeCodePrefixRule)(nil)

func (s *SafetyStockNoticeCodePrefixRule) Check(item *SafetyStockNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockNoticeRequiredReviewerRule struct {
	Message string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeRequiredReviewerRule)(nil)

func (s *SafetyStockNoticeRequiredReviewerRule) Check(item *SafetyStockNotice) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockNoticeAllowedLabelRule struct {
	Allowed []string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeAllowedLabelRule)(nil)

func (s *SafetyStockNoticeAllowedLabelRule) Check(item *SafetyStockNotice) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type SafetyStockNoticeRequiredCodeRule struct {
	Message string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeRequiredCodeRule)(nil)

func (s *SafetyStockNoticeRequiredCodeRule) Check(item *SafetyStockNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockNoticeRequiredLabelRule struct {
	Message string
}

var _ SafetyStockNoticeRule = (*SafetyStockNoticeRequiredLabelRule)(nil)

func (s *SafetyStockNoticeRequiredLabelRule) Check(item *SafetyStockNotice) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockNoticeValidator runs every rule of a safety stock notice.
type SafetyStockNoticeValidator struct {
	Rules []SafetyStockNoticeRule
}

func (s *SafetyStockNoticeValidator) Validate(item *SafetyStockNotice) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockNoticeValidator) RequireValid(item *SafetyStockNotice) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockNoticeValidator) ValidateAll(items []*SafetyStockNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockNoticeValidator() *SafetyStockNoticeValidator {
	return &SafetyStockNoticeValidator{
		Rules: []SafetyStockNoticeRule{
			&SafetyStockNoticeRequiredAisleRule{Message: "safety stock notice needs an entry"},
			&SafetyStockNoticeCodePrefixRule{Prefix: "OPS"},
			&SafetyStockNoticeRequiredReviewerRule{Message: "safety stock notice needs a value"},
			&SafetyStockNoticeAllowedLabelRule{Allowed: []string{"rolling"}},
			&SafetyStockNoticeRequiredCodeRule{Message: "safety stock notice needs a value"},
			&SafetyStockNoticeRequiredLabelRule{Message: "safety stock notice needs a value"},
		},
	}
}

// SafetyStockNoticeStep is one step of the safety stock notice calculation.
type SafetyStockNoticeStep interface {
	Describe() string
	Adjust(item *SafetyStockNotice, value float64) float64
}

type RoundingSafetyStockNoticeAdjuster struct {
	Step float64
}

var _ SafetyStockNoticeStep = (*RoundingSafetyStockNoticeAdjuster)(nil)

func (r *RoundingSafetyStockNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockNoticeAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SafetyStockNoticeScoreOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockNoticeStep = (*SafetyStockNoticeScoreOffsetAdjuster)(nil)

func (s *SafetyStockNoticeScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *SafetyStockNoticeScoreOffsetAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	return value + item.Score*s.Weight
}

type MinimumSafetyStockNoticeAdjuster struct {
	Minimum float64
}

var _ SafetyStockNoticeStep = (*MinimumSafetyStockNoticeAdjuster)(nil)

func (m *MinimumSafetyStockNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockNoticeAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapSafetyStockNoticeAdjuster struct {
	Cap float64
}

var _ SafetyStockNoticeStep = (*CapSafetyStockNoticeAdjuster)(nil)

func (c *CapSafetyStockNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockNoticeAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	return min(value, c.Cap)
}

type LabelSafetyStockNoticeAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockNoticeStep = (*LabelSafetyStockNoticeAdjuster)(nil)

func (l *LabelSafetyStockNoticeAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSafetyStockNoticeAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSafetyStockNoticeAdjuster struct {
	Percent float64
}

var _ SafetyStockNoticeStep = (*PercentSafetyStockNoticeAdjuster)(nil)

func (p *PercentSafetyStockNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockNoticeAdjuster) Adjust(item *SafetyStockNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SafetyStockNoticeEngine runs the safety stock notice steps in order and keeps a trace of each.
type SafetyStockNoticeEngine struct {
	Steps   []SafetyStockNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockNoticeEngine) Price(item *SafetyStockNotice) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockNoticeEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockNoticeEngine) EvaluateAll(items []*SafetyStockNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSafetyStockNoticeEngine() *SafetyStockNoticeEngine {
	return &SafetyStockNoticeEngine{
		Steps: []SafetyStockNoticeStep{
			&RoundingSafetyStockNoticeAdjuster{Step: 5.0},
			&SafetyStockNoticeScoreOffsetAdjuster{Weight: 0.64},
			&MinimumSafetyStockNoticeAdjuster{Minimum: 39.7},
			&CapSafetyStockNoticeAdjuster{Cap: 44666.0},
			&LabelSafetyStockNoticeAdjuster{
				Factors: map[string]float64{"online": 0.98, "east": 0.9, "central": 0.95},
			},
			&PercentSafetyStockNoticeAdjuster{Percent: 24.4},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 9203.4,
	}
}

// SafetyStockNoticeReport totals of safety stock notices by label.
type SafetyStockNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockNoticeReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockNoticeReport(title string, items []*SafetyStockNotice, clockValue clock.Clock) *SafetyStockNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SafetyStockNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSafetyStockNotice runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockNotice() int {
	policy := retry.DefaultPolicy("safety-stock-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SafetyStockNoticeBudgetFit counts how many amounts fit in a budget of 7821.0, in order.
func SafetyStockNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7821.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SafetyStockNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SafetyStockNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
