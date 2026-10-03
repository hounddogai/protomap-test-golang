package milestone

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

// WishlistAllocationStatus where a wishlist allocation is in its life cycle.
type WishlistAllocationStatus string

const (
	WishlistAllocationStatusRequested WishlistAllocationStatus = "requested"
	WishlistAllocationStatusGranted   WishlistAllocationStatus = "granted"
	WishlistAllocationStatusRevoked   WishlistAllocationStatus = "revoked"
	WishlistAllocationStatusExpired   WishlistAllocationStatus = "expired"
)

// WishlistAllocation is a wishlist allocation as the wishlist team keeps it.
type WishlistAllocation struct {
	Code         string
	Label        string
	Channel      string
	Country      string
	StartsAt     int
	Ratio        float64
	Summary      string
	Title        string
	ContactEmail string
	Status       WishlistAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistAllocation) IsTerminal() bool {
	switch w.Status {
	case WishlistAllocationStatusExpired:
		return true
	}
	return false
}

func (w *WishlistAllocation) CanMoveTo(next WishlistAllocationStatus) bool {
	switch w.Status {
	case WishlistAllocationStatusRequested:
		return next == WishlistAllocationStatusGranted
	case WishlistAllocationStatusGranted:
		return next == WishlistAllocationStatusRevoked || next == WishlistAllocationStatusExpired
	case WishlistAllocationStatusRevoked:
		switch next {
		case WishlistAllocationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistAllocation) MoveTo(next WishlistAllocationStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist allocation %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WishlistAllocation) WeightedLoad() float64 {
	return math.Round((w.Ratio-float64(w.StartsAt))*100) / 100
}

func (w *WishlistAllocation) Copy() *WishlistAllocation {
	return &WishlistAllocation{
		Code:         w.Code,
		Label:        w.Label,
		Channel:      w.Channel,
		Country:      w.Country,
		StartsAt:     w.StartsAt,
		Ratio:        w.Ratio,
		Summary:      w.Summary,
		Title:        w.Title,
		ContactEmail: w.ContactEmail,
		Status:       w.Status,
	}
}

func (w *WishlistAllocation) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWishlistAllocation starts a wishlist allocation in status requested.
func NewWishlistAllocation(code string, label string) *WishlistAllocation {
	return &WishlistAllocation{
		Code:         code,
		Label:        label,
		Channel:      "",
		Country:      "",
		StartsAt:     0,
		Ratio:        0.0,
		Summary:      "",
		Title:        "",
		ContactEmail: "",
		Status:       WishlistAllocationStatusRequested,
	}
}

// WishlistAllocationRule is a rule a wishlist allocation must pass. Check returns its problems, or none.
type WishlistAllocationRule interface {
	Check(item *WishlistAllocation) []string
}

type WishlistAllocationRequiredCodeRule struct {
	Message string
}

var _ WishlistAllocationRule = (*WishlistAllocationRequiredCodeRule)(nil)

func (w *WishlistAllocationRequiredCodeRule) Check(item *WishlistAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistAllocationCodePrefixRule struct {
	Prefix string
}

var _ WishlistAllocationRule = (*WishlistAllocationCodePrefixRule)(nil)

func (w *WishlistAllocationCodePrefixRule) Check(item *WishlistAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistAllocationStartsAtRangeRule struct {
	Min int
	Max int
}

var _ WishlistAllocationRule = (*WishlistAllocationStartsAtRangeRule)(nil)

func (w *WishlistAllocationStartsAtRangeRule) Check(item *WishlistAllocation) []string {
	value := item.StartsAt
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistAllocationRequiredCountryRule struct {
	Message string
}

var _ WishlistAllocationRule = (*WishlistAllocationRequiredCountryRule)(nil)

func (w *WishlistAllocationRequiredCountryRule) Check(item *WishlistAllocation) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistAllocationValidator runs every rule of a wishlist allocation.
type WishlistAllocationValidator struct {
	Rules []WishlistAllocationRule
}

func (w *WishlistAllocationValidator) Validate(item *WishlistAllocation) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistAllocationValidator) RequireValid(item *WishlistAllocation) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistAllocationValidator) ValidateAll(items []*WishlistAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistAllocationValidator() *WishlistAllocationValidator {
	return &WishlistAllocationValidator{
		Rules: []WishlistAllocationRule{
			&WishlistAllocationRequiredCodeRule{Message: "wishlist allocation needs this field"},
			&WishlistAllocationCodePrefixRule{Prefix: "Q"},
			&WishlistAllocationStartsAtRangeRule{Min: 120, Max: 1000},
			&WishlistAllocationRequiredCountryRule{Message: "wishlist allocation needs a value"},
		},
	}
}

// WishlistAllocationFactor is one step of the wishlist allocation calculation.
type WishlistAllocationFactor interface {
	Describe() string
	Adjust(item *WishlistAllocation, value float64) float64
}

type FlaggedWishlistAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistAllocationFactor = (*FlaggedWishlistAllocationAdjuster)(nil)

func (f *FlaggedWishlistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistAllocationAdjuster) Adjust(item *WishlistAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistAllocationAdjuster struct {
	Step float64
}

var _ WishlistAllocationFactor = (*RoundingWishlistAllocationAdjuster)(nil)

func (r *RoundingWishlistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistAllocationAdjuster) Adjust(item *WishlistAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapWishlistAllocationAdjuster struct {
	Cap float64
}

var _ WishlistAllocationFactor = (*CapWishlistAllocationAdjuster)(nil)

func (c *CapWishlistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistAllocationAdjuster) Adjust(item *WishlistAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type PercentWishlistAllocationAdjuster struct {
	Percent float64
}

var _ WishlistAllocationFactor = (*PercentWishlistAllocationAdjuster)(nil)

func (p *PercentWishlistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistAllocationAdjuster) Adjust(item *WishlistAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WishlistAllocationEngine runs the wishlist allocation steps in order and keeps a trace of each.
type WishlistAllocationEngine struct {
	Steps   []WishlistAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistAllocationEngine) Compute(item *WishlistAllocation) float64 {
	current := item.WeightedLoad()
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

func (w *WishlistAllocationEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistAllocationEngine) EvaluateAll(items []*WishlistAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWishlistAllocationEngine(flagsValue *flags.Registry) *WishlistAllocationEngine {
	return &WishlistAllocationEngine{
		Steps: []WishlistAllocationFactor{
			&FlaggedWishlistAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "wishlist-allocation-strict",
				Percent: -7.9,
			},
			&RoundingWishlistAllocationAdjuster{Step: 0.1},
			&CapWishlistAllocationAdjuster{Cap: 21460.0},
			&PercentWishlistAllocationAdjuster{Percent: 9.7},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 50593.9,
	}
}

// WishlistAllocationView how screens and exports show a wishlist allocation.
type WishlistAllocationView struct {
	Code         string
	Label        string
	Channel      string
	CountryText  string
	StartsAt     string
	Ratio        string
	SummaryText  string
	TitleText    string
	ContactEmail string
	StatusLabel  string
}

func ToWishlistAllocationView(item *WishlistAllocation) *WishlistAllocationView {
	return &WishlistAllocationView{
		Code:         item.Code,
		Label:        item.Label,
		Channel:      text.Truncate(item.Channel, 40),
		CountryText:  item.Country,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SummaryText:  item.Summary,
		TitleText:    text.Truncate(item.Title, 40),
		ContactEmail: item.ContactEmail,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistAllocationViews(items []*WishlistAllocation) []*WishlistAllocationView {
	views := []*WishlistAllocationView{}
	for _, item := range items {
		views = append(views, ToWishlistAllocationView(item))
	}
	return views
}

func SumWishlistAllocationView(view *WishlistAllocationView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedStartsAt) + parsedRatio, nil
}

// WishlistAllocationReport totals of wishlist allocations by channel.
type WishlistAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistAllocationReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"channel", "count", "total", "share"})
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

func BuildWishlistAllocationReport(title string, items []*WishlistAllocation, clockValue clock.Clock) *WishlistAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &WishlistAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyWishlistAllocation names the band a wishlist allocation score falls in.
func ClassifyWishlistAllocation(score float64) string {
	if score < 84.4 {
		return "ok"
	}
	if score < 90.5 {
		return "medium"
	}
	return "elevated"
}

func WishlistAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeWishlistAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
