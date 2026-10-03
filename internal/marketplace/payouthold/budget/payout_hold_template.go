package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldTemplateStatus where a payout hold template is in its life cycle.
type PayoutHoldTemplateStatus string

const (
	PayoutHoldTemplateStatusOpen     PayoutHoldTemplateStatus = "open"
	PayoutHoldTemplateStatusInReview PayoutHoldTemplateStatus = "in_review"
	PayoutHoldTemplateStatusResolved PayoutHoldTemplateStatus = "resolved"
	PayoutHoldTemplateStatusReopened PayoutHoldTemplateStatus = "reopened"
	PayoutHoldTemplateStatusArchived PayoutHoldTemplateStatus = "archived"
)

// PayoutHoldTemplate is one payout hold template, with what the planners need to act on it.
type PayoutHoldTemplate struct {
	Code     string
	Label    string
	Checksum string
	Cost     float64
	Brand    string
	Country  string
	Locale   string
	Status   PayoutHoldTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldTemplate) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldTemplateStatusArchived:
		return true
	}
	return false
}

func (p *PayoutHoldTemplate) CanMoveTo(next PayoutHoldTemplateStatus) bool {
	switch p.Status {
	case PayoutHoldTemplateStatusOpen:
		return next == PayoutHoldTemplateStatusResolved
	case PayoutHoldTemplateStatusInReview:
		switch next {
		case PayoutHoldTemplateStatusResolved, PayoutHoldTemplateStatusReopened:
			return true
		}
		return false
	case PayoutHoldTemplateStatusResolved:
		switch next {
		case PayoutHoldTemplateStatusReopened:
			return true
		}
		return false
	case PayoutHoldTemplateStatusReopened:
		switch next {
		case PayoutHoldTemplateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldTemplate) MoveTo(next PayoutHoldTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PayoutHoldTemplate) MeasuredValue() float64 {
	return p.Cost
}

func (p *PayoutHoldTemplate) Copy() *PayoutHoldTemplate {
	return &PayoutHoldTemplate{
		Code:     p.Code,
		Label:    p.Label,
		Checksum: p.Checksum,
		Cost:     p.Cost,
		Brand:    p.Brand,
		Country:  p.Country,
		Locale:   p.Locale,
		Status:   p.Status,
	}
}

func (p *PayoutHoldTemplate) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPayoutHoldTemplate starts a payout hold template in status open.
func NewPayoutHoldTemplate(code string, label string) *PayoutHoldTemplate {
	return &PayoutHoldTemplate{
		Code:     code,
		Label:    label,
		Checksum: "",
		Cost:     0.0,
		Brand:    "",
		Country:  "",
		Locale:   "",
		Status:   PayoutHoldTemplateStatusOpen,
	}
}

// PayoutHoldTemplateRule is a rule a payout hold template must pass. Check returns its problems, or none.
type PayoutHoldTemplateRule interface {
	Check(item *PayoutHoldTemplate) []string
}

type PayoutHoldTemplateLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTemplateRule = (*PayoutHoldTemplateLabelLengthRule)(nil)

func (p *PayoutHoldTemplateLabelLengthRule) Check(item *PayoutHoldTemplate) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldTemplateAllowedCodeRule struct {
	Allowed []string
}

var _ PayoutHoldTemplateRule = (*PayoutHoldTemplateAllowedCodeRule)(nil)

func (p *PayoutHoldTemplateAllowedCodeRule) Check(item *PayoutHoldTemplate) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type PayoutHoldTemplateChecksumLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTemplateRule = (*PayoutHoldTemplateChecksumLengthRule)(nil)

func (p *PayoutHoldTemplateChecksumLengthRule) Check(item *PayoutHoldTemplate) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldTemplateRequiredChecksumRule struct {
	Message string
}

var _ PayoutHoldTemplateRule = (*PayoutHoldTemplateRequiredChecksumRule)(nil)

func (p *PayoutHoldTemplateRequiredChecksumRule) Check(item *PayoutHoldTemplate) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldTemplateBrandLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTemplateRule = (*PayoutHoldTemplateBrandLengthRule)(nil)

func (p *PayoutHoldTemplateBrandLengthRule) Check(item *PayoutHoldTemplate) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldTemplateValidator runs every rule of a payout hold template.
type PayoutHoldTemplateValidator struct {
	Rules []PayoutHoldTemplateRule
}

func (p *PayoutHoldTemplateValidator) Validate(item *PayoutHoldTemplate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldTemplateValidator) RequireValid(item *PayoutHoldTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldTemplateValidator) ValidateAll(items []*PayoutHoldTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldTemplateValidator() *PayoutHoldTemplateValidator {
	return &PayoutHoldTemplateValidator{
		Rules: []PayoutHoldTemplateRule{
			&PayoutHoldTemplateLabelLengthRule{MaxLength: 120},
			&PayoutHoldTemplateAllowedCodeRule{Allowed: []string{"manual", "manual", "regional"}},
			&PayoutHoldTemplateChecksumLengthRule{MaxLength: 32},
			&PayoutHoldTemplateRequiredChecksumRule{Message: "payout hold template needs an entry"},
			&PayoutHoldTemplateBrandLengthRule{MaxLength: 80},
		},
	}
}

// PayoutHoldTemplateModifier is one step of the payout hold template calculation.
type PayoutHoldTemplateModifier interface {
	Describe() string
	Adjust(item *PayoutHoldTemplate, value float64) float64
}

type RoundingPayoutHoldTemplateAdjuster struct {
	Step float64
}

var _ PayoutHoldTemplateModifier = (*RoundingPayoutHoldTemplateAdjuster)(nil)

func (r *RoundingPayoutHoldTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldTemplateAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PayoutHoldTemplateCostOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldTemplateModifier = (*PayoutHoldTemplateCostOffsetAdjuster)(nil)

func (p *PayoutHoldTemplateCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PayoutHoldTemplateCostOffsetAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	return value + item.Cost*p.Weight
}

type TieredPayoutHoldTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldTemplateModifier = (*TieredPayoutHoldTemplateAdjuster)(nil)

func (tphta *TieredPayoutHoldTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphta.Bounds))
}

func (tphta *TieredPayoutHoldTemplateAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	for index := range len(tphta.Bounds) {
		if value <= tphta.Bounds[index] && index < len(tphta.Rates) {
			return value * tphta.Rates[index]
		}
	}
	return value
}

type PercentPayoutHoldTemplateAdjuster struct {
	Percent float64
}

var _ PayoutHoldTemplateModifier = (*PercentPayoutHoldTemplateAdjuster)(nil)

func (p *PercentPayoutHoldTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldTemplateAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPayoutHoldTemplateAdjuster struct {
	Minimum float64
}

var _ PayoutHoldTemplateModifier = (*MinimumPayoutHoldTemplateAdjuster)(nil)

func (m *MinimumPayoutHoldTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldTemplateAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountryPayoutHoldTemplateAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldTemplateModifier = (*CountryPayoutHoldTemplateAdjuster)(nil)

func (c *CountryPayoutHoldTemplateAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPayoutHoldTemplateAdjuster) Adjust(item *PayoutHoldTemplate, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PayoutHoldTemplateEngine runs the payout hold template steps in order and keeps a trace of each.
type PayoutHoldTemplateEngine struct {
	Steps   []PayoutHoldTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldTemplateEngine) Run(item *PayoutHoldTemplate) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PayoutHoldTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldTemplateEngine) EvaluateAll(items []*PayoutHoldTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPayoutHoldTemplateEngine() *PayoutHoldTemplateEngine {
	return &PayoutHoldTemplateEngine{
		Steps: []PayoutHoldTemplateModifier{
			&RoundingPayoutHoldTemplateAdjuster{Step: 5.0},
			&PayoutHoldTemplateCostOffsetAdjuster{Weight: 1.39},
			&TieredPayoutHoldTemplateAdjuster{Bounds: []float64{703.0, 6255.0}, Rates: []float64{0.82, 0.82}},
			&PercentPayoutHoldTemplateAdjuster{Percent: 13.6},
			&MinimumPayoutHoldTemplateAdjuster{Minimum: 45.1},
			&CountryPayoutHoldTemplateAdjuster{
				Factors: map[string]float64{"west": 0.88, "south": 0.84, "north": 1.12},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 46482.8,
	}
}

// PayoutHoldTemplateView how screens and exports show a payout hold template.
type PayoutHoldTemplateView struct {
	Code        string
	Label       string
	Checksum    string
	Cost        string
	Brand       string
	Country     string
	Locale      string
	StatusLabel string
}

func ToPayoutHoldTemplateView(item *PayoutHoldTemplate) *PayoutHoldTemplateView {
	return &PayoutHoldTemplateView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 40),
		Checksum:    item.Checksum,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Brand:       text.Truncate(item.Brand, 64),
		Country:     item.Country,
		Locale:      text.Truncate(item.Locale, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldTemplateViews(items []*PayoutHoldTemplate) []*PayoutHoldTemplateView {
	views := []*PayoutHoldTemplateView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldTemplateView(item))
	}
	return views
}

func SumPayoutHoldTemplateView(view *PayoutHoldTemplateView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCost, nil
}

// PayoutHoldTemplateReport totals of payout hold templates by country.
type PayoutHoldTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldTemplateReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPayoutHoldTemplateReport(title string, items []*PayoutHoldTemplate, clockValue clock.Clock) *PayoutHoldTemplateReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldTemplate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePayoutHoldTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePayoutHoldTemplate runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldTemplate() int {
	policy := retry.DefaultPolicy("payout-hold-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
