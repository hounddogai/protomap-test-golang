// Package group holds the adaptive range review group records of assortment's range review work, and the
// rules, stores, and calculations around them.
package group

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

// AdaptiveRangeReviewGroupStatus where a adaptive range review group is in its life cycle.
type AdaptiveRangeReviewGroupStatus string

const (
	AdaptiveRangeReviewGroupStatusCreated   AdaptiveRangeReviewGroupStatus = "created"
	AdaptiveRangeReviewGroupStatusValidated AdaptiveRangeReviewGroupStatus = "validated"
	AdaptiveRangeReviewGroupStatusPublished AdaptiveRangeReviewGroupStatus = "published"
	AdaptiveRangeReviewGroupStatusRetired   AdaptiveRangeReviewGroupStatus = "retired"
)

// AdaptiveRangeReviewGroup is the record of a adaptive range review group and its current status.
type AdaptiveRangeReviewGroup struct {
	Code       string
	Label      string
	Country    string
	WindowDays int
	Title      string
	Priority   int
	ShelfCode  string
	Maximum    float64
	Status     AdaptiveRangeReviewGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveRangeReviewGroup) IsTerminal() bool {
	switch a.Status {
	case AdaptiveRangeReviewGroupStatusRetired:
		return true
	}
	return false
}

func (a *AdaptiveRangeReviewGroup) CanMoveTo(next AdaptiveRangeReviewGroupStatus) bool {
	switch a.Status {
	case AdaptiveRangeReviewGroupStatusCreated:
		switch next {
		case AdaptiveRangeReviewGroupStatusPublished:
			return true
		}
		return false
	case AdaptiveRangeReviewGroupStatusValidated:
		switch next {
		case AdaptiveRangeReviewGroupStatusPublished, AdaptiveRangeReviewGroupStatusRetired:
			return true
		}
		return false
	case AdaptiveRangeReviewGroupStatusPublished:
		return next == AdaptiveRangeReviewGroupStatusRetired
	}
	return false
}

func (a *AdaptiveRangeReviewGroup) MoveTo(next AdaptiveRangeReviewGroupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive range review group %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveRangeReviewGroup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AdaptiveRangeReviewGroup) NetTotal() float64 {
	return math.Round((float64(a.Priority)+float64(a.WindowDays))*100) / 100
}

func (a *AdaptiveRangeReviewGroup) Copy() *AdaptiveRangeReviewGroup {
	return &AdaptiveRangeReviewGroup{
		Code:       a.Code,
		Label:      a.Label,
		Country:    a.Country,
		WindowDays: a.WindowDays,
		Title:      a.Title,
		Priority:   a.Priority,
		ShelfCode:  a.ShelfCode,
		Maximum:    a.Maximum,
		Status:     a.Status,
	}
}

func (a *AdaptiveRangeReviewGroup) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAdaptiveRangeReviewGroup starts a adaptive range review group in status created.
func NewAdaptiveRangeReviewGroup(code string, label string) *AdaptiveRangeReviewGroup {
	return &AdaptiveRangeReviewGroup{
		Code:       code,
		Label:      label,
		Country:    "",
		WindowDays: 0,
		Title:      "",
		Priority:   0,
		ShelfCode:  "",
		Maximum:    0.0,
		Status:     AdaptiveRangeReviewGroupStatusCreated,
	}
}

// AdaptiveRangeReviewGroupRule is a rule a adaptive range review group must pass. Check returns its problems,
// or none.
type AdaptiveRangeReviewGroupRule interface {
	Check(item *AdaptiveRangeReviewGroup) []string
}

type AdaptiveRangeReviewGroupPriorityRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveRangeReviewGroupRule = (*AdaptiveRangeReviewGroupPriorityRangeRule)(nil)

func (a *AdaptiveRangeReviewGroupPriorityRangeRule) Check(item *AdaptiveRangeReviewGroup) []string {
	value := item.Priority
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveRangeReviewGroupRequiredLabelRule struct {
	Message string
}

var _ AdaptiveRangeReviewGroupRule = (*AdaptiveRangeReviewGroupRequiredLabelRule)(nil)

func (a *AdaptiveRangeReviewGroupRequiredLabelRule) Check(item *AdaptiveRangeReviewGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveRangeReviewGroupCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveRangeReviewGroupRule = (*AdaptiveRangeReviewGroupCodeLengthRule)(nil)

func (a *AdaptiveRangeReviewGroupCodeLengthRule) Check(item *AdaptiveRangeReviewGroup) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveRangeReviewGroupRequiredCountryRule struct {
	Message string
}

var _ AdaptiveRangeReviewGroupRule = (*AdaptiveRangeReviewGroupRequiredCountryRule)(nil)

func (a *AdaptiveRangeReviewGroupRequiredCountryRule) Check(item *AdaptiveRangeReviewGroup) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveRangeReviewGroupTitleLengthRule struct {
	MaxLength int
}

var _ AdaptiveRangeReviewGroupRule = (*AdaptiveRangeReviewGroupTitleLengthRule)(nil)

func (a *AdaptiveRangeReviewGroupTitleLengthRule) Check(item *AdaptiveRangeReviewGroup) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveRangeReviewGroupValidator runs every rule of a adaptive range review group.
type AdaptiveRangeReviewGroupValidator struct {
	Rules []AdaptiveRangeReviewGroupRule
}

func (a *AdaptiveRangeReviewGroupValidator) Validate(item *AdaptiveRangeReviewGroup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveRangeReviewGroupValidator) RequireValid(item *AdaptiveRangeReviewGroup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveRangeReviewGroupValidator) ValidateAll(items []*AdaptiveRangeReviewGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveRangeReviewGroupValidator() *AdaptiveRangeReviewGroupValidator {
	return &AdaptiveRangeReviewGroupValidator{
		Rules: []AdaptiveRangeReviewGroupRule{
			&AdaptiveRangeReviewGroupPriorityRangeRule{Min: 16, Max: 64},
			&AdaptiveRangeReviewGroupRequiredLabelRule{Message: "adaptive range review group needs an entry"},
			&AdaptiveRangeReviewGroupCodeLengthRule{MaxLength: 255},
			&AdaptiveRangeReviewGroupRequiredCountryRule{Message: "adaptive range review group needs an entry"},
			&AdaptiveRangeReviewGroupTitleLengthRule{MaxLength: 80},
		},
	}
}

// AdaptiveRangeReviewGroupView how screens and exports show a adaptive range review group.
type AdaptiveRangeReviewGroupView struct {
	Code          string
	LabelText     string
	Country       string
	WindowDays    string
	Title         string
	PriorityText  string
	ShelfCodeText string
	MaximumText   string
	StatusLabel   string
}

func ToAdaptiveRangeReviewGroupView(item *AdaptiveRangeReviewGroup) *AdaptiveRangeReviewGroupView {
	return &AdaptiveRangeReviewGroupView{
		Code:          text.Truncate(item.Code, 40),
		LabelText:     item.Label,
		Country:       item.Country,
		WindowDays:    strconv.Itoa(item.WindowDays),
		Title:         item.Title,
		PriorityText:  strconv.Itoa(item.Priority),
		ShelfCodeText: item.ShelfCode,
		MaximumText:   strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveRangeReviewGroupViews(items []*AdaptiveRangeReviewGroup) []*AdaptiveRangeReviewGroupView {
	views := []*AdaptiveRangeReviewGroupView{}
	for _, item := range items {
		views = append(views, ToAdaptiveRangeReviewGroupView(item))
	}
	return views
}

func SumAdaptiveRangeReviewGroupView(view *AdaptiveRangeReviewGroupView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedPriority) + parsedMaximum, nil
}

// AdaptiveRangeReviewGroupReport totals of adaptive range review groups by country.
type AdaptiveRangeReviewGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveRangeReviewGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveRangeReviewGroupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveRangeReviewGroupReport(title string, items []*AdaptiveRangeReviewGroup, clockValue clock.Clock) *AdaptiveRangeReviewGroupReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveRangeReviewGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveRangeReviewGroup) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveRangeReviewGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAdaptiveRangeReviewGroup runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveRangeReviewGroup() int {
	policy := retry.DefaultPolicy("adaptive-range-review-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAdaptiveRangeReviewGroup names the band a adaptive range review group score falls in.
func ClassifyAdaptiveRangeReviewGroup(score float64) string {
	if score < 82.6 {
		return "medium"
	}
	if score < 99.1 {
		return "ok"
	}
	return "low"
}

func AdaptiveRangeReviewGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAdaptiveRangeReviewGroupCode puts a adaptive range review group code in its canonical ARRG- form.
func NormalizeAdaptiveRangeReviewGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ARRG-") {
		return clean
	}
	return fmt.Sprintf("ARRG-%v", strings.ReplaceAll(clean, " ", "-"))
}
