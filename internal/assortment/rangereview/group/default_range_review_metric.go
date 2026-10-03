package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultRangeReviewMetricStatus where a default range review metric is in its life cycle.
type DefaultRangeReviewMetricStatus string

const (
	DefaultRangeReviewMetricStatusProposed  DefaultRangeReviewMetricStatus = "proposed"
	DefaultRangeReviewMetricStatusApproved  DefaultRangeReviewMetricStatus = "approved"
	DefaultRangeReviewMetricStatusRejected  DefaultRangeReviewMetricStatus = "rejected"
	DefaultRangeReviewMetricStatusWithdrawn DefaultRangeReviewMetricStatus = "withdrawn"
)

// DefaultRangeReviewMetric is a default range review metric. Its code is unique within a tenant.
type DefaultRangeReviewMetric struct {
	Code            string
	Title           string
	DurationMinutes int
	Visible         bool
	ExternalRef     string
	PromoCode       string
	Phone           string
	Currency        string
	StartsAt        int
	Status          DefaultRangeReviewMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultRangeReviewMetric) IsTerminal() bool {
	switch d.Status {
	case DefaultRangeReviewMetricStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultRangeReviewMetric) CanMoveTo(next DefaultRangeReviewMetricStatus) bool {
	switch d.Status {
	case DefaultRangeReviewMetricStatusProposed:
		switch next {
		case DefaultRangeReviewMetricStatusRejected, DefaultRangeReviewMetricStatusWithdrawn:
			return true
		}
		return false
	case DefaultRangeReviewMetricStatusApproved:
		switch next {
		case DefaultRangeReviewMetricStatusRejected:
			return true
		}
		return false
	case DefaultRangeReviewMetricStatusRejected:
		switch next {
		case DefaultRangeReviewMetricStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultRangeReviewMetric) MoveTo(next DefaultRangeReviewMetricStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default range review metric %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultRangeReviewMetric) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DefaultRangeReviewMetric) AdjustedVolume() float64 {
	return math.Round((float64(d.DurationMinutes)+float64(d.StartsAt))*100) / 100
}

func (d *DefaultRangeReviewMetric) Copy() *DefaultRangeReviewMetric {
	return &DefaultRangeReviewMetric{
		Code:            d.Code,
		Title:           d.Title,
		DurationMinutes: d.DurationMinutes,
		Visible:         d.Visible,
		ExternalRef:     d.ExternalRef,
		PromoCode:       d.PromoCode,
		Phone:           d.Phone,
		Currency:        d.Currency,
		StartsAt:        d.StartsAt,
		Status:          d.Status,
	}
}

func (d *DefaultRangeReviewMetric) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultRangeReviewMetric starts a default range review metric in status proposed.
func NewDefaultRangeReviewMetric(code string, title string) *DefaultRangeReviewMetric {
	return &DefaultRangeReviewMetric{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Visible:         false,
		ExternalRef:     "",
		PromoCode:       "",
		Phone:           "",
		Currency:        "",
		StartsAt:        0,
		Status:          DefaultRangeReviewMetricStatusProposed,
	}
}

// DefaultRangeReviewMetricRule is a rule a default range review metric must pass. Check returns its problems,
// or none.
type DefaultRangeReviewMetricRule interface {
	Check(item *DefaultRangeReviewMetric) []string
}

type DefaultRangeReviewMetricRequiredExternalRefRule struct {
	Message string
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricRequiredExternalRefRule)(nil)

func (d *DefaultRangeReviewMetricRequiredExternalRefRule) Check(item *DefaultRangeReviewMetric) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultRangeReviewMetricExternalRefLengthRule struct {
	MaxLength int
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricExternalRefLengthRule)(nil)

func (d *DefaultRangeReviewMetricExternalRefLengthRule) Check(item *DefaultRangeReviewMetric) []string {
	size := len(item.ExternalRef)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultRangeReviewMetricPromoCodeLengthRule struct {
	MaxLength int
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricPromoCodeLengthRule)(nil)

func (d *DefaultRangeReviewMetricPromoCodeLengthRule) Check(item *DefaultRangeReviewMetric) []string {
	size := len(item.PromoCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultRangeReviewMetricDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricDurationMinutesRangeRule)(nil)

func (d *DefaultRangeReviewMetricDurationMinutesRangeRule) Check(item *DefaultRangeReviewMetric) []string {
	value := item.DurationMinutes
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultRangeReviewMetricCodeLengthRule struct {
	MaxLength int
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricCodeLengthRule)(nil)

func (d *DefaultRangeReviewMetricCodeLengthRule) Check(item *DefaultRangeReviewMetric) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultRangeReviewMetricRequiredTitleRule struct {
	Message string
}

var _ DefaultRangeReviewMetricRule = (*DefaultRangeReviewMetricRequiredTitleRule)(nil)

func (d *DefaultRangeReviewMetricRequiredTitleRule) Check(item *DefaultRangeReviewMetric) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultRangeReviewMetricValidator runs every rule of a default range review metric.
type DefaultRangeReviewMetricValidator struct {
	Rules []DefaultRangeReviewMetricRule
}

func (d *DefaultRangeReviewMetricValidator) Validate(item *DefaultRangeReviewMetric) []string {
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

func (d *DefaultRangeReviewMetricValidator) RequireValid(item *DefaultRangeReviewMetric) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultRangeReviewMetricValidator) ValidateAll(items []*DefaultRangeReviewMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultRangeReviewMetricValidator() *DefaultRangeReviewMetricValidator {
	return &DefaultRangeReviewMetricValidator{
		Rules: []DefaultRangeReviewMetricRule{
			&DefaultRangeReviewMetricRequiredExternalRefRule{
				Message: "default range review metric needs a value",
			},
			&DefaultRangeReviewMetricExternalRefLengthRule{MaxLength: 255},
			&DefaultRangeReviewMetricPromoCodeLengthRule{MaxLength: 16},
			&DefaultRangeReviewMetricDurationMinutesRangeRule{Min: 32, Max: 86400},
			&DefaultRangeReviewMetricCodeLengthRule{MaxLength: 16},
			&DefaultRangeReviewMetricRequiredTitleRule{Message: "default range review metric needs an entry"},
		},
	}
}

// DefaultRangeReviewMetricFactor is one step of the default range review metric calculation.
type DefaultRangeReviewMetricFactor interface {
	Describe() string
	Adjust(item *DefaultRangeReviewMetric, value float64) float64
}

type PercentDefaultRangeReviewMetricAdjuster struct {
	Percent float64
}

var _ DefaultRangeReviewMetricFactor = (*PercentDefaultRangeReviewMetricAdjuster)(nil)

func (p *PercentDefaultRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingDefaultRangeReviewMetricAdjuster struct {
	Step float64
}

var _ DefaultRangeReviewMetricFactor = (*RoundingDefaultRangeReviewMetricAdjuster)(nil)

func (r *RoundingDefaultRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDefaultRangeReviewMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultRangeReviewMetricFactor = (*FlaggedDefaultRangeReviewMetricAdjuster)(nil)

func (f *FlaggedDefaultRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDefaultRangeReviewMetricAdjuster struct {
	Cap float64
}

var _ DefaultRangeReviewMetricFactor = (*CapDefaultRangeReviewMetricAdjuster)(nil)

func (c *CapDefaultRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	return min(value, c.Cap)
}

type TitleDefaultRangeReviewMetricAdjuster struct {
	Factors map[string]float64
}

var _ DefaultRangeReviewMetricFactor = (*TitleDefaultRangeReviewMetricAdjuster)(nil)

func (tdrrma *TitleDefaultRangeReviewMetricAdjuster) Describe() string {
	return "by title"
}

func (tdrrma *TitleDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	factor, ok := tdrrma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDefaultRangeReviewMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultRangeReviewMetricFactor = (*TieredDefaultRangeReviewMetricAdjuster)(nil)

func (tdrrma *TieredDefaultRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdrrma.Bounds))
}

func (tdrrma *TieredDefaultRangeReviewMetricAdjuster) Adjust(item *DefaultRangeReviewMetric, value float64) float64 {
	for index := range len(tdrrma.Bounds) {
		if value <= tdrrma.Bounds[index] && index < len(tdrrma.Rates) {
			return value * tdrrma.Rates[index]
		}
	}
	return value
}

// DefaultRangeReviewMetricEngine runs the default range review metric steps in order and keeps a trace of
// each.
type DefaultRangeReviewMetricEngine struct {
	Steps   []DefaultRangeReviewMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultRangeReviewMetricEngine) Evaluate(item *DefaultRangeReviewMetric) float64 {
	current := item.AdjustedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultRangeReviewMetricEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultRangeReviewMetricEngine) EvaluateAll(items []*DefaultRangeReviewMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultRangeReviewMetricEngine(flagsValue *flags.Registry) *DefaultRangeReviewMetricEngine {
	return &DefaultRangeReviewMetricEngine{
		Steps: []DefaultRangeReviewMetricFactor{
			&PercentDefaultRangeReviewMetricAdjuster{Percent: 12.2},
			&RoundingDefaultRangeReviewMetricAdjuster{Step: 0.05},
			&FlaggedDefaultRangeReviewMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "default-range-review-metric-tiered",
				Percent: 9.1,
			},
			&CapDefaultRangeReviewMetricAdjuster{Cap: 35110.0},
			&TitleDefaultRangeReviewMetricAdjuster{Factors: map[string]float64{"north": 0.78}},
			&TieredDefaultRangeReviewMetricAdjuster{
				Bounds: []float64{3056.0, 9284.0},
				Rates:  []float64{1.18, 1.18},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 47004.8,
	}
}

// DefaultRangeReviewMetricReport totals of default range review metrics by title.
type DefaultRangeReviewMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultRangeReviewMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultRangeReviewMetricReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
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

func BuildDefaultRangeReviewMetricReport(title string, items []*DefaultRangeReviewMetric, clockValue clock.Clock) *DefaultRangeReviewMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &DefaultRangeReviewMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultRangeReviewMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ClassifyDefaultRangeReviewMetric names the band a default range review metric score falls in.
func ClassifyDefaultRangeReviewMetric(score float64) string {
	if score < 4.8 {
		return "low"
	}
	if score < 9.9 {
		return "elevated"
	}
	if score < 45.3 {
		return "high"
	}
	if score < 89.4 {
		return "medium"
	}
	return "ok"
}
