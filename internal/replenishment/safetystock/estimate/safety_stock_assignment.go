package estimate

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

// SafetyStockAssignmentStatus where a safety stock assignment is in its life cycle.
type SafetyStockAssignmentStatus string

const (
	SafetyStockAssignmentStatusDraft     SafetyStockAssignmentStatus = "draft"
	SafetyStockAssignmentStatusPending   SafetyStockAssignmentStatus = "pending"
	SafetyStockAssignmentStatusActive    SafetyStockAssignmentStatus = "active"
	SafetyStockAssignmentStatusSuspended SafetyStockAssignmentStatus = "suspended"
	SafetyStockAssignmentStatusClosed    SafetyStockAssignmentStatus = "closed"
)

// SafetyStockAssignment is the record of a safety stock assignment and its current status.
type SafetyStockAssignment struct {
	Code      string
	Title     string
	PackSize  int
	GraceDays int
	Score     float64
	Summary   string
	Discount  float64
	Sequence  int
	Minimum   float64
	Tags      []string
	Status    SafetyStockAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockAssignment) IsTerminal() bool {
	switch s.Status {
	case SafetyStockAssignmentStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockAssignment) CanMoveTo(next SafetyStockAssignmentStatus) bool {
	switch s.Status {
	case SafetyStockAssignmentStatusDraft:
		switch next {
		case SafetyStockAssignmentStatusPending, SafetyStockAssignmentStatusSuspended:
			return true
		}
		return false
	case SafetyStockAssignmentStatusPending:
		switch next {
		case SafetyStockAssignmentStatusActive, SafetyStockAssignmentStatusSuspended:
			return true
		}
		return false
	case SafetyStockAssignmentStatusActive:
		switch next {
		case SafetyStockAssignmentStatusSuspended, SafetyStockAssignmentStatusClosed:
			return true
		}
		return false
	case SafetyStockAssignmentStatusSuspended:
		switch next {
		case SafetyStockAssignmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockAssignment) MoveTo(next SafetyStockAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockAssignment) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SafetyStockAssignment) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SafetyStockAssignment) WeightedVolume() float64 {
	return math.Round((s.Score+s.Minimum)*100) / 100
}

func (s *SafetyStockAssignment) Copy() *SafetyStockAssignment {
	return &SafetyStockAssignment{
		Code:      s.Code,
		Title:     s.Title,
		PackSize:  s.PackSize,
		GraceDays: s.GraceDays,
		Score:     s.Score,
		Summary:   s.Summary,
		Discount:  s.Discount,
		Sequence:  s.Sequence,
		Minimum:   s.Minimum,
		Tags:      s.Tags,
		Status:    s.Status,
	}
}

func (s *SafetyStockAssignment) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockAssignment starts a safety stock assignment in status draft.
func NewSafetyStockAssignment(code string, title string) *SafetyStockAssignment {
	return &SafetyStockAssignment{
		Code:      code,
		Title:     title,
		PackSize:  0,
		GraceDays: 0,
		Score:     0.0,
		Summary:   "",
		Discount:  0.0,
		Sequence:  0,
		Minimum:   0.0,
		Tags:      []string{},
		Status:    SafetyStockAssignmentStatusDraft,
	}
}

// SafetyStockAssignmentRule is a rule a safety stock assignment must pass. Check returns its problems, or
// none.
type SafetyStockAssignmentRule interface {
	Check(item *SafetyStockAssignment) []string
}

type SafetyStockAssignmentSummaryLengthRule struct {
	MaxLength int
}

var _ SafetyStockAssignmentRule = (*SafetyStockAssignmentSummaryLengthRule)(nil)

func (s *SafetyStockAssignmentSummaryLengthRule) Check(item *SafetyStockAssignment) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockAssignmentRule = (*SafetyStockAssignmentCodeLengthRule)(nil)

func (s *SafetyStockAssignmentCodeLengthRule) Check(item *SafetyStockAssignment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockAssignmentRequiredTitleRule struct {
	Message string
}

var _ SafetyStockAssignmentRule = (*SafetyStockAssignmentRequiredTitleRule)(nil)

func (s *SafetyStockAssignmentRequiredTitleRule) Check(item *SafetyStockAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockAssignmentValidator runs every rule of a safety stock assignment.
type SafetyStockAssignmentValidator struct {
	Rules []SafetyStockAssignmentRule
}

func (s *SafetyStockAssignmentValidator) Validate(item *SafetyStockAssignment) []string {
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

func (s *SafetyStockAssignmentValidator) RequireValid(item *SafetyStockAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockAssignmentValidator) ValidateAll(items []*SafetyStockAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockAssignmentValidator() *SafetyStockAssignmentValidator {
	return &SafetyStockAssignmentValidator{
		Rules: []SafetyStockAssignmentRule{
			&SafetyStockAssignmentSummaryLengthRule{MaxLength: 3600},
			&SafetyStockAssignmentCodeLengthRule{MaxLength: 3600},
			&SafetyStockAssignmentRequiredTitleRule{Message: "safety stock assignment needs an entry"},
		},
	}
}

// SafetyStockAssignmentView how screens and exports show a safety stock assignment.
type SafetyStockAssignmentView struct {
	CodeText    string
	TitleText   string
	PackSize    string
	GraceDays   string
	ScoreText   string
	Summary     string
	Discount    string
	Sequence    string
	Minimum     string
	StatusLabel string
}

func ToSafetyStockAssignmentView(item *SafetyStockAssignment) *SafetyStockAssignmentView {
	return &SafetyStockAssignmentView{
		CodeText:    item.Code,
		TitleText:   text.Truncate(item.Title, 40),
		PackSize:    strconv.Itoa(item.PackSize),
		GraceDays:   strconv.Itoa(item.GraceDays),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		Summary:     text.Truncate(item.Summary, 120),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockAssignmentViews(items []*SafetyStockAssignment) []*SafetyStockAssignmentView {
	views := []*SafetyStockAssignmentView{}
	for _, item := range items {
		views = append(views, ToSafetyStockAssignmentView(item))
	}
	return views
}

func SumSafetyStockAssignmentView(view *SafetyStockAssignmentView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedGraceDays) + parsedScore, nil
}

// SafetyStockAssignmentReport totals of safety stock assignments by title.
type SafetyStockAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockAssignmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildSafetyStockAssignmentReport(title string, items []*SafetyStockAssignment, clockValue clock.Clock) *SafetyStockAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &SafetyStockAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SafetyStockAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifySafetyStockAssignment names the band a safety stock assignment score falls in.
func ClassifySafetyStockAssignment(score float64) string {
	if score < 25.3 {
		return "low"
	}
	if score < 56.6 {
		return "watch"
	}
	if score < 74.4 {
		return "medium"
	}
	return "ok"
}
