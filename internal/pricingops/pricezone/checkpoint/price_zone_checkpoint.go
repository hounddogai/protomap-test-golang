// Package checkpoint holds the price zone checkpoint records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package checkpoint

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

// PriceZoneCheckpointStatus where a price zone checkpoint is in its life cycle.
type PriceZoneCheckpointStatus string

const (
	PriceZoneCheckpointStatusDraft     PriceZoneCheckpointStatus = "draft"
	PriceZoneCheckpointStatusPending   PriceZoneCheckpointStatus = "pending"
	PriceZoneCheckpointStatusActive    PriceZoneCheckpointStatus = "active"
	PriceZoneCheckpointStatusSuspended PriceZoneCheckpointStatus = "suspended"
	PriceZoneCheckpointStatusClosed    PriceZoneCheckpointStatus = "closed"
)

// PriceZoneCheckpoint is the record of a price zone checkpoint and its current status.
type PriceZoneCheckpoint struct {
	Code            string
	Name            string
	DurationMinutes int
	Title           string
	Pinned          bool
	Status          PriceZoneCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneCheckpoint) IsTerminal() bool {
	switch p.Status {
	case PriceZoneCheckpointStatusClosed:
		return true
	}
	return false
}

func (p *PriceZoneCheckpoint) CanMoveTo(next PriceZoneCheckpointStatus) bool {
	switch p.Status {
	case PriceZoneCheckpointStatusDraft:
		return next == PriceZoneCheckpointStatusActive || next == PriceZoneCheckpointStatusClosed
	case PriceZoneCheckpointStatusPending:
		switch next {
		case PriceZoneCheckpointStatusSuspended, PriceZoneCheckpointStatusClosed:
			return true
		}
		return false
	case PriceZoneCheckpointStatusActive:
		switch next {
		case PriceZoneCheckpointStatusSuspended, PriceZoneCheckpointStatusClosed:
			return true
		}
		return false
	case PriceZoneCheckpointStatusSuspended:
		return next == PriceZoneCheckpointStatusClosed
	}
	return false
}

func (p *PriceZoneCheckpoint) MoveTo(next PriceZoneCheckpointStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone checkpoint %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PriceZoneCheckpoint) MeasuredValue() float64 {
	return float64(p.DurationMinutes)
}

func (p *PriceZoneCheckpoint) Copy() *PriceZoneCheckpoint {
	return &PriceZoneCheckpoint{
		Code:            p.Code,
		Name:            p.Name,
		DurationMinutes: p.DurationMinutes,
		Title:           p.Title,
		Pinned:          p.Pinned,
		Status:          p.Status,
	}
}

func (p *PriceZoneCheckpoint) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceZoneCheckpoint starts a price zone checkpoint in status draft.
func NewPriceZoneCheckpoint(code string, name string) *PriceZoneCheckpoint {
	return &PriceZoneCheckpoint{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Title:           "",
		Pinned:          false,
		Status:          PriceZoneCheckpointStatusDraft,
	}
}

// PriceZoneCheckpointRule is a rule a price zone checkpoint must pass. Check returns its problems, or none.
type PriceZoneCheckpointRule interface {
	Check(item *PriceZoneCheckpoint) []string
}

type PriceZoneCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointTitleLengthRule)(nil)

func (p *PriceZoneCheckpointTitleLengthRule) Check(item *PriceZoneCheckpoint) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneCheckpointCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointCodePrefixRule)(nil)

func (p *PriceZoneCheckpointCodePrefixRule) Check(item *PriceZoneCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceZoneCheckpointNameLengthRule struct {
	MaxLength int
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointNameLengthRule)(nil)

func (p *PriceZoneCheckpointNameLengthRule) Check(item *PriceZoneCheckpoint) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneCheckpointAllowedTitleRule struct {
	Allowed []string
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointAllowedTitleRule)(nil)

func (p *PriceZoneCheckpointAllowedTitleRule) Check(item *PriceZoneCheckpoint) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is above maximum", item.Title)}
	}
	return []string{}
}

type PriceZoneCheckpointRequiredCodeRule struct {
	Message string
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointRequiredCodeRule)(nil)

func (p *PriceZoneCheckpointRequiredCodeRule) Check(item *PriceZoneCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneCheckpointRule = (*PriceZoneCheckpointCodeLengthRule)(nil)

func (p *PriceZoneCheckpointCodeLengthRule) Check(item *PriceZoneCheckpoint) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneCheckpointValidator runs every rule of a price zone checkpoint.
type PriceZoneCheckpointValidator struct {
	Rules []PriceZoneCheckpointRule
}

func (p *PriceZoneCheckpointValidator) Validate(item *PriceZoneCheckpoint) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneCheckpointValidator) RequireValid(item *PriceZoneCheckpoint) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneCheckpointValidator) ValidateAll(items []*PriceZoneCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneCheckpointValidator() *PriceZoneCheckpointValidator {
	return &PriceZoneCheckpointValidator{
		Rules: []PriceZoneCheckpointRule{
			&PriceZoneCheckpointTitleLengthRule{MaxLength: 64},
			&PriceZoneCheckpointCodePrefixRule{Prefix: "REF"},
			&PriceZoneCheckpointNameLengthRule{MaxLength: 120},
			&PriceZoneCheckpointAllowedTitleRule{Allowed: []string{}},
			&PriceZoneCheckpointRequiredCodeRule{Message: "price zone checkpoint needs a value"},
			&PriceZoneCheckpointCodeLengthRule{MaxLength: 86400},
		},
	}
}

// PriceZoneCheckpointFactor is one step of the price zone checkpoint calculation.
type PriceZoneCheckpointFactor interface {
	Describe() string
	Adjust(item *PriceZoneCheckpoint, value float64) float64
}

type TieredPriceZoneCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneCheckpointFactor = (*TieredPriceZoneCheckpointAdjuster)(nil)

func (tpzca *TieredPriceZoneCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzca.Bounds))
}

func (tpzca *TieredPriceZoneCheckpointAdjuster) Adjust(item *PriceZoneCheckpoint, value float64) float64 {
	for index := range len(tpzca.Bounds) {
		if value <= tpzca.Bounds[index] && index < len(tpzca.Rates) {
			return value * tpzca.Rates[index]
		}
	}
	return value
}

type RoundingPriceZoneCheckpointAdjuster struct {
	Step float64
}

var _ PriceZoneCheckpointFactor = (*RoundingPriceZoneCheckpointAdjuster)(nil)

func (r *RoundingPriceZoneCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneCheckpointAdjuster) Adjust(item *PriceZoneCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PriceZoneCheckpointDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneCheckpointFactor = (*PriceZoneCheckpointDurationMinutesOffsetAdjuster)(nil)

func (p *PriceZoneCheckpointDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", p.Weight)
}

func (p *PriceZoneCheckpointDurationMinutesOffsetAdjuster) Adjust(item *PriceZoneCheckpoint, value float64) float64 {
	return value + float64(item.DurationMinutes)*p.Weight
}

type NamePriceZoneCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneCheckpointFactor = (*NamePriceZoneCheckpointAdjuster)(nil)

func (n *NamePriceZoneCheckpointAdjuster) Describe() string {
	return "by name"
}

func (n *NamePriceZoneCheckpointAdjuster) Adjust(item *PriceZoneCheckpoint, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PriceZoneCheckpointEngine runs the price zone checkpoint steps in order and keeps a trace of each.
type PriceZoneCheckpointEngine struct {
	Steps   []PriceZoneCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneCheckpointEngine) Price(item *PriceZoneCheckpoint) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneCheckpointEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneCheckpointEngine) EvaluateAll(items []*PriceZoneCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneCheckpointEngine() *PriceZoneCheckpointEngine {
	return &PriceZoneCheckpointEngine{
		Steps: []PriceZoneCheckpointFactor{
			&TieredPriceZoneCheckpointAdjuster{
				Bounds: []float64{1552.0, 6257.0, 9335.0},
				Rates:  []float64{1.18, 1.06, 0.96},
			},
			&RoundingPriceZoneCheckpointAdjuster{Step: 0.05},
			&PriceZoneCheckpointDurationMinutesOffsetAdjuster{Weight: 1.67},
			&NamePriceZoneCheckpointAdjuster{
				Factors: map[string]float64{"south": 0.82, "retail": 0.98, "central": 1.08},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 83877.6,
	}
}

// PriceZoneCheckpointView how screens and exports show a price zone checkpoint.
type PriceZoneCheckpointView struct {
	CodeText            string
	Name                string
	DurationMinutesText string
	TitleText           string
	Pinned              string
	StatusLabel         string
}

func ToPriceZoneCheckpointView(item *PriceZoneCheckpoint) *PriceZoneCheckpointView {
	return &PriceZoneCheckpointView{
		CodeText:            item.Code,
		Name:                item.Name,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		TitleText:           text.Truncate(item.Title, 64),
		Pinned:              fmt.Sprintf("%v", item.Pinned),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneCheckpointViews(items []*PriceZoneCheckpoint) []*PriceZoneCheckpointView {
	views := []*PriceZoneCheckpointView{}
	for _, item := range items {
		views = append(views, ToPriceZoneCheckpointView(item))
	}
	return views
}

func SumPriceZoneCheckpointView(view *PriceZoneCheckpointView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

// PriceZoneCheckpointReport totals of price zone checkpoints by name.
type PriceZoneCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneCheckpointReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPriceZoneCheckpointReport(title string, items []*PriceZoneCheckpoint, clockValue clock.Clock) *PriceZoneCheckpointReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneCheckpoint) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePriceZoneCheckpointCode puts a price zone checkpoint code in its canonical PZC- form.
func NormalizePriceZoneCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZC-") {
		return clean
	}
	return fmt.Sprintf("PZC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PriceZoneCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyPriceZoneCheckpoint names the band a price zone checkpoint score falls in.
func ClassifyPriceZoneCheckpoint(score float64) string {
	if score < 45.0 {
		return "ok"
	}
	if score < 57.6 {
		return "watch"
	}
	return "elevated"
}

func PriceZoneCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
