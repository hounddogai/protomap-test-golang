package allocation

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

// PickupSlotSummaryStatus where a pickup slot summary is in its life cycle.
type PickupSlotSummaryStatus string

const (
	PickupSlotSummaryStatusIdle     PickupSlotSummaryStatus = "idle"
	PickupSlotSummaryStatusWarming  PickupSlotSummaryStatus = "warming"
	PickupSlotSummaryStatusReady    PickupSlotSummaryStatus = "ready"
	PickupSlotSummaryStatusDraining PickupSlotSummaryStatus = "draining"
	PickupSlotSummaryStatusStopped  PickupSlotSummaryStatus = "stopped"
)

// PickupSlotSummary is the record of a pickup slot summary and its current status.
type PickupSlotSummary struct {
	Code       string
	Label      string
	Threshold  float64
	FloorValue float64
	SKU        string
	BasketSize int
	Minimum    float64
	TaxCode    string
	PackSize   int
	Version    int
	Status     PickupSlotSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotSummary) IsTerminal() bool {
	switch p.Status {
	case PickupSlotSummaryStatusStopped:
		return true
	}
	return false
}

func (p *PickupSlotSummary) CanMoveTo(next PickupSlotSummaryStatus) bool {
	switch p.Status {
	case PickupSlotSummaryStatusIdle:
		return next == PickupSlotSummaryStatusReady
	case PickupSlotSummaryStatusWarming:
		switch next {
		case PickupSlotSummaryStatusDraining, PickupSlotSummaryStatusStopped:
			return true
		}
		return false
	case PickupSlotSummaryStatusReady:
		switch next {
		case PickupSlotSummaryStatusStopped:
			return true
		}
		return false
	case PickupSlotSummaryStatusDraining:
		switch next {
		case PickupSlotSummaryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotSummary) MoveTo(next PickupSlotSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PickupSlotSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "pickup slot summary", p.Code)
}

func (p *PickupSlotSummary) WeightedLoad() float64 {
	return math.Round((float64(p.Version)-p.FloorValue)*100) / 100
}

func (p *PickupSlotSummary) Copy() *PickupSlotSummary {
	return &PickupSlotSummary{
		Code:       p.Code,
		Label:      p.Label,
		Threshold:  p.Threshold,
		FloorValue: p.FloorValue,
		SKU:        p.SKU,
		BasketSize: p.BasketSize,
		Minimum:    p.Minimum,
		TaxCode:    p.TaxCode,
		PackSize:   p.PackSize,
		Version:    p.Version,
		Status:     p.Status,
	}
}

func (p *PickupSlotSummary) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPickupSlotSummary starts a pickup slot summary in status idle.
func NewPickupSlotSummary(code string, label string) *PickupSlotSummary {
	return &PickupSlotSummary{
		Code:       code,
		Label:      label,
		Threshold:  0.0,
		FloorValue: 0.0,
		SKU:        "",
		BasketSize: 0,
		Minimum:    0.0,
		TaxCode:    "",
		PackSize:   0,
		Version:    0,
		Status:     PickupSlotSummaryStatusIdle,
	}
}

// PickupSlotSummaryRule is a rule a pickup slot summary must pass. Check returns its problems, or none.
type PickupSlotSummaryRule interface {
	Check(item *PickupSlotSummary) []string
}

type PickupSlotSummaryRequiredLabelRule struct {
	Message string
}

var _ PickupSlotSummaryRule = (*PickupSlotSummaryRequiredLabelRule)(nil)

func (p *PickupSlotSummaryRequiredLabelRule) Check(item *PickupSlotSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotSummaryFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotSummaryRule = (*PickupSlotSummaryFloorValueRangeRule)(nil)

func (p *PickupSlotSummaryFloorValueRangeRule) Check(item *PickupSlotSummary) []string {
	value := item.FloorValue
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotSummaryRequiredTaxCodeRule struct {
	Message string
}

var _ PickupSlotSummaryRule = (*PickupSlotSummaryRequiredTaxCodeRule)(nil)

func (p *PickupSlotSummaryRequiredTaxCodeRule) Check(item *PickupSlotSummary) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotSummarySKULengthRule struct {
	MaxLength int
}

var _ PickupSlotSummaryRule = (*PickupSlotSummarySKULengthRule)(nil)

func (p *PickupSlotSummarySKULengthRule) Check(item *PickupSlotSummary) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotSummaryValidator runs every rule of a pickup slot summary.
type PickupSlotSummaryValidator struct {
	Rules []PickupSlotSummaryRule
}

func (p *PickupSlotSummaryValidator) Validate(item *PickupSlotSummary) []string {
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

func (p *PickupSlotSummaryValidator) RequireValid(item *PickupSlotSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotSummaryValidator) ValidateAll(items []*PickupSlotSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotSummaryValidator() *PickupSlotSummaryValidator {
	return &PickupSlotSummaryValidator{
		Rules: []PickupSlotSummaryRule{
			&PickupSlotSummaryRequiredLabelRule{Message: "pickup slot summary needs an entry"},
			&PickupSlotSummaryFloorValueRangeRule{Min: 4.7, Max: 4959.2},
			&PickupSlotSummaryRequiredTaxCodeRule{Message: "pickup slot summary needs this field"},
			&PickupSlotSummarySKULengthRule{MaxLength: 32},
		},
	}
}

// PickupSlotSummaryStep is one step of the pickup slot summary calculation.
type PickupSlotSummaryStep interface {
	Describe() string
	Adjust(item *PickupSlotSummary, value float64) float64
}

type MinimumPickupSlotSummaryAdjuster struct {
	Minimum float64
}

var _ PickupSlotSummaryStep = (*MinimumPickupSlotSummaryAdjuster)(nil)

func (m *MinimumPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotSummaryAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelPickupSlotSummaryAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotSummaryStep = (*LabelPickupSlotSummaryAdjuster)(nil)

func (l *LabelPickupSlotSummaryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPickupSlotSummaryAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPickupSlotSummaryAdjuster struct {
	Cap float64
}

var _ PickupSlotSummaryStep = (*CapPickupSlotSummaryAdjuster)(nil)

func (c *CapPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotSummaryAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	return min(value, c.Cap)
}

type PickupSlotSummaryThresholdOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotSummaryStep = (*PickupSlotSummaryThresholdOffsetAdjuster)(nil)

func (p *PickupSlotSummaryThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", p.Weight)
}

func (p *PickupSlotSummaryThresholdOffsetAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	return value + item.Threshold*p.Weight
}

type PercentPickupSlotSummaryAdjuster struct {
	Percent float64
}

var _ PickupSlotSummaryStep = (*PercentPickupSlotSummaryAdjuster)(nil)

func (p *PercentPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotSummaryAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPickupSlotSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotSummaryStep = (*TieredPickupSlotSummaryAdjuster)(nil)

func (tpssa *TieredPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpssa.Bounds))
}

func (tpssa *TieredPickupSlotSummaryAdjuster) Adjust(item *PickupSlotSummary, value float64) float64 {
	for index := range len(tpssa.Bounds) {
		if value <= tpssa.Bounds[index] && index < len(tpssa.Rates) {
			return value * tpssa.Rates[index]
		}
	}
	return value
}

// PickupSlotSummaryEngine runs the pickup slot summary steps in order and keeps a trace of each.
type PickupSlotSummaryEngine struct {
	Steps   []PickupSlotSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotSummaryEngine) Evaluate(item *PickupSlotSummary) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotSummaryEngine) EvaluateAll(items []*PickupSlotSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPickupSlotSummaryEngine() *PickupSlotSummaryEngine {
	return &PickupSlotSummaryEngine{
		Steps: []PickupSlotSummaryStep{
			&MinimumPickupSlotSummaryAdjuster{Minimum: 0.9},
			&LabelPickupSlotSummaryAdjuster{Factors: map[string]float64{"south": 0.85}},
			&CapPickupSlotSummaryAdjuster{Cap: 12183.0},
			&PickupSlotSummaryThresholdOffsetAdjuster{Weight: 1.59},
			&PercentPickupSlotSummaryAdjuster{Percent: -4.4},
			&TieredPickupSlotSummaryAdjuster{Bounds: []float64{1145.0, 8764.0}, Rates: []float64{0.88, 1.01}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 4368.3,
	}
}

// PickupSlotSummaryView how screens and exports show a pickup slot summary.
type PickupSlotSummaryView struct {
	Code           string
	Label          string
	Threshold      string
	FloorValue     string
	SKU            string
	BasketSizeText string
	Minimum        string
	TaxCode        string
	PackSizeText   string
	VersionText    string
	StatusLabel    string
}

func ToPickupSlotSummaryView(item *PickupSlotSummary) *PickupSlotSummaryView {
	return &PickupSlotSummaryView{
		Code:           item.Code,
		Label:          item.Label,
		Threshold:      strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		FloorValue:     strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		SKU:            text.Truncate(item.SKU, 80),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		TaxCode:        item.TaxCode,
		PackSizeText:   strconv.Itoa(item.PackSize),
		VersionText:    strconv.Itoa(item.Version),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotSummaryViews(items []*PickupSlotSummary) []*PickupSlotSummaryView {
	views := []*PickupSlotSummaryView{}
	for _, item := range items {
		views = append(views, ToPickupSlotSummaryView(item))
	}
	return views
}

func SumPickupSlotSummaryView(view *PickupSlotSummaryView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedThreshold + parsedFloorValue + float64(parsedBasketSize), nil
}

// PickupSlotSummaryReport totals of pickup slot summaries by label.
type PickupSlotSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotSummaryReport) Render() string {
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

func BuildPickupSlotSummaryReport(title string, items []*PickupSlotSummary, clockValue clock.Clock) *PickupSlotSummaryReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotSummary) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePickupSlotSummaryCode puts a pickup slot summary code in its canonical PSS- form.
func NormalizePickupSlotSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSS-") {
		return clean
	}
	return fmt.Sprintf("PSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPickupSlotSummary names the band a pickup slot summary score falls in.
func ClassifyPickupSlotSummary(score float64) string {
	if score < 4.9 {
		return "elevated"
	}
	if score < 34.4 {
		return "medium"
	}
	if score < 63.6 {
		return "minimal"
	}
	return "low"
}
