// Package ladderallocation holds the primary price ladder allocation records of pricingops's price ladder
// work, and the rules, stores, and calculations around them.
package ladderallocation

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

// PrimaryPriceLadderAllocationStatus where a primary price ladder allocation is in its life cycle.
type PrimaryPriceLadderAllocationStatus string

const (
	PrimaryPriceLadderAllocationStatusDraft     PrimaryPriceLadderAllocationStatus = "draft"
	PrimaryPriceLadderAllocationStatusPending   PrimaryPriceLadderAllocationStatus = "pending"
	PrimaryPriceLadderAllocationStatusActive    PrimaryPriceLadderAllocationStatus = "active"
	PrimaryPriceLadderAllocationStatusSuspended PrimaryPriceLadderAllocationStatus = "suspended"
	PrimaryPriceLadderAllocationStatusClosed    PrimaryPriceLadderAllocationStatus = "closed"
)

// PrimaryPriceLadderAllocation is one primary price ladder allocation, with what the planners need to act on
// it.
type PrimaryPriceLadderAllocation struct {
	Code         string
	Title        string
	Revision     int
	Name         string
	Notes        string
	Phone        string
	DiscountRate float64
	Quantity     int
	SKU          string
	Discount     float64
	Version      int
	Status       PrimaryPriceLadderAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPriceLadderAllocation) IsTerminal() bool {
	switch p.Status {
	case PrimaryPriceLadderAllocationStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryPriceLadderAllocation) CanMoveTo(next PrimaryPriceLadderAllocationStatus) bool {
	switch p.Status {
	case PrimaryPriceLadderAllocationStatusDraft:
		return next == PrimaryPriceLadderAllocationStatusPending || next == PrimaryPriceLadderAllocationStatusActive
	case PrimaryPriceLadderAllocationStatusPending:
		switch next {
		case PrimaryPriceLadderAllocationStatusActive, PrimaryPriceLadderAllocationStatusSuspended:
			return true
		}
		return false
	case PrimaryPriceLadderAllocationStatusActive:
		return next == PrimaryPriceLadderAllocationStatusClosed
	case PrimaryPriceLadderAllocationStatusSuspended:
		switch next {
		case PrimaryPriceLadderAllocationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryPriceLadderAllocation) MoveTo(next PrimaryPriceLadderAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary price ladder allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PrimaryPriceLadderAllocation) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PrimaryPriceLadderAllocation) AdjustedLoad() float64 {
	return math.Round((p.Discount-float64(p.Version))*100) / 100
}

func (p *PrimaryPriceLadderAllocation) Copy() *PrimaryPriceLadderAllocation {
	return &PrimaryPriceLadderAllocation{
		Code:         p.Code,
		Title:        p.Title,
		Revision:     p.Revision,
		Name:         p.Name,
		Notes:        p.Notes,
		Phone:        p.Phone,
		DiscountRate: p.DiscountRate,
		Quantity:     p.Quantity,
		SKU:          p.SKU,
		Discount:     p.Discount,
		Version:      p.Version,
		Status:       p.Status,
	}
}

func (p *PrimaryPriceLadderAllocation) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryPriceLadderAllocation starts a primary price ladder allocation in status draft.
func NewPrimaryPriceLadderAllocation(code string, title string) *PrimaryPriceLadderAllocation {
	return &PrimaryPriceLadderAllocation{
		Code:         code,
		Title:        title,
		Revision:     0,
		Name:         "",
		Notes:        "",
		Phone:        "",
		DiscountRate: 0.0,
		Quantity:     0,
		SKU:          "",
		Discount:     0.0,
		Version:      0,
		Status:       PrimaryPriceLadderAllocationStatusDraft,
	}
}

// PrimaryPriceLadderAllocationRule is a rule a primary price ladder allocation must pass. Check returns its
// problems, or none.
type PrimaryPriceLadderAllocationRule interface {
	Check(item *PrimaryPriceLadderAllocation) []string
}

type PrimaryPriceLadderAllocationRequiredTitleRule struct {
	Message string
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationRequiredTitleRule)(nil)

func (p *PrimaryPriceLadderAllocationRequiredTitleRule) Check(item *PrimaryPriceLadderAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPriceLadderAllocationRevisionRangeRule struct {
	Min int
	Max int
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationRevisionRangeRule)(nil)

func (p *PrimaryPriceLadderAllocationRevisionRangeRule) Check(item *PrimaryPriceLadderAllocation) []string {
	value := item.Revision
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryPriceLadderAllocationDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationDiscountRangeRule)(nil)

func (p *PrimaryPriceLadderAllocationDiscountRangeRule) Check(item *PrimaryPriceLadderAllocation) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryPriceLadderAllocationQuantityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationQuantityRangeRule)(nil)

func (p *PrimaryPriceLadderAllocationQuantityRangeRule) Check(item *PrimaryPriceLadderAllocation) []string {
	value := item.Quantity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryPriceLadderAllocationNameLengthRule struct {
	MaxLength int
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationNameLengthRule)(nil)

func (p *PrimaryPriceLadderAllocationNameLengthRule) Check(item *PrimaryPriceLadderAllocation) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPriceLadderAllocationCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPriceLadderAllocationRule = (*PrimaryPriceLadderAllocationCodePrefixRule)(nil)

func (p *PrimaryPriceLadderAllocationCodePrefixRule) Check(item *PrimaryPriceLadderAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PrimaryPriceLadderAllocationValidator runs every rule of a primary price ladder allocation.
type PrimaryPriceLadderAllocationValidator struct {
	Rules []PrimaryPriceLadderAllocationRule
}

func (p *PrimaryPriceLadderAllocationValidator) Validate(item *PrimaryPriceLadderAllocation) []string {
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

func (p *PrimaryPriceLadderAllocationValidator) RequireValid(item *PrimaryPriceLadderAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPriceLadderAllocationValidator) ValidateAll(items []*PrimaryPriceLadderAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPriceLadderAllocationValidator() *PrimaryPriceLadderAllocationValidator {
	return &PrimaryPriceLadderAllocationValidator{
		Rules: []PrimaryPriceLadderAllocationRule{
			&PrimaryPriceLadderAllocationRequiredTitleRule{
				Message: "primary price ladder allocation needs this field",
			},
			&PrimaryPriceLadderAllocationRevisionRangeRule{Min: 16, Max: 64},
			&PrimaryPriceLadderAllocationDiscountRangeRule{Min: 6.3, Max: 1900.3},
			&PrimaryPriceLadderAllocationQuantityRangeRule{Min: 16, Max: 32},
			&PrimaryPriceLadderAllocationNameLengthRule{MaxLength: 86400},
			&PrimaryPriceLadderAllocationCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// PrimaryPriceLadderAllocationModifier is one step of the primary price ladder allocation calculation.
type PrimaryPriceLadderAllocationModifier interface {
	Describe() string
	Adjust(item *PrimaryPriceLadderAllocation, value float64) float64
}

type CapPrimaryPriceLadderAllocationAdjuster struct {
	Cap float64
}

var _ PrimaryPriceLadderAllocationModifier = (*CapPrimaryPriceLadderAllocationAdjuster)(nil)

func (c *CapPrimaryPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryPriceLadderAllocationAdjuster) Adjust(item *PrimaryPriceLadderAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type TitlePrimaryPriceLadderAllocationAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryPriceLadderAllocationModifier = (*TitlePrimaryPriceLadderAllocationAdjuster)(nil)

func (tpplaa *TitlePrimaryPriceLadderAllocationAdjuster) Describe() string {
	return "by title"
}

func (tpplaa *TitlePrimaryPriceLadderAllocationAdjuster) Adjust(item *PrimaryPriceLadderAllocation, value float64) float64 {
	factor, ok := tpplaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PrimaryPriceLadderAllocationQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryPriceLadderAllocationModifier = (*PrimaryPriceLadderAllocationQuantityOffsetAdjuster)(nil)

func (p *PrimaryPriceLadderAllocationQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PrimaryPriceLadderAllocationQuantityOffsetAdjuster) Adjust(item *PrimaryPriceLadderAllocation, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type PercentPrimaryPriceLadderAllocationAdjuster struct {
	Percent float64
}

var _ PrimaryPriceLadderAllocationModifier = (*PercentPrimaryPriceLadderAllocationAdjuster)(nil)

func (p *PercentPrimaryPriceLadderAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPriceLadderAllocationAdjuster) Adjust(item *PrimaryPriceLadderAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PrimaryPriceLadderAllocationEngine runs the primary price ladder allocation steps in order and keeps a
// trace of each.
type PrimaryPriceLadderAllocationEngine struct {
	Steps   []PrimaryPriceLadderAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPriceLadderAllocationEngine) Compute(item *PrimaryPriceLadderAllocation) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryPriceLadderAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPriceLadderAllocationEngine) EvaluateAll(items []*PrimaryPriceLadderAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryPriceLadderAllocationEngine() *PrimaryPriceLadderAllocationEngine {
	return &PrimaryPriceLadderAllocationEngine{
		Steps: []PrimaryPriceLadderAllocationModifier{
			&CapPrimaryPriceLadderAllocationAdjuster{Cap: 6487.0},
			&TitlePrimaryPriceLadderAllocationAdjuster{Factors: map[string]float64{"retail": 1.11}},
			&PrimaryPriceLadderAllocationQuantityOffsetAdjuster{Weight: 0.77},
			&PercentPrimaryPriceLadderAllocationAdjuster{Percent: -7.5},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 56989.0,
	}
}

// PrimaryPriceLadderAllocationView how screens and exports show a primary price ladder allocation.
type PrimaryPriceLadderAllocationView struct {
	Code             string
	Title            string
	Revision         string
	Name             string
	NotesText        string
	PhoneText        string
	DiscountRateText string
	QuantityText     string
	SKU              string
	Discount         string
	Version          string
	StatusLabel      string
}

func ToPrimaryPriceLadderAllocationView(item *PrimaryPriceLadderAllocation) *PrimaryPriceLadderAllocationView {
	return &PrimaryPriceLadderAllocationView{
		Code:             text.Truncate(item.Code, 64),
		Title:            item.Title,
		Revision:         strconv.Itoa(item.Revision),
		Name:             text.Truncate(item.Name, 120),
		NotesText:        item.Notes,
		PhoneText:        item.Phone,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		QuantityText:     strconv.Itoa(item.Quantity),
		SKU:              text.Truncate(item.SKU, 120),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Version:          strconv.Itoa(item.Version),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryPriceLadderAllocationViews(items []*PrimaryPriceLadderAllocation) []*PrimaryPriceLadderAllocationView {
	views := []*PrimaryPriceLadderAllocationView{}
	for _, item := range items {
		views = append(views, ToPrimaryPriceLadderAllocationView(item))
	}
	return views
}

func SumPrimaryPriceLadderAllocationView(view *PrimaryPriceLadderAllocationView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedRevision) + parsedDiscountRate + float64(parsedQuantity), nil
}

// PrimaryPriceLadderAllocationReport totals of primary price ladder allocations by title.
type PrimaryPriceLadderAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryPriceLadderAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryPriceLadderAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPrimaryPriceLadderAllocationReport(title string, items []*PrimaryPriceLadderAllocation, clockValue clock.Clock) *PrimaryPriceLadderAllocationReport {
	groups := collections.GroupBy(items, func(entry *PrimaryPriceLadderAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryPriceLadderAllocation) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryPriceLadderAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PrimaryPriceLadderAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func PrimaryPriceLadderAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PrimaryPriceLadderAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ClassifyPrimaryPriceLadderAllocation names the band a primary price ladder allocation score falls in.
func ClassifyPrimaryPriceLadderAllocation(score float64) string {
	if score < 7.5 {
		return "minimal"
	}
	if score < 54.5 {
		return "critical"
	}
	if score < 76.0 {
		return "watch"
	}
	return "ok"
}
