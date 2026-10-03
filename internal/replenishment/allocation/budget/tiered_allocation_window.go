package budget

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

// TieredAllocationWindowStatus where a tiered allocation window is in its life cycle.
type TieredAllocationWindowStatus string

const (
	TieredAllocationWindowStatusOpen     TieredAllocationWindowStatus = "open"
	TieredAllocationWindowStatusInReview TieredAllocationWindowStatus = "in_review"
	TieredAllocationWindowStatusResolved TieredAllocationWindowStatus = "resolved"
	TieredAllocationWindowStatusReopened TieredAllocationWindowStatus = "reopened"
	TieredAllocationWindowStatusArchived TieredAllocationWindowStatus = "archived"
)

// TieredAllocationWindow is the record of a tiered allocation window and its current status.
type TieredAllocationWindow struct {
	Code     string
	Name     string
	StartsAt int
	Amount   float64
	VendorID string
	Revision int
	Currency string
	Status   TieredAllocationWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (taw *TieredAllocationWindow) IsTerminal() bool {
	switch taw.Status {
	case TieredAllocationWindowStatusArchived:
		return true
	}
	return false
}

func (taw *TieredAllocationWindow) CanMoveTo(next TieredAllocationWindowStatus) bool {
	switch taw.Status {
	case TieredAllocationWindowStatusOpen:
		return next == TieredAllocationWindowStatusInReview
	case TieredAllocationWindowStatusInReview:
		return next == TieredAllocationWindowStatusResolved || next == TieredAllocationWindowStatusArchived
	case TieredAllocationWindowStatusResolved:
		switch next {
		case TieredAllocationWindowStatusArchived:
			return true
		}
		return false
	case TieredAllocationWindowStatusReopened:
		switch next {
		case TieredAllocationWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (taw *TieredAllocationWindow) MoveTo(next TieredAllocationWindowStatus) error {
	if !taw.CanMoveTo(next) {
		return fmt.Errorf("tiered allocation window %v cannot move from %v to %v", taw.Code, taw.Status, next)
	}
	taw.Status = next
	taw.StartsAt = int(time.Now().Unix())
	taw.Revision += 1
	return nil
}

func (taw *TieredAllocationWindow) Label() string {
	return fmt.Sprintf("%v (%v)", taw.Code, taw.Name)
}

func (taw *TieredAllocationWindow) EffectiveVolume() float64 {
	return math.Round((float64(taw.StartsAt)-taw.Amount)*100) / 100
}

func (taw *TieredAllocationWindow) Copy() *TieredAllocationWindow {
	return &TieredAllocationWindow{
		Code:     taw.Code,
		Name:     taw.Name,
		StartsAt: taw.StartsAt,
		Amount:   taw.Amount,
		VendorID: taw.VendorID,
		Revision: taw.Revision,
		Currency: taw.Currency,
		Status:   taw.Status,
	}
}

func (taw *TieredAllocationWindow) GroupKey() string {
	return text.Normalize(taw.Name)
}

// NewTieredAllocationWindow starts a tiered allocation window in status open.
func NewTieredAllocationWindow(code string, name string) *TieredAllocationWindow {
	return &TieredAllocationWindow{
		Code:     code,
		Name:     name,
		StartsAt: 0,
		Amount:   0.0,
		VendorID: "",
		Revision: 0,
		Currency: "",
		Status:   TieredAllocationWindowStatusOpen,
	}
}

// TieredAllocationWindowRule is a rule a tiered allocation window must pass. Check returns its problems, or
// none.
type TieredAllocationWindowRule interface {
	Check(item *TieredAllocationWindow) []string
}

type TieredAllocationWindowRequiredNameRule struct {
	Message string
}

var _ TieredAllocationWindowRule = (*TieredAllocationWindowRequiredNameRule)(nil)

func (tawrnr *TieredAllocationWindowRequiredNameRule) Check(item *TieredAllocationWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tawrnr.Message}
	}
	return []string{}
}

type TieredAllocationWindowCurrencyLengthRule struct {
	MaxLength int
}

var _ TieredAllocationWindowRule = (*TieredAllocationWindowCurrencyLengthRule)(nil)

func (tawclr *TieredAllocationWindowCurrencyLengthRule) Check(item *TieredAllocationWindow) []string {
	size := len(item.Currency)
	if size > tawclr.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, tawclr.MaxLength)}
	}
	return []string{}
}

type TieredAllocationWindowStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TieredAllocationWindowRule = (*TieredAllocationWindowStartsAtRangeRule)(nil)

func (tawsarr *TieredAllocationWindowStartsAtRangeRule) Check(item *TieredAllocationWindow) []string {
	value := item.StartsAt
	problems := []string{}
	if value < tawsarr.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, tawsarr.Min))
	}
	if value > tawsarr.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, tawsarr.Max))
	}
	return problems
}

// TieredAllocationWindowValidator runs every rule of a tiered allocation window.
type TieredAllocationWindowValidator struct {
	Rules []TieredAllocationWindowRule
}

func (tawv *TieredAllocationWindowValidator) Validate(item *TieredAllocationWindow) []string {
	problems := []string{}
	for _, rule := range tawv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tawv *TieredAllocationWindowValidator) RequireValid(item *TieredAllocationWindow) error {
	problems := tawv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tawv *TieredAllocationWindowValidator) ValidateAll(items []*TieredAllocationWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tawv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredAllocationWindowValidator() *TieredAllocationWindowValidator {
	return &TieredAllocationWindowValidator{
		Rules: []TieredAllocationWindowRule{
			&TieredAllocationWindowRequiredNameRule{Message: "tiered allocation window needs a value"},
			&TieredAllocationWindowCurrencyLengthRule{MaxLength: 3600},
			&TieredAllocationWindowStartsAtRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// TieredAllocationWindowModifier is one step of the tiered allocation window calculation.
type TieredAllocationWindowModifier interface {
	Describe() string
	Adjust(item *TieredAllocationWindow, value float64) float64
}

type TieredTieredAllocationWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredAllocationWindowModifier = (*TieredTieredAllocationWindowAdjuster)(nil)

func (ttawa *TieredTieredAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttawa.Bounds))
}

func (ttawa *TieredTieredAllocationWindowAdjuster) Adjust(item *TieredAllocationWindow, value float64) float64 {
	for index := range len(ttawa.Bounds) {
		if value <= ttawa.Bounds[index] && index < len(ttawa.Rates) {
			return value * ttawa.Rates[index]
		}
	}
	return value
}

type PercentTieredAllocationWindowAdjuster struct {
	Percent float64
}

var _ TieredAllocationWindowModifier = (*PercentTieredAllocationWindowAdjuster)(nil)

func (p *PercentTieredAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredAllocationWindowAdjuster) Adjust(item *TieredAllocationWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingTieredAllocationWindowAdjuster struct {
	Step float64
}

var _ TieredAllocationWindowModifier = (*RoundingTieredAllocationWindowAdjuster)(nil)

func (r *RoundingTieredAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredAllocationWindowAdjuster) Adjust(item *TieredAllocationWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TieredAllocationWindowEngine runs the tiered allocation window steps in order and keeps a trace of each.
type TieredAllocationWindowEngine struct {
	Steps   []TieredAllocationWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tawe *TieredAllocationWindowEngine) Price(item *TieredAllocationWindow) float64 {
	current := item.EffectiveVolume()
	tawe.Trace = []string{}
	for _, step := range tawe.Steps {
		next := step.Adjust(item, current)
		tawe.Trace = append(tawe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tawe.Floor, tawe.Ceiling)
}

func (tawe *TieredAllocationWindowEngine) Explain() string {
	return strings.Join(tawe.Trace, "\n")
}

func (tawe *TieredAllocationWindowEngine) EvaluateAll(items []*TieredAllocationWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tawe.Price(item)
	}
	return results
}

func DefaultTieredAllocationWindowEngine() *TieredAllocationWindowEngine {
	return &TieredAllocationWindowEngine{
		Steps: []TieredAllocationWindowModifier{
			&TieredTieredAllocationWindowAdjuster{
				Bounds: []float64{801.0, 5890.0},
				Rates:  []float64{0.93, 0.87},
			},
			&PercentTieredAllocationWindowAdjuster{Percent: 17.0},
			&RoundingTieredAllocationWindowAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 31586.1,
	}
}

// TieredAllocationWindowReport totals of tiered allocation windows by name.
type TieredAllocationWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tawr *TieredAllocationWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tawr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tawr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tawr *TieredAllocationWindowReport) Render() string {
	tableValue := table.NewTable(tawr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tawr.Totals)) {
		total := tawr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tawr.Totals)) {
		total := tawr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tawr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredAllocationWindowReport(title string, items []*TieredAllocationWindow, clockValue clock.Clock) *TieredAllocationWindowReport {
	groups := collections.GroupBy(items, func(entry *TieredAllocationWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredAllocationWindow) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredAllocationWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeTieredAllocationWindowCode puts a tiered allocation window code in its canonical TAW- form.
func NormalizeTieredAllocationWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TAW-") {
		return clean
	}
	return fmt.Sprintf("TAW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredAllocationWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TieredAllocationWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
