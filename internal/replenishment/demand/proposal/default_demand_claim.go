package proposal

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

// DefaultDemandClaimStatus where a default demand claim is in its life cycle.
type DefaultDemandClaimStatus string

const (
	DefaultDemandClaimStatusIdle     DefaultDemandClaimStatus = "idle"
	DefaultDemandClaimStatusWarming  DefaultDemandClaimStatus = "warming"
	DefaultDemandClaimStatusReady    DefaultDemandClaimStatus = "ready"
	DefaultDemandClaimStatusDraining DefaultDemandClaimStatus = "draining"
	DefaultDemandClaimStatusStopped  DefaultDemandClaimStatus = "stopped"
)

// DefaultDemandClaim is a default demand claim. Its code is unique within a tenant.
type DefaultDemandClaim struct {
	Code         string
	Label        string
	StoreID      string
	Ceiling      float64
	Quantity     int
	Ratio        float64
	OwnerID      string
	Category     string
	Source       string
	DiscountRate float64
	Status       DefaultDemandClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultDemandClaim) IsTerminal() bool {
	switch d.Status {
	case DefaultDemandClaimStatusStopped:
		return true
	}
	return false
}

func (d *DefaultDemandClaim) CanMoveTo(next DefaultDemandClaimStatus) bool {
	switch d.Status {
	case DefaultDemandClaimStatusIdle:
		return next == DefaultDemandClaimStatusWarming || next == DefaultDemandClaimStatusReady
	case DefaultDemandClaimStatusWarming:
		return next == DefaultDemandClaimStatusDraining || next == DefaultDemandClaimStatusStopped
	case DefaultDemandClaimStatusReady:
		return next == DefaultDemandClaimStatusDraining || next == DefaultDemandClaimStatusStopped
	case DefaultDemandClaimStatusDraining:
		return next == DefaultDemandClaimStatusStopped
	}
	return false
}

func (d *DefaultDemandClaim) MoveTo(next DefaultDemandClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default demand claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultDemandClaim) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultDemandClaim) ProjectedTotal() float64 {
	return math.Round((float64(d.Quantity)+d.Ceiling)*100) / 100
}

func (d *DefaultDemandClaim) Copy() *DefaultDemandClaim {
	return &DefaultDemandClaim{
		Code:         d.Code,
		Label:        d.Label,
		StoreID:      d.StoreID,
		Ceiling:      d.Ceiling,
		Quantity:     d.Quantity,
		Ratio:        d.Ratio,
		OwnerID:      d.OwnerID,
		Category:     d.Category,
		Source:       d.Source,
		DiscountRate: d.DiscountRate,
		Status:       d.Status,
	}
}

func (d *DefaultDemandClaim) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultDemandClaim starts a default demand claim in status idle.
func NewDefaultDemandClaim(code string, label string) *DefaultDemandClaim {
	return &DefaultDemandClaim{
		Code:         code,
		Label:        label,
		StoreID:      "",
		Ceiling:      0.0,
		Quantity:     0,
		Ratio:        0.0,
		OwnerID:      "",
		Category:     "",
		Source:       "",
		DiscountRate: 0.0,
		Status:       DefaultDemandClaimStatusIdle,
	}
}

// DefaultDemandClaimRule is a rule a default demand claim must pass. Check returns its problems, or none.
type DefaultDemandClaimRule interface {
	Check(item *DefaultDemandClaim) []string
}

type DefaultDemandClaimCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultDemandClaimRule = (*DefaultDemandClaimCeilingRangeRule)(nil)

func (d *DefaultDemandClaimCeilingRangeRule) Check(item *DefaultDemandClaim) []string {
	value := item.Ceiling
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultDemandClaimAllowedLabelRule struct {
	Allowed []string
}

var _ DefaultDemandClaimRule = (*DefaultDemandClaimAllowedLabelRule)(nil)

func (d *DefaultDemandClaimAllowedLabelRule) Check(item *DefaultDemandClaim) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type DefaultDemandClaimRequiredCodeRule struct {
	Message string
}

var _ DefaultDemandClaimRule = (*DefaultDemandClaimRequiredCodeRule)(nil)

func (d *DefaultDemandClaimRequiredCodeRule) Check(item *DefaultDemandClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDemandClaimRatioRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultDemandClaimRule = (*DefaultDemandClaimRatioRangeRule)(nil)

func (d *DefaultDemandClaimRatioRangeRule) Check(item *DefaultDemandClaim) []string {
	value := item.Ratio
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultDemandClaimValidator runs every rule of a default demand claim.
type DefaultDemandClaimValidator struct {
	Rules []DefaultDemandClaimRule
}

func (d *DefaultDemandClaimValidator) Validate(item *DefaultDemandClaim) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultDemandClaimValidator) RequireValid(item *DefaultDemandClaim) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultDemandClaimValidator) ValidateAll(items []*DefaultDemandClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultDemandClaimValidator() *DefaultDemandClaimValidator {
	return &DefaultDemandClaimValidator{
		Rules: []DefaultDemandClaimRule{
			&DefaultDemandClaimCeilingRangeRule{Min: 8.7, Max: 506.4},
			&DefaultDemandClaimAllowedLabelRule{Allowed: []string{}},
			&DefaultDemandClaimRequiredCodeRule{Message: "default demand claim needs a value"},
			&DefaultDemandClaimRatioRangeRule{Min: 6.2, Max: 1284.7},
		},
	}
}

// DefaultDemandClaimModifier is one step of the default demand claim calculation.
type DefaultDemandClaimModifier interface {
	Describe() string
	Adjust(item *DefaultDemandClaim, value float64) float64
}

type MinimumDefaultDemandClaimAdjuster struct {
	Minimum float64
}

var _ DefaultDemandClaimModifier = (*MinimumDefaultDemandClaimAdjuster)(nil)

func (m *MinimumDefaultDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultDemandClaimAdjuster) Adjust(item *DefaultDemandClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultDemandClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultDemandClaimModifier = (*TieredDefaultDemandClaimAdjuster)(nil)

func (tddca *TieredDefaultDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tddca.Bounds))
}

func (tddca *TieredDefaultDemandClaimAdjuster) Adjust(item *DefaultDemandClaim, value float64) float64 {
	for index := range len(tddca.Bounds) {
		if value <= tddca.Bounds[index] && index < len(tddca.Rates) {
			return value * tddca.Rates[index]
		}
	}
	return value
}

type DefaultDemandClaimCeilingOffsetAdjuster struct {
	Weight float64
}

var _ DefaultDemandClaimModifier = (*DefaultDemandClaimCeilingOffsetAdjuster)(nil)

func (d *DefaultDemandClaimCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", d.Weight)
}

func (d *DefaultDemandClaimCeilingOffsetAdjuster) Adjust(item *DefaultDemandClaim, value float64) float64 {
	return value + item.Ceiling*d.Weight
}

type CapDefaultDemandClaimAdjuster struct {
	Cap float64
}

var _ DefaultDemandClaimModifier = (*CapDefaultDemandClaimAdjuster)(nil)

func (c *CapDefaultDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultDemandClaimAdjuster) Adjust(item *DefaultDemandClaim, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultDemandClaimEngine runs the default demand claim steps in order and keeps a trace of each.
type DefaultDemandClaimEngine struct {
	Steps   []DefaultDemandClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultDemandClaimEngine) Run(item *DefaultDemandClaim) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultDemandClaimEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultDemandClaimEngine) EvaluateAll(items []*DefaultDemandClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultDemandClaimEngine() *DefaultDemandClaimEngine {
	return &DefaultDemandClaimEngine{
		Steps: []DefaultDemandClaimModifier{
			&MinimumDefaultDemandClaimAdjuster{Minimum: 42.2},
			&TieredDefaultDemandClaimAdjuster{Bounds: []float64{2160.0, 2970.0}, Rates: []float64{1.05, 1.18}},
			&DefaultDemandClaimCeilingOffsetAdjuster{Weight: 0.4},
			&CapDefaultDemandClaimAdjuster{Cap: 4045.0},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 29174.3,
	}
}

// DefaultDemandClaimReport totals of default demand claims by category.
type DefaultDemandClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultDemandClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultDemandClaimReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultDemandClaimReport(title string, items []*DefaultDemandClaim, clockValue clock.Clock) *DefaultDemandClaimReport {
	groups := collections.GroupBy(items, func(entry *DefaultDemandClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultDemandClaim) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultDemandClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultDemandClaim names the band a default demand claim score falls in.
func ClassifyDefaultDemandClaim(score float64) string {
	if score < 21.4 {
		return "watch"
	}
	if score < 31.3 {
		return "minimal"
	}
	if score < 60.6 {
		return "medium"
	}
	if score < 87.7 {
		return "low"
	}
	return "critical"
}

// DefaultDemandClaimBudgetFit counts how many amounts fit in a budget of 87409.0, in order.
func DefaultDemandClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87409.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDefaultDemandClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
