package claim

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

// AdaptivePriceZoneAdjustmentStatus where a adaptive price zone adjustment is in its life cycle.
type AdaptivePriceZoneAdjustmentStatus string

const (
	AdaptivePriceZoneAdjustmentStatusPlanned    AdaptivePriceZoneAdjustmentStatus = "planned"
	AdaptivePriceZoneAdjustmentStatusScheduled  AdaptivePriceZoneAdjustmentStatus = "scheduled"
	AdaptivePriceZoneAdjustmentStatusInProgress AdaptivePriceZoneAdjustmentStatus = "in_progress"
	AdaptivePriceZoneAdjustmentStatusCompleted  AdaptivePriceZoneAdjustmentStatus = "completed"
	AdaptivePriceZoneAdjustmentStatusCancelled  AdaptivePriceZoneAdjustmentStatus = "cancelled"
)

// AdaptivePriceZoneAdjustment is one adaptive price zone adjustment, with what the planners need to act on
// it.
type AdaptivePriceZoneAdjustment struct {
	Code         string
	Name         string
	ExternalRef  string
	Amount       float64
	Label        string
	VendorID     string
	Region       string
	Priority     int
	ReorderPoint int
	Status       AdaptivePriceZoneAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePriceZoneAdjustment) IsTerminal() bool {
	switch a.Status {
	case AdaptivePriceZoneAdjustmentStatusCancelled:
		return true
	}
	return false
}

func (a *AdaptivePriceZoneAdjustment) CanMoveTo(next AdaptivePriceZoneAdjustmentStatus) bool {
	switch a.Status {
	case AdaptivePriceZoneAdjustmentStatusPlanned:
		switch next {
		case AdaptivePriceZoneAdjustmentStatusScheduled, AdaptivePriceZoneAdjustmentStatusCancelled:
			return true
		}
		return false
	case AdaptivePriceZoneAdjustmentStatusScheduled:
		return next == AdaptivePriceZoneAdjustmentStatusCancelled
	case AdaptivePriceZoneAdjustmentStatusInProgress:
		switch next {
		case AdaptivePriceZoneAdjustmentStatusCompleted, AdaptivePriceZoneAdjustmentStatusCancelled:
			return true
		}
		return false
	case AdaptivePriceZoneAdjustmentStatusCompleted:
		return next == AdaptivePriceZoneAdjustmentStatusCancelled
	}
	return false
}

func (a *AdaptivePriceZoneAdjustment) MoveTo(next AdaptivePriceZoneAdjustmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive price zone adjustment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptivePriceZoneAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AdaptivePriceZoneAdjustment) AdjustedVolume() float64 {
	return math.Round(float64(a.Priority)*float64(a.ReorderPoint)*100) / 100
}

func (a *AdaptivePriceZoneAdjustment) Copy() *AdaptivePriceZoneAdjustment {
	return &AdaptivePriceZoneAdjustment{
		Code:         a.Code,
		Name:         a.Name,
		ExternalRef:  a.ExternalRef,
		Amount:       a.Amount,
		Label:        a.Label,
		VendorID:     a.VendorID,
		Region:       a.Region,
		Priority:     a.Priority,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AdaptivePriceZoneAdjustment) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAdaptivePriceZoneAdjustment starts a adaptive price zone adjustment in status planned.
func NewAdaptivePriceZoneAdjustment(code string, name string) *AdaptivePriceZoneAdjustment {
	return &AdaptivePriceZoneAdjustment{
		Code:         code,
		Name:         name,
		ExternalRef:  "",
		Amount:       0.0,
		Label:        "",
		VendorID:     "",
		Region:       "",
		Priority:     0,
		ReorderPoint: 0,
		Status:       AdaptivePriceZoneAdjustmentStatusPlanned,
	}
}

// AdaptivePriceZoneAdjustmentRule is a rule a adaptive price zone adjustment must pass. Check returns its
// problems, or none.
type AdaptivePriceZoneAdjustmentRule interface {
	Check(item *AdaptivePriceZoneAdjustment) []string
}

type AdaptivePriceZoneAdjustmentExternalRefLengthRule struct {
	MaxLength int
}

var _ AdaptivePriceZoneAdjustmentRule = (*AdaptivePriceZoneAdjustmentExternalRefLengthRule)(nil)

func (a *AdaptivePriceZoneAdjustmentExternalRefLengthRule) Check(item *AdaptivePriceZoneAdjustment) []string {
	size := len(item.ExternalRef)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePriceZoneAdjustmentRequiredNameRule struct {
	Message string
}

var _ AdaptivePriceZoneAdjustmentRule = (*AdaptivePriceZoneAdjustmentRequiredNameRule)(nil)

func (a *AdaptivePriceZoneAdjustmentRequiredNameRule) Check(item *AdaptivePriceZoneAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePriceZoneAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ AdaptivePriceZoneAdjustmentRule = (*AdaptivePriceZoneAdjustmentNameLengthRule)(nil)

func (a *AdaptivePriceZoneAdjustmentNameLengthRule) Check(item *AdaptivePriceZoneAdjustment) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePriceZoneAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ AdaptivePriceZoneAdjustmentRule = (*AdaptivePriceZoneAdjustmentCodeLengthRule)(nil)

func (a *AdaptivePriceZoneAdjustmentCodeLengthRule) Check(item *AdaptivePriceZoneAdjustment) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptivePriceZoneAdjustmentValidator runs every rule of a adaptive price zone adjustment.
type AdaptivePriceZoneAdjustmentValidator struct {
	Rules []AdaptivePriceZoneAdjustmentRule
}

func (a *AdaptivePriceZoneAdjustmentValidator) Validate(item *AdaptivePriceZoneAdjustment) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptivePriceZoneAdjustmentValidator) RequireValid(item *AdaptivePriceZoneAdjustment) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePriceZoneAdjustmentValidator) ValidateAll(items []*AdaptivePriceZoneAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePriceZoneAdjustmentValidator() *AdaptivePriceZoneAdjustmentValidator {
	return &AdaptivePriceZoneAdjustmentValidator{
		Rules: []AdaptivePriceZoneAdjustmentRule{
			&AdaptivePriceZoneAdjustmentExternalRefLengthRule{MaxLength: 32},
			&AdaptivePriceZoneAdjustmentRequiredNameRule{
				Message: "adaptive price zone adjustment needs a value",
			},
			&AdaptivePriceZoneAdjustmentNameLengthRule{MaxLength: 120},
			&AdaptivePriceZoneAdjustmentCodeLengthRule{MaxLength: 16},
		},
	}
}

// AdaptivePriceZoneAdjustmentStep is one step of the adaptive price zone adjustment calculation.
type AdaptivePriceZoneAdjustmentStep interface {
	Describe() string
	Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64
}

type AdaptivePriceZoneAdjustmentPriorityOffsetAdjuster struct {
	Weight float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*AdaptivePriceZoneAdjustmentPriorityOffsetAdjuster)(nil)

func (a *AdaptivePriceZoneAdjustmentPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", a.Weight)
}

func (a *AdaptivePriceZoneAdjustmentPriorityOffsetAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	return value + float64(item.Priority)*a.Weight
}

type CapAdaptivePriceZoneAdjustmentAdjuster struct {
	Cap float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*CapAdaptivePriceZoneAdjustmentAdjuster)(nil)

func (c *CapAdaptivePriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptivePriceZoneAdjustmentAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAdaptivePriceZoneAdjustmentAdjuster struct {
	Percent float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*PercentAdaptivePriceZoneAdjustmentAdjuster)(nil)

func (p *PercentAdaptivePriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptivePriceZoneAdjustmentAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAdaptivePriceZoneAdjustmentAdjuster struct {
	Step float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*RoundingAdaptivePriceZoneAdjustmentAdjuster)(nil)

func (r *RoundingAdaptivePriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptivePriceZoneAdjustmentAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionAdaptivePriceZoneAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*RegionAdaptivePriceZoneAdjustmentAdjuster)(nil)

func (r *RegionAdaptivePriceZoneAdjustmentAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAdaptivePriceZoneAdjustmentAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAdaptivePriceZoneAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptivePriceZoneAdjustmentStep = (*FlaggedAdaptivePriceZoneAdjustmentAdjuster)(nil)

func (f *FlaggedAdaptivePriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptivePriceZoneAdjustmentAdjuster) Adjust(item *AdaptivePriceZoneAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptivePriceZoneAdjustmentEngine runs the adaptive price zone adjustment steps in order and keeps a trace
// of each.
type AdaptivePriceZoneAdjustmentEngine struct {
	Steps   []AdaptivePriceZoneAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptivePriceZoneAdjustmentEngine) Run(item *AdaptivePriceZoneAdjustment) float64 {
	current := item.AdjustedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptivePriceZoneAdjustmentEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptivePriceZoneAdjustmentEngine) EvaluateAll(items []*AdaptivePriceZoneAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptivePriceZoneAdjustmentEngine(flagsValue *flags.Registry) *AdaptivePriceZoneAdjustmentEngine {
	return &AdaptivePriceZoneAdjustmentEngine{
		Steps: []AdaptivePriceZoneAdjustmentStep{
			&AdaptivePriceZoneAdjustmentPriorityOffsetAdjuster{Weight: 0.6},
			&CapAdaptivePriceZoneAdjustmentAdjuster{Cap: 18615.0},
			&PercentAdaptivePriceZoneAdjustmentAdjuster{Percent: 1.7},
			&RoundingAdaptivePriceZoneAdjustmentAdjuster{Step: 0.25},
			&RegionAdaptivePriceZoneAdjustmentAdjuster{Factors: map[string]float64{"east": 1.21}},
			&FlaggedAdaptivePriceZoneAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-price-zone-adjustment-fallback",
				Percent: 9.9,
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 78730.7,
	}
}

// AdaptivePriceZoneAdjustmentReport totals of adaptive price zone adjustments by region.
type AdaptivePriceZoneAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptivePriceZoneAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptivePriceZoneAdjustmentReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptivePriceZoneAdjustmentReport(title string, items []*AdaptivePriceZoneAdjustment, clockValue clock.Clock) *AdaptivePriceZoneAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *AdaptivePriceZoneAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptivePriceZoneAdjustment) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptivePriceZoneAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAdaptivePriceZoneAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeAdaptivePriceZoneAdjustment() int {
	policy := retry.DefaultPolicy("adaptive-price-zone-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAdaptivePriceZoneAdjustment names the band a adaptive price zone adjustment score falls in.
func ClassifyAdaptivePriceZoneAdjustment(score float64) string {
	if score < 4.7 {
		return "elevated"
	}
	if score < 38.9 {
		return "low"
	}
	return "critical"
}

// AdaptivePriceZoneAdjustmentBudgetFit counts how many amounts fit in a budget of 15883.0, in order.
func AdaptivePriceZoneAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15883.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
