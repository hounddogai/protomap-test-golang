package draft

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

// PromoPlanItemStatus where a promo plan item is in its life cycle.
type PromoPlanItemStatus string

const (
	PromoPlanItemStatusOpen     PromoPlanItemStatus = "open"
	PromoPlanItemStatusInReview PromoPlanItemStatus = "in_review"
	PromoPlanItemStatusResolved PromoPlanItemStatus = "resolved"
	PromoPlanItemStatusReopened PromoPlanItemStatus = "reopened"
	PromoPlanItemStatusArchived PromoPlanItemStatus = "archived"
)

// PromoPlanItem is a promo plan item. Its code is unique within a tenant.
type PromoPlanItem struct {
	Code      string
	Name      string
	UpdatedAt int
	Weight    float64
	ShelfCode string
	Unit      string
	Status    PromoPlanItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanItem) IsTerminal() bool {
	switch p.Status {
	case PromoPlanItemStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanItem) CanMoveTo(next PromoPlanItemStatus) bool {
	switch p.Status {
	case PromoPlanItemStatusOpen:
		switch next {
		case PromoPlanItemStatusInReview:
			return true
		}
		return false
	case PromoPlanItemStatusInReview:
		switch next {
		case PromoPlanItemStatusReopened, PromoPlanItemStatusArchived:
			return true
		}
		return false
	case PromoPlanItemStatusResolved:
		switch next {
		case PromoPlanItemStatusReopened, PromoPlanItemStatusArchived:
			return true
		}
		return false
	case PromoPlanItemStatusReopened:
		switch next {
		case PromoPlanItemStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanItem) MoveTo(next PromoPlanItemStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan item %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanItem) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PromoPlanItem) AdjustedLoad() float64 {
	return math.Round((p.Weight-float64(p.UpdatedAt))*100) / 100
}

func (p *PromoPlanItem) Copy() *PromoPlanItem {
	return &PromoPlanItem{
		Code:      p.Code,
		Name:      p.Name,
		UpdatedAt: p.UpdatedAt,
		Weight:    p.Weight,
		ShelfCode: p.ShelfCode,
		Unit:      p.Unit,
		Status:    p.Status,
	}
}

func (p *PromoPlanItem) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPromoPlanItem starts a promo plan item in status open.
func NewPromoPlanItem(code string, name string) *PromoPlanItem {
	return &PromoPlanItem{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Weight:    0.0,
		ShelfCode: "",
		Unit:      "",
		Status:    PromoPlanItemStatusOpen,
	}
}

// PromoPlanItemRule is a rule a promo plan item must pass. Check returns its problems, or none.
type PromoPlanItemRule interface {
	Check(item *PromoPlanItem) []string
}

type PromoPlanItemWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanItemRule = (*PromoPlanItemWeightRangeRule)(nil)

func (p *PromoPlanItemWeightRangeRule) Check(item *PromoPlanItem) []string {
	value := item.Weight
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanItemCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanItemRule = (*PromoPlanItemCodeLengthRule)(nil)

func (p *PromoPlanItemCodeLengthRule) Check(item *PromoPlanItem) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanItemShelfCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanItemRule = (*PromoPlanItemShelfCodeLengthRule)(nil)

func (p *PromoPlanItemShelfCodeLengthRule) Check(item *PromoPlanItem) []string {
	size := len(item.ShelfCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanItemValidator runs every rule of a promo plan item.
type PromoPlanItemValidator struct {
	Rules []PromoPlanItemRule
}

func (p *PromoPlanItemValidator) Validate(item *PromoPlanItem) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanItemValidator) RequireValid(item *PromoPlanItem) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanItemValidator) ValidateAll(items []*PromoPlanItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanItemValidator() *PromoPlanItemValidator {
	return &PromoPlanItemValidator{
		Rules: []PromoPlanItemRule{
			&PromoPlanItemWeightRangeRule{Min: 1.2, Max: 1237.5},
			&PromoPlanItemCodeLengthRule{MaxLength: 3600},
			&PromoPlanItemShelfCodeLengthRule{MaxLength: 255},
		},
	}
}

// PromoPlanItemFactor is one step of the promo plan item calculation.
type PromoPlanItemFactor interface {
	Describe() string
	Adjust(item *PromoPlanItem, value float64) float64
}

type UnitPromoPlanItemAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanItemFactor = (*UnitPromoPlanItemAdjuster)(nil)

func (u *UnitPromoPlanItemAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitPromoPlanItemAdjuster) Adjust(item *PromoPlanItem, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPromoPlanItemAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanItemFactor = (*TieredPromoPlanItemAdjuster)(nil)

func (tppia *TieredPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppia.Bounds))
}

func (tppia *TieredPromoPlanItemAdjuster) Adjust(item *PromoPlanItem, value float64) float64 {
	for index := range len(tppia.Bounds) {
		if value <= tppia.Bounds[index] && index < len(tppia.Rates) {
			return value * tppia.Rates[index]
		}
	}
	return value
}

type CapPromoPlanItemAdjuster struct {
	Cap float64
}

var _ PromoPlanItemFactor = (*CapPromoPlanItemAdjuster)(nil)

func (c *CapPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPromoPlanItemAdjuster) Adjust(item *PromoPlanItem, value float64) float64 {
	return min(value, c.Cap)
}

// PromoPlanItemEngine runs the promo plan item steps in order and keeps a trace of each.
type PromoPlanItemEngine struct {
	Steps   []PromoPlanItemFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanItemEngine) Compute(item *PromoPlanItem) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanItemEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanItemEngine) EvaluateAll(items []*PromoPlanItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPromoPlanItemEngine() *PromoPlanItemEngine {
	return &PromoPlanItemEngine{
		Steps: []PromoPlanItemFactor{
			&UnitPromoPlanItemAdjuster{Factors: map[string]float64{"online": 1.12, "north": 1.1, "east": 1.21}},
			&TieredPromoPlanItemAdjuster{Bounds: []float64{1797.0, 3826.0}, Rates: []float64{0.82, 0.86}},
			&CapPromoPlanItemAdjuster{Cap: 19685.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 57390.8,
	}
}

// PromoPlanItemView how screens and exports show a promo plan item.
type PromoPlanItemView struct {
	Code        string
	Name        string
	UpdatedAt   string
	WeightText  string
	ShelfCode   string
	Unit        string
	StatusLabel string
}

func ToPromoPlanItemView(item *PromoPlanItem) *PromoPlanItemView {
	return &PromoPlanItemView{
		Code:        item.Code,
		Name:        item.Name,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanItemViews(items []*PromoPlanItem) []*PromoPlanItemView {
	views := []*PromoPlanItemView{}
	for _, item := range items {
		views = append(views, ToPromoPlanItemView(item))
	}
	return views
}

func SumPromoPlanItemView(view *PromoPlanItemView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedWeight, nil
}

// PromoPlanItemReport totals of promo plan items by unit.
type PromoPlanItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanItemReport) Render() string {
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

func BuildPromoPlanItemReport(title string, items []*PromoPlanItem, clockValue clock.Clock) *PromoPlanItemReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &PromoPlanItemReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanItemBudgetFit counts how many amounts fit in a budget of 62827.0, in order.
func PromoPlanItemBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62827.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PromoPlanItemBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergePromoPlanItemLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PromoPlanItemWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
