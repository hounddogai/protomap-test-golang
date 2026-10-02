// Package summary holds the preference summary records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package summary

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

// PreferenceSummaryStatus where a preference summary is in its life cycle.
type PreferenceSummaryStatus string

const (
	PreferenceSummaryStatusDraft     PreferenceSummaryStatus = "draft"
	PreferenceSummaryStatusPending   PreferenceSummaryStatus = "pending"
	PreferenceSummaryStatusActive    PreferenceSummaryStatus = "active"
	PreferenceSummaryStatusSuspended PreferenceSummaryStatus = "suspended"
	PreferenceSummaryStatusClosed    PreferenceSummaryStatus = "closed"
)

// PreferenceSummary is one preference summary, with what the planners need to act on it.
type PreferenceSummary struct {
	Code       string
	Title      string
	TaxCode    string
	MarginRate float64
	Version    int
	Status     PreferenceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceSummary) IsTerminal() bool {
	switch p.Status {
	case PreferenceSummaryStatusClosed:
		return true
	}
	return false
}

func (p *PreferenceSummary) CanMoveTo(next PreferenceSummaryStatus) bool {
	switch p.Status {
	case PreferenceSummaryStatusDraft:
		switch next {
		case PreferenceSummaryStatusClosed:
			return true
		}
		return false
	case PreferenceSummaryStatusPending:
		switch next {
		case PreferenceSummaryStatusActive, PreferenceSummaryStatusClosed:
			return true
		}
		return false
	case PreferenceSummaryStatusActive:
		switch next {
		case PreferenceSummaryStatusSuspended, PreferenceSummaryStatusClosed:
			return true
		}
		return false
	case PreferenceSummaryStatusSuspended:
		switch next {
		case PreferenceSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceSummary) MoveTo(next PreferenceSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PreferenceSummary) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceSummary) NetTotal() float64 {
	return math.Round(p.MarginRate*float64(p.Version)*100) / 100
}

func (p *PreferenceSummary) Copy() *PreferenceSummary {
	return &PreferenceSummary{
		Code:       p.Code,
		Title:      p.Title,
		TaxCode:    p.TaxCode,
		MarginRate: p.MarginRate,
		Version:    p.Version,
		Status:     p.Status,
	}
}

func (p *PreferenceSummary) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPreferenceSummary starts a preference summary in status draft.
func NewPreferenceSummary(code string, title string) *PreferenceSummary {
	return &PreferenceSummary{
		Code:       code,
		Title:      title,
		TaxCode:    "",
		MarginRate: 0.0,
		Version:    0,
		Status:     PreferenceSummaryStatusDraft,
	}
}

// PreferenceSummaryRule is a rule a preference summary must pass. Check returns its problems, or none.
type PreferenceSummaryRule interface {
	Check(item *PreferenceSummary) []string
}

type PreferenceSummaryRequiredCodeRule struct {
	Message string
}

var _ PreferenceSummaryRule = (*PreferenceSummaryRequiredCodeRule)(nil)

func (p *PreferenceSummaryRequiredCodeRule) Check(item *PreferenceSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceSummaryRequiredTaxCodeRule struct {
	Message string
}

var _ PreferenceSummaryRule = (*PreferenceSummaryRequiredTaxCodeRule)(nil)

func (p *PreferenceSummaryRequiredTaxCodeRule) Check(item *PreferenceSummary) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceSummaryTitleLengthRule struct {
	MaxLength int
}

var _ PreferenceSummaryRule = (*PreferenceSummaryTitleLengthRule)(nil)

func (p *PreferenceSummaryTitleLengthRule) Check(item *PreferenceSummary) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceSummaryValidator runs every rule of a preference summary.
type PreferenceSummaryValidator struct {
	Rules []PreferenceSummaryRule
}

func (p *PreferenceSummaryValidator) Validate(item *PreferenceSummary) []string {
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

func (p *PreferenceSummaryValidator) RequireValid(item *PreferenceSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceSummaryValidator) ValidateAll(items []*PreferenceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceSummaryValidator() *PreferenceSummaryValidator {
	return &PreferenceSummaryValidator{
		Rules: []PreferenceSummaryRule{
			&PreferenceSummaryRequiredCodeRule{Message: "preference summary needs a value"},
			&PreferenceSummaryRequiredTaxCodeRule{Message: "preference summary needs a value"},
			&PreferenceSummaryTitleLengthRule{MaxLength: 255},
		},
	}
}

// PreferenceSummaryFactor is one step of the preference summary calculation.
type PreferenceSummaryFactor interface {
	Describe() string
	Adjust(item *PreferenceSummary, value float64) float64
}

type PercentPreferenceSummaryAdjuster struct {
	Percent float64
}

var _ PreferenceSummaryFactor = (*PercentPreferenceSummaryAdjuster)(nil)

func (p *PercentPreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceSummaryAdjuster) Adjust(item *PreferenceSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPreferenceSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceSummaryFactor = (*FlaggedPreferenceSummaryAdjuster)(nil)

func (f *FlaggedPreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceSummaryAdjuster) Adjust(item *PreferenceSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPreferenceSummaryAdjuster struct {
	Step float64
}

var _ PreferenceSummaryFactor = (*RoundingPreferenceSummaryAdjuster)(nil)

func (r *RoundingPreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceSummaryAdjuster) Adjust(item *PreferenceSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPreferenceSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceSummaryFactor = (*TieredPreferenceSummaryAdjuster)(nil)

func (tpsa *TieredPreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsa.Bounds))
}

func (tpsa *TieredPreferenceSummaryAdjuster) Adjust(item *PreferenceSummary, value float64) float64 {
	for index := range len(tpsa.Bounds) {
		if value <= tpsa.Bounds[index] && index < len(tpsa.Rates) {
			return value * tpsa.Rates[index]
		}
	}
	return value
}

type MinimumPreferenceSummaryAdjuster struct {
	Minimum float64
}

var _ PreferenceSummaryFactor = (*MinimumPreferenceSummaryAdjuster)(nil)

func (m *MinimumPreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceSummaryAdjuster) Adjust(item *PreferenceSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PreferenceSummaryEngine runs the preference summary steps in order and keeps a trace of each.
type PreferenceSummaryEngine struct {
	Steps   []PreferenceSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceSummaryEngine) Evaluate(item *PreferenceSummary) float64 {
	current := item.NetTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceSummaryEngine) EvaluateAll(items []*PreferenceSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPreferenceSummaryEngine(flagsValue *flags.Registry) *PreferenceSummaryEngine {
	return &PreferenceSummaryEngine{
		Steps: []PreferenceSummaryFactor{
			&PercentPreferenceSummaryAdjuster{Percent: -24.9},
			&FlaggedPreferenceSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-summary-fallback",
				Percent: -6.0,
			},
			&RoundingPreferenceSummaryAdjuster{Step: 1.0},
			&TieredPreferenceSummaryAdjuster{
				Bounds: []float64{5924.0, 7445.0, 9923.0, 9973.0},
				Rates:  []float64{0.88, 0.97, 1.12, 1.07},
			},
			&MinimumPreferenceSummaryAdjuster{Minimum: 24.6},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 21479.7,
	}
}

// PreferenceSummaryReport totals of preference summaries by title.
type PreferenceSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceSummaryReport) Render() string {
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

func BuildPreferenceSummaryReport(title string, items []*PreferenceSummary, clockValue clock.Clock) *PreferenceSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &PreferenceSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyPreferenceSummary names the band a preference summary score falls in.
func ClassifyPreferenceSummary(score float64) string {
	if score < 14.0 {
		return "minimal"
	}
	if score < 36.2 {
		return "ok"
	}
	if score < 94.7 {
		return "medium"
	}
	return "high"
}

func PreferenceSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePreferenceSummary runs the default retry policy against a probe that succeeds late.
func ProbePreferenceSummary() int {
	policy := retry.DefaultPolicy("preference-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
