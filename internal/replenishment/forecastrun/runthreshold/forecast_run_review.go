package runthreshold

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunReviewStatus where a forecast run review is in its life cycle.
type ForecastRunReviewStatus string

const (
	ForecastRunReviewStatusDraft     ForecastRunReviewStatus = "draft"
	ForecastRunReviewStatusPending   ForecastRunReviewStatus = "pending"
	ForecastRunReviewStatusActive    ForecastRunReviewStatus = "active"
	ForecastRunReviewStatusSuspended ForecastRunReviewStatus = "suspended"
	ForecastRunReviewStatusClosed    ForecastRunReviewStatus = "closed"
)

// ForecastRunReview is one forecast run review, with what the planners need to act on it.
type ForecastRunReview struct {
	Code       string
	Name       string
	Locale     string
	Country    string
	BasketSize int
	Status     ForecastRunReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunReview) IsTerminal() bool {
	switch f.Status {
	case ForecastRunReviewStatusClosed:
		return true
	}
	return false
}

func (f *ForecastRunReview) CanMoveTo(next ForecastRunReviewStatus) bool {
	switch f.Status {
	case ForecastRunReviewStatusDraft:
		switch next {
		case ForecastRunReviewStatusClosed:
			return true
		}
		return false
	case ForecastRunReviewStatusPending:
		switch next {
		case ForecastRunReviewStatusActive:
			return true
		}
		return false
	case ForecastRunReviewStatusActive:
		return next == ForecastRunReviewStatusSuspended || next == ForecastRunReviewStatusClosed
	case ForecastRunReviewStatusSuspended:
		return next == ForecastRunReviewStatusClosed
	}
	return false
}

func (f *ForecastRunReview) MoveTo(next ForecastRunReviewStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run review %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunReview) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *ForecastRunReview) MeasuredValue() float64 {
	return float64(f.BasketSize)
}

func (f *ForecastRunReview) Copy() *ForecastRunReview {
	return &ForecastRunReview{
		Code:       f.Code,
		Name:       f.Name,
		Locale:     f.Locale,
		Country:    f.Country,
		BasketSize: f.BasketSize,
		Status:     f.Status,
	}
}

func (f *ForecastRunReview) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewForecastRunReview starts a forecast run review in status draft.
func NewForecastRunReview(code string, name string) *ForecastRunReview {
	return &ForecastRunReview{
		Code:       code,
		Name:       name,
		Locale:     "",
		Country:    "",
		BasketSize: 0,
		Status:     ForecastRunReviewStatusDraft,
	}
}

// ForecastRunReviewRule is a rule a forecast run review must pass. Check returns its problems, or none.
type ForecastRunReviewRule interface {
	Check(item *ForecastRunReview) []string
}

type ForecastRunReviewRequiredCodeRule struct {
	Message string
}

var _ ForecastRunReviewRule = (*ForecastRunReviewRequiredCodeRule)(nil)

func (f *ForecastRunReviewRequiredCodeRule) Check(item *ForecastRunReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunReviewRequiredLocaleRule struct {
	Message string
}

var _ ForecastRunReviewRule = (*ForecastRunReviewRequiredLocaleRule)(nil)

func (f *ForecastRunReviewRequiredLocaleRule) Check(item *ForecastRunReview) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunReviewRequiredCountryRule struct {
	Message string
}

var _ ForecastRunReviewRule = (*ForecastRunReviewRequiredCountryRule)(nil)

func (f *ForecastRunReviewRequiredCountryRule) Check(item *ForecastRunReview) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// ForecastRunReviewValidator runs every rule of a forecast run review.
type ForecastRunReviewValidator struct {
	Rules []ForecastRunReviewRule
}

func (f *ForecastRunReviewValidator) Validate(item *ForecastRunReview) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunReviewValidator) RequireValid(item *ForecastRunReview) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunReviewValidator) ValidateAll(items []*ForecastRunReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunReviewValidator() *ForecastRunReviewValidator {
	return &ForecastRunReviewValidator{
		Rules: []ForecastRunReviewRule{
			&ForecastRunReviewRequiredCodeRule{Message: "forecast run review needs an entry"},
			&ForecastRunReviewRequiredLocaleRule{Message: "forecast run review needs this field"},
			&ForecastRunReviewRequiredCountryRule{Message: "forecast run review needs a value"},
		},
	}
}

// ForecastRunReviewFactor is one step of the forecast run review calculation.
type ForecastRunReviewFactor interface {
	Describe() string
	Adjust(item *ForecastRunReview, value float64) float64
}

type LocaleForecastRunReviewAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunReviewFactor = (*LocaleForecastRunReviewAdjuster)(nil)

func (l *LocaleForecastRunReviewAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleForecastRunReviewAdjuster) Adjust(item *ForecastRunReview, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ForecastRunReviewBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunReviewFactor = (*ForecastRunReviewBasketSizeOffsetAdjuster)(nil)

func (f *ForecastRunReviewBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", f.Weight)
}

func (f *ForecastRunReviewBasketSizeOffsetAdjuster) Adjust(item *ForecastRunReview, value float64) float64 {
	return value + float64(item.BasketSize)*f.Weight
}

type CapForecastRunReviewAdjuster struct {
	Cap float64
}

var _ ForecastRunReviewFactor = (*CapForecastRunReviewAdjuster)(nil)

func (c *CapForecastRunReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunReviewAdjuster) Adjust(item *ForecastRunReview, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingForecastRunReviewAdjuster struct {
	Step float64
}

var _ ForecastRunReviewFactor = (*RoundingForecastRunReviewAdjuster)(nil)

func (r *RoundingForecastRunReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunReviewAdjuster) Adjust(item *ForecastRunReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedForecastRunReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunReviewFactor = (*FlaggedForecastRunReviewAdjuster)(nil)

func (f *FlaggedForecastRunReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunReviewAdjuster) Adjust(item *ForecastRunReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ForecastRunReviewEngine runs the forecast run review steps in order and keeps a trace of each.
type ForecastRunReviewEngine struct {
	Steps   []ForecastRunReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunReviewEngine) Evaluate(item *ForecastRunReview) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *ForecastRunReviewEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunReviewEngine) EvaluateAll(items []*ForecastRunReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultForecastRunReviewEngine(flagsValue *flags.Registry) *ForecastRunReviewEngine {
	return &ForecastRunReviewEngine{
		Steps: []ForecastRunReviewFactor{
			&LocaleForecastRunReviewAdjuster{Factors: map[string]float64{"retail": 0.87}},
			&ForecastRunReviewBasketSizeOffsetAdjuster{Weight: 0.45},
			&CapForecastRunReviewAdjuster{Cap: 33783.0},
			&RoundingForecastRunReviewAdjuster{Step: 0.5},
			&FlaggedForecastRunReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-review-lenient",
				Percent: 9.9,
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 89782.3,
	}
}

// ForecastRunReviewReport totals of forecast run reviews by locale.
type ForecastRunReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunReviewReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunReviewReport(title string, items []*ForecastRunReview, clockValue clock.Clock) *ForecastRunReviewReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunReview) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ForecastRunReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyForecastRunReview names the band a forecast run review score falls in.
func ClassifyForecastRunReview(score float64) string {
	if score < 70.7 {
		return "high"
	}
	if score < 85.5 {
		return "low"
	}
	if score < 94.9 {
		return "medium"
	}
	return "critical"
}

// NormalizeForecastRunReviewCode puts a forecast run review code in its canonical FRR- form.
func NormalizeForecastRunReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRR-") {
		return clean
	}
	return fmt.Sprintf("FRR-%v", strings.ReplaceAll(clean, " ", "-"))
}
