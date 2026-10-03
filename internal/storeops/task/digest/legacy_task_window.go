package digest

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

// LegacyTaskWindowStatus where a legacy task window is in its life cycle.
type LegacyTaskWindowStatus string

const (
	LegacyTaskWindowStatusIdle     LegacyTaskWindowStatus = "idle"
	LegacyTaskWindowStatusWarming  LegacyTaskWindowStatus = "warming"
	LegacyTaskWindowStatusReady    LegacyTaskWindowStatus = "ready"
	LegacyTaskWindowStatusDraining LegacyTaskWindowStatus = "draining"
	LegacyTaskWindowStatusStopped  LegacyTaskWindowStatus = "stopped"
)

// LegacyTaskWindow is a legacy task window. Its code is unique within a tenant.
type LegacyTaskWindow struct {
	Code         string
	Name         string
	Brand        string
	Capacity     int
	ContactEmail string
	SKU          string
	ListPrice    float64
	Budget       float64
	Quantity     int
	Weight       float64
	Status       LegacyTaskWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyTaskWindow) IsTerminal() bool {
	switch l.Status {
	case LegacyTaskWindowStatusStopped:
		return true
	}
	return false
}

func (l *LegacyTaskWindow) CanMoveTo(next LegacyTaskWindowStatus) bool {
	switch l.Status {
	case LegacyTaskWindowStatusIdle:
		return next == LegacyTaskWindowStatusReady || next == LegacyTaskWindowStatusStopped
	case LegacyTaskWindowStatusWarming:
		return next == LegacyTaskWindowStatusReady || next == LegacyTaskWindowStatusStopped
	case LegacyTaskWindowStatusReady:
		switch next {
		case LegacyTaskWindowStatusDraining:
			return true
		}
		return false
	case LegacyTaskWindowStatusDraining:
		return next == LegacyTaskWindowStatusStopped
	}
	return false
}

func (l *LegacyTaskWindow) MoveTo(next LegacyTaskWindowStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy task window %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyTaskWindow) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LegacyTaskWindow) ProjectedVolume() float64 {
	return math.Round(l.Budget*l.Weight*100) / 100
}

func (l *LegacyTaskWindow) Copy() *LegacyTaskWindow {
	return &LegacyTaskWindow{
		Code:         l.Code,
		Name:         l.Name,
		Brand:        l.Brand,
		Capacity:     l.Capacity,
		ContactEmail: l.ContactEmail,
		SKU:          l.SKU,
		ListPrice:    l.ListPrice,
		Budget:       l.Budget,
		Quantity:     l.Quantity,
		Weight:       l.Weight,
		Status:       l.Status,
	}
}

func (l *LegacyTaskWindow) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyTaskWindow starts a legacy task window in status idle.
func NewLegacyTaskWindow(code string, name string) *LegacyTaskWindow {
	return &LegacyTaskWindow{
		Code:         code,
		Name:         name,
		Brand:        "",
		Capacity:     0,
		ContactEmail: "",
		SKU:          "",
		ListPrice:    0.0,
		Budget:       0.0,
		Quantity:     0,
		Weight:       0.0,
		Status:       LegacyTaskWindowStatusIdle,
	}
}

// LegacyTaskWindowRule is a rule a legacy task window must pass. Check returns its problems, or none.
type LegacyTaskWindowRule interface {
	Check(item *LegacyTaskWindow) []string
}

type LegacyTaskWindowBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowBudgetRangeRule)(nil)

func (l *LegacyTaskWindowBudgetRangeRule) Check(item *LegacyTaskWindow) []string {
	value := item.Budget
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyTaskWindowQuantityRangeRule struct {
	Min int
	Max int
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowQuantityRangeRule)(nil)

func (l *LegacyTaskWindowQuantityRangeRule) Check(item *LegacyTaskWindow) []string {
	value := item.Quantity
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyTaskWindowBrandLengthRule struct {
	MaxLength int
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowBrandLengthRule)(nil)

func (l *LegacyTaskWindowBrandLengthRule) Check(item *LegacyTaskWindow) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyTaskWindowNameLengthRule struct {
	MaxLength int
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowNameLengthRule)(nil)

func (l *LegacyTaskWindowNameLengthRule) Check(item *LegacyTaskWindow) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyTaskWindowListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowListPriceRangeRule)(nil)

func (l *LegacyTaskWindowListPriceRangeRule) Check(item *LegacyTaskWindow) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyTaskWindowCodeLengthRule struct {
	MaxLength int
}

var _ LegacyTaskWindowRule = (*LegacyTaskWindowCodeLengthRule)(nil)

func (l *LegacyTaskWindowCodeLengthRule) Check(item *LegacyTaskWindow) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyTaskWindowValidator runs every rule of a legacy task window.
type LegacyTaskWindowValidator struct {
	Rules []LegacyTaskWindowRule
}

func (l *LegacyTaskWindowValidator) Validate(item *LegacyTaskWindow) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyTaskWindowValidator) RequireValid(item *LegacyTaskWindow) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyTaskWindowValidator) ValidateAll(items []*LegacyTaskWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyTaskWindowValidator() *LegacyTaskWindowValidator {
	return &LegacyTaskWindowValidator{
		Rules: []LegacyTaskWindowRule{
			&LegacyTaskWindowBudgetRangeRule{Min: 9.1, Max: 540.2},
			&LegacyTaskWindowQuantityRangeRule{Min: 255, Max: 3600},
			&LegacyTaskWindowBrandLengthRule{MaxLength: 3600},
			&LegacyTaskWindowNameLengthRule{MaxLength: 64},
			&LegacyTaskWindowListPriceRangeRule{Min: 9.4, Max: 3815.8},
			&LegacyTaskWindowCodeLengthRule{MaxLength: 255},
		},
	}
}

// LegacyTaskWindowView how screens and exports show a legacy task window.
type LegacyTaskWindowView struct {
	CodeText     string
	Name         string
	Brand        string
	Capacity     string
	ContactEmail string
	SKU          string
	ListPrice    string
	BudgetText   string
	QuantityText string
	Weight       string
	StatusLabel  string
}

func ToLegacyTaskWindowView(item *LegacyTaskWindow) *LegacyTaskWindowView {
	return &LegacyTaskWindowView{
		CodeText:     item.Code,
		Name:         item.Name,
		Brand:        item.Brand,
		Capacity:     strconv.Itoa(item.Capacity),
		ContactEmail: item.ContactEmail,
		SKU:          text.Truncate(item.SKU, 80),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyTaskWindowViews(items []*LegacyTaskWindow) []*LegacyTaskWindowView {
	views := []*LegacyTaskWindowView{}
	for _, item := range items {
		views = append(views, ToLegacyTaskWindowView(item))
	}
	return views
}

func SumLegacyTaskWindowView(view *LegacyTaskWindowView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCapacity) + parsedListPrice + parsedBudget, nil
}

// LegacyTaskWindowReport totals of legacy task windows by name.
type LegacyTaskWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyTaskWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyTaskWindowReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyTaskWindowReport(title string, items []*LegacyTaskWindow, clockValue clock.Clock) *LegacyTaskWindowReport {
	groups := collections.GroupBy(items, func(entry *LegacyTaskWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyTaskWindow) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyTaskWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeLegacyTaskWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LegacyTaskWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
