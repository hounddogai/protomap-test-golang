package plan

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

// FeeRollupStatus where a fee rollup is in its life cycle.
type FeeRollupStatus string

const (
	FeeRollupStatusOpen     FeeRollupStatus = "open"
	FeeRollupStatusInReview FeeRollupStatus = "in_review"
	FeeRollupStatusResolved FeeRollupStatus = "resolved"
	FeeRollupStatusReopened FeeRollupStatus = "reopened"
	FeeRollupStatusArchived FeeRollupStatus = "archived"
)

// FeeRollup is the record of a fee rollup and its current status.
type FeeRollup struct {
	Code         string
	Title        string
	EndsAt       int
	ExpiresAt    int
	Discount     float64
	Quantity     int
	Segment      string
	Currency     string
	Limit        int
	Checksum     string
	LeadTimeDays int
	Status       FeeRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeRollup) IsTerminal() bool {
	switch f.Status {
	case FeeRollupStatusArchived:
		return true
	}
	return false
}

func (f *FeeRollup) CanMoveTo(next FeeRollupStatus) bool {
	switch f.Status {
	case FeeRollupStatusOpen:
		return next == FeeRollupStatusResolved
	case FeeRollupStatusInReview:
		switch next {
		case FeeRollupStatusReopened, FeeRollupStatusArchived:
			return true
		}
		return false
	case FeeRollupStatusResolved:
		switch next {
		case FeeRollupStatusReopened, FeeRollupStatusArchived:
			return true
		}
		return false
	case FeeRollupStatusReopened:
		return next == FeeRollupStatusArchived
	}
	return false
}

func (f *FeeRollup) MoveTo(next FeeRollupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee rollup %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FeeRollup) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FeeRollup) AdjustedExposure() float64 {
	return math.Round(float64(f.Limit)*f.Discount*100) / 100
}

func (f *FeeRollup) Copy() *FeeRollup {
	return &FeeRollup{
		Code:         f.Code,
		Title:        f.Title,
		EndsAt:       f.EndsAt,
		ExpiresAt:    f.ExpiresAt,
		Discount:     f.Discount,
		Quantity:     f.Quantity,
		Segment:      f.Segment,
		Currency:     f.Currency,
		Limit:        f.Limit,
		Checksum:     f.Checksum,
		LeadTimeDays: f.LeadTimeDays,
		Status:       f.Status,
	}
}

func (f *FeeRollup) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFeeRollup starts a fee rollup in status open.
func NewFeeRollup(code string, title string) *FeeRollup {
	return &FeeRollup{
		Code:         code,
		Title:        title,
		EndsAt:       0,
		ExpiresAt:    0,
		Discount:     0.0,
		Quantity:     0,
		Segment:      "",
		Currency:     "",
		Limit:        0,
		Checksum:     "",
		LeadTimeDays: 0,
		Status:       FeeRollupStatusOpen,
	}
}

// FeeRollupRule is a rule a fee rollup must pass. Check returns its problems, or none.
type FeeRollupRule interface {
	Check(item *FeeRollup) []string
}

type FeeRollupRequiredCodeRule struct {
	Message string
}

var _ FeeRollupRule = (*FeeRollupRequiredCodeRule)(nil)

func (f *FeeRollupRequiredCodeRule) Check(item *FeeRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeRollupCurrencyLengthRule struct {
	MaxLength int
}

var _ FeeRollupRule = (*FeeRollupCurrencyLengthRule)(nil)

func (f *FeeRollupCurrencyLengthRule) Check(item *FeeRollup) []string {
	size := len(item.Currency)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeRollupTitleLengthRule struct {
	MaxLength int
}

var _ FeeRollupRule = (*FeeRollupTitleLengthRule)(nil)

func (f *FeeRollupTitleLengthRule) Check(item *FeeRollup) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeRollupValidator runs every rule of a fee rollup.
type FeeRollupValidator struct {
	Rules []FeeRollupRule
}

func (f *FeeRollupValidator) Validate(item *FeeRollup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeRollupValidator) RequireValid(item *FeeRollup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeRollupValidator) ValidateAll(items []*FeeRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeRollupValidator() *FeeRollupValidator {
	return &FeeRollupValidator{
		Rules: []FeeRollupRule{
			&FeeRollupRequiredCodeRule{Message: "fee rollup needs a value"},
			&FeeRollupCurrencyLengthRule{MaxLength: 64},
			&FeeRollupTitleLengthRule{MaxLength: 64},
		},
	}
}

// FeeRollupModifier is one step of the fee rollup calculation.
type FeeRollupModifier interface {
	Describe() string
	Adjust(item *FeeRollup, value float64) float64
}

type CapFeeRollupAdjuster struct {
	Cap float64
}

var _ FeeRollupModifier = (*CapFeeRollupAdjuster)(nil)

func (c *CapFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	return min(value, c.Cap)
}

type TieredFeeRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeRollupModifier = (*TieredFeeRollupAdjuster)(nil)

func (tfra *TieredFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfra.Bounds))
}

func (tfra *TieredFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	for index := range len(tfra.Bounds) {
		if value <= tfra.Bounds[index] && index < len(tfra.Rates) {
			return value * tfra.Rates[index]
		}
	}
	return value
}

type PercentFeeRollupAdjuster struct {
	Percent float64
}

var _ FeeRollupModifier = (*PercentFeeRollupAdjuster)(nil)

func (p *PercentFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingFeeRollupAdjuster struct {
	Step float64
}

var _ FeeRollupModifier = (*RoundingFeeRollupAdjuster)(nil)

func (r *RoundingFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFeeRollupAdjuster struct {
	Minimum float64
}

var _ FeeRollupModifier = (*MinimumFeeRollupAdjuster)(nil)

func (m *MinimumFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFeeRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeRollupModifier = (*FlaggedFeeRollupAdjuster)(nil)

func (f *FlaggedFeeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeRollupAdjuster) Adjust(item *FeeRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FeeRollupEngine runs the fee rollup steps in order and keeps a trace of each.
type FeeRollupEngine struct {
	Steps   []FeeRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeRollupEngine) Run(item *FeeRollup) float64 {
	current := item.AdjustedExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FeeRollupEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeRollupEngine) EvaluateAll(items []*FeeRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFeeRollupEngine(flagsValue *flags.Registry) *FeeRollupEngine {
	return &FeeRollupEngine{
		Steps: []FeeRollupModifier{
			&CapFeeRollupAdjuster{Cap: 36076.0},
			&TieredFeeRollupAdjuster{Bounds: []float64{3623.0, 9402.0}, Rates: []float64{0.89, 0.86}},
			&PercentFeeRollupAdjuster{Percent: 14.4},
			&RoundingFeeRollupAdjuster{Step: 1.0},
			&MinimumFeeRollupAdjuster{Minimum: 0.3},
			&FlaggedFeeRollupAdjuster{Flags: flagsValue, Flag: "fee-rollup-regional", Percent: -2.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 82726.2,
	}
}

// FeeRollupReport totals of fee rollups by segment.
type FeeRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeRollupReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeRollupReport(title string, items []*FeeRollup, clockValue clock.Clock) *FeeRollupReport {
	groups := collections.GroupBy(items, func(entry *FeeRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FeeRollup) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &FeeRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeFeeRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeeRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
