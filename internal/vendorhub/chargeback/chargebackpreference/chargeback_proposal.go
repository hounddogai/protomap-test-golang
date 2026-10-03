package chargebackpreference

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

// ChargebackProposalStatus where a chargeback proposal is in its life cycle.
type ChargebackProposalStatus string

const (
	ChargebackProposalStatusDraft     ChargebackProposalStatus = "draft"
	ChargebackProposalStatusPending   ChargebackProposalStatus = "pending"
	ChargebackProposalStatusActive    ChargebackProposalStatus = "active"
	ChargebackProposalStatusSuspended ChargebackProposalStatus = "suspended"
	ChargebackProposalStatusClosed    ChargebackProposalStatus = "closed"
)

// ChargebackProposal is a chargeback proposal as the chargeback team keeps it.
type ChargebackProposal struct {
	Code       string
	Label      string
	Rate       float64
	MarginRate float64
	Source     string
	Title      string
	Segment    string
	Approved   bool
	FloorValue float64
	Status     ChargebackProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackProposal) IsTerminal() bool {
	switch c.Status {
	case ChargebackProposalStatusClosed:
		return true
	}
	return false
}

func (c *ChargebackProposal) CanMoveTo(next ChargebackProposalStatus) bool {
	switch c.Status {
	case ChargebackProposalStatusDraft:
		return next == ChargebackProposalStatusClosed
	case ChargebackProposalStatusPending:
		switch next {
		case ChargebackProposalStatusActive, ChargebackProposalStatusSuspended:
			return true
		}
		return false
	case ChargebackProposalStatusActive:
		return next == ChargebackProposalStatusSuspended
	case ChargebackProposalStatusSuspended:
		return next == ChargebackProposalStatusClosed
	}
	return false
}

func (c *ChargebackProposal) MoveTo(next ChargebackProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback proposal", c.Code)
}

func (c *ChargebackProposal) NetTotal() float64 {
	return math.Round(c.Rate*c.FloorValue*100) / 100
}

func (c *ChargebackProposal) Copy() *ChargebackProposal {
	return &ChargebackProposal{
		Code:       c.Code,
		Label:      c.Label,
		Rate:       c.Rate,
		MarginRate: c.MarginRate,
		Source:     c.Source,
		Title:      c.Title,
		Segment:    c.Segment,
		Approved:   c.Approved,
		FloorValue: c.FloorValue,
		Status:     c.Status,
	}
}

func (c *ChargebackProposal) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackProposal starts a chargeback proposal in status draft.
func NewChargebackProposal(code string, label string) *ChargebackProposal {
	return &ChargebackProposal{
		Code:       code,
		Label:      label,
		Rate:       0.0,
		MarginRate: 0.0,
		Source:     "",
		Title:      "",
		Segment:    "",
		Approved:   false,
		FloorValue: 0.0,
		Status:     ChargebackProposalStatusDraft,
	}
}

// ChargebackProposalRule is a rule a chargeback proposal must pass. Check returns its problems, or none.
type ChargebackProposalRule interface {
	Check(item *ChargebackProposal) []string
}

type ChargebackProposalRequiredLabelRule struct {
	Message string
}

var _ ChargebackProposalRule = (*ChargebackProposalRequiredLabelRule)(nil)

func (c *ChargebackProposalRequiredLabelRule) Check(item *ChargebackProposal) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackProposalRequiredCodeRule struct {
	Message string
}

var _ ChargebackProposalRule = (*ChargebackProposalRequiredCodeRule)(nil)

func (c *ChargebackProposalRequiredCodeRule) Check(item *ChargebackProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackProposalCodePrefixRule struct {
	Prefix string
}

var _ ChargebackProposalRule = (*ChargebackProposalCodePrefixRule)(nil)

func (c *ChargebackProposalCodePrefixRule) Check(item *ChargebackProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackProposalLabelLengthRule struct {
	MaxLength int
}

var _ ChargebackProposalRule = (*ChargebackProposalLabelLengthRule)(nil)

func (c *ChargebackProposalLabelLengthRule) Check(item *ChargebackProposal) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackProposalValidator runs every rule of a chargeback proposal.
type ChargebackProposalValidator struct {
	Rules []ChargebackProposalRule
}

func (c *ChargebackProposalValidator) Validate(item *ChargebackProposal) []string {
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

func (c *ChargebackProposalValidator) RequireValid(item *ChargebackProposal) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackProposalValidator) ValidateAll(items []*ChargebackProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackProposalValidator() *ChargebackProposalValidator {
	return &ChargebackProposalValidator{
		Rules: []ChargebackProposalRule{
			&ChargebackProposalRequiredLabelRule{Message: "chargeback proposal needs an entry"},
			&ChargebackProposalRequiredCodeRule{Message: "chargeback proposal needs a value"},
			&ChargebackProposalCodePrefixRule{Prefix: "ACM"},
			&ChargebackProposalLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ChargebackProposalFactor is one step of the chargeback proposal calculation.
type ChargebackProposalFactor interface {
	Describe() string
	Adjust(item *ChargebackProposal, value float64) float64
}

type ChargebackProposalRateOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackProposalFactor = (*ChargebackProposalRateOffsetAdjuster)(nil)

func (c *ChargebackProposalRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", c.Weight)
}

func (c *ChargebackProposalRateOffsetAdjuster) Adjust(item *ChargebackProposal, value float64) float64 {
	return value + item.Rate*c.Weight
}

type FlaggedChargebackProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackProposalFactor = (*FlaggedChargebackProposalAdjuster)(nil)

func (f *FlaggedChargebackProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackProposalAdjuster) Adjust(item *ChargebackProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceChargebackProposalAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackProposalFactor = (*SourceChargebackProposalAdjuster)(nil)

func (s *SourceChargebackProposalAdjuster) Describe() string {
	return "by source"
}

func (s *SourceChargebackProposalAdjuster) Adjust(item *ChargebackProposal, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChargebackProposalEngine runs the chargeback proposal steps in order and keeps a trace of each.
type ChargebackProposalEngine struct {
	Steps   []ChargebackProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackProposalEngine) Evaluate(item *ChargebackProposal) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackProposalEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackProposalEngine) EvaluateAll(items []*ChargebackProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChargebackProposalEngine(flagsValue *flags.Registry) *ChargebackProposalEngine {
	return &ChargebackProposalEngine{
		Steps: []ChargebackProposalFactor{
			&ChargebackProposalRateOffsetAdjuster{Weight: 0.57},
			&FlaggedChargebackProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-proposal-legacy",
				Percent: 2.1,
			},
			&SourceChargebackProposalAdjuster{
				Factors: map[string]float64{"west": 0.97, "online": 1.21, "central": 0.8},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 25193.9,
	}
}

// ChargebackProposalReport totals of chargeback proposals by source.
type ChargebackProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackProposalReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildChargebackProposalReport(title string, items []*ChargebackProposal, clockValue clock.Clock) *ChargebackProposalReport {
	groups := collections.GroupBy(items, func(entry *ChargebackProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackProposal) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyChargebackProposal names the band a chargeback proposal score falls in.
func ClassifyChargebackProposal(score float64) string {
	if score < 11.2 {
		return "watch"
	}
	if score < 90.0 {
		return "medium"
	}
	return "low"
}

// ProbeChargebackProposal runs the default retry policy against a probe that succeeds late.
func ProbeChargebackProposal() int {
	policy := retry.DefaultPolicy("chargeback-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
