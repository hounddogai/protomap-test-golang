// Package summary holds the buy box summary records of marketplace's buy box work, and the rules, stores, and
// calculations around them.
package summary

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxSummaryStatus where a buy box summary is in its life cycle.
type BuyBoxSummaryStatus string

const (
	BuyBoxSummaryStatusProposed  BuyBoxSummaryStatus = "proposed"
	BuyBoxSummaryStatusApproved  BuyBoxSummaryStatus = "approved"
	BuyBoxSummaryStatusRejected  BuyBoxSummaryStatus = "rejected"
	BuyBoxSummaryStatusWithdrawn BuyBoxSummaryStatus = "withdrawn"
)

// BuyBoxSummary is the record of a buy box summary and its current status.
type BuyBoxSummary struct {
	Code       string
	Name       string
	Phone      string
	GraceDays  int
	Attributes map[string]string
	Tags       []string
	Source     string
	Status     BuyBoxSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxSummary) IsTerminal() bool {
	switch b.Status {
	case BuyBoxSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (b *BuyBoxSummary) CanMoveTo(next BuyBoxSummaryStatus) bool {
	switch b.Status {
	case BuyBoxSummaryStatusProposed:
		return next == BuyBoxSummaryStatusWithdrawn
	case BuyBoxSummaryStatusApproved:
		return next == BuyBoxSummaryStatusRejected || next == BuyBoxSummaryStatusWithdrawn
	case BuyBoxSummaryStatusRejected:
		return next == BuyBoxSummaryStatusWithdrawn
	}
	return false
}

func (b *BuyBoxSummary) MoveTo(next BuyBoxSummaryStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box summary %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxSummary) Label() string {
	return fmt.Sprintf("%v %v", "buy box summary", b.Code)
}

func (b *BuyBoxSummary) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BuyBoxSummary) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BuyBoxSummary) MeasuredValue() float64 {
	return float64(b.GraceDays)
}

func (b *BuyBoxSummary) Copy() *BuyBoxSummary {
	return &BuyBoxSummary{
		Code:       b.Code,
		Name:       b.Name,
		Phone:      b.Phone,
		GraceDays:  b.GraceDays,
		Attributes: b.Attributes,
		Tags:       b.Tags,
		Source:     b.Source,
		Status:     b.Status,
	}
}

func (b *BuyBoxSummary) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBuyBoxSummary starts a buy box summary in status proposed.
func NewBuyBoxSummary(code string, name string) *BuyBoxSummary {
	return &BuyBoxSummary{
		Code:       code,
		Name:       name,
		Phone:      "",
		GraceDays:  0,
		Attributes: map[string]string{},
		Tags:       []string{},
		Source:     "",
		Status:     BuyBoxSummaryStatusProposed,
	}
}

// BuyBoxSummaryRule is a rule a buy box summary must pass. Check returns its problems, or none.
type BuyBoxSummaryRule interface {
	Check(item *BuyBoxSummary) []string
}

type BuyBoxSummaryRequiredPhoneRule struct {
	Message string
}

var _ BuyBoxSummaryRule = (*BuyBoxSummaryRequiredPhoneRule)(nil)

func (b *BuyBoxSummaryRequiredPhoneRule) Check(item *BuyBoxSummary) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxSummaryCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxSummaryRule = (*BuyBoxSummaryCodePrefixRule)(nil)

func (b *BuyBoxSummaryCodePrefixRule) Check(item *BuyBoxSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BuyBoxSummaryAllowedNameRule struct {
	Allowed []string
}

var _ BuyBoxSummaryRule = (*BuyBoxSummaryAllowedNameRule)(nil)

func (b *BuyBoxSummaryAllowedNameRule) Check(item *BuyBoxSummary) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type BuyBoxSummaryRequiredSourceRule struct {
	Message string
}

var _ BuyBoxSummaryRule = (*BuyBoxSummaryRequiredSourceRule)(nil)

func (b *BuyBoxSummaryRequiredSourceRule) Check(item *BuyBoxSummary) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxSummaryValidator runs every rule of a buy box summary.
type BuyBoxSummaryValidator struct {
	Rules []BuyBoxSummaryRule
}

func (b *BuyBoxSummaryValidator) Validate(item *BuyBoxSummary) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxSummaryValidator) RequireValid(item *BuyBoxSummary) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxSummaryValidator) ValidateAll(items []*BuyBoxSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxSummaryValidator() *BuyBoxSummaryValidator {
	return &BuyBoxSummaryValidator{
		Rules: []BuyBoxSummaryRule{
			&BuyBoxSummaryRequiredPhoneRule{Message: "buy box summary needs this field"},
			&BuyBoxSummaryCodePrefixRule{Prefix: "X"},
			&BuyBoxSummaryAllowedNameRule{Allowed: []string{"fallback"}},
			&BuyBoxSummaryRequiredSourceRule{Message: "buy box summary needs this field"},
		},
	}
}

// BuyBoxSummaryAdjuster is one step of the buy box summary calculation.
type BuyBoxSummaryAdjuster interface {
	Describe() string
	Adjust(item *BuyBoxSummary, value float64) float64
}

type PercentBuyBoxSummaryAdjuster struct {
	Percent float64
}

var _ BuyBoxSummaryAdjuster = (*PercentBuyBoxSummaryAdjuster)(nil)

func (p *PercentBuyBoxSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBuyBoxSummaryAdjuster) Adjust(item *BuyBoxSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBuyBoxSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxSummaryAdjuster = (*TieredBuyBoxSummaryAdjuster)(nil)

func (tbbsa *TieredBuyBoxSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbsa.Bounds))
}

func (tbbsa *TieredBuyBoxSummaryAdjuster) Adjust(item *BuyBoxSummary, value float64) float64 {
	for index := range len(tbbsa.Bounds) {
		if value <= tbbsa.Bounds[index] && index < len(tbbsa.Rates) {
			return value * tbbsa.Rates[index]
		}
	}
	return value
}

type RoundingBuyBoxSummaryAdjuster struct {
	Step float64
}

var _ BuyBoxSummaryAdjuster = (*RoundingBuyBoxSummaryAdjuster)(nil)

func (r *RoundingBuyBoxSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxSummaryAdjuster) Adjust(item *BuyBoxSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BuyBoxSummaryEngine runs the buy box summary steps in order and keeps a trace of each.
type BuyBoxSummaryEngine struct {
	Steps   []BuyBoxSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxSummaryEngine) Run(item *BuyBoxSummary) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxSummaryEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxSummaryEngine) EvaluateAll(items []*BuyBoxSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBuyBoxSummaryEngine() *BuyBoxSummaryEngine {
	return &BuyBoxSummaryEngine{
		Steps: []BuyBoxSummaryAdjuster{
			&PercentBuyBoxSummaryAdjuster{Percent: 24.4},
			&TieredBuyBoxSummaryAdjuster{Bounds: []float64{1166.0, 2957.0}, Rates: []float64{1.18, 1.01}},
			&RoundingBuyBoxSummaryAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 45944.7,
	}
}

// BuyBoxSummaryReport totals of buy box summaries by source.
type BuyBoxSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxSummaryReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxSummaryReport(title string, items []*BuyBoxSummary, clockValue clock.Clock) *BuyBoxSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &BuyBoxSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BuyBoxSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// BuyBoxSummaryBudgetFit counts how many amounts fit in a budget of 49268.0, in order.
func BuyBoxSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49268.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
