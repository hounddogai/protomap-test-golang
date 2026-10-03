// Package slot holds the adaptive reconciliation slot records of ledgerops's reconciliation work, and the
// rules, stores, and calculations around them.
package slot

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

// AdaptiveReconciliationSlotStatus where a adaptive reconciliation slot is in its life cycle.
type AdaptiveReconciliationSlotStatus string

const (
	AdaptiveReconciliationSlotStatusIdle     AdaptiveReconciliationSlotStatus = "idle"
	AdaptiveReconciliationSlotStatusWarming  AdaptiveReconciliationSlotStatus = "warming"
	AdaptiveReconciliationSlotStatusReady    AdaptiveReconciliationSlotStatus = "ready"
	AdaptiveReconciliationSlotStatusDraining AdaptiveReconciliationSlotStatus = "draining"
	AdaptiveReconciliationSlotStatusStopped  AdaptiveReconciliationSlotStatus = "stopped"
)

// AdaptiveReconciliationSlot is a adaptive reconciliation slot as the reconciliation team keeps it.
type AdaptiveReconciliationSlot struct {
	Code        string
	Label       string
	Weight      float64
	Active      bool
	ExternalRef string
	UnitPrice   float64
	SKU         string
	Status      AdaptiveReconciliationSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveReconciliationSlot) IsTerminal() bool {
	switch a.Status {
	case AdaptiveReconciliationSlotStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveReconciliationSlot) CanMoveTo(next AdaptiveReconciliationSlotStatus) bool {
	switch a.Status {
	case AdaptiveReconciliationSlotStatusIdle:
		switch next {
		case AdaptiveReconciliationSlotStatusWarming, AdaptiveReconciliationSlotStatusDraining:
			return true
		}
		return false
	case AdaptiveReconciliationSlotStatusWarming:
		switch next {
		case AdaptiveReconciliationSlotStatusReady, AdaptiveReconciliationSlotStatusStopped:
			return true
		}
		return false
	case AdaptiveReconciliationSlotStatusReady:
		switch next {
		case AdaptiveReconciliationSlotStatusDraining:
			return true
		}
		return false
	case AdaptiveReconciliationSlotStatusDraining:
		return next == AdaptiveReconciliationSlotStatusStopped
	}
	return false
}

func (a *AdaptiveReconciliationSlot) MoveTo(next AdaptiveReconciliationSlotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive reconciliation slot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveReconciliationSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "adaptive reconciliation slot", a.Code)
}

func (a *AdaptiveReconciliationSlot) AdjustedLoad() float64 {
	return math.Round(a.UnitPrice*a.Weight*100) / 100
}

func (a *AdaptiveReconciliationSlot) Copy() *AdaptiveReconciliationSlot {
	return &AdaptiveReconciliationSlot{
		Code:        a.Code,
		Label:       a.Label,
		Weight:      a.Weight,
		Active:      a.Active,
		ExternalRef: a.ExternalRef,
		UnitPrice:   a.UnitPrice,
		SKU:         a.SKU,
		Status:      a.Status,
	}
}

func (a *AdaptiveReconciliationSlot) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveReconciliationSlot starts a adaptive reconciliation slot in status idle.
func NewAdaptiveReconciliationSlot(code string, label string) *AdaptiveReconciliationSlot {
	return &AdaptiveReconciliationSlot{
		Code:        code,
		Label:       label,
		Weight:      0.0,
		Active:      false,
		ExternalRef: "",
		UnitPrice:   0.0,
		SKU:         "",
		Status:      AdaptiveReconciliationSlotStatusIdle,
	}
}

// AdaptiveReconciliationSlotRule is a rule a adaptive reconciliation slot must pass. Check returns its
// problems, or none.
type AdaptiveReconciliationSlotRule interface {
	Check(item *AdaptiveReconciliationSlot) []string
}

type AdaptiveReconciliationSlotLabelLengthRule struct {
	MaxLength int
}

var _ AdaptiveReconciliationSlotRule = (*AdaptiveReconciliationSlotLabelLengthRule)(nil)

func (a *AdaptiveReconciliationSlotLabelLengthRule) Check(item *AdaptiveReconciliationSlot) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveReconciliationSlotActiveGuardRule struct {
	Limit float64
}

var _ AdaptiveReconciliationSlotRule = (*AdaptiveReconciliationSlotActiveGuardRule)(nil)

func (a *AdaptiveReconciliationSlotActiveGuardRule) Check(item *AdaptiveReconciliationSlot) []string {
	if item.Active && item.Weight > a.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while active", item.Weight, a.Limit)}
	}
	return []string{}
}

type AdaptiveReconciliationSlotRequiredCodeRule struct {
	Message string
}

var _ AdaptiveReconciliationSlotRule = (*AdaptiveReconciliationSlotRequiredCodeRule)(nil)

func (a *AdaptiveReconciliationSlotRequiredCodeRule) Check(item *AdaptiveReconciliationSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveReconciliationSlotWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveReconciliationSlotRule = (*AdaptiveReconciliationSlotWeightRangeRule)(nil)

func (a *AdaptiveReconciliationSlotWeightRangeRule) Check(item *AdaptiveReconciliationSlot) []string {
	value := item.Weight
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveReconciliationSlotValidator runs every rule of a adaptive reconciliation slot.
type AdaptiveReconciliationSlotValidator struct {
	Rules []AdaptiveReconciliationSlotRule
}

func (a *AdaptiveReconciliationSlotValidator) Validate(item *AdaptiveReconciliationSlot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveReconciliationSlotValidator) RequireValid(item *AdaptiveReconciliationSlot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveReconciliationSlotValidator) ValidateAll(items []*AdaptiveReconciliationSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveReconciliationSlotValidator() *AdaptiveReconciliationSlotValidator {
	return &AdaptiveReconciliationSlotValidator{
		Rules: []AdaptiveReconciliationSlotRule{
			&AdaptiveReconciliationSlotLabelLengthRule{MaxLength: 80},
			&AdaptiveReconciliationSlotActiveGuardRule{Limit: 3.5},
			&AdaptiveReconciliationSlotRequiredCodeRule{Message: "adaptive reconciliation slot needs an entry"},
			&AdaptiveReconciliationSlotWeightRangeRule{Min: 4.4, Max: 3470.3},
		},
	}
}

// AdaptiveReconciliationSlotView how screens and exports show a adaptive reconciliation slot.
type AdaptiveReconciliationSlotView struct {
	Code        string
	Label       string
	Weight      string
	Active      string
	ExternalRef string
	UnitPrice   string
	SKU         string
	StatusLabel string
}

func ToAdaptiveReconciliationSlotView(item *AdaptiveReconciliationSlot) *AdaptiveReconciliationSlotView {
	return &AdaptiveReconciliationSlotView{
		Code:        text.Truncate(item.Code, 80),
		Label:       item.Label,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		ExternalRef: item.ExternalRef,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveReconciliationSlotViews(items []*AdaptiveReconciliationSlot) []*AdaptiveReconciliationSlotView {
	views := []*AdaptiveReconciliationSlotView{}
	for _, item := range items {
		views = append(views, ToAdaptiveReconciliationSlotView(item))
	}
	return views
}

func SumAdaptiveReconciliationSlotView(view *AdaptiveReconciliationSlotView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedWeight + parsedUnitPrice, nil
}

// AdaptiveReconciliationSlotReport totals of adaptive reconciliation slots by label.
type AdaptiveReconciliationSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveReconciliationSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveReconciliationSlotReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveReconciliationSlotReport(title string, items []*AdaptiveReconciliationSlot, clockValue clock.Clock) *AdaptiveReconciliationSlotReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveReconciliationSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveReconciliationSlot) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveReconciliationSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAdaptiveReconciliationSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAdaptiveReconciliationSlotCode puts a adaptive reconciliation slot code in its canonical ARS-
// form.
func NormalizeAdaptiveReconciliationSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ARS-") {
		return clean
	}
	return fmt.Sprintf("ARS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AdaptiveReconciliationSlotBudgetFit counts how many amounts fit in a budget of 45755.0, in order.
func AdaptiveReconciliationSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45755.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptiveReconciliationSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
