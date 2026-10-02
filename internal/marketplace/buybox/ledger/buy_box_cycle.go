package ledger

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

// BuyBoxCycleStatus where a buy box cycle is in its life cycle.
type BuyBoxCycleStatus string

const (
	BuyBoxCycleStatusIdle     BuyBoxCycleStatus = "idle"
	BuyBoxCycleStatusWarming  BuyBoxCycleStatus = "warming"
	BuyBoxCycleStatusReady    BuyBoxCycleStatus = "ready"
	BuyBoxCycleStatusDraining BuyBoxCycleStatus = "draining"
	BuyBoxCycleStatusStopped  BuyBoxCycleStatus = "stopped"
)

// BuyBoxCycle is a buy box cycle. Its code is unique within a tenant.
type BuyBoxCycle struct {
	Code         string
	Label        string
	Priority     int
	PromoCode    string
	Timezone     string
	Category     string
	CreatedAt    int
	ReorderPoint int
	ListPrice    float64
	Status       BuyBoxCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxCycle) IsTerminal() bool {
	switch b.Status {
	case BuyBoxCycleStatusStopped:
		return true
	}
	return false
}

func (b *BuyBoxCycle) CanMoveTo(next BuyBoxCycleStatus) bool {
	switch b.Status {
	case BuyBoxCycleStatusIdle:
		return next == BuyBoxCycleStatusWarming
	case BuyBoxCycleStatusWarming:
		return next == BuyBoxCycleStatusReady || next == BuyBoxCycleStatusStopped
	case BuyBoxCycleStatusReady:
		return next == BuyBoxCycleStatusDraining || next == BuyBoxCycleStatusStopped
	case BuyBoxCycleStatusDraining:
		switch next {
		case BuyBoxCycleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxCycle) MoveTo(next BuyBoxCycleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box cycle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxCycle) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BuyBoxCycle) EffectiveLoad() float64 {
	return math.Round((b.ListPrice-float64(b.CreatedAt))*100) / 100
}

func (b *BuyBoxCycle) Copy() *BuyBoxCycle {
	return &BuyBoxCycle{
		Code:         b.Code,
		Label:        b.Label,
		Priority:     b.Priority,
		PromoCode:    b.PromoCode,
		Timezone:     b.Timezone,
		Category:     b.Category,
		CreatedAt:    b.CreatedAt,
		ReorderPoint: b.ReorderPoint,
		ListPrice:    b.ListPrice,
		Status:       b.Status,
	}
}

func (b *BuyBoxCycle) GroupKey() string {
	return text.Normalize(b.Category)
}

// NewBuyBoxCycle starts a buy box cycle in status idle.
func NewBuyBoxCycle(code string, label string) *BuyBoxCycle {
	return &BuyBoxCycle{
		Code:         code,
		Label:        label,
		Priority:     0,
		PromoCode:    "",
		Timezone:     "",
		Category:     "",
		CreatedAt:    0,
		ReorderPoint: 0,
		ListPrice:    0.0,
		Status:       BuyBoxCycleStatusIdle,
	}
}

// BuyBoxCycleRule is a rule a buy box cycle must pass. Check returns its problems, or none.
type BuyBoxCycleRule interface {
	Check(item *BuyBoxCycle) []string
}

type BuyBoxCyclePromoCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxCycleRule = (*BuyBoxCyclePromoCodeLengthRule)(nil)

func (b *BuyBoxCyclePromoCodeLengthRule) Check(item *BuyBoxCycle) []string {
	size := len(item.PromoCode)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxCycleCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxCycleRule = (*BuyBoxCycleCodeLengthRule)(nil)

func (b *BuyBoxCycleCodeLengthRule) Check(item *BuyBoxCycle) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxCycleCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxCycleRule = (*BuyBoxCycleCreatedAtRangeRule)(nil)

func (b *BuyBoxCycleCreatedAtRangeRule) Check(item *BuyBoxCycle) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxCyclePriorityRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxCycleRule = (*BuyBoxCyclePriorityRangeRule)(nil)

func (b *BuyBoxCyclePriorityRangeRule) Check(item *BuyBoxCycle) []string {
	value := item.Priority
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BuyBoxCycleCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxCycleRule = (*BuyBoxCycleCodePrefixRule)(nil)

func (b *BuyBoxCycleCodePrefixRule) Check(item *BuyBoxCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BuyBoxCycleValidator runs every rule of a buy box cycle.
type BuyBoxCycleValidator struct {
	Rules []BuyBoxCycleRule
}

func (b *BuyBoxCycleValidator) Validate(item *BuyBoxCycle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BuyBoxCycleValidator) RequireValid(item *BuyBoxCycle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxCycleValidator) ValidateAll(items []*BuyBoxCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxCycleValidator() *BuyBoxCycleValidator {
	return &BuyBoxCycleValidator{
		Rules: []BuyBoxCycleRule{
			&BuyBoxCyclePromoCodeLengthRule{MaxLength: 3600},
			&BuyBoxCycleCodeLengthRule{MaxLength: 80},
			&BuyBoxCycleCreatedAtRangeRule{Min: 64, Max: 1000},
			&BuyBoxCyclePriorityRangeRule{Min: 32, Max: 64},
			&BuyBoxCycleCodePrefixRule{Prefix: "REF"},
		},
	}
}

// BuyBoxCycleView how screens and exports show a buy box cycle.
type BuyBoxCycleView struct {
	Code         string
	LabelText    string
	PriorityText string
	PromoCode    string
	Timezone     string
	CategoryText string
	CreatedAt    string
	ReorderPoint string
	ListPrice    string
	StatusLabel  string
}

func ToBuyBoxCycleView(item *BuyBoxCycle) *BuyBoxCycleView {
	return &BuyBoxCycleView{
		Code:         item.Code,
		LabelText:    item.Label,
		PriorityText: strconv.Itoa(item.Priority),
		PromoCode:    item.PromoCode,
		Timezone:     item.Timezone,
		CategoryText: item.Category,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxCycleViews(items []*BuyBoxCycle) []*BuyBoxCycleView {
	views := []*BuyBoxCycleView{}
	for _, item := range items {
		views = append(views, ToBuyBoxCycleView(item))
	}
	return views
}

func SumBuyBoxCycleView(view *BuyBoxCycleView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedPriority) + float64(parsedCreatedAt) + float64(parsedReorderPoint), nil
}

// BuyBoxCycleReport totals of buy box cycles by category.
type BuyBoxCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxCycleReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxCycleReport(title string, items []*BuyBoxCycle, clockValue clock.Clock) *BuyBoxCycleReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxCycle) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxCycleBudgetFit counts how many amounts fit in a budget of 6332.0, in order.
func BuyBoxCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 6332.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBuyBoxCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyBuyBoxCycle names the band a buy box cycle score falls in.
func ClassifyBuyBoxCycle(score float64) string {
	if score < 30.1 {
		return "critical"
	}
	if score < 70.6 {
		return "medium"
	}
	return "watch"
}

// NormalizeBuyBoxCycleCode puts a buy box cycle code in its canonical BBC- form.
func NormalizeBuyBoxCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBC-") {
		return clean
	}
	return fmt.Sprintf("BBC-%v", strings.ReplaceAll(clean, " ", "-"))
}
