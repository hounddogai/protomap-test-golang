// Package window holds the basket window records of insights's basket work, and the rules, stores, and
// calculations around them.
package window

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

// BasketWindowStatus where a basket window is in its life cycle.
type BasketWindowStatus string

const (
	BasketWindowStatusNew     BasketWindowStatus = "new"
	BasketWindowStatusQueued  BasketWindowStatus = "queued"
	BasketWindowStatusRunning BasketWindowStatus = "running"
	BasketWindowStatusDone    BasketWindowStatus = "done"
	BasketWindowStatusFailed  BasketWindowStatus = "failed"
)

// BasketWindow is a basket window as the basket team keeps it.
type BasketWindow struct {
	Code       string
	Label      string
	Cost       float64
	Visible    bool
	Locale     string
	BasketSize int
	Weight     float64
	Approved   bool
	Status     BasketWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketWindow) IsTerminal() bool {
	switch b.Status {
	case BasketWindowStatusFailed:
		return true
	}
	return false
}

func (b *BasketWindow) CanMoveTo(next BasketWindowStatus) bool {
	switch b.Status {
	case BasketWindowStatusNew:
		switch next {
		case BasketWindowStatusRunning, BasketWindowStatusDone:
			return true
		}
		return false
	case BasketWindowStatusQueued:
		return next == BasketWindowStatusRunning
	case BasketWindowStatusRunning:
		switch next {
		case BasketWindowStatusDone, BasketWindowStatusFailed:
			return true
		}
		return false
	case BasketWindowStatusDone:
		switch next {
		case BasketWindowStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BasketWindow) MoveTo(next BasketWindowStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket window %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketWindow) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BasketWindow) NetValue() float64 {
	return math.Round(b.Weight*float64(b.BasketSize)*100) / 100
}

func (b *BasketWindow) Copy() *BasketWindow {
	return &BasketWindow{
		Code:       b.Code,
		Label:      b.Label,
		Cost:       b.Cost,
		Visible:    b.Visible,
		Locale:     b.Locale,
		BasketSize: b.BasketSize,
		Weight:     b.Weight,
		Approved:   b.Approved,
		Status:     b.Status,
	}
}

func (b *BasketWindow) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBasketWindow starts a basket window in status new.
func NewBasketWindow(code string, label string) *BasketWindow {
	return &BasketWindow{
		Code:       code,
		Label:      label,
		Cost:       0.0,
		Visible:    false,
		Locale:     "",
		BasketSize: 0,
		Weight:     0.0,
		Approved:   false,
		Status:     BasketWindowStatusNew,
	}
}

// BasketWindowRule is a rule a basket window must pass. Check returns its problems, or none.
type BasketWindowRule interface {
	Check(item *BasketWindow) []string
}

type BasketWindowCodeLengthRule struct {
	MaxLength int
}

var _ BasketWindowRule = (*BasketWindowCodeLengthRule)(nil)

func (b *BasketWindowCodeLengthRule) Check(item *BasketWindow) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketWindowRequiredLocaleRule struct {
	Message string
}

var _ BasketWindowRule = (*BasketWindowRequiredLocaleRule)(nil)

func (b *BasketWindowRequiredLocaleRule) Check(item *BasketWindow) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketWindowRequiredCodeRule struct {
	Message string
}

var _ BasketWindowRule = (*BasketWindowRequiredCodeRule)(nil)

func (b *BasketWindowRequiredCodeRule) Check(item *BasketWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketWindowValidator runs every rule of a basket window.
type BasketWindowValidator struct {
	Rules []BasketWindowRule
}

func (b *BasketWindowValidator) Validate(item *BasketWindow) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketWindowValidator) RequireValid(item *BasketWindow) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketWindowValidator) ValidateAll(items []*BasketWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketWindowValidator() *BasketWindowValidator {
	return &BasketWindowValidator{
		Rules: []BasketWindowRule{
			&BasketWindowCodeLengthRule{MaxLength: 3600},
			&BasketWindowRequiredLocaleRule{Message: "basket window needs this field"},
			&BasketWindowRequiredCodeRule{Message: "basket window needs an entry"},
		},
	}
}

// BasketWindowStep is one step of the basket window calculation.
type BasketWindowStep interface {
	Describe() string
	Adjust(item *BasketWindow, value float64) float64
}

type PercentBasketWindowAdjuster struct {
	Percent float64
}

var _ BasketWindowStep = (*PercentBasketWindowAdjuster)(nil)

func (p *PercentBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketWindowAdjuster) Adjust(item *BasketWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBasketWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketWindowStep = (*TieredBasketWindowAdjuster)(nil)

func (tbwa *TieredBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbwa.Bounds))
}

func (tbwa *TieredBasketWindowAdjuster) Adjust(item *BasketWindow, value float64) float64 {
	for index := range len(tbwa.Bounds) {
		if value <= tbwa.Bounds[index] && index < len(tbwa.Rates) {
			return value * tbwa.Rates[index]
		}
	}
	return value
}

type CapBasketWindowAdjuster struct {
	Cap float64
}

var _ BasketWindowStep = (*CapBasketWindowAdjuster)(nil)

func (c *CapBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketWindowAdjuster) Adjust(item *BasketWindow, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleBasketWindowAdjuster struct {
	Factors map[string]float64
}

var _ BasketWindowStep = (*LocaleBasketWindowAdjuster)(nil)

func (l *LocaleBasketWindowAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleBasketWindowAdjuster) Adjust(item *BasketWindow, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingBasketWindowAdjuster struct {
	Step float64
}

var _ BasketWindowStep = (*RoundingBasketWindowAdjuster)(nil)

func (r *RoundingBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketWindowAdjuster) Adjust(item *BasketWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BasketWindowEngine runs the basket window steps in order and keeps a trace of each.
type BasketWindowEngine struct {
	Steps   []BasketWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketWindowEngine) Evaluate(item *BasketWindow) float64 {
	current := item.NetValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketWindowEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketWindowEngine) EvaluateAll(items []*BasketWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketWindowEngine() *BasketWindowEngine {
	return &BasketWindowEngine{
		Steps: []BasketWindowStep{
			&PercentBasketWindowAdjuster{Percent: -10.6},
			&TieredBasketWindowAdjuster{
				Bounds: []float64{2702.0, 6659.0, 9453.0, 9979.0},
				Rates:  []float64{0.85, 0.98, 1.12, 1.15},
			},
			&CapBasketWindowAdjuster{Cap: 39094.0},
			&LocaleBasketWindowAdjuster{Factors: map[string]float64{"retail": 0.85, "online": 0.97}},
			&RoundingBasketWindowAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 13828.6,
	}
}

// BasketWindowView how screens and exports show a basket window.
type BasketWindowView struct {
	Code           string
	Label          string
	Cost           string
	Visible        string
	Locale         string
	BasketSizeText string
	Weight         string
	Approved       string
	StatusLabel    string
}

func ToBasketWindowView(item *BasketWindow) *BasketWindowView {
	return &BasketWindowView{
		Code:           text.Truncate(item.Code, 120),
		Label:          text.Truncate(item.Label, 40),
		Cost:           strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Visible:        fmt.Sprintf("%v", item.Visible),
		Locale:         item.Locale,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Approved:       fmt.Sprintf("%v", item.Approved),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBasketWindowViews(items []*BasketWindow) []*BasketWindowView {
	views := []*BasketWindowView{}
	for _, item := range items {
		views = append(views, ToBasketWindowView(item))
	}
	return views
}

func SumBasketWindowView(view *BasketWindowView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedCost + float64(parsedBasketSize) + parsedWeight, nil
}

// BasketWindowReport totals of basket windows by locale.
type BasketWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketWindowReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"locale", "count", "total", "share"})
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

func BuildBasketWindowReport(title string, items []*BasketWindow, clockValue clock.Clock) *BasketWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &BasketWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BasketWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func BasketWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyBasketWindow names the band a basket window score falls in.
func ClassifyBasketWindow(score float64) string {
	if score < 20.4 {
		return "medium"
	}
	if score < 46.1 {
		return "high"
	}
	if score < 61.8 {
		return "critical"
	}
	if score < 84.6 {
		return "minimal"
	}
	return "elevated"
}

func BasketWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
