package adjustment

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

// PlanogramCycleStatus where a planogram cycle is in its life cycle.
type PlanogramCycleStatus string

const (
	PlanogramCycleStatusDraft     PlanogramCycleStatus = "draft"
	PlanogramCycleStatusPending   PlanogramCycleStatus = "pending"
	PlanogramCycleStatusActive    PlanogramCycleStatus = "active"
	PlanogramCycleStatusSuspended PlanogramCycleStatus = "suspended"
	PlanogramCycleStatusClosed    PlanogramCycleStatus = "closed"
)

// PlanogramCycle is a planogram cycle as the planogram team keeps it.
type PlanogramCycle struct {
	Code     string
	Label    string
	Quantity int
	Currency string
	StoreID  string
	Status   PlanogramCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramCycle) IsTerminal() bool {
	switch p.Status {
	case PlanogramCycleStatusClosed:
		return true
	}
	return false
}

func (p *PlanogramCycle) CanMoveTo(next PlanogramCycleStatus) bool {
	switch p.Status {
	case PlanogramCycleStatusDraft:
		switch next {
		case PlanogramCycleStatusSuspended, PlanogramCycleStatusClosed:
			return true
		}
		return false
	case PlanogramCycleStatusPending:
		switch next {
		case PlanogramCycleStatusActive, PlanogramCycleStatusClosed:
			return true
		}
		return false
	case PlanogramCycleStatusActive:
		switch next {
		case PlanogramCycleStatusSuspended, PlanogramCycleStatusClosed:
			return true
		}
		return false
	case PlanogramCycleStatusSuspended:
		return next == PlanogramCycleStatusClosed
	}
	return false
}

func (p *PlanogramCycle) MoveTo(next PlanogramCycleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram cycle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PlanogramCycle) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PlanogramCycle) Copy() *PlanogramCycle {
	return &PlanogramCycle{
		Code:     p.Code,
		Label:    p.Label,
		Quantity: p.Quantity,
		Currency: p.Currency,
		StoreID:  p.StoreID,
		Status:   p.Status,
	}
}

func (p *PlanogramCycle) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPlanogramCycle starts a planogram cycle in status draft.
func NewPlanogramCycle(code string, label string) *PlanogramCycle {
	return &PlanogramCycle{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Currency: "",
		StoreID:  "",
		Status:   PlanogramCycleStatusDraft,
	}
}

// PlanogramCycleRule is a rule a planogram cycle must pass. Check returns its problems, or none.
type PlanogramCycleRule interface {
	Check(item *PlanogramCycle) []string
}

type PlanogramCycleRequiredCurrencyRule struct {
	Message string
}

var _ PlanogramCycleRule = (*PlanogramCycleRequiredCurrencyRule)(nil)

func (p *PlanogramCycleRequiredCurrencyRule) Check(item *PlanogramCycle) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramCycleRequiredCodeRule struct {
	Message string
}

var _ PlanogramCycleRule = (*PlanogramCycleRequiredCodeRule)(nil)

func (p *PlanogramCycleRequiredCodeRule) Check(item *PlanogramCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramCycleAllowedLabelRule struct {
	Allowed []string
}

var _ PlanogramCycleRule = (*PlanogramCycleAllowedLabelRule)(nil)

func (p *PlanogramCycleAllowedLabelRule) Check(item *PlanogramCycle) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

// PlanogramCycleValidator runs every rule of a planogram cycle.
type PlanogramCycleValidator struct {
	Rules []PlanogramCycleRule
}

func (p *PlanogramCycleValidator) Validate(item *PlanogramCycle) []string {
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

func (p *PlanogramCycleValidator) RequireValid(item *PlanogramCycle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramCycleValidator) ValidateAll(items []*PlanogramCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramCycleValidator() *PlanogramCycleValidator {
	return &PlanogramCycleValidator{
		Rules: []PlanogramCycleRule{
			&PlanogramCycleRequiredCurrencyRule{Message: "planogram cycle needs a value"},
			&PlanogramCycleRequiredCodeRule{Message: "planogram cycle needs a value"},
			&PlanogramCycleAllowedLabelRule{Allowed: []string{"weighted", "rolling"}},
		},
	}
}

// PlanogramCycleView how screens and exports show a planogram cycle.
type PlanogramCycleView struct {
	Code         string
	Label        string
	Quantity     string
	CurrencyText string
	StoreID      string
	StatusLabel  string
}

func ToPlanogramCycleView(item *PlanogramCycle) *PlanogramCycleView {
	return &PlanogramCycleView{
		Code:         item.Code,
		Label:        item.Label,
		Quantity:     strconv.Itoa(item.Quantity),
		CurrencyText: text.Truncate(item.Currency, 120),
		StoreID:      item.StoreID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramCycleViews(items []*PlanogramCycle) []*PlanogramCycleView {
	views := []*PlanogramCycleView{}
	for _, item := range items {
		views = append(views, ToPlanogramCycleView(item))
	}
	return views
}

func SumPlanogramCycleView(view *PlanogramCycleView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// PlanogramCycleReport totals of planogram cycles by label.
type PlanogramCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramCycleReport) Render() string {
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

func BuildPlanogramCycleReport(title string, items []*PlanogramCycle, clockValue clock.Clock) *PlanogramCycleReport {
	groups := collections.GroupBy(items, func(entry *PlanogramCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramCycle) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramCycleBudgetFit counts how many amounts fit in a budget of 47485.0, in order.
func PlanogramCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47485.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
