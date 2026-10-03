package snapshot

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

// ListingTierStatus where a listing tier is in its life cycle.
type ListingTierStatus string

const (
	ListingTierStatusPlanned    ListingTierStatus = "planned"
	ListingTierStatusScheduled  ListingTierStatus = "scheduled"
	ListingTierStatusInProgress ListingTierStatus = "in_progress"
	ListingTierStatusCompleted  ListingTierStatus = "completed"
	ListingTierStatusCancelled  ListingTierStatus = "cancelled"
)

// ListingTier is one listing tier, with what the planners need to act on it.
type ListingTier struct {
	Code      string
	Label     string
	Budget    float64
	Unit      string
	PromoCode string
	Retries   int
	Margin    float64
	Summary   string
	Version   int
	Status    ListingTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingTier) IsTerminal() bool {
	switch l.Status {
	case ListingTierStatusCancelled:
		return true
	}
	return false
}

func (l *ListingTier) CanMoveTo(next ListingTierStatus) bool {
	switch l.Status {
	case ListingTierStatusPlanned:
		switch next {
		case ListingTierStatusInProgress, ListingTierStatusCancelled:
			return true
		}
		return false
	case ListingTierStatusScheduled:
		switch next {
		case ListingTierStatusCompleted, ListingTierStatusCancelled:
			return true
		}
		return false
	case ListingTierStatusInProgress:
		return next == ListingTierStatusCompleted || next == ListingTierStatusCancelled
	case ListingTierStatusCompleted:
		switch next {
		case ListingTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingTier) MoveTo(next ListingTierStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing tier %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *ListingTier) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingTier) ProjectedVolume() float64 {
	return math.Round((l.Budget+float64(l.Version))*100) / 100
}

func (l *ListingTier) Copy() *ListingTier {
	return &ListingTier{
		Code:      l.Code,
		Label:     l.Label,
		Budget:    l.Budget,
		Unit:      l.Unit,
		PromoCode: l.PromoCode,
		Retries:   l.Retries,
		Margin:    l.Margin,
		Summary:   l.Summary,
		Version:   l.Version,
		Status:    l.Status,
	}
}

func (l *ListingTier) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewListingTier starts a listing tier in status planned.
func NewListingTier(code string, label string) *ListingTier {
	return &ListingTier{
		Code:      code,
		Label:     label,
		Budget:    0.0,
		Unit:      "",
		PromoCode: "",
		Retries:   0,
		Margin:    0.0,
		Summary:   "",
		Version:   0,
		Status:    ListingTierStatusPlanned,
	}
}

// ListingTierRule is a rule a listing tier must pass. Check returns its problems, or none.
type ListingTierRule interface {
	Check(item *ListingTier) []string
}

type ListingTierRequiredLabelRule struct {
	Message string
}

var _ ListingTierRule = (*ListingTierRequiredLabelRule)(nil)

func (l *ListingTierRequiredLabelRule) Check(item *ListingTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingTierAllowedSummaryRule struct {
	Allowed []string
}

var _ ListingTierRule = (*ListingTierAllowedSummaryRule)(nil)

func (l *ListingTierAllowedSummaryRule) Check(item *ListingTier) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is below minimum", item.Summary)}
	}
	return []string{}
}

type ListingTierPromoCodeLengthRule struct {
	MaxLength int
}

var _ ListingTierRule = (*ListingTierPromoCodeLengthRule)(nil)

func (l *ListingTierPromoCodeLengthRule) Check(item *ListingTier) []string {
	size := len(item.PromoCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingTierLabelLengthRule struct {
	MaxLength int
}

var _ ListingTierRule = (*ListingTierLabelLengthRule)(nil)

func (l *ListingTierLabelLengthRule) Check(item *ListingTier) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingTierRequiredCodeRule struct {
	Message string
}

var _ ListingTierRule = (*ListingTierRequiredCodeRule)(nil)

func (l *ListingTierRequiredCodeRule) Check(item *ListingTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingTierMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ListingTierRule = (*ListingTierMarginRangeRule)(nil)

func (l *ListingTierMarginRangeRule) Check(item *ListingTier) []string {
	value := item.Margin
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingTierValidator runs every rule of a listing tier.
type ListingTierValidator struct {
	Rules []ListingTierRule
}

func (l *ListingTierValidator) Validate(item *ListingTier) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingTierValidator) RequireValid(item *ListingTier) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingTierValidator) ValidateAll(items []*ListingTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingTierValidator() *ListingTierValidator {
	return &ListingTierValidator{
		Rules: []ListingTierRule{
			&ListingTierRequiredLabelRule{Message: "listing tier needs an entry"},
			&ListingTierAllowedSummaryRule{Allowed: []string{"adaptive"}},
			&ListingTierPromoCodeLengthRule{MaxLength: 32},
			&ListingTierLabelLengthRule{MaxLength: 32},
			&ListingTierRequiredCodeRule{Message: "listing tier needs this field"},
			&ListingTierMarginRangeRule{Min: 9.8, Max: 4707.5},
		},
	}
}

// ListingTierAdjuster is one step of the listing tier calculation.
type ListingTierAdjuster interface {
	Describe() string
	Adjust(item *ListingTier, value float64) float64
}

type FlaggedListingTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingTierAdjuster = (*FlaggedListingTierAdjuster)(nil)

func (f *FlaggedListingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingTierAdjuster) Adjust(item *ListingTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentListingTierAdjuster struct {
	Percent float64
}

var _ ListingTierAdjuster = (*PercentListingTierAdjuster)(nil)

func (p *PercentListingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingTierAdjuster) Adjust(item *ListingTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ListingTierBudgetOffsetAdjuster struct {
	Weight float64
}

var _ ListingTierAdjuster = (*ListingTierBudgetOffsetAdjuster)(nil)

func (l *ListingTierBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", l.Weight)
}

func (l *ListingTierBudgetOffsetAdjuster) Adjust(item *ListingTier, value float64) float64 {
	return value + item.Budget*l.Weight
}

// ListingTierEngine runs the listing tier steps in order and keeps a trace of each.
type ListingTierEngine struct {
	Steps   []ListingTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingTierEngine) Price(item *ListingTier) float64 {
	current := item.ProjectedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingTierEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingTierEngine) EvaluateAll(items []*ListingTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingTierEngine(flagsValue *flags.Registry) *ListingTierEngine {
	return &ListingTierEngine{
		Steps: []ListingTierAdjuster{
			&FlaggedListingTierAdjuster{Flags: flagsValue, Flag: "listing-tier-capped", Percent: 0.6},
			&PercentListingTierAdjuster{Percent: -21.1},
			&ListingTierBudgetOffsetAdjuster{Weight: 0.61},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 68147.2,
	}
}

// ListingTierView how screens and exports show a listing tier.
type ListingTierView struct {
	Code        string
	Label       string
	Budget      string
	Unit        string
	PromoCode   string
	RetriesText string
	MarginText  string
	Summary     string
	Version     string
	StatusLabel string
}

func ToListingTierView(item *ListingTier) *ListingTierView {
	return &ListingTierView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 120),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Unit:        item.Unit,
		PromoCode:   item.PromoCode,
		RetriesText: strconv.Itoa(item.Retries),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Summary:     item.Summary,
		Version:     strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingTierViews(items []*ListingTier) []*ListingTierView {
	views := []*ListingTierView{}
	for _, item := range items {
		views = append(views, ToListingTierView(item))
	}
	return views
}

func SumListingTierView(view *ListingTierView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedBudget + float64(parsedRetries) + parsedMargin, nil
}

// ListingTierReport totals of listing tiers by unit.
type ListingTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingTierReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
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

func BuildListingTierReport(title string, items []*ListingTier, clockValue clock.Clock) *ListingTierReport {
	groups := collections.GroupBy(items, func(entry *ListingTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingTier) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ListingTierBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyListingTier names the band a listing tier score falls in.
func ClassifyListingTier(score float64) string {
	if score < 2.5 {
		return "ok"
	}
	if score < 55.7 {
		return "minimal"
	}
	if score < 63.0 {
		return "elevated"
	}
	if score < 71.4 {
		return "high"
	}
	return "watch"
}

func ListingTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
