// Package entry holds the rebate entry records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateEntryStatus where a rebate entry is in its life cycle.
type RebateEntryStatus string

const (
	RebateEntryStatusCreated   RebateEntryStatus = "created"
	RebateEntryStatusValidated RebateEntryStatus = "validated"
	RebateEntryStatusPublished RebateEntryStatus = "published"
	RebateEntryStatusRetired   RebateEntryStatus = "retired"
)

// RebateEntry is one rebate entry, with what the planners need to act on it.
type RebateEntry struct {
	Code      string
	Label     string
	Ratio     float64
	UpdatedAt int
	Visible   bool
	Timezone  string
	StartsAt  int
	Phone     string
	Notes     string
	Status    RebateEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateEntry) IsTerminal() bool {
	switch r.Status {
	case RebateEntryStatusRetired:
		return true
	}
	return false
}

func (r *RebateEntry) CanMoveTo(next RebateEntryStatus) bool {
	switch r.Status {
	case RebateEntryStatusCreated:
		switch next {
		case RebateEntryStatusRetired:
			return true
		}
		return false
	case RebateEntryStatusValidated:
		switch next {
		case RebateEntryStatusRetired:
			return true
		}
		return false
	case RebateEntryStatusPublished:
		switch next {
		case RebateEntryStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateEntry) MoveTo(next RebateEntryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate entry %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RebateEntry) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RebateEntry) NetExposure() float64 {
	return math.Round(float64(r.StartsAt)*r.Ratio*100) / 100
}

func (r *RebateEntry) Copy() *RebateEntry {
	return &RebateEntry{
		Code:      r.Code,
		Label:     r.Label,
		Ratio:     r.Ratio,
		UpdatedAt: r.UpdatedAt,
		Visible:   r.Visible,
		Timezone:  r.Timezone,
		StartsAt:  r.StartsAt,
		Phone:     r.Phone,
		Notes:     r.Notes,
		Status:    r.Status,
	}
}

func (r *RebateEntry) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRebateEntry starts a rebate entry in status created.
func NewRebateEntry(code string, label string) *RebateEntry {
	return &RebateEntry{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		UpdatedAt: 0,
		Visible:   false,
		Timezone:  "",
		StartsAt:  0,
		Phone:     "",
		Notes:     "",
		Status:    RebateEntryStatusCreated,
	}
}

// RebateEntryRule is a rule a rebate entry must pass. Check returns its problems, or none.
type RebateEntryRule interface {
	Check(item *RebateEntry) []string
}

type RebateEntryRequiredCodeRule struct {
	Message string
}

var _ RebateEntryRule = (*RebateEntryRequiredCodeRule)(nil)

func (r *RebateEntryRequiredCodeRule) Check(item *RebateEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateEntryVisibleGuardRule struct {
	Limit float64
}

var _ RebateEntryRule = (*RebateEntryVisibleGuardRule)(nil)

func (r *RebateEntryVisibleGuardRule) Check(item *RebateEntry) []string {
	if item.Visible && item.Ratio > r.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while visible", item.Ratio, r.Limit)}
	}
	return []string{}
}

type RebateEntryRequiredLabelRule struct {
	Message string
}

var _ RebateEntryRule = (*RebateEntryRequiredLabelRule)(nil)

func (r *RebateEntryRequiredLabelRule) Check(item *RebateEntry) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateEntryPhoneLengthRule struct {
	MaxLength int
}

var _ RebateEntryRule = (*RebateEntryPhoneLengthRule)(nil)

func (r *RebateEntryPhoneLengthRule) Check(item *RebateEntry) []string {
	size := len(item.Phone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateEntryLabelLengthRule struct {
	MaxLength int
}

var _ RebateEntryRule = (*RebateEntryLabelLengthRule)(nil)

func (r *RebateEntryLabelLengthRule) Check(item *RebateEntry) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateEntryValidator runs every rule of a rebate entry.
type RebateEntryValidator struct {
	Rules []RebateEntryRule
}

func (r *RebateEntryValidator) Validate(item *RebateEntry) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateEntryValidator) RequireValid(item *RebateEntry) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateEntryValidator) ValidateAll(items []*RebateEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateEntryValidator() *RebateEntryValidator {
	return &RebateEntryValidator{
		Rules: []RebateEntryRule{
			&RebateEntryRequiredCodeRule{Message: "rebate entry needs an entry"},
			&RebateEntryVisibleGuardRule{Limit: 3.2},
			&RebateEntryRequiredLabelRule{Message: "rebate entry needs an entry"},
			&RebateEntryPhoneLengthRule{MaxLength: 86400},
			&RebateEntryLabelLengthRule{MaxLength: 80},
		},
	}
}

// RebateEntryFactor is one step of the rebate entry calculation.
type RebateEntryFactor interface {
	Describe() string
	Adjust(item *RebateEntry, value float64) float64
}

type RebateEntryUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ RebateEntryFactor = (*RebateEntryUpdatedAtOffsetAdjuster)(nil)

func (r *RebateEntryUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", r.Weight)
}

func (r *RebateEntryUpdatedAtOffsetAdjuster) Adjust(item *RebateEntry, value float64) float64 {
	return value + float64(item.UpdatedAt)*r.Weight
}

type LabelRebateEntryAdjuster struct {
	Factors map[string]float64
}

var _ RebateEntryFactor = (*LabelRebateEntryAdjuster)(nil)

func (l *LabelRebateEntryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRebateEntryAdjuster) Adjust(item *RebateEntry, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumRebateEntryAdjuster struct {
	Minimum float64
}

var _ RebateEntryFactor = (*MinimumRebateEntryAdjuster)(nil)

func (m *MinimumRebateEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateEntryAdjuster) Adjust(item *RebateEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RebateEntryEngine runs the rebate entry steps in order and keeps a trace of each.
type RebateEntryEngine struct {
	Steps   []RebateEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateEntryEngine) Evaluate(item *RebateEntry) float64 {
	current := item.NetExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateEntryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateEntryEngine) EvaluateAll(items []*RebateEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateEntryEngine() *RebateEntryEngine {
	return &RebateEntryEngine{
		Steps: []RebateEntryFactor{
			&RebateEntryUpdatedAtOffsetAdjuster{Weight: 1.79},
			&LabelRebateEntryAdjuster{Factors: map[string]float64{"east": 0.84, "south": 0.72, "north": 0.97}},
			&MinimumRebateEntryAdjuster{Minimum: 43.2},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 91948.3,
	}
}

// RebateEntryReport totals of rebate entries by label.
type RebateEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateEntryReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateEntryReport(title string, items []*RebateEntry, clockValue clock.Clock) *RebateEntryReport {
	groups := collections.GroupBy(items, func(entryValue *RebateEntry) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *RebateEntry) float64 { return entryValue.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func RebateEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeRebateEntry runs the default retry policy against a probe that succeeds late.
func ProbeRebateEntry() int {
	policy := retry.DefaultPolicy("rebate-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
