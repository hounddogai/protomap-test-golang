// Package manifest holds the weighted accrual manifest records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedAccrualManifestStatus where a weighted accrual manifest is in its life cycle.
type WeightedAccrualManifestStatus string

const (
	WeightedAccrualManifestStatusRequested WeightedAccrualManifestStatus = "requested"
	WeightedAccrualManifestStatusGranted   WeightedAccrualManifestStatus = "granted"
	WeightedAccrualManifestStatusRevoked   WeightedAccrualManifestStatus = "revoked"
	WeightedAccrualManifestStatusExpired   WeightedAccrualManifestStatus = "expired"
)

// WeightedAccrualManifest is one weighted accrual manifest, with what the planners need to act on it.
type WeightedAccrualManifest struct {
	Code         string
	Name         string
	GraceDays    int
	VendorID     string
	ListPrice    float64
	ContactEmail string
	Country      string
	Archived     bool
	StartsAt     int
	Cost         float64
	Status       WeightedAccrualManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAccrualManifest) IsTerminal() bool {
	switch w.Status {
	case WeightedAccrualManifestStatusExpired:
		return true
	}
	return false
}

func (w *WeightedAccrualManifest) CanMoveTo(next WeightedAccrualManifestStatus) bool {
	switch w.Status {
	case WeightedAccrualManifestStatusRequested:
		switch next {
		case WeightedAccrualManifestStatusExpired:
			return true
		}
		return false
	case WeightedAccrualManifestStatusGranted:
		switch next {
		case WeightedAccrualManifestStatusRevoked, WeightedAccrualManifestStatusExpired:
			return true
		}
		return false
	case WeightedAccrualManifestStatusRevoked:
		switch next {
		case WeightedAccrualManifestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedAccrualManifest) MoveTo(next WeightedAccrualManifestStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted accrual manifest %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedAccrualManifest) Label() string {
	return fmt.Sprintf("%v %v", "weighted accrual manifest", w.Code)
}

func (w *WeightedAccrualManifest) AdjustedTotal() float64 {
	return math.Round((w.Cost-float64(w.GraceDays))*100) / 100
}

func (w *WeightedAccrualManifest) Copy() *WeightedAccrualManifest {
	return &WeightedAccrualManifest{
		Code:         w.Code,
		Name:         w.Name,
		GraceDays:    w.GraceDays,
		VendorID:     w.VendorID,
		ListPrice:    w.ListPrice,
		ContactEmail: w.ContactEmail,
		Country:      w.Country,
		Archived:     w.Archived,
		StartsAt:     w.StartsAt,
		Cost:         w.Cost,
		Status:       w.Status,
	}
}

func (w *WeightedAccrualManifest) GroupKey() string {
	return text.Normalize(w.Country)
}

// NewWeightedAccrualManifest starts a weighted accrual manifest in status requested.
func NewWeightedAccrualManifest(code string, name string) *WeightedAccrualManifest {
	return &WeightedAccrualManifest{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		VendorID:     "",
		ListPrice:    0.0,
		ContactEmail: "",
		Country:      "",
		Archived:     false,
		StartsAt:     0,
		Cost:         0.0,
		Status:       WeightedAccrualManifestStatusRequested,
	}
}

// WeightedAccrualManifestRule is a rule a weighted accrual manifest must pass. Check returns its problems, or
// none.
type WeightedAccrualManifestRule interface {
	Check(item *WeightedAccrualManifest) []string
}

type WeightedAccrualManifestStartsAtRangeRule struct {
	Min int
	Max int
}

var _ WeightedAccrualManifestRule = (*WeightedAccrualManifestStartsAtRangeRule)(nil)

func (w *WeightedAccrualManifestStartsAtRangeRule) Check(item *WeightedAccrualManifest) []string {
	value := item.StartsAt
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedAccrualManifestVendorIDLengthRule struct {
	MaxLength int
}

var _ WeightedAccrualManifestRule = (*WeightedAccrualManifestVendorIDLengthRule)(nil)

func (w *WeightedAccrualManifestVendorIDLengthRule) Check(item *WeightedAccrualManifest) []string {
	size := len(item.VendorID)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedAccrualManifestContactEmailLengthRule struct {
	MaxLength int
}

var _ WeightedAccrualManifestRule = (*WeightedAccrualManifestContactEmailLengthRule)(nil)

func (w *WeightedAccrualManifestContactEmailLengthRule) Check(item *WeightedAccrualManifest) []string {
	size := len(item.ContactEmail)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedAccrualManifestValidator runs every rule of a weighted accrual manifest.
type WeightedAccrualManifestValidator struct {
	Rules []WeightedAccrualManifestRule
}

func (w *WeightedAccrualManifestValidator) Validate(item *WeightedAccrualManifest) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedAccrualManifestValidator) RequireValid(item *WeightedAccrualManifest) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedAccrualManifestValidator) ValidateAll(items []*WeightedAccrualManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedAccrualManifestValidator() *WeightedAccrualManifestValidator {
	return &WeightedAccrualManifestValidator{
		Rules: []WeightedAccrualManifestRule{
			&WeightedAccrualManifestStartsAtRangeRule{Min: 1000, Max: 3600},
			&WeightedAccrualManifestVendorIDLengthRule{MaxLength: 255},
			&WeightedAccrualManifestContactEmailLengthRule{MaxLength: 64},
		},
	}
}

// WeightedAccrualManifestFactor is one step of the weighted accrual manifest calculation.
type WeightedAccrualManifestFactor interface {
	Describe() string
	Adjust(item *WeightedAccrualManifest, value float64) float64
}

type FlaggedWeightedAccrualManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedAccrualManifestFactor = (*FlaggedWeightedAccrualManifestAdjuster)(nil)

func (f *FlaggedWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumWeightedAccrualManifestAdjuster struct {
	Minimum float64
}

var _ WeightedAccrualManifestFactor = (*MinimumWeightedAccrualManifestAdjuster)(nil)

func (m *MinimumWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapWeightedAccrualManifestAdjuster struct {
	Cap float64
}

var _ WeightedAccrualManifestFactor = (*CapWeightedAccrualManifestAdjuster)(nil)

func (c *CapWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWeightedAccrualManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedAccrualManifestFactor = (*TieredWeightedAccrualManifestAdjuster)(nil)

func (twama *TieredWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twama.Bounds))
}

func (twama *TieredWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	for index := range len(twama.Bounds) {
		if value <= twama.Bounds[index] && index < len(twama.Rates) {
			return value * twama.Rates[index]
		}
	}
	return value
}

type PercentWeightedAccrualManifestAdjuster struct {
	Percent float64
}

var _ WeightedAccrualManifestFactor = (*PercentWeightedAccrualManifestAdjuster)(nil)

func (p *PercentWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedAccrualManifestAdjuster struct {
	Step float64
}

var _ WeightedAccrualManifestFactor = (*RoundingWeightedAccrualManifestAdjuster)(nil)

func (r *RoundingWeightedAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedAccrualManifestAdjuster) Adjust(item *WeightedAccrualManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedAccrualManifestEngine runs the weighted accrual manifest steps in order and keeps a trace of each.
type WeightedAccrualManifestEngine struct {
	Steps   []WeightedAccrualManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedAccrualManifestEngine) Evaluate(item *WeightedAccrualManifest) float64 {
	current := item.AdjustedTotal()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedAccrualManifestEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedAccrualManifestEngine) EvaluateAll(items []*WeightedAccrualManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedAccrualManifestEngine(flagsValue *flags.Registry) *WeightedAccrualManifestEngine {
	return &WeightedAccrualManifestEngine{
		Steps: []WeightedAccrualManifestFactor{
			&FlaggedWeightedAccrualManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-accrual-manifest-global",
				Percent: 4.3,
			},
			&MinimumWeightedAccrualManifestAdjuster{Minimum: 23.3},
			&CapWeightedAccrualManifestAdjuster{Cap: 641.0},
			&TieredWeightedAccrualManifestAdjuster{
				Bounds: []float64{1027.0, 2889.0, 4119.0, 5268.0},
				Rates:  []float64{1.07, 1.04, 1.15, 0.92},
			},
			&PercentWeightedAccrualManifestAdjuster{Percent: 16.2},
			&RoundingWeightedAccrualManifestAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 38011.9,
	}
}

// WeightedAccrualManifestReport totals of weighted accrual manifests by country.
type WeightedAccrualManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedAccrualManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedAccrualManifestReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedAccrualManifestReport(title string, items []*WeightedAccrualManifest, clockValue clock.Clock) *WeightedAccrualManifestReport {
	groups := collections.GroupBy(items, func(entry *WeightedAccrualManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedAccrualManifest) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedAccrualManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func WeightedAccrualManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// WeightedAccrualManifestBudgetFit counts how many amounts fit in a budget of 33733.0, in order.
func WeightedAccrualManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33733.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWeightedAccrualManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyWeightedAccrualManifest names the band a weighted accrual manifest score falls in.
func ClassifyWeightedAccrualManifest(score float64) string {
	if score < 1.8 {
		return "elevated"
	}
	if score < 8.9 {
		return "medium"
	}
	if score < 52.1 {
		return "low"
	}
	if score < 73.5 {
		return "ok"
	}
	return "high"
}
