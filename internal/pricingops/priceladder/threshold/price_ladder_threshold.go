// Package threshold holds the price ladder threshold records of pricingops's price ladder work, and the
// rules, stores, and calculations around them.
package threshold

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

// PriceLadderThresholdStatus where a price ladder threshold is in its life cycle.
type PriceLadderThresholdStatus string

const (
	PriceLadderThresholdStatusPlanned    PriceLadderThresholdStatus = "planned"
	PriceLadderThresholdStatusScheduled  PriceLadderThresholdStatus = "scheduled"
	PriceLadderThresholdStatusInProgress PriceLadderThresholdStatus = "in_progress"
	PriceLadderThresholdStatusCompleted  PriceLadderThresholdStatus = "completed"
	PriceLadderThresholdStatusCancelled  PriceLadderThresholdStatus = "cancelled"
)

// PriceLadderThreshold is one price ladder threshold, with what the planners need to act on it.
type PriceLadderThreshold struct {
	Code         string
	Label        string
	ShelfCode    string
	Budget       float64
	ReorderPoint int
	Approved     bool
	Timezone     string
	DiscountRate float64
	BatchSize    int
	EndsAt       int
	Status       PriceLadderThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderThreshold) IsTerminal() bool {
	switch p.Status {
	case PriceLadderThresholdStatusCancelled:
		return true
	}
	return false
}

func (p *PriceLadderThreshold) CanMoveTo(next PriceLadderThresholdStatus) bool {
	switch p.Status {
	case PriceLadderThresholdStatusPlanned:
		return next == PriceLadderThresholdStatusInProgress || next == PriceLadderThresholdStatusCancelled
	case PriceLadderThresholdStatusScheduled:
		switch next {
		case PriceLadderThresholdStatusInProgress, PriceLadderThresholdStatusCompleted:
			return true
		}
		return false
	case PriceLadderThresholdStatusInProgress:
		switch next {
		case PriceLadderThresholdStatusCompleted, PriceLadderThresholdStatusCancelled:
			return true
		}
		return false
	case PriceLadderThresholdStatusCompleted:
		return next == PriceLadderThresholdStatusCancelled
	}
	return false
}

func (p *PriceLadderThreshold) MoveTo(next PriceLadderThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PriceLadderThreshold) AdjustedTotal() float64 {
	return math.Round(float64(p.EndsAt)*p.Budget*100) / 100
}

func (p *PriceLadderThreshold) Copy() *PriceLadderThreshold {
	return &PriceLadderThreshold{
		Code:         p.Code,
		Label:        p.Label,
		ShelfCode:    p.ShelfCode,
		Budget:       p.Budget,
		ReorderPoint: p.ReorderPoint,
		Approved:     p.Approved,
		Timezone:     p.Timezone,
		DiscountRate: p.DiscountRate,
		BatchSize:    p.BatchSize,
		EndsAt:       p.EndsAt,
		Status:       p.Status,
	}
}

func (p *PriceLadderThreshold) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceLadderThreshold starts a price ladder threshold in status planned.
func NewPriceLadderThreshold(code string, label string) *PriceLadderThreshold {
	return &PriceLadderThreshold{
		Code:         code,
		Label:        label,
		ShelfCode:    "",
		Budget:       0.0,
		ReorderPoint: 0,
		Approved:     false,
		Timezone:     "",
		DiscountRate: 0.0,
		BatchSize:    0,
		EndsAt:       0,
		Status:       PriceLadderThresholdStatusPlanned,
	}
}

// PriceLadderThresholdRule is a rule a price ladder threshold must pass. Check returns its problems, or none.
type PriceLadderThresholdRule interface {
	Check(item *PriceLadderThreshold) []string
}

type PriceLadderThresholdLabelLengthRule struct {
	MaxLength int
}

var _ PriceLadderThresholdRule = (*PriceLadderThresholdLabelLengthRule)(nil)

func (p *PriceLadderThresholdLabelLengthRule) Check(item *PriceLadderThreshold) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ PriceLadderThresholdRule = (*PriceLadderThresholdAllowedCodeRule)(nil)

func (p *PriceLadderThresholdAllowedCodeRule) Check(item *PriceLadderThreshold) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type PriceLadderThresholdRequiredTimezoneRule struct {
	Message string
}

var _ PriceLadderThresholdRule = (*PriceLadderThresholdRequiredTimezoneRule)(nil)

func (p *PriceLadderThresholdRequiredTimezoneRule) Check(item *PriceLadderThreshold) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderThresholdRequiredCodeRule struct {
	Message string
}

var _ PriceLadderThresholdRule = (*PriceLadderThresholdRequiredCodeRule)(nil)

func (p *PriceLadderThresholdRequiredCodeRule) Check(item *PriceLadderThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderThresholdTimezoneLengthRule struct {
	MaxLength int
}

var _ PriceLadderThresholdRule = (*PriceLadderThresholdTimezoneLengthRule)(nil)

func (p *PriceLadderThresholdTimezoneLengthRule) Check(item *PriceLadderThreshold) []string {
	size := len(item.Timezone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderThresholdValidator runs every rule of a price ladder threshold.
type PriceLadderThresholdValidator struct {
	Rules []PriceLadderThresholdRule
}

func (p *PriceLadderThresholdValidator) Validate(item *PriceLadderThreshold) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderThresholdValidator) RequireValid(item *PriceLadderThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderThresholdValidator) ValidateAll(items []*PriceLadderThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderThresholdValidator() *PriceLadderThresholdValidator {
	return &PriceLadderThresholdValidator{
		Rules: []PriceLadderThresholdRule{
			&PriceLadderThresholdLabelLengthRule{MaxLength: 32},
			&PriceLadderThresholdAllowedCodeRule{Allowed: []string{"capped", "batched"}},
			&PriceLadderThresholdRequiredTimezoneRule{Message: "price ladder threshold needs a value"},
			&PriceLadderThresholdRequiredCodeRule{Message: "price ladder threshold needs an entry"},
			&PriceLadderThresholdTimezoneLengthRule{MaxLength: 3600},
		},
	}
}

// PriceLadderThresholdStep is one step of the price ladder threshold calculation.
type PriceLadderThresholdStep interface {
	Describe() string
	Adjust(item *PriceLadderThreshold, value float64) float64
}

type RoundingPriceLadderThresholdAdjuster struct {
	Step float64
}

var _ PriceLadderThresholdStep = (*RoundingPriceLadderThresholdAdjuster)(nil)

func (r *RoundingPriceLadderThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderThresholdAdjuster) Adjust(item *PriceLadderThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPriceLadderThresholdAdjuster struct {
	Cap float64
}

var _ PriceLadderThresholdStep = (*CapPriceLadderThresholdAdjuster)(nil)

func (c *CapPriceLadderThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderThresholdAdjuster) Adjust(item *PriceLadderThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPriceLadderThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderThresholdStep = (*FlaggedPriceLadderThresholdAdjuster)(nil)

func (f *FlaggedPriceLadderThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderThresholdAdjuster) Adjust(item *PriceLadderThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelPriceLadderThresholdAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderThresholdStep = (*LabelPriceLadderThresholdAdjuster)(nil)

func (l *LabelPriceLadderThresholdAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPriceLadderThresholdAdjuster) Adjust(item *PriceLadderThreshold, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PriceLadderThresholdBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderThresholdStep = (*PriceLadderThresholdBatchSizeOffsetAdjuster)(nil)

func (p *PriceLadderThresholdBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", p.Weight)
}

func (p *PriceLadderThresholdBatchSizeOffsetAdjuster) Adjust(item *PriceLadderThreshold, value float64) float64 {
	return value + float64(item.BatchSize)*p.Weight
}

// PriceLadderThresholdEngine runs the price ladder threshold steps in order and keeps a trace of each.
type PriceLadderThresholdEngine struct {
	Steps   []PriceLadderThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderThresholdEngine) Evaluate(item *PriceLadderThreshold) float64 {
	current := item.AdjustedTotal()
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

func (p *PriceLadderThresholdEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderThresholdEngine) EvaluateAll(items []*PriceLadderThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceLadderThresholdEngine(flagsValue *flags.Registry) *PriceLadderThresholdEngine {
	return &PriceLadderThresholdEngine{
		Steps: []PriceLadderThresholdStep{
			&RoundingPriceLadderThresholdAdjuster{Step: 0.5},
			&CapPriceLadderThresholdAdjuster{Cap: 31025.0},
			&FlaggedPriceLadderThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-threshold-strict",
				Percent: 5.0,
			},
			&LabelPriceLadderThresholdAdjuster{
				Factors: map[string]float64{"north": 1.14, "central": 0.88, "retail": 1.03},
			},
			&PriceLadderThresholdBatchSizeOffsetAdjuster{Weight: 1.99},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 6680.0,
	}
}

// PriceLadderThresholdView how screens and exports show a price ladder threshold.
type PriceLadderThresholdView struct {
	Code         string
	LabelText    string
	ShelfCode    string
	BudgetText   string
	ReorderPoint string
	Approved     string
	Timezone     string
	DiscountRate string
	BatchSize    string
	EndsAt       string
	StatusLabel  string
}

func ToPriceLadderThresholdView(item *PriceLadderThreshold) *PriceLadderThresholdView {
	return &PriceLadderThresholdView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 80),
		ShelfCode:    item.ShelfCode,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Timezone:     item.Timezone,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		EndsAt:       strconv.Itoa(item.EndsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderThresholdViews(items []*PriceLadderThreshold) []*PriceLadderThresholdView {
	views := []*PriceLadderThresholdView{}
	for _, item := range items {
		views = append(views, ToPriceLadderThresholdView(item))
	}
	return views
}

func SumPriceLadderThresholdView(view *PriceLadderThresholdView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedBudget + float64(parsedReorderPoint) + parsedDiscountRate, nil
}

// PriceLadderThresholdReport totals of price ladder thresholds by label.
type PriceLadderThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderThresholdReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPriceLadderThresholdReport(title string, items []*PriceLadderThreshold, clockValue clock.Clock) *PriceLadderThresholdReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderThreshold) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PriceLadderThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceLadderThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbePriceLadderThreshold runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderThreshold() int {
	policy := retry.DefaultPolicy("price-ladder-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
