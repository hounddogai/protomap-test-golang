// Package profile holds the lenient settlement profile records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package profile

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

// LenientSettlementProfileStatus where a lenient settlement profile is in its life cycle.
type LenientSettlementProfileStatus string

const (
	LenientSettlementProfileStatusIdle     LenientSettlementProfileStatus = "idle"
	LenientSettlementProfileStatusWarming  LenientSettlementProfileStatus = "warming"
	LenientSettlementProfileStatusReady    LenientSettlementProfileStatus = "ready"
	LenientSettlementProfileStatusDraining LenientSettlementProfileStatus = "draining"
	LenientSettlementProfileStatusStopped  LenientSettlementProfileStatus = "stopped"
)

// LenientSettlementProfile is the record of a lenient settlement profile and its current status.
type LenientSettlementProfile struct {
	Code        string
	Label       string
	Tags        []string
	Channel     string
	Region      string
	Budget      float64
	Active      bool
	Locale      string
	SKU         string
	Description string
	Status      LenientSettlementProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientSettlementProfile) IsTerminal() bool {
	switch l.Status {
	case LenientSettlementProfileStatusStopped:
		return true
	}
	return false
}

func (l *LenientSettlementProfile) CanMoveTo(next LenientSettlementProfileStatus) bool {
	switch l.Status {
	case LenientSettlementProfileStatusIdle:
		return next == LenientSettlementProfileStatusStopped
	case LenientSettlementProfileStatusWarming:
		switch next {
		case LenientSettlementProfileStatusReady:
			return true
		}
		return false
	case LenientSettlementProfileStatusReady:
		switch next {
		case LenientSettlementProfileStatusDraining:
			return true
		}
		return false
	case LenientSettlementProfileStatusDraining:
		switch next {
		case LenientSettlementProfileStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LenientSettlementProfile) MoveTo(next LenientSettlementProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient settlement profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientSettlementProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient settlement profile", l.Code)
}

func (l *LenientSettlementProfile) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LenientSettlementProfile) MeasuredValue() float64 {
	return l.Budget
}

func (l *LenientSettlementProfile) Copy() *LenientSettlementProfile {
	return &LenientSettlementProfile{
		Code:        l.Code,
		Label:       l.Label,
		Tags:        l.Tags,
		Channel:     l.Channel,
		Region:      l.Region,
		Budget:      l.Budget,
		Active:      l.Active,
		Locale:      l.Locale,
		SKU:         l.SKU,
		Description: l.Description,
		Status:      l.Status,
	}
}

func (l *LenientSettlementProfile) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLenientSettlementProfile starts a lenient settlement profile in status idle.
func NewLenientSettlementProfile(code string, label string) *LenientSettlementProfile {
	return &LenientSettlementProfile{
		Code:        code,
		Label:       label,
		Tags:        []string{},
		Channel:     "",
		Region:      "",
		Budget:      0.0,
		Active:      false,
		Locale:      "",
		SKU:         "",
		Description: "",
		Status:      LenientSettlementProfileStatusIdle,
	}
}

// LenientSettlementProfileStep is one step of the lenient settlement profile calculation.
type LenientSettlementProfileStep interface {
	Describe() string
	Adjust(item *LenientSettlementProfile, value float64) float64
}

type MinimumLenientSettlementProfileAdjuster struct {
	Minimum float64
}

var _ LenientSettlementProfileStep = (*MinimumLenientSettlementProfileAdjuster)(nil)

func (m *MinimumLenientSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientSettlementProfileAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LenientSettlementProfileBudgetOffsetAdjuster struct {
	Weight float64
}

var _ LenientSettlementProfileStep = (*LenientSettlementProfileBudgetOffsetAdjuster)(nil)

func (l *LenientSettlementProfileBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", l.Weight)
}

func (l *LenientSettlementProfileBudgetOffsetAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	return value + item.Budget*l.Weight
}

type RoundingLenientSettlementProfileAdjuster struct {
	Step float64
}

var _ LenientSettlementProfileStep = (*RoundingLenientSettlementProfileAdjuster)(nil)

func (r *RoundingLenientSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientSettlementProfileAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLenientSettlementProfileAdjuster struct {
	Percent float64
}

var _ LenientSettlementProfileStep = (*PercentLenientSettlementProfileAdjuster)(nil)

func (p *PercentLenientSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientSettlementProfileAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapLenientSettlementProfileAdjuster struct {
	Cap float64
}

var _ LenientSettlementProfileStep = (*CapLenientSettlementProfileAdjuster)(nil)

func (c *CapLenientSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientSettlementProfileAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedLenientSettlementProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientSettlementProfileStep = (*FlaggedLenientSettlementProfileAdjuster)(nil)

func (f *FlaggedLenientSettlementProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientSettlementProfileAdjuster) Adjust(item *LenientSettlementProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LenientSettlementProfileEngine runs the lenient settlement profile steps in order and keeps a trace of
// each.
type LenientSettlementProfileEngine struct {
	Steps   []LenientSettlementProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientSettlementProfileEngine) Compute(item *LenientSettlementProfile) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientSettlementProfileEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientSettlementProfileEngine) EvaluateAll(items []*LenientSettlementProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLenientSettlementProfileEngine(flagsValue *flags.Registry) *LenientSettlementProfileEngine {
	return &LenientSettlementProfileEngine{
		Steps: []LenientSettlementProfileStep{
			&MinimumLenientSettlementProfileAdjuster{Minimum: 13.3},
			&LenientSettlementProfileBudgetOffsetAdjuster{Weight: 0.26},
			&RoundingLenientSettlementProfileAdjuster{Step: 0.05},
			&PercentLenientSettlementProfileAdjuster{Percent: -7.2},
			&CapLenientSettlementProfileAdjuster{Cap: 29003.0},
			&FlaggedLenientSettlementProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-settlement-profile-global",
				Percent: 0.2,
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 79191.7,
	}
}

// LenientSettlementProfileView how screens and exports show a lenient settlement profile.
type LenientSettlementProfileView struct {
	Code        string
	Label       string
	Channel     string
	Region      string
	BudgetText  string
	Active      string
	Locale      string
	SKU         string
	Description string
	StatusLabel string
}

func ToLenientSettlementProfileView(item *LenientSettlementProfile) *LenientSettlementProfileView {
	return &LenientSettlementProfileView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 80),
		Channel:     item.Channel,
		Region:      item.Region,
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		Locale:      item.Locale,
		SKU:         text.Truncate(item.SKU, 64),
		Description: item.Description,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientSettlementProfileViews(items []*LenientSettlementProfile) []*LenientSettlementProfileView {
	views := []*LenientSettlementProfileView{}
	for _, item := range items {
		views = append(views, ToLenientSettlementProfileView(item))
	}
	return views
}

func SumLenientSettlementProfileView(view *LenientSettlementProfileView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

// LenientSettlementProfileReport totals of lenient settlement profiles by channel.
type LenientSettlementProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientSettlementProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientSettlementProfileReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientSettlementProfileReport(title string, items []*LenientSettlementProfile, clockValue clock.Clock) *LenientSettlementProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LenientSettlementProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLenientSettlementProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientSettlementProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
