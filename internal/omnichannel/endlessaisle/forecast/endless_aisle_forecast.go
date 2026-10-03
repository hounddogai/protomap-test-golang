// Package forecast holds the endless aisle forecast records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package forecast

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

// EndlessAisleForecastStatus where a endless aisle forecast is in its life cycle.
type EndlessAisleForecastStatus string

const (
	EndlessAisleForecastStatusProposed  EndlessAisleForecastStatus = "proposed"
	EndlessAisleForecastStatusApproved  EndlessAisleForecastStatus = "approved"
	EndlessAisleForecastStatusRejected  EndlessAisleForecastStatus = "rejected"
	EndlessAisleForecastStatusWithdrawn EndlessAisleForecastStatus = "withdrawn"
)

// EndlessAisleForecast is the record of a endless aisle forecast and its current status.
type EndlessAisleForecast struct {
	Code      string
	Label     string
	Sequence  int
	Quantity  int
	Active    bool
	Margin    float64
	Notes     string
	Version   int
	PromoCode string
	Status    EndlessAisleForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleForecast) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleForecastStatusWithdrawn:
		return true
	}
	return false
}

func (e *EndlessAisleForecast) CanMoveTo(next EndlessAisleForecastStatus) bool {
	switch e.Status {
	case EndlessAisleForecastStatusProposed:
		switch next {
		case EndlessAisleForecastStatusRejected:
			return true
		}
		return false
	case EndlessAisleForecastStatusApproved:
		switch next {
		case EndlessAisleForecastStatusRejected, EndlessAisleForecastStatusWithdrawn:
			return true
		}
		return false
	case EndlessAisleForecastStatusRejected:
		switch next {
		case EndlessAisleForecastStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleForecast) MoveTo(next EndlessAisleForecastStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle forecast %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Version += 1
	return nil
}

func (e *EndlessAisleForecast) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Label)
}

func (e *EndlessAisleForecast) NetExposure() float64 {
	return math.Round((float64(e.Version)-e.Margin)*100) / 100
}

func (e *EndlessAisleForecast) Copy() *EndlessAisleForecast {
	return &EndlessAisleForecast{
		Code:      e.Code,
		Label:     e.Label,
		Sequence:  e.Sequence,
		Quantity:  e.Quantity,
		Active:    e.Active,
		Margin:    e.Margin,
		Notes:     e.Notes,
		Version:   e.Version,
		PromoCode: e.PromoCode,
		Status:    e.Status,
	}
}

func (e *EndlessAisleForecast) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAisleForecast starts a endless aisle forecast in status proposed.
func NewEndlessAisleForecast(code string, label string) *EndlessAisleForecast {
	return &EndlessAisleForecast{
		Code:      code,
		Label:     label,
		Sequence:  0,
		Quantity:  0,
		Active:    false,
		Margin:    0.0,
		Notes:     "",
		Version:   0,
		PromoCode: "",
		Status:    EndlessAisleForecastStatusProposed,
	}
}

// EndlessAisleForecastRule is a rule a endless aisle forecast must pass. Check returns its problems, or none.
type EndlessAisleForecastRule interface {
	Check(item *EndlessAisleForecast) []string
}

type EndlessAisleForecastMarginRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleForecastRule = (*EndlessAisleForecastMarginRangeRule)(nil)

func (e *EndlessAisleForecastMarginRangeRule) Check(item *EndlessAisleForecast) []string {
	value := item.Margin
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleForecastActiveGuardRule struct {
	Limit int
}

var _ EndlessAisleForecastRule = (*EndlessAisleForecastActiveGuardRule)(nil)

func (e *EndlessAisleForecastActiveGuardRule) Check(item *EndlessAisleForecast) []string {
	if item.Active && item.Sequence > e.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while active", item.Sequence, e.Limit)}
	}
	return []string{}
}

type EndlessAisleForecastLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleForecastRule = (*EndlessAisleForecastLabelLengthRule)(nil)

func (e *EndlessAisleForecastLabelLengthRule) Check(item *EndlessAisleForecast) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleForecastValidator runs every rule of a endless aisle forecast.
type EndlessAisleForecastValidator struct {
	Rules []EndlessAisleForecastRule
}

func (e *EndlessAisleForecastValidator) Validate(item *EndlessAisleForecast) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleForecastValidator) RequireValid(item *EndlessAisleForecast) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleForecastValidator) ValidateAll(items []*EndlessAisleForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleForecastValidator() *EndlessAisleForecastValidator {
	return &EndlessAisleForecastValidator{
		Rules: []EndlessAisleForecastRule{
			&EndlessAisleForecastMarginRangeRule{Min: 4.5, Max: 4268.4},
			&EndlessAisleForecastActiveGuardRule{Limit: 1000},
			&EndlessAisleForecastLabelLengthRule{MaxLength: 86400},
		},
	}
}

// EndlessAisleForecastView how screens and exports show a endless aisle forecast.
type EndlessAisleForecastView struct {
	Code        string
	Label       string
	Sequence    string
	Quantity    string
	ActiveText  string
	MarginText  string
	Notes       string
	Version     string
	PromoCode   string
	StatusLabel string
}

func ToEndlessAisleForecastView(item *EndlessAisleForecast) *EndlessAisleForecastView {
	return &EndlessAisleForecastView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		Sequence:    strconv.Itoa(item.Sequence),
		Quantity:    strconv.Itoa(item.Quantity),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Notes:       item.Notes,
		Version:     strconv.Itoa(item.Version),
		PromoCode:   item.PromoCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleForecastViews(items []*EndlessAisleForecast) []*EndlessAisleForecastView {
	views := []*EndlessAisleForecastView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleForecastView(item))
	}
	return views
}

func SumEndlessAisleForecastView(view *EndlessAisleForecastView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedSequence) + float64(parsedQuantity) + parsedMargin, nil
}

// EndlessAisleForecastReport totals of endless aisle forecasts by label.
type EndlessAisleForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleForecastReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleForecastReport(title string, items []*EndlessAisleForecast, clockValue clock.Clock) *EndlessAisleForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &EndlessAisleForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func EndlessAisleForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func EndlessAisleForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeEndlessAisleForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// EndlessAisleForecastBudgetFit counts how many amounts fit in a budget of 59053.0, in order.
func EndlessAisleForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59053.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
