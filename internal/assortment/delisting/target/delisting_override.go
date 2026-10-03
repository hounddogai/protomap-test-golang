package target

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingOverrideStatus where a delisting override is in its life cycle.
type DelistingOverrideStatus string

const (
	DelistingOverrideStatusIdle     DelistingOverrideStatus = "idle"
	DelistingOverrideStatusWarming  DelistingOverrideStatus = "warming"
	DelistingOverrideStatusReady    DelistingOverrideStatus = "ready"
	DelistingOverrideStatusDraining DelistingOverrideStatus = "draining"
	DelistingOverrideStatusStopped  DelistingOverrideStatus = "stopped"
)

// DelistingOverride is a delisting override as the delisting team keeps it.
type DelistingOverride struct {
	Code    string
	Label   string
	Version int
	Pinned  bool
	Unit    string
	Status  DelistingOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingOverride) IsTerminal() bool {
	switch d.Status {
	case DelistingOverrideStatusStopped:
		return true
	}
	return false
}

func (d *DelistingOverride) CanMoveTo(next DelistingOverrideStatus) bool {
	switch d.Status {
	case DelistingOverrideStatusIdle:
		switch next {
		case DelistingOverrideStatusWarming:
			return true
		}
		return false
	case DelistingOverrideStatusWarming:
		return next == DelistingOverrideStatusReady || next == DelistingOverrideStatusDraining
	case DelistingOverrideStatusReady:
		switch next {
		case DelistingOverrideStatusDraining:
			return true
		}
		return false
	case DelistingOverrideStatusDraining:
		switch next {
		case DelistingOverrideStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingOverride) MoveTo(next DelistingOverrideStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting override %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DelistingOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting override", d.Code)
}

func (d *DelistingOverride) MeasuredValue() float64 {
	return float64(d.Version)
}

func (d *DelistingOverride) Copy() *DelistingOverride {
	return &DelistingOverride{
		Code:    d.Code,
		Label:   d.Label,
		Version: d.Version,
		Pinned:  d.Pinned,
		Unit:    d.Unit,
		Status:  d.Status,
	}
}

func (d *DelistingOverride) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDelistingOverride starts a delisting override in status idle.
func NewDelistingOverride(code string, label string) *DelistingOverride {
	return &DelistingOverride{
		Code:    code,
		Label:   label,
		Version: 0,
		Pinned:  false,
		Unit:    "",
		Status:  DelistingOverrideStatusIdle,
	}
}

// DelistingOverrideRule is a rule a delisting override must pass. Check returns its problems, or none.
type DelistingOverrideRule interface {
	Check(item *DelistingOverride) []string
}

type DelistingOverrideVersionRangeRule struct {
	Min int
	Max int
}

var _ DelistingOverrideRule = (*DelistingOverrideVersionRangeRule)(nil)

func (d *DelistingOverrideVersionRangeRule) Check(item *DelistingOverride) []string {
	value := item.Version
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingOverrideLabelLengthRule struct {
	MaxLength int
}

var _ DelistingOverrideRule = (*DelistingOverrideLabelLengthRule)(nil)

func (d *DelistingOverrideLabelLengthRule) Check(item *DelistingOverride) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingOverrideCodeLengthRule struct {
	MaxLength int
}

var _ DelistingOverrideRule = (*DelistingOverrideCodeLengthRule)(nil)

func (d *DelistingOverrideCodeLengthRule) Check(item *DelistingOverride) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingOverrideValidator runs every rule of a delisting override.
type DelistingOverrideValidator struct {
	Rules []DelistingOverrideRule
}

func (d *DelistingOverrideValidator) Validate(item *DelistingOverride) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingOverrideValidator) RequireValid(item *DelistingOverride) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingOverrideValidator) ValidateAll(items []*DelistingOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingOverrideValidator() *DelistingOverrideValidator {
	return &DelistingOverrideValidator{
		Rules: []DelistingOverrideRule{
			&DelistingOverrideVersionRangeRule{Min: 80, Max: 3600},
			&DelistingOverrideLabelLengthRule{MaxLength: 1000},
			&DelistingOverrideCodeLengthRule{MaxLength: 64},
		},
	}
}

// DelistingOverrideAdjuster is one step of the delisting override calculation.
type DelistingOverrideAdjuster interface {
	Describe() string
	Adjust(item *DelistingOverride, value float64) float64
}

type FlaggedDelistingOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingOverrideAdjuster = (*FlaggedDelistingOverrideAdjuster)(nil)

func (f *FlaggedDelistingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingOverrideAdjuster) Adjust(item *DelistingOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDelistingOverrideAdjuster struct {
	Minimum float64
}

var _ DelistingOverrideAdjuster = (*MinimumDelistingOverrideAdjuster)(nil)

func (m *MinimumDelistingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingOverrideAdjuster) Adjust(item *DelistingOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDelistingOverrideAdjuster struct {
	Percent float64
}

var _ DelistingOverrideAdjuster = (*PercentDelistingOverrideAdjuster)(nil)

func (p *PercentDelistingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingOverrideAdjuster) Adjust(item *DelistingOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingDelistingOverrideAdjuster struct {
	Step float64
}

var _ DelistingOverrideAdjuster = (*RoundingDelistingOverrideAdjuster)(nil)

func (r *RoundingDelistingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingOverrideAdjuster) Adjust(item *DelistingOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DelistingOverrideEngine runs the delisting override steps in order and keeps a trace of each.
type DelistingOverrideEngine struct {
	Steps   []DelistingOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingOverrideEngine) Compute(item *DelistingOverride) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingOverrideEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingOverrideEngine) EvaluateAll(items []*DelistingOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingOverrideEngine(flagsValue *flags.Registry) *DelistingOverrideEngine {
	return &DelistingOverrideEngine{
		Steps: []DelistingOverrideAdjuster{
			&FlaggedDelistingOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-override-regional",
				Percent: 8.6,
			},
			&MinimumDelistingOverrideAdjuster{Minimum: 23.9},
			&PercentDelistingOverrideAdjuster{Percent: -21.8},
			&RoundingDelistingOverrideAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 33814.7,
	}
}

// DelistingOverrideView how screens and exports show a delisting override.
type DelistingOverrideView struct {
	Code        string
	LabelText   string
	VersionText string
	PinnedText  string
	Unit        string
	StatusLabel string
}

func ToDelistingOverrideView(item *DelistingOverride) *DelistingOverrideView {
	return &DelistingOverrideView{
		Code:        item.Code,
		LabelText:   item.Label,
		VersionText: strconv.Itoa(item.Version),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingOverrideViews(items []*DelistingOverride) []*DelistingOverrideView {
	views := []*DelistingOverrideView{}
	for _, item := range items {
		views = append(views, ToDelistingOverrideView(item))
	}
	return views
}

func SumDelistingOverrideView(view *DelistingOverrideView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedVersion), nil
}

// DelistingOverrideReport totals of delisting overrides by unit.
type DelistingOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingOverrideReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingOverrideReport(title string, items []*DelistingOverride, clockValue clock.Clock) *DelistingOverrideReport {
	groups := collections.GroupBy(items, func(entry *DelistingOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingOverride) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDelistingOverrideCode puts a delisting override code in its canonical DO- form.
func NormalizeDelistingOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DO-") {
		return clean
	}
	return fmt.Sprintf("DO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
