package recorditem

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

// ManualOrderProposalReservationStatus where a manual order proposal reservation is in its life cycle.
type ManualOrderProposalReservationStatus string

const (
	ManualOrderProposalReservationStatusIdle     ManualOrderProposalReservationStatus = "idle"
	ManualOrderProposalReservationStatusWarming  ManualOrderProposalReservationStatus = "warming"
	ManualOrderProposalReservationStatusReady    ManualOrderProposalReservationStatus = "ready"
	ManualOrderProposalReservationStatusDraining ManualOrderProposalReservationStatus = "draining"
	ManualOrderProposalReservationStatusStopped  ManualOrderProposalReservationStatus = "stopped"
)

// ManualOrderProposalReservation is a manual order proposal reservation as the order proposal team keeps it.
type ManualOrderProposalReservation struct {
	Code    string
	Name    string
	Minimum float64
	Pinned  bool
	Region  string
	Status  ManualOrderProposalReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualOrderProposalReservation) IsTerminal() bool {
	switch m.Status {
	case ManualOrderProposalReservationStatusStopped:
		return true
	}
	return false
}

func (m *ManualOrderProposalReservation) CanMoveTo(next ManualOrderProposalReservationStatus) bool {
	switch m.Status {
	case ManualOrderProposalReservationStatusIdle:
		switch next {
		case ManualOrderProposalReservationStatusWarming:
			return true
		}
		return false
	case ManualOrderProposalReservationStatusWarming:
		switch next {
		case ManualOrderProposalReservationStatusDraining:
			return true
		}
		return false
	case ManualOrderProposalReservationStatusReady:
		return next == ManualOrderProposalReservationStatusStopped
	case ManualOrderProposalReservationStatusDraining:
		switch next {
		case ManualOrderProposalReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (m *ManualOrderProposalReservation) MoveTo(next ManualOrderProposalReservationStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual order proposal reservation %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualOrderProposalReservation) Label() string {
	return fmt.Sprintf("%v %v", "manual order proposal reservation", m.Code)
}

func (m *ManualOrderProposalReservation) MeasuredValue() float64 {
	return m.Minimum
}

func (m *ManualOrderProposalReservation) Copy() *ManualOrderProposalReservation {
	return &ManualOrderProposalReservation{
		Code:    m.Code,
		Name:    m.Name,
		Minimum: m.Minimum,
		Pinned:  m.Pinned,
		Region:  m.Region,
		Status:  m.Status,
	}
}

func (m *ManualOrderProposalReservation) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualOrderProposalReservation starts a manual order proposal reservation in status idle.
func NewManualOrderProposalReservation(code string, name string) *ManualOrderProposalReservation {
	return &ManualOrderProposalReservation{
		Code:    code,
		Name:    name,
		Minimum: 0.0,
		Pinned:  false,
		Region:  "",
		Status:  ManualOrderProposalReservationStatusIdle,
	}
}

// ManualOrderProposalReservationRule is a rule a manual order proposal reservation must pass. Check returns
// its problems, or none.
type ManualOrderProposalReservationRule interface {
	Check(item *ManualOrderProposalReservation) []string
}

type ManualOrderProposalReservationRegionLengthRule struct {
	MaxLength int
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationRegionLengthRule)(nil)

func (m *ManualOrderProposalReservationRegionLengthRule) Check(item *ManualOrderProposalReservation) []string {
	size := len(item.Region)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualOrderProposalReservationRequiredRegionRule struct {
	Message string
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationRequiredRegionRule)(nil)

func (m *ManualOrderProposalReservationRequiredRegionRule) Check(item *ManualOrderProposalReservation) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualOrderProposalReservationMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationMinimumRangeRule)(nil)

func (m *ManualOrderProposalReservationMinimumRangeRule) Check(item *ManualOrderProposalReservation) []string {
	value := item.Minimum
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, m.Max))
	}
	return problems
}

type ManualOrderProposalReservationAllowedCodeRule struct {
	Allowed []string
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationAllowedCodeRule)(nil)

func (m *ManualOrderProposalReservationAllowedCodeRule) Check(item *ManualOrderProposalReservation) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type ManualOrderProposalReservationPinnedGuardRule struct {
	Limit float64
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationPinnedGuardRule)(nil)

func (m *ManualOrderProposalReservationPinnedGuardRule) Check(item *ManualOrderProposalReservation) []string {
	if item.Pinned && item.Minimum > m.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while pinned", item.Minimum, m.Limit)}
	}
	return []string{}
}

type ManualOrderProposalReservationCodePrefixRule struct {
	Prefix string
}

var _ ManualOrderProposalReservationRule = (*ManualOrderProposalReservationCodePrefixRule)(nil)

func (m *ManualOrderProposalReservationCodePrefixRule) Check(item *ManualOrderProposalReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// ManualOrderProposalReservationValidator runs every rule of a manual order proposal reservation.
type ManualOrderProposalReservationValidator struct {
	Rules []ManualOrderProposalReservationRule
}

func (m *ManualOrderProposalReservationValidator) Validate(item *ManualOrderProposalReservation) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualOrderProposalReservationValidator) RequireValid(item *ManualOrderProposalReservation) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualOrderProposalReservationValidator) ValidateAll(items []*ManualOrderProposalReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualOrderProposalReservationValidator() *ManualOrderProposalReservationValidator {
	return &ManualOrderProposalReservationValidator{
		Rules: []ManualOrderProposalReservationRule{
			&ManualOrderProposalReservationRegionLengthRule{MaxLength: 1000},
			&ManualOrderProposalReservationRequiredRegionRule{
				Message: "manual order proposal reservation needs a value",
			},
			&ManualOrderProposalReservationMinimumRangeRule{Min: 0.7, Max: 2654.9},
			&ManualOrderProposalReservationAllowedCodeRule{Allowed: []string{"manual", "global"}},
			&ManualOrderProposalReservationPinnedGuardRule{Limit: 9.1},
			&ManualOrderProposalReservationCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ManualOrderProposalReservationAdjuster is one step of the manual order proposal reservation calculation.
type ManualOrderProposalReservationAdjuster interface {
	Describe() string
	Adjust(item *ManualOrderProposalReservation, value float64) float64
}

type RegionManualOrderProposalReservationAdjuster struct {
	Factors map[string]float64
}

var _ ManualOrderProposalReservationAdjuster = (*RegionManualOrderProposalReservationAdjuster)(nil)

func (r *RegionManualOrderProposalReservationAdjuster) Describe() string {
	return "by region"
}

func (r *RegionManualOrderProposalReservationAdjuster) Adjust(item *ManualOrderProposalReservation, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumManualOrderProposalReservationAdjuster struct {
	Minimum float64
}

var _ ManualOrderProposalReservationAdjuster = (*MinimumManualOrderProposalReservationAdjuster)(nil)

func (m *MinimumManualOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualOrderProposalReservationAdjuster) Adjust(item *ManualOrderProposalReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredManualOrderProposalReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualOrderProposalReservationAdjuster = (*TieredManualOrderProposalReservationAdjuster)(nil)

func (tmopra *TieredManualOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmopra.Bounds))
}

func (tmopra *TieredManualOrderProposalReservationAdjuster) Adjust(item *ManualOrderProposalReservation, value float64) float64 {
	for index := range len(tmopra.Bounds) {
		if value <= tmopra.Bounds[index] && index < len(tmopra.Rates) {
			return value * tmopra.Rates[index]
		}
	}
	return value
}

type ManualOrderProposalReservationMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ManualOrderProposalReservationAdjuster = (*ManualOrderProposalReservationMinimumOffsetAdjuster)(nil)

func (m *ManualOrderProposalReservationMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", m.Weight)
}

func (m *ManualOrderProposalReservationMinimumOffsetAdjuster) Adjust(item *ManualOrderProposalReservation, value float64) float64 {
	return value + item.Minimum*m.Weight
}

type PercentManualOrderProposalReservationAdjuster struct {
	Percent float64
}

var _ ManualOrderProposalReservationAdjuster = (*PercentManualOrderProposalReservationAdjuster)(nil)

func (p *PercentManualOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualOrderProposalReservationAdjuster) Adjust(item *ManualOrderProposalReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualOrderProposalReservationEngine runs the manual order proposal reservation steps in order and keeps a
// trace of each.
type ManualOrderProposalReservationEngine struct {
	Steps   []ManualOrderProposalReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualOrderProposalReservationEngine) Price(item *ManualOrderProposalReservation) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualOrderProposalReservationEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualOrderProposalReservationEngine) EvaluateAll(items []*ManualOrderProposalReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualOrderProposalReservationEngine() *ManualOrderProposalReservationEngine {
	return &ManualOrderProposalReservationEngine{
		Steps: []ManualOrderProposalReservationAdjuster{
			&RegionManualOrderProposalReservationAdjuster{
				Factors: map[string]float64{"east": 1.04, "west": 1.13, "north": 0.81},
			},
			&MinimumManualOrderProposalReservationAdjuster{Minimum: 38.2},
			&TieredManualOrderProposalReservationAdjuster{
				Bounds: []float64{9283.0, 9818.0},
				Rates:  []float64{1.02, 0.9},
			},
			&ManualOrderProposalReservationMinimumOffsetAdjuster{Weight: 1.72},
			&PercentManualOrderProposalReservationAdjuster{Percent: 0.8},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 32947.0,
	}
}

// ManualOrderProposalReservationView how screens and exports show a manual order proposal reservation.
type ManualOrderProposalReservationView struct {
	Code        string
	Name        string
	Minimum     string
	Pinned      string
	Region      string
	StatusLabel string
}

func ToManualOrderProposalReservationView(item *ManualOrderProposalReservation) *ManualOrderProposalReservationView {
	return &ManualOrderProposalReservationView{
		Code:        item.Code,
		Name:        item.Name,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Region:      item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualOrderProposalReservationViews(items []*ManualOrderProposalReservation) []*ManualOrderProposalReservationView {
	views := []*ManualOrderProposalReservationView{}
	for _, item := range items {
		views = append(views, ToManualOrderProposalReservationView(item))
	}
	return views
}

func SumManualOrderProposalReservationView(view *ManualOrderProposalReservationView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMinimum, nil
}

// ManualOrderProposalReservationReport totals of manual order proposal reservations by region.
type ManualOrderProposalReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualOrderProposalReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualOrderProposalReservationReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualOrderProposalReservationReport(title string, items []*ManualOrderProposalReservation, clockValue clock.Clock) *ManualOrderProposalReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ManualOrderProposalReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeManualOrderProposalReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ManualOrderProposalReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func ManualOrderProposalReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeManualOrderProposalReservationCode puts a manual order proposal reservation code in its canonical
// MOPR- form.
func NormalizeManualOrderProposalReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MOPR-") {
		return clean
	}
	return fmt.Sprintf("MOPR-%v", strings.ReplaceAll(clean, " ", "-"))
}
