package assignment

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

// AdaptiveRangeReviewAllocationStatus where a adaptive range review allocation is in its life cycle.
type AdaptiveRangeReviewAllocationStatus string

const (
	AdaptiveRangeReviewAllocationStatusOpen     AdaptiveRangeReviewAllocationStatus = "open"
	AdaptiveRangeReviewAllocationStatusInReview AdaptiveRangeReviewAllocationStatus = "in_review"
	AdaptiveRangeReviewAllocationStatusResolved AdaptiveRangeReviewAllocationStatus = "resolved"
	AdaptiveRangeReviewAllocationStatusReopened AdaptiveRangeReviewAllocationStatus = "reopened"
	AdaptiveRangeReviewAllocationStatusArchived AdaptiveRangeReviewAllocationStatus = "archived"
)

// AdaptiveRangeReviewAllocation is a adaptive range review allocation as the range review team keeps it.
type AdaptiveRangeReviewAllocation struct {
	Code         string
	Name         string
	Locale       string
	Channel      string
	Summary      string
	Ratio        float64
	Category     string
	GraceDays    int
	ExpiresAt    int
	LeadTimeDays int
	Status       AdaptiveRangeReviewAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveRangeReviewAllocation) IsTerminal() bool {
	switch a.Status {
	case AdaptiveRangeReviewAllocationStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveRangeReviewAllocation) CanMoveTo(next AdaptiveRangeReviewAllocationStatus) bool {
	switch a.Status {
	case AdaptiveRangeReviewAllocationStatusOpen:
		switch next {
		case AdaptiveRangeReviewAllocationStatusResolved, AdaptiveRangeReviewAllocationStatusArchived:
			return true
		}
		return false
	case AdaptiveRangeReviewAllocationStatusInReview:
		return next == AdaptiveRangeReviewAllocationStatusArchived
	case AdaptiveRangeReviewAllocationStatusResolved:
		return next == AdaptiveRangeReviewAllocationStatusReopened || next == AdaptiveRangeReviewAllocationStatusArchived
	case AdaptiveRangeReviewAllocationStatusReopened:
		switch next {
		case AdaptiveRangeReviewAllocationStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveRangeReviewAllocation) MoveTo(next AdaptiveRangeReviewAllocationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive range review allocation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveRangeReviewAllocation) Label() string {
	return fmt.Sprintf("%v %v", "adaptive range review allocation", a.Code)
}

func (a *AdaptiveRangeReviewAllocation) WeightedValue() float64 {
	return math.Round((a.Ratio+float64(a.GraceDays))*100) / 100
}

func (a *AdaptiveRangeReviewAllocation) Copy() *AdaptiveRangeReviewAllocation {
	return &AdaptiveRangeReviewAllocation{
		Code:         a.Code,
		Name:         a.Name,
		Locale:       a.Locale,
		Channel:      a.Channel,
		Summary:      a.Summary,
		Ratio:        a.Ratio,
		Category:     a.Category,
		GraceDays:    a.GraceDays,
		ExpiresAt:    a.ExpiresAt,
		LeadTimeDays: a.LeadTimeDays,
		Status:       a.Status,
	}
}

func (a *AdaptiveRangeReviewAllocation) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAdaptiveRangeReviewAllocation starts a adaptive range review allocation in status open.
func NewAdaptiveRangeReviewAllocation(code string, name string) *AdaptiveRangeReviewAllocation {
	return &AdaptiveRangeReviewAllocation{
		Code:         code,
		Name:         name,
		Locale:       "",
		Channel:      "",
		Summary:      "",
		Ratio:        0.0,
		Category:     "",
		GraceDays:    0,
		ExpiresAt:    0,
		LeadTimeDays: 0,
		Status:       AdaptiveRangeReviewAllocationStatusOpen,
	}
}

// AdaptiveRangeReviewAllocationRule is a rule a adaptive range review allocation must pass. Check returns its
// problems, or none.
type AdaptiveRangeReviewAllocationRule interface {
	Check(item *AdaptiveRangeReviewAllocation) []string
}

type AdaptiveRangeReviewAllocationLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationLeadTimeDaysRangeRule)(nil)

func (a *AdaptiveRangeReviewAllocationLeadTimeDaysRangeRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveRangeReviewAllocationRatioRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationRatioRangeRule)(nil)

func (a *AdaptiveRangeReviewAllocationRatioRangeRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	value := item.Ratio
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveRangeReviewAllocationCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationCodeLengthRule)(nil)

func (a *AdaptiveRangeReviewAllocationCodeLengthRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveRangeReviewAllocationAllowedSummaryRule struct {
	Allowed []string
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationAllowedSummaryRule)(nil)

func (a *AdaptiveRangeReviewAllocationAllowedSummaryRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is above maximum", item.Summary)}
	}
	return []string{}
}

type AdaptiveRangeReviewAllocationCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationCodePrefixRule)(nil)

func (a *AdaptiveRangeReviewAllocationCodePrefixRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveRangeReviewAllocationRequiredNameRule struct {
	Message string
}

var _ AdaptiveRangeReviewAllocationRule = (*AdaptiveRangeReviewAllocationRequiredNameRule)(nil)

func (a *AdaptiveRangeReviewAllocationRequiredNameRule) Check(item *AdaptiveRangeReviewAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveRangeReviewAllocationValidator runs every rule of a adaptive range review allocation.
type AdaptiveRangeReviewAllocationValidator struct {
	Rules []AdaptiveRangeReviewAllocationRule
}

func (a *AdaptiveRangeReviewAllocationValidator) Validate(item *AdaptiveRangeReviewAllocation) []string {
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

func (a *AdaptiveRangeReviewAllocationValidator) RequireValid(item *AdaptiveRangeReviewAllocation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveRangeReviewAllocationValidator) ValidateAll(items []*AdaptiveRangeReviewAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveRangeReviewAllocationValidator() *AdaptiveRangeReviewAllocationValidator {
	return &AdaptiveRangeReviewAllocationValidator{
		Rules: []AdaptiveRangeReviewAllocationRule{
			&AdaptiveRangeReviewAllocationLeadTimeDaysRangeRule{Min: 64, Max: 80},
			&AdaptiveRangeReviewAllocationRatioRangeRule{Min: 6.3, Max: 3002.7},
			&AdaptiveRangeReviewAllocationCodeLengthRule{MaxLength: 64},
			&AdaptiveRangeReviewAllocationAllowedSummaryRule{Allowed: []string{}},
			&AdaptiveRangeReviewAllocationCodePrefixRule{Prefix: "REF"},
			&AdaptiveRangeReviewAllocationRequiredNameRule{
				Message: "adaptive range review allocation needs an entry",
			},
		},
	}
}

// AdaptiveRangeReviewAllocationView how screens and exports show a adaptive range review allocation.
type AdaptiveRangeReviewAllocationView struct {
	Code         string
	Name         string
	Locale       string
	ChannelText  string
	Summary      string
	Ratio        string
	CategoryText string
	GraceDays    string
	ExpiresAt    string
	LeadTimeDays string
	StatusLabel  string
}

func ToAdaptiveRangeReviewAllocationView(item *AdaptiveRangeReviewAllocation) *AdaptiveRangeReviewAllocationView {
	return &AdaptiveRangeReviewAllocationView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		Locale:       item.Locale,
		ChannelText:  text.Truncate(item.Channel, 64),
		Summary:      item.Summary,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CategoryText: item.Category,
		GraceDays:    strconv.Itoa(item.GraceDays),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveRangeReviewAllocationViews(items []*AdaptiveRangeReviewAllocation) []*AdaptiveRangeReviewAllocationView {
	views := []*AdaptiveRangeReviewAllocationView{}
	for _, item := range items {
		views = append(views, ToAdaptiveRangeReviewAllocationView(item))
	}
	return views
}

func SumAdaptiveRangeReviewAllocationView(view *AdaptiveRangeReviewAllocationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedRatio + float64(parsedGraceDays) + float64(parsedExpiresAt), nil
}

func AdaptiveRangeReviewAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func AdaptiveRangeReviewAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAdaptiveRangeReviewAllocationCode puts a adaptive range review allocation code in its canonical
// ARRA- form.
func NormalizeAdaptiveRangeReviewAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ARRA-") {
		return clean
	}
	return fmt.Sprintf("ARRA-%v", strings.ReplaceAll(clean, " ", "-"))
}
