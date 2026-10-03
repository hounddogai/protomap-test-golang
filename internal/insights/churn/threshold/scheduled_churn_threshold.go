// Package threshold holds the scheduled churn threshold records of insights's churn work, and the rules,
// stores, and calculations around them.
package threshold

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

// ScheduledChurnThresholdStatus where a scheduled churn threshold is in its life cycle.
type ScheduledChurnThresholdStatus string

const (
	ScheduledChurnThresholdStatusPlanned    ScheduledChurnThresholdStatus = "planned"
	ScheduledChurnThresholdStatusScheduled  ScheduledChurnThresholdStatus = "scheduled"
	ScheduledChurnThresholdStatusInProgress ScheduledChurnThresholdStatus = "in_progress"
	ScheduledChurnThresholdStatusCompleted  ScheduledChurnThresholdStatus = "completed"
	ScheduledChurnThresholdStatusCancelled  ScheduledChurnThresholdStatus = "cancelled"
)

// ScheduledChurnThreshold is a scheduled churn threshold. Its code is unique within a tenant.
type ScheduledChurnThreshold struct {
	Code     string
	Name     string
	Archived bool
	Brand    string
	Timezone string
	Score    float64
	Ceiling  float64
	Title    string
	Approved bool
	Retries  int
	Phone    string
	Status   ScheduledChurnThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledChurnThreshold) IsTerminal() bool {
	switch s.Status {
	case ScheduledChurnThresholdStatusCancelled:
		return true
	}
	return false
}

func (s *ScheduledChurnThreshold) CanMoveTo(next ScheduledChurnThresholdStatus) bool {
	switch s.Status {
	case ScheduledChurnThresholdStatusPlanned:
		return next == ScheduledChurnThresholdStatusCompleted
	case ScheduledChurnThresholdStatusScheduled:
		switch next {
		case ScheduledChurnThresholdStatusCancelled:
			return true
		}
		return false
	case ScheduledChurnThresholdStatusInProgress:
		return next == ScheduledChurnThresholdStatusCompleted
	case ScheduledChurnThresholdStatusCompleted:
		return next == ScheduledChurnThresholdStatusCancelled
	}
	return false
}

func (s *ScheduledChurnThreshold) MoveTo(next ScheduledChurnThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled churn threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledChurnThreshold) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScheduledChurnThreshold) WeightedExposure() float64 {
	return math.Round((float64(s.Retries)-s.Ceiling)*100) / 100
}

func (s *ScheduledChurnThreshold) Copy() *ScheduledChurnThreshold {
	return &ScheduledChurnThreshold{
		Code:     s.Code,
		Name:     s.Name,
		Archived: s.Archived,
		Brand:    s.Brand,
		Timezone: s.Timezone,
		Score:    s.Score,
		Ceiling:  s.Ceiling,
		Title:    s.Title,
		Approved: s.Approved,
		Retries:  s.Retries,
		Phone:    s.Phone,
		Status:   s.Status,
	}
}

func (s *ScheduledChurnThreshold) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledChurnThreshold starts a scheduled churn threshold in status planned.
func NewScheduledChurnThreshold(code string, name string) *ScheduledChurnThreshold {
	return &ScheduledChurnThreshold{
		Code:     code,
		Name:     name,
		Archived: false,
		Brand:    "",
		Timezone: "",
		Score:    0.0,
		Ceiling:  0.0,
		Title:    "",
		Approved: false,
		Retries:  0,
		Phone:    "",
		Status:   ScheduledChurnThresholdStatusPlanned,
	}
}

// ScheduledChurnThresholdRule is a rule a scheduled churn threshold must pass. Check returns its problems, or
// none.
type ScheduledChurnThresholdRule interface {
	Check(item *ScheduledChurnThreshold) []string
}

type ScheduledChurnThresholdRequiredNameRule struct {
	Message string
}

var _ ScheduledChurnThresholdRule = (*ScheduledChurnThresholdRequiredNameRule)(nil)

func (s *ScheduledChurnThresholdRequiredNameRule) Check(item *ScheduledChurnThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChurnThresholdCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledChurnThresholdRule = (*ScheduledChurnThresholdCeilingRangeRule)(nil)

func (s *ScheduledChurnThresholdCeilingRangeRule) Check(item *ScheduledChurnThreshold) []string {
	value := item.Ceiling
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledChurnThresholdArchivedGuardRule struct {
	Limit float64
}

var _ ScheduledChurnThresholdRule = (*ScheduledChurnThresholdArchivedGuardRule)(nil)

func (s *ScheduledChurnThresholdArchivedGuardRule) Check(item *ScheduledChurnThreshold) []string {
	if item.Archived && item.Score > s.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while archived", item.Score, s.Limit)}
	}
	return []string{}
}

// ScheduledChurnThresholdValidator runs every rule of a scheduled churn threshold.
type ScheduledChurnThresholdValidator struct {
	Rules []ScheduledChurnThresholdRule
}

func (s *ScheduledChurnThresholdValidator) Validate(item *ScheduledChurnThreshold) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScheduledChurnThresholdValidator) RequireValid(item *ScheduledChurnThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledChurnThresholdValidator) ValidateAll(items []*ScheduledChurnThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledChurnThresholdValidator() *ScheduledChurnThresholdValidator {
	return &ScheduledChurnThresholdValidator{
		Rules: []ScheduledChurnThresholdRule{
			&ScheduledChurnThresholdRequiredNameRule{Message: "scheduled churn threshold needs this field"},
			&ScheduledChurnThresholdCeilingRangeRule{Min: 4.8, Max: 4346.8},
			&ScheduledChurnThresholdArchivedGuardRule{Limit: 3.8},
		},
	}
}

// ScheduledChurnThresholdView how screens and exports show a scheduled churn threshold.
type ScheduledChurnThresholdView struct {
	CodeText     string
	NameText     string
	ArchivedText string
	Brand        string
	TimezoneText string
	Score        string
	Ceiling      string
	TitleText    string
	Approved     string
	RetriesText  string
	PhoneText    string
	StatusLabel  string
}

func ToScheduledChurnThresholdView(item *ScheduledChurnThreshold) *ScheduledChurnThresholdView {
	return &ScheduledChurnThresholdView{
		CodeText:     item.Code,
		NameText:     text.Truncate(item.Name, 120),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Brand:        item.Brand,
		TimezoneText: item.Timezone,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		TitleText:    item.Title,
		Approved:     fmt.Sprintf("%v", item.Approved),
		RetriesText:  strconv.Itoa(item.Retries),
		PhoneText:    item.Phone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledChurnThresholdViews(items []*ScheduledChurnThreshold) []*ScheduledChurnThresholdView {
	views := []*ScheduledChurnThresholdView{}
	for _, item := range items {
		views = append(views, ToScheduledChurnThresholdView(item))
	}
	return views
}

func SumScheduledChurnThresholdView(view *ScheduledChurnThresholdView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedScore + parsedCeiling + float64(parsedRetries), nil
}

// ScheduledChurnThresholdReport totals of scheduled churn thresholds by name.
type ScheduledChurnThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledChurnThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledChurnThresholdReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildScheduledChurnThresholdReport(title string, items []*ScheduledChurnThreshold, clockValue clock.Clock) *ScheduledChurnThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &ScheduledChurnThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledChurnThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func ScheduledChurnThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
