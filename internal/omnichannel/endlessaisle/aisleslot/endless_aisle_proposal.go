package aisleslot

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

// EndlessAisleProposalStatus where a endless aisle proposal is in its life cycle.
type EndlessAisleProposalStatus string

const (
	EndlessAisleProposalStatusCreated   EndlessAisleProposalStatus = "created"
	EndlessAisleProposalStatusValidated EndlessAisleProposalStatus = "validated"
	EndlessAisleProposalStatusPublished EndlessAisleProposalStatus = "published"
	EndlessAisleProposalStatusRetired   EndlessAisleProposalStatus = "retired"
)

// EndlessAisleProposal is the record of a endless aisle proposal and its current status.
type EndlessAisleProposal struct {
	Code        string
	Name        string
	ListPrice   float64
	Ceiling     float64
	Label       string
	Description string
	Status      EndlessAisleProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleProposal) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleProposalStatusRetired:
		return true
	}
	return false
}

func (e *EndlessAisleProposal) CanMoveTo(next EndlessAisleProposalStatus) bool {
	switch e.Status {
	case EndlessAisleProposalStatusCreated:
		return next == EndlessAisleProposalStatusValidated || next == EndlessAisleProposalStatusPublished
	case EndlessAisleProposalStatusValidated:
		switch next {
		case EndlessAisleProposalStatusPublished, EndlessAisleProposalStatusRetired:
			return true
		}
		return false
	case EndlessAisleProposalStatusPublished:
		return next == EndlessAisleProposalStatusRetired
	}
	return false
}

func (e *EndlessAisleProposal) MoveTo(next EndlessAisleProposalStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle proposal %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleProposal) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Name)
}

func (e *EndlessAisleProposal) EffectiveExposure() float64 {
	return math.Round(e.ListPrice*e.Ceiling*100) / 100
}

func (e *EndlessAisleProposal) Copy() *EndlessAisleProposal {
	return &EndlessAisleProposal{
		Code:        e.Code,
		Name:        e.Name,
		ListPrice:   e.ListPrice,
		Ceiling:     e.Ceiling,
		Label:       e.Label,
		Description: e.Description,
		Status:      e.Status,
	}
}

func (e *EndlessAisleProposal) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleProposal starts a endless aisle proposal in status created.
func NewEndlessAisleProposal(code string, name string) *EndlessAisleProposal {
	return &EndlessAisleProposal{
		Code:        code,
		Name:        name,
		ListPrice:   0.0,
		Ceiling:     0.0,
		Label:       "",
		Description: "",
		Status:      EndlessAisleProposalStatusCreated,
	}
}

// EndlessAisleProposalRule is a rule a endless aisle proposal must pass. Check returns its problems, or none.
type EndlessAisleProposalRule interface {
	Check(item *EndlessAisleProposal) []string
}

type EndlessAisleProposalNameLengthRule struct {
	MaxLength int
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalNameLengthRule)(nil)

func (e *EndlessAisleProposalNameLengthRule) Check(item *EndlessAisleProposal) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleProposalCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalCeilingRangeRule)(nil)

func (e *EndlessAisleProposalCeilingRangeRule) Check(item *EndlessAisleProposal) []string {
	value := item.Ceiling
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleProposalListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalListPriceRangeRule)(nil)

func (e *EndlessAisleProposalListPriceRangeRule) Check(item *EndlessAisleProposal) []string {
	value := item.ListPrice
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleProposalAllowedLabelRule struct {
	Allowed []string
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalAllowedLabelRule)(nil)

func (e *EndlessAisleProposalAllowedLabelRule) Check(item *EndlessAisleProposal) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type EndlessAisleProposalCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalCodePrefixRule)(nil)

func (e *EndlessAisleProposalCodePrefixRule) Check(item *EndlessAisleProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleProposalLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleProposalRule = (*EndlessAisleProposalLabelLengthRule)(nil)

func (e *EndlessAisleProposalLabelLengthRule) Check(item *EndlessAisleProposal) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleProposalValidator runs every rule of a endless aisle proposal.
type EndlessAisleProposalValidator struct {
	Rules []EndlessAisleProposalRule
}

func (e *EndlessAisleProposalValidator) Validate(item *EndlessAisleProposal) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleProposalValidator) RequireValid(item *EndlessAisleProposal) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleProposalValidator) ValidateAll(items []*EndlessAisleProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleProposalValidator() *EndlessAisleProposalValidator {
	return &EndlessAisleProposalValidator{
		Rules: []EndlessAisleProposalRule{
			&EndlessAisleProposalNameLengthRule{MaxLength: 255},
			&EndlessAisleProposalCeilingRangeRule{Min: 2.2, Max: 4434.9},
			&EndlessAisleProposalListPriceRangeRule{Min: 9.8, Max: 773.2},
			&EndlessAisleProposalAllowedLabelRule{Allowed: []string{}},
			&EndlessAisleProposalCodePrefixRule{Prefix: "OPS"},
			&EndlessAisleProposalLabelLengthRule{MaxLength: 80},
		},
	}
}

// EndlessAisleProposalModifier is one step of the endless aisle proposal calculation.
type EndlessAisleProposalModifier interface {
	Describe() string
	Adjust(item *EndlessAisleProposal, value float64) float64
}

type CapEndlessAisleProposalAdjuster struct {
	Cap float64
}

var _ EndlessAisleProposalModifier = (*CapEndlessAisleProposalAdjuster)(nil)

func (c *CapEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleProposalAdjuster) Adjust(item *EndlessAisleProposal, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedEndlessAisleProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleProposalModifier = (*FlaggedEndlessAisleProposalAdjuster)(nil)

func (f *FlaggedEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleProposalAdjuster) Adjust(item *EndlessAisleProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingEndlessAisleProposalAdjuster struct {
	Step float64
}

var _ EndlessAisleProposalModifier = (*RoundingEndlessAisleProposalAdjuster)(nil)

func (r *RoundingEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleProposalAdjuster) Adjust(item *EndlessAisleProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type EndlessAisleProposalCeilingOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleProposalModifier = (*EndlessAisleProposalCeilingOffsetAdjuster)(nil)

func (e *EndlessAisleProposalCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", e.Weight)
}

func (e *EndlessAisleProposalCeilingOffsetAdjuster) Adjust(item *EndlessAisleProposal, value float64) float64 {
	return value + item.Ceiling*e.Weight
}

// EndlessAisleProposalEngine runs the endless aisle proposal steps in order and keeps a trace of each.
type EndlessAisleProposalEngine struct {
	Steps   []EndlessAisleProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleProposalEngine) Run(item *EndlessAisleProposal) float64 {
	current := item.EffectiveExposure()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleProposalEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleProposalEngine) EvaluateAll(items []*EndlessAisleProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleProposalEngine(flagsValue *flags.Registry) *EndlessAisleProposalEngine {
	return &EndlessAisleProposalEngine{
		Steps: []EndlessAisleProposalModifier{
			&CapEndlessAisleProposalAdjuster{Cap: 25920.0},
			&FlaggedEndlessAisleProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-proposal-fallback",
				Percent: 6.8,
			},
			&RoundingEndlessAisleProposalAdjuster{Step: 0.1},
			&EndlessAisleProposalCeilingOffsetAdjuster{Weight: 0.22},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 19244.2,
	}
}

// EndlessAisleProposalReport totals of endless aisle proposals by name.
type EndlessAisleProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleProposalReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleProposalReport(title string, items []*EndlessAisleProposal, clockValue clock.Clock) *EndlessAisleProposalReport {
	groups := collections.GroupBy(items, func(entry *EndlessAisleProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *EndlessAisleProposal) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &EndlessAisleProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func EndlessAisleProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
