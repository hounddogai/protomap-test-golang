package manifest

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

// PreferenceMappingStatus where a preference mapping is in its life cycle.
type PreferenceMappingStatus string

const (
	PreferenceMappingStatusProposed  PreferenceMappingStatus = "proposed"
	PreferenceMappingStatusApproved  PreferenceMappingStatus = "approved"
	PreferenceMappingStatusRejected  PreferenceMappingStatus = "rejected"
	PreferenceMappingStatusWithdrawn PreferenceMappingStatus = "withdrawn"
)

// PreferenceMapping is a preference mapping as the preference team keeps it.
type PreferenceMapping struct {
	Code      string
	Title     string
	Currency  string
	TaxCode   string
	GraceDays int
	Sequence  int
	Cost      float64
	Active    bool
	Approved  bool
	Status    PreferenceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceMapping) IsTerminal() bool {
	switch p.Status {
	case PreferenceMappingStatusWithdrawn:
		return true
	}
	return false
}

func (p *PreferenceMapping) CanMoveTo(next PreferenceMappingStatus) bool {
	switch p.Status {
	case PreferenceMappingStatusProposed:
		return next == PreferenceMappingStatusApproved || next == PreferenceMappingStatusRejected
	case PreferenceMappingStatusApproved:
		switch next {
		case PreferenceMappingStatusRejected, PreferenceMappingStatusWithdrawn:
			return true
		}
		return false
	case PreferenceMappingStatusRejected:
		switch next {
		case PreferenceMappingStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceMapping) MoveTo(next PreferenceMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceMapping) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PreferenceMapping) AdjustedVolume() float64 {
	return math.Round(float64(p.Sequence)*float64(p.GraceDays)*100) / 100
}

func (p *PreferenceMapping) Copy() *PreferenceMapping {
	return &PreferenceMapping{
		Code:      p.Code,
		Title:     p.Title,
		Currency:  p.Currency,
		TaxCode:   p.TaxCode,
		GraceDays: p.GraceDays,
		Sequence:  p.Sequence,
		Cost:      p.Cost,
		Active:    p.Active,
		Approved:  p.Approved,
		Status:    p.Status,
	}
}

func (p *PreferenceMapping) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPreferenceMapping starts a preference mapping in status proposed.
func NewPreferenceMapping(code string, title string) *PreferenceMapping {
	return &PreferenceMapping{
		Code:      code,
		Title:     title,
		Currency:  "",
		TaxCode:   "",
		GraceDays: 0,
		Sequence:  0,
		Cost:      0.0,
		Active:    false,
		Approved:  false,
		Status:    PreferenceMappingStatusProposed,
	}
}

// PreferenceMappingRule is a rule a preference mapping must pass. Check returns its problems, or none.
type PreferenceMappingRule interface {
	Check(item *PreferenceMapping) []string
}

type PreferenceMappingTaxCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceMappingRule = (*PreferenceMappingTaxCodeLengthRule)(nil)

func (p *PreferenceMappingTaxCodeLengthRule) Check(item *PreferenceMapping) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceMappingRequiredTaxCodeRule struct {
	Message string
}

var _ PreferenceMappingRule = (*PreferenceMappingRequiredTaxCodeRule)(nil)

func (p *PreferenceMappingRequiredTaxCodeRule) Check(item *PreferenceMapping) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceMappingRequiredCurrencyRule struct {
	Message string
}

var _ PreferenceMappingRule = (*PreferenceMappingRequiredCurrencyRule)(nil)

func (p *PreferenceMappingRequiredCurrencyRule) Check(item *PreferenceMapping) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PreferenceMappingValidator runs every rule of a preference mapping.
type PreferenceMappingValidator struct {
	Rules []PreferenceMappingRule
}

func (p *PreferenceMappingValidator) Validate(item *PreferenceMapping) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceMappingValidator) RequireValid(item *PreferenceMapping) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceMappingValidator) ValidateAll(items []*PreferenceMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceMappingValidator() *PreferenceMappingValidator {
	return &PreferenceMappingValidator{
		Rules: []PreferenceMappingRule{
			&PreferenceMappingTaxCodeLengthRule{MaxLength: 32},
			&PreferenceMappingRequiredTaxCodeRule{Message: "preference mapping needs this field"},
			&PreferenceMappingRequiredCurrencyRule{Message: "preference mapping needs a value"},
		},
	}
}

// PreferenceMappingFactor is one step of the preference mapping calculation.
type PreferenceMappingFactor interface {
	Describe() string
	Adjust(item *PreferenceMapping, value float64) float64
}

type PercentPreferenceMappingAdjuster struct {
	Percent float64
}

var _ PreferenceMappingFactor = (*PercentPreferenceMappingAdjuster)(nil)

func (p *PercentPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceMappingAdjuster) Adjust(item *PreferenceMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPreferenceMappingAdjuster struct {
	Step float64
}

var _ PreferenceMappingFactor = (*RoundingPreferenceMappingAdjuster)(nil)

func (r *RoundingPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceMappingAdjuster) Adjust(item *PreferenceMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PreferenceMappingCostOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceMappingFactor = (*PreferenceMappingCostOffsetAdjuster)(nil)

func (p *PreferenceMappingCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PreferenceMappingCostOffsetAdjuster) Adjust(item *PreferenceMapping, value float64) float64 {
	return value + item.Cost*p.Weight
}

// PreferenceMappingEngine runs the preference mapping steps in order and keeps a trace of each.
type PreferenceMappingEngine struct {
	Steps   []PreferenceMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceMappingEngine) Evaluate(item *PreferenceMapping) float64 {
	current := item.AdjustedVolume()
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

func (p *PreferenceMappingEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceMappingEngine) EvaluateAll(items []*PreferenceMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPreferenceMappingEngine() *PreferenceMappingEngine {
	return &PreferenceMappingEngine{
		Steps: []PreferenceMappingFactor{
			&PercentPreferenceMappingAdjuster{Percent: -3.5},
			&RoundingPreferenceMappingAdjuster{Step: 5.0},
			&PreferenceMappingCostOffsetAdjuster{Weight: 0.02},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 4334.6,
	}
}

// PreferenceMappingView how screens and exports show a preference mapping.
type PreferenceMappingView struct {
	Code         string
	Title        string
	CurrencyText string
	TaxCode      string
	GraceDays    string
	Sequence     string
	Cost         string
	Active       string
	ApprovedText string
	StatusLabel  string
}

func ToPreferenceMappingView(item *PreferenceMapping) *PreferenceMappingView {
	return &PreferenceMappingView{
		Code:         item.Code,
		Title:        item.Title,
		CurrencyText: item.Currency,
		TaxCode:      text.Truncate(item.TaxCode, 64),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Sequence:     strconv.Itoa(item.Sequence),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceMappingViews(items []*PreferenceMapping) []*PreferenceMappingView {
	views := []*PreferenceMappingView{}
	for _, item := range items {
		views = append(views, ToPreferenceMappingView(item))
	}
	return views
}

func SumPreferenceMappingView(view *PreferenceMappingView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedSequence) + parsedCost, nil
}

// PreferenceMappingReport totals of preference mappings by title.
type PreferenceMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceMappingReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPreferenceMappingReport(title string, items []*PreferenceMapping, clockValue clock.Clock) *PreferenceMappingReport {
	groups := collections.GroupBy(items, func(entry *PreferenceMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PreferenceMapping) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PreferenceMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PreferenceMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PreferenceMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
