package basketadjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedBasketScheduleStatus where a batched basket schedule is in its life cycle.
type BatchedBasketScheduleStatus string

const (
	BatchedBasketScheduleStatusDraft     BatchedBasketScheduleStatus = "draft"
	BatchedBasketScheduleStatusPending   BatchedBasketScheduleStatus = "pending"
	BatchedBasketScheduleStatusActive    BatchedBasketScheduleStatus = "active"
	BatchedBasketScheduleStatusSuspended BatchedBasketScheduleStatus = "suspended"
	BatchedBasketScheduleStatusClosed    BatchedBasketScheduleStatus = "closed"
)

// BatchedBasketSchedule is a batched basket schedule. Its code is unique within a tenant.
type BatchedBasketSchedule struct {
	Code         string
	Title        string
	Margin       float64
	LeadTimeDays int
	GraceDays    int
	Capacity     int
	Cost         float64
	BatchSize    int
	Status       BatchedBasketScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedBasketSchedule) IsTerminal() bool {
	switch b.Status {
	case BatchedBasketScheduleStatusClosed:
		return true
	}
	return false
}

func (b *BatchedBasketSchedule) CanMoveTo(next BatchedBasketScheduleStatus) bool {
	switch b.Status {
	case BatchedBasketScheduleStatusDraft:
		return next == BatchedBasketScheduleStatusPending || next == BatchedBasketScheduleStatusClosed
	case BatchedBasketScheduleStatusPending:
		return next == BatchedBasketScheduleStatusSuspended || next == BatchedBasketScheduleStatusClosed
	case BatchedBasketScheduleStatusActive:
		switch next {
		case BatchedBasketScheduleStatusSuspended:
			return true
		}
		return false
	case BatchedBasketScheduleStatusSuspended:
		switch next {
		case BatchedBasketScheduleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedBasketSchedule) MoveTo(next BatchedBasketScheduleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched basket schedule %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedBasketSchedule) Label() string {
	return fmt.Sprintf("%v %v", "batched basket schedule", b.Code)
}

func (b *BatchedBasketSchedule) NetTotal() float64 {
	return math.Round((float64(b.BatchSize)-b.Cost)*100) / 100
}

func (b *BatchedBasketSchedule) Copy() *BatchedBasketSchedule {
	return &BatchedBasketSchedule{
		Code:         b.Code,
		Title:        b.Title,
		Margin:       b.Margin,
		LeadTimeDays: b.LeadTimeDays,
		GraceDays:    b.GraceDays,
		Capacity:     b.Capacity,
		Cost:         b.Cost,
		BatchSize:    b.BatchSize,
		Status:       b.Status,
	}
}

func (b *BatchedBasketSchedule) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedBasketSchedule starts a batched basket schedule in status draft.
func NewBatchedBasketSchedule(code string, title string) *BatchedBasketSchedule {
	return &BatchedBasketSchedule{
		Code:         code,
		Title:        title,
		Margin:       0.0,
		LeadTimeDays: 0,
		GraceDays:    0,
		Capacity:     0,
		Cost:         0.0,
		BatchSize:    0,
		Status:       BatchedBasketScheduleStatusDraft,
	}
}

// BatchedBasketScheduleRule is a rule a batched basket schedule must pass. Check returns its problems, or
// none.
type BatchedBasketScheduleRule interface {
	Check(item *BatchedBasketSchedule) []string
}

type BatchedBasketScheduleRequiredCodeRule struct {
	Message string
}

var _ BatchedBasketScheduleRule = (*BatchedBasketScheduleRequiredCodeRule)(nil)

func (b *BatchedBasketScheduleRequiredCodeRule) Check(item *BatchedBasketSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedBasketScheduleCapacityRangeRule struct {
	Min int
	Max int
}

var _ BatchedBasketScheduleRule = (*BatchedBasketScheduleCapacityRangeRule)(nil)

func (b *BatchedBasketScheduleCapacityRangeRule) Check(item *BatchedBasketSchedule) []string {
	value := item.Capacity
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedBasketScheduleTitleLengthRule struct {
	MaxLength int
}

var _ BatchedBasketScheduleRule = (*BatchedBasketScheduleTitleLengthRule)(nil)

func (b *BatchedBasketScheduleTitleLengthRule) Check(item *BatchedBasketSchedule) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedBasketScheduleLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ BatchedBasketScheduleRule = (*BatchedBasketScheduleLeadTimeDaysRangeRule)(nil)

func (b *BatchedBasketScheduleLeadTimeDaysRangeRule) Check(item *BatchedBasketSchedule) []string {
	value := item.LeadTimeDays
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedBasketScheduleCodePrefixRule struct {
	Prefix string
}

var _ BatchedBasketScheduleRule = (*BatchedBasketScheduleCodePrefixRule)(nil)

func (b *BatchedBasketScheduleCodePrefixRule) Check(item *BatchedBasketSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedBasketScheduleValidator runs every rule of a batched basket schedule.
type BatchedBasketScheduleValidator struct {
	Rules []BatchedBasketScheduleRule
}

func (b *BatchedBasketScheduleValidator) Validate(item *BatchedBasketSchedule) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedBasketScheduleValidator) RequireValid(item *BatchedBasketSchedule) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedBasketScheduleValidator) ValidateAll(items []*BatchedBasketSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedBasketScheduleValidator() *BatchedBasketScheduleValidator {
	return &BatchedBasketScheduleValidator{
		Rules: []BatchedBasketScheduleRule{
			&BatchedBasketScheduleRequiredCodeRule{Message: "batched basket schedule needs this field"},
			&BatchedBasketScheduleCapacityRangeRule{Min: 64, Max: 86400},
			&BatchedBasketScheduleTitleLengthRule{MaxLength: 16},
			&BatchedBasketScheduleLeadTimeDaysRangeRule{Min: 3600, Max: 3600},
			&BatchedBasketScheduleCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// BatchedBasketScheduleAdjuster is one step of the batched basket schedule calculation.
type BatchedBasketScheduleAdjuster interface {
	Describe() string
	Adjust(item *BatchedBasketSchedule, value float64) float64
}

type RoundingBatchedBasketScheduleAdjuster struct {
	Step float64
}

var _ BatchedBasketScheduleAdjuster = (*RoundingBatchedBasketScheduleAdjuster)(nil)

func (r *RoundingBatchedBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedBasketScheduleAdjuster) Adjust(item *BatchedBasketSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleBatchedBasketScheduleAdjuster struct {
	Factors map[string]float64
}

var _ BatchedBasketScheduleAdjuster = (*TitleBatchedBasketScheduleAdjuster)(nil)

func (tbbsa *TitleBatchedBasketScheduleAdjuster) Describe() string {
	return "by title"
}

func (tbbsa *TitleBatchedBasketScheduleAdjuster) Adjust(item *BatchedBasketSchedule, value float64) float64 {
	factor, ok := tbbsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumBatchedBasketScheduleAdjuster struct {
	Minimum float64
}

var _ BatchedBasketScheduleAdjuster = (*MinimumBatchedBasketScheduleAdjuster)(nil)

func (m *MinimumBatchedBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedBasketScheduleAdjuster) Adjust(item *BatchedBasketSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapBatchedBasketScheduleAdjuster struct {
	Cap float64
}

var _ BatchedBasketScheduleAdjuster = (*CapBatchedBasketScheduleAdjuster)(nil)

func (c *CapBatchedBasketScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedBasketScheduleAdjuster) Adjust(item *BatchedBasketSchedule, value float64) float64 {
	return min(value, c.Cap)
}

// BatchedBasketScheduleEngine runs the batched basket schedule steps in order and keeps a trace of each.
type BatchedBasketScheduleEngine struct {
	Steps   []BatchedBasketScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedBasketScheduleEngine) Run(item *BatchedBasketSchedule) float64 {
	current := item.NetTotal()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedBasketScheduleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedBasketScheduleEngine) EvaluateAll(items []*BatchedBasketSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedBasketScheduleEngine() *BatchedBasketScheduleEngine {
	return &BatchedBasketScheduleEngine{
		Steps: []BatchedBasketScheduleAdjuster{
			&RoundingBatchedBasketScheduleAdjuster{Step: 0.1},
			&TitleBatchedBasketScheduleAdjuster{
				Factors: map[string]float64{"online": 1.08, "west": 0.91, "north": 1.04},
			},
			&MinimumBatchedBasketScheduleAdjuster{Minimum: 1.5},
			&CapBatchedBasketScheduleAdjuster{Cap: 9200.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 35011.1,
	}
}

// BatchedBasketScheduleReport totals of batched basket schedules by title.
type BatchedBasketScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedBasketScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedBasketScheduleReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedBasketScheduleReport(title string, items []*BatchedBasketSchedule, clockValue clock.Clock) *BatchedBasketScheduleReport {
	groups := collections.GroupBy(items, func(entry *BatchedBasketSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedBasketSchedule) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedBasketScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyBatchedBasketSchedule names the band a batched basket schedule score falls in.
func ClassifyBatchedBasketSchedule(score float64) string {
	if score < 35.1 {
		return "medium"
	}
	if score < 52.2 {
		return "elevated"
	}
	if score < 99.8 {
		return "low"
	}
	return "minimal"
}

// NormalizeBatchedBasketScheduleCode puts a batched basket schedule code in its canonical BBS- form.
func NormalizeBatchedBasketScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBS-") {
		return clean
	}
	return fmt.Sprintf("BBS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedBasketScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
