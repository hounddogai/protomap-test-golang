package review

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

// TieredLookbookThresholdStatus where a tiered lookbook threshold is in its life cycle.
type TieredLookbookThresholdStatus string

const (
	TieredLookbookThresholdStatusRequested TieredLookbookThresholdStatus = "requested"
	TieredLookbookThresholdStatusGranted   TieredLookbookThresholdStatus = "granted"
	TieredLookbookThresholdStatusRevoked   TieredLookbookThresholdStatus = "revoked"
	TieredLookbookThresholdStatusExpired   TieredLookbookThresholdStatus = "expired"
)

// TieredLookbookThreshold is the record of a tiered lookbook threshold and its current status.
type TieredLookbookThreshold struct {
	Code            string
	Label           string
	DurationMinutes int
	Revision        int
	LeadTimeDays    int
	Locale          string
	FloorValue      float64
	Tags            []string
	GraceDays       int
	Aisle           string
	Status          TieredLookbookThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tlt *TieredLookbookThreshold) IsTerminal() bool {
	switch tlt.Status {
	case TieredLookbookThresholdStatusExpired:
		return true
	}
	return false
}

func (tlt *TieredLookbookThreshold) CanMoveTo(next TieredLookbookThresholdStatus) bool {
	switch tlt.Status {
	case TieredLookbookThresholdStatusRequested:
		return next == TieredLookbookThresholdStatusExpired
	case TieredLookbookThresholdStatusGranted:
		return next == TieredLookbookThresholdStatusRevoked || next == TieredLookbookThresholdStatusExpired
	case TieredLookbookThresholdStatusRevoked:
		switch next {
		case TieredLookbookThresholdStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tlt *TieredLookbookThreshold) MoveTo(next TieredLookbookThresholdStatus) error {
	if !tlt.CanMoveTo(next) {
		return fmt.Errorf("tiered lookbook threshold %v cannot move from %v to %v", tlt.Code, tlt.Status, next)
	}
	tlt.Status = next
	tlt.Revision += 1
	return nil
}

func (tlt *TieredLookbookThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tlt.Code, tlt.Label)
}

func (tlt *TieredLookbookThreshold) HasTag(tag string) bool {
	for _, candidate := range tlt.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (tlt *TieredLookbookThreshold) EffectiveExposure() float64 {
	return math.Round((float64(tlt.DurationMinutes)+float64(tlt.LeadTimeDays))*100) / 100
}

func (tlt *TieredLookbookThreshold) Copy() *TieredLookbookThreshold {
	return &TieredLookbookThreshold{
		Code:            tlt.Code,
		Label:           tlt.Label,
		DurationMinutes: tlt.DurationMinutes,
		Revision:        tlt.Revision,
		LeadTimeDays:    tlt.LeadTimeDays,
		Locale:          tlt.Locale,
		FloorValue:      tlt.FloorValue,
		Tags:            tlt.Tags,
		GraceDays:       tlt.GraceDays,
		Aisle:           tlt.Aisle,
		Status:          tlt.Status,
	}
}

func (tlt *TieredLookbookThreshold) GroupKey() string {
	return text.Normalize(tlt.Locale)
}

// NewTieredLookbookThreshold starts a tiered lookbook threshold in status requested.
func NewTieredLookbookThreshold(code string, label string) *TieredLookbookThreshold {
	return &TieredLookbookThreshold{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Revision:        0,
		LeadTimeDays:    0,
		Locale:          "",
		FloorValue:      0.0,
		Tags:            []string{},
		GraceDays:       0,
		Aisle:           "",
		Status:          TieredLookbookThresholdStatusRequested,
	}
}

// TieredLookbookThresholdRule is a rule a tiered lookbook threshold must pass. Check returns its problems, or
// none.
type TieredLookbookThresholdRule interface {
	Check(item *TieredLookbookThreshold) []string
}

type TieredLookbookThresholdRevisionRangeRule struct {
	Min int
	Max int
}

var _ TieredLookbookThresholdRule = (*TieredLookbookThresholdRevisionRangeRule)(nil)

func (tltrrr *TieredLookbookThresholdRevisionRangeRule) Check(item *TieredLookbookThreshold) []string {
	value := item.Revision
	if value < tltrrr.Min || value > tltrrr.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, tltrrr.Min, tltrrr.Max)}
	}
	return []string{}
}

type TieredLookbookThresholdLabelLengthRule struct {
	MaxLength int
}

var _ TieredLookbookThresholdRule = (*TieredLookbookThresholdLabelLengthRule)(nil)

func (tltllr *TieredLookbookThresholdLabelLengthRule) Check(item *TieredLookbookThreshold) []string {
	size := len(item.Label)
	if size > tltllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tltllr.MaxLength)}
	}
	return []string{}
}

type TieredLookbookThresholdCodeLengthRule struct {
	MaxLength int
}

var _ TieredLookbookThresholdRule = (*TieredLookbookThresholdCodeLengthRule)(nil)

func (tltclr *TieredLookbookThresholdCodeLengthRule) Check(item *TieredLookbookThreshold) []string {
	size := len(item.Code)
	if size > tltclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tltclr.MaxLength)}
	}
	return []string{}
}

type TieredLookbookThresholdCodePrefixRule struct {
	Prefix string
}

var _ TieredLookbookThresholdRule = (*TieredLookbookThresholdCodePrefixRule)(nil)

func (tltcpr *TieredLookbookThresholdCodePrefixRule) Check(item *TieredLookbookThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tltcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tltcpr.Prefix)}
	}
	return []string{}
}

// TieredLookbookThresholdValidator runs every rule of a tiered lookbook threshold.
type TieredLookbookThresholdValidator struct {
	Rules []TieredLookbookThresholdRule
}

func (tltv *TieredLookbookThresholdValidator) Validate(item *TieredLookbookThreshold) []string {
	problems := []string{}
	for _, rule := range tltv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tltv *TieredLookbookThresholdValidator) RequireValid(item *TieredLookbookThreshold) error {
	problems := tltv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tltv *TieredLookbookThresholdValidator) ValidateAll(items []*TieredLookbookThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tltv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredLookbookThresholdValidator() *TieredLookbookThresholdValidator {
	return &TieredLookbookThresholdValidator{
		Rules: []TieredLookbookThresholdRule{
			&TieredLookbookThresholdRevisionRangeRule{Min: 3600, Max: 3600},
			&TieredLookbookThresholdLabelLengthRule{MaxLength: 64},
			&TieredLookbookThresholdCodeLengthRule{MaxLength: 255},
			&TieredLookbookThresholdCodePrefixRule{Prefix: "Q"},
		},
	}
}

// TieredLookbookThresholdAdjuster is one step of the tiered lookbook threshold calculation.
type TieredLookbookThresholdAdjuster interface {
	Describe() string
	Adjust(item *TieredLookbookThreshold, value float64) float64
}

type MinimumTieredLookbookThresholdAdjuster struct {
	Minimum float64
}

var _ TieredLookbookThresholdAdjuster = (*MinimumTieredLookbookThresholdAdjuster)(nil)

func (m *MinimumTieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocaleTieredLookbookThresholdAdjuster struct {
	Factors map[string]float64
}

var _ TieredLookbookThresholdAdjuster = (*LocaleTieredLookbookThresholdAdjuster)(nil)

func (l *LocaleTieredLookbookThresholdAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTieredLookbookThresholdAdjuster struct {
	Percent float64
}

var _ TieredLookbookThresholdAdjuster = (*PercentTieredLookbookThresholdAdjuster)(nil)

func (p *PercentTieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredLookbookThresholdAdjuster struct {
	Cap float64
}

var _ TieredLookbookThresholdAdjuster = (*CapTieredLookbookThresholdAdjuster)(nil)

func (c *CapTieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTieredLookbookThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredLookbookThresholdAdjuster = (*TieredTieredLookbookThresholdAdjuster)(nil)

func (ttlta *TieredTieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttlta.Bounds))
}

func (ttlta *TieredTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	for index := range len(ttlta.Bounds) {
		if value <= ttlta.Bounds[index] && index < len(ttlta.Rates) {
			return value * ttlta.Rates[index]
		}
	}
	return value
}

type FlaggedTieredLookbookThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredLookbookThresholdAdjuster = (*FlaggedTieredLookbookThresholdAdjuster)(nil)

func (f *FlaggedTieredLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredLookbookThresholdAdjuster) Adjust(item *TieredLookbookThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TieredLookbookThresholdEngine runs the tiered lookbook threshold steps in order and keeps a trace of each.
type TieredLookbookThresholdEngine struct {
	Steps   []TieredLookbookThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tlte *TieredLookbookThresholdEngine) Run(item *TieredLookbookThreshold) float64 {
	current := item.EffectiveExposure()
	tlte.Trace = []string{}
	for _, step := range tlte.Steps {
		next := step.Adjust(item, current)
		tlte.Trace = append(tlte.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tlte.Floor, tlte.Ceiling)
}

func (tlte *TieredLookbookThresholdEngine) Explain() string {
	return strings.Join(tlte.Trace, "\n")
}

func (tlte *TieredLookbookThresholdEngine) EvaluateAll(items []*TieredLookbookThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tlte.Run(item)
	}
	return results
}

func DefaultTieredLookbookThresholdEngine(flagsValue *flags.Registry) *TieredLookbookThresholdEngine {
	return &TieredLookbookThresholdEngine{
		Steps: []TieredLookbookThresholdAdjuster{
			&MinimumTieredLookbookThresholdAdjuster{Minimum: 27.1},
			&LocaleTieredLookbookThresholdAdjuster{Factors: map[string]float64{"central": 1.33, "north": 1.31}},
			&PercentTieredLookbookThresholdAdjuster{Percent: -11.1},
			&CapTieredLookbookThresholdAdjuster{Cap: 31422.0},
			&TieredTieredLookbookThresholdAdjuster{
				Bounds: []float64{846.0, 6955.0},
				Rates:  []float64{0.83, 0.8},
			},
			&FlaggedTieredLookbookThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-lookbook-threshold-pending",
				Percent: -3.0,
			},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 20792.3,
	}
}

// TieredLookbookThresholdView how screens and exports show a tiered lookbook threshold.
type TieredLookbookThresholdView struct {
	CodeText        string
	Label           string
	DurationMinutes string
	Revision        string
	LeadTimeDays    string
	Locale          string
	FloorValue      string
	GraceDays       string
	Aisle           string
	StatusLabel     string
}

func ToTieredLookbookThresholdView(item *TieredLookbookThreshold) *TieredLookbookThresholdView {
	return &TieredLookbookThresholdView{
		CodeText:        item.Code,
		Label:           item.Label,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Revision:        strconv.Itoa(item.Revision),
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		Locale:          text.Truncate(item.Locale, 120),
		FloorValue:      strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		GraceDays:       strconv.Itoa(item.GraceDays),
		Aisle:           item.Aisle,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredLookbookThresholdViews(items []*TieredLookbookThreshold) []*TieredLookbookThresholdView {
	views := []*TieredLookbookThresholdView{}
	for _, item := range items {
		views = append(views, ToTieredLookbookThresholdView(item))
	}
	return views
}

func SumTieredLookbookThresholdView(view *TieredLookbookThresholdView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedRevision) + float64(parsedLeadTimeDays), nil
}

// TieredLookbookThresholdReport totals of tiered lookbook thresholds by locale.
type TieredLookbookThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tltr *TieredLookbookThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tltr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tltr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tltr *TieredLookbookThresholdReport) Render() string {
	tableValue := table.NewTable(tltr.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tltr.Totals)) {
		total := tltr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tltr.Totals)) {
		total := tltr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tltr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredLookbookThresholdReport(title string, items []*TieredLookbookThreshold, clockValue clock.Clock) *TieredLookbookThresholdReport {
	groups := collections.GroupBy(items, func(entry *TieredLookbookThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredLookbookThreshold) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredLookbookThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func TieredLookbookThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// TieredLookbookThresholdBudgetFit counts how many amounts fit in a budget of 17673.0, in order.
func TieredLookbookThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17673.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
