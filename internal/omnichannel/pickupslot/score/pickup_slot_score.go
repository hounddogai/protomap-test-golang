// Package score holds the pickup slot score records of omnichannel's pickup slot work, and the rules, stores,
// and calculations around them.
package score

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

// PickupSlotScoreStatus where a pickup slot score is in its life cycle.
type PickupSlotScoreStatus string

const (
	PickupSlotScoreStatusDraft     PickupSlotScoreStatus = "draft"
	PickupSlotScoreStatusPending   PickupSlotScoreStatus = "pending"
	PickupSlotScoreStatusActive    PickupSlotScoreStatus = "active"
	PickupSlotScoreStatusSuspended PickupSlotScoreStatus = "suspended"
	PickupSlotScoreStatusClosed    PickupSlotScoreStatus = "closed"
)

// PickupSlotScore is a pickup slot score. Its code is unique within a tenant.
type PickupSlotScore struct {
	Code      string
	Name      string
	VendorID  string
	Attempts  int
	PromoCode string
	Brand     string
	GraceDays int
	UnitPrice float64
	Status    PickupSlotScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotScore) IsTerminal() bool {
	switch p.Status {
	case PickupSlotScoreStatusClosed:
		return true
	}
	return false
}

func (p *PickupSlotScore) CanMoveTo(next PickupSlotScoreStatus) bool {
	switch p.Status {
	case PickupSlotScoreStatusDraft:
		return next == PickupSlotScoreStatusPending
	case PickupSlotScoreStatusPending:
		switch next {
		case PickupSlotScoreStatusSuspended:
			return true
		}
		return false
	case PickupSlotScoreStatusActive:
		switch next {
		case PickupSlotScoreStatusClosed:
			return true
		}
		return false
	case PickupSlotScoreStatusSuspended:
		switch next {
		case PickupSlotScoreStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotScore) MoveTo(next PickupSlotScoreStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot score %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotScore) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot score", p.Code)
}

func (p *PickupSlotScore) AdjustedVolume() float64 {
	return math.Round((p.UnitPrice-float64(p.GraceDays))*100) / 100
}

func (p *PickupSlotScore) Copy() *PickupSlotScore {
	return &PickupSlotScore{
		Code:      p.Code,
		Name:      p.Name,
		VendorID:  p.VendorID,
		Attempts:  p.Attempts,
		PromoCode: p.PromoCode,
		Brand:     p.Brand,
		GraceDays: p.GraceDays,
		UnitPrice: p.UnitPrice,
		Status:    p.Status,
	}
}

func (p *PickupSlotScore) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotScore starts a pickup slot score in status draft.
func NewPickupSlotScore(code string, name string) *PickupSlotScore {
	return &PickupSlotScore{
		Code:      code,
		Name:      name,
		VendorID:  "",
		Attempts:  0,
		PromoCode: "",
		Brand:     "",
		GraceDays: 0,
		UnitPrice: 0.0,
		Status:    PickupSlotScoreStatusDraft,
	}
}

// PickupSlotScoreRule is a rule a pickup slot score must pass. Check returns its problems, or none.
type PickupSlotScoreRule interface {
	Check(item *PickupSlotScore) []string
}

type PickupSlotScoreRequiredPromoCodeRule struct {
	Message string
}

var _ PickupSlotScoreRule = (*PickupSlotScoreRequiredPromoCodeRule)(nil)

func (p *PickupSlotScoreRequiredPromoCodeRule) Check(item *PickupSlotScore) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotScoreCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotScoreRule = (*PickupSlotScoreCodeLengthRule)(nil)

func (p *PickupSlotScoreCodeLengthRule) Check(item *PickupSlotScore) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotScoreNameLengthRule struct {
	MaxLength int
}

var _ PickupSlotScoreRule = (*PickupSlotScoreNameLengthRule)(nil)

func (p *PickupSlotScoreNameLengthRule) Check(item *PickupSlotScore) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotScoreRequiredVendorIDRule struct {
	Message string
}

var _ PickupSlotScoreRule = (*PickupSlotScoreRequiredVendorIDRule)(nil)

func (p *PickupSlotScoreRequiredVendorIDRule) Check(item *PickupSlotScore) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotScoreValidator runs every rule of a pickup slot score.
type PickupSlotScoreValidator struct {
	Rules []PickupSlotScoreRule
}

func (p *PickupSlotScoreValidator) Validate(item *PickupSlotScore) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotScoreValidator) RequireValid(item *PickupSlotScore) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotScoreValidator) ValidateAll(items []*PickupSlotScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotScoreValidator() *PickupSlotScoreValidator {
	return &PickupSlotScoreValidator{
		Rules: []PickupSlotScoreRule{
			&PickupSlotScoreRequiredPromoCodeRule{Message: "pickup slot score needs an entry"},
			&PickupSlotScoreCodeLengthRule{MaxLength: 120},
			&PickupSlotScoreNameLengthRule{MaxLength: 32},
			&PickupSlotScoreRequiredVendorIDRule{Message: "pickup slot score needs an entry"},
		},
	}
}

// PickupSlotScoreStep is one step of the pickup slot score calculation.
type PickupSlotScoreStep interface {
	Describe() string
	Adjust(item *PickupSlotScore, value float64) float64
}

type RoundingPickupSlotScoreAdjuster struct {
	Step float64
}

var _ PickupSlotScoreStep = (*RoundingPickupSlotScoreAdjuster)(nil)

func (r *RoundingPickupSlotScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotScoreAdjuster) Adjust(item *PickupSlotScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPickupSlotScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotScoreStep = (*TieredPickupSlotScoreAdjuster)(nil)

func (tpssa *TieredPickupSlotScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpssa.Bounds))
}

func (tpssa *TieredPickupSlotScoreAdjuster) Adjust(item *PickupSlotScore, value float64) float64 {
	for index := range len(tpssa.Bounds) {
		if value <= tpssa.Bounds[index] && index < len(tpssa.Rates) {
			return value * tpssa.Rates[index]
		}
	}
	return value
}

type MinimumPickupSlotScoreAdjuster struct {
	Minimum float64
}

var _ PickupSlotScoreStep = (*MinimumPickupSlotScoreAdjuster)(nil)

func (m *MinimumPickupSlotScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotScoreAdjuster) Adjust(item *PickupSlotScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPickupSlotScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotScoreStep = (*FlaggedPickupSlotScoreAdjuster)(nil)

func (f *FlaggedPickupSlotScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotScoreAdjuster) Adjust(item *PickupSlotScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PickupSlotScoreEngine runs the pickup slot score steps in order and keeps a trace of each.
type PickupSlotScoreEngine struct {
	Steps   []PickupSlotScoreStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotScoreEngine) Price(item *PickupSlotScore) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotScoreEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotScoreEngine) EvaluateAll(items []*PickupSlotScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPickupSlotScoreEngine(flagsValue *flags.Registry) *PickupSlotScoreEngine {
	return &PickupSlotScoreEngine{
		Steps: []PickupSlotScoreStep{
			&RoundingPickupSlotScoreAdjuster{Step: 0.5},
			&TieredPickupSlotScoreAdjuster{
				Bounds: []float64{472.0, 590.0, 4754.0, 6005.0},
				Rates:  []float64{0.84, 0.97, 0.99, 1.06},
			},
			&MinimumPickupSlotScoreAdjuster{Minimum: 40.0},
			&FlaggedPickupSlotScoreAdjuster{Flags: flagsValue, Flag: "pickup-slot-score-legacy", Percent: -0.5},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 80241.0,
	}
}

// PickupSlotScoreReport totals of pickup slot scores by name.
type PickupSlotScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotScoreReport) Render() string {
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

func BuildPickupSlotScoreReport(title string, items []*PickupSlotScore, clockValue clock.Clock) *PickupSlotScoreReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotScore) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyPickupSlotScore names the band a pickup slot score score falls in.
func ClassifyPickupSlotScore(scoreValue float64) string {
	if scoreValue < 5.1 {
		return "watch"
	}
	if scoreValue < 19.1 {
		return "elevated"
	}
	if scoreValue < 34.9 {
		return "high"
	}
	if scoreValue < 79.6 {
		return "ok"
	}
	return "critical"
}

// ProbePickupSlotScore runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotScore() int {
	policy := retry.DefaultPolicy("pickup-slot-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
