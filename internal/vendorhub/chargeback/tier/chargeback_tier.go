// Package tier holds the chargeback tier records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackTierStatus where a chargeback tier is in its life cycle.
type ChargebackTierStatus string

const (
	ChargebackTierStatusPlanned    ChargebackTierStatus = "planned"
	ChargebackTierStatusScheduled  ChargebackTierStatus = "scheduled"
	ChargebackTierStatusInProgress ChargebackTierStatus = "in_progress"
	ChargebackTierStatusCompleted  ChargebackTierStatus = "completed"
	ChargebackTierStatusCancelled  ChargebackTierStatus = "cancelled"
)

// ChargebackTier is the record of a chargeback tier and its current status.
type ChargebackTier struct {
	Code     string
	Label    string
	Approved bool
	Rate     float64
	StartsAt int
	Status   ChargebackTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackTier) IsTerminal() bool {
	switch c.Status {
	case ChargebackTierStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackTier) CanMoveTo(next ChargebackTierStatus) bool {
	switch c.Status {
	case ChargebackTierStatusPlanned:
		return next == ChargebackTierStatusInProgress || next == ChargebackTierStatusCancelled
	case ChargebackTierStatusScheduled:
		switch next {
		case ChargebackTierStatusCancelled:
			return true
		}
		return false
	case ChargebackTierStatusInProgress:
		switch next {
		case ChargebackTierStatusCompleted, ChargebackTierStatusCancelled:
			return true
		}
		return false
	case ChargebackTierStatusCompleted:
		switch next {
		case ChargebackTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackTier) MoveTo(next ChargebackTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackTier) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChargebackTier) AdjustedVolume() float64 {
	return math.Round((c.Rate+float64(c.StartsAt))*100) / 100
}

func (c *ChargebackTier) Copy() *ChargebackTier {
	return &ChargebackTier{
		Code:     c.Code,
		Label:    c.Label,
		Approved: c.Approved,
		Rate:     c.Rate,
		StartsAt: c.StartsAt,
		Status:   c.Status,
	}
}

func (c *ChargebackTier) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackTier starts a chargeback tier in status planned.
func NewChargebackTier(code string, label string) *ChargebackTier {
	return &ChargebackTier{
		Code:     code,
		Label:    label,
		Approved: false,
		Rate:     0.0,
		StartsAt: 0,
		Status:   ChargebackTierStatusPlanned,
	}
}

// ChargebackTierRule is a rule a chargeback tier must pass. Check returns its problems, or none.
type ChargebackTierRule interface {
	Check(item *ChargebackTier) []string
}

type ChargebackTierCodePrefixRule struct {
	Prefix string
}

var _ ChargebackTierRule = (*ChargebackTierCodePrefixRule)(nil)

func (c *ChargebackTierCodePrefixRule) Check(item *ChargebackTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackTierRequiredCodeRule struct {
	Message string
}

var _ ChargebackTierRule = (*ChargebackTierRequiredCodeRule)(nil)

func (c *ChargebackTierRequiredCodeRule) Check(item *ChargebackTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackTierApprovedGuardRule struct {
	Limit float64
}

var _ ChargebackTierRule = (*ChargebackTierApprovedGuardRule)(nil)

func (c *ChargebackTierApprovedGuardRule) Check(item *ChargebackTier) []string {
	if item.Approved && item.Rate > c.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while approved", item.Rate, c.Limit)}
	}
	return []string{}
}

// ChargebackTierValidator runs every rule of a chargeback tier.
type ChargebackTierValidator struct {
	Rules []ChargebackTierRule
}

func (c *ChargebackTierValidator) Validate(item *ChargebackTier) []string {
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

func (c *ChargebackTierValidator) RequireValid(item *ChargebackTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackTierValidator) ValidateAll(items []*ChargebackTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackTierValidator() *ChargebackTierValidator {
	return &ChargebackTierValidator{
		Rules: []ChargebackTierRule{
			&ChargebackTierCodePrefixRule{Prefix: "Q"},
			&ChargebackTierRequiredCodeRule{Message: "chargeback tier needs this field"},
			&ChargebackTierApprovedGuardRule{Limit: 9.2},
		},
	}
}

// ChargebackTierStep is one step of the chargeback tier calculation.
type ChargebackTierStep interface {
	Describe() string
	Adjust(item *ChargebackTier, value float64) float64
}

type CapChargebackTierAdjuster struct {
	Cap float64
}

var _ ChargebackTierStep = (*CapChargebackTierAdjuster)(nil)

func (c *CapChargebackTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackTierAdjuster) Adjust(item *ChargebackTier, value float64) float64 {
	return min(value, c.Cap)
}

type ChargebackTierStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackTierStep = (*ChargebackTierStartsAtOffsetAdjuster)(nil)

func (c *ChargebackTierStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", c.Weight)
}

func (c *ChargebackTierStartsAtOffsetAdjuster) Adjust(item *ChargebackTier, value float64) float64 {
	return value + float64(item.StartsAt)*c.Weight
}

type RoundingChargebackTierAdjuster struct {
	Step float64
}

var _ ChargebackTierStep = (*RoundingChargebackTierAdjuster)(nil)

func (r *RoundingChargebackTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackTierAdjuster) Adjust(item *ChargebackTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredChargebackTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackTierStep = (*TieredChargebackTierAdjuster)(nil)

func (tcta *TieredChargebackTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredChargebackTierAdjuster) Adjust(item *ChargebackTier, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type PercentChargebackTierAdjuster struct {
	Percent float64
}

var _ ChargebackTierStep = (*PercentChargebackTierAdjuster)(nil)

func (p *PercentChargebackTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackTierAdjuster) Adjust(item *ChargebackTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChargebackTierEngine runs the chargeback tier steps in order and keeps a trace of each.
type ChargebackTierEngine struct {
	Steps   []ChargebackTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackTierEngine) Run(item *ChargebackTier) float64 {
	current := item.AdjustedVolume()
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

func (c *ChargebackTierEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackTierEngine) EvaluateAll(items []*ChargebackTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackTierEngine() *ChargebackTierEngine {
	return &ChargebackTierEngine{
		Steps: []ChargebackTierStep{
			&CapChargebackTierAdjuster{Cap: 19937.0},
			&ChargebackTierStartsAtOffsetAdjuster{Weight: 1.43},
			&RoundingChargebackTierAdjuster{Step: 0.1},
			&TieredChargebackTierAdjuster{
				Bounds: []float64{3769.0, 5358.0, 5756.0},
				Rates:  []float64{1.06, 0.88, 0.82},
			},
			&PercentChargebackTierAdjuster{Percent: -23.3},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 24706.2,
	}
}

// ChargebackTierReport totals of chargeback tiers by label.
type ChargebackTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackTierReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildChargebackTierReport(title string, items []*ChargebackTier, clockValue clock.Clock) *ChargebackTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &ChargebackTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChargebackTierBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ChargebackTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyChargebackTier names the band a chargeback tier score falls in.
func ClassifyChargebackTier(score float64) string {
	if score < 41.1 {
		return "elevated"
	}
	if score < 64.7 {
		return "critical"
	}
	if score < 92.3 {
		return "low"
	}
	return "minimal"
}
