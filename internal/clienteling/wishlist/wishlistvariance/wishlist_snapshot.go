package wishlistvariance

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

// WishlistSnapshotStatus where a wishlist snapshot is in its life cycle.
type WishlistSnapshotStatus string

const (
	WishlistSnapshotStatusProposed  WishlistSnapshotStatus = "proposed"
	WishlistSnapshotStatusApproved  WishlistSnapshotStatus = "approved"
	WishlistSnapshotStatusRejected  WishlistSnapshotStatus = "rejected"
	WishlistSnapshotStatusWithdrawn WishlistSnapshotStatus = "withdrawn"
)

// WishlistSnapshot is one wishlist snapshot, with what the planners need to act on it.
type WishlistSnapshot struct {
	Code         string
	Label        string
	LeadTimeDays int
	Tags         []string
	UpdatedAt    int
	Active       bool
	Ratio        float64
	ShelfCode    string
	Attempts     int
	ContactEmail string
	Status       WishlistSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistSnapshot) IsTerminal() bool {
	switch w.Status {
	case WishlistSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (w *WishlistSnapshot) CanMoveTo(next WishlistSnapshotStatus) bool {
	switch w.Status {
	case WishlistSnapshotStatusProposed:
		return next == WishlistSnapshotStatusWithdrawn
	case WishlistSnapshotStatusApproved:
		return next == WishlistSnapshotStatusRejected || next == WishlistSnapshotStatusWithdrawn
	case WishlistSnapshotStatusRejected:
		switch next {
		case WishlistSnapshotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistSnapshot) MoveTo(next WishlistSnapshotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist snapshot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Label)
}

func (w *WishlistSnapshot) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WishlistSnapshot) EffectiveLoad() float64 {
	return math.Round((float64(w.LeadTimeDays)-float64(w.Attempts))*100) / 100
}

func (w *WishlistSnapshot) Copy() *WishlistSnapshot {
	return &WishlistSnapshot{
		Code:         w.Code,
		Label:        w.Label,
		LeadTimeDays: w.LeadTimeDays,
		Tags:         w.Tags,
		UpdatedAt:    w.UpdatedAt,
		Active:       w.Active,
		Ratio:        w.Ratio,
		ShelfCode:    w.ShelfCode,
		Attempts:     w.Attempts,
		ContactEmail: w.ContactEmail,
		Status:       w.Status,
	}
}

func (w *WishlistSnapshot) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistSnapshot starts a wishlist snapshot in status proposed.
func NewWishlistSnapshot(code string, label string) *WishlistSnapshot {
	return &WishlistSnapshot{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Tags:         []string{},
		UpdatedAt:    0,
		Active:       false,
		Ratio:        0.0,
		ShelfCode:    "",
		Attempts:     0,
		ContactEmail: "",
		Status:       WishlistSnapshotStatusProposed,
	}
}

// WishlistSnapshotRule is a rule a wishlist snapshot must pass. Check returns its problems, or none.
type WishlistSnapshotRule interface {
	Check(item *WishlistSnapshot) []string
}

type WishlistSnapshotLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ WishlistSnapshotRule = (*WishlistSnapshotLeadTimeDaysRangeRule)(nil)

func (w *WishlistSnapshotLeadTimeDaysRangeRule) Check(item *WishlistSnapshot) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistSnapshotRequiredCodeRule struct {
	Message string
}

var _ WishlistSnapshotRule = (*WishlistSnapshotRequiredCodeRule)(nil)

func (w *WishlistSnapshotRequiredCodeRule) Check(item *WishlistSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistSnapshotRequiredContactEmailRule struct {
	Message string
}

var _ WishlistSnapshotRule = (*WishlistSnapshotRequiredContactEmailRule)(nil)

func (w *WishlistSnapshotRequiredContactEmailRule) Check(item *WishlistSnapshot) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistSnapshotValidator runs every rule of a wishlist snapshot.
type WishlistSnapshotValidator struct {
	Rules []WishlistSnapshotRule
}

func (w *WishlistSnapshotValidator) Validate(item *WishlistSnapshot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistSnapshotValidator) RequireValid(item *WishlistSnapshot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistSnapshotValidator) ValidateAll(items []*WishlistSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistSnapshotValidator() *WishlistSnapshotValidator {
	return &WishlistSnapshotValidator{
		Rules: []WishlistSnapshotRule{
			&WishlistSnapshotLeadTimeDaysRangeRule{Min: 64, Max: 3600},
			&WishlistSnapshotRequiredCodeRule{Message: "wishlist snapshot needs a value"},
			&WishlistSnapshotRequiredContactEmailRule{Message: "wishlist snapshot needs a value"},
		},
	}
}

// WishlistSnapshotStep is one step of the wishlist snapshot calculation.
type WishlistSnapshotStep interface {
	Describe() string
	Adjust(item *WishlistSnapshot, value float64) float64
}

type FlaggedWishlistSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistSnapshotStep = (*FlaggedWishlistSnapshotAdjuster)(nil)

func (f *FlaggedWishlistSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistSnapshotAdjuster) Adjust(item *WishlistSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWishlistSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistSnapshotStep = (*TieredWishlistSnapshotAdjuster)(nil)

func (twsa *TieredWishlistSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsa.Bounds))
}

func (twsa *TieredWishlistSnapshotAdjuster) Adjust(item *WishlistSnapshot, value float64) float64 {
	for index := range len(twsa.Bounds) {
		if value <= twsa.Bounds[index] && index < len(twsa.Rates) {
			return value * twsa.Rates[index]
		}
	}
	return value
}

type RoundingWishlistSnapshotAdjuster struct {
	Step float64
}

var _ WishlistSnapshotStep = (*RoundingWishlistSnapshotAdjuster)(nil)

func (r *RoundingWishlistSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistSnapshotAdjuster) Adjust(item *WishlistSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WishlistSnapshotEngine runs the wishlist snapshot steps in order and keeps a trace of each.
type WishlistSnapshotEngine struct {
	Steps   []WishlistSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistSnapshotEngine) Run(item *WishlistSnapshot) float64 {
	current := item.EffectiveLoad()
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

func (w *WishlistSnapshotEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistSnapshotEngine) EvaluateAll(items []*WishlistSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistSnapshotEngine(flagsValue *flags.Registry) *WishlistSnapshotEngine {
	return &WishlistSnapshotEngine{
		Steps: []WishlistSnapshotStep{
			&FlaggedWishlistSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-snapshot-default",
				Percent: -3.3,
			},
			&TieredWishlistSnapshotAdjuster{Bounds: []float64{901.0, 1801.0}, Rates: []float64{1.11, 0.96}},
			&RoundingWishlistSnapshotAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 54399.8,
	}
}

// WishlistSnapshotView how screens and exports show a wishlist snapshot.
type WishlistSnapshotView struct {
	Code             string
	Label            string
	LeadTimeDays     string
	UpdatedAt        string
	ActiveText       string
	Ratio            string
	ShelfCode        string
	Attempts         string
	ContactEmailText string
	StatusLabel      string
}

func ToWishlistSnapshotView(item *WishlistSnapshot) *WishlistSnapshotView {
	return &WishlistSnapshotView{
		Code:             item.Code,
		Label:            item.Label,
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		ActiveText:       fmt.Sprintf("%v", item.Active),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ShelfCode:        text.Truncate(item.ShelfCode, 64),
		Attempts:         strconv.Itoa(item.Attempts),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistSnapshotViews(items []*WishlistSnapshot) []*WishlistSnapshotView {
	views := []*WishlistSnapshotView{}
	for _, item := range items {
		views = append(views, ToWishlistSnapshotView(item))
	}
	return views
}

func SumWishlistSnapshotView(view *WishlistSnapshotView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedUpdatedAt) + parsedRatio, nil
}

// WishlistSnapshotReport totals of wishlist snapshots by label.
type WishlistSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistSnapshotReport) Render() string {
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

func BuildWishlistSnapshotReport(title string, items []*WishlistSnapshot, clockValue clock.Clock) *WishlistSnapshotReport {
	groups := collections.GroupBy(items, func(entry *WishlistSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WishlistSnapshot) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &WishlistSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeWishlistSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWishlistSnapshotCode puts a wishlist snapshot code in its canonical WS- form.
func NormalizeWishlistSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WS-") {
		return clean
	}
	return fmt.Sprintf("WS-%v", strings.ReplaceAll(clean, " ", "-"))
}
