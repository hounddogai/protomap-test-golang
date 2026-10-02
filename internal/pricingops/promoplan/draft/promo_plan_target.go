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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanTargetStatus where a promo plan target is in its life cycle.
type PromoPlanTargetStatus string

const (
	PromoPlanTargetStatusIdle     PromoPlanTargetStatus = "idle"
	PromoPlanTargetStatusWarming  PromoPlanTargetStatus = "warming"
	PromoPlanTargetStatusReady    PromoPlanTargetStatus = "ready"
	PromoPlanTargetStatusDraining PromoPlanTargetStatus = "draining"
	PromoPlanTargetStatusStopped  PromoPlanTargetStatus = "stopped"
)

// PromoPlanTarget is a promo plan target. Its code is unique within a tenant.
type PromoPlanTarget struct {
	Code         string
	Title        string
	Maximum      float64
	DiscountRate float64
	FloorValue   float64
	StartsAt     int
	PromoCode    string
	ShelfCode    string
	Label        string
	Status       PromoPlanTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanTarget) IsTerminal() bool {
	switch p.Status {
	case PromoPlanTargetStatusStopped:
		return true
	}
	return false
}

func (p *PromoPlanTarget) CanMoveTo(next PromoPlanTargetStatus) bool {
	switch p.Status {
	case PromoPlanTargetStatusIdle:
		switch next {
		case PromoPlanTargetStatusStopped:
			return true
		}
		return false
	case PromoPlanTargetStatusWarming:
		return next == PromoPlanTargetStatusReady
	case PromoPlanTargetStatusReady:
		return next == PromoPlanTargetStatusDraining || next == PromoPlanTargetStatusStopped
	case PromoPlanTargetStatusDraining:
		return next == PromoPlanTargetStatusStopped
	}
	return false
}

func (p *PromoPlanTarget) MoveTo(next PromoPlanTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanTarget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PromoPlanTarget) EffectiveVolume() float64 {
	return math.Round((p.Maximum+float64(p.StartsAt))*100) / 100
}

func (p *PromoPlanTarget) Copy() *PromoPlanTarget {
	return &PromoPlanTarget{
		Code:         p.Code,
		Title:        p.Title,
		Maximum:      p.Maximum,
		DiscountRate: p.DiscountRate,
		FloorValue:   p.FloorValue,
		StartsAt:     p.StartsAt,
		PromoCode:    p.PromoCode,
		ShelfCode:    p.ShelfCode,
		Label:        p.Label,
		Status:       p.Status,
	}
}

func (p *PromoPlanTarget) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPromoPlanTarget starts a promo plan target in status idle.
func NewPromoPlanTarget(code string, title string) *PromoPlanTarget {
	return &PromoPlanTarget{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		DiscountRate: 0.0,
		FloorValue:   0.0,
		StartsAt:     0,
		PromoCode:    "",
		ShelfCode:    "",
		Label:        "",
		Status:       PromoPlanTargetStatusIdle,
	}
}

// PromoPlanTargetRule is a rule a promo plan target must pass. Check returns its problems, or none.
type PromoPlanTargetRule interface {
	Check(item *PromoPlanTarget) []string
}

type PromoPlanTargetRequiredCodeRule struct {
	Message string
}

var _ PromoPlanTargetRule = (*PromoPlanTargetRequiredCodeRule)(nil)

func (p *PromoPlanTargetRequiredCodeRule) Check(item *PromoPlanTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanTargetStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanTargetRule = (*PromoPlanTargetStartsAtRangeRule)(nil)

func (p *PromoPlanTargetStartsAtRangeRule) Check(item *PromoPlanTarget) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanTargetShelfCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanTargetRule = (*PromoPlanTargetShelfCodeLengthRule)(nil)

func (p *PromoPlanTargetShelfCodeLengthRule) Check(item *PromoPlanTarget) []string {
	size := len(item.ShelfCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanTargetValidator runs every rule of a promo plan target.
type PromoPlanTargetValidator struct {
	Rules []PromoPlanTargetRule
}

func (p *PromoPlanTargetValidator) Validate(item *PromoPlanTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanTargetValidator) RequireValid(item *PromoPlanTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanTargetValidator) ValidateAll(items []*PromoPlanTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanTargetValidator() *PromoPlanTargetValidator {
	return &PromoPlanTargetValidator{
		Rules: []PromoPlanTargetRule{
			&PromoPlanTargetRequiredCodeRule{Message: "promo plan target needs an entry"},
			&PromoPlanTargetStartsAtRangeRule{Min: 64, Max: 120},
			&PromoPlanTargetShelfCodeLengthRule{MaxLength: 3600},
		},
	}
}

// PromoPlanTargetView how screens and exports show a promo plan target.
type PromoPlanTargetView struct {
	Code         string
	Title        string
	MaximumText  string
	DiscountRate string
	FloorValue   string
	StartsAt     string
	PromoCode    string
	ShelfCode    string
	LabelText    string
	StatusLabel  string
}

func ToPromoPlanTargetView(item *PromoPlanTarget) *PromoPlanTargetView {
	return &PromoPlanTargetView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 64),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StartsAt:     strconv.Itoa(item.StartsAt),
		PromoCode:    text.Truncate(item.PromoCode, 80),
		ShelfCode:    item.ShelfCode,
		LabelText:    item.Label,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanTargetViews(items []*PromoPlanTarget) []*PromoPlanTargetView {
	views := []*PromoPlanTargetView{}
	for _, item := range items {
		views = append(views, ToPromoPlanTargetView(item))
	}
	return views
}

func SumPromoPlanTargetView(view *PromoPlanTargetView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedMaximum + parsedDiscountRate + parsedFloorValue, nil
}

// PromoPlanTargetReport totals of promo plan targets by title.
type PromoPlanTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanTargetReport) Render() string {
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

func BuildPromoPlanTargetReport(title string, items []*PromoPlanTarget, clockValue clock.Clock) *PromoPlanTargetReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanTarget) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbePromoPlanTarget runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanTarget() int {
	policy := retry.DefaultPolicy("promo-plan-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PromoPlanTargetBudgetFit counts how many amounts fit in a budget of 98518.0, in order.
func PromoPlanTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98518.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PromoPlanTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func PromoPlanTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
