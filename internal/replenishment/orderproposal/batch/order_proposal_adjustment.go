package batch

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

// OrderProposalAdjustmentStatus where a order proposal adjustment is in its life cycle.
type OrderProposalAdjustmentStatus string

const (
	OrderProposalAdjustmentStatusRequested OrderProposalAdjustmentStatus = "requested"
	OrderProposalAdjustmentStatusGranted   OrderProposalAdjustmentStatus = "granted"
	OrderProposalAdjustmentStatusRevoked   OrderProposalAdjustmentStatus = "revoked"
	OrderProposalAdjustmentStatusExpired   OrderProposalAdjustmentStatus = "expired"
)

// OrderProposalAdjustment is the record of a order proposal adjustment and its current status.
type OrderProposalAdjustment struct {
	Code       string
	Title      string
	Name       string
	Approved   bool
	Unit       string
	FloorValue float64
	BasketSize int
	Score      float64
	Budget     float64
	Source     string
	Archived   bool
	Status     OrderProposalAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalAdjustment) IsTerminal() bool {
	switch o.Status {
	case OrderProposalAdjustmentStatusExpired:
		return true
	}
	return false
}

func (o *OrderProposalAdjustment) CanMoveTo(next OrderProposalAdjustmentStatus) bool {
	switch o.Status {
	case OrderProposalAdjustmentStatusRequested:
		return next == OrderProposalAdjustmentStatusGranted || next == OrderProposalAdjustmentStatusExpired
	case OrderProposalAdjustmentStatusGranted:
		return next == OrderProposalAdjustmentStatusExpired
	case OrderProposalAdjustmentStatusRevoked:
		switch next {
		case OrderProposalAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalAdjustment) MoveTo(next OrderProposalAdjustmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal adjustment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "order proposal adjustment", o.Code)
}

func (o *OrderProposalAdjustment) AdjustedExposure() float64 {
	return math.Round((o.Budget-o.FloorValue)*100) / 100
}

func (o *OrderProposalAdjustment) Copy() *OrderProposalAdjustment {
	return &OrderProposalAdjustment{
		Code:       o.Code,
		Title:      o.Title,
		Name:       o.Name,
		Approved:   o.Approved,
		Unit:       o.Unit,
		FloorValue: o.FloorValue,
		BasketSize: o.BasketSize,
		Score:      o.Score,
		Budget:     o.Budget,
		Source:     o.Source,
		Archived:   o.Archived,
		Status:     o.Status,
	}
}

func (o *OrderProposalAdjustment) GroupKey() string {
	return text.Normalize(o.Unit)
}

// NewOrderProposalAdjustment starts a order proposal adjustment in status requested.
func NewOrderProposalAdjustment(code string, title string) *OrderProposalAdjustment {
	return &OrderProposalAdjustment{
		Code:       code,
		Title:      title,
		Name:       "",
		Approved:   false,
		Unit:       "",
		FloorValue: 0.0,
		BasketSize: 0,
		Score:      0.0,
		Budget:     0.0,
		Source:     "",
		Archived:   false,
		Status:     OrderProposalAdjustmentStatusRequested,
	}
}

// OrderProposalAdjustmentRule is a rule a order proposal adjustment must pass. Check returns its problems, or
// none.
type OrderProposalAdjustmentRule interface {
	Check(item *OrderProposalAdjustment) []string
}

type OrderProposalAdjustmentRequiredTitleRule struct {
	Message string
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentRequiredTitleRule)(nil)

func (o *OrderProposalAdjustmentRequiredTitleRule) Check(item *OrderProposalAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAdjustmentApprovedGuardRule struct {
	Limit float64
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentApprovedGuardRule)(nil)

func (o *OrderProposalAdjustmentApprovedGuardRule) Check(item *OrderProposalAdjustment) []string {
	if item.Approved && item.FloorValue > o.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while approved", item.FloorValue, o.Limit)}
	}
	return []string{}
}

type OrderProposalAdjustmentRequiredUnitRule struct {
	Message string
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentRequiredUnitRule)(nil)

func (o *OrderProposalAdjustmentRequiredUnitRule) Check(item *OrderProposalAdjustment) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentCodePrefixRule)(nil)

func (o *OrderProposalAdjustmentCodePrefixRule) Check(item *OrderProposalAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OrderProposalAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentNameLengthRule)(nil)

func (o *OrderProposalAdjustmentNameLengthRule) Check(item *OrderProposalAdjustment) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalAdjustmentAllowedSourceRule struct {
	Allowed []string
}

var _ OrderProposalAdjustmentRule = (*OrderProposalAdjustmentAllowedSourceRule)(nil)

func (o *OrderProposalAdjustmentAllowedSourceRule) Check(item *OrderProposalAdjustment) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is inconsistent", item.Source)}
	}
	return []string{}
}

// OrderProposalAdjustmentValidator runs every rule of a order proposal adjustment.
type OrderProposalAdjustmentValidator struct {
	Rules []OrderProposalAdjustmentRule
}

func (o *OrderProposalAdjustmentValidator) Validate(item *OrderProposalAdjustment) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalAdjustmentValidator) RequireValid(item *OrderProposalAdjustment) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalAdjustmentValidator) ValidateAll(items []*OrderProposalAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalAdjustmentValidator() *OrderProposalAdjustmentValidator {
	return &OrderProposalAdjustmentValidator{
		Rules: []OrderProposalAdjustmentRule{
			&OrderProposalAdjustmentRequiredTitleRule{Message: "order proposal adjustment needs a value"},
			&OrderProposalAdjustmentApprovedGuardRule{Limit: 2.6},
			&OrderProposalAdjustmentRequiredUnitRule{Message: "order proposal adjustment needs an entry"},
			&OrderProposalAdjustmentCodePrefixRule{Prefix: "X"},
			&OrderProposalAdjustmentNameLengthRule{MaxLength: 16},
			&OrderProposalAdjustmentAllowedSourceRule{Allowed: []string{"regional"}},
		},
	}
}

// OrderProposalAdjustmentView how screens and exports show a order proposal adjustment.
type OrderProposalAdjustmentView struct {
	Code         string
	Title        string
	Name         string
	ApprovedText string
	Unit         string
	FloorValue   string
	BasketSize   string
	ScoreText    string
	BudgetText   string
	Source       string
	ArchivedText string
	StatusLabel  string
}

func ToOrderProposalAdjustmentView(item *OrderProposalAdjustment) *OrderProposalAdjustmentView {
	return &OrderProposalAdjustmentView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		Name:         text.Truncate(item.Name, 40),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Unit:         item.Unit,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Source:       text.Truncate(item.Source, 40),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalAdjustmentViews(items []*OrderProposalAdjustment) []*OrderProposalAdjustmentView {
	views := []*OrderProposalAdjustmentView{}
	for _, item := range items {
		views = append(views, ToOrderProposalAdjustmentView(item))
	}
	return views
}

func SumOrderProposalAdjustmentView(view *OrderProposalAdjustmentView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedFloorValue + float64(parsedBasketSize) + parsedScore, nil
}

// OrderProposalAdjustmentReport totals of order proposal adjustments by unit.
type OrderProposalAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalAdjustmentReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"unit", "count", "total", "share"})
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

func BuildOrderProposalAdjustmentReport(title string, items []*OrderProposalAdjustment, clockValue clock.Clock) *OrderProposalAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalAdjustment) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func OrderProposalAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeOrderProposalAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// OrderProposalAdjustmentBudgetFit counts how many amounts fit in a budget of 25429.0, in order.
func OrderProposalAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25429.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
