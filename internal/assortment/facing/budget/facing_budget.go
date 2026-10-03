// Package budget holds the facing budget records of assortment's facing work, and the rules, stores, and
// calculations around them.
package budget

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

// FacingBudgetStatus where a facing budget is in its life cycle.
type FacingBudgetStatus string

const (
	FacingBudgetStatusOpen     FacingBudgetStatus = "open"
	FacingBudgetStatusInReview FacingBudgetStatus = "in_review"
	FacingBudgetStatusResolved FacingBudgetStatus = "resolved"
	FacingBudgetStatusReopened FacingBudgetStatus = "reopened"
	FacingBudgetStatusArchived FacingBudgetStatus = "archived"
)

// FacingBudget is the record of a facing budget and its current status.
type FacingBudget struct {
	Code         string
	Name         string
	ReorderPoint int
	Amount       float64
	Summary      string
	CreatedAt    int
	SKU          string
	Status       FacingBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingBudget) IsTerminal() bool {
	switch f.Status {
	case FacingBudgetStatusArchived:
		return true
	}
	return false
}

func (f *FacingBudget) CanMoveTo(next FacingBudgetStatus) bool {
	switch f.Status {
	case FacingBudgetStatusOpen:
		switch next {
		case FacingBudgetStatusInReview:
			return true
		}
		return false
	case FacingBudgetStatusInReview:
		return next == FacingBudgetStatusArchived
	case FacingBudgetStatusResolved:
		return next == FacingBudgetStatusArchived
	case FacingBudgetStatusReopened:
		return next == FacingBudgetStatusArchived
	}
	return false
}

func (f *FacingBudget) MoveTo(next FacingBudgetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing budget %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FacingBudget) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FacingBudget) ProjectedLoad() float64 {
	return math.Round((float64(f.ReorderPoint)+f.Amount)*100) / 100
}

func (f *FacingBudget) Copy() *FacingBudget {
	return &FacingBudget{
		Code:         f.Code,
		Name:         f.Name,
		ReorderPoint: f.ReorderPoint,
		Amount:       f.Amount,
		Summary:      f.Summary,
		CreatedAt:    f.CreatedAt,
		SKU:          f.SKU,
		Status:       f.Status,
	}
}

func (f *FacingBudget) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingBudget starts a facing budget in status open.
func NewFacingBudget(code string, name string) *FacingBudget {
	return &FacingBudget{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Amount:       0.0,
		Summary:      "",
		CreatedAt:    0,
		SKU:          "",
		Status:       FacingBudgetStatusOpen,
	}
}

// FacingBudgetRule is a rule a facing budget must pass. Check returns its problems, or none.
type FacingBudgetRule interface {
	Check(item *FacingBudget) []string
}

type FacingBudgetReorderPointRangeRule struct {
	Min int
	Max int
}

var _ FacingBudgetRule = (*FacingBudgetReorderPointRangeRule)(nil)

func (f *FacingBudgetReorderPointRangeRule) Check(item *FacingBudget) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, f.Max))
	}
	return problems
}

type FacingBudgetCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ FacingBudgetRule = (*FacingBudgetCreatedAtRangeRule)(nil)

func (f *FacingBudgetCreatedAtRangeRule) Check(item *FacingBudget) []string {
	value := item.CreatedAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingBudgetAmountRangeRule struct {
	Min float64
	Max float64
}

var _ FacingBudgetRule = (*FacingBudgetAmountRangeRule)(nil)

func (f *FacingBudgetAmountRangeRule) Check(item *FacingBudget) []string {
	value := item.Amount
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FacingBudgetValidator runs every rule of a facing budget.
type FacingBudgetValidator struct {
	Rules []FacingBudgetRule
}

func (f *FacingBudgetValidator) Validate(item *FacingBudget) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingBudgetValidator) RequireValid(item *FacingBudget) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingBudgetValidator) ValidateAll(items []*FacingBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingBudgetValidator() *FacingBudgetValidator {
	return &FacingBudgetValidator{
		Rules: []FacingBudgetRule{
			&FacingBudgetReorderPointRangeRule{Min: 64, Max: 120},
			&FacingBudgetCreatedAtRangeRule{Min: 32, Max: 1000},
			&FacingBudgetAmountRangeRule{Min: 8.1, Max: 791.3},
		},
	}
}

// FacingBudgetView how screens and exports show a facing budget.
type FacingBudgetView struct {
	Code             string
	Name             string
	ReorderPointText string
	AmountText       string
	SummaryText      string
	CreatedAtText    string
	SKU              string
	StatusLabel      string
}

func ToFacingBudgetView(item *FacingBudget) *FacingBudgetView {
	return &FacingBudgetView{
		Code:             item.Code,
		Name:             item.Name,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		AmountText:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		SummaryText:      item.Summary,
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		SKU:              item.SKU,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFacingBudgetViews(items []*FacingBudget) []*FacingBudgetView {
	views := []*FacingBudgetView{}
	for _, item := range items {
		views = append(views, ToFacingBudgetView(item))
	}
	return views
}

func SumFacingBudgetView(view *FacingBudgetView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedReorderPoint) + parsedAmount + float64(parsedCreatedAt), nil
}

// FacingBudgetReport totals of facing budgets by name.
type FacingBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingBudgetReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingBudgetReport(title string, items []*FacingBudget, clockValue clock.Clock) *FacingBudgetReport {
	groups := collections.GroupBy(items, func(entry *FacingBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingBudget) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func FacingBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeFacingBudgetCode puts a facing budget code in its canonical FB- form.
func NormalizeFacingBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FB-") {
		return clean
	}
	return fmt.Sprintf("FB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyFacingBudget names the band a facing budget score falls in.
func ClassifyFacingBudget(score float64) string {
	if score < 31.5 {
		return "critical"
	}
	if score < 44.6 {
		return "minimal"
	}
	if score < 62.2 {
		return "elevated"
	}
	return "medium"
}
