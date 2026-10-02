package schedule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteSegmentStatus where a competitor quote segment is in its life cycle.
type CompetitorQuoteSegmentStatus string

const (
	CompetitorQuoteSegmentStatusIdle     CompetitorQuoteSegmentStatus = "idle"
	CompetitorQuoteSegmentStatusWarming  CompetitorQuoteSegmentStatus = "warming"
	CompetitorQuoteSegmentStatusReady    CompetitorQuoteSegmentStatus = "ready"
	CompetitorQuoteSegmentStatusDraining CompetitorQuoteSegmentStatus = "draining"
	CompetitorQuoteSegmentStatusStopped  CompetitorQuoteSegmentStatus = "stopped"
)

// CompetitorQuoteSegment is one competitor quote segment, with what the planners need to act on it.
type CompetitorQuoteSegment struct {
	Code      string
	Label     string
	Maximum   float64
	PromoCode string
	Notes     string
	Status    CompetitorQuoteSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteSegment) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteSegmentStatusStopped:
		return true
	}
	return false
}

func (c *CompetitorQuoteSegment) CanMoveTo(next CompetitorQuoteSegmentStatus) bool {
	switch c.Status {
	case CompetitorQuoteSegmentStatusIdle:
		switch next {
		case CompetitorQuoteSegmentStatusWarming, CompetitorQuoteSegmentStatusReady:
			return true
		}
		return false
	case CompetitorQuoteSegmentStatusWarming:
		switch next {
		case CompetitorQuoteSegmentStatusStopped:
			return true
		}
		return false
	case CompetitorQuoteSegmentStatusReady:
		return next == CompetitorQuoteSegmentStatusDraining
	case CompetitorQuoteSegmentStatusDraining:
		switch next {
		case CompetitorQuoteSegmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteSegment) MoveTo(next CompetitorQuoteSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteSegment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CompetitorQuoteSegment) MeasuredValue() float64 {
	return c.Maximum
}

func (c *CompetitorQuoteSegment) Copy() *CompetitorQuoteSegment {
	return &CompetitorQuoteSegment{
		Code:      c.Code,
		Label:     c.Label,
		Maximum:   c.Maximum,
		PromoCode: c.PromoCode,
		Notes:     c.Notes,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteSegment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCompetitorQuoteSegment starts a competitor quote segment in status idle.
func NewCompetitorQuoteSegment(code string, label string) *CompetitorQuoteSegment {
	return &CompetitorQuoteSegment{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		PromoCode: "",
		Notes:     "",
		Status:    CompetitorQuoteSegmentStatusIdle,
	}
}

// CompetitorQuoteSegmentRule is a rule a competitor quote segment must pass. Check returns its problems, or
// none.
type CompetitorQuoteSegmentRule interface {
	Check(item *CompetitorQuoteSegment) []string
}

type CompetitorQuoteSegmentAllowedLabelRule struct {
	Allowed []string
}

var _ CompetitorQuoteSegmentRule = (*CompetitorQuoteSegmentAllowedLabelRule)(nil)

func (c *CompetitorQuoteSegmentAllowedLabelRule) Check(item *CompetitorQuoteSegment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is blocked", item.Label)}
	}
	return []string{}
}

type CompetitorQuoteSegmentRequiredPromoCodeRule struct {
	Message string
}

var _ CompetitorQuoteSegmentRule = (*CompetitorQuoteSegmentRequiredPromoCodeRule)(nil)

func (c *CompetitorQuoteSegmentRequiredPromoCodeRule) Check(item *CompetitorQuoteSegment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteSegmentCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteSegmentRule = (*CompetitorQuoteSegmentCodePrefixRule)(nil)

func (c *CompetitorQuoteSegmentCodePrefixRule) Check(item *CompetitorQuoteSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteSegmentNotesLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteSegmentRule = (*CompetitorQuoteSegmentNotesLengthRule)(nil)

func (c *CompetitorQuoteSegmentNotesLengthRule) Check(item *CompetitorQuoteSegment) []string {
	size := len(item.Notes)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteSegmentValidator runs every rule of a competitor quote segment.
type CompetitorQuoteSegmentValidator struct {
	Rules []CompetitorQuoteSegmentRule
}

func (c *CompetitorQuoteSegmentValidator) Validate(item *CompetitorQuoteSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteSegmentValidator) RequireValid(item *CompetitorQuoteSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteSegmentValidator) ValidateAll(items []*CompetitorQuoteSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteSegmentValidator() *CompetitorQuoteSegmentValidator {
	return &CompetitorQuoteSegmentValidator{
		Rules: []CompetitorQuoteSegmentRule{
			&CompetitorQuoteSegmentAllowedLabelRule{Allowed: []string{"tiered"}},
			&CompetitorQuoteSegmentRequiredPromoCodeRule{Message: "competitor quote segment needs a value"},
			&CompetitorQuoteSegmentCodePrefixRule{Prefix: "OPS"},
			&CompetitorQuoteSegmentNotesLengthRule{MaxLength: 3600},
		},
	}
}

// CompetitorQuoteSegmentAdjuster is one step of the competitor quote segment calculation.
type CompetitorQuoteSegmentAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteSegment, value float64) float64
}

type CapCompetitorQuoteSegmentAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteSegmentAdjuster = (*CapCompetitorQuoteSegmentAdjuster)(nil)

func (c *CapCompetitorQuoteSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteSegmentAdjuster) Adjust(item *CompetitorQuoteSegment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCompetitorQuoteSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteSegmentAdjuster = (*TieredCompetitorQuoteSegmentAdjuster)(nil)

func (tcqsa *TieredCompetitorQuoteSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqsa.Bounds))
}

func (tcqsa *TieredCompetitorQuoteSegmentAdjuster) Adjust(item *CompetitorQuoteSegment, value float64) float64 {
	for index := range len(tcqsa.Bounds) {
		if value <= tcqsa.Bounds[index] && index < len(tcqsa.Rates) {
			return value * tcqsa.Rates[index]
		}
	}
	return value
}

type CompetitorQuoteSegmentMaximumOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteSegmentAdjuster = (*CompetitorQuoteSegmentMaximumOffsetAdjuster)(nil)

func (c *CompetitorQuoteSegmentMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", c.Weight)
}

func (c *CompetitorQuoteSegmentMaximumOffsetAdjuster) Adjust(item *CompetitorQuoteSegment, value float64) float64 {
	return value + item.Maximum*c.Weight
}

type FlaggedCompetitorQuoteSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteSegmentAdjuster = (*FlaggedCompetitorQuoteSegmentAdjuster)(nil)

func (f *FlaggedCompetitorQuoteSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteSegmentAdjuster) Adjust(item *CompetitorQuoteSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCompetitorQuoteSegmentAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteSegmentAdjuster = (*MinimumCompetitorQuoteSegmentAdjuster)(nil)

func (m *MinimumCompetitorQuoteSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteSegmentAdjuster) Adjust(item *CompetitorQuoteSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CompetitorQuoteSegmentEngine runs the competitor quote segment steps in order and keeps a trace of each.
type CompetitorQuoteSegmentEngine struct {
	Steps   []CompetitorQuoteSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteSegmentEngine) Price(item *CompetitorQuoteSegment) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteSegmentEngine) EvaluateAll(items []*CompetitorQuoteSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCompetitorQuoteSegmentEngine(flagsValue *flags.Registry) *CompetitorQuoteSegmentEngine {
	return &CompetitorQuoteSegmentEngine{
		Steps: []CompetitorQuoteSegmentAdjuster{
			&CapCompetitorQuoteSegmentAdjuster{Cap: 11976.0},
			&TieredCompetitorQuoteSegmentAdjuster{
				Bounds: []float64{2167.0, 3392.0, 7978.0},
				Rates:  []float64{0.8, 1.14, 0.82},
			},
			&CompetitorQuoteSegmentMaximumOffsetAdjuster{Weight: 0.2},
			&FlaggedCompetitorQuoteSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-segment-rolling",
				Percent: 2.6,
			},
			&MinimumCompetitorQuoteSegmentAdjuster{Minimum: 36.7},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 69159.5,
	}
}

// CompetitorQuoteSegmentReport totals of competitor quote segments by label.
type CompetitorQuoteSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuoteSegmentReport(title string, items []*CompetitorQuoteSegment, clockValue clock.Clock) *CompetitorQuoteSegmentReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteSegment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeCompetitorQuoteSegmentCode puts a competitor quote segment code in its canonical CQS- form.
func NormalizeCompetitorQuoteSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQS-") {
		return clean
	}
	return fmt.Sprintf("CQS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCompetitorQuoteSegment names the band a competitor quote segment score falls in.
func ClassifyCompetitorQuoteSegment(score float64) string {
	if score < 33.8 {
		return "minimal"
	}
	if score < 65.2 {
		return "medium"
	}
	return "low"
}

// CompetitorQuoteSegmentBudgetFit counts how many amounts fit in a budget of 87778.0, in order.
func CompetitorQuoteSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87778.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCompetitorQuoteSegment runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteSegment() int {
	policy := retry.DefaultPolicy("competitor-quote-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
