package adjustment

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

// ForecastRunTierStatus where a forecast run tier is in its life cycle.
type ForecastRunTierStatus string

const (
	ForecastRunTierStatusNew     ForecastRunTierStatus = "new"
	ForecastRunTierStatusQueued  ForecastRunTierStatus = "queued"
	ForecastRunTierStatusRunning ForecastRunTierStatus = "running"
	ForecastRunTierStatusDone    ForecastRunTierStatus = "done"
	ForecastRunTierStatusFailed  ForecastRunTierStatus = "failed"
)

// ForecastRunTier is the record of a forecast run tier and its current status.
type ForecastRunTier struct {
	Code       string
	Title      string
	Quantity   int
	VendorID   string
	Attributes map[string]string
	Revision   int
	Status     ForecastRunTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunTier) IsTerminal() bool {
	switch f.Status {
	case ForecastRunTierStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunTier) CanMoveTo(next ForecastRunTierStatus) bool {
	switch f.Status {
	case ForecastRunTierStatusNew:
		switch next {
		case ForecastRunTierStatusRunning, ForecastRunTierStatusDone:
			return true
		}
		return false
	case ForecastRunTierStatusQueued:
		switch next {
		case ForecastRunTierStatusFailed:
			return true
		}
		return false
	case ForecastRunTierStatusRunning:
		return next == ForecastRunTierStatusDone || next == ForecastRunTierStatusFailed
	case ForecastRunTierStatusDone:
		switch next {
		case ForecastRunTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunTier) MoveTo(next ForecastRunTierStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run tier %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *ForecastRunTier) Label() string {
	return fmt.Sprintf("%v %v", "forecast run tier", f.Code)
}

func (f *ForecastRunTier) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *ForecastRunTier) EffectiveLoad() float64 {
	return math.Round((float64(f.Quantity)+float64(f.Revision))*100) / 100
}

func (f *ForecastRunTier) Copy() *ForecastRunTier {
	return &ForecastRunTier{
		Code:       f.Code,
		Title:      f.Title,
		Quantity:   f.Quantity,
		VendorID:   f.VendorID,
		Attributes: f.Attributes,
		Revision:   f.Revision,
		Status:     f.Status,
	}
}

func (f *ForecastRunTier) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewForecastRunTier starts a forecast run tier in status new.
func NewForecastRunTier(code string, title string) *ForecastRunTier {
	return &ForecastRunTier{
		Code:       code,
		Title:      title,
		Quantity:   0,
		VendorID:   "",
		Attributes: map[string]string{},
		Revision:   0,
		Status:     ForecastRunTierStatusNew,
	}
}

// ForecastRunTierStore keeps forecast run tiers by code.
type ForecastRunTierStore interface {
	Find(code string) (*ForecastRunTier, bool)
	Save(item *ForecastRunTier)
	Remove(code string) bool
	List() []*ForecastRunTier
}

// MemoryForecastRunTierStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunTierStore struct {
	Items map[string]*ForecastRunTier
	Order []string
}

var _ ForecastRunTierStore = (*MemoryForecastRunTierStore)(nil)

func (m *MemoryForecastRunTierStore) Find(code string) (*ForecastRunTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunTierStore) Save(item *ForecastRunTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunTierStore) Remove(code string) bool {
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

func (m *MemoryForecastRunTierStore) List() []*ForecastRunTier {
	out := []*ForecastRunTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunTierStore() ForecastRunTierStore {
	return &MemoryForecastRunTierStore{Items: map[string]*ForecastRunTier{}, Order: []string{}}
}

// CachedForecastRunTierStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunTierStore struct {
	Inner  ForecastRunTierStore
	Cache  *cache.TTLCache[*ForecastRunTier]
	Hits   int
	Misses int
}

var _ ForecastRunTierStore = (*CachedForecastRunTierStore)(nil)

func (c *CachedForecastRunTierStore) Find(code string) (*ForecastRunTier, bool) {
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

func (c *CachedForecastRunTierStore) Save(item *ForecastRunTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunTierStore) List() []*ForecastRunTier {
	return c.Inner.List()
}

func NewCachedForecastRunTierStore(inner ForecastRunTierStore, ttl int, clockValue clock.Clock) ForecastRunTierStore {
	return &CachedForecastRunTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunTierQuery selects forecast run tiers. Empty fields match all.
type ForecastRunTierQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunTierQuery) Matches(item *ForecastRunTier) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Revision < f.MinRevision {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunTierQuery) Apply(items []*ForecastRunTier) []*ForecastRunTier {
	matched := collections.Filter(items, func(candidate *ForecastRunTier) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunTiers(store ForecastRunTierStore, query *ForecastRunTierQuery) []*ForecastRunTier {
	return query.Apply(store.List())
}

// ForecastRunTierModifier is one step of the forecast run tier calculation.
type ForecastRunTierModifier interface {
	Describe() string
	Adjust(item *ForecastRunTier, value float64) float64
}

type FlaggedForecastRunTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunTierModifier = (*FlaggedForecastRunTierAdjuster)(nil)

func (f *FlaggedForecastRunTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunTierAdjuster) Adjust(item *ForecastRunTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ForecastRunTierQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunTierModifier = (*ForecastRunTierQuantityOffsetAdjuster)(nil)

func (f *ForecastRunTierQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", f.Weight)
}

func (f *ForecastRunTierQuantityOffsetAdjuster) Adjust(item *ForecastRunTier, value float64) float64 {
	return value + float64(item.Quantity)*f.Weight
}

type RoundingForecastRunTierAdjuster struct {
	Step float64
}

var _ ForecastRunTierModifier = (*RoundingForecastRunTierAdjuster)(nil)

func (r *RoundingForecastRunTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunTierAdjuster) Adjust(item *ForecastRunTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ForecastRunTierEngine runs the forecast run tier steps in order and keeps a trace of each.
type ForecastRunTierEngine struct {
	Steps   []ForecastRunTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunTierEngine) Evaluate(item *ForecastRunTier) float64 {
	current := item.EffectiveLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunTierEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunTierEngine) EvaluateAll(items []*ForecastRunTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultForecastRunTierEngine(flagsValue *flags.Registry) *ForecastRunTierEngine {
	return &ForecastRunTierEngine{
		Steps: []ForecastRunTierModifier{
			&FlaggedForecastRunTierAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-tier-fallback",
				Percent: -0.7,
			},
			&ForecastRunTierQuantityOffsetAdjuster{Weight: 0.95},
			&RoundingForecastRunTierAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 43406.0,
	}
}

// ForecastRunTierView how screens and exports show a forecast run tier.
type ForecastRunTierView struct {
	CodeText     string
	TitleText    string
	Quantity     string
	VendorIDText string
	Revision     string
	StatusLabel  string
}

func ToForecastRunTierView(item *ForecastRunTier) *ForecastRunTierView {
	return &ForecastRunTierView{
		CodeText:     item.Code,
		TitleText:    text.Truncate(item.Title, 80),
		Quantity:     strconv.Itoa(item.Quantity),
		VendorIDText: item.VendorID,
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunTierViews(items []*ForecastRunTier) []*ForecastRunTierView {
	views := []*ForecastRunTierView{}
	for _, item := range items {
		views = append(views, ToForecastRunTierView(item))
	}
	return views
}

func SumForecastRunTierView(view *ForecastRunTierView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedRevision), nil
}

// ForecastRunTierReport totals of forecast run tiers by title.
type ForecastRunTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunTierReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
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

func BuildForecastRunTierReport(title string, items []*ForecastRunTier, clockValue clock.Clock) *ForecastRunTierReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunTier) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeForecastRunTier runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunTier() int {
	policy := retry.DefaultPolicy("forecast-run-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeForecastRunTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ForecastRunTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
