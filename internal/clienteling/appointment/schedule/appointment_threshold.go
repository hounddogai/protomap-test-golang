package schedule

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

// AppointmentThresholdStatus where a appointment threshold is in its life cycle.
type AppointmentThresholdStatus string

const (
	AppointmentThresholdStatusDraft     AppointmentThresholdStatus = "draft"
	AppointmentThresholdStatusPending   AppointmentThresholdStatus = "pending"
	AppointmentThresholdStatusActive    AppointmentThresholdStatus = "active"
	AppointmentThresholdStatusSuspended AppointmentThresholdStatus = "suspended"
	AppointmentThresholdStatusClosed    AppointmentThresholdStatus = "closed"
)

// AppointmentThreshold is the record of a appointment threshold and its current status.
type AppointmentThreshold struct {
	Code            string
	Label           string
	Category        string
	SKU             string
	Approved        bool
	StoreID         string
	StartsAt        int
	DurationMinutes int
	Capacity        int
	Status          AppointmentThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentThreshold) IsTerminal() bool {
	switch a.Status {
	case AppointmentThresholdStatusClosed:
		return true
	}
	return false
}

func (a *AppointmentThreshold) CanMoveTo(next AppointmentThresholdStatus) bool {
	switch a.Status {
	case AppointmentThresholdStatusDraft:
		switch next {
		case AppointmentThresholdStatusActive:
			return true
		}
		return false
	case AppointmentThresholdStatusPending:
		switch next {
		case AppointmentThresholdStatusSuspended:
			return true
		}
		return false
	case AppointmentThresholdStatusActive:
		return next == AppointmentThresholdStatusSuspended || next == AppointmentThresholdStatusClosed
	case AppointmentThresholdStatusSuspended:
		return next == AppointmentThresholdStatusClosed
	}
	return false
}

func (a *AppointmentThreshold) MoveTo(next AppointmentThresholdStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment threshold %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.StartsAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AppointmentThreshold) AdjustedValue() float64 {
	return math.Round(float64(a.Capacity)*float64(a.DurationMinutes)*100) / 100
}

func (a *AppointmentThreshold) Copy() *AppointmentThreshold {
	return &AppointmentThreshold{
		Code:            a.Code,
		Label:           a.Label,
		Category:        a.Category,
		SKU:             a.SKU,
		Approved:        a.Approved,
		StoreID:         a.StoreID,
		StartsAt:        a.StartsAt,
		DurationMinutes: a.DurationMinutes,
		Capacity:        a.Capacity,
		Status:          a.Status,
	}
}

func (a *AppointmentThreshold) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAppointmentThreshold starts a appointment threshold in status draft.
func NewAppointmentThreshold(code string, label string) *AppointmentThreshold {
	return &AppointmentThreshold{
		Code:            code,
		Label:           label,
		Category:        "",
		SKU:             "",
		Approved:        false,
		StoreID:         "",
		StartsAt:        0,
		DurationMinutes: 0,
		Capacity:        0,
		Status:          AppointmentThresholdStatusDraft,
	}
}

// AppointmentThresholdRule is a rule a appointment threshold must pass. Check returns its problems, or none.
type AppointmentThresholdRule interface {
	Check(item *AppointmentThreshold) []string
}

type AppointmentThresholdRequiredSKURule struct {
	Message string
}

var _ AppointmentThresholdRule = (*AppointmentThresholdRequiredSKURule)(nil)

func (a *AppointmentThresholdRequiredSKURule) Check(item *AppointmentThreshold) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentThresholdStartsAtRangeRule struct {
	Min int
	Max int
}

var _ AppointmentThresholdRule = (*AppointmentThresholdStartsAtRangeRule)(nil)

func (a *AppointmentThresholdStartsAtRangeRule) Check(item *AppointmentThreshold) []string {
	value := item.StartsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentThresholdSKULengthRule struct {
	MaxLength int
}

var _ AppointmentThresholdRule = (*AppointmentThresholdSKULengthRule)(nil)

func (a *AppointmentThresholdSKULengthRule) Check(item *AppointmentThreshold) []string {
	size := len(item.SKU)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentThresholdCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentThresholdRule = (*AppointmentThresholdCodeLengthRule)(nil)

func (a *AppointmentThresholdCodeLengthRule) Check(item *AppointmentThreshold) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentThresholdCodePrefixRule struct {
	Prefix string
}

var _ AppointmentThresholdRule = (*AppointmentThresholdCodePrefixRule)(nil)

func (a *AppointmentThresholdCodePrefixRule) Check(item *AppointmentThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AppointmentThresholdValidator runs every rule of a appointment threshold.
type AppointmentThresholdValidator struct {
	Rules []AppointmentThresholdRule
}

func (a *AppointmentThresholdValidator) Validate(item *AppointmentThreshold) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentThresholdValidator) RequireValid(item *AppointmentThreshold) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentThresholdValidator) ValidateAll(items []*AppointmentThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentThresholdValidator() *AppointmentThresholdValidator {
	return &AppointmentThresholdValidator{
		Rules: []AppointmentThresholdRule{
			&AppointmentThresholdRequiredSKURule{Message: "appointment threshold needs this field"},
			&AppointmentThresholdStartsAtRangeRule{Min: 80, Max: 86400},
			&AppointmentThresholdSKULengthRule{MaxLength: 16},
			&AppointmentThresholdCodeLengthRule{MaxLength: 255},
			&AppointmentThresholdCodePrefixRule{Prefix: "X"},
		},
	}
}

// AppointmentThresholdFactor is one step of the appointment threshold calculation.
type AppointmentThresholdFactor interface {
	Describe() string
	Adjust(item *AppointmentThreshold, value float64) float64
}

type MinimumAppointmentThresholdAdjuster struct {
	Minimum float64
}

var _ AppointmentThresholdFactor = (*MinimumAppointmentThresholdAdjuster)(nil)

func (m *MinimumAppointmentThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryAppointmentThresholdAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentThresholdFactor = (*CategoryAppointmentThresholdAdjuster)(nil)

func (c *CategoryAppointmentThresholdAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAppointmentThresholdAdjuster struct {
	Percent float64
}

var _ AppointmentThresholdFactor = (*PercentAppointmentThresholdAdjuster)(nil)

func (p *PercentAppointmentThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAppointmentThresholdAdjuster struct {
	Cap float64
}

var _ AppointmentThresholdFactor = (*CapAppointmentThresholdAdjuster)(nil)

func (c *CapAppointmentThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAppointmentThresholdAdjuster struct {
	Step float64
}

var _ AppointmentThresholdFactor = (*RoundingAppointmentThresholdAdjuster)(nil)

func (r *RoundingAppointmentThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAppointmentThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentThresholdFactor = (*FlaggedAppointmentThresholdAdjuster)(nil)

func (f *FlaggedAppointmentThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentThresholdAdjuster) Adjust(item *AppointmentThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AppointmentThresholdEngine runs the appointment threshold steps in order and keeps a trace of each.
type AppointmentThresholdEngine struct {
	Steps   []AppointmentThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentThresholdEngine) Price(item *AppointmentThreshold) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentThresholdEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentThresholdEngine) EvaluateAll(items []*AppointmentThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentThresholdEngine(flagsValue *flags.Registry) *AppointmentThresholdEngine {
	return &AppointmentThresholdEngine{
		Steps: []AppointmentThresholdFactor{
			&MinimumAppointmentThresholdAdjuster{Minimum: 2.3},
			&CategoryAppointmentThresholdAdjuster{Factors: map[string]float64{"online": 0.84}},
			&PercentAppointmentThresholdAdjuster{Percent: 12.5},
			&CapAppointmentThresholdAdjuster{Cap: 38042.0},
			&RoundingAppointmentThresholdAdjuster{Step: 0.05},
			&FlaggedAppointmentThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-threshold-rolling",
				Percent: 5.7,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 48911.1,
	}
}

// AppointmentThresholdReport totals of appointment thresholds by category.
type AppointmentThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentThresholdReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentThresholdReport(title string, items []*AppointmentThreshold, clockValue clock.Clock) *AppointmentThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &AppointmentThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyAppointmentThreshold names the band a appointment threshold score falls in.
func ClassifyAppointmentThreshold(score float64) string {
	if score < 48.9 {
		return "ok"
	}
	if score < 62.4 {
		return "minimal"
	}
	if score < 91.9 {
		return "medium"
	}
	if score < 97.8 {
		return "critical"
	}
	return "low"
}

func AppointmentThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
