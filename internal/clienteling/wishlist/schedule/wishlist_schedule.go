// Package schedule holds the wishlist schedule records of clienteling's wishlist work, and the rules, stores,
// and calculations around them.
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

// WishlistScheduleStatus where a wishlist schedule is in its life cycle.
type WishlistScheduleStatus string

const (
	WishlistScheduleStatusCreated   WishlistScheduleStatus = "created"
	WishlistScheduleStatusValidated WishlistScheduleStatus = "validated"
	WishlistScheduleStatusPublished WishlistScheduleStatus = "published"
	WishlistScheduleStatusRetired   WishlistScheduleStatus = "retired"
)

// WishlistSchedule is a wishlist schedule. Its code is unique within a tenant.
type WishlistSchedule struct {
	Code      string
	Label     string
	Margin    float64
	BatchSize int
	Attempts  int
	Pinned    bool
	CreatedAt int
	Status    WishlistScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistSchedule) IsTerminal() bool {
	switch w.Status {
	case WishlistScheduleStatusRetired:
		return true
	}
	return false
}

func (w *WishlistSchedule) CanMoveTo(next WishlistScheduleStatus) bool {
	switch w.Status {
	case WishlistScheduleStatusCreated:
		switch next {
		case WishlistScheduleStatusValidated:
			return true
		}
		return false
	case WishlistScheduleStatusValidated:
		switch next {
		case WishlistScheduleStatusPublished, WishlistScheduleStatusRetired:
			return true
		}
		return false
	case WishlistScheduleStatusPublished:
		switch next {
		case WishlistScheduleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistSchedule) MoveTo(next WishlistScheduleStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist schedule %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.CreatedAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Label)
}

func (w *WishlistSchedule) NetExposure() float64 {
	return math.Round((float64(w.Attempts)+float64(w.BatchSize))*100) / 100
}

func (w *WishlistSchedule) Copy() *WishlistSchedule {
	return &WishlistSchedule{
		Code:      w.Code,
		Label:     w.Label,
		Margin:    w.Margin,
		BatchSize: w.BatchSize,
		Attempts:  w.Attempts,
		Pinned:    w.Pinned,
		CreatedAt: w.CreatedAt,
		Status:    w.Status,
	}
}

func (w *WishlistSchedule) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistSchedule starts a wishlist schedule in status created.
func NewWishlistSchedule(code string, label string) *WishlistSchedule {
	return &WishlistSchedule{
		Code:      code,
		Label:     label,
		Margin:    0.0,
		BatchSize: 0,
		Attempts:  0,
		Pinned:    false,
		CreatedAt: 0,
		Status:    WishlistScheduleStatusCreated,
	}
}

// WishlistScheduleRule is a rule a wishlist schedule must pass. Check returns its problems, or none.
type WishlistScheduleRule interface {
	Check(item *WishlistSchedule) []string
}

type WishlistSchedulePinnedGuardRule struct {
	Limit float64
}

var _ WishlistScheduleRule = (*WishlistSchedulePinnedGuardRule)(nil)

func (w *WishlistSchedulePinnedGuardRule) Check(item *WishlistSchedule) []string {
	if item.Pinned && item.Margin > w.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while pinned", item.Margin, w.Limit)}
	}
	return []string{}
}

type WishlistScheduleRequiredCodeRule struct {
	Message string
}

var _ WishlistScheduleRule = (*WishlistScheduleRequiredCodeRule)(nil)

func (w *WishlistScheduleRequiredCodeRule) Check(item *WishlistSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistScheduleBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ WishlistScheduleRule = (*WishlistScheduleBatchSizeRangeRule)(nil)

func (w *WishlistScheduleBatchSizeRangeRule) Check(item *WishlistSchedule) []string {
	value := item.BatchSize
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WishlistScheduleValidator runs every rule of a wishlist schedule.
type WishlistScheduleValidator struct {
	Rules []WishlistScheduleRule
}

func (w *WishlistScheduleValidator) Validate(item *WishlistSchedule) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistScheduleValidator) RequireValid(item *WishlistSchedule) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistScheduleValidator) ValidateAll(items []*WishlistSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistScheduleValidator() *WishlistScheduleValidator {
	return &WishlistScheduleValidator{
		Rules: []WishlistScheduleRule{
			&WishlistSchedulePinnedGuardRule{Limit: 8.6},
			&WishlistScheduleRequiredCodeRule{Message: "wishlist schedule needs an entry"},
			&WishlistScheduleBatchSizeRangeRule{Min: 64, Max: 3600},
		},
	}
}

// WishlistScheduleStep is one step of the wishlist schedule calculation.
type WishlistScheduleStep interface {
	Describe() string
	Adjust(item *WishlistSchedule, value float64) float64
}

type FlaggedWishlistScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistScheduleStep = (*FlaggedWishlistScheduleAdjuster)(nil)

func (f *FlaggedWishlistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistScheduleAdjuster) Adjust(item *WishlistSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapWishlistScheduleAdjuster struct {
	Cap float64
}

var _ WishlistScheduleStep = (*CapWishlistScheduleAdjuster)(nil)

func (c *CapWishlistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistScheduleAdjuster) Adjust(item *WishlistSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumWishlistScheduleAdjuster struct {
	Minimum float64
}

var _ WishlistScheduleStep = (*MinimumWishlistScheduleAdjuster)(nil)

func (m *MinimumWishlistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistScheduleAdjuster) Adjust(item *WishlistSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentWishlistScheduleAdjuster struct {
	Percent float64
}

var _ WishlistScheduleStep = (*PercentWishlistScheduleAdjuster)(nil)

func (p *PercentWishlistScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistScheduleAdjuster) Adjust(item *WishlistSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WishlistScheduleEngine runs the wishlist schedule steps in order and keeps a trace of each.
type WishlistScheduleEngine struct {
	Steps   []WishlistScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistScheduleEngine) Price(item *WishlistSchedule) float64 {
	current := item.NetExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WishlistScheduleEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistScheduleEngine) EvaluateAll(items []*WishlistSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWishlistScheduleEngine(flagsValue *flags.Registry) *WishlistScheduleEngine {
	return &WishlistScheduleEngine{
		Steps: []WishlistScheduleStep{
			&FlaggedWishlistScheduleAdjuster{Flags: flagsValue, Flag: "wishlist-schedule-legacy", Percent: 1.2},
			&CapWishlistScheduleAdjuster{Cap: 35187.0},
			&MinimumWishlistScheduleAdjuster{Minimum: 33.9},
			&PercentWishlistScheduleAdjuster{Percent: -0.1},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 54236.4,
	}
}

// WishlistScheduleReport totals of wishlist schedules by label.
type WishlistScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistScheduleReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistScheduleReport(title string, items []*WishlistSchedule, clockValue clock.Clock) *WishlistScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &WishlistScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeWishlistScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WishlistScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeWishlistScheduleCode puts a wishlist schedule code in its canonical WS- form.
func NormalizeWishlistScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WS-") {
		return clean
	}
	return fmt.Sprintf("WS-%v", strings.ReplaceAll(clean, " ", "-"))
}
