package draft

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

// ScheduledJournalScheduleStatus where a scheduled journal schedule is in its life cycle.
type ScheduledJournalScheduleStatus string

const (
	ScheduledJournalScheduleStatusPlanned    ScheduledJournalScheduleStatus = "planned"
	ScheduledJournalScheduleStatusScheduled  ScheduledJournalScheduleStatus = "scheduled"
	ScheduledJournalScheduleStatusInProgress ScheduledJournalScheduleStatus = "in_progress"
	ScheduledJournalScheduleStatusCompleted  ScheduledJournalScheduleStatus = "completed"
	ScheduledJournalScheduleStatusCancelled  ScheduledJournalScheduleStatus = "cancelled"
)

// ScheduledJournalSchedule is a scheduled journal schedule as the journal team keeps it.
type ScheduledJournalSchedule struct {
	Code         string
	Label        string
	ShelfCode    string
	ReorderPoint int
	Title        string
	Revision     int
	UnitPrice    float64
	MarginRate   float64
	Archived     bool
	Priority     int
	Status       ScheduledJournalScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledJournalSchedule) IsTerminal() bool {
	switch s.Status {
	case ScheduledJournalScheduleStatusCancelled:
		return true
	}
	return false
}

func (s *ScheduledJournalSchedule) CanMoveTo(next ScheduledJournalScheduleStatus) bool {
	switch s.Status {
	case ScheduledJournalScheduleStatusPlanned:
		return next == ScheduledJournalScheduleStatusScheduled || next == ScheduledJournalScheduleStatusCancelled
	case ScheduledJournalScheduleStatusScheduled:
		return next == ScheduledJournalScheduleStatusCompleted || next == ScheduledJournalScheduleStatusCancelled
	case ScheduledJournalScheduleStatusInProgress:
		return next == ScheduledJournalScheduleStatusCancelled
	case ScheduledJournalScheduleStatusCompleted:
		return next == ScheduledJournalScheduleStatusCancelled
	}
	return false
}

func (s *ScheduledJournalSchedule) MoveTo(next ScheduledJournalScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled journal schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ScheduledJournalSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScheduledJournalSchedule) ProjectedTotal() float64 {
	return math.Round((s.MarginRate+float64(s.ReorderPoint))*100) / 100
}

func (s *ScheduledJournalSchedule) Copy() *ScheduledJournalSchedule {
	return &ScheduledJournalSchedule{
		Code:         s.Code,
		Label:        s.Label,
		ShelfCode:    s.ShelfCode,
		ReorderPoint: s.ReorderPoint,
		Title:        s.Title,
		Revision:     s.Revision,
		UnitPrice:    s.UnitPrice,
		MarginRate:   s.MarginRate,
		Archived:     s.Archived,
		Priority:     s.Priority,
		Status:       s.Status,
	}
}

func (s *ScheduledJournalSchedule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledJournalSchedule starts a scheduled journal schedule in status planned.
func NewScheduledJournalSchedule(code string, label string) *ScheduledJournalSchedule {
	return &ScheduledJournalSchedule{
		Code:         code,
		Label:        label,
		ShelfCode:    "",
		ReorderPoint: 0,
		Title:        "",
		Revision:     0,
		UnitPrice:    0.0,
		MarginRate:   0.0,
		Archived:     false,
		Priority:     0,
		Status:       ScheduledJournalScheduleStatusPlanned,
	}
}

// ScheduledJournalScheduleRule is a rule a scheduled journal schedule must pass. Check returns its problems,
// or none.
type ScheduledJournalScheduleRule interface {
	Check(item *ScheduledJournalSchedule) []string
}

type ScheduledJournalScheduleArchivedGuardRule struct {
	Limit int
}

var _ ScheduledJournalScheduleRule = (*ScheduledJournalScheduleArchivedGuardRule)(nil)

func (s *ScheduledJournalScheduleArchivedGuardRule) Check(item *ScheduledJournalSchedule) []string {
	if item.Archived && item.ReorderPoint > s.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while archived", item.ReorderPoint, s.Limit)}
	}
	return []string{}
}

type ScheduledJournalScheduleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledJournalScheduleRule = (*ScheduledJournalScheduleUnitPriceRangeRule)(nil)

func (s *ScheduledJournalScheduleUnitPriceRangeRule) Check(item *ScheduledJournalSchedule) []string {
	value := item.UnitPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledJournalScheduleCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledJournalScheduleRule = (*ScheduledJournalScheduleCodeLengthRule)(nil)

func (s *ScheduledJournalScheduleCodeLengthRule) Check(item *ScheduledJournalSchedule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledJournalScheduleValidator runs every rule of a scheduled journal schedule.
type ScheduledJournalScheduleValidator struct {
	Rules []ScheduledJournalScheduleRule
}

func (s *ScheduledJournalScheduleValidator) Validate(item *ScheduledJournalSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledJournalScheduleValidator) RequireValid(item *ScheduledJournalSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledJournalScheduleValidator) ValidateAll(items []*ScheduledJournalSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledJournalScheduleValidator() *ScheduledJournalScheduleValidator {
	return &ScheduledJournalScheduleValidator{
		Rules: []ScheduledJournalScheduleRule{
			&ScheduledJournalScheduleArchivedGuardRule{Limit: 64},
			&ScheduledJournalScheduleUnitPriceRangeRule{Min: 8.2, Max: 2486.5},
			&ScheduledJournalScheduleCodeLengthRule{MaxLength: 64},
		},
	}
}

// ScheduledJournalScheduleView how screens and exports show a scheduled journal schedule.
type ScheduledJournalScheduleView struct {
	Code             string
	Label            string
	ShelfCodeText    string
	ReorderPointText string
	TitleText        string
	Revision         string
	UnitPrice        string
	MarginRateText   string
	Archived         string
	Priority         string
	StatusLabel      string
}

func ToScheduledJournalScheduleView(item *ScheduledJournalSchedule) *ScheduledJournalScheduleView {
	return &ScheduledJournalScheduleView{
		Code:             item.Code,
		Label:            text.Truncate(item.Label, 64),
		ShelfCodeText:    text.Truncate(item.ShelfCode, 80),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		TitleText:        item.Title,
		Revision:         strconv.Itoa(item.Revision),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		MarginRateText:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Archived:         fmt.Sprintf("%v", item.Archived),
		Priority:         strconv.Itoa(item.Priority),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledJournalScheduleViews(items []*ScheduledJournalSchedule) []*ScheduledJournalScheduleView {
	views := []*ScheduledJournalScheduleView{}
	for _, item := range items {
		views = append(views, ToScheduledJournalScheduleView(item))
	}
	return views
}

func SumScheduledJournalScheduleView(view *ScheduledJournalScheduleView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedRevision) + parsedUnitPrice, nil
}

// ScheduledJournalScheduleReport totals of scheduled journal schedules by label.
type ScheduledJournalScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledJournalScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledJournalScheduleReport) Render() string {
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

func BuildScheduledJournalScheduleReport(title string, items []*ScheduledJournalSchedule, clockValue clock.Clock) *ScheduledJournalScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &ScheduledJournalScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeScheduledJournalSchedule runs the default retry policy against a probe that succeeds late.
func ProbeScheduledJournalSchedule() int {
	policy := retry.DefaultPolicy("scheduled-journal-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScheduledJournalScheduleBudgetFit counts how many amounts fit in a budget of 36709.0, in order.
func ScheduledJournalScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36709.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyScheduledJournalSchedule names the band a scheduled journal schedule score falls in.
func ClassifyScheduledJournalSchedule(score float64) string {
	if score < 21.0 {
		return "low"
	}
	if score < 54.0 {
		return "minimal"
	}
	if score < 63.1 {
		return "medium"
	}
	if score < 88.5 {
		return "high"
	}
	return "critical"
}

func ScheduledJournalScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
