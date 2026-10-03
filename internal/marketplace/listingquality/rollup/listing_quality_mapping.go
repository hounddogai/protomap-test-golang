package rollup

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

// ListingQualityMappingStatus where a listing quality mapping is in its life cycle.
type ListingQualityMappingStatus string

const (
	ListingQualityMappingStatusProposed  ListingQualityMappingStatus = "proposed"
	ListingQualityMappingStatusApproved  ListingQualityMappingStatus = "approved"
	ListingQualityMappingStatusRejected  ListingQualityMappingStatus = "rejected"
	ListingQualityMappingStatusWithdrawn ListingQualityMappingStatus = "withdrawn"
)

// ListingQualityMapping is a listing quality mapping. Its code is unique within a tenant.
type ListingQualityMapping struct {
	Code      string
	Title     string
	Visible   bool
	StoreID   string
	Locale    string
	Margin    float64
	Checksum  string
	CreatedAt int
	Ratio     float64
	Status    ListingQualityMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityMapping) IsTerminal() bool {
	switch l.Status {
	case ListingQualityMappingStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingQualityMapping) CanMoveTo(next ListingQualityMappingStatus) bool {
	switch l.Status {
	case ListingQualityMappingStatusProposed:
		return next == ListingQualityMappingStatusWithdrawn
	case ListingQualityMappingStatusApproved:
		return next == ListingQualityMappingStatusRejected
	case ListingQualityMappingStatusRejected:
		return next == ListingQualityMappingStatusWithdrawn
	}
	return false
}

func (l *ListingQualityMapping) MoveTo(next ListingQualityMappingStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality mapping %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityMapping) Label() string {
	return fmt.Sprintf("%v %v", "listing quality mapping", l.Code)
}

func (l *ListingQualityMapping) WeightedValue() float64 {
	return math.Round(l.Ratio*float64(l.CreatedAt)*100) / 100
}

func (l *ListingQualityMapping) Copy() *ListingQualityMapping {
	return &ListingQualityMapping{
		Code:      l.Code,
		Title:     l.Title,
		Visible:   l.Visible,
		StoreID:   l.StoreID,
		Locale:    l.Locale,
		Margin:    l.Margin,
		Checksum:  l.Checksum,
		CreatedAt: l.CreatedAt,
		Ratio:     l.Ratio,
		Status:    l.Status,
	}
}

func (l *ListingQualityMapping) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingQualityMapping starts a listing quality mapping in status proposed.
func NewListingQualityMapping(code string, title string) *ListingQualityMapping {
	return &ListingQualityMapping{
		Code:      code,
		Title:     title,
		Visible:   false,
		StoreID:   "",
		Locale:    "",
		Margin:    0.0,
		Checksum:  "",
		CreatedAt: 0,
		Ratio:     0.0,
		Status:    ListingQualityMappingStatusProposed,
	}
}

// ListingQualityMappingRule is a rule a listing quality mapping must pass. Check returns its problems, or
// none.
type ListingQualityMappingRule interface {
	Check(item *ListingQualityMapping) []string
}

type ListingQualityMappingCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityMappingRule = (*ListingQualityMappingCodePrefixRule)(nil)

func (l *ListingQualityMappingCodePrefixRule) Check(item *ListingQualityMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityMappingRequiredStoreIDRule struct {
	Message string
}

var _ ListingQualityMappingRule = (*ListingQualityMappingRequiredStoreIDRule)(nil)

func (l *ListingQualityMappingRequiredStoreIDRule) Check(item *ListingQualityMapping) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityMappingCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityMappingRule = (*ListingQualityMappingCodeLengthRule)(nil)

func (l *ListingQualityMappingCodeLengthRule) Check(item *ListingQualityMapping) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityMappingRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityMappingRule = (*ListingQualityMappingRatioRangeRule)(nil)

func (l *ListingQualityMappingRatioRangeRule) Check(item *ListingQualityMapping) []string {
	value := item.Ratio
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityMappingLocaleLengthRule struct {
	MaxLength int
}

var _ ListingQualityMappingRule = (*ListingQualityMappingLocaleLengthRule)(nil)

func (l *ListingQualityMappingLocaleLengthRule) Check(item *ListingQualityMapping) []string {
	size := len(item.Locale)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityMappingValidator runs every rule of a listing quality mapping.
type ListingQualityMappingValidator struct {
	Rules []ListingQualityMappingRule
}

func (l *ListingQualityMappingValidator) Validate(item *ListingQualityMapping) []string {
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

func (l *ListingQualityMappingValidator) RequireValid(item *ListingQualityMapping) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityMappingValidator) ValidateAll(items []*ListingQualityMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityMappingValidator() *ListingQualityMappingValidator {
	return &ListingQualityMappingValidator{
		Rules: []ListingQualityMappingRule{
			&ListingQualityMappingCodePrefixRule{Prefix: "REF"},
			&ListingQualityMappingRequiredStoreIDRule{Message: "listing quality mapping needs this field"},
			&ListingQualityMappingCodeLengthRule{MaxLength: 32},
			&ListingQualityMappingRatioRangeRule{Min: 9.2, Max: 3552.1},
			&ListingQualityMappingLocaleLengthRule{MaxLength: 1000},
		},
	}
}

// ListingQualityMappingModifier is one step of the listing quality mapping calculation.
type ListingQualityMappingModifier interface {
	Describe() string
	Adjust(item *ListingQualityMapping, value float64) float64
}

type MinimumListingQualityMappingAdjuster struct {
	Minimum float64
}

var _ ListingQualityMappingModifier = (*MinimumListingQualityMappingAdjuster)(nil)

func (m *MinimumListingQualityMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityMappingAdjuster) Adjust(item *ListingQualityMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingQualityMappingAdjuster struct {
	Percent float64
}

var _ ListingQualityMappingModifier = (*PercentListingQualityMappingAdjuster)(nil)

func (p *PercentListingQualityMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityMappingAdjuster) Adjust(item *ListingQualityMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ListingQualityMappingCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityMappingModifier = (*ListingQualityMappingCreatedAtOffsetAdjuster)(nil)

func (l *ListingQualityMappingCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", l.Weight)
}

func (l *ListingQualityMappingCreatedAtOffsetAdjuster) Adjust(item *ListingQualityMapping, value float64) float64 {
	return value + float64(item.CreatedAt)*l.Weight
}

type FlaggedListingQualityMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityMappingModifier = (*FlaggedListingQualityMappingAdjuster)(nil)

func (f *FlaggedListingQualityMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityMappingAdjuster) Adjust(item *ListingQualityMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingQualityMappingEngine runs the listing quality mapping steps in order and keeps a trace of each.
type ListingQualityMappingEngine struct {
	Steps   []ListingQualityMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityMappingEngine) Compute(item *ListingQualityMapping) float64 {
	current := item.WeightedValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityMappingEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityMappingEngine) EvaluateAll(items []*ListingQualityMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingQualityMappingEngine(flagsValue *flags.Registry) *ListingQualityMappingEngine {
	return &ListingQualityMappingEngine{
		Steps: []ListingQualityMappingModifier{
			&MinimumListingQualityMappingAdjuster{Minimum: 40.0},
			&PercentListingQualityMappingAdjuster{Percent: -21.4},
			&ListingQualityMappingCreatedAtOffsetAdjuster{Weight: 0.43},
			&FlaggedListingQualityMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-mapping-rolling",
				Percent: 6.7,
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 68435.9,
	}
}

// ListingQualityMappingReport totals of listing quality mappings by locale.
type ListingQualityMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityMappingReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"locale", "count", "total", "share"})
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

func BuildListingQualityMappingReport(title string, items []*ListingQualityMapping, clockValue clock.Clock) *ListingQualityMappingReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityMapping) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ListingQualityMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ListingQualityMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyListingQualityMapping names the band a listing quality mapping score falls in.
func ClassifyListingQualityMapping(score float64) string {
	if score < 25.6 {
		return "ok"
	}
	if score < 26.9 {
		return "high"
	}
	if score < 33.4 {
		return "minimal"
	}
	if score < 77.2 {
		return "watch"
	}
	return "elevated"
}
