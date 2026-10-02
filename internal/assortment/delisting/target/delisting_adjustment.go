package target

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

// DelistingAdjustmentStatus where a delisting adjustment is in its life cycle.
type DelistingAdjustmentStatus string

const (
	DelistingAdjustmentStatusOpen     DelistingAdjustmentStatus = "open"
	DelistingAdjustmentStatusInReview DelistingAdjustmentStatus = "in_review"
	DelistingAdjustmentStatusResolved DelistingAdjustmentStatus = "resolved"
	DelistingAdjustmentStatusReopened DelistingAdjustmentStatus = "reopened"
	DelistingAdjustmentStatusArchived DelistingAdjustmentStatus = "archived"
)

// DelistingAdjustment is one delisting adjustment, with what the planners need to act on it.
type DelistingAdjustment struct {
	Code      string
	Name      string
	ShelfCode string
	VendorID  string
	Title     string
	Tags      []string
	Cost      float64
	Margin    float64
	OwnerID   string
	Checksum  string
	Status    DelistingAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingAdjustment) IsTerminal() bool {
	switch d.Status {
	case DelistingAdjustmentStatusArchived:
		return true
	}
	return false
}

func (d *DelistingAdjustment) CanMoveTo(next DelistingAdjustmentStatus) bool {
	switch d.Status {
	case DelistingAdjustmentStatusOpen:
		return next == DelistingAdjustmentStatusInReview || next == DelistingAdjustmentStatusReopened
	case DelistingAdjustmentStatusInReview:
		return next == DelistingAdjustmentStatusResolved
	case DelistingAdjustmentStatusResolved:
		return next == DelistingAdjustmentStatusReopened || next == DelistingAdjustmentStatusArchived
	case DelistingAdjustmentStatusReopened:
		switch next {
		case DelistingAdjustmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingAdjustment) MoveTo(next DelistingAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DelistingAdjustment) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DelistingAdjustment) EffectiveTotal() float64 {
	return math.Round((d.Margin+d.Cost)*100) / 100
}

func (d *DelistingAdjustment) Copy() *DelistingAdjustment {
	return &DelistingAdjustment{
		Code:      d.Code,
		Name:      d.Name,
		ShelfCode: d.ShelfCode,
		VendorID:  d.VendorID,
		Title:     d.Title,
		Tags:      d.Tags,
		Cost:      d.Cost,
		Margin:    d.Margin,
		OwnerID:   d.OwnerID,
		Checksum:  d.Checksum,
		Status:    d.Status,
	}
}

func (d *DelistingAdjustment) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDelistingAdjustment starts a delisting adjustment in status open.
func NewDelistingAdjustment(code string, name string) *DelistingAdjustment {
	return &DelistingAdjustment{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		VendorID:  "",
		Title:     "",
		Tags:      []string{},
		Cost:      0.0,
		Margin:    0.0,
		OwnerID:   "",
		Checksum:  "",
		Status:    DelistingAdjustmentStatusOpen,
	}
}

// DelistingAdjustmentRule is a rule a delisting adjustment must pass. Check returns its problems, or none.
type DelistingAdjustmentRule interface {
	Check(item *DelistingAdjustment) []string
}

type DelistingAdjustmentCostRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingAdjustmentRule = (*DelistingAdjustmentCostRangeRule)(nil)

func (d *DelistingAdjustmentCostRangeRule) Check(item *DelistingAdjustment) []string {
	value := item.Cost
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingAdjustmentRequiredNameRule struct {
	Message string
}

var _ DelistingAdjustmentRule = (*DelistingAdjustmentRequiredNameRule)(nil)

func (d *DelistingAdjustmentRequiredNameRule) Check(item *DelistingAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingAdjustmentMarginRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingAdjustmentRule = (*DelistingAdjustmentMarginRangeRule)(nil)

func (d *DelistingAdjustmentMarginRangeRule) Check(item *DelistingAdjustment) []string {
	value := item.Margin
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingAdjustmentRequiredCodeRule struct {
	Message string
}

var _ DelistingAdjustmentRule = (*DelistingAdjustmentRequiredCodeRule)(nil)

func (d *DelistingAdjustmentRequiredCodeRule) Check(item *DelistingAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ DelistingAdjustmentRule = (*DelistingAdjustmentNameLengthRule)(nil)

func (d *DelistingAdjustmentNameLengthRule) Check(item *DelistingAdjustment) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingAdjustmentValidator runs every rule of a delisting adjustment.
type DelistingAdjustmentValidator struct {
	Rules []DelistingAdjustmentRule
}

func (d *DelistingAdjustmentValidator) Validate(item *DelistingAdjustment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingAdjustmentValidator) RequireValid(item *DelistingAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingAdjustmentValidator) ValidateAll(items []*DelistingAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingAdjustmentValidator() *DelistingAdjustmentValidator {
	return &DelistingAdjustmentValidator{
		Rules: []DelistingAdjustmentRule{
			&DelistingAdjustmentCostRangeRule{Min: 4.1, Max: 1849.5},
			&DelistingAdjustmentRequiredNameRule{Message: "delisting adjustment needs this field"},
			&DelistingAdjustmentMarginRangeRule{Min: 1.4, Max: 4514.9},
			&DelistingAdjustmentRequiredCodeRule{Message: "delisting adjustment needs this field"},
			&DelistingAdjustmentNameLengthRule{MaxLength: 255},
		},
	}
}

// DelistingAdjustmentModifier is one step of the delisting adjustment calculation.
type DelistingAdjustmentModifier interface {
	Describe() string
	Adjust(item *DelistingAdjustment, value float64) float64
}

type NameDelistingAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ DelistingAdjustmentModifier = (*NameDelistingAdjustmentAdjuster)(nil)

func (n *NameDelistingAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameDelistingAdjustmentAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDelistingAdjustmentAdjuster struct {
	Step float64
}

var _ DelistingAdjustmentModifier = (*RoundingDelistingAdjustmentAdjuster)(nil)

func (r *RoundingDelistingAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingAdjustmentAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDelistingAdjustmentAdjuster struct {
	Percent float64
}

var _ DelistingAdjustmentModifier = (*PercentDelistingAdjustmentAdjuster)(nil)

func (p *PercentDelistingAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingAdjustmentAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDelistingAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingAdjustmentModifier = (*TieredDelistingAdjustmentAdjuster)(nil)

func (tdaa *TieredDelistingAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDelistingAdjustmentAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type FlaggedDelistingAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingAdjustmentModifier = (*FlaggedDelistingAdjustmentAdjuster)(nil)

func (f *FlaggedDelistingAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingAdjustmentAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DelistingAdjustmentCostOffsetAdjuster struct {
	Weight float64
}

var _ DelistingAdjustmentModifier = (*DelistingAdjustmentCostOffsetAdjuster)(nil)

func (d *DelistingAdjustmentCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", d.Weight)
}

func (d *DelistingAdjustmentCostOffsetAdjuster) Adjust(item *DelistingAdjustment, value float64) float64 {
	return value + item.Cost*d.Weight
}

// DelistingAdjustmentEngine runs the delisting adjustment steps in order and keeps a trace of each.
type DelistingAdjustmentEngine struct {
	Steps   []DelistingAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingAdjustmentEngine) Price(item *DelistingAdjustment) float64 {
	current := item.EffectiveTotal()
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

func (d *DelistingAdjustmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingAdjustmentEngine) EvaluateAll(items []*DelistingAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDelistingAdjustmentEngine(flagsValue *flags.Registry) *DelistingAdjustmentEngine {
	return &DelistingAdjustmentEngine{
		Steps: []DelistingAdjustmentModifier{
			&NameDelistingAdjustmentAdjuster{Factors: map[string]float64{"online": 1.05, "central": 0.85}},
			&RoundingDelistingAdjustmentAdjuster{Step: 0.05},
			&PercentDelistingAdjustmentAdjuster{Percent: -17.3},
			&TieredDelistingAdjustmentAdjuster{
				Bounds: []float64{509.0, 1616.0, 2266.0, 9220.0},
				Rates:  []float64{1.16, 0.88, 0.91, 0.85},
			},
			&FlaggedDelistingAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-adjustment-global",
				Percent: 9.2,
			},
			&DelistingAdjustmentCostOffsetAdjuster{Weight: 0.35},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 71883.2,
	}
}

// DelistingAdjustmentView how screens and exports show a delisting adjustment.
type DelistingAdjustmentView struct {
	Code          string
	Name          string
	ShelfCodeText string
	VendorID      string
	Title         string
	CostText      string
	MarginText    string
	OwnerID       string
	ChecksumText  string
	StatusLabel   string
}

func ToDelistingAdjustmentView(item *DelistingAdjustment) *DelistingAdjustmentView {
	return &DelistingAdjustmentView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 64),
		ShelfCodeText: item.ShelfCode,
		VendorID:      text.Truncate(item.VendorID, 80),
		Title:         item.Title,
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		OwnerID:       item.OwnerID,
		ChecksumText:  text.Truncate(item.Checksum, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingAdjustmentViews(items []*DelistingAdjustment) []*DelistingAdjustmentView {
	views := []*DelistingAdjustmentView{}
	for _, item := range items {
		views = append(views, ToDelistingAdjustmentView(item))
	}
	return views
}

func SumDelistingAdjustmentView(view *DelistingAdjustmentView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedCost + parsedMargin, nil
}

// DelistingAdjustmentReport totals of delisting adjustments by name.
type DelistingAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingAdjustmentReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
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

func BuildDelistingAdjustmentReport(title string, items []*DelistingAdjustment, clockValue clock.Clock) *DelistingAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *DelistingAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingAdjustment) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DelistingAdjustmentBudgetFit counts how many amounts fit in a budget of 7931.0, in order.
func DelistingAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7931.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDelistingAdjustmentCode puts a delisting adjustment code in its canonical DA- form.
func NormalizeDelistingAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DA-") {
		return clean
	}
	return fmt.Sprintf("DA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
