// Package summary holds the dispute summary records of vendorhub's dispute work, and the rules, stores, and
// calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeSummaryStatus where a dispute summary is in its life cycle.
type DisputeSummaryStatus string

const (
	DisputeSummaryStatusIdle     DisputeSummaryStatus = "idle"
	DisputeSummaryStatusWarming  DisputeSummaryStatus = "warming"
	DisputeSummaryStatusReady    DisputeSummaryStatus = "ready"
	DisputeSummaryStatusDraining DisputeSummaryStatus = "draining"
	DisputeSummaryStatusStopped  DisputeSummaryStatus = "stopped"
)

// DisputeSummary is a dispute summary. Its code is unique within a tenant.
type DisputeSummary struct {
	Code         string
	Title        string
	Margin       float64
	Minimum      float64
	Limit        int
	Description  string
	LeadTimeDays int
	Currency     string
	UpdatedAt    int
	Quantity     int
	Status       DisputeSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeSummary) IsTerminal() bool {
	switch d.Status {
	case DisputeSummaryStatusStopped:
		return true
	}
	return false
}

func (d *DisputeSummary) CanMoveTo(next DisputeSummaryStatus) bool {
	switch d.Status {
	case DisputeSummaryStatusIdle:
		switch next {
		case DisputeSummaryStatusWarming, DisputeSummaryStatusStopped:
			return true
		}
		return false
	case DisputeSummaryStatusWarming:
		return next == DisputeSummaryStatusReady || next == DisputeSummaryStatusStopped
	case DisputeSummaryStatusReady:
		switch next {
		case DisputeSummaryStatusDraining, DisputeSummaryStatusStopped:
			return true
		}
		return false
	case DisputeSummaryStatusDraining:
		return next == DisputeSummaryStatusStopped
	}
	return false
}

func (d *DisputeSummary) MoveTo(next DisputeSummaryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute summary %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeSummary) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DisputeSummary) EffectiveValue() float64 {
	return math.Round((float64(d.LeadTimeDays)-float64(d.Quantity))*100) / 100
}

func (d *DisputeSummary) Copy() *DisputeSummary {
	return &DisputeSummary{
		Code:         d.Code,
		Title:        d.Title,
		Margin:       d.Margin,
		Minimum:      d.Minimum,
		Limit:        d.Limit,
		Description:  d.Description,
		LeadTimeDays: d.LeadTimeDays,
		Currency:     d.Currency,
		UpdatedAt:    d.UpdatedAt,
		Quantity:     d.Quantity,
		Status:       d.Status,
	}
}

func (d *DisputeSummary) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeSummary starts a dispute summary in status idle.
func NewDisputeSummary(code string, title string) *DisputeSummary {
	return &DisputeSummary{
		Code:         code,
		Title:        title,
		Margin:       0.0,
		Minimum:      0.0,
		Limit:        0,
		Description:  "",
		LeadTimeDays: 0,
		Currency:     "",
		UpdatedAt:    0,
		Quantity:     0,
		Status:       DisputeSummaryStatusIdle,
	}
}

// DisputeSummaryRule is a rule a dispute summary must pass. Check returns its problems, or none.
type DisputeSummaryRule interface {
	Check(item *DisputeSummary) []string
}

type DisputeSummaryRequiredCodeRule struct {
	Message string
}

var _ DisputeSummaryRule = (*DisputeSummaryRequiredCodeRule)(nil)

func (d *DisputeSummaryRequiredCodeRule) Check(item *DisputeSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeSummaryRequiredTitleRule struct {
	Message string
}

var _ DisputeSummaryRule = (*DisputeSummaryRequiredTitleRule)(nil)

func (d *DisputeSummaryRequiredTitleRule) Check(item *DisputeSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeSummaryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeSummaryRule = (*DisputeSummaryMinimumRangeRule)(nil)

func (d *DisputeSummaryMinimumRangeRule) Check(item *DisputeSummary) []string {
	value := item.Minimum
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeSummaryMarginRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeSummaryRule = (*DisputeSummaryMarginRangeRule)(nil)

func (d *DisputeSummaryMarginRangeRule) Check(item *DisputeSummary) []string {
	value := item.Margin
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeSummaryLimitRangeRule struct {
	Min int
	Max int
}

var _ DisputeSummaryRule = (*DisputeSummaryLimitRangeRule)(nil)

func (d *DisputeSummaryLimitRangeRule) Check(item *DisputeSummary) []string {
	value := item.Limit
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeSummaryAllowedTitleRule struct {
	Allowed []string
}

var _ DisputeSummaryRule = (*DisputeSummaryAllowedTitleRule)(nil)

func (d *DisputeSummaryAllowedTitleRule) Check(item *DisputeSummary) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is duplicated", item.Title)}
	}
	return []string{}
}

// DisputeSummaryValidator runs every rule of a dispute summary.
type DisputeSummaryValidator struct {
	Rules []DisputeSummaryRule
}

func (d *DisputeSummaryValidator) Validate(item *DisputeSummary) []string {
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

func (d *DisputeSummaryValidator) RequireValid(item *DisputeSummary) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeSummaryValidator) ValidateAll(items []*DisputeSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeSummaryValidator() *DisputeSummaryValidator {
	return &DisputeSummaryValidator{
		Rules: []DisputeSummaryRule{
			&DisputeSummaryRequiredCodeRule{Message: "dispute summary needs a value"},
			&DisputeSummaryRequiredTitleRule{Message: "dispute summary needs a value"},
			&DisputeSummaryMinimumRangeRule{Min: 7.4, Max: 199.8},
			&DisputeSummaryMarginRangeRule{Min: 5.3, Max: 4772.5},
			&DisputeSummaryLimitRangeRule{Min: 16, Max: 120},
			&DisputeSummaryAllowedTitleRule{Allowed: []string{}},
		},
	}
}

// DisputeSummaryView how screens and exports show a dispute summary.
type DisputeSummaryView struct {
	Code         string
	TitleText    string
	MarginText   string
	Minimum      string
	LimitText    string
	Description  string
	LeadTimeDays string
	Currency     string
	UpdatedAt    string
	Quantity     string
	StatusLabel  string
}

func ToDisputeSummaryView(item *DisputeSummary) *DisputeSummaryView {
	return &DisputeSummaryView{
		Code:         item.Code,
		TitleText:    item.Title,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LimitText:    strconv.Itoa(item.Limit),
		Description:  item.Description,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Currency:     item.Currency,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Quantity:     strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeSummaryViews(items []*DisputeSummary) []*DisputeSummaryView {
	views := []*DisputeSummaryView{}
	for _, item := range items {
		views = append(views, ToDisputeSummaryView(item))
	}
	return views
}

func SumDisputeSummaryView(view *DisputeSummaryView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedMargin + parsedMinimum + float64(parsedLimit), nil
}

func DisputeSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func DisputeSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
