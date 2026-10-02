package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalWindowStatus where a order proposal window is in its life cycle.
type OrderProposalWindowStatus string

const (
	OrderProposalWindowStatusIdle     OrderProposalWindowStatus = "idle"
	OrderProposalWindowStatusWarming  OrderProposalWindowStatus = "warming"
	OrderProposalWindowStatusReady    OrderProposalWindowStatus = "ready"
	OrderProposalWindowStatusDraining OrderProposalWindowStatus = "draining"
	OrderProposalWindowStatusStopped  OrderProposalWindowStatus = "stopped"
)

// OrderProposalWindow is a order proposal window as the order proposal team keeps it.
type OrderProposalWindow struct {
	Code       string
	Name       string
	Region     string
	ShelfCode  string
	Threshold  float64
	ListPrice  float64
	CreatedAt  int
	Country    string
	Pinned     bool
	FloorValue float64
	Discount   float64
	Status     OrderProposalWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalWindow) IsTerminal() bool {
	switch o.Status {
	case OrderProposalWindowStatusStopped:
		return true
	}
	return false
}

func (o *OrderProposalWindow) CanMoveTo(next OrderProposalWindowStatus) bool {
	switch o.Status {
	case OrderProposalWindowStatusIdle:
		switch next {
		case OrderProposalWindowStatusWarming, OrderProposalWindowStatusStopped:
			return true
		}
		return false
	case OrderProposalWindowStatusWarming:
		return next == OrderProposalWindowStatusStopped
	case OrderProposalWindowStatusReady:
		switch next {
		case OrderProposalWindowStatusDraining, OrderProposalWindowStatusStopped:
			return true
		}
		return false
	case OrderProposalWindowStatusDraining:
		switch next {
		case OrderProposalWindowStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalWindow) MoveTo(next OrderProposalWindowStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal window %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalWindow) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OrderProposalWindow) WeightedExposure() float64 {
	return math.Round((o.FloorValue-o.Threshold)*100) / 100
}

func (o *OrderProposalWindow) Copy() *OrderProposalWindow {
	return &OrderProposalWindow{
		Code:       o.Code,
		Name:       o.Name,
		Region:     o.Region,
		ShelfCode:  o.ShelfCode,
		Threshold:  o.Threshold,
		ListPrice:  o.ListPrice,
		CreatedAt:  o.CreatedAt,
		Country:    o.Country,
		Pinned:     o.Pinned,
		FloorValue: o.FloorValue,
		Discount:   o.Discount,
		Status:     o.Status,
	}
}

func (o *OrderProposalWindow) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOrderProposalWindow starts a order proposal window in status idle.
func NewOrderProposalWindow(code string, name string) *OrderProposalWindow {
	return &OrderProposalWindow{
		Code:       code,
		Name:       name,
		Region:     "",
		ShelfCode:  "",
		Threshold:  0.0,
		ListPrice:  0.0,
		CreatedAt:  0,
		Country:    "",
		Pinned:     false,
		FloorValue: 0.0,
		Discount:   0.0,
		Status:     OrderProposalWindowStatusIdle,
	}
}

// OrderProposalWindowRule is a rule a order proposal window must pass. Check returns its problems, or none.
type OrderProposalWindowRule interface {
	Check(item *OrderProposalWindow) []string
}

type OrderProposalWindowCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalWindowRule = (*OrderProposalWindowCodeLengthRule)(nil)

func (o *OrderProposalWindowCodeLengthRule) Check(item *OrderProposalWindow) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalWindowThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalWindowRule = (*OrderProposalWindowThresholdRangeRule)(nil)

func (o *OrderProposalWindowThresholdRangeRule) Check(item *OrderProposalWindow) []string {
	value := item.Threshold
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalWindowRequiredRegionRule struct {
	Message string
}

var _ OrderProposalWindowRule = (*OrderProposalWindowRequiredRegionRule)(nil)

func (o *OrderProposalWindowRequiredRegionRule) Check(item *OrderProposalWindow) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalWindowRequiredShelfCodeRule struct {
	Message string
}

var _ OrderProposalWindowRule = (*OrderProposalWindowRequiredShelfCodeRule)(nil)

func (o *OrderProposalWindowRequiredShelfCodeRule) Check(item *OrderProposalWindow) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalWindowListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalWindowRule = (*OrderProposalWindowListPriceRangeRule)(nil)

func (o *OrderProposalWindowListPriceRangeRule) Check(item *OrderProposalWindow) []string {
	value := item.ListPrice
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalWindowCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalWindowRule = (*OrderProposalWindowCreatedAtRangeRule)(nil)

func (o *OrderProposalWindowCreatedAtRangeRule) Check(item *OrderProposalWindow) []string {
	value := item.CreatedAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OrderProposalWindowValidator runs every rule of a order proposal window.
type OrderProposalWindowValidator struct {
	Rules []OrderProposalWindowRule
}

func (o *OrderProposalWindowValidator) Validate(item *OrderProposalWindow) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalWindowValidator) RequireValid(item *OrderProposalWindow) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalWindowValidator) ValidateAll(items []*OrderProposalWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalWindowValidator() *OrderProposalWindowValidator {
	return &OrderProposalWindowValidator{
		Rules: []OrderProposalWindowRule{
			&OrderProposalWindowCodeLengthRule{MaxLength: 32},
			&OrderProposalWindowThresholdRangeRule{Min: 2.6, Max: 4519.5},
			&OrderProposalWindowRequiredRegionRule{Message: "order proposal window needs this field"},
			&OrderProposalWindowRequiredShelfCodeRule{Message: "order proposal window needs a value"},
			&OrderProposalWindowListPriceRangeRule{Min: 8.8, Max: 3587.3},
			&OrderProposalWindowCreatedAtRangeRule{Min: 32, Max: 1000},
		},
	}
}

// OrderProposalWindowFactor is one step of the order proposal window calculation.
type OrderProposalWindowFactor interface {
	Describe() string
	Adjust(item *OrderProposalWindow, value float64) float64
}

type PercentOrderProposalWindowAdjuster struct {
	Percent float64
}

var _ OrderProposalWindowFactor = (*PercentOrderProposalWindowAdjuster)(nil)

func (p *PercentOrderProposalWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalWindowAdjuster) Adjust(item *OrderProposalWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionOrderProposalWindowAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalWindowFactor = (*RegionOrderProposalWindowAdjuster)(nil)

func (r *RegionOrderProposalWindowAdjuster) Describe() string {
	return "by region"
}

func (r *RegionOrderProposalWindowAdjuster) Adjust(item *OrderProposalWindow, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumOrderProposalWindowAdjuster struct {
	Minimum float64
}

var _ OrderProposalWindowFactor = (*MinimumOrderProposalWindowAdjuster)(nil)

func (m *MinimumOrderProposalWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalWindowAdjuster) Adjust(item *OrderProposalWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOrderProposalWindowAdjuster struct {
	Step float64
}

var _ OrderProposalWindowFactor = (*RoundingOrderProposalWindowAdjuster)(nil)

func (r *RoundingOrderProposalWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOrderProposalWindowAdjuster) Adjust(item *OrderProposalWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOrderProposalWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OrderProposalWindowFactor = (*FlaggedOrderProposalWindowAdjuster)(nil)

func (f *FlaggedOrderProposalWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOrderProposalWindowAdjuster) Adjust(item *OrderProposalWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OrderProposalWindowEngine runs the order proposal window steps in order and keeps a trace of each.
type OrderProposalWindowEngine struct {
	Steps   []OrderProposalWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalWindowEngine) Evaluate(item *OrderProposalWindow) float64 {
	current := item.WeightedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OrderProposalWindowEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalWindowEngine) EvaluateAll(items []*OrderProposalWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOrderProposalWindowEngine(flagsValue *flags.Registry) *OrderProposalWindowEngine {
	return &OrderProposalWindowEngine{
		Steps: []OrderProposalWindowFactor{
			&PercentOrderProposalWindowAdjuster{Percent: 19.5},
			&RegionOrderProposalWindowAdjuster{Factors: map[string]float64{"north": 0.99}},
			&MinimumOrderProposalWindowAdjuster{Minimum: 0.2},
			&RoundingOrderProposalWindowAdjuster{Step: 5.0},
			&FlaggedOrderProposalWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "order-proposal-window-legacy",
				Percent: 4.3,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 63067.4,
	}
}

// OrderProposalWindowView how screens and exports show a order proposal window.
type OrderProposalWindowView struct {
	Code          string
	Name          string
	Region        string
	ShelfCode     string
	ThresholdText string
	ListPrice     string
	CreatedAt     string
	CountryText   string
	Pinned        string
	FloorValue    string
	Discount      string
	StatusLabel   string
}

func ToOrderProposalWindowView(item *OrderProposalWindow) *OrderProposalWindowView {
	return &OrderProposalWindowView{
		Code:          item.Code,
		Name:          item.Name,
		Region:        text.Truncate(item.Region, 40),
		ShelfCode:     item.ShelfCode,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		CountryText:   item.Country,
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalWindowViews(items []*OrderProposalWindow) []*OrderProposalWindowView {
	views := []*OrderProposalWindowView{}
	for _, item := range items {
		views = append(views, ToOrderProposalWindowView(item))
	}
	return views
}

func SumOrderProposalWindowView(view *OrderProposalWindowView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedThreshold + parsedListPrice + float64(parsedCreatedAt), nil
}

// OrderProposalWindowReport totals of order proposal windows by region.
type OrderProposalWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalWindowReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalWindowReport(title string, items []*OrderProposalWindow, clockValue clock.Clock) *OrderProposalWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &OrderProposalWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func OrderProposalWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeOrderProposalWindowCode puts a order proposal window code in its canonical OPW- form.
func NormalizeOrderProposalWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPW-") {
		return clean
	}
	return fmt.Sprintf("OPW-%v", strings.ReplaceAll(clean, " ", "-"))
}
