// Package segment holds the price zone segment records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package segment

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

// PriceZoneSegmentStatus where a price zone segment is in its life cycle.
type PriceZoneSegmentStatus string

const (
	PriceZoneSegmentStatusIdle     PriceZoneSegmentStatus = "idle"
	PriceZoneSegmentStatusWarming  PriceZoneSegmentStatus = "warming"
	PriceZoneSegmentStatusReady    PriceZoneSegmentStatus = "ready"
	PriceZoneSegmentStatusDraining PriceZoneSegmentStatus = "draining"
	PriceZoneSegmentStatusStopped  PriceZoneSegmentStatus = "stopped"
)

// PriceZoneSegment is the record of a price zone segment and its current status.
type PriceZoneSegment struct {
	Code            string
	Label           string
	Version         int
	Timezone        string
	Checksum        string
	Country         string
	ContactEmail    string
	DurationMinutes int
	Status          PriceZoneSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneSegment) IsTerminal() bool {
	switch p.Status {
	case PriceZoneSegmentStatusStopped:
		return true
	}
	return false
}

func (p *PriceZoneSegment) CanMoveTo(next PriceZoneSegmentStatus) bool {
	switch p.Status {
	case PriceZoneSegmentStatusIdle:
		switch next {
		case PriceZoneSegmentStatusDraining:
			return true
		}
		return false
	case PriceZoneSegmentStatusWarming:
		return next == PriceZoneSegmentStatusReady
	case PriceZoneSegmentStatusReady:
		switch next {
		case PriceZoneSegmentStatusDraining:
			return true
		}
		return false
	case PriceZoneSegmentStatusDraining:
		return next == PriceZoneSegmentStatusStopped
	}
	return false
}

func (p *PriceZoneSegment) MoveTo(next PriceZoneSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PriceZoneSegment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceZoneSegment) NetTotal() float64 {
	return math.Round(float64(p.Version)*float64(p.DurationMinutes)*100) / 100
}

func (p *PriceZoneSegment) Copy() *PriceZoneSegment {
	return &PriceZoneSegment{
		Code:            p.Code,
		Label:           p.Label,
		Version:         p.Version,
		Timezone:        p.Timezone,
		Checksum:        p.Checksum,
		Country:         p.Country,
		ContactEmail:    p.ContactEmail,
		DurationMinutes: p.DurationMinutes,
		Status:          p.Status,
	}
}

func (p *PriceZoneSegment) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceZoneSegment starts a price zone segment in status idle.
func NewPriceZoneSegment(code string, label string) *PriceZoneSegment {
	return &PriceZoneSegment{
		Code:            code,
		Label:           label,
		Version:         0,
		Timezone:        "",
		Checksum:        "",
		Country:         "",
		ContactEmail:    "",
		DurationMinutes: 0,
		Status:          PriceZoneSegmentStatusIdle,
	}
}

// PriceZoneSegmentRule is a rule a price zone segment must pass. Check returns its problems, or none.
type PriceZoneSegmentRule interface {
	Check(item *PriceZoneSegment) []string
}

type PriceZoneSegmentRequiredChecksumRule struct {
	Message string
}

var _ PriceZoneSegmentRule = (*PriceZoneSegmentRequiredChecksumRule)(nil)

func (p *PriceZoneSegmentRequiredChecksumRule) Check(item *PriceZoneSegment) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneSegmentVersionRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneSegmentRule = (*PriceZoneSegmentVersionRangeRule)(nil)

func (p *PriceZoneSegmentVersionRangeRule) Check(item *PriceZoneSegment) []string {
	value := item.Version
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneSegmentRequiredCodeRule struct {
	Message string
}

var _ PriceZoneSegmentRule = (*PriceZoneSegmentRequiredCodeRule)(nil)

func (p *PriceZoneSegmentRequiredCodeRule) Check(item *PriceZoneSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneSegmentChecksumLengthRule struct {
	MaxLength int
}

var _ PriceZoneSegmentRule = (*PriceZoneSegmentChecksumLengthRule)(nil)

func (p *PriceZoneSegmentChecksumLengthRule) Check(item *PriceZoneSegment) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneSegmentValidator runs every rule of a price zone segment.
type PriceZoneSegmentValidator struct {
	Rules []PriceZoneSegmentRule
}

func (p *PriceZoneSegmentValidator) Validate(item *PriceZoneSegment) []string {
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

func (p *PriceZoneSegmentValidator) RequireValid(item *PriceZoneSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneSegmentValidator) ValidateAll(items []*PriceZoneSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneSegmentValidator() *PriceZoneSegmentValidator {
	return &PriceZoneSegmentValidator{
		Rules: []PriceZoneSegmentRule{
			&PriceZoneSegmentRequiredChecksumRule{Message: "price zone segment needs this field"},
			&PriceZoneSegmentVersionRangeRule{Min: 120, Max: 255},
			&PriceZoneSegmentRequiredCodeRule{Message: "price zone segment needs an entry"},
			&PriceZoneSegmentChecksumLengthRule{MaxLength: 86400},
		},
	}
}

// PriceZoneSegmentStep is one step of the price zone segment calculation.
type PriceZoneSegmentStep interface {
	Describe() string
	Adjust(item *PriceZoneSegment, value float64) float64
}

type RoundingPriceZoneSegmentAdjuster struct {
	Step float64
}

var _ PriceZoneSegmentStep = (*RoundingPriceZoneSegmentAdjuster)(nil)

func (r *RoundingPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPriceZoneSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneSegmentStep = (*FlaggedPriceZoneSegmentAdjuster)(nil)

func (f *FlaggedPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceZoneSegmentAdjuster struct {
	Minimum float64
}

var _ PriceZoneSegmentStep = (*MinimumPriceZoneSegmentAdjuster)(nil)

func (m *MinimumPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPriceZoneSegmentAdjuster struct {
	Cap float64
}

var _ PriceZoneSegmentStep = (*CapPriceZoneSegmentAdjuster)(nil)

func (c *CapPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPriceZoneSegmentAdjuster struct {
	Percent float64
}

var _ PriceZoneSegmentStep = (*PercentPriceZoneSegmentAdjuster)(nil)

func (p *PercentPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPriceZoneSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneSegmentStep = (*TieredPriceZoneSegmentAdjuster)(nil)

func (tpzsa *TieredPriceZoneSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzsa.Bounds))
}

func (tpzsa *TieredPriceZoneSegmentAdjuster) Adjust(item *PriceZoneSegment, value float64) float64 {
	for index := range len(tpzsa.Bounds) {
		if value <= tpzsa.Bounds[index] && index < len(tpzsa.Rates) {
			return value * tpzsa.Rates[index]
		}
	}
	return value
}

// PriceZoneSegmentEngine runs the price zone segment steps in order and keeps a trace of each.
type PriceZoneSegmentEngine struct {
	Steps   []PriceZoneSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneSegmentEngine) Compute(item *PriceZoneSegment) float64 {
	current := item.NetTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneSegmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneSegmentEngine) EvaluateAll(items []*PriceZoneSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneSegmentEngine(flagsValue *flags.Registry) *PriceZoneSegmentEngine {
	return &PriceZoneSegmentEngine{
		Steps: []PriceZoneSegmentStep{
			&RoundingPriceZoneSegmentAdjuster{Step: 5.0},
			&FlaggedPriceZoneSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "price-zone-segment-scheduled",
				Percent: -2.3,
			},
			&MinimumPriceZoneSegmentAdjuster{Minimum: 13.0},
			&CapPriceZoneSegmentAdjuster{Cap: 23703.0},
			&PercentPriceZoneSegmentAdjuster{Percent: 6.7},
			&TieredPriceZoneSegmentAdjuster{
				Bounds: []float64{2811.0, 8922.0, 9063.0},
				Rates:  []float64{1.01, 1.0, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 56492.7,
	}
}

// PriceZoneSegmentReport totals of price zone segments by country.
type PriceZoneSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneSegmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPriceZoneSegmentReport(title string, items []*PriceZoneSegment, clockValue clock.Clock) *PriceZoneSegmentReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneSegment) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PriceZoneSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func PriceZoneSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbePriceZoneSegment runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneSegment() int {
	policy := retry.DefaultPolicy("price-zone-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPriceZoneSegment names the band a price zone segment score falls in.
func ClassifyPriceZoneSegment(score float64) string {
	if score < 16.6 {
		return "minimal"
	}
	if score < 32.3 {
		return "ok"
	}
	if score < 90.3 {
		return "critical"
	}
	return "low"
}
