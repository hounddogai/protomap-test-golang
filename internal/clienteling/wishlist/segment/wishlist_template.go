package segment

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

// WishlistTemplateStatus where a wishlist template is in its life cycle.
type WishlistTemplateStatus string

const (
	WishlistTemplateStatusPlanned    WishlistTemplateStatus = "planned"
	WishlistTemplateStatusScheduled  WishlistTemplateStatus = "scheduled"
	WishlistTemplateStatusInProgress WishlistTemplateStatus = "in_progress"
	WishlistTemplateStatusCompleted  WishlistTemplateStatus = "completed"
	WishlistTemplateStatusCancelled  WishlistTemplateStatus = "cancelled"
)

// WishlistTemplate is a wishlist template. Its code is unique within a tenant.
type WishlistTemplate struct {
	Code       string
	Label      string
	Score      float64
	Quantity   int
	Discount   float64
	FloorValue float64
	TaxCode    string
	Status     WishlistTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistTemplate) IsTerminal() bool {
	switch w.Status {
	case WishlistTemplateStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistTemplate) CanMoveTo(next WishlistTemplateStatus) bool {
	switch w.Status {
	case WishlistTemplateStatusPlanned:
		return next == WishlistTemplateStatusCancelled
	case WishlistTemplateStatusScheduled:
		return next == WishlistTemplateStatusInProgress || next == WishlistTemplateStatusCompleted
	case WishlistTemplateStatusInProgress:
		return next == WishlistTemplateStatusCancelled
	case WishlistTemplateStatusCompleted:
		switch next {
		case WishlistTemplateStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistTemplate) MoveTo(next WishlistTemplateStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist template %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WishlistTemplate) EffectiveExposure() float64 {
	return math.Round((w.FloorValue-w.Discount)*100) / 100
}

func (w *WishlistTemplate) Copy() *WishlistTemplate {
	return &WishlistTemplate{
		Code:       w.Code,
		Label:      w.Label,
		Score:      w.Score,
		Quantity:   w.Quantity,
		Discount:   w.Discount,
		FloorValue: w.FloorValue,
		TaxCode:    w.TaxCode,
		Status:     w.Status,
	}
}

func (w *WishlistTemplate) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistTemplate starts a wishlist template in status planned.
func NewWishlistTemplate(code string, label string) *WishlistTemplate {
	return &WishlistTemplate{
		Code:       code,
		Label:      label,
		Score:      0.0,
		Quantity:   0,
		Discount:   0.0,
		FloorValue: 0.0,
		TaxCode:    "",
		Status:     WishlistTemplateStatusPlanned,
	}
}

// WishlistTemplateRule is a rule a wishlist template must pass. Check returns its problems, or none.
type WishlistTemplateRule interface {
	Check(item *WishlistTemplate) []string
}

type WishlistTemplateAllowedTaxCodeRule struct {
	Allowed []string
}

var _ WishlistTemplateRule = (*WishlistTemplateAllowedTaxCodeRule)(nil)

func (w *WishlistTemplateAllowedTaxCodeRule) Check(item *WishlistTemplate) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type WishlistTemplateQuantityRangeRule struct {
	Min int
	Max int
}

var _ WishlistTemplateRule = (*WishlistTemplateQuantityRangeRule)(nil)

func (w *WishlistTemplateQuantityRangeRule) Check(item *WishlistTemplate) []string {
	value := item.Quantity
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistTemplateRequiredLabelRule struct {
	Message string
}

var _ WishlistTemplateRule = (*WishlistTemplateRequiredLabelRule)(nil)

func (w *WishlistTemplateRequiredLabelRule) Check(item *WishlistTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistTemplateValidator runs every rule of a wishlist template.
type WishlistTemplateValidator struct {
	Rules []WishlistTemplateRule
}

func (w *WishlistTemplateValidator) Validate(item *WishlistTemplate) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistTemplateValidator) RequireValid(item *WishlistTemplate) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistTemplateValidator) ValidateAll(items []*WishlistTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistTemplateValidator() *WishlistTemplateValidator {
	return &WishlistTemplateValidator{
		Rules: []WishlistTemplateRule{
			&WishlistTemplateAllowedTaxCodeRule{Allowed: []string{}},
			&WishlistTemplateQuantityRangeRule{Min: 16, Max: 64},
			&WishlistTemplateRequiredLabelRule{Message: "wishlist template needs a value"},
		},
	}
}

// WishlistTemplateModifier is one step of the wishlist template calculation.
type WishlistTemplateModifier interface {
	Describe() string
	Adjust(item *WishlistTemplate, value float64) float64
}

type FlaggedWishlistTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistTemplateModifier = (*FlaggedWishlistTemplateAdjuster)(nil)

func (f *FlaggedWishlistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistTemplateAdjuster) Adjust(item *WishlistTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentWishlistTemplateAdjuster struct {
	Percent float64
}

var _ WishlistTemplateModifier = (*PercentWishlistTemplateAdjuster)(nil)

func (p *PercentWishlistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistTemplateAdjuster) Adjust(item *WishlistTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWishlistTemplateAdjuster struct {
	Minimum float64
}

var _ WishlistTemplateModifier = (*MinimumWishlistTemplateAdjuster)(nil)

func (m *MinimumWishlistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistTemplateAdjuster) Adjust(item *WishlistTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapWishlistTemplateAdjuster struct {
	Cap float64
}

var _ WishlistTemplateModifier = (*CapWishlistTemplateAdjuster)(nil)

func (c *CapWishlistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistTemplateAdjuster) Adjust(item *WishlistTemplate, value float64) float64 {
	return min(value, c.Cap)
}

// WishlistTemplateEngine runs the wishlist template steps in order and keeps a trace of each.
type WishlistTemplateEngine struct {
	Steps   []WishlistTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistTemplateEngine) Price(item *WishlistTemplate) float64 {
	current := item.EffectiveExposure()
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

func (w *WishlistTemplateEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistTemplateEngine) EvaluateAll(items []*WishlistTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWishlistTemplateEngine(flagsValue *flags.Registry) *WishlistTemplateEngine {
	return &WishlistTemplateEngine{
		Steps: []WishlistTemplateModifier{
			&FlaggedWishlistTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-template-regional",
				Percent: 2.5,
			},
			&PercentWishlistTemplateAdjuster{Percent: -3.6},
			&MinimumWishlistTemplateAdjuster{Minimum: 14.9},
			&CapWishlistTemplateAdjuster{Cap: 22782.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 60053.5,
	}
}

// WishlistTemplateReport totals of wishlist templates by label.
type WishlistTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistTemplateReport) Render() string {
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

func BuildWishlistTemplateReport(title string, items []*WishlistTemplate, clockValue clock.Clock) *WishlistTemplateReport {
	groups := collections.GroupBy(items, func(entry *WishlistTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WishlistTemplate) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &WishlistTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeWishlistTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WishlistTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
