// Package recorditem holds the competitor quote record records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteRecordStatus where a competitor quote record is in its life cycle.
type CompetitorQuoteRecordStatus string

const (
	CompetitorQuoteRecordStatusProposed  CompetitorQuoteRecordStatus = "proposed"
	CompetitorQuoteRecordStatusApproved  CompetitorQuoteRecordStatus = "approved"
	CompetitorQuoteRecordStatusRejected  CompetitorQuoteRecordStatus = "rejected"
	CompetitorQuoteRecordStatusWithdrawn CompetitorQuoteRecordStatus = "withdrawn"
)

// CompetitorQuoteRecord is a competitor quote record. Its code is unique within a tenant.
type CompetitorQuoteRecord struct {
	Code         string
	Name         string
	Weight       float64
	Score        float64
	DiscountRate float64
	LeadTimeDays int
	Region       string
	Version      int
	Retries      int
	Status       CompetitorQuoteRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteRecord) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteRecordStatusWithdrawn:
		return true
	}
	return false
}

func (c *CompetitorQuoteRecord) CanMoveTo(next CompetitorQuoteRecordStatus) bool {
	switch c.Status {
	case CompetitorQuoteRecordStatusProposed:
		return next == CompetitorQuoteRecordStatusApproved || next == CompetitorQuoteRecordStatusWithdrawn
	case CompetitorQuoteRecordStatusApproved:
		return next == CompetitorQuoteRecordStatusRejected
	case CompetitorQuoteRecordStatusRejected:
		switch next {
		case CompetitorQuoteRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteRecord) MoveTo(next CompetitorQuoteRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CompetitorQuoteRecord) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CompetitorQuoteRecord) AdjustedLoad() float64 {
	return math.Round((float64(c.Retries)+float64(c.Version))*100) / 100
}

func (c *CompetitorQuoteRecord) Copy() *CompetitorQuoteRecord {
	return &CompetitorQuoteRecord{
		Code:         c.Code,
		Name:         c.Name,
		Weight:       c.Weight,
		Score:        c.Score,
		DiscountRate: c.DiscountRate,
		LeadTimeDays: c.LeadTimeDays,
		Region:       c.Region,
		Version:      c.Version,
		Retries:      c.Retries,
		Status:       c.Status,
	}
}

func (c *CompetitorQuoteRecord) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCompetitorQuoteRecord starts a competitor quote record in status proposed.
func NewCompetitorQuoteRecord(code string, name string) *CompetitorQuoteRecord {
	return &CompetitorQuoteRecord{
		Code:         code,
		Name:         name,
		Weight:       0.0,
		Score:        0.0,
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Region:       "",
		Version:      0,
		Retries:      0,
		Status:       CompetitorQuoteRecordStatusProposed,
	}
}

// CompetitorQuoteRecordRule is a rule a competitor quote record must pass. Check returns its problems, or
// none.
type CompetitorQuoteRecordRule interface {
	Check(item *CompetitorQuoteRecord) []string
}

type CompetitorQuoteRecordCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteRecordRule = (*CompetitorQuoteRecordCodePrefixRule)(nil)

func (c *CompetitorQuoteRecordCodePrefixRule) Check(item *CompetitorQuoteRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteRecordNameLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteRecordRule = (*CompetitorQuoteRecordNameLengthRule)(nil)

func (c *CompetitorQuoteRecordNameLengthRule) Check(item *CompetitorQuoteRecord) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteRecordWeightRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteRecordRule = (*CompetitorQuoteRecordWeightRangeRule)(nil)

func (c *CompetitorQuoteRecordWeightRangeRule) Check(item *CompetitorQuoteRecord) []string {
	value := item.Weight
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteRecordDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteRecordRule = (*CompetitorQuoteRecordDiscountRateRangeRule)(nil)

func (c *CompetitorQuoteRecordDiscountRateRangeRule) Check(item *CompetitorQuoteRecord) []string {
	value := item.DiscountRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CompetitorQuoteRecordValidator runs every rule of a competitor quote record.
type CompetitorQuoteRecordValidator struct {
	Rules []CompetitorQuoteRecordRule
}

func (c *CompetitorQuoteRecordValidator) Validate(item *CompetitorQuoteRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteRecordValidator) RequireValid(item *CompetitorQuoteRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteRecordValidator) ValidateAll(items []*CompetitorQuoteRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteRecordValidator() *CompetitorQuoteRecordValidator {
	return &CompetitorQuoteRecordValidator{
		Rules: []CompetitorQuoteRecordRule{
			&CompetitorQuoteRecordCodePrefixRule{Prefix: "OPS"},
			&CompetitorQuoteRecordNameLengthRule{MaxLength: 86400},
			&CompetitorQuoteRecordWeightRangeRule{Min: 3.2, Max: 4729.2},
			&CompetitorQuoteRecordDiscountRateRangeRule{Min: 0.6, Max: 4251.0},
		},
	}
}

// CompetitorQuoteRecordAdjuster is one step of the competitor quote record calculation.
type CompetitorQuoteRecordAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteRecord, value float64) float64
}

type PercentCompetitorQuoteRecordAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteRecordAdjuster = (*PercentCompetitorQuoteRecordAdjuster)(nil)

func (p *PercentCompetitorQuoteRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteRecordAdjuster) Adjust(item *CompetitorQuoteRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCompetitorQuoteRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteRecordAdjuster = (*FlaggedCompetitorQuoteRecordAdjuster)(nil)

func (f *FlaggedCompetitorQuoteRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteRecordAdjuster) Adjust(item *CompetitorQuoteRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CompetitorQuoteRecordDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteRecordAdjuster = (*CompetitorQuoteRecordDiscountRateOffsetAdjuster)(nil)

func (c *CompetitorQuoteRecordDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", c.Weight)
}

func (c *CompetitorQuoteRecordDiscountRateOffsetAdjuster) Adjust(item *CompetitorQuoteRecord, value float64) float64 {
	return value + item.DiscountRate*c.Weight
}

type RoundingCompetitorQuoteRecordAdjuster struct {
	Step float64
}

var _ CompetitorQuoteRecordAdjuster = (*RoundingCompetitorQuoteRecordAdjuster)(nil)

func (r *RoundingCompetitorQuoteRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteRecordAdjuster) Adjust(item *CompetitorQuoteRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CompetitorQuoteRecordEngine runs the competitor quote record steps in order and keeps a trace of each.
type CompetitorQuoteRecordEngine struct {
	Steps   []CompetitorQuoteRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteRecordEngine) Compute(item *CompetitorQuoteRecord) float64 {
	current := item.AdjustedLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteRecordEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteRecordEngine) EvaluateAll(items []*CompetitorQuoteRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteRecordEngine(flagsValue *flags.Registry) *CompetitorQuoteRecordEngine {
	return &CompetitorQuoteRecordEngine{
		Steps: []CompetitorQuoteRecordAdjuster{
			&PercentCompetitorQuoteRecordAdjuster{Percent: -0.2},
			&FlaggedCompetitorQuoteRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-record-regional",
				Percent: 8.4,
			},
			&CompetitorQuoteRecordDiscountRateOffsetAdjuster{Weight: 0.81},
			&RoundingCompetitorQuoteRecordAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 5173.4,
	}
}

// CompetitorQuoteRecordReport totals of competitor quote records by region.
type CompetitorQuoteRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteRecordReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuoteRecordReport(title string, items []*CompetitorQuoteRecord, clockValue clock.Clock) *CompetitorQuoteRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &CompetitorQuoteRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeCompetitorQuoteRecord runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteRecord() int {
	policy := retry.DefaultPolicy("competitor-quote-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// CompetitorQuoteRecordBudgetFit counts how many amounts fit in a budget of 26783.0, in order.
func CompetitorQuoteRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26783.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
