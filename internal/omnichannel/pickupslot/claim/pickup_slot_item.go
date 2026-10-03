package claim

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

// PickupSlotItemStatus where a pickup slot item is in its life cycle.
type PickupSlotItemStatus string

const (
	PickupSlotItemStatusOpen     PickupSlotItemStatus = "open"
	PickupSlotItemStatusInReview PickupSlotItemStatus = "in_review"
	PickupSlotItemStatusResolved PickupSlotItemStatus = "resolved"
	PickupSlotItemStatusReopened PickupSlotItemStatus = "reopened"
	PickupSlotItemStatusArchived PickupSlotItemStatus = "archived"
)

// PickupSlotItem is one pickup slot item, with what the planners need to act on it.
type PickupSlotItem struct {
	Code         string
	Label        string
	Attributes   map[string]string
	Channel      string
	Version      int
	ReorderPoint int
	ExpiresAt    int
	PromoCode    string
	Pinned       bool
	UnitPrice    float64
	Cost         float64
	Status       PickupSlotItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotItem) IsTerminal() bool {
	switch p.Status {
	case PickupSlotItemStatusArchived:
		return true
	}
	return false
}

func (p *PickupSlotItem) CanMoveTo(next PickupSlotItemStatus) bool {
	switch p.Status {
	case PickupSlotItemStatusOpen:
		switch next {
		case PickupSlotItemStatusResolved:
			return true
		}
		return false
	case PickupSlotItemStatusInReview:
		switch next {
		case PickupSlotItemStatusReopened, PickupSlotItemStatusArchived:
			return true
		}
		return false
	case PickupSlotItemStatusResolved:
		switch next {
		case PickupSlotItemStatusReopened, PickupSlotItemStatusArchived:
			return true
		}
		return false
	case PickupSlotItemStatusReopened:
		switch next {
		case PickupSlotItemStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotItem) MoveTo(next PickupSlotItemStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot item %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	p.Version += 1
	return nil
}

func (p *PickupSlotItem) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "pickup slot item", p.Code)
}

func (p *PickupSlotItem) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PickupSlotItem) NetLoad() float64 {
	return math.Round((float64(p.ReorderPoint)+float64(p.Version))*100) / 100
}

func (p *PickupSlotItem) Copy() *PickupSlotItem {
	return &PickupSlotItem{
		Code:         p.Code,
		Label:        p.Label,
		Attributes:   p.Attributes,
		Channel:      p.Channel,
		Version:      p.Version,
		ReorderPoint: p.ReorderPoint,
		ExpiresAt:    p.ExpiresAt,
		PromoCode:    p.PromoCode,
		Pinned:       p.Pinned,
		UnitPrice:    p.UnitPrice,
		Cost:         p.Cost,
		Status:       p.Status,
	}
}

func (p *PickupSlotItem) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPickupSlotItem starts a pickup slot item in status open.
func NewPickupSlotItem(code string, label string) *PickupSlotItem {
	return &PickupSlotItem{
		Code:         code,
		Label:        label,
		Attributes:   map[string]string{},
		Channel:      "",
		Version:      0,
		ReorderPoint: 0,
		ExpiresAt:    0,
		PromoCode:    "",
		Pinned:       false,
		UnitPrice:    0.0,
		Cost:         0.0,
		Status:       PickupSlotItemStatusOpen,
	}
}

// PickupSlotItemRule is a rule a pickup slot item must pass. Check returns its problems, or none.
type PickupSlotItemRule interface {
	Check(item *PickupSlotItem) []string
}

type PickupSlotItemRequiredPromoCodeRule struct {
	Message string
}

var _ PickupSlotItemRule = (*PickupSlotItemRequiredPromoCodeRule)(nil)

func (p *PickupSlotItemRequiredPromoCodeRule) Check(item *PickupSlotItem) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotItemPinnedGuardRule struct {
	Limit int
}

var _ PickupSlotItemRule = (*PickupSlotItemPinnedGuardRule)(nil)

func (p *PickupSlotItemPinnedGuardRule) Check(item *PickupSlotItem) []string {
	if item.Pinned && item.Version > p.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while pinned", item.Version, p.Limit)}
	}
	return []string{}
}

type PickupSlotItemUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotItemRule = (*PickupSlotItemUnitPriceRangeRule)(nil)

func (p *PickupSlotItemUnitPriceRangeRule) Check(item *PickupSlotItem) []string {
	value := item.UnitPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotItemValidator runs every rule of a pickup slot item.
type PickupSlotItemValidator struct {
	Rules []PickupSlotItemRule
}

func (p *PickupSlotItemValidator) Validate(item *PickupSlotItem) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotItemValidator) RequireValid(item *PickupSlotItem) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotItemValidator) ValidateAll(items []*PickupSlotItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotItemValidator() *PickupSlotItemValidator {
	return &PickupSlotItemValidator{
		Rules: []PickupSlotItemRule{
			&PickupSlotItemRequiredPromoCodeRule{Message: "pickup slot item needs this field"},
			&PickupSlotItemPinnedGuardRule{Limit: 16},
			&PickupSlotItemUnitPriceRangeRule{Min: 4.0, Max: 298.4},
		},
	}
}

// PickupSlotItemStep is one step of the pickup slot item calculation.
type PickupSlotItemStep interface {
	Describe() string
	Adjust(item *PickupSlotItem, value float64) float64
}

type RoundingPickupSlotItemAdjuster struct {
	Step float64
}

var _ PickupSlotItemStep = (*RoundingPickupSlotItemAdjuster)(nil)

func (r *RoundingPickupSlotItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotItemAdjuster) Adjust(item *PickupSlotItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPickupSlotItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotItemStep = (*FlaggedPickupSlotItemAdjuster)(nil)

func (f *FlaggedPickupSlotItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotItemAdjuster) Adjust(item *PickupSlotItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPickupSlotItemAdjuster struct {
	Percent float64
}

var _ PickupSlotItemStep = (*PercentPickupSlotItemAdjuster)(nil)

func (p *PercentPickupSlotItemAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotItemAdjuster) Adjust(item *PickupSlotItem, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PickupSlotItemEngine runs the pickup slot item steps in order and keeps a trace of each.
type PickupSlotItemEngine struct {
	Steps   []PickupSlotItemStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotItemEngine) Run(item *PickupSlotItem) float64 {
	current := item.NetLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotItemEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotItemEngine) EvaluateAll(items []*PickupSlotItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPickupSlotItemEngine(flagsValue *flags.Registry) *PickupSlotItemEngine {
	return &PickupSlotItemEngine{
		Steps: []PickupSlotItemStep{
			&RoundingPickupSlotItemAdjuster{Step: 0.05},
			&FlaggedPickupSlotItemAdjuster{Flags: flagsValue, Flag: "pickup-slot-item-lenient", Percent: -3.8},
			&PercentPickupSlotItemAdjuster{Percent: 3.5},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 47322.9,
	}
}

// PickupSlotItemReport totals of pickup slot items by channel.
type PickupSlotItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotItemReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"channel", "count", "total", "share"})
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

func BuildPickupSlotItemReport(title string, items []*PickupSlotItem, clockValue clock.Clock) *PickupSlotItemReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotItem) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotItem) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotItemReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePickupSlotItemCode puts a pickup slot item code in its canonical PSI- form.
func NormalizePickupSlotItemCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSI-") {
		return clean
	}
	return fmt.Sprintf("PSI-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PickupSlotItemWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PickupSlotItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
