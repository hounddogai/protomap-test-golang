// Package snapshot holds the fee snapshot records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package snapshot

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

// FeeSnapshotStatus where a fee snapshot is in its life cycle.
type FeeSnapshotStatus string

const (
	FeeSnapshotStatusNew     FeeSnapshotStatus = "new"
	FeeSnapshotStatusQueued  FeeSnapshotStatus = "queued"
	FeeSnapshotStatusRunning FeeSnapshotStatus = "running"
	FeeSnapshotStatusDone    FeeSnapshotStatus = "done"
	FeeSnapshotStatusFailed  FeeSnapshotStatus = "failed"
)

// FeeSnapshot is a fee snapshot. Its code is unique within a tenant.
type FeeSnapshot struct {
	Code      string
	Label     string
	Revision  int
	Source    string
	GraceDays int
	Region    string
	StartsAt  int
	Version   int
	Cost      float64
	Status    FeeSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeSnapshot) IsTerminal() bool {
	switch f.Status {
	case FeeSnapshotStatusFailed:
		return true
	}
	return false
}

func (f *FeeSnapshot) CanMoveTo(next FeeSnapshotStatus) bool {
	switch f.Status {
	case FeeSnapshotStatusNew:
		return next == FeeSnapshotStatusFailed
	case FeeSnapshotStatusQueued:
		return next == FeeSnapshotStatusDone
	case FeeSnapshotStatusRunning:
		return next == FeeSnapshotStatusDone || next == FeeSnapshotStatusFailed
	case FeeSnapshotStatusDone:
		return next == FeeSnapshotStatusFailed
	}
	return false
}

func (f *FeeSnapshot) MoveTo(next FeeSnapshotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee snapshot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FeeSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FeeSnapshot) EffectiveVolume() float64 {
	return math.Round(float64(f.Version)*f.Cost*100) / 100
}

func (f *FeeSnapshot) Copy() *FeeSnapshot {
	return &FeeSnapshot{
		Code:      f.Code,
		Label:     f.Label,
		Revision:  f.Revision,
		Source:    f.Source,
		GraceDays: f.GraceDays,
		Region:    f.Region,
		StartsAt:  f.StartsAt,
		Version:   f.Version,
		Cost:      f.Cost,
		Status:    f.Status,
	}
}

func (f *FeeSnapshot) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFeeSnapshot starts a fee snapshot in status new.
func NewFeeSnapshot(code string, label string) *FeeSnapshot {
	return &FeeSnapshot{
		Code:      code,
		Label:     label,
		Revision:  0,
		Source:    "",
		GraceDays: 0,
		Region:    "",
		StartsAt:  0,
		Version:   0,
		Cost:      0.0,
		Status:    FeeSnapshotStatusNew,
	}
}

// FeeSnapshotRule is a rule a fee snapshot must pass. Check returns its problems, or none.
type FeeSnapshotRule interface {
	Check(item *FeeSnapshot) []string
}

type FeeSnapshotCodePrefixRule struct {
	Prefix string
}

var _ FeeSnapshotRule = (*FeeSnapshotCodePrefixRule)(nil)

func (f *FeeSnapshotCodePrefixRule) Check(item *FeeSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeSnapshotRequiredLabelRule struct {
	Message string
}

var _ FeeSnapshotRule = (*FeeSnapshotRequiredLabelRule)(nil)

func (f *FeeSnapshotRequiredLabelRule) Check(item *FeeSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeSnapshotRequiredCodeRule struct {
	Message string
}

var _ FeeSnapshotRule = (*FeeSnapshotRequiredCodeRule)(nil)

func (f *FeeSnapshotRequiredCodeRule) Check(item *FeeSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeSnapshotVersionRangeRule struct {
	Min int
	Max int
}

var _ FeeSnapshotRule = (*FeeSnapshotVersionRangeRule)(nil)

func (f *FeeSnapshotVersionRangeRule) Check(item *FeeSnapshot) []string {
	value := item.Version
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeSnapshotAllowedCodeRule struct {
	Allowed []string
}

var _ FeeSnapshotRule = (*FeeSnapshotAllowedCodeRule)(nil)

func (f *FeeSnapshotAllowedCodeRule) Check(item *FeeSnapshot) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// FeeSnapshotValidator runs every rule of a fee snapshot.
type FeeSnapshotValidator struct {
	Rules []FeeSnapshotRule
}

func (f *FeeSnapshotValidator) Validate(item *FeeSnapshot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeSnapshotValidator) RequireValid(item *FeeSnapshot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeSnapshotValidator) ValidateAll(items []*FeeSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeSnapshotValidator() *FeeSnapshotValidator {
	return &FeeSnapshotValidator{
		Rules: []FeeSnapshotRule{
			&FeeSnapshotCodePrefixRule{Prefix: "Q"},
			&FeeSnapshotRequiredLabelRule{Message: "fee snapshot needs a value"},
			&FeeSnapshotRequiredCodeRule{Message: "fee snapshot needs this field"},
			&FeeSnapshotVersionRangeRule{Min: 32, Max: 64},
			&FeeSnapshotAllowedCodeRule{Allowed: []string{"weighted", "weighted", "fallback"}},
		},
	}
}

// FeeSnapshotStep is one step of the fee snapshot calculation.
type FeeSnapshotStep interface {
	Describe() string
	Adjust(item *FeeSnapshot, value float64) float64
}

type RoundingFeeSnapshotAdjuster struct {
	Step float64
}

var _ FeeSnapshotStep = (*RoundingFeeSnapshotAdjuster)(nil)

func (r *RoundingFeeSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFeeSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeSnapshotStep = (*FlaggedFeeSnapshotAdjuster)(nil)

func (f *FlaggedFeeSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumFeeSnapshotAdjuster struct {
	Minimum float64
}

var _ FeeSnapshotStep = (*MinimumFeeSnapshotAdjuster)(nil)

func (m *MinimumFeeSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFeeSnapshotAdjuster struct {
	Cap float64
}

var _ FeeSnapshotStep = (*CapFeeSnapshotAdjuster)(nil)

func (c *CapFeeSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFeeSnapshotAdjuster struct {
	Percent float64
}

var _ FeeSnapshotStep = (*PercentFeeSnapshotAdjuster)(nil)

func (p *PercentFeeSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceFeeSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ FeeSnapshotStep = (*SourceFeeSnapshotAdjuster)(nil)

func (s *SourceFeeSnapshotAdjuster) Describe() string {
	return "by source"
}

func (s *SourceFeeSnapshotAdjuster) Adjust(item *FeeSnapshot, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FeeSnapshotEngine runs the fee snapshot steps in order and keeps a trace of each.
type FeeSnapshotEngine struct {
	Steps   []FeeSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeSnapshotEngine) Price(item *FeeSnapshot) float64 {
	current := item.EffectiveVolume()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FeeSnapshotEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeSnapshotEngine) EvaluateAll(items []*FeeSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeSnapshotEngine(flagsValue *flags.Registry) *FeeSnapshotEngine {
	return &FeeSnapshotEngine{
		Steps: []FeeSnapshotStep{
			&RoundingFeeSnapshotAdjuster{Step: 0.05},
			&FlaggedFeeSnapshotAdjuster{Flags: flagsValue, Flag: "fee-snapshot-legacy", Percent: 6.8},
			&MinimumFeeSnapshotAdjuster{Minimum: 26.6},
			&CapFeeSnapshotAdjuster{Cap: 49966.0},
			&PercentFeeSnapshotAdjuster{Percent: -21.3},
			&SourceFeeSnapshotAdjuster{Factors: map[string]float64{"west": 1.3, "central": 1.29, "east": 1.15}},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 92526.6,
	}
}

// FeeSnapshotView how screens and exports show a fee snapshot.
type FeeSnapshotView struct {
	CodeText      string
	LabelText     string
	Revision      string
	Source        string
	GraceDaysText string
	Region        string
	StartsAt      string
	Version       string
	CostText      string
	StatusLabel   string
}

func ToFeeSnapshotView(item *FeeSnapshot) *FeeSnapshotView {
	return &FeeSnapshotView{
		CodeText:      item.Code,
		LabelText:     item.Label,
		Revision:      strconv.Itoa(item.Revision),
		Source:        item.Source,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Region:        item.Region,
		StartsAt:      strconv.Itoa(item.StartsAt),
		Version:       strconv.Itoa(item.Version),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFeeSnapshotViews(items []*FeeSnapshot) []*FeeSnapshotView {
	views := []*FeeSnapshotView{}
	for _, item := range items {
		views = append(views, ToFeeSnapshotView(item))
	}
	return views
}

func SumFeeSnapshotView(view *FeeSnapshotView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedRevision) + float64(parsedGraceDays) + float64(parsedStartsAt), nil
}

// FeeSnapshotReport totals of fee snapshots by source.
type FeeSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeSnapshotReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeSnapshotReport(title string, items []*FeeSnapshot, clockValue clock.Clock) *FeeSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &FeeSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeSnapshotBudgetFit counts how many amounts fit in a budget of 44492.0, in order.
func FeeSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44492.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FeeSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
