// Package preference holds the listing quality preference records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package preference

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

// ListingQualityPreferenceStatus where a listing quality preference is in its life cycle.
type ListingQualityPreferenceStatus string

const (
	ListingQualityPreferenceStatusCreated   ListingQualityPreferenceStatus = "created"
	ListingQualityPreferenceStatusValidated ListingQualityPreferenceStatus = "validated"
	ListingQualityPreferenceStatusPublished ListingQualityPreferenceStatus = "published"
	ListingQualityPreferenceStatusRetired   ListingQualityPreferenceStatus = "retired"
)

// ListingQualityPreference is the record of a listing quality preference and its current status.
type ListingQualityPreference struct {
	Code         string
	Title        string
	ContactEmail string
	CreatedAt    int
	Reviewer     string
	Amount       float64
	ExternalRef  string
	Limit        int
	DiscountRate float64
	Status       ListingQualityPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityPreference) IsTerminal() bool {
	switch l.Status {
	case ListingQualityPreferenceStatusRetired:
		return true
	}
	return false
}

func (l *ListingQualityPreference) CanMoveTo(next ListingQualityPreferenceStatus) bool {
	switch l.Status {
	case ListingQualityPreferenceStatusCreated:
		return next == ListingQualityPreferenceStatusValidated || next == ListingQualityPreferenceStatusRetired
	case ListingQualityPreferenceStatusValidated:
		return next == ListingQualityPreferenceStatusPublished || next == ListingQualityPreferenceStatusRetired
	case ListingQualityPreferenceStatusPublished:
		return next == ListingQualityPreferenceStatusRetired
	}
	return false
}

func (l *ListingQualityPreference) MoveTo(next ListingQualityPreferenceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality preference %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityPreference) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *ListingQualityPreference) AdjustedLoad() float64 {
	return math.Round((float64(l.CreatedAt)+l.DiscountRate)*100) / 100
}

func (l *ListingQualityPreference) Copy() *ListingQualityPreference {
	return &ListingQualityPreference{
		Code:         l.Code,
		Title:        l.Title,
		ContactEmail: l.ContactEmail,
		CreatedAt:    l.CreatedAt,
		Reviewer:     l.Reviewer,
		Amount:       l.Amount,
		ExternalRef:  l.ExternalRef,
		Limit:        l.Limit,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *ListingQualityPreference) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualityPreference starts a listing quality preference in status created.
func NewListingQualityPreference(code string, title string) *ListingQualityPreference {
	return &ListingQualityPreference{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		CreatedAt:    0,
		Reviewer:     "",
		Amount:       0.0,
		ExternalRef:  "",
		Limit:        0,
		DiscountRate: 0.0,
		Status:       ListingQualityPreferenceStatusCreated,
	}
}

// ListingQualityPreferenceRule is a rule a listing quality preference must pass. Check returns its problems,
// or none.
type ListingQualityPreferenceRule interface {
	Check(item *ListingQualityPreference) []string
}

type ListingQualityPreferenceAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceAmountRangeRule)(nil)

func (l *ListingQualityPreferenceAmountRangeRule) Check(item *ListingQualityPreference) []string {
	value := item.Amount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityPreferenceRequiredContactEmailRule struct {
	Message string
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceRequiredContactEmailRule)(nil)

func (l *ListingQualityPreferenceRequiredContactEmailRule) Check(item *ListingQualityPreference) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityPreferenceDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceDiscountRateRangeRule)(nil)

func (l *ListingQualityPreferenceDiscountRateRangeRule) Check(item *ListingQualityPreference) []string {
	value := item.DiscountRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityPreferenceRequiredReviewerRule struct {
	Message string
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceRequiredReviewerRule)(nil)

func (l *ListingQualityPreferenceRequiredReviewerRule) Check(item *ListingQualityPreference) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityPreferenceLimitRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceLimitRangeRule)(nil)

func (l *ListingQualityPreferenceLimitRangeRule) Check(item *ListingQualityPreference) []string {
	value := item.Limit
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityPreferenceCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityPreferenceRule = (*ListingQualityPreferenceCodePrefixRule)(nil)

func (l *ListingQualityPreferenceCodePrefixRule) Check(item *ListingQualityPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// ListingQualityPreferenceValidator runs every rule of a listing quality preference.
type ListingQualityPreferenceValidator struct {
	Rules []ListingQualityPreferenceRule
}

func (l *ListingQualityPreferenceValidator) Validate(item *ListingQualityPreference) []string {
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

func (l *ListingQualityPreferenceValidator) RequireValid(item *ListingQualityPreference) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityPreferenceValidator) ValidateAll(items []*ListingQualityPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityPreferenceValidator() *ListingQualityPreferenceValidator {
	return &ListingQualityPreferenceValidator{
		Rules: []ListingQualityPreferenceRule{
			&ListingQualityPreferenceAmountRangeRule{Min: 1.7, Max: 1784.3},
			&ListingQualityPreferenceRequiredContactEmailRule{
				Message: "listing quality preference needs this field",
			},
			&ListingQualityPreferenceDiscountRateRangeRule{Min: 3.4, Max: 4234.7},
			&ListingQualityPreferenceRequiredReviewerRule{
				Message: "listing quality preference needs this field",
			},
			&ListingQualityPreferenceLimitRangeRule{Min: 16, Max: 32},
			&ListingQualityPreferenceCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ListingQualityPreferenceView how screens and exports show a listing quality preference.
type ListingQualityPreferenceView struct {
	CodeText         string
	Title            string
	ContactEmailText string
	CreatedAtText    string
	ReviewerText     string
	AmountText       string
	ExternalRef      string
	Limit            string
	DiscountRate     string
	StatusLabel      string
}

func ToListingQualityPreferenceView(item *ListingQualityPreference) *ListingQualityPreferenceView {
	return &ListingQualityPreferenceView{
		CodeText:         text.Truncate(item.Code, 64),
		Title:            item.Title,
		ContactEmailText: item.ContactEmail,
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		ReviewerText:     text.Truncate(item.Reviewer, 40),
		AmountText:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ExternalRef:      item.ExternalRef,
		Limit:            strconv.Itoa(item.Limit),
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityPreferenceViews(items []*ListingQualityPreference) []*ListingQualityPreferenceView {
	views := []*ListingQualityPreferenceView{}
	for _, item := range items {
		views = append(views, ToListingQualityPreferenceView(item))
	}
	return views
}

func SumListingQualityPreferenceView(view *ListingQualityPreferenceView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedCreatedAt) + parsedAmount + float64(parsedLimit), nil
}

// ListingQualityPreferenceReport totals of listing quality preferences by title.
type ListingQualityPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityPreferenceReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildListingQualityPreferenceReport(title string, items []*ListingQualityPreference, clockValue clock.Clock) *ListingQualityPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &ListingQualityPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityPreferenceBudgetFit counts how many amounts fit in a budget of 90551.0, in order.
func ListingQualityPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90551.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeListingQualityPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyListingQualityPreference names the band a listing quality preference score falls in.
func ClassifyListingQualityPreference(score float64) string {
	if score < 1.6 {
		return "ok"
	}
	if score < 19.7 {
		return "medium"
	}
	if score < 29.8 {
		return "low"
	}
	if score < 80.0 {
		return "elevated"
	}
	return "minimal"
}
