// Package rollup holds the transfer rollup records of replenishment's transfer work, and the rules, stores,
// and calculations around them.
package rollup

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

// TransferRollupStatus where a transfer rollup is in its life cycle.
type TransferRollupStatus string

const (
	TransferRollupStatusNew     TransferRollupStatus = "new"
	TransferRollupStatusQueued  TransferRollupStatus = "queued"
	TransferRollupStatusRunning TransferRollupStatus = "running"
	TransferRollupStatusDone    TransferRollupStatus = "done"
	TransferRollupStatusFailed  TransferRollupStatus = "failed"
)

// TransferRollup is a transfer rollup. Its code is unique within a tenant.
type TransferRollup struct {
	Code      string
	Name      string
	Threshold float64
	ListPrice float64
	Unit      string
	StartsAt  int
	Limit     int
	EndsAt    int
	Segment   string
	Notes     string
	Status    TransferRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TransferRollup) IsTerminal() bool {
	switch tr.Status {
	case TransferRollupStatusFailed:
		return true
	}
	return false
}

func (tr *TransferRollup) CanMoveTo(next TransferRollupStatus) bool {
	switch tr.Status {
	case TransferRollupStatusNew:
		switch next {
		case TransferRollupStatusRunning:
			return true
		}
		return false
	case TransferRollupStatusQueued:
		switch next {
		case TransferRollupStatusRunning:
			return true
		}
		return false
	case TransferRollupStatusRunning:
		return next == TransferRollupStatusDone || next == TransferRollupStatusFailed
	case TransferRollupStatusDone:
		switch next {
		case TransferRollupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (tr *TransferRollup) MoveTo(next TransferRollupStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("transfer rollup %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	tr.StartsAt = int(time.Now().Unix())
	return nil
}

func (tr *TransferRollup) Label() string {
	return fmt.Sprintf("%v %v", "transfer rollup", tr.Code)
}

func (tr *TransferRollup) EffectiveTotal() float64 {
	return math.Round((float64(tr.Limit)-float64(tr.EndsAt))*100) / 100
}

func (tr *TransferRollup) Copy() *TransferRollup {
	return &TransferRollup{
		Code:      tr.Code,
		Name:      tr.Name,
		Threshold: tr.Threshold,
		ListPrice: tr.ListPrice,
		Unit:      tr.Unit,
		StartsAt:  tr.StartsAt,
		Limit:     tr.Limit,
		EndsAt:    tr.EndsAt,
		Segment:   tr.Segment,
		Notes:     tr.Notes,
		Status:    tr.Status,
	}
}

func (tr *TransferRollup) GroupKey() string {
	return text.Normalize(tr.Unit)
}

// NewTransferRollup starts a transfer rollup in status new.
func NewTransferRollup(code string, name string) *TransferRollup {
	return &TransferRollup{
		Code:      code,
		Name:      name,
		Threshold: 0.0,
		ListPrice: 0.0,
		Unit:      "",
		StartsAt:  0,
		Limit:     0,
		EndsAt:    0,
		Segment:   "",
		Notes:     "",
		Status:    TransferRollupStatusNew,
	}
}

// TransferRollupRule is a rule a transfer rollup must pass. Check returns its problems, or none.
type TransferRollupRule interface {
	Check(item *TransferRollup) []string
}

type TransferRollupAllowedUnitRule struct {
	Allowed []string
}

var _ TransferRollupRule = (*TransferRollupAllowedUnitRule)(nil)

func (traur *TransferRollupAllowedUnitRule) Check(item *TransferRollup) []string {
	if len(traur.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(traur.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is too long", item.Unit)}
	}
	return []string{}
}

type TransferRollupCodeLengthRule struct {
	MaxLength int
}

var _ TransferRollupRule = (*TransferRollupCodeLengthRule)(nil)

func (trclr *TransferRollupCodeLengthRule) Check(item *TransferRollup) []string {
	size := len(item.Code)
	if size > trclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trclr.MaxLength)}
	}
	return []string{}
}

type TransferRollupRequiredSegmentRule struct {
	Message string
}

var _ TransferRollupRule = (*TransferRollupRequiredSegmentRule)(nil)

func (trrsr *TransferRollupRequiredSegmentRule) Check(item *TransferRollup) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{trrsr.Message}
	}
	return []string{}
}

// TransferRollupValidator runs every rule of a transfer rollup.
type TransferRollupValidator struct {
	Rules []TransferRollupRule
}

func (trv *TransferRollupValidator) Validate(item *TransferRollup) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (trv *TransferRollupValidator) RequireValid(item *TransferRollup) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TransferRollupValidator) ValidateAll(items []*TransferRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferRollupValidator() *TransferRollupValidator {
	return &TransferRollupValidator{
		Rules: []TransferRollupRule{
			&TransferRollupAllowedUnitRule{Allowed: []string{"lenient"}},
			&TransferRollupCodeLengthRule{MaxLength: 1000},
			&TransferRollupRequiredSegmentRule{Message: "transfer rollup needs an entry"},
		},
	}
}

// TransferRollupModifier is one step of the transfer rollup calculation.
type TransferRollupModifier interface {
	Describe() string
	Adjust(item *TransferRollup, value float64) float64
}

type FlaggedTransferRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferRollupModifier = (*FlaggedTransferRollupAdjuster)(nil)

func (f *FlaggedTransferRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentTransferRollupAdjuster struct {
	Percent float64
}

var _ TransferRollupModifier = (*PercentTransferRollupAdjuster)(nil)

func (p *PercentTransferRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredTransferRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferRollupModifier = (*TieredTransferRollupAdjuster)(nil)

func (ttra *TieredTransferRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttra.Bounds))
}

func (ttra *TieredTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	for index := range len(ttra.Bounds) {
		if value <= ttra.Bounds[index] && index < len(ttra.Rates) {
			return value * ttra.Rates[index]
		}
	}
	return value
}

type RoundingTransferRollupAdjuster struct {
	Step float64
}

var _ TransferRollupModifier = (*RoundingTransferRollupAdjuster)(nil)

func (r *RoundingTransferRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapTransferRollupAdjuster struct {
	Cap float64
}

var _ TransferRollupModifier = (*CapTransferRollupAdjuster)(nil)

func (c *CapTransferRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	return min(value, c.Cap)
}

type UnitTransferRollupAdjuster struct {
	Factors map[string]float64
}

var _ TransferRollupModifier = (*UnitTransferRollupAdjuster)(nil)

func (u *UnitTransferRollupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitTransferRollupAdjuster) Adjust(item *TransferRollup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TransferRollupEngine runs the transfer rollup steps in order and keeps a trace of each.
type TransferRollupEngine struct {
	Steps   []TransferRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tre *TransferRollupEngine) Evaluate(item *TransferRollup) float64 {
	current := item.EffectiveTotal()
	tre.Trace = []string{}
	for index := range len(tre.Steps) {
		step := tre.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tre.Trace = append(tre.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tre.Floor {
		return tre.Floor
	}
	if current > tre.Ceiling {
		return tre.Ceiling
	}
	return current
}

func (tre *TransferRollupEngine) Explain() string {
	return strings.Join(tre.Trace, "\n")
}

func (tre *TransferRollupEngine) EvaluateAll(items []*TransferRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tre.Evaluate(item)
	}
	return results
}

func DefaultTransferRollupEngine(flagsValue *flags.Registry) *TransferRollupEngine {
	return &TransferRollupEngine{
		Steps: []TransferRollupModifier{
			&FlaggedTransferRollupAdjuster{Flags: flagsValue, Flag: "transfer-rollup-tiered", Percent: 9.9},
			&PercentTransferRollupAdjuster{Percent: 1.8},
			&TieredTransferRollupAdjuster{
				Bounds: []float64{6743.0, 7318.0, 9523.0},
				Rates:  []float64{0.99, 0.92, 0.81},
			},
			&RoundingTransferRollupAdjuster{Step: 1.0},
			&CapTransferRollupAdjuster{Cap: 25823.0},
			&UnitTransferRollupAdjuster{Factors: map[string]float64{"central": 0.91}},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 11190.4,
	}
}

// TransferRollupReport totals of transfer rollups by unit.
type TransferRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TransferRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TransferRollupReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(trr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferRollupReport(title string, items []*TransferRollup, clockValue clock.Clock) *TransferRollupReport {
	groups := collections.GroupBy(items, func(entry *TransferRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferRollup) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func TransferRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeTransferRollupCode puts a transfer rollup code in its canonical TR- form.
func NormalizeTransferRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TR-") {
		return clean
	}
	return fmt.Sprintf("TR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
