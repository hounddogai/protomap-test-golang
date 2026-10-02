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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeScheduleStatus where a dispute schedule is in its life cycle.
type DisputeScheduleStatus string

const (
	DisputeScheduleStatusPlanned    DisputeScheduleStatus = "planned"
	DisputeScheduleStatusScheduled  DisputeScheduleStatus = "scheduled"
	DisputeScheduleStatusInProgress DisputeScheduleStatus = "in_progress"
	DisputeScheduleStatusCompleted  DisputeScheduleStatus = "completed"
	DisputeScheduleStatusCancelled  DisputeScheduleStatus = "cancelled"
)

// DisputeSchedule is one dispute schedule, with what the planners need to act on it.
type DisputeSchedule struct {
	Code      string
	Label     string
	Discount  float64
	Segment   string
	ShelfCode string
	Ratio     float64
	Phone     string
	Priority  int
	OwnerID   string
	Status    DisputeScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeSchedule) IsTerminal() bool {
	switch d.Status {
	case DisputeScheduleStatusCancelled:
		return true
	}
	return false
}

func (d *DisputeSchedule) CanMoveTo(next DisputeScheduleStatus) bool {
	switch d.Status {
	case DisputeScheduleStatusPlanned:
		switch next {
		case DisputeScheduleStatusScheduled, DisputeScheduleStatusCompleted:
			return true
		}
		return false
	case DisputeScheduleStatusScheduled:
		switch next {
		case DisputeScheduleStatusCompleted:
			return true
		}
		return false
	case DisputeScheduleStatusInProgress:
		switch next {
		case DisputeScheduleStatusCompleted:
			return true
		}
		return false
	case DisputeScheduleStatusCompleted:
		return next == DisputeScheduleStatusCancelled
	}
	return false
}

func (d *DisputeSchedule) MoveTo(next DisputeScheduleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute schedule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "dispute schedule", d.Code)
}

func (d *DisputeSchedule) WeightedLoad() float64 {
	return math.Round((d.Ratio-d.Discount)*100) / 100
}

func (d *DisputeSchedule) Copy() *DisputeSchedule {
	return &DisputeSchedule{
		Code:      d.Code,
		Label:     d.Label,
		Discount:  d.Discount,
		Segment:   d.Segment,
		ShelfCode: d.ShelfCode,
		Ratio:     d.Ratio,
		Phone:     d.Phone,
		Priority:  d.Priority,
		OwnerID:   d.OwnerID,
		Status:    d.Status,
	}
}

func (d *DisputeSchedule) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeSchedule starts a dispute schedule in status planned.
func NewDisputeSchedule(code string, label string) *DisputeSchedule {
	return &DisputeSchedule{
		Code:      code,
		Label:     label,
		Discount:  0.0,
		Segment:   "",
		ShelfCode: "",
		Ratio:     0.0,
		Phone:     "",
		Priority:  0,
		OwnerID:   "",
		Status:    DisputeScheduleStatusPlanned,
	}
}

// DisputeScheduleRule is a rule a dispute schedule must pass. Check returns its problems, or none.
type DisputeScheduleRule interface {
	Check(item *DisputeSchedule) []string
}

type DisputeScheduleShelfCodeLengthRule struct {
	MaxLength int
}

var _ DisputeScheduleRule = (*DisputeScheduleShelfCodeLengthRule)(nil)

func (d *DisputeScheduleShelfCodeLengthRule) Check(item *DisputeSchedule) []string {
	size := len(item.ShelfCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeSchedulePriorityRangeRule struct {
	Min int
	Max int
}

var _ DisputeScheduleRule = (*DisputeSchedulePriorityRangeRule)(nil)

func (d *DisputeSchedulePriorityRangeRule) Check(item *DisputeSchedule) []string {
	value := item.Priority
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, d.Max))
	}
	return problems
}

type DisputeScheduleAllowedShelfCodeRule struct {
	Allowed []string
}

var _ DisputeScheduleRule = (*DisputeScheduleAllowedShelfCodeRule)(nil)

func (d *DisputeScheduleAllowedShelfCodeRule) Check(item *DisputeSchedule) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is blocked", item.ShelfCode)}
	}
	return []string{}
}

type DisputeScheduleRequiredLabelRule struct {
	Message string
}

var _ DisputeScheduleRule = (*DisputeScheduleRequiredLabelRule)(nil)

func (d *DisputeScheduleRequiredLabelRule) Check(item *DisputeSchedule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeScheduleRequiredCodeRule struct {
	Message string
}

var _ DisputeScheduleRule = (*DisputeScheduleRequiredCodeRule)(nil)

func (d *DisputeScheduleRequiredCodeRule) Check(item *DisputeSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeScheduleValidator runs every rule of a dispute schedule.
type DisputeScheduleValidator struct {
	Rules []DisputeScheduleRule
}

func (d *DisputeScheduleValidator) Validate(item *DisputeSchedule) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeScheduleValidator) RequireValid(item *DisputeSchedule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeScheduleValidator) ValidateAll(items []*DisputeSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeScheduleValidator() *DisputeScheduleValidator {
	return &DisputeScheduleValidator{
		Rules: []DisputeScheduleRule{
			&DisputeScheduleShelfCodeLengthRule{MaxLength: 255},
			&DisputeSchedulePriorityRangeRule{Min: 120, Max: 86400},
			&DisputeScheduleAllowedShelfCodeRule{Allowed: []string{"pending", "seasonal", "adaptive"}},
			&DisputeScheduleRequiredLabelRule{Message: "dispute schedule needs an entry"},
			&DisputeScheduleRequiredCodeRule{Message: "dispute schedule needs a value"},
		},
	}
}

// DisputeScheduleAdjuster is one step of the dispute schedule calculation.
type DisputeScheduleAdjuster interface {
	Describe() string
	Adjust(item *DisputeSchedule, value float64) float64
}

type DisputeScheduleRatioOffsetAdjuster struct {
	Weight float64
}

var _ DisputeScheduleAdjuster = (*DisputeScheduleRatioOffsetAdjuster)(nil)

func (d *DisputeScheduleRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", d.Weight)
}

func (d *DisputeScheduleRatioOffsetAdjuster) Adjust(item *DisputeSchedule, value float64) float64 {
	return value + item.Ratio*d.Weight
}

type TieredDisputeScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeScheduleAdjuster = (*TieredDisputeScheduleAdjuster)(nil)

func (tdsa *TieredDisputeScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdsa.Bounds))
}

func (tdsa *TieredDisputeScheduleAdjuster) Adjust(item *DisputeSchedule, value float64) float64 {
	for index := range len(tdsa.Bounds) {
		if value <= tdsa.Bounds[index] && index < len(tdsa.Rates) {
			return value * tdsa.Rates[index]
		}
	}
	return value
}

type SegmentDisputeScheduleAdjuster struct {
	Factors map[string]float64
}

var _ DisputeScheduleAdjuster = (*SegmentDisputeScheduleAdjuster)(nil)

func (s *SegmentDisputeScheduleAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDisputeScheduleAdjuster) Adjust(item *DisputeSchedule, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DisputeScheduleEngine runs the dispute schedule steps in order and keeps a trace of each.
type DisputeScheduleEngine struct {
	Steps   []DisputeScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeScheduleEngine) Evaluate(item *DisputeSchedule) float64 {
	current := item.WeightedLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeScheduleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeScheduleEngine) EvaluateAll(items []*DisputeSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeScheduleEngine() *DisputeScheduleEngine {
	return &DisputeScheduleEngine{
		Steps: []DisputeScheduleAdjuster{
			&DisputeScheduleRatioOffsetAdjuster{Weight: 0.61},
			&TieredDisputeScheduleAdjuster{
				Bounds: []float64{1805.0, 2349.0, 4677.0, 9144.0},
				Rates:  []float64{1.07, 0.97, 0.81, 0.91},
			},
			&SegmentDisputeScheduleAdjuster{
				Factors: map[string]float64{"north": 1.18, "online": 0.9, "east": 0.75},
			},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 96385.4,
	}
}

// DisputeScheduleView how screens and exports show a dispute schedule.
type DisputeScheduleView struct {
	Code         string
	Label        string
	DiscountText string
	Segment      string
	ShelfCode    string
	Ratio        string
	Phone        string
	Priority     string
	OwnerID      string
	StatusLabel  string
}

func ToDisputeScheduleView(item *DisputeSchedule) *DisputeScheduleView {
	return &DisputeScheduleView{
		Code:         item.Code,
		Label:        item.Label,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Segment:      item.Segment,
		ShelfCode:    item.ShelfCode,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Phone:        item.Phone,
		Priority:     strconv.Itoa(item.Priority),
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeScheduleViews(items []*DisputeSchedule) []*DisputeScheduleView {
	views := []*DisputeScheduleView{}
	for _, item := range items {
		views = append(views, ToDisputeScheduleView(item))
	}
	return views
}

func SumDisputeScheduleView(view *DisputeScheduleView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedDiscount + parsedRatio + float64(parsedPriority), nil
}

// DisputeScheduleReport totals of dispute schedules by segment.
type DisputeScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeScheduleReport) Render() string {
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

func BuildDisputeScheduleReport(title string, items []*DisputeSchedule, clockValue clock.Clock) *DisputeScheduleReport {
	groups := collections.GroupBy(items, func(entry *DisputeSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeSchedule) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func DisputeScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeDisputeScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DisputeScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DisputeScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
