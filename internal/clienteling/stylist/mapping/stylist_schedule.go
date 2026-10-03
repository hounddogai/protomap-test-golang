package mapping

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

// StylistScheduleStatus where a stylist schedule is in its life cycle.
type StylistScheduleStatus string

const (
	StylistScheduleStatusProposed  StylistScheduleStatus = "proposed"
	StylistScheduleStatusApproved  StylistScheduleStatus = "approved"
	StylistScheduleStatusRejected  StylistScheduleStatus = "rejected"
	StylistScheduleStatusWithdrawn StylistScheduleStatus = "withdrawn"
)

// StylistSchedule is a stylist schedule. Its code is unique within a tenant.
type StylistSchedule struct {
	Code       string
	Label      string
	StartsAt   int
	Rate       float64
	Attributes map[string]string
	Retries    int
	Ceiling    float64
	Status     StylistScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistSchedule) IsTerminal() bool {
	switch s.Status {
	case StylistScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (s *StylistSchedule) CanMoveTo(next StylistScheduleStatus) bool {
	switch s.Status {
	case StylistScheduleStatusProposed:
		return next == StylistScheduleStatusApproved || next == StylistScheduleStatusWithdrawn
	case StylistScheduleStatusApproved:
		switch next {
		case StylistScheduleStatusRejected, StylistScheduleStatusWithdrawn:
			return true
		}
		return false
	case StylistScheduleStatusRejected:
		return next == StylistScheduleStatusWithdrawn
	}
	return false
}

func (s *StylistSchedule) MoveTo(next StylistScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *StylistSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *StylistSchedule) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistSchedule) NetLoad() float64 {
	return math.Round((float64(s.StartsAt)+s.Ceiling)*100) / 100
}

func (s *StylistSchedule) Copy() *StylistSchedule {
	return &StylistSchedule{
		Code:       s.Code,
		Label:      s.Label,
		StartsAt:   s.StartsAt,
		Rate:       s.Rate,
		Attributes: s.Attributes,
		Retries:    s.Retries,
		Ceiling:    s.Ceiling,
		Status:     s.Status,
	}
}

func (s *StylistSchedule) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistSchedule starts a stylist schedule in status proposed.
func NewStylistSchedule(code string, label string) *StylistSchedule {
	return &StylistSchedule{
		Code:       code,
		Label:      label,
		StartsAt:   0,
		Rate:       0.0,
		Attributes: map[string]string{},
		Retries:    0,
		Ceiling:    0.0,
		Status:     StylistScheduleStatusProposed,
	}
}

// StylistScheduleRule is a rule a stylist schedule must pass. Check returns its problems, or none.
type StylistScheduleRule interface {
	Check(item *StylistSchedule) []string
}

type StylistScheduleRequiredCodeRule struct {
	Message string
}

var _ StylistScheduleRule = (*StylistScheduleRequiredCodeRule)(nil)

func (s *StylistScheduleRequiredCodeRule) Check(item *StylistSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistScheduleCodePrefixRule struct {
	Prefix string
}

var _ StylistScheduleRule = (*StylistScheduleCodePrefixRule)(nil)

func (s *StylistScheduleCodePrefixRule) Check(item *StylistSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistScheduleRequiredLabelRule struct {
	Message string
}

var _ StylistScheduleRule = (*StylistScheduleRequiredLabelRule)(nil)

func (s *StylistScheduleRequiredLabelRule) Check(item *StylistSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistScheduleRateRangeRule struct {
	Min float64
	Max float64
}

var _ StylistScheduleRule = (*StylistScheduleRateRangeRule)(nil)

func (s *StylistScheduleRateRangeRule) Check(item *StylistSchedule) []string {
	value := item.Rate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistScheduleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ StylistScheduleRule = (*StylistScheduleCeilingRangeRule)(nil)

func (s *StylistScheduleCeilingRangeRule) Check(item *StylistSchedule) []string {
	value := item.Ceiling
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, s.Max))
	}
	return problems
}

type StylistScheduleCodeLengthRule struct {
	MaxLength int
}

var _ StylistScheduleRule = (*StylistScheduleCodeLengthRule)(nil)

func (s *StylistScheduleCodeLengthRule) Check(item *StylistSchedule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistScheduleValidator runs every rule of a stylist schedule.
type StylistScheduleValidator struct {
	Rules []StylistScheduleRule
}

func (s *StylistScheduleValidator) Validate(item *StylistSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StylistScheduleValidator) RequireValid(item *StylistSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistScheduleValidator) ValidateAll(items []*StylistSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistScheduleValidator() *StylistScheduleValidator {
	return &StylistScheduleValidator{
		Rules: []StylistScheduleRule{
			&StylistScheduleRequiredCodeRule{Message: "stylist schedule needs this field"},
			&StylistScheduleCodePrefixRule{Prefix: "REF"},
			&StylistScheduleRequiredLabelRule{Message: "stylist schedule needs a value"},
			&StylistScheduleRateRangeRule{Min: 0.7, Max: 1988.6},
			&StylistScheduleCeilingRangeRule{Min: 7.4, Max: 4939.1},
			&StylistScheduleCodeLengthRule{MaxLength: 3600},
		},
	}
}

// StylistScheduleAdjuster is one step of the stylist schedule calculation.
type StylistScheduleAdjuster interface {
	Describe() string
	Adjust(item *StylistSchedule, value float64) float64
}

type RoundingStylistScheduleAdjuster struct {
	Step float64
}

var _ StylistScheduleAdjuster = (*RoundingStylistScheduleAdjuster)(nil)

func (r *RoundingStylistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistScheduleAdjuster) Adjust(item *StylistSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredStylistScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistScheduleAdjuster = (*TieredStylistScheduleAdjuster)(nil)

func (tssa *TieredStylistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredStylistScheduleAdjuster) Adjust(item *StylistSchedule, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type FlaggedStylistScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistScheduleAdjuster = (*FlaggedStylistScheduleAdjuster)(nil)

func (f *FlaggedStylistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistScheduleAdjuster) Adjust(item *StylistSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapStylistScheduleAdjuster struct {
	Cap float64
}

var _ StylistScheduleAdjuster = (*CapStylistScheduleAdjuster)(nil)

func (c *CapStylistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistScheduleAdjuster) Adjust(item *StylistSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumStylistScheduleAdjuster struct {
	Minimum float64
}

var _ StylistScheduleAdjuster = (*MinimumStylistScheduleAdjuster)(nil)

func (m *MinimumStylistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistScheduleAdjuster) Adjust(item *StylistSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StylistScheduleEngine runs the stylist schedule steps in order and keeps a trace of each.
type StylistScheduleEngine struct {
	Steps   []StylistScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistScheduleEngine) Evaluate(item *StylistSchedule) float64 {
	current := item.NetLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistScheduleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistScheduleEngine) EvaluateAll(items []*StylistSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistScheduleEngine(flagsValue *flags.Registry) *StylistScheduleEngine {
	return &StylistScheduleEngine{
		Steps: []StylistScheduleAdjuster{
			&RoundingStylistScheduleAdjuster{Step: 5.0},
			&TieredStylistScheduleAdjuster{
				Bounds: []float64{388.0, 4499.0, 6006.0, 9338.0},
				Rates:  []float64{1.0, 1.02, 1.14, 0.88},
			},
			&FlaggedStylistScheduleAdjuster{Flags: flagsValue, Flag: "stylist-schedule-rolling", Percent: -1.0},
			&CapStylistScheduleAdjuster{Cap: 1874.0},
			&MinimumStylistScheduleAdjuster{Minimum: 35.8},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 29812.5,
	}
}

// StylistScheduleView how screens and exports show a stylist schedule.
type StylistScheduleView struct {
	CodeText     string
	LabelText    string
	StartsAtText string
	Rate         string
	RetriesText  string
	Ceiling      string
	StatusLabel  string
}

func ToStylistScheduleView(item *StylistSchedule) *StylistScheduleView {
	return &StylistScheduleView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RetriesText:  strconv.Itoa(item.Retries),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistScheduleViews(items []*StylistSchedule) []*StylistScheduleView {
	views := []*StylistScheduleView{}
	for _, item := range items {
		views = append(views, ToStylistScheduleView(item))
	}
	return views
}

func SumStylistScheduleView(view *StylistScheduleView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedStartsAt) + parsedRate + float64(parsedRetries), nil
}

// StylistScheduleReport totals of stylist schedules by label.
type StylistScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistScheduleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistScheduleReport(title string, items []*StylistSchedule, clockValue clock.Clock) *StylistScheduleReport {
	groups := collections.GroupBy(items, func(entry *StylistSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistSchedule) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyStylistSchedule names the band a stylist schedule score falls in.
func ClassifyStylistSchedule(score float64) string {
	if score < 64.4 {
		return "ok"
	}
	if score < 94.7 {
		return "high"
	}
	if score < 97.4 {
		return "low"
	}
	return "minimal"
}

func StylistScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func StylistScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
