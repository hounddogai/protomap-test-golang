// Package target holds the delisting target records of assortment's delisting work, and the rules, stores,
// and calculations around them.
package target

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

// DelistingTargetStatus where a delisting target is in its life cycle.
type DelistingTargetStatus string

const (
	DelistingTargetStatusCreated   DelistingTargetStatus = "created"
	DelistingTargetStatusValidated DelistingTargetStatus = "validated"
	DelistingTargetStatusPublished DelistingTargetStatus = "published"
	DelistingTargetStatusRetired   DelistingTargetStatus = "retired"
)

// DelistingTarget is the record of a delisting target and its current status.
type DelistingTarget struct {
	Code         string
	Title        string
	Ceiling      float64
	FloorValue   float64
	UpdatedAt    int
	BasketSize   int
	ContactEmail string
	Status       DelistingTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingTarget) IsTerminal() bool {
	switch d.Status {
	case DelistingTargetStatusRetired:
		return true
	}
	return false
}

func (d *DelistingTarget) CanMoveTo(next DelistingTargetStatus) bool {
	switch d.Status {
	case DelistingTargetStatusCreated:
		return next == DelistingTargetStatusValidated || next == DelistingTargetStatusRetired
	case DelistingTargetStatusValidated:
		switch next {
		case DelistingTargetStatusPublished, DelistingTargetStatusRetired:
			return true
		}
		return false
	case DelistingTargetStatusPublished:
		switch next {
		case DelistingTargetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingTarget) MoveTo(next DelistingTargetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting target %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingTarget) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DelistingTarget) AdjustedTotal() float64 {
	return math.Round((d.FloorValue-d.Ceiling)*100) / 100
}

func (d *DelistingTarget) Copy() *DelistingTarget {
	return &DelistingTarget{
		Code:         d.Code,
		Title:        d.Title,
		Ceiling:      d.Ceiling,
		FloorValue:   d.FloorValue,
		UpdatedAt:    d.UpdatedAt,
		BasketSize:   d.BasketSize,
		ContactEmail: d.ContactEmail,
		Status:       d.Status,
	}
}

func (d *DelistingTarget) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDelistingTarget starts a delisting target in status created.
func NewDelistingTarget(code string, title string) *DelistingTarget {
	return &DelistingTarget{
		Code:         code,
		Title:        title,
		Ceiling:      0.0,
		FloorValue:   0.0,
		UpdatedAt:    0,
		BasketSize:   0,
		ContactEmail: "",
		Status:       DelistingTargetStatusCreated,
	}
}

// DelistingTargetRule is a rule a delisting target must pass. Check returns its problems, or none.
type DelistingTargetRule interface {
	Check(item *DelistingTarget) []string
}

type DelistingTargetBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ DelistingTargetRule = (*DelistingTargetBasketSizeRangeRule)(nil)

func (d *DelistingTargetBasketSizeRangeRule) Check(item *DelistingTarget) []string {
	value := item.BasketSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingTargetRequiredTitleRule struct {
	Message string
}

var _ DelistingTargetRule = (*DelistingTargetRequiredTitleRule)(nil)

func (d *DelistingTargetRequiredTitleRule) Check(item *DelistingTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingTargetAllowedCodeRule struct {
	Allowed []string
}

var _ DelistingTargetRule = (*DelistingTargetAllowedCodeRule)(nil)

func (d *DelistingTargetAllowedCodeRule) Check(item *DelistingTarget) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type DelistingTargetCodeLengthRule struct {
	MaxLength int
}

var _ DelistingTargetRule = (*DelistingTargetCodeLengthRule)(nil)

func (d *DelistingTargetCodeLengthRule) Check(item *DelistingTarget) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingTargetValidator runs every rule of a delisting target.
type DelistingTargetValidator struct {
	Rules []DelistingTargetRule
}

func (d *DelistingTargetValidator) Validate(item *DelistingTarget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingTargetValidator) RequireValid(item *DelistingTarget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingTargetValidator) ValidateAll(items []*DelistingTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingTargetValidator() *DelistingTargetValidator {
	return &DelistingTargetValidator{
		Rules: []DelistingTargetRule{
			&DelistingTargetBasketSizeRangeRule{Min: 64, Max: 120},
			&DelistingTargetRequiredTitleRule{Message: "delisting target needs a value"},
			&DelistingTargetAllowedCodeRule{Allowed: []string{"adaptive", "seasonal"}},
			&DelistingTargetCodeLengthRule{MaxLength: 120},
		},
	}
}

// DelistingTargetStep is one step of the delisting target calculation.
type DelistingTargetStep interface {
	Describe() string
	Adjust(item *DelistingTarget, value float64) float64
}

type PercentDelistingTargetAdjuster struct {
	Percent float64
}

var _ DelistingTargetStep = (*PercentDelistingTargetAdjuster)(nil)

func (p *PercentDelistingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingTargetAdjuster) Adjust(item *DelistingTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleDelistingTargetAdjuster struct {
	Factors map[string]float64
}

var _ DelistingTargetStep = (*TitleDelistingTargetAdjuster)(nil)

func (tdta *TitleDelistingTargetAdjuster) Describe() string {
	return "by title"
}

func (tdta *TitleDelistingTargetAdjuster) Adjust(item *DelistingTarget, value float64) float64 {
	factor, ok := tdta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDelistingTargetAdjuster struct {
	Minimum float64
}

var _ DelistingTargetStep = (*MinimumDelistingTargetAdjuster)(nil)

func (m *MinimumDelistingTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingTargetAdjuster) Adjust(item *DelistingTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DelistingTargetEngine runs the delisting target steps in order and keeps a trace of each.
type DelistingTargetEngine struct {
	Steps   []DelistingTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingTargetEngine) Compute(item *DelistingTarget) float64 {
	current := item.AdjustedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingTargetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingTargetEngine) EvaluateAll(items []*DelistingTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingTargetEngine() *DelistingTargetEngine {
	return &DelistingTargetEngine{
		Steps: []DelistingTargetStep{
			&PercentDelistingTargetAdjuster{Percent: 13.9},
			&TitleDelistingTargetAdjuster{
				Factors: map[string]float64{"north": 1.23, "online": 1.05, "east": 0.98},
			},
			&MinimumDelistingTargetAdjuster{Minimum: 29.9},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 24391.8,
	}
}

// DelistingTargetView how screens and exports show a delisting target.
type DelistingTargetView struct {
	Code           string
	TitleText      string
	CeilingText    string
	FloorValueText string
	UpdatedAtText  string
	BasketSizeText string
	ContactEmail   string
	StatusLabel    string
}

func ToDelistingTargetView(item *DelistingTarget) *DelistingTargetView {
	return &DelistingTargetView{
		Code:           item.Code,
		TitleText:      item.Title,
		CeilingText:    strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		UpdatedAtText:  strconv.Itoa(item.UpdatedAt),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		ContactEmail:   item.ContactEmail,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingTargetViews(items []*DelistingTarget) []*DelistingTargetView {
	views := []*DelistingTargetView{}
	for _, item := range items {
		views = append(views, ToDelistingTargetView(item))
	}
	return views
}

func SumDelistingTargetView(view *DelistingTargetView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedCeiling + parsedFloorValue + float64(parsedUpdatedAt), nil
}

// DelistingTargetReport totals of delisting targets by title.
type DelistingTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingTargetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingTargetReport(title string, items []*DelistingTarget, clockValue clock.Clock) *DelistingTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &DelistingTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeDelistingTargetCode puts a delisting target code in its canonical DT- form.
func NormalizeDelistingTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DT-") {
		return clean
	}
	return fmt.Sprintf("DT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeDelistingTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
