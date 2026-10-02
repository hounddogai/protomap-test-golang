package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffSnapshotStatus where a handoff snapshot is in its life cycle.
type HandoffSnapshotStatus string

const (
	HandoffSnapshotStatusNew     HandoffSnapshotStatus = "new"
	HandoffSnapshotStatusQueued  HandoffSnapshotStatus = "queued"
	HandoffSnapshotStatusRunning HandoffSnapshotStatus = "running"
	HandoffSnapshotStatusDone    HandoffSnapshotStatus = "done"
	HandoffSnapshotStatusFailed  HandoffSnapshotStatus = "failed"
)

// HandoffSnapshot is the record of a handoff snapshot and its current status.
type HandoffSnapshot struct {
	Code            string
	Name            string
	Ceiling         float64
	PromoCode       string
	Channel         string
	StoreID         string
	DurationMinutes int
	Description     string
	Label           string
	Status          HandoffSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffSnapshot) IsTerminal() bool {
	switch h.Status {
	case HandoffSnapshotStatusFailed:
		return true
	}
	return false
}

func (h *HandoffSnapshot) CanMoveTo(next HandoffSnapshotStatus) bool {
	switch h.Status {
	case HandoffSnapshotStatusNew:
		return next == HandoffSnapshotStatusRunning || next == HandoffSnapshotStatusDone
	case HandoffSnapshotStatusQueued:
		switch next {
		case HandoffSnapshotStatusRunning:
			return true
		}
		return false
	case HandoffSnapshotStatusRunning:
		switch next {
		case HandoffSnapshotStatusDone, HandoffSnapshotStatusFailed:
			return true
		}
		return false
	case HandoffSnapshotStatusDone:
		switch next {
		case HandoffSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffSnapshot) MoveTo(next HandoffSnapshotStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff snapshot %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoffSnapshot) AdjustedVolume() float64 {
	return math.Round((h.Ceiling-float64(h.DurationMinutes))*100) / 100
}

func (h *HandoffSnapshot) Copy() *HandoffSnapshot {
	return &HandoffSnapshot{
		Code:            h.Code,
		Name:            h.Name,
		Ceiling:         h.Ceiling,
		PromoCode:       h.PromoCode,
		Channel:         h.Channel,
		StoreID:         h.StoreID,
		DurationMinutes: h.DurationMinutes,
		Description:     h.Description,
		Label:           h.Label,
		Status:          h.Status,
	}
}

func (h *HandoffSnapshot) GroupKey() string {
	return text.Normalize(h.Channel)
}

// NewHandoffSnapshot starts a handoff snapshot in status new.
func NewHandoffSnapshot(code string, name string) *HandoffSnapshot {
	return &HandoffSnapshot{
		Code:            code,
		Name:            name,
		Ceiling:         0.0,
		PromoCode:       "",
		Channel:         "",
		StoreID:         "",
		DurationMinutes: 0,
		Description:     "",
		Label:           "",
		Status:          HandoffSnapshotStatusNew,
	}
}

// HandoffSnapshotRule is a rule a handoff snapshot must pass. Check returns its problems, or none.
type HandoffSnapshotRule interface {
	Check(item *HandoffSnapshot) []string
}

type HandoffSnapshotRequiredCodeRule struct {
	Message string
}

var _ HandoffSnapshotRule = (*HandoffSnapshotRequiredCodeRule)(nil)

func (h *HandoffSnapshotRequiredCodeRule) Check(item *HandoffSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffSnapshotCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffSnapshotRule = (*HandoffSnapshotCeilingRangeRule)(nil)

func (h *HandoffSnapshotCeilingRangeRule) Check(item *HandoffSnapshot) []string {
	value := item.Ceiling
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffSnapshotRequiredChannelRule struct {
	Message string
}

var _ HandoffSnapshotRule = (*HandoffSnapshotRequiredChannelRule)(nil)

func (h *HandoffSnapshotRequiredChannelRule) Check(item *HandoffSnapshot) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffSnapshotValidator runs every rule of a handoff snapshot.
type HandoffSnapshotValidator struct {
	Rules []HandoffSnapshotRule
}

func (h *HandoffSnapshotValidator) Validate(item *HandoffSnapshot) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffSnapshotValidator) RequireValid(item *HandoffSnapshot) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffSnapshotValidator) ValidateAll(items []*HandoffSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffSnapshotValidator() *HandoffSnapshotValidator {
	return &HandoffSnapshotValidator{
		Rules: []HandoffSnapshotRule{
			&HandoffSnapshotRequiredCodeRule{Message: "handoff snapshot needs a value"},
			&HandoffSnapshotCeilingRangeRule{Min: 8.3, Max: 4879.8},
			&HandoffSnapshotRequiredChannelRule{Message: "handoff snapshot needs a value"},
		},
	}
}

// HandoffSnapshotModifier is one step of the handoff snapshot calculation.
type HandoffSnapshotModifier interface {
	Describe() string
	Adjust(item *HandoffSnapshot, value float64) float64
}

type HandoffSnapshotCeilingOffsetAdjuster struct {
	Weight float64
}

var _ HandoffSnapshotModifier = (*HandoffSnapshotCeilingOffsetAdjuster)(nil)

func (h *HandoffSnapshotCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", h.Weight)
}

func (h *HandoffSnapshotCeilingOffsetAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	return value + item.Ceiling*h.Weight
}

type PercentHandoffSnapshotAdjuster struct {
	Percent float64
}

var _ HandoffSnapshotModifier = (*PercentHandoffSnapshotAdjuster)(nil)

func (p *PercentHandoffSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffSnapshotAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingHandoffSnapshotAdjuster struct {
	Step float64
}

var _ HandoffSnapshotModifier = (*RoundingHandoffSnapshotAdjuster)(nil)

func (r *RoundingHandoffSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffSnapshotAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedHandoffSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffSnapshotModifier = (*FlaggedHandoffSnapshotAdjuster)(nil)

func (f *FlaggedHandoffSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffSnapshotAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredHandoffSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffSnapshotModifier = (*TieredHandoffSnapshotAdjuster)(nil)

func (thsa *TieredHandoffSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoffSnapshotAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type MinimumHandoffSnapshotAdjuster struct {
	Minimum float64
}

var _ HandoffSnapshotModifier = (*MinimumHandoffSnapshotAdjuster)(nil)

func (m *MinimumHandoffSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffSnapshotAdjuster) Adjust(item *HandoffSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoffSnapshotEngine runs the handoff snapshot steps in order and keeps a trace of each.
type HandoffSnapshotEngine struct {
	Steps   []HandoffSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffSnapshotEngine) Run(item *HandoffSnapshot) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffSnapshotEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffSnapshotEngine) EvaluateAll(items []*HandoffSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffSnapshotEngine(flagsValue *flags.Registry) *HandoffSnapshotEngine {
	return &HandoffSnapshotEngine{
		Steps: []HandoffSnapshotModifier{
			&HandoffSnapshotCeilingOffsetAdjuster{Weight: 1.7},
			&PercentHandoffSnapshotAdjuster{Percent: -3.2},
			&RoundingHandoffSnapshotAdjuster{Step: 0.1},
			&FlaggedHandoffSnapshotAdjuster{Flags: flagsValue, Flag: "handoff-snapshot-scheduled", Percent: 6.0},
			&TieredHandoffSnapshotAdjuster{
				Bounds: []float64{4003.0, 7640.0, 9694.0},
				Rates:  []float64{0.91, 1.13, 0.97},
			},
			&MinimumHandoffSnapshotAdjuster{Minimum: 8.5},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 64106.3,
	}
}

// HandoffSnapshotReport totals of handoff snapshots by channel.
type HandoffSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffSnapshotReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoffSnapshotReport(title string, items []*HandoffSnapshot, clockValue clock.Clock) *HandoffSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &HandoffSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffSnapshotBudgetFit counts how many amounts fit in a budget of 27222.0, in order.
func HandoffSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27222.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeHandoffSnapshotCode puts a handoff snapshot code in its canonical HS- form.
func NormalizeHandoffSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HS-") {
		return clean
	}
	return fmt.Sprintf("HS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeHandoffSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeHandoffSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeHandoffSnapshot() int {
	policy := retry.DefaultPolicy("handoff-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
