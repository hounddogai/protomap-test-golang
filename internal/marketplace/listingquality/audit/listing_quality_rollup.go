package audit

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

// ListingQualityRollupStatus where a listing quality rollup is in its life cycle.
type ListingQualityRollupStatus string

const (
	ListingQualityRollupStatusDraft     ListingQualityRollupStatus = "draft"
	ListingQualityRollupStatusPending   ListingQualityRollupStatus = "pending"
	ListingQualityRollupStatusActive    ListingQualityRollupStatus = "active"
	ListingQualityRollupStatusSuspended ListingQualityRollupStatus = "suspended"
	ListingQualityRollupStatusClosed    ListingQualityRollupStatus = "closed"
)

// ListingQualityRollup is the record of a listing quality rollup and its current status.
type ListingQualityRollup struct {
	Code       string
	Name       string
	Timezone   string
	Minimum    float64
	Attributes map[string]string
	PackSize   int
	Status     ListingQualityRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityRollup) IsTerminal() bool {
	switch l.Status {
	case ListingQualityRollupStatusClosed:
		return true
	}
	return false
}

func (l *ListingQualityRollup) CanMoveTo(next ListingQualityRollupStatus) bool {
	switch l.Status {
	case ListingQualityRollupStatusDraft:
		switch next {
		case ListingQualityRollupStatusSuspended:
			return true
		}
		return false
	case ListingQualityRollupStatusPending:
		return next == ListingQualityRollupStatusActive || next == ListingQualityRollupStatusSuspended
	case ListingQualityRollupStatusActive:
		switch next {
		case ListingQualityRollupStatusClosed:
			return true
		}
		return false
	case ListingQualityRollupStatusSuspended:
		return next == ListingQualityRollupStatusClosed
	}
	return false
}

func (l *ListingQualityRollup) MoveTo(next ListingQualityRollupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality rollup %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityRollup) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *ListingQualityRollup) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *ListingQualityRollup) AdjustedTotal() float64 {
	return math.Round((l.Minimum-float64(l.PackSize))*100) / 100
}

func (l *ListingQualityRollup) Copy() *ListingQualityRollup {
	return &ListingQualityRollup{
		Code:       l.Code,
		Name:       l.Name,
		Timezone:   l.Timezone,
		Minimum:    l.Minimum,
		Attributes: l.Attributes,
		PackSize:   l.PackSize,
		Status:     l.Status,
	}
}

func (l *ListingQualityRollup) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingQualityRollup starts a listing quality rollup in status draft.
func NewListingQualityRollup(code string, name string) *ListingQualityRollup {
	return &ListingQualityRollup{
		Code:       code,
		Name:       name,
		Timezone:   "",
		Minimum:    0.0,
		Attributes: map[string]string{},
		PackSize:   0,
		Status:     ListingQualityRollupStatusDraft,
	}
}

// ListingQualityRollupStore keeps listing quality rollups by code.
type ListingQualityRollupStore interface {
	Find(code string) (*ListingQualityRollup, bool)
	Save(item *ListingQualityRollup)
	Remove(code string) bool
	List() []*ListingQualityRollup
}

// MemoryListingQualityRollupStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityRollupStore struct {
	Items map[string]*ListingQualityRollup
	Order []string
}

var _ ListingQualityRollupStore = (*MemoryListingQualityRollupStore)(nil)

func (m *MemoryListingQualityRollupStore) Find(code string) (*ListingQualityRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityRollupStore) Save(item *ListingQualityRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityRollupStore) Remove(code string) bool {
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

func (m *MemoryListingQualityRollupStore) List() []*ListingQualityRollup {
	out := []*ListingQualityRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityRollupStore() ListingQualityRollupStore {
	return &MemoryListingQualityRollupStore{Items: map[string]*ListingQualityRollup{}, Order: []string{}}
}

// CachedListingQualityRollupStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityRollupStore struct {
	Inner  ListingQualityRollupStore
	Cache  *cache.TTLCache[*ListingQualityRollup]
	Hits   int
	Misses int
}

var _ ListingQualityRollupStore = (*CachedListingQualityRollupStore)(nil)

func (c *CachedListingQualityRollupStore) Find(code string) (*ListingQualityRollup, bool) {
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

func (c *CachedListingQualityRollupStore) Save(item *ListingQualityRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityRollupStore) List() []*ListingQualityRollup {
	return c.Inner.List()
}

func NewCachedListingQualityRollupStore(inner ListingQualityRollupStore, ttl int, clockValue clock.Clock) ListingQualityRollupStore {
	return &CachedListingQualityRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityRollupQuery selects listing quality rollups. Empty fields match all.
type ListingQualityRollupQuery struct {
	Name        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityRollupQuery) Matches(item *ListingQualityRollup) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.PackSize < l.MinPackSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityRollupQuery) Apply(items []*ListingQualityRollup) []*ListingQualityRollup {
	matched := collections.Filter(items, func(candidate *ListingQualityRollup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityRollups(store ListingQualityRollupStore, query *ListingQualityRollupQuery) []*ListingQualityRollup {
	return query.Apply(store.List())
}

// ListingQualityRollupStep is one step of the listing quality rollup calculation.
type ListingQualityRollupStep interface {
	Describe() string
	Adjust(item *ListingQualityRollup, value float64) float64
}

type FlaggedListingQualityRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityRollupStep = (*FlaggedListingQualityRollupAdjuster)(nil)

func (f *FlaggedListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityRollupAdjuster) Adjust(item *ListingQualityRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapListingQualityRollupAdjuster struct {
	Cap float64
}

var _ ListingQualityRollupStep = (*CapListingQualityRollupAdjuster)(nil)

func (c *CapListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityRollupAdjuster) Adjust(item *ListingQualityRollup, value float64) float64 {
	return min(value, c.Cap)
}

type TieredListingQualityRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityRollupStep = (*TieredListingQualityRollupAdjuster)(nil)

func (tlqra *TieredListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqra.Bounds))
}

func (tlqra *TieredListingQualityRollupAdjuster) Adjust(item *ListingQualityRollup, value float64) float64 {
	for index := range len(tlqra.Bounds) {
		if value <= tlqra.Bounds[index] && index < len(tlqra.Rates) {
			return value * tlqra.Rates[index]
		}
	}
	return value
}

type MinimumListingQualityRollupAdjuster struct {
	Minimum float64
}

var _ ListingQualityRollupStep = (*MinimumListingQualityRollupAdjuster)(nil)

func (m *MinimumListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityRollupAdjuster) Adjust(item *ListingQualityRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingQualityRollupAdjuster struct {
	Percent float64
}

var _ ListingQualityRollupStep = (*PercentListingQualityRollupAdjuster)(nil)

func (p *PercentListingQualityRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityRollupAdjuster) Adjust(item *ListingQualityRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingQualityRollupEngine runs the listing quality rollup steps in order and keeps a trace of each.
type ListingQualityRollupEngine struct {
	Steps   []ListingQualityRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityRollupEngine) Run(item *ListingQualityRollup) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityRollupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityRollupEngine) EvaluateAll(items []*ListingQualityRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityRollupEngine(flagsValue *flags.Registry) *ListingQualityRollupEngine {
	return &ListingQualityRollupEngine{
		Steps: []ListingQualityRollupStep{
			&FlaggedListingQualityRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-rollup-capped",
				Percent: 9.1,
			},
			&CapListingQualityRollupAdjuster{Cap: 31041.0},
			&TieredListingQualityRollupAdjuster{
				Bounds: []float64{4349.0, 6469.0, 6890.0, 8519.0},
				Rates:  []float64{1.12, 0.85, 1.1, 0.94},
			},
			&MinimumListingQualityRollupAdjuster{Minimum: 13.8},
			&PercentListingQualityRollupAdjuster{Percent: -13.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 3312.0,
	}
}

// ListingQualityRollupView how screens and exports show a listing quality rollup.
type ListingQualityRollupView struct {
	Code        string
	NameText    string
	Timezone    string
	MinimumText string
	PackSize    string
	StatusLabel string
}

func ToListingQualityRollupView(item *ListingQualityRollup) *ListingQualityRollupView {
	return &ListingQualityRollupView{
		Code:        item.Code,
		NameText:    item.Name,
		Timezone:    text.Truncate(item.Timezone, 64),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityRollupViews(items []*ListingQualityRollup) []*ListingQualityRollupView {
	views := []*ListingQualityRollupView{}
	for _, item := range items {
		views = append(views, ToListingQualityRollupView(item))
	}
	return views
}

func SumListingQualityRollupView(view *ListingQualityRollupView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedMinimum + float64(parsedPackSize), nil
}

// ListingQualityRollupReport totals of listing quality rollups by name.
type ListingQualityRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityRollupReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildListingQualityRollupReport(title string, items []*ListingQualityRollup, clockValue clock.Clock) *ListingQualityRollupReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityRollup) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeListingQualityRollup runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityRollup() int {
	policy := retry.DefaultPolicy("listing-quality-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingQualityRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ListingQualityRollupBudgetFit counts how many amounts fit in a budget of 55257.0, in order.
func ListingQualityRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55257.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
