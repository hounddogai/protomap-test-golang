// Package baseline holds the onboarding baseline records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingBaselineStatus where a onboarding baseline is in its life cycle.
type OnboardingBaselineStatus string

const (
	OnboardingBaselineStatusDraft     OnboardingBaselineStatus = "draft"
	OnboardingBaselineStatusPending   OnboardingBaselineStatus = "pending"
	OnboardingBaselineStatusActive    OnboardingBaselineStatus = "active"
	OnboardingBaselineStatusSuspended OnboardingBaselineStatus = "suspended"
	OnboardingBaselineStatusClosed    OnboardingBaselineStatus = "closed"
)

// OnboardingBaseline is a onboarding baseline. Its code is unique within a tenant.
type OnboardingBaseline struct {
	Code     string
	Title    string
	Ratio    float64
	Currency string
	Limit    int
	Status   OnboardingBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingBaseline) IsTerminal() bool {
	switch o.Status {
	case OnboardingBaselineStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingBaseline) CanMoveTo(next OnboardingBaselineStatus) bool {
	switch o.Status {
	case OnboardingBaselineStatusDraft:
		return next == OnboardingBaselineStatusActive
	case OnboardingBaselineStatusPending:
		switch next {
		case OnboardingBaselineStatusActive, OnboardingBaselineStatusClosed:
			return true
		}
		return false
	case OnboardingBaselineStatusActive:
		switch next {
		case OnboardingBaselineStatusClosed:
			return true
		}
		return false
	case OnboardingBaselineStatusSuspended:
		switch next {
		case OnboardingBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingBaseline) MoveTo(next OnboardingBaselineStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding baseline %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingBaseline) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OnboardingBaseline) EffectiveExposure() float64 {
	return math.Round((o.Ratio+float64(o.Limit))*100) / 100
}

func (o *OnboardingBaseline) Copy() *OnboardingBaseline {
	return &OnboardingBaseline{
		Code:     o.Code,
		Title:    o.Title,
		Ratio:    o.Ratio,
		Currency: o.Currency,
		Limit:    o.Limit,
		Status:   o.Status,
	}
}

func (o *OnboardingBaseline) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingBaseline starts a onboarding baseline in status draft.
func NewOnboardingBaseline(code string, title string) *OnboardingBaseline {
	return &OnboardingBaseline{
		Code:     code,
		Title:    title,
		Ratio:    0.0,
		Currency: "",
		Limit:    0,
		Status:   OnboardingBaselineStatusDraft,
	}
}

// OnboardingBaselineRule is a rule a onboarding baseline must pass. Check returns its problems, or none.
type OnboardingBaselineRule interface {
	Check(item *OnboardingBaseline) []string
}

type OnboardingBaselineLimitRangeRule struct {
	Min int
	Max int
}

var _ OnboardingBaselineRule = (*OnboardingBaselineLimitRangeRule)(nil)

func (o *OnboardingBaselineLimitRangeRule) Check(item *OnboardingBaseline) []string {
	value := item.Limit
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingBaselineRatioRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingBaselineRule = (*OnboardingBaselineRatioRangeRule)(nil)

func (o *OnboardingBaselineRatioRangeRule) Check(item *OnboardingBaseline) []string {
	value := item.Ratio
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingBaselineRequiredCodeRule struct {
	Message string
}

var _ OnboardingBaselineRule = (*OnboardingBaselineRequiredCodeRule)(nil)

func (o *OnboardingBaselineRequiredCodeRule) Check(item *OnboardingBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ OnboardingBaselineRule = (*OnboardingBaselineAllowedCodeRule)(nil)

func (o *OnboardingBaselineAllowedCodeRule) Check(item *OnboardingBaseline) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// OnboardingBaselineValidator runs every rule of a onboarding baseline.
type OnboardingBaselineValidator struct {
	Rules []OnboardingBaselineRule
}

func (o *OnboardingBaselineValidator) Validate(item *OnboardingBaseline) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingBaselineValidator) RequireValid(item *OnboardingBaseline) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingBaselineValidator) ValidateAll(items []*OnboardingBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingBaselineValidator() *OnboardingBaselineValidator {
	return &OnboardingBaselineValidator{
		Rules: []OnboardingBaselineRule{
			&OnboardingBaselineLimitRangeRule{Min: 120, Max: 120},
			&OnboardingBaselineRatioRangeRule{Min: 2.5, Max: 3636.3},
			&OnboardingBaselineRequiredCodeRule{Message: "onboarding baseline needs a value"},
			&OnboardingBaselineAllowedCodeRule{Allowed: []string{"lenient", "adaptive", "weighted"}},
		},
	}
}

// OnboardingBaselineView how screens and exports show a onboarding baseline.
type OnboardingBaselineView struct {
	Code        string
	Title       string
	Ratio       string
	Currency    string
	Limit       string
	StatusLabel string
}

func ToOnboardingBaselineView(item *OnboardingBaseline) *OnboardingBaselineView {
	return &OnboardingBaselineView{
		Code:        item.Code,
		Title:       item.Title,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Currency:    item.Currency,
		Limit:       strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingBaselineViews(items []*OnboardingBaseline) []*OnboardingBaselineView {
	views := []*OnboardingBaselineView{}
	for _, item := range items {
		views = append(views, ToOnboardingBaselineView(item))
	}
	return views
}

func SumOnboardingBaselineView(view *OnboardingBaselineView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedRatio + float64(parsedLimit), nil
}

func MergeOnboardingBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
