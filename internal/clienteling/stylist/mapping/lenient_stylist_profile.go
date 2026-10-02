package mapping

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientStylistProfileStatus where a lenient stylist profile is in its life cycle.
type LenientStylistProfileStatus string

const (
	LenientStylistProfileStatusNew     LenientStylistProfileStatus = "new"
	LenientStylistProfileStatusQueued  LenientStylistProfileStatus = "queued"
	LenientStylistProfileStatusRunning LenientStylistProfileStatus = "running"
	LenientStylistProfileStatusDone    LenientStylistProfileStatus = "done"
	LenientStylistProfileStatusFailed  LenientStylistProfileStatus = "failed"
)

// LenientStylistProfile is the record of a lenient stylist profile and its current status.
type LenientStylistProfile struct {
	Code      string
	Title     string
	ListPrice float64
	Pinned    bool
	Source    string
	Archived  bool
	Brand     string
	Status    LenientStylistProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientStylistProfile) IsTerminal() bool {
	switch l.Status {
	case LenientStylistProfileStatusFailed:
		return true
	}
	return false
}

func (l *LenientStylistProfile) CanMoveTo(next LenientStylistProfileStatus) bool {
	switch l.Status {
	case LenientStylistProfileStatusNew:
		return next == LenientStylistProfileStatusQueued
	case LenientStylistProfileStatusQueued:
		switch next {
		case LenientStylistProfileStatusRunning:
			return true
		}
		return false
	case LenientStylistProfileStatusRunning:
		switch next {
		case LenientStylistProfileStatusFailed:
			return true
		}
		return false
	case LenientStylistProfileStatusDone:
		switch next {
		case LenientStylistProfileStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientStylistProfile) MoveTo(next LenientStylistProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient stylist profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientStylistProfile) Label() string {
	return fmt.Sprintf("%v %v", "lenient stylist profile", l.Code)
}

func (l *LenientStylistProfile) MeasuredValue() float64 {
	return l.ListPrice
}

func (l *LenientStylistProfile) Copy() *LenientStylistProfile {
	return &LenientStylistProfile{
		Code:      l.Code,
		Title:     l.Title,
		ListPrice: l.ListPrice,
		Pinned:    l.Pinned,
		Source:    l.Source,
		Archived:  l.Archived,
		Brand:     l.Brand,
		Status:    l.Status,
	}
}

func (l *LenientStylistProfile) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientStylistProfile starts a lenient stylist profile in status new.
func NewLenientStylistProfile(code string, title string) *LenientStylistProfile {
	return &LenientStylistProfile{
		Code:      code,
		Title:     title,
		ListPrice: 0.0,
		Pinned:    false,
		Source:    "",
		Archived:  false,
		Brand:     "",
		Status:    LenientStylistProfileStatusNew,
	}
}

// LenientStylistProfileRule is a rule a lenient stylist profile must pass. Check returns its problems, or
// none.
type LenientStylistProfileRule interface {
	Check(item *LenientStylistProfile) []string
}

type LenientStylistProfileAllowedTitleRule struct {
	Allowed []string
}

var _ LenientStylistProfileRule = (*LenientStylistProfileAllowedTitleRule)(nil)

func (l *LenientStylistProfileAllowedTitleRule) Check(item *LenientStylistProfile) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type LenientStylistProfileCodePrefixRule struct {
	Prefix string
}

var _ LenientStylistProfileRule = (*LenientStylistProfileCodePrefixRule)(nil)

func (l *LenientStylistProfileCodePrefixRule) Check(item *LenientStylistProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientStylistProfileRequiredBrandRule struct {
	Message string
}

var _ LenientStylistProfileRule = (*LenientStylistProfileRequiredBrandRule)(nil)

func (l *LenientStylistProfileRequiredBrandRule) Check(item *LenientStylistProfile) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientStylistProfileValidator runs every rule of a lenient stylist profile.
type LenientStylistProfileValidator struct {
	Rules []LenientStylistProfileRule
}

func (l *LenientStylistProfileValidator) Validate(item *LenientStylistProfile) []string {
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

func (l *LenientStylistProfileValidator) RequireValid(item *LenientStylistProfile) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientStylistProfileValidator) ValidateAll(items []*LenientStylistProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientStylistProfileValidator() *LenientStylistProfileValidator {
	return &LenientStylistProfileValidator{
		Rules: []LenientStylistProfileRule{
			&LenientStylistProfileAllowedTitleRule{Allowed: []string{"default", "legacy", "capped"}},
			&LenientStylistProfileCodePrefixRule{Prefix: "REF"},
			&LenientStylistProfileRequiredBrandRule{Message: "lenient stylist profile needs this field"},
		},
	}
}

// LenientStylistProfileView how screens and exports show a lenient stylist profile.
type LenientStylistProfileView struct {
	Code          string
	TitleText     string
	ListPriceText string
	Pinned        string
	Source        string
	Archived      string
	BrandText     string
	StatusLabel   string
}

func ToLenientStylistProfileView(item *LenientStylistProfile) *LenientStylistProfileView {
	return &LenientStylistProfileView{
		Code:          item.Code,
		TitleText:     item.Title,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Source:        item.Source,
		Archived:      fmt.Sprintf("%v", item.Archived),
		BrandText:     item.Brand,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientStylistProfileViews(items []*LenientStylistProfile) []*LenientStylistProfileView {
	views := []*LenientStylistProfileView{}
	for _, item := range items {
		views = append(views, ToLenientStylistProfileView(item))
	}
	return views
}

func SumLenientStylistProfileView(view *LenientStylistProfileView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// ClassifyLenientStylistProfile names the band a lenient stylist profile score falls in.
func ClassifyLenientStylistProfile(score float64) string {
	if score < 27.6 {
		return "minimal"
	}
	if score < 65.4 {
		return "medium"
	}
	if score < 75.2 {
		return "elevated"
	}
	if score < 79.7 {
		return "low"
	}
	return "high"
}

func LenientStylistProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func LenientStylistProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
