// Package forecast holds the wishlist forecast records of clienteling's wishlist work, and the rules, stores,
// and calculations around them.
package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistForecastStatus where a wishlist forecast is in its life cycle.
type WishlistForecastStatus string

const (
	WishlistForecastStatusDraft     WishlistForecastStatus = "draft"
	WishlistForecastStatusPending   WishlistForecastStatus = "pending"
	WishlistForecastStatusActive    WishlistForecastStatus = "active"
	WishlistForecastStatusSuspended WishlistForecastStatus = "suspended"
	WishlistForecastStatusClosed    WishlistForecastStatus = "closed"
)

// WishlistForecast is the record of a wishlist forecast and its current status.
type WishlistForecast struct {
	Code     string
	Label    string
	Attempts int
	Priority int
	Summary  string
	Score    float64
	Status   WishlistForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistForecast) IsTerminal() bool {
	switch w.Status {
	case WishlistForecastStatusClosed:
		return true
	}
	return false
}

func (w *WishlistForecast) CanMoveTo(next WishlistForecastStatus) bool {
	switch w.Status {
	case WishlistForecastStatusDraft:
		return next == WishlistForecastStatusActive
	case WishlistForecastStatusPending:
		return next == WishlistForecastStatusClosed
	case WishlistForecastStatusActive:
		return next == WishlistForecastStatusSuspended || next == WishlistForecastStatusClosed
	case WishlistForecastStatusSuspended:
		return next == WishlistForecastStatusClosed
	}
	return false
}

func (w *WishlistForecast) MoveTo(next WishlistForecastStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist forecast %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistForecast) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WishlistForecast) ProjectedLoad() float64 {
	return math.Round((w.Score-float64(w.Priority))*100) / 100
}

func (w *WishlistForecast) Copy() *WishlistForecast {
	return &WishlistForecast{
		Code:     w.Code,
		Label:    w.Label,
		Attempts: w.Attempts,
		Priority: w.Priority,
		Summary:  w.Summary,
		Score:    w.Score,
		Status:   w.Status,
	}
}

func (w *WishlistForecast) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistForecast starts a wishlist forecast in status draft.
func NewWishlistForecast(code string, label string) *WishlistForecast {
	return &WishlistForecast{
		Code:     code,
		Label:    label,
		Attempts: 0,
		Priority: 0,
		Summary:  "",
		Score:    0.0,
		Status:   WishlistForecastStatusDraft,
	}
}

// WishlistForecastRule is a rule a wishlist forecast must pass. Check returns its problems, or none.
type WishlistForecastRule interface {
	Check(item *WishlistForecast) []string
}

type WishlistForecastCodeLengthRule struct {
	MaxLength int
}

var _ WishlistForecastRule = (*WishlistForecastCodeLengthRule)(nil)

func (w *WishlistForecastCodeLengthRule) Check(item *WishlistForecast) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistForecastPriorityRangeRule struct {
	Min int
	Max int
}

var _ WishlistForecastRule = (*WishlistForecastPriorityRangeRule)(nil)

func (w *WishlistForecastPriorityRangeRule) Check(item *WishlistForecast) []string {
	value := item.Priority
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistForecastAllowedSummaryRule struct {
	Allowed []string
}

var _ WishlistForecastRule = (*WishlistForecastAllowedSummaryRule)(nil)

func (w *WishlistForecastAllowedSummaryRule) Check(item *WishlistForecast) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is stale", item.Summary)}
	}
	return []string{}
}

type WishlistForecastCodePrefixRule struct {
	Prefix string
}

var _ WishlistForecastRule = (*WishlistForecastCodePrefixRule)(nil)

func (w *WishlistForecastCodePrefixRule) Check(item *WishlistForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

// WishlistForecastValidator runs every rule of a wishlist forecast.
type WishlistForecastValidator struct {
	Rules []WishlistForecastRule
}

func (w *WishlistForecastValidator) Validate(item *WishlistForecast) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistForecastValidator) RequireValid(item *WishlistForecast) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistForecastValidator) ValidateAll(items []*WishlistForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistForecastValidator() *WishlistForecastValidator {
	return &WishlistForecastValidator{
		Rules: []WishlistForecastRule{
			&WishlistForecastCodeLengthRule{MaxLength: 64},
			&WishlistForecastPriorityRangeRule{Min: 32, Max: 80},
			&WishlistForecastAllowedSummaryRule{Allowed: []string{}},
			&WishlistForecastCodePrefixRule{Prefix: "X"},
		},
	}
}

// WishlistForecastView how screens and exports show a wishlist forecast.
type WishlistForecastView struct {
	CodeText    string
	Label       string
	Attempts    string
	Priority    string
	Summary     string
	Score       string
	StatusLabel string
}

func ToWishlistForecastView(item *WishlistForecast) *WishlistForecastView {
	return &WishlistForecastView{
		CodeText:    item.Code,
		Label:       item.Label,
		Attempts:    strconv.Itoa(item.Attempts),
		Priority:    strconv.Itoa(item.Priority),
		Summary:     item.Summary,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistForecastViews(items []*WishlistForecast) []*WishlistForecastView {
	views := []*WishlistForecastView{}
	for _, item := range items {
		views = append(views, ToWishlistForecastView(item))
	}
	return views
}

func SumWishlistForecastView(view *WishlistForecastView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedPriority) + parsedScore, nil
}

func WishlistForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeWishlistForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWishlistForecastCode puts a wishlist forecast code in its canonical WF- form.
func NormalizeWishlistForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WF-") {
		return clean
	}
	return fmt.Sprintf("WF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWishlistForecast runs the default retry policy against a probe that succeeds late.
func ProbeWishlistForecast() int {
	policy := retry.DefaultPolicy("wishlist-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
