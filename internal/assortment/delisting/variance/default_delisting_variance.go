// Package variance holds the default delisting variance records of assortment's delisting work, and the
// rules, stores, and calculations around them.
package variance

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

// DefaultDelistingVarianceStatus where a default delisting variance is in its life cycle.
type DefaultDelistingVarianceStatus string

const (
	DefaultDelistingVarianceStatusPlanned    DefaultDelistingVarianceStatus = "planned"
	DefaultDelistingVarianceStatusScheduled  DefaultDelistingVarianceStatus = "scheduled"
	DefaultDelistingVarianceStatusInProgress DefaultDelistingVarianceStatus = "in_progress"
	DefaultDelistingVarianceStatusCompleted  DefaultDelistingVarianceStatus = "completed"
	DefaultDelistingVarianceStatusCancelled  DefaultDelistingVarianceStatus = "cancelled"
)

// DefaultDelistingVariance is a default delisting variance. Its code is unique within a tenant.
type DefaultDelistingVariance struct {
	Code         string
	Title        string
	EndsAt       int
	Source       string
	Limit        int
	Category     string
	LeadTimeDays int
	Timezone     string
	Visible      bool
	Status       DefaultDelistingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultDelistingVariance) IsTerminal() bool {
	switch d.Status {
	case DefaultDelistingVarianceStatusCancelled:
		return true
	}
	return false
}

func (d *DefaultDelistingVariance) CanMoveTo(next DefaultDelistingVarianceStatus) bool {
	switch d.Status {
	case DefaultDelistingVarianceStatusPlanned:
		return next == DefaultDelistingVarianceStatusCompleted
	case DefaultDelistingVarianceStatusScheduled:
		switch next {
		case DefaultDelistingVarianceStatusCancelled:
			return true
		}
		return false
	case DefaultDelistingVarianceStatusInProgress:
		return next == DefaultDelistingVarianceStatusCompleted
	case DefaultDelistingVarianceStatusCompleted:
		return next == DefaultDelistingVarianceStatusCancelled
	}
	return false
}

func (d *DefaultDelistingVariance) MoveTo(next DefaultDelistingVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default delisting variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultDelistingVariance) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DefaultDelistingVariance) NetValue() float64 {
	return math.Round((float64(d.Limit)-float64(d.EndsAt))*100) / 100
}

func (d *DefaultDelistingVariance) Copy() *DefaultDelistingVariance {
	return &DefaultDelistingVariance{
		Code:         d.Code,
		Title:        d.Title,
		EndsAt:       d.EndsAt,
		Source:       d.Source,
		Limit:        d.Limit,
		Category:     d.Category,
		LeadTimeDays: d.LeadTimeDays,
		Timezone:     d.Timezone,
		Visible:      d.Visible,
		Status:       d.Status,
	}
}

func (d *DefaultDelistingVariance) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDefaultDelistingVariance starts a default delisting variance in status planned.
func NewDefaultDelistingVariance(code string, title string) *DefaultDelistingVariance {
	return &DefaultDelistingVariance{
		Code:         code,
		Title:        title,
		EndsAt:       0,
		Source:       "",
		Limit:        0,
		Category:     "",
		LeadTimeDays: 0,
		Timezone:     "",
		Visible:      false,
		Status:       DefaultDelistingVarianceStatusPlanned,
	}
}

// DefaultDelistingVarianceRule is a rule a default delisting variance must pass. Check returns its problems,
// or none.
type DefaultDelistingVarianceRule interface {
	Check(item *DefaultDelistingVariance) []string
}

type DefaultDelistingVarianceLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceLeadTimeDaysRangeRule)(nil)

func (d *DefaultDelistingVarianceLeadTimeDaysRangeRule) Check(item *DefaultDelistingVariance) []string {
	value := item.LeadTimeDays
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultDelistingVarianceRequiredCategoryRule struct {
	Message string
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceRequiredCategoryRule)(nil)

func (d *DefaultDelistingVarianceRequiredCategoryRule) Check(item *DefaultDelistingVariance) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDelistingVarianceLimitRangeRule struct {
	Min int
	Max int
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceLimitRangeRule)(nil)

func (d *DefaultDelistingVarianceLimitRangeRule) Check(item *DefaultDelistingVariance) []string {
	value := item.Limit
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultDelistingVarianceCodeLengthRule struct {
	MaxLength int
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceCodeLengthRule)(nil)

func (d *DefaultDelistingVarianceCodeLengthRule) Check(item *DefaultDelistingVariance) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultDelistingVarianceRequiredCodeRule struct {
	Message string
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceRequiredCodeRule)(nil)

func (d *DefaultDelistingVarianceRequiredCodeRule) Check(item *DefaultDelistingVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDelistingVarianceAllowedCategoryRule struct {
	Allowed []string
}

var _ DefaultDelistingVarianceRule = (*DefaultDelistingVarianceAllowedCategoryRule)(nil)

func (d *DefaultDelistingVarianceAllowedCategoryRule) Check(item *DefaultDelistingVariance) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is below minimum", item.Category)}
	}
	return []string{}
}

// DefaultDelistingVarianceValidator runs every rule of a default delisting variance.
type DefaultDelistingVarianceValidator struct {
	Rules []DefaultDelistingVarianceRule
}

func (d *DefaultDelistingVarianceValidator) Validate(item *DefaultDelistingVariance) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultDelistingVarianceValidator) RequireValid(item *DefaultDelistingVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultDelistingVarianceValidator) ValidateAll(items []*DefaultDelistingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultDelistingVarianceValidator() *DefaultDelistingVarianceValidator {
	return &DefaultDelistingVarianceValidator{
		Rules: []DefaultDelistingVarianceRule{
			&DefaultDelistingVarianceLeadTimeDaysRangeRule{Min: 120, Max: 86400},
			&DefaultDelistingVarianceRequiredCategoryRule{Message: "default delisting variance needs an entry"},
			&DefaultDelistingVarianceLimitRangeRule{Min: 80, Max: 1000},
			&DefaultDelistingVarianceCodeLengthRule{MaxLength: 255},
			&DefaultDelistingVarianceRequiredCodeRule{Message: "default delisting variance needs a value"},
			&DefaultDelistingVarianceAllowedCategoryRule{Allowed: []string{}},
		},
	}
}

// DefaultDelistingVarianceView how screens and exports show a default delisting variance.
type DefaultDelistingVarianceView struct {
	CodeText     string
	Title        string
	EndsAt       string
	SourceText   string
	LimitText    string
	Category     string
	LeadTimeDays string
	Timezone     string
	Visible      string
	StatusLabel  string
}

func ToDefaultDelistingVarianceView(item *DefaultDelistingVariance) *DefaultDelistingVarianceView {
	return &DefaultDelistingVarianceView{
		CodeText:     item.Code,
		Title:        item.Title,
		EndsAt:       strconv.Itoa(item.EndsAt),
		SourceText:   item.Source,
		LimitText:    strconv.Itoa(item.Limit),
		Category:     item.Category,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Timezone:     item.Timezone,
		Visible:      fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultDelistingVarianceViews(items []*DefaultDelistingVariance) []*DefaultDelistingVarianceView {
	views := []*DefaultDelistingVarianceView{}
	for _, item := range items {
		views = append(views, ToDefaultDelistingVarianceView(item))
	}
	return views
}

func SumDefaultDelistingVarianceView(view *DefaultDelistingVarianceView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedLimit) + float64(parsedLeadTimeDays), nil
}

// DefaultDelistingVarianceReport totals of default delisting variances by source.
type DefaultDelistingVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultDelistingVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultDelistingVarianceReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultDelistingVarianceReport(title string, items []*DefaultDelistingVariance, clockValue clock.Clock) *DefaultDelistingVarianceReport {
	groups := collections.GroupBy(items, func(entry *DefaultDelistingVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultDelistingVariance) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultDelistingVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultDelistingVarianceCode puts a default delisting variance code in its canonical DDV- form.
func NormalizeDefaultDelistingVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DDV-") {
		return clean
	}
	return fmt.Sprintf("DDV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultDelistingVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeDefaultDelistingVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
