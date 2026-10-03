package rollup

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

// ListingQualityAssignmentStatus where a listing quality assignment is in its life cycle.
type ListingQualityAssignmentStatus string

const (
	ListingQualityAssignmentStatusIdle     ListingQualityAssignmentStatus = "idle"
	ListingQualityAssignmentStatusWarming  ListingQualityAssignmentStatus = "warming"
	ListingQualityAssignmentStatusReady    ListingQualityAssignmentStatus = "ready"
	ListingQualityAssignmentStatusDraining ListingQualityAssignmentStatus = "draining"
	ListingQualityAssignmentStatusStopped  ListingQualityAssignmentStatus = "stopped"
)

// ListingQualityAssignment is a listing quality assignment. Its code is unique within a tenant.
type ListingQualityAssignment struct {
	Code            string
	Title           string
	Unit            string
	GraceDays       int
	Minimum         float64
	DiscountRate    float64
	DurationMinutes int
	Source          string
	Ratio           float64
	Sequence        int
	Status          ListingQualityAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityAssignment) IsTerminal() bool {
	switch l.Status {
	case ListingQualityAssignmentStatusStopped:
		return true
	}
	return false
}

func (l *ListingQualityAssignment) CanMoveTo(next ListingQualityAssignmentStatus) bool {
	switch l.Status {
	case ListingQualityAssignmentStatusIdle:
		return next == ListingQualityAssignmentStatusStopped
	case ListingQualityAssignmentStatusWarming:
		return next == ListingQualityAssignmentStatusReady || next == ListingQualityAssignmentStatusDraining
	case ListingQualityAssignmentStatusReady:
		switch next {
		case ListingQualityAssignmentStatusDraining:
			return true
		}
		return false
	case ListingQualityAssignmentStatusDraining:
		return next == ListingQualityAssignmentStatusStopped
	}
	return false
}

func (l *ListingQualityAssignment) MoveTo(next ListingQualityAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityAssignment) Label() string {
	return fmt.Sprintf("%v %v", "listing quality assignment", l.Code)
}

func (l *ListingQualityAssignment) WeightedLoad() float64 {
	return math.Round((float64(l.GraceDays)-float64(l.Sequence))*100) / 100
}

func (l *ListingQualityAssignment) Copy() *ListingQualityAssignment {
	return &ListingQualityAssignment{
		Code:            l.Code,
		Title:           l.Title,
		Unit:            l.Unit,
		GraceDays:       l.GraceDays,
		Minimum:         l.Minimum,
		DiscountRate:    l.DiscountRate,
		DurationMinutes: l.DurationMinutes,
		Source:          l.Source,
		Ratio:           l.Ratio,
		Sequence:        l.Sequence,
		Status:          l.Status,
	}
}

func (l *ListingQualityAssignment) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewListingQualityAssignment starts a listing quality assignment in status idle.
func NewListingQualityAssignment(code string, title string) *ListingQualityAssignment {
	return &ListingQualityAssignment{
		Code:            code,
		Title:           title,
		Unit:            "",
		GraceDays:       0,
		Minimum:         0.0,
		DiscountRate:    0.0,
		DurationMinutes: 0,
		Source:          "",
		Ratio:           0.0,
		Sequence:        0,
		Status:          ListingQualityAssignmentStatusIdle,
	}
}

// ListingQualityAssignmentRule is a rule a listing quality assignment must pass. Check returns its problems,
// or none.
type ListingQualityAssignmentRule interface {
	Check(item *ListingQualityAssignment) []string
}

type ListingQualityAssignmentCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityAssignmentRule = (*ListingQualityAssignmentCodePrefixRule)(nil)

func (l *ListingQualityAssignmentCodePrefixRule) Check(item *ListingQualityAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityAssignmentRequiredTitleRule struct {
	Message string
}

var _ ListingQualityAssignmentRule = (*ListingQualityAssignmentRequiredTitleRule)(nil)

func (l *ListingQualityAssignmentRequiredTitleRule) Check(item *ListingQualityAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityAssignmentUnitLengthRule struct {
	MaxLength int
}

var _ ListingQualityAssignmentRule = (*ListingQualityAssignmentUnitLengthRule)(nil)

func (l *ListingQualityAssignmentUnitLengthRule) Check(item *ListingQualityAssignment) []string {
	size := len(item.Unit)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityAssignmentRule = (*ListingQualityAssignmentCodeLengthRule)(nil)

func (l *ListingQualityAssignmentCodeLengthRule) Check(item *ListingQualityAssignment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityAssignmentValidator runs every rule of a listing quality assignment.
type ListingQualityAssignmentValidator struct {
	Rules []ListingQualityAssignmentRule
}

func (l *ListingQualityAssignmentValidator) Validate(item *ListingQualityAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityAssignmentValidator) RequireValid(item *ListingQualityAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityAssignmentValidator) ValidateAll(items []*ListingQualityAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityAssignmentValidator() *ListingQualityAssignmentValidator {
	return &ListingQualityAssignmentValidator{
		Rules: []ListingQualityAssignmentRule{
			&ListingQualityAssignmentCodePrefixRule{Prefix: "ACM"},
			&ListingQualityAssignmentRequiredTitleRule{Message: "listing quality assignment needs a value"},
			&ListingQualityAssignmentUnitLengthRule{MaxLength: 120},
			&ListingQualityAssignmentCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ListingQualityAssignmentView how screens and exports show a listing quality assignment.
type ListingQualityAssignmentView struct {
	CodeText        string
	Title           string
	UnitText        string
	GraceDaysText   string
	Minimum         string
	DiscountRate    string
	DurationMinutes string
	Source          string
	Ratio           string
	Sequence        string
	StatusLabel     string
}

func ToListingQualityAssignmentView(item *ListingQualityAssignment) *ListingQualityAssignmentView {
	return &ListingQualityAssignmentView{
		CodeText:        item.Code,
		Title:           item.Title,
		UnitText:        item.Unit,
		GraceDaysText:   strconv.Itoa(item.GraceDays),
		Minimum:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Source:          item.Source,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Sequence:        strconv.Itoa(item.Sequence),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityAssignmentViews(items []*ListingQualityAssignment) []*ListingQualityAssignmentView {
	views := []*ListingQualityAssignmentView{}
	for _, item := range items {
		views = append(views, ToListingQualityAssignmentView(item))
	}
	return views
}

func SumListingQualityAssignmentView(view *ListingQualityAssignmentView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedGraceDays) + parsedMinimum + parsedDiscountRate, nil
}

// ListingQualityAssignmentReport totals of listing quality assignments by unit.
type ListingQualityAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityAssignmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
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

func BuildListingQualityAssignmentReport(title string, items []*ListingQualityAssignment, clockValue clock.Clock) *ListingQualityAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &ListingQualityAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityAssignmentBudgetFit counts how many amounts fit in a budget of 69155.0, in order.
func ListingQualityAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69155.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingQualityAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingQualityAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
