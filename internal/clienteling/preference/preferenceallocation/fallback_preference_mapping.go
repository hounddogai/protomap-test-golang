package preferenceallocation

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackPreferenceMappingStatus where a fallback preference mapping is in its life cycle.
type FallbackPreferenceMappingStatus string

const (
	FallbackPreferenceMappingStatusRequested FallbackPreferenceMappingStatus = "requested"
	FallbackPreferenceMappingStatusGranted   FallbackPreferenceMappingStatus = "granted"
	FallbackPreferenceMappingStatusRevoked   FallbackPreferenceMappingStatus = "revoked"
	FallbackPreferenceMappingStatusExpired   FallbackPreferenceMappingStatus = "expired"
)

// FallbackPreferenceMapping is a fallback preference mapping. Its code is unique within a tenant.
type FallbackPreferenceMapping struct {
	Code     string
	Label    string
	Phone    string
	Active   bool
	Locale   string
	StartsAt int
	VendorID string
	Unit     string
	Minimum  float64
	Maximum  float64
	Source   string
	Status   FallbackPreferenceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPreferenceMapping) IsTerminal() bool {
	switch f.Status {
	case FallbackPreferenceMappingStatusExpired:
		return true
	}
	return false
}

func (f *FallbackPreferenceMapping) CanMoveTo(next FallbackPreferenceMappingStatus) bool {
	switch f.Status {
	case FallbackPreferenceMappingStatusRequested:
		switch next {
		case FallbackPreferenceMappingStatusRevoked:
			return true
		}
		return false
	case FallbackPreferenceMappingStatusGranted:
		return next == FallbackPreferenceMappingStatusRevoked
	case FallbackPreferenceMappingStatusRevoked:
		return next == FallbackPreferenceMappingStatusExpired
	}
	return false
}

func (f *FallbackPreferenceMapping) MoveTo(next FallbackPreferenceMappingStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback preference mapping %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackPreferenceMapping) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FallbackPreferenceMapping) WeightedValue() float64 {
	return math.Round((f.Minimum+float64(f.StartsAt))*100) / 100
}

func (f *FallbackPreferenceMapping) Copy() *FallbackPreferenceMapping {
	return &FallbackPreferenceMapping{
		Code:     f.Code,
		Label:    f.Label,
		Phone:    f.Phone,
		Active:   f.Active,
		Locale:   f.Locale,
		StartsAt: f.StartsAt,
		VendorID: f.VendorID,
		Unit:     f.Unit,
		Minimum:  f.Minimum,
		Maximum:  f.Maximum,
		Source:   f.Source,
		Status:   f.Status,
	}
}

func (f *FallbackPreferenceMapping) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFallbackPreferenceMapping starts a fallback preference mapping in status requested.
func NewFallbackPreferenceMapping(code string, label string) *FallbackPreferenceMapping {
	return &FallbackPreferenceMapping{
		Code:     code,
		Label:    label,
		Phone:    "",
		Active:   false,
		Locale:   "",
		StartsAt: 0,
		VendorID: "",
		Unit:     "",
		Minimum:  0.0,
		Maximum:  0.0,
		Source:   "",
		Status:   FallbackPreferenceMappingStatusRequested,
	}
}

// FallbackPreferenceMappingStore keeps fallback preference mappings by code.
type FallbackPreferenceMappingStore interface {
	Find(code string) (*FallbackPreferenceMapping, bool)
	Save(item *FallbackPreferenceMapping)
	Remove(code string) bool
	List() []*FallbackPreferenceMapping
}

// MemoryFallbackPreferenceMappingStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPreferenceMappingStore struct {
	Items map[string]*FallbackPreferenceMapping
	Order []string
}

var _ FallbackPreferenceMappingStore = (*MemoryFallbackPreferenceMappingStore)(nil)

func (m *MemoryFallbackPreferenceMappingStore) Find(code string) (*FallbackPreferenceMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPreferenceMappingStore) Save(item *FallbackPreferenceMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPreferenceMappingStore) Remove(code string) bool {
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

func (m *MemoryFallbackPreferenceMappingStore) List() []*FallbackPreferenceMapping {
	out := []*FallbackPreferenceMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPreferenceMappingStore() FallbackPreferenceMappingStore {
	return &MemoryFallbackPreferenceMappingStore{
		Items: map[string]*FallbackPreferenceMapping{},
		Order: []string{},
	}
}

// CachedFallbackPreferenceMappingStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPreferenceMappingStore struct {
	Inner  FallbackPreferenceMappingStore
	Cache  *cache.TTLCache[*FallbackPreferenceMapping]
	Hits   int
	Misses int
}

var _ FallbackPreferenceMappingStore = (*CachedFallbackPreferenceMappingStore)(nil)

func (c *CachedFallbackPreferenceMappingStore) Find(code string) (*FallbackPreferenceMapping, bool) {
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

func (c *CachedFallbackPreferenceMappingStore) Save(item *FallbackPreferenceMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPreferenceMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPreferenceMappingStore) List() []*FallbackPreferenceMapping {
	return c.Inner.List()
}

func NewCachedFallbackPreferenceMappingStore(inner FallbackPreferenceMappingStore, ttl int, clockValue clock.Clock) FallbackPreferenceMappingStore {
	return &CachedFallbackPreferenceMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPreferenceMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPreferenceMappingQuery selects fallback preference mappings. Empty fields match all.
type FallbackPreferenceMappingQuery struct {
	Locale     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FallbackPreferenceMappingQuery) Matches(item *FallbackPreferenceMapping) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPreferenceMappingQuery) Apply(items []*FallbackPreferenceMapping) []*FallbackPreferenceMapping {
	matched := collections.Filter(items, func(candidate *FallbackPreferenceMapping) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPreferenceMappings(store FallbackPreferenceMappingStore, query *FallbackPreferenceMappingQuery) []*FallbackPreferenceMapping {
	return query.Apply(store.List())
}

// FallbackPreferenceMappingModifier is one step of the fallback preference mapping calculation.
type FallbackPreferenceMappingModifier interface {
	Describe() string
	Adjust(item *FallbackPreferenceMapping, value float64) float64
}

type CapFallbackPreferenceMappingAdjuster struct {
	Cap float64
}

var _ FallbackPreferenceMappingModifier = (*CapFallbackPreferenceMappingAdjuster)(nil)

func (c *CapFallbackPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackPreferenceMappingAdjuster) Adjust(item *FallbackPreferenceMapping, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFallbackPreferenceMappingAdjuster struct {
	Percent float64
}

var _ FallbackPreferenceMappingModifier = (*PercentFallbackPreferenceMappingAdjuster)(nil)

func (p *PercentFallbackPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackPreferenceMappingAdjuster) Adjust(item *FallbackPreferenceMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFallbackPreferenceMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackPreferenceMappingModifier = (*FlaggedFallbackPreferenceMappingAdjuster)(nil)

func (f *FlaggedFallbackPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackPreferenceMappingAdjuster) Adjust(item *FallbackPreferenceMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFallbackPreferenceMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackPreferenceMappingModifier = (*TieredFallbackPreferenceMappingAdjuster)(nil)

func (tfpma *TieredFallbackPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpma.Bounds))
}

func (tfpma *TieredFallbackPreferenceMappingAdjuster) Adjust(item *FallbackPreferenceMapping, value float64) float64 {
	for index := range len(tfpma.Bounds) {
		if value <= tfpma.Bounds[index] && index < len(tfpma.Rates) {
			return value * tfpma.Rates[index]
		}
	}
	return value
}

type MinimumFallbackPreferenceMappingAdjuster struct {
	Minimum float64
}

var _ FallbackPreferenceMappingModifier = (*MinimumFallbackPreferenceMappingAdjuster)(nil)

func (m *MinimumFallbackPreferenceMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackPreferenceMappingAdjuster) Adjust(item *FallbackPreferenceMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FallbackPreferenceMappingEngine runs the fallback preference mapping steps in order and keeps a trace of
// each.
type FallbackPreferenceMappingEngine struct {
	Steps   []FallbackPreferenceMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackPreferenceMappingEngine) Evaluate(item *FallbackPreferenceMapping) float64 {
	current := item.WeightedValue()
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

func (f *FallbackPreferenceMappingEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackPreferenceMappingEngine) EvaluateAll(items []*FallbackPreferenceMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackPreferenceMappingEngine(flagsValue *flags.Registry) *FallbackPreferenceMappingEngine {
	return &FallbackPreferenceMappingEngine{
		Steps: []FallbackPreferenceMappingModifier{
			&CapFallbackPreferenceMappingAdjuster{Cap: 36118.0},
			&PercentFallbackPreferenceMappingAdjuster{Percent: 3.6},
			&FlaggedFallbackPreferenceMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-preference-mapping-weighted",
				Percent: 8.3,
			},
			&TieredFallbackPreferenceMappingAdjuster{
				Bounds: []float64{7621.0, 8576.0, 9293.0},
				Rates:  []float64{0.88, 0.91, 1.11},
			},
			&MinimumFallbackPreferenceMappingAdjuster{Minimum: 30.8},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 40544.6,
	}
}

// FallbackPreferenceMappingView how screens and exports show a fallback preference mapping.
type FallbackPreferenceMappingView struct {
	CodeText    string
	LabelText   string
	Phone       string
	ActiveText  string
	Locale      string
	StartsAt    string
	VendorID    string
	Unit        string
	Minimum     string
	Maximum     string
	Source      string
	StatusLabel string
}

func ToFallbackPreferenceMappingView(item *FallbackPreferenceMapping) *FallbackPreferenceMappingView {
	return &FallbackPreferenceMappingView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		Phone:       text.Truncate(item.Phone, 64),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		Locale:      item.Locale,
		StartsAt:    strconv.Itoa(item.StartsAt),
		VendorID:    item.VendorID,
		Unit:        item.Unit,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Source:      text.Truncate(item.Source, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackPreferenceMappingViews(items []*FallbackPreferenceMapping) []*FallbackPreferenceMappingView {
	views := []*FallbackPreferenceMappingView{}
	for _, item := range items {
		views = append(views, ToFallbackPreferenceMappingView(item))
	}
	return views
}

func SumFallbackPreferenceMappingView(view *FallbackPreferenceMappingView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedStartsAt) + parsedMinimum + parsedMaximum, nil
}

// FallbackPreferenceMappingReport totals of fallback preference mappings by locale.
type FallbackPreferenceMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackPreferenceMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackPreferenceMappingReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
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

func BuildFallbackPreferenceMappingReport(title string, items []*FallbackPreferenceMapping, clockValue clock.Clock) *FallbackPreferenceMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &FallbackPreferenceMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func FallbackPreferenceMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func FallbackPreferenceMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
