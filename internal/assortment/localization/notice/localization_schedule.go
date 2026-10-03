package notice

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationScheduleStatus where a localization schedule is in its life cycle.
type LocalizationScheduleStatus string

const (
	LocalizationScheduleStatusPlanned    LocalizationScheduleStatus = "planned"
	LocalizationScheduleStatusScheduled  LocalizationScheduleStatus = "scheduled"
	LocalizationScheduleStatusInProgress LocalizationScheduleStatus = "in_progress"
	LocalizationScheduleStatusCompleted  LocalizationScheduleStatus = "completed"
	LocalizationScheduleStatusCancelled  LocalizationScheduleStatus = "cancelled"
)

// LocalizationSchedule is a localization schedule. Its code is unique within a tenant.
type LocalizationSchedule struct {
	Code      string
	Name      string
	ExpiresAt int
	Brand     string
	EndsAt    int
	Status    LocalizationScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationSchedule) IsTerminal() bool {
	switch l.Status {
	case LocalizationScheduleStatusCancelled:
		return true
	}
	return false
}

func (l *LocalizationSchedule) CanMoveTo(next LocalizationScheduleStatus) bool {
	switch l.Status {
	case LocalizationScheduleStatusPlanned:
		switch next {
		case LocalizationScheduleStatusScheduled, LocalizationScheduleStatusCancelled:
			return true
		}
		return false
	case LocalizationScheduleStatusScheduled:
		switch next {
		case LocalizationScheduleStatusInProgress:
			return true
		}
		return false
	case LocalizationScheduleStatusInProgress:
		return next == LocalizationScheduleStatusCancelled
	case LocalizationScheduleStatusCompleted:
		return next == LocalizationScheduleStatusCancelled
	}
	return false
}

func (l *LocalizationSchedule) MoveTo(next LocalizationScheduleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization schedule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationSchedule) Label() string {
	return fmt.Sprintf("%v %v", "localization schedule", l.Code)
}

func (l *LocalizationSchedule) ProjectedTotal() float64 {
	return math.Round((float64(l.ExpiresAt)-float64(l.EndsAt))*100) / 100
}

func (l *LocalizationSchedule) Copy() *LocalizationSchedule {
	return &LocalizationSchedule{
		Code:      l.Code,
		Name:      l.Name,
		ExpiresAt: l.ExpiresAt,
		Brand:     l.Brand,
		EndsAt:    l.EndsAt,
		Status:    l.Status,
	}
}

func (l *LocalizationSchedule) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLocalizationSchedule starts a localization schedule in status planned.
func NewLocalizationSchedule(code string, name string) *LocalizationSchedule {
	return &LocalizationSchedule{
		Code:      code,
		Name:      name,
		ExpiresAt: 0,
		Brand:     "",
		EndsAt:    0,
		Status:    LocalizationScheduleStatusPlanned,
	}
}

// LocalizationScheduleRule is a rule a localization schedule must pass. Check returns its problems, or none.
type LocalizationScheduleRule interface {
	Check(item *LocalizationSchedule) []string
}

type LocalizationScheduleAllowedBrandRule struct {
	Allowed []string
}

var _ LocalizationScheduleRule = (*LocalizationScheduleAllowedBrandRule)(nil)

func (l *LocalizationScheduleAllowedBrandRule) Check(item *LocalizationSchedule) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is expired", item.Brand)}
	}
	return []string{}
}

type LocalizationScheduleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ LocalizationScheduleRule = (*LocalizationScheduleEndsAtRangeRule)(nil)

func (l *LocalizationScheduleEndsAtRangeRule) Check(item *LocalizationSchedule) []string {
	value := item.EndsAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationScheduleCodePrefixRule struct {
	Prefix string
}

var _ LocalizationScheduleRule = (*LocalizationScheduleCodePrefixRule)(nil)

func (l *LocalizationScheduleCodePrefixRule) Check(item *LocalizationSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LocalizationScheduleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ LocalizationScheduleRule = (*LocalizationScheduleExpiresAtRangeRule)(nil)

func (l *LocalizationScheduleExpiresAtRangeRule) Check(item *LocalizationSchedule) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationScheduleRequiredBrandRule struct {
	Message string
}

var _ LocalizationScheduleRule = (*LocalizationScheduleRequiredBrandRule)(nil)

func (l *LocalizationScheduleRequiredBrandRule) Check(item *LocalizationSchedule) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationScheduleBrandLengthRule struct {
	MaxLength int
}

var _ LocalizationScheduleRule = (*LocalizationScheduleBrandLengthRule)(nil)

func (l *LocalizationScheduleBrandLengthRule) Check(item *LocalizationSchedule) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationScheduleValidator runs every rule of a localization schedule.
type LocalizationScheduleValidator struct {
	Rules []LocalizationScheduleRule
}

func (l *LocalizationScheduleValidator) Validate(item *LocalizationSchedule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationScheduleValidator) RequireValid(item *LocalizationSchedule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationScheduleValidator) ValidateAll(items []*LocalizationSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationScheduleValidator() *LocalizationScheduleValidator {
	return &LocalizationScheduleValidator{
		Rules: []LocalizationScheduleRule{
			&LocalizationScheduleAllowedBrandRule{Allowed: []string{"strict", "default"}},
			&LocalizationScheduleEndsAtRangeRule{Min: 16, Max: 16},
			&LocalizationScheduleCodePrefixRule{Prefix: "X"},
			&LocalizationScheduleExpiresAtRangeRule{Min: 16, Max: 80},
			&LocalizationScheduleRequiredBrandRule{Message: "localization schedule needs a value"},
			&LocalizationScheduleBrandLengthRule{MaxLength: 16},
		},
	}
}

// LocalizationScheduleView how screens and exports show a localization schedule.
type LocalizationScheduleView struct {
	Code        string
	Name        string
	ExpiresAt   string
	Brand       string
	EndsAt      string
	StatusLabel string
}

func ToLocalizationScheduleView(item *LocalizationSchedule) *LocalizationScheduleView {
	return &LocalizationScheduleView{
		Code:        item.Code,
		Name:        item.Name,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Brand:       item.Brand,
		EndsAt:      strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationScheduleViews(items []*LocalizationSchedule) []*LocalizationScheduleView {
	views := []*LocalizationScheduleView{}
	for _, item := range items {
		views = append(views, ToLocalizationScheduleView(item))
	}
	return views
}

func SumLocalizationScheduleView(view *LocalizationScheduleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedEndsAt), nil
}

// LocalizationScheduleReport totals of localization schedules by name.
type LocalizationScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationScheduleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationScheduleReport(title string, items []*LocalizationSchedule, clockValue clock.Clock) *LocalizationScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &LocalizationScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LocalizationScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LocalizationScheduleBudgetFit counts how many amounts fit in a budget of 15685.0, in order.
func LocalizationScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15685.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LocalizationScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func LocalizationScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
