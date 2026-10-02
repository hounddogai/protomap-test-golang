package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderReviewStatus where a price ladder review is in its life cycle.
type PriceLadderReviewStatus string

const (
	PriceLadderReviewStatusRequested PriceLadderReviewStatus = "requested"
	PriceLadderReviewStatusGranted   PriceLadderReviewStatus = "granted"
	PriceLadderReviewStatusRevoked   PriceLadderReviewStatus = "revoked"
	PriceLadderReviewStatusExpired   PriceLadderReviewStatus = "expired"
)

// PriceLadderReview is a price ladder review as the price ladder team keeps it.
type PriceLadderReview struct {
	Code         string
	Name         string
	DiscountRate float64
	EndsAt       int
	PackSize     int
	UnitPrice    float64
	Rate         float64
	Summary      string
	Aisle        string
	PromoCode    string
	ContactEmail string
	Status       PriceLadderReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderReview) IsTerminal() bool {
	switch p.Status {
	case PriceLadderReviewStatusExpired:
		return true
	}
	return false
}

func (p *PriceLadderReview) CanMoveTo(next PriceLadderReviewStatus) bool {
	switch p.Status {
	case PriceLadderReviewStatusRequested:
		return next == PriceLadderReviewStatusRevoked
	case PriceLadderReviewStatusGranted:
		return next == PriceLadderReviewStatusRevoked
	case PriceLadderReviewStatusRevoked:
		return next == PriceLadderReviewStatusExpired
	}
	return false
}

func (p *PriceLadderReview) MoveTo(next PriceLadderReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderReview) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PriceLadderReview) WeightedExposure() float64 {
	return math.Round(p.DiscountRate*p.Rate*100) / 100
}

func (p *PriceLadderReview) Copy() *PriceLadderReview {
	return &PriceLadderReview{
		Code:         p.Code,
		Name:         p.Name,
		DiscountRate: p.DiscountRate,
		EndsAt:       p.EndsAt,
		PackSize:     p.PackSize,
		UnitPrice:    p.UnitPrice,
		Rate:         p.Rate,
		Summary:      p.Summary,
		Aisle:        p.Aisle,
		PromoCode:    p.PromoCode,
		ContactEmail: p.ContactEmail,
		Status:       p.Status,
	}
}

func (p *PriceLadderReview) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceLadderReview starts a price ladder review in status requested.
func NewPriceLadderReview(code string, name string) *PriceLadderReview {
	return &PriceLadderReview{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		EndsAt:       0,
		PackSize:     0,
		UnitPrice:    0.0,
		Rate:         0.0,
		Summary:      "",
		Aisle:        "",
		PromoCode:    "",
		ContactEmail: "",
		Status:       PriceLadderReviewStatusRequested,
	}
}

// PriceLadderReviewRule is a rule a price ladder review must pass. Check returns its problems, or none.
type PriceLadderReviewRule interface {
	Check(item *PriceLadderReview) []string
}

type PriceLadderReviewCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderReviewRule = (*PriceLadderReviewCodePrefixRule)(nil)

func (p *PriceLadderReviewCodePrefixRule) Check(item *PriceLadderReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderReviewUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderReviewRule = (*PriceLadderReviewUnitPriceRangeRule)(nil)

func (p *PriceLadderReviewUnitPriceRangeRule) Check(item *PriceLadderReview) []string {
	value := item.UnitPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderReviewNameLengthRule struct {
	MaxLength int
}

var _ PriceLadderReviewRule = (*PriceLadderReviewNameLengthRule)(nil)

func (p *PriceLadderReviewNameLengthRule) Check(item *PriceLadderReview) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderReviewPackSizeRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderReviewRule = (*PriceLadderReviewPackSizeRangeRule)(nil)

func (p *PriceLadderReviewPackSizeRangeRule) Check(item *PriceLadderReview) []string {
	value := item.PackSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderReviewRequiredAisleRule struct {
	Message string
}

var _ PriceLadderReviewRule = (*PriceLadderReviewRequiredAisleRule)(nil)

func (p *PriceLadderReviewRequiredAisleRule) Check(item *PriceLadderReview) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderReviewEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderReviewRule = (*PriceLadderReviewEndsAtRangeRule)(nil)

func (p *PriceLadderReviewEndsAtRangeRule) Check(item *PriceLadderReview) []string {
	value := item.EndsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, p.Max))
	}
	return problems
}

// PriceLadderReviewValidator runs every rule of a price ladder review.
type PriceLadderReviewValidator struct {
	Rules []PriceLadderReviewRule
}

func (p *PriceLadderReviewValidator) Validate(item *PriceLadderReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderReviewValidator) RequireValid(item *PriceLadderReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderReviewValidator) ValidateAll(items []*PriceLadderReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderReviewValidator() *PriceLadderReviewValidator {
	return &PriceLadderReviewValidator{
		Rules: []PriceLadderReviewRule{
			&PriceLadderReviewCodePrefixRule{Prefix: "Q"},
			&PriceLadderReviewUnitPriceRangeRule{Min: 8.6, Max: 4630.1},
			&PriceLadderReviewNameLengthRule{MaxLength: 16},
			&PriceLadderReviewPackSizeRangeRule{Min: 1000, Max: 3600},
			&PriceLadderReviewRequiredAisleRule{Message: "price ladder review needs an entry"},
			&PriceLadderReviewEndsAtRangeRule{Min: 255, Max: 3600},
		},
	}
}

// PriceLadderReviewAdjuster is one step of the price ladder review calculation.
type PriceLadderReviewAdjuster interface {
	Describe() string
	Adjust(item *PriceLadderReview, value float64) float64
}

type TieredPriceLadderReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderReviewAdjuster = (*TieredPriceLadderReviewAdjuster)(nil)

func (tplra *TieredPriceLadderReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplra.Bounds))
}

func (tplra *TieredPriceLadderReviewAdjuster) Adjust(item *PriceLadderReview, value float64) float64 {
	for index := range len(tplra.Bounds) {
		if value <= tplra.Bounds[index] && index < len(tplra.Rates) {
			return value * tplra.Rates[index]
		}
	}
	return value
}

type MinimumPriceLadderReviewAdjuster struct {
	Minimum float64
}

var _ PriceLadderReviewAdjuster = (*MinimumPriceLadderReviewAdjuster)(nil)

func (m *MinimumPriceLadderReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderReviewAdjuster) Adjust(item *PriceLadderReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PriceLadderReviewPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderReviewAdjuster = (*PriceLadderReviewPackSizeOffsetAdjuster)(nil)

func (p *PriceLadderReviewPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", p.Weight)
}

func (p *PriceLadderReviewPackSizeOffsetAdjuster) Adjust(item *PriceLadderReview, value float64) float64 {
	return value + float64(item.PackSize)*p.Weight
}

type FlaggedPriceLadderReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderReviewAdjuster = (*FlaggedPriceLadderReviewAdjuster)(nil)

func (f *FlaggedPriceLadderReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderReviewAdjuster) Adjust(item *PriceLadderReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPriceLadderReviewAdjuster struct {
	Cap float64
}

var _ PriceLadderReviewAdjuster = (*CapPriceLadderReviewAdjuster)(nil)

func (c *CapPriceLadderReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderReviewAdjuster) Adjust(item *PriceLadderReview, value float64) float64 {
	return min(value, c.Cap)
}

// PriceLadderReviewEngine runs the price ladder review steps in order and keeps a trace of each.
type PriceLadderReviewEngine struct {
	Steps   []PriceLadderReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderReviewEngine) Compute(item *PriceLadderReview) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderReviewEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderReviewEngine) EvaluateAll(items []*PriceLadderReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceLadderReviewEngine(flagsValue *flags.Registry) *PriceLadderReviewEngine {
	return &PriceLadderReviewEngine{
		Steps: []PriceLadderReviewAdjuster{
			&TieredPriceLadderReviewAdjuster{Bounds: []float64{3515.0, 4351.0}, Rates: []float64{0.82, 0.91}},
			&MinimumPriceLadderReviewAdjuster{Minimum: 38.9},
			&PriceLadderReviewPackSizeOffsetAdjuster{Weight: 0.5},
			&FlaggedPriceLadderReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-review-legacy",
				Percent: -0.4,
			},
			&CapPriceLadderReviewAdjuster{Cap: 49537.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 51296.7,
	}
}

// PriceLadderReviewView how screens and exports show a price ladder review.
type PriceLadderReviewView struct {
	Code             string
	NameText         string
	DiscountRate     string
	EndsAt           string
	PackSize         string
	UnitPrice        string
	RateText         string
	Summary          string
	Aisle            string
	PromoCodeText    string
	ContactEmailText string
	StatusLabel      string
}

func ToPriceLadderReviewView(item *PriceLadderReview) *PriceLadderReviewView {
	return &PriceLadderReviewView{
		Code:             item.Code,
		NameText:         item.Name,
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		EndsAt:           strconv.Itoa(item.EndsAt),
		PackSize:         strconv.Itoa(item.PackSize),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Summary:          item.Summary,
		Aisle:            text.Truncate(item.Aisle, 64),
		PromoCodeText:    text.Truncate(item.PromoCode, 120),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderReviewViews(items []*PriceLadderReview) []*PriceLadderReviewView {
	views := []*PriceLadderReviewView{}
	for _, item := range items {
		views = append(views, ToPriceLadderReviewView(item))
	}
	return views
}

func SumPriceLadderReviewView(view *PriceLadderReviewView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscountRate + float64(parsedEndsAt) + float64(parsedPackSize), nil
}

// PriceLadderReviewReport totals of price ladder reviews by name.
type PriceLadderReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderReviewReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderReviewReport(title string, items []*PriceLadderReview, clockValue clock.Clock) *PriceLadderReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &PriceLadderReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePriceLadderReview runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderReview() int {
	policy := retry.DefaultPolicy("price-ladder-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceLadderReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePriceLadderReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceLadderReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
