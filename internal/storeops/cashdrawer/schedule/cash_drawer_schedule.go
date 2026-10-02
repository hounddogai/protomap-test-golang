// Package schedule holds the cash drawer schedule records of storeops's cash drawer work, and the rules,
// stores, and calculations around them.
package schedule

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

// CashDrawerScheduleStatus where a cash drawer schedule is in its life cycle.
type CashDrawerScheduleStatus string

const (
	CashDrawerScheduleStatusOpen     CashDrawerScheduleStatus = "open"
	CashDrawerScheduleStatusInReview CashDrawerScheduleStatus = "in_review"
	CashDrawerScheduleStatusResolved CashDrawerScheduleStatus = "resolved"
	CashDrawerScheduleStatusReopened CashDrawerScheduleStatus = "reopened"
	CashDrawerScheduleStatusArchived CashDrawerScheduleStatus = "archived"
)

// CashDrawerSchedule is one cash drawer schedule, with what the planners need to act on it.
type CashDrawerSchedule struct {
	Code         string
	Label        string
	Revision     int
	DiscountRate float64
	Minimum      float64
	Category     string
	Status       CashDrawerScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerSchedule) IsTerminal() bool {
	switch c.Status {
	case CashDrawerScheduleStatusArchived:
		return true
	}
	return false
}

func (c *CashDrawerSchedule) CanMoveTo(next CashDrawerScheduleStatus) bool {
	switch c.Status {
	case CashDrawerScheduleStatusOpen:
		switch next {
		case CashDrawerScheduleStatusReopened:
			return true
		}
		return false
	case CashDrawerScheduleStatusInReview:
		switch next {
		case CashDrawerScheduleStatusArchived:
			return true
		}
		return false
	case CashDrawerScheduleStatusResolved:
		return next == CashDrawerScheduleStatusReopened || next == CashDrawerScheduleStatusArchived
	case CashDrawerScheduleStatusReopened:
		switch next {
		case CashDrawerScheduleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerSchedule) MoveTo(next CashDrawerScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CashDrawerSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CashDrawerSchedule) NetLoad() float64 {
	return math.Round((c.DiscountRate-c.Minimum)*100) / 100
}

func (c *CashDrawerSchedule) Copy() *CashDrawerSchedule {
	return &CashDrawerSchedule{
		Code:         c.Code,
		Label:        c.Label,
		Revision:     c.Revision,
		DiscountRate: c.DiscountRate,
		Minimum:      c.Minimum,
		Category:     c.Category,
		Status:       c.Status,
	}
}

func (c *CashDrawerSchedule) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCashDrawerSchedule starts a cash drawer schedule in status open.
func NewCashDrawerSchedule(code string, label string) *CashDrawerSchedule {
	return &CashDrawerSchedule{
		Code:         code,
		Label:        label,
		Revision:     0,
		DiscountRate: 0.0,
		Minimum:      0.0,
		Category:     "",
		Status:       CashDrawerScheduleStatusOpen,
	}
}

// CashDrawerScheduleRule is a rule a cash drawer schedule must pass. Check returns its problems, or none.
type CashDrawerScheduleRule interface {
	Check(item *CashDrawerSchedule) []string
}

type CashDrawerScheduleCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerScheduleRule = (*CashDrawerScheduleCodePrefixRule)(nil)

func (c *CashDrawerScheduleCodePrefixRule) Check(item *CashDrawerSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerScheduleLabelLengthRule struct {
	MaxLength int
}

var _ CashDrawerScheduleRule = (*CashDrawerScheduleLabelLengthRule)(nil)

func (c *CashDrawerScheduleLabelLengthRule) Check(item *CashDrawerSchedule) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerScheduleRequiredCodeRule struct {
	Message string
}

var _ CashDrawerScheduleRule = (*CashDrawerScheduleRequiredCodeRule)(nil)

func (c *CashDrawerScheduleRequiredCodeRule) Check(item *CashDrawerSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerScheduleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerScheduleRule = (*CashDrawerScheduleMinimumRangeRule)(nil)

func (c *CashDrawerScheduleMinimumRangeRule) Check(item *CashDrawerSchedule) []string {
	value := item.Minimum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CashDrawerScheduleValidator runs every rule of a cash drawer schedule.
type CashDrawerScheduleValidator struct {
	Rules []CashDrawerScheduleRule
}

func (c *CashDrawerScheduleValidator) Validate(item *CashDrawerSchedule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerScheduleValidator) RequireValid(item *CashDrawerSchedule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerScheduleValidator) ValidateAll(items []*CashDrawerSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerScheduleValidator() *CashDrawerScheduleValidator {
	return &CashDrawerScheduleValidator{
		Rules: []CashDrawerScheduleRule{
			&CashDrawerScheduleCodePrefixRule{Prefix: "Q"},
			&CashDrawerScheduleLabelLengthRule{MaxLength: 120},
			&CashDrawerScheduleRequiredCodeRule{Message: "cash drawer schedule needs this field"},
			&CashDrawerScheduleMinimumRangeRule{Min: 1.4, Max: 2708.2},
		},
	}
}

// CashDrawerScheduleView how screens and exports show a cash drawer schedule.
type CashDrawerScheduleView struct {
	Code         string
	LabelText    string
	Revision     string
	DiscountRate string
	Minimum      string
	Category     string
	StatusLabel  string
}

func ToCashDrawerScheduleView(item *CashDrawerSchedule) *CashDrawerScheduleView {
	return &CashDrawerScheduleView{
		Code:         item.Code,
		LabelText:    item.Label,
		Revision:     strconv.Itoa(item.Revision),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Category:     item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerScheduleViews(items []*CashDrawerSchedule) []*CashDrawerScheduleView {
	views := []*CashDrawerScheduleView{}
	for _, item := range items {
		views = append(views, ToCashDrawerScheduleView(item))
	}
	return views
}

func SumCashDrawerScheduleView(view *CashDrawerScheduleView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedRevision) + parsedDiscountRate + parsedMinimum, nil
}

// CashDrawerScheduleReport totals of cash drawer schedules by category.
type CashDrawerScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerScheduleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCashDrawerScheduleReport(title string, items []*CashDrawerSchedule, clockValue clock.Clock) *CashDrawerScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &CashDrawerScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CashDrawerScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CashDrawerScheduleBudgetFit counts how many amounts fit in a budget of 83280.0, in order.
func CashDrawerScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83280.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCashDrawerScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
