package proposal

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

// PriceLadderMilestoneStatus where a price ladder milestone is in its life cycle.
type PriceLadderMilestoneStatus string

const (
	PriceLadderMilestoneStatusOpen     PriceLadderMilestoneStatus = "open"
	PriceLadderMilestoneStatusInReview PriceLadderMilestoneStatus = "in_review"
	PriceLadderMilestoneStatusResolved PriceLadderMilestoneStatus = "resolved"
	PriceLadderMilestoneStatusReopened PriceLadderMilestoneStatus = "reopened"
	PriceLadderMilestoneStatusArchived PriceLadderMilestoneStatus = "archived"
)

// PriceLadderMilestone is a price ladder milestone. Its code is unique within a tenant.
type PriceLadderMilestone struct {
	Code      string
	Title     string
	Unit      string
	UpdatedAt int
	Country   string
	Status    PriceLadderMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderMilestone) IsTerminal() bool {
	switch p.Status {
	case PriceLadderMilestoneStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderMilestone) CanMoveTo(next PriceLadderMilestoneStatus) bool {
	switch p.Status {
	case PriceLadderMilestoneStatusOpen:
		switch next {
		case PriceLadderMilestoneStatusInReview, PriceLadderMilestoneStatusArchived:
			return true
		}
		return false
	case PriceLadderMilestoneStatusInReview:
		switch next {
		case PriceLadderMilestoneStatusReopened:
			return true
		}
		return false
	case PriceLadderMilestoneStatusResolved:
		return next == PriceLadderMilestoneStatusReopened || next == PriceLadderMilestoneStatusArchived
	case PriceLadderMilestoneStatusReopened:
		switch next {
		case PriceLadderMilestoneStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderMilestone) MoveTo(next PriceLadderMilestoneStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder milestone %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PriceLadderMilestone) MeasuredValue() float64 {
	return float64(p.UpdatedAt)
}

func (p *PriceLadderMilestone) Copy() *PriceLadderMilestone {
	return &PriceLadderMilestone{
		Code:      p.Code,
		Title:     p.Title,
		Unit:      p.Unit,
		UpdatedAt: p.UpdatedAt,
		Country:   p.Country,
		Status:    p.Status,
	}
}

func (p *PriceLadderMilestone) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPriceLadderMilestone starts a price ladder milestone in status open.
func NewPriceLadderMilestone(code string, title string) *PriceLadderMilestone {
	return &PriceLadderMilestone{
		Code:      code,
		Title:     title,
		Unit:      "",
		UpdatedAt: 0,
		Country:   "",
		Status:    PriceLadderMilestoneStatusOpen,
	}
}

// PriceLadderMilestoneRule is a rule a price ladder milestone must pass. Check returns its problems, or none.
type PriceLadderMilestoneRule interface {
	Check(item *PriceLadderMilestone) []string
}

type PriceLadderMilestoneCountryLengthRule struct {
	MaxLength int
}

var _ PriceLadderMilestoneRule = (*PriceLadderMilestoneCountryLengthRule)(nil)

func (p *PriceLadderMilestoneCountryLengthRule) Check(item *PriceLadderMilestone) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderMilestoneAllowedCountryRule struct {
	Allowed []string
}

var _ PriceLadderMilestoneRule = (*PriceLadderMilestoneAllowedCountryRule)(nil)

func (p *PriceLadderMilestoneAllowedCountryRule) Check(item *PriceLadderMilestone) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is missing", item.Country)}
	}
	return []string{}
}

type PriceLadderMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderMilestoneRule = (*PriceLadderMilestoneCodeLengthRule)(nil)

func (p *PriceLadderMilestoneCodeLengthRule) Check(item *PriceLadderMilestone) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderMilestoneRequiredUnitRule struct {
	Message string
}

var _ PriceLadderMilestoneRule = (*PriceLadderMilestoneRequiredUnitRule)(nil)

func (p *PriceLadderMilestoneRequiredUnitRule) Check(item *PriceLadderMilestone) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceLadderMilestoneValidator runs every rule of a price ladder milestone.
type PriceLadderMilestoneValidator struct {
	Rules []PriceLadderMilestoneRule
}

func (p *PriceLadderMilestoneValidator) Validate(item *PriceLadderMilestone) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderMilestoneValidator) RequireValid(item *PriceLadderMilestone) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderMilestoneValidator) ValidateAll(items []*PriceLadderMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderMilestoneValidator() *PriceLadderMilestoneValidator {
	return &PriceLadderMilestoneValidator{
		Rules: []PriceLadderMilestoneRule{
			&PriceLadderMilestoneCountryLengthRule{MaxLength: 255},
			&PriceLadderMilestoneAllowedCountryRule{Allowed: []string{"manual", "strict", "seasonal"}},
			&PriceLadderMilestoneCodeLengthRule{MaxLength: 255},
			&PriceLadderMilestoneRequiredUnitRule{Message: "price ladder milestone needs a value"},
		},
	}
}

// PriceLadderMilestoneModifier is one step of the price ladder milestone calculation.
type PriceLadderMilestoneModifier interface {
	Describe() string
	Adjust(item *PriceLadderMilestone, value float64) float64
}

type PriceLadderMilestoneUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderMilestoneModifier = (*PriceLadderMilestoneUpdatedAtOffsetAdjuster)(nil)

func (p *PriceLadderMilestoneUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", p.Weight)
}

func (p *PriceLadderMilestoneUpdatedAtOffsetAdjuster) Adjust(item *PriceLadderMilestone, value float64) float64 {
	return value + float64(item.UpdatedAt)*p.Weight
}

type RoundingPriceLadderMilestoneAdjuster struct {
	Step float64
}

var _ PriceLadderMilestoneModifier = (*RoundingPriceLadderMilestoneAdjuster)(nil)

func (r *RoundingPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderMilestoneAdjuster) Adjust(item *PriceLadderMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPriceLadderMilestoneAdjuster struct {
	Minimum float64
}

var _ PriceLadderMilestoneModifier = (*MinimumPriceLadderMilestoneAdjuster)(nil)

func (m *MinimumPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderMilestoneAdjuster) Adjust(item *PriceLadderMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPriceLadderMilestoneAdjuster struct {
	Cap float64
}

var _ PriceLadderMilestoneModifier = (*CapPriceLadderMilestoneAdjuster)(nil)

func (c *CapPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderMilestoneAdjuster) Adjust(item *PriceLadderMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPriceLadderMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderMilestoneModifier = (*FlaggedPriceLadderMilestoneAdjuster)(nil)

func (f *FlaggedPriceLadderMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderMilestoneAdjuster) Adjust(item *PriceLadderMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceLadderMilestoneEngine runs the price ladder milestone steps in order and keeps a trace of each.
type PriceLadderMilestoneEngine struct {
	Steps   []PriceLadderMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderMilestoneEngine) Run(item *PriceLadderMilestone) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderMilestoneEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderMilestoneEngine) EvaluateAll(items []*PriceLadderMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderMilestoneEngine(flagsValue *flags.Registry) *PriceLadderMilestoneEngine {
	return &PriceLadderMilestoneEngine{
		Steps: []PriceLadderMilestoneModifier{
			&PriceLadderMilestoneUpdatedAtOffsetAdjuster{Weight: 0.45},
			&RoundingPriceLadderMilestoneAdjuster{Step: 1.0},
			&MinimumPriceLadderMilestoneAdjuster{Minimum: 7.9},
			&CapPriceLadderMilestoneAdjuster{Cap: 31342.0},
			&FlaggedPriceLadderMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-milestone-capped",
				Percent: -0.6,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 23862.7,
	}
}

// PriceLadderMilestoneReport totals of price ladder milestones by unit.
type PriceLadderMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderMilestoneReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPriceLadderMilestoneReport(title string, items []*PriceLadderMilestone, clockValue clock.Clock) *PriceLadderMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PriceLadderMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePriceLadderMilestone runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderMilestone() int {
	policy := retry.DefaultPolicy("price-ladder-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PriceLadderMilestoneBudgetFit counts how many amounts fit in a budget of 59868.0, in order.
func PriceLadderMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59868.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceLadderMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
