package cohortbaseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortBatchStatus where a cohort batch is in its life cycle.
type CohortBatchStatus string

const (
	CohortBatchStatusPlanned    CohortBatchStatus = "planned"
	CohortBatchStatusScheduled  CohortBatchStatus = "scheduled"
	CohortBatchStatusInProgress CohortBatchStatus = "in_progress"
	CohortBatchStatusCompleted  CohortBatchStatus = "completed"
	CohortBatchStatusCancelled  CohortBatchStatus = "cancelled"
)

// CohortBatch is a cohort batch as the cohort team keeps it.
type CohortBatch struct {
	Code         string
	Title        string
	Discount     float64
	Country      string
	DiscountRate float64
	SKU          string
	Pinned       bool
	LeadTimeDays int
	Ceiling      float64
	Locale       string
	StoreID      string
	Status       CohortBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortBatch) IsTerminal() bool {
	switch c.Status {
	case CohortBatchStatusCancelled:
		return true
	}
	return false
}

func (c *CohortBatch) CanMoveTo(next CohortBatchStatus) bool {
	switch c.Status {
	case CohortBatchStatusPlanned:
		return next == CohortBatchStatusInProgress
	case CohortBatchStatusScheduled:
		return next == CohortBatchStatusInProgress
	case CohortBatchStatusInProgress:
		return next == CohortBatchStatusCompleted || next == CohortBatchStatusCancelled
	case CohortBatchStatusCompleted:
		switch next {
		case CohortBatchStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CohortBatch) MoveTo(next CohortBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortBatch) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CohortBatch) ProjectedTotal() float64 {
	return math.Round((c.DiscountRate-c.Discount)*100) / 100
}

func (c *CohortBatch) Copy() *CohortBatch {
	return &CohortBatch{
		Code:         c.Code,
		Title:        c.Title,
		Discount:     c.Discount,
		Country:      c.Country,
		DiscountRate: c.DiscountRate,
		SKU:          c.SKU,
		Pinned:       c.Pinned,
		LeadTimeDays: c.LeadTimeDays,
		Ceiling:      c.Ceiling,
		Locale:       c.Locale,
		StoreID:      c.StoreID,
		Status:       c.Status,
	}
}

func (c *CohortBatch) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCohortBatch starts a cohort batch in status planned.
func NewCohortBatch(code string, title string) *CohortBatch {
	return &CohortBatch{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		Country:      "",
		DiscountRate: 0.0,
		SKU:          "",
		Pinned:       false,
		LeadTimeDays: 0,
		Ceiling:      0.0,
		Locale:       "",
		StoreID:      "",
		Status:       CohortBatchStatusPlanned,
	}
}

// CohortBatchRule is a rule a cohort batch must pass. Check returns its problems, or none.
type CohortBatchRule interface {
	Check(item *CohortBatch) []string
}

type CohortBatchAllowedCodeRule struct {
	Allowed []string
}

var _ CohortBatchRule = (*CohortBatchAllowedCodeRule)(nil)

func (c *CohortBatchAllowedCodeRule) Check(item *CohortBatch) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type CohortBatchDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ CohortBatchRule = (*CohortBatchDiscountRateRangeRule)(nil)

func (c *CohortBatchDiscountRateRangeRule) Check(item *CohortBatch) []string {
	value := item.DiscountRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortBatchCodePrefixRule struct {
	Prefix string
}

var _ CohortBatchRule = (*CohortBatchCodePrefixRule)(nil)

func (c *CohortBatchCodePrefixRule) Check(item *CohortBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortBatchDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CohortBatchRule = (*CohortBatchDiscountRangeRule)(nil)

func (c *CohortBatchDiscountRangeRule) Check(item *CohortBatch) []string {
	value := item.Discount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortBatchRequiredCountryRule struct {
	Message string
}

var _ CohortBatchRule = (*CohortBatchRequiredCountryRule)(nil)

func (c *CohortBatchRequiredCountryRule) Check(item *CohortBatch) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortBatchValidator runs every rule of a cohort batch.
type CohortBatchValidator struct {
	Rules []CohortBatchRule
}

func (c *CohortBatchValidator) Validate(item *CohortBatch) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortBatchValidator) RequireValid(item *CohortBatch) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortBatchValidator) ValidateAll(items []*CohortBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortBatchValidator() *CohortBatchValidator {
	return &CohortBatchValidator{
		Rules: []CohortBatchRule{
			&CohortBatchAllowedCodeRule{Allowed: []string{"strict", "global"}},
			&CohortBatchDiscountRateRangeRule{Min: 9.0, Max: 4913.0},
			&CohortBatchCodePrefixRule{Prefix: "REF"},
			&CohortBatchDiscountRangeRule{Min: 6.5, Max: 1030.7},
			&CohortBatchRequiredCountryRule{Message: "cohort batch needs an entry"},
		},
	}
}

// CohortBatchStep is one step of the cohort batch calculation.
type CohortBatchStep interface {
	Describe() string
	Adjust(item *CohortBatch, value float64) float64
}

type RoundingCohortBatchAdjuster struct {
	Step float64
}

var _ CohortBatchStep = (*RoundingCohortBatchAdjuster)(nil)

func (r *RoundingCohortBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortBatchAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCohortBatchAdjuster struct {
	Minimum float64
}

var _ CohortBatchStep = (*MinimumCohortBatchAdjuster)(nil)

func (m *MinimumCohortBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortBatchAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCohortBatchAdjuster struct {
	Percent float64
}

var _ CohortBatchStep = (*PercentCohortBatchAdjuster)(nil)

func (p *PercentCohortBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortBatchAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CohortBatchDiscountOffsetAdjuster struct {
	Weight float64
}

var _ CohortBatchStep = (*CohortBatchDiscountOffsetAdjuster)(nil)

func (c *CohortBatchDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *CohortBatchDiscountOffsetAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	return value + item.Discount*c.Weight
}

type FlaggedCohortBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortBatchStep = (*FlaggedCohortBatchAdjuster)(nil)

func (f *FlaggedCohortBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortBatchAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCohortBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortBatchStep = (*TieredCohortBatchAdjuster)(nil)

func (tcba *TieredCohortBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcba.Bounds))
}

func (tcba *TieredCohortBatchAdjuster) Adjust(item *CohortBatch, value float64) float64 {
	for index := range len(tcba.Bounds) {
		if value <= tcba.Bounds[index] && index < len(tcba.Rates) {
			return value * tcba.Rates[index]
		}
	}
	return value
}

// CohortBatchEngine runs the cohort batch steps in order and keeps a trace of each.
type CohortBatchEngine struct {
	Steps   []CohortBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortBatchEngine) Compute(item *CohortBatch) float64 {
	current := item.ProjectedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortBatchEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortBatchEngine) EvaluateAll(items []*CohortBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCohortBatchEngine(flagsValue *flags.Registry) *CohortBatchEngine {
	return &CohortBatchEngine{
		Steps: []CohortBatchStep{
			&RoundingCohortBatchAdjuster{Step: 0.05},
			&MinimumCohortBatchAdjuster{Minimum: 46.0},
			&PercentCohortBatchAdjuster{Percent: -9.2},
			&CohortBatchDiscountOffsetAdjuster{Weight: 0.3},
			&FlaggedCohortBatchAdjuster{Flags: flagsValue, Flag: "cohort-batch-weighted", Percent: 8.3},
			&TieredCohortBatchAdjuster{
				Bounds: []float64{1157.0, 2408.0, 8652.0},
				Rates:  []float64{0.94, 1.0, 1.01},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 19102.9,
	}
}

func CohortBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeCohortBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CohortBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// CohortBatchBudgetFit counts how many amounts fit in a budget of 1468.0, in order.
func CohortBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1468.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
