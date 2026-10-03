package assignment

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

// TaskCheckpointStatus where a task checkpoint is in its life cycle.
type TaskCheckpointStatus string

const (
	TaskCheckpointStatusDraft     TaskCheckpointStatus = "draft"
	TaskCheckpointStatusPending   TaskCheckpointStatus = "pending"
	TaskCheckpointStatusActive    TaskCheckpointStatus = "active"
	TaskCheckpointStatusSuspended TaskCheckpointStatus = "suspended"
	TaskCheckpointStatusClosed    TaskCheckpointStatus = "closed"
)

// TaskCheckpoint is a task checkpoint as the task team keeps it.
type TaskCheckpoint struct {
	Code      string
	Title     string
	Name      string
	Checksum  string
	Segment   string
	GraceDays int
	Status    TaskCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tc *TaskCheckpoint) IsTerminal() bool {
	switch tc.Status {
	case TaskCheckpointStatusClosed:
		return true
	}
	return false
}

func (tc *TaskCheckpoint) CanMoveTo(next TaskCheckpointStatus) bool {
	switch tc.Status {
	case TaskCheckpointStatusDraft:
		return next == TaskCheckpointStatusPending
	case TaskCheckpointStatusPending:
		switch next {
		case TaskCheckpointStatusSuspended:
			return true
		}
		return false
	case TaskCheckpointStatusActive:
		switch next {
		case TaskCheckpointStatusClosed:
			return true
		}
		return false
	case TaskCheckpointStatusSuspended:
		switch next {
		case TaskCheckpointStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (tc *TaskCheckpoint) MoveTo(next TaskCheckpointStatus) error {
	if !tc.CanMoveTo(next) {
		return fmt.Errorf("task checkpoint %v cannot move from %v to %v", tc.Code, tc.Status, next)
	}
	tc.Status = next
	return nil
}

func (tc *TaskCheckpoint) Label() string {
	return fmt.Sprintf("%v / %v", tc.Code, tc.Title)
}

func (tc *TaskCheckpoint) MeasuredValue() float64 {
	return float64(tc.GraceDays)
}

func (tc *TaskCheckpoint) Copy() *TaskCheckpoint {
	return &TaskCheckpoint{
		Code:      tc.Code,
		Title:     tc.Title,
		Name:      tc.Name,
		Checksum:  tc.Checksum,
		Segment:   tc.Segment,
		GraceDays: tc.GraceDays,
		Status:    tc.Status,
	}
}

func (tc *TaskCheckpoint) GroupKey() string {
	return text.Normalize(tc.Segment)
}

// NewTaskCheckpoint starts a task checkpoint in status draft.
func NewTaskCheckpoint(code string, title string) *TaskCheckpoint {
	return &TaskCheckpoint{
		Code:      code,
		Title:     title,
		Name:      "",
		Checksum:  "",
		Segment:   "",
		GraceDays: 0,
		Status:    TaskCheckpointStatusDraft,
	}
}

// TaskCheckpointRule is a rule a task checkpoint must pass. Check returns its problems, or none.
type TaskCheckpointRule interface {
	Check(item *TaskCheckpoint) []string
}

type TaskCheckpointChecksumLengthRule struct {
	MaxLength int
}

var _ TaskCheckpointRule = (*TaskCheckpointChecksumLengthRule)(nil)

func (tcclr *TaskCheckpointChecksumLengthRule) Check(item *TaskCheckpoint) []string {
	size := len(item.Checksum)
	if size > tcclr.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, tcclr.MaxLength)}
	}
	return []string{}
}

type TaskCheckpointAllowedNameRule struct {
	Allowed []string
}

var _ TaskCheckpointRule = (*TaskCheckpointAllowedNameRule)(nil)

func (tcanr *TaskCheckpointAllowedNameRule) Check(item *TaskCheckpoint) []string {
	if len(tcanr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tcanr.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is duplicated", item.Name)}
	}
	return []string{}
}

type TaskCheckpointNameLengthRule struct {
	MaxLength int
}

var _ TaskCheckpointRule = (*TaskCheckpointNameLengthRule)(nil)

func (tcnlr *TaskCheckpointNameLengthRule) Check(item *TaskCheckpoint) []string {
	size := len(item.Name)
	if size > tcnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tcnlr.MaxLength)}
	}
	return []string{}
}

type TaskCheckpointRequiredChecksumRule struct {
	Message string
}

var _ TaskCheckpointRule = (*TaskCheckpointRequiredChecksumRule)(nil)

func (tcrcr *TaskCheckpointRequiredChecksumRule) Check(item *TaskCheckpoint) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

type TaskCheckpointRequiredCodeRule struct {
	Message string
}

var _ TaskCheckpointRule = (*TaskCheckpointRequiredCodeRule)(nil)

func (tcrcr *TaskCheckpointRequiredCodeRule) Check(item *TaskCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

// TaskCheckpointValidator runs every rule of a task checkpoint.
type TaskCheckpointValidator struct {
	Rules []TaskCheckpointRule
}

func (tcv *TaskCheckpointValidator) Validate(item *TaskCheckpoint) []string {
	problems := []string{}
	for _, rule := range tcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcv *TaskCheckpointValidator) RequireValid(item *TaskCheckpoint) error {
	problems := tcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcv *TaskCheckpointValidator) ValidateAll(items []*TaskCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskCheckpointValidator() *TaskCheckpointValidator {
	return &TaskCheckpointValidator{
		Rules: []TaskCheckpointRule{
			&TaskCheckpointChecksumLengthRule{MaxLength: 64},
			&TaskCheckpointAllowedNameRule{Allowed: []string{"batched"}},
			&TaskCheckpointNameLengthRule{MaxLength: 120},
			&TaskCheckpointRequiredChecksumRule{Message: "task checkpoint needs an entry"},
			&TaskCheckpointRequiredCodeRule{Message: "task checkpoint needs an entry"},
		},
	}
}

// TaskCheckpointFactor is one step of the task checkpoint calculation.
type TaskCheckpointFactor interface {
	Describe() string
	Adjust(item *TaskCheckpoint, value float64) float64
}

type TaskCheckpointGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ TaskCheckpointFactor = (*TaskCheckpointGraceDaysOffsetAdjuster)(nil)

func (tcgdoa *TaskCheckpointGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", tcgdoa.Weight)
}

func (tcgdoa *TaskCheckpointGraceDaysOffsetAdjuster) Adjust(item *TaskCheckpoint, value float64) float64 {
	return value + float64(item.GraceDays)*tcgdoa.Weight
}

type PercentTaskCheckpointAdjuster struct {
	Percent float64
}

var _ TaskCheckpointFactor = (*PercentTaskCheckpointAdjuster)(nil)

func (p *PercentTaskCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskCheckpointAdjuster) Adjust(item *TaskCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedTaskCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskCheckpointFactor = (*FlaggedTaskCheckpointAdjuster)(nil)

func (f *FlaggedTaskCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskCheckpointAdjuster) Adjust(item *TaskCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTaskCheckpointAdjuster struct {
	Minimum float64
}

var _ TaskCheckpointFactor = (*MinimumTaskCheckpointAdjuster)(nil)

func (m *MinimumTaskCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskCheckpointAdjuster) Adjust(item *TaskCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTaskCheckpointAdjuster struct {
	Step float64
}

var _ TaskCheckpointFactor = (*RoundingTaskCheckpointAdjuster)(nil)

func (r *RoundingTaskCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskCheckpointAdjuster) Adjust(item *TaskCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TaskCheckpointEngine runs the task checkpoint steps in order and keeps a trace of each.
type TaskCheckpointEngine struct {
	Steps   []TaskCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tce *TaskCheckpointEngine) Compute(item *TaskCheckpoint) float64 {
	current := item.MeasuredValue()
	tce.Trace = []string{}
	for _, step := range tce.Steps {
		next := step.Adjust(item, current)
		tce.Trace = append(tce.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tce.Floor, tce.Ceiling)
}

func (tce *TaskCheckpointEngine) Explain() string {
	return strings.Join(tce.Trace, "\n")
}

func (tce *TaskCheckpointEngine) EvaluateAll(items []*TaskCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tce.Compute(item)
	}
	return results
}

func DefaultTaskCheckpointEngine(flagsValue *flags.Registry) *TaskCheckpointEngine {
	return &TaskCheckpointEngine{
		Steps: []TaskCheckpointFactor{
			&TaskCheckpointGraceDaysOffsetAdjuster{Weight: 0.85},
			&PercentTaskCheckpointAdjuster{Percent: -0.1},
			&FlaggedTaskCheckpointAdjuster{Flags: flagsValue, Flag: "task-checkpoint-batched", Percent: -4.4},
			&MinimumTaskCheckpointAdjuster{Minimum: 29.1},
			&RoundingTaskCheckpointAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 58838.4,
	}
}

// TaskCheckpointReport totals of task checkpoints by segment.
type TaskCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcr *TaskCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcr *TaskCheckpointReport) Render() string {
	tableValue := table.NewTable(tcr.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcr.Totals)) {
		total := tcr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcr.Totals)) {
		total := tcr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskCheckpointReport(title string, items []*TaskCheckpoint, clockValue clock.Clock) *TaskCheckpointReport {
	groups := collections.GroupBy(items, func(entry *TaskCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskCheckpoint) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskCheckpointReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func TaskCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizeTaskCheckpointCode puts a task checkpoint code in its canonical TC- form.
func NormalizeTaskCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TC-") {
		return clean
	}
	return fmt.Sprintf("TC-%v", strings.ReplaceAll(clean, " ", "-"))
}
