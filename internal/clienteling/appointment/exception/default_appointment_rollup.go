package exception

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

// DefaultAppointmentRollupStatus where a default appointment rollup is in its life cycle.
type DefaultAppointmentRollupStatus string

const (
	DefaultAppointmentRollupStatusOpen     DefaultAppointmentRollupStatus = "open"
	DefaultAppointmentRollupStatusInReview DefaultAppointmentRollupStatus = "in_review"
	DefaultAppointmentRollupStatusResolved DefaultAppointmentRollupStatus = "resolved"
	DefaultAppointmentRollupStatusReopened DefaultAppointmentRollupStatus = "reopened"
	DefaultAppointmentRollupStatusArchived DefaultAppointmentRollupStatus = "archived"
)

// DefaultAppointmentRollup is one default appointment rollup, with what the planners need to act on it.
type DefaultAppointmentRollup struct {
	Code         string
	Label        string
	Maximum      float64
	Weight       float64
	ContactEmail string
	Segment      string
	Status       DefaultAppointmentRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAppointmentRollup) IsTerminal() bool {
	switch d.Status {
	case DefaultAppointmentRollupStatusArchived:
		return true
	}
	return false
}

func (d *DefaultAppointmentRollup) CanMoveTo(next DefaultAppointmentRollupStatus) bool {
	switch d.Status {
	case DefaultAppointmentRollupStatusOpen:
		return next == DefaultAppointmentRollupStatusReopened
	case DefaultAppointmentRollupStatusInReview:
		switch next {
		case DefaultAppointmentRollupStatusReopened, DefaultAppointmentRollupStatusArchived:
			return true
		}
		return false
	case DefaultAppointmentRollupStatusResolved:
		return next == DefaultAppointmentRollupStatusReopened
	case DefaultAppointmentRollupStatusReopened:
		switch next {
		case DefaultAppointmentRollupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAppointmentRollup) MoveTo(next DefaultAppointmentRollupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default appointment rollup %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultAppointmentRollup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DefaultAppointmentRollup) EffectiveExposure() float64 {
	return math.Round((d.Weight+d.Maximum)*100) / 100
}

func (d *DefaultAppointmentRollup) Copy() *DefaultAppointmentRollup {
	return &DefaultAppointmentRollup{
		Code:         d.Code,
		Label:        d.Label,
		Maximum:      d.Maximum,
		Weight:       d.Weight,
		ContactEmail: d.ContactEmail,
		Segment:      d.Segment,
		Status:       d.Status,
	}
}

func (d *DefaultAppointmentRollup) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDefaultAppointmentRollup starts a default appointment rollup in status open.
func NewDefaultAppointmentRollup(code string, label string) *DefaultAppointmentRollup {
	return &DefaultAppointmentRollup{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		Weight:       0.0,
		ContactEmail: "",
		Segment:      "",
		Status:       DefaultAppointmentRollupStatusOpen,
	}
}

// DefaultAppointmentRollupRule is a rule a default appointment rollup must pass. Check returns its problems,
// or none.
type DefaultAppointmentRollupRule interface {
	Check(item *DefaultAppointmentRollup) []string
}

type DefaultAppointmentRollupContactEmailLengthRule struct {
	MaxLength int
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupContactEmailLengthRule)(nil)

func (d *DefaultAppointmentRollupContactEmailLengthRule) Check(item *DefaultAppointmentRollup) []string {
	size := len(item.ContactEmail)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAppointmentRollupRequiredLabelRule struct {
	Message string
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupRequiredLabelRule)(nil)

func (d *DefaultAppointmentRollupRequiredLabelRule) Check(item *DefaultAppointmentRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAppointmentRollupRequiredContactEmailRule struct {
	Message string
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupRequiredContactEmailRule)(nil)

func (d *DefaultAppointmentRollupRequiredContactEmailRule) Check(item *DefaultAppointmentRollup) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAppointmentRollupRequiredSegmentRule struct {
	Message string
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupRequiredSegmentRule)(nil)

func (d *DefaultAppointmentRollupRequiredSegmentRule) Check(item *DefaultAppointmentRollup) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAppointmentRollupAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupAllowedCodeRule)(nil)

func (d *DefaultAppointmentRollupAllowedCodeRule) Check(item *DefaultAppointmentRollup) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type DefaultAppointmentRollupCodePrefixRule struct {
	Prefix string
}

var _ DefaultAppointmentRollupRule = (*DefaultAppointmentRollupCodePrefixRule)(nil)

func (d *DefaultAppointmentRollupCodePrefixRule) Check(item *DefaultAppointmentRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultAppointmentRollupValidator runs every rule of a default appointment rollup.
type DefaultAppointmentRollupValidator struct {
	Rules []DefaultAppointmentRollupRule
}

func (d *DefaultAppointmentRollupValidator) Validate(item *DefaultAppointmentRollup) []string {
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

func (d *DefaultAppointmentRollupValidator) RequireValid(item *DefaultAppointmentRollup) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAppointmentRollupValidator) ValidateAll(items []*DefaultAppointmentRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAppointmentRollupValidator() *DefaultAppointmentRollupValidator {
	return &DefaultAppointmentRollupValidator{
		Rules: []DefaultAppointmentRollupRule{
			&DefaultAppointmentRollupContactEmailLengthRule{MaxLength: 1000},
			&DefaultAppointmentRollupRequiredLabelRule{Message: "default appointment rollup needs this field"},
			&DefaultAppointmentRollupRequiredContactEmailRule{
				Message: "default appointment rollup needs an entry",
			},
			&DefaultAppointmentRollupRequiredSegmentRule{Message: "default appointment rollup needs this field"},
			&DefaultAppointmentRollupAllowedCodeRule{Allowed: []string{"primary", "default"}},
			&DefaultAppointmentRollupCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// DefaultAppointmentRollupModifier is one step of the default appointment rollup calculation.
type DefaultAppointmentRollupModifier interface {
	Describe() string
	Adjust(item *DefaultAppointmentRollup, value float64) float64
}

type FlaggedDefaultAppointmentRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultAppointmentRollupModifier = (*FlaggedDefaultAppointmentRollupAdjuster)(nil)

func (f *FlaggedDefaultAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultAppointmentRollupAdjuster) Adjust(item *DefaultAppointmentRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultAppointmentRollupWeightOffsetAdjuster struct {
	Weight float64
}

var _ DefaultAppointmentRollupModifier = (*DefaultAppointmentRollupWeightOffsetAdjuster)(nil)

func (d *DefaultAppointmentRollupWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", d.Weight)
}

func (d *DefaultAppointmentRollupWeightOffsetAdjuster) Adjust(item *DefaultAppointmentRollup, value float64) float64 {
	return value + item.Weight*d.Weight
}

type RoundingDefaultAppointmentRollupAdjuster struct {
	Step float64
}

var _ DefaultAppointmentRollupModifier = (*RoundingDefaultAppointmentRollupAdjuster)(nil)

func (r *RoundingDefaultAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultAppointmentRollupAdjuster) Adjust(item *DefaultAppointmentRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDefaultAppointmentRollupAdjuster struct {
	Minimum float64
}

var _ DefaultAppointmentRollupModifier = (*MinimumDefaultAppointmentRollupAdjuster)(nil)

func (m *MinimumDefaultAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultAppointmentRollupAdjuster) Adjust(item *DefaultAppointmentRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultAppointmentRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultAppointmentRollupModifier = (*TieredDefaultAppointmentRollupAdjuster)(nil)

func (tdara *TieredDefaultAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdara.Bounds))
}

func (tdara *TieredDefaultAppointmentRollupAdjuster) Adjust(item *DefaultAppointmentRollup, value float64) float64 {
	for index := range len(tdara.Bounds) {
		if value <= tdara.Bounds[index] && index < len(tdara.Rates) {
			return value * tdara.Rates[index]
		}
	}
	return value
}

// DefaultAppointmentRollupEngine runs the default appointment rollup steps in order and keeps a trace of
// each.
type DefaultAppointmentRollupEngine struct {
	Steps   []DefaultAppointmentRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultAppointmentRollupEngine) Compute(item *DefaultAppointmentRollup) float64 {
	current := item.EffectiveExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultAppointmentRollupEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultAppointmentRollupEngine) EvaluateAll(items []*DefaultAppointmentRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultAppointmentRollupEngine(flagsValue *flags.Registry) *DefaultAppointmentRollupEngine {
	return &DefaultAppointmentRollupEngine{
		Steps: []DefaultAppointmentRollupModifier{
			&FlaggedDefaultAppointmentRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "default-appointment-rollup-default",
				Percent: -8.7,
			},
			&DefaultAppointmentRollupWeightOffsetAdjuster{Weight: 0.53},
			&RoundingDefaultAppointmentRollupAdjuster{Step: 1.0},
			&MinimumDefaultAppointmentRollupAdjuster{Minimum: 38.8},
			&TieredDefaultAppointmentRollupAdjuster{
				Bounds: []float64{678.0, 3779.0, 6009.0, 7550.0},
				Rates:  []float64{1.04, 1.18, 1.02, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 8628.9,
	}
}

// DefaultAppointmentRollupReport totals of default appointment rollups by segment.
type DefaultAppointmentRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAppointmentRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAppointmentRollupReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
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

func BuildDefaultAppointmentRollupReport(title string, items []*DefaultAppointmentRollup, clockValue clock.Clock) *DefaultAppointmentRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &DefaultAppointmentRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultAppointmentRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyDefaultAppointmentRollup names the band a default appointment rollup score falls in.
func ClassifyDefaultAppointmentRollup(score float64) string {
	if score < 17.7 {
		return "critical"
	}
	if score < 78.4 {
		return "watch"
	}
	if score < 78.4 {
		return "elevated"
	}
	return "low"
}
