package entry

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityForecastStatus where a listing quality forecast is in its life cycle.
type ListingQualityForecastStatus string

const (
	ListingQualityForecastStatusNew     ListingQualityForecastStatus = "new"
	ListingQualityForecastStatusQueued  ListingQualityForecastStatus = "queued"
	ListingQualityForecastStatusRunning ListingQualityForecastStatus = "running"
	ListingQualityForecastStatusDone    ListingQualityForecastStatus = "done"
	ListingQualityForecastStatusFailed  ListingQualityForecastStatus = "failed"
)

// ListingQualityForecast is a listing quality forecast as the listing quality team keeps it.
type ListingQualityForecast struct {
	Code        string
	Label       string
	Attempts    int
	Region      string
	ExternalRef string
	PackSize    int
	Status      ListingQualityForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityForecast) IsTerminal() bool {
	switch l.Status {
	case ListingQualityForecastStatusFailed:
		return true
	}
	return false
}

func (l *ListingQualityForecast) CanMoveTo(next ListingQualityForecastStatus) bool {
	switch l.Status {
	case ListingQualityForecastStatusNew:
		switch next {
		case ListingQualityForecastStatusDone:
			return true
		}
		return false
	case ListingQualityForecastStatusQueued:
		switch next {
		case ListingQualityForecastStatusDone, ListingQualityForecastStatusFailed:
			return true
		}
		return false
	case ListingQualityForecastStatusRunning:
		return next == ListingQualityForecastStatusDone || next == ListingQualityForecastStatusFailed
	case ListingQualityForecastStatusDone:
		return next == ListingQualityForecastStatusFailed
	}
	return false
}

func (l *ListingQualityForecast) MoveTo(next ListingQualityForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality forecast", l.Code)
}

func (l *ListingQualityForecast) EffectiveTotal() float64 {
	return math.Round((float64(l.Attempts)+float64(l.PackSize))*100) / 100
}

func (l *ListingQualityForecast) Copy() *ListingQualityForecast {
	return &ListingQualityForecast{
		Code:        l.Code,
		Label:       l.Label,
		Attempts:    l.Attempts,
		Region:      l.Region,
		ExternalRef: l.ExternalRef,
		PackSize:    l.PackSize,
		Status:      l.Status,
	}
}

func (l *ListingQualityForecast) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityForecast starts a listing quality forecast in status new.
func NewListingQualityForecast(code string, label string) *ListingQualityForecast {
	return &ListingQualityForecast{
		Code:        code,
		Label:       label,
		Attempts:    0,
		Region:      "",
		ExternalRef: "",
		PackSize:    0,
		Status:      ListingQualityForecastStatusNew,
	}
}

// ListingQualityForecastRule is a rule a listing quality forecast must pass. Check returns its problems, or
// none.
type ListingQualityForecastRule interface {
	Check(item *ListingQualityForecast) []string
}

type ListingQualityForecastCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityForecastRule = (*ListingQualityForecastCodeLengthRule)(nil)

func (l *ListingQualityForecastCodeLengthRule) Check(item *ListingQualityForecast) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityForecastLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityForecastRule = (*ListingQualityForecastLabelLengthRule)(nil)

func (l *ListingQualityForecastLabelLengthRule) Check(item *ListingQualityForecast) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityForecastAllowedRegionRule struct {
	Allowed []string
}

var _ ListingQualityForecastRule = (*ListingQualityForecastAllowedRegionRule)(nil)

func (l *ListingQualityForecastAllowedRegionRule) Check(item *ListingQualityForecast) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is expired", item.Region)}
	}
	return []string{}
}

type ListingQualityForecastCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityForecastRule = (*ListingQualityForecastCodePrefixRule)(nil)

func (l *ListingQualityForecastCodePrefixRule) Check(item *ListingQualityForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// ListingQualityForecastValidator runs every rule of a listing quality forecast.
type ListingQualityForecastValidator struct {
	Rules []ListingQualityForecastRule
}

func (l *ListingQualityForecastValidator) Validate(item *ListingQualityForecast) []string {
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

func (l *ListingQualityForecastValidator) RequireValid(item *ListingQualityForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityForecastValidator) ValidateAll(items []*ListingQualityForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityForecastValidator() *ListingQualityForecastValidator {
	return &ListingQualityForecastValidator{
		Rules: []ListingQualityForecastRule{
			&ListingQualityForecastCodeLengthRule{MaxLength: 255},
			&ListingQualityForecastLabelLengthRule{MaxLength: 86400},
			&ListingQualityForecastAllowedRegionRule{Allowed: []string{"global", "scheduled"}},
			&ListingQualityForecastCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ListingQualityForecastStore keeps listing quality forecasts by code.
type ListingQualityForecastStore interface {
	Find(code string) (*ListingQualityForecast, bool)
	Save(item *ListingQualityForecast)
	Remove(code string) bool
	List() []*ListingQualityForecast
}

// MemoryListingQualityForecastStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityForecastStore struct {
	Items map[string]*ListingQualityForecast
	Order []string
}

var _ ListingQualityForecastStore = (*MemoryListingQualityForecastStore)(nil)

func (m *MemoryListingQualityForecastStore) Find(code string) (*ListingQualityForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityForecastStore) Save(item *ListingQualityForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityForecastStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryListingQualityForecastStore) List() []*ListingQualityForecast {
	out := []*ListingQualityForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityForecastStore() ListingQualityForecastStore {
	return &MemoryListingQualityForecastStore{Items: map[string]*ListingQualityForecast{}, Order: []string{}}
}

// CachedListingQualityForecastStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityForecastStore struct {
	Inner  ListingQualityForecastStore
	Cache  *cache.TTLCache[*ListingQualityForecast]
	Hits   int
	Misses int
}

var _ ListingQualityForecastStore = (*CachedListingQualityForecastStore)(nil)

func (c *CachedListingQualityForecastStore) Find(code string) (*ListingQualityForecast, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedListingQualityForecastStore) Save(item *ListingQualityForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityForecastStore) List() []*ListingQualityForecast {
	return c.Inner.List()
}

func NewCachedListingQualityForecastStore(inner ListingQualityForecastStore, ttl int, clockValue clock.Clock) ListingQualityForecastStore {
	return &CachedListingQualityForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityForecastQuery selects listing quality forecasts. Empty fields match all.
type ListingQualityForecastQuery struct {
	Region      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityForecastQuery) Matches(item *ListingQualityForecast) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Attempts < l.MinAttempts {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityForecastQuery) Apply(items []*ListingQualityForecast) []*ListingQualityForecast {
	matched := collections.Filter(items, func(candidate *ListingQualityForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityForecasts(store ListingQualityForecastStore, query *ListingQualityForecastQuery) []*ListingQualityForecast {
	return query.Apply(store.List())
}

// ListingQualityForecastModifier is one step of the listing quality forecast calculation.
type ListingQualityForecastModifier interface {
	Describe() string
	Adjust(item *ListingQualityForecast, value float64) float64
}

type PercentListingQualityForecastAdjuster struct {
	Percent float64
}

var _ ListingQualityForecastModifier = (*PercentListingQualityForecastAdjuster)(nil)

func (p *PercentListingQualityForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityForecastAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ListingQualityForecastPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityForecastModifier = (*ListingQualityForecastPackSizeOffsetAdjuster)(nil)

func (l *ListingQualityForecastPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", l.Weight)
}

func (l *ListingQualityForecastPackSizeOffsetAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	return value + float64(item.PackSize)*l.Weight
}

type TieredListingQualityForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityForecastModifier = (*TieredListingQualityForecastAdjuster)(nil)

func (tlqfa *TieredListingQualityForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqfa.Bounds))
}

func (tlqfa *TieredListingQualityForecastAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	for index := range len(tlqfa.Bounds) {
		if value <= tlqfa.Bounds[index] && index < len(tlqfa.Rates) {
			return value * tlqfa.Rates[index]
		}
	}
	return value
}

type FlaggedListingQualityForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityForecastModifier = (*FlaggedListingQualityForecastAdjuster)(nil)

func (f *FlaggedListingQualityForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityForecastAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingListingQualityForecastAdjuster struct {
	Step float64
}

var _ ListingQualityForecastModifier = (*RoundingListingQualityForecastAdjuster)(nil)

func (r *RoundingListingQualityForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityForecastAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumListingQualityForecastAdjuster struct {
	Minimum float64
}

var _ ListingQualityForecastModifier = (*MinimumListingQualityForecastAdjuster)(nil)

func (m *MinimumListingQualityForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityForecastAdjuster) Adjust(item *ListingQualityForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ListingQualityForecastEngine runs the listing quality forecast steps in order and keeps a trace of each.
type ListingQualityForecastEngine struct {
	Steps   []ListingQualityForecastModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityForecastEngine) Compute(item *ListingQualityForecast) float64 {
	current := item.EffectiveTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityForecastEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityForecastEngine) EvaluateAll(items []*ListingQualityForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingQualityForecastEngine(flagsValue *flags.Registry) *ListingQualityForecastEngine {
	return &ListingQualityForecastEngine{
		Steps: []ListingQualityForecastModifier{
			&PercentListingQualityForecastAdjuster{Percent: 24.5},
			&ListingQualityForecastPackSizeOffsetAdjuster{Weight: 0.63},
			&TieredListingQualityForecastAdjuster{
				Bounds: []float64{1598.0, 3010.0, 5712.0},
				Rates:  []float64{0.99, 0.82, 0.94},
			},
			&FlaggedListingQualityForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-forecast-capped",
				Percent: -6.0,
			},
			&RoundingListingQualityForecastAdjuster{Step: 1.0},
			&MinimumListingQualityForecastAdjuster{Minimum: 23.9},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 38661.7,
	}
}

// ListingQualityForecastReport totals of listing quality forecasts by region.
type ListingQualityForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityForecastReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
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

func BuildListingQualityForecastReport(title string, items []*ListingQualityForecast, clockValue clock.Clock) *ListingQualityForecastReport {
	groups := collections.GroupBy(items, func(entryValue *ListingQualityForecast) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *ListingQualityForecast) float64 { return entryValue.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ListingQualityForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 3.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeListingQualityForecast runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityForecast() int {
	policy := retry.DefaultPolicy("listing-quality-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
