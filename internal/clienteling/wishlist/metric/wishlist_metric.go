// Package metric holds the wishlist metric records of clienteling's wishlist work, and the rules, stores, and
// calculations around them.
package metric

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistMetricStatus where a wishlist metric is in its life cycle.
type WishlistMetricStatus string

const (
	WishlistMetricStatusProposed  WishlistMetricStatus = "proposed"
	WishlistMetricStatusApproved  WishlistMetricStatus = "approved"
	WishlistMetricStatusRejected  WishlistMetricStatus = "rejected"
	WishlistMetricStatusWithdrawn WishlistMetricStatus = "withdrawn"
)

// WishlistMetric is the record of a wishlist metric and its current status.
type WishlistMetric struct {
	Code     string
	Title    string
	Attempts int
	Brand    string
	Reviewer string
	PackSize int
	Summary  string
	Status   WishlistMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistMetric) IsTerminal() bool {
	switch w.Status {
	case WishlistMetricStatusWithdrawn:
		return true
	}
	return false
}

func (w *WishlistMetric) CanMoveTo(next WishlistMetricStatus) bool {
	switch w.Status {
	case WishlistMetricStatusProposed:
		switch next {
		case WishlistMetricStatusApproved, WishlistMetricStatusWithdrawn:
			return true
		}
		return false
	case WishlistMetricStatusApproved:
		switch next {
		case WishlistMetricStatusRejected:
			return true
		}
		return false
	case WishlistMetricStatusRejected:
		return next == WishlistMetricStatusWithdrawn
	}
	return false
}

func (w *WishlistMetric) MoveTo(next WishlistMetricStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist metric %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistMetric) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WishlistMetric) EffectiveTotal() float64 {
	return math.Round((float64(w.PackSize)+float64(w.Attempts))*100) / 100
}

func (w *WishlistMetric) Copy() *WishlistMetric {
	return &WishlistMetric{
		Code:     w.Code,
		Title:    w.Title,
		Attempts: w.Attempts,
		Brand:    w.Brand,
		Reviewer: w.Reviewer,
		PackSize: w.PackSize,
		Summary:  w.Summary,
		Status:   w.Status,
	}
}

func (w *WishlistMetric) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWishlistMetric starts a wishlist metric in status proposed.
func NewWishlistMetric(code string, title string) *WishlistMetric {
	return &WishlistMetric{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Brand:    "",
		Reviewer: "",
		PackSize: 0,
		Summary:  "",
		Status:   WishlistMetricStatusProposed,
	}
}

// WishlistMetricRule is a rule a wishlist metric must pass. Check returns its problems, or none.
type WishlistMetricRule interface {
	Check(item *WishlistMetric) []string
}

type WishlistMetricRequiredCodeRule struct {
	Message string
}

var _ WishlistMetricRule = (*WishlistMetricRequiredCodeRule)(nil)

func (w *WishlistMetricRequiredCodeRule) Check(item *WishlistMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistMetricAttemptsRangeRule struct {
	Min int
	Max int
}

var _ WishlistMetricRule = (*WishlistMetricAttemptsRangeRule)(nil)

func (w *WishlistMetricAttemptsRangeRule) Check(item *WishlistMetric) []string {
	value := item.Attempts
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistMetricAllowedSummaryRule struct {
	Allowed []string
}

var _ WishlistMetricRule = (*WishlistMetricAllowedSummaryRule)(nil)

func (w *WishlistMetricAllowedSummaryRule) Check(item *WishlistMetric) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is below minimum", item.Summary)}
	}
	return []string{}
}

type WishlistMetricCodePrefixRule struct {
	Prefix string
}

var _ WishlistMetricRule = (*WishlistMetricCodePrefixRule)(nil)

func (w *WishlistMetricCodePrefixRule) Check(item *WishlistMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistMetricReviewerLengthRule struct {
	MaxLength int
}

var _ WishlistMetricRule = (*WishlistMetricReviewerLengthRule)(nil)

func (w *WishlistMetricReviewerLengthRule) Check(item *WishlistMetric) []string {
	size := len(item.Reviewer)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistMetricValidator runs every rule of a wishlist metric.
type WishlistMetricValidator struct {
	Rules []WishlistMetricRule
}

func (w *WishlistMetricValidator) Validate(item *WishlistMetric) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistMetricValidator) RequireValid(item *WishlistMetric) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistMetricValidator) ValidateAll(items []*WishlistMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistMetricValidator() *WishlistMetricValidator {
	return &WishlistMetricValidator{
		Rules: []WishlistMetricRule{
			&WishlistMetricRequiredCodeRule{Message: "wishlist metric needs a value"},
			&WishlistMetricAttemptsRangeRule{Min: 32, Max: 64},
			&WishlistMetricAllowedSummaryRule{Allowed: []string{"fallback", "strict", "default"}},
			&WishlistMetricCodePrefixRule{Prefix: "REF"},
			&WishlistMetricReviewerLengthRule{MaxLength: 32},
		},
	}
}

func MergeWishlistMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWishlistMetricCode puts a wishlist metric code in its canonical WM- form.
func NormalizeWishlistMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WM-") {
		return clean
	}
	return fmt.Sprintf("WM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWishlistMetric names the band a wishlist metric score falls in.
func ClassifyWishlistMetric(score float64) string {
	if score < 4.2 {
		return "elevated"
	}
	if score < 43.5 {
		return "watch"
	}
	if score < 86.3 {
		return "minimal"
	}
	if score < 93.2 {
		return "low"
	}
	return "medium"
}

func WishlistMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
