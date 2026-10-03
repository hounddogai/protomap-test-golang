package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveManifestStatus where a click reserve manifest is in its life cycle.
type ClickReserveManifestStatus string

const (
	ClickReserveManifestStatusProposed  ClickReserveManifestStatus = "proposed"
	ClickReserveManifestStatusApproved  ClickReserveManifestStatus = "approved"
	ClickReserveManifestStatusRejected  ClickReserveManifestStatus = "rejected"
	ClickReserveManifestStatusWithdrawn ClickReserveManifestStatus = "withdrawn"
)

// ClickReserveManifest is one click reserve manifest, with what the planners need to act on it.
type ClickReserveManifest struct {
	Code       string
	Name       string
	Pinned     bool
	Score      float64
	WindowDays int
	Timezone   string
	Discount   float64
	StoreID    string
	Amount     float64
	Status     ClickReserveManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveManifest) IsTerminal() bool {
	switch c.Status {
	case ClickReserveManifestStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClickReserveManifest) CanMoveTo(next ClickReserveManifestStatus) bool {
	switch c.Status {
	case ClickReserveManifestStatusProposed:
		return next == ClickReserveManifestStatusRejected
	case ClickReserveManifestStatusApproved:
		return next == ClickReserveManifestStatusWithdrawn
	case ClickReserveManifestStatusRejected:
		switch next {
		case ClickReserveManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveManifest) MoveTo(next ClickReserveManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveManifest) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClickReserveManifest) NetValue() float64 {
	return math.Round((c.Discount-c.Score)*100) / 100
}

func (c *ClickReserveManifest) Copy() *ClickReserveManifest {
	return &ClickReserveManifest{
		Code:       c.Code,
		Name:       c.Name,
		Pinned:     c.Pinned,
		Score:      c.Score,
		WindowDays: c.WindowDays,
		Timezone:   c.Timezone,
		Discount:   c.Discount,
		StoreID:    c.StoreID,
		Amount:     c.Amount,
		Status:     c.Status,
	}
}

func (c *ClickReserveManifest) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveManifest starts a click reserve manifest in status proposed.
func NewClickReserveManifest(code string, name string) *ClickReserveManifest {
	return &ClickReserveManifest{
		Code:       code,
		Name:       name,
		Pinned:     false,
		Score:      0.0,
		WindowDays: 0,
		Timezone:   "",
		Discount:   0.0,
		StoreID:    "",
		Amount:     0.0,
		Status:     ClickReserveManifestStatusProposed,
	}
}

// ClickReserveManifestStore keeps click reserve manifests by code.
type ClickReserveManifestStore interface {
	Find(code string) (*ClickReserveManifest, bool)
	Save(item *ClickReserveManifest)
	Remove(code string) bool
	List() []*ClickReserveManifest
}

// MemoryClickReserveManifestStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveManifestStore struct {
	Items map[string]*ClickReserveManifest
	Order []string
}

var _ ClickReserveManifestStore = (*MemoryClickReserveManifestStore)(nil)

func (m *MemoryClickReserveManifestStore) Find(code string) (*ClickReserveManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveManifestStore) Save(item *ClickReserveManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveManifestStore) Remove(code string) bool {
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

func (m *MemoryClickReserveManifestStore) List() []*ClickReserveManifest {
	out := []*ClickReserveManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveManifestStore() ClickReserveManifestStore {
	return &MemoryClickReserveManifestStore{Items: map[string]*ClickReserveManifest{}, Order: []string{}}
}

// CachedClickReserveManifestStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveManifestStore struct {
	Inner  ClickReserveManifestStore
	Cache  *cache.TTLCache[*ClickReserveManifest]
	Hits   int
	Misses int
}

var _ ClickReserveManifestStore = (*CachedClickReserveManifestStore)(nil)

func (c *CachedClickReserveManifestStore) Find(code string) (*ClickReserveManifest, bool) {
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

func (c *CachedClickReserveManifestStore) Save(item *ClickReserveManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveManifestStore) List() []*ClickReserveManifest {
	return c.Inner.List()
}

func NewCachedClickReserveManifestStore(inner ClickReserveManifestStore, ttl int, clockValue clock.Clock) ClickReserveManifestStore {
	return &CachedClickReserveManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveManifestQuery selects click reserve manifests. Empty fields match all.
type ClickReserveManifestQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ClickReserveManifestQuery) Matches(item *ClickReserveManifest) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveManifestQuery) Apply(items []*ClickReserveManifest) []*ClickReserveManifest {
	matched := collections.Filter(items, func(candidate *ClickReserveManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveManifests(store ClickReserveManifestStore, query *ClickReserveManifestQuery) []*ClickReserveManifest {
	return query.Apply(store.List())
}

// ClickReserveManifestAdjuster is one step of the click reserve manifest calculation.
type ClickReserveManifestAdjuster interface {
	Describe() string
	Adjust(item *ClickReserveManifest, value float64) float64
}

type ClickReserveManifestDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveManifestAdjuster = (*ClickReserveManifestDiscountOffsetAdjuster)(nil)

func (c *ClickReserveManifestDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ClickReserveManifestDiscountOffsetAdjuster) Adjust(item *ClickReserveManifest, value float64) float64 {
	return value + item.Discount*c.Weight
}

type MinimumClickReserveManifestAdjuster struct {
	Minimum float64
}

var _ ClickReserveManifestAdjuster = (*MinimumClickReserveManifestAdjuster)(nil)

func (m *MinimumClickReserveManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveManifestAdjuster) Adjust(item *ClickReserveManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapClickReserveManifestAdjuster struct {
	Cap float64
}

var _ ClickReserveManifestAdjuster = (*CapClickReserveManifestAdjuster)(nil)

func (c *CapClickReserveManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveManifestAdjuster) Adjust(item *ClickReserveManifest, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedClickReserveManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveManifestAdjuster = (*FlaggedClickReserveManifestAdjuster)(nil)

func (f *FlaggedClickReserveManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveManifestAdjuster) Adjust(item *ClickReserveManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ClickReserveManifestEngine runs the click reserve manifest steps in order and keeps a trace of each.
type ClickReserveManifestEngine struct {
	Steps   []ClickReserveManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveManifestEngine) Price(item *ClickReserveManifest) float64 {
	current := item.NetValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveManifestEngine) EvaluateAll(items []*ClickReserveManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveManifestEngine(flagsValue *flags.Registry) *ClickReserveManifestEngine {
	return &ClickReserveManifestEngine{
		Steps: []ClickReserveManifestAdjuster{
			&ClickReserveManifestDiscountOffsetAdjuster{Weight: 0.06},
			&MinimumClickReserveManifestAdjuster{Minimum: 9.5},
			&CapClickReserveManifestAdjuster{Cap: 45726.0},
			&FlaggedClickReserveManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-manifest-legacy",
				Percent: -7.2,
			},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 18637.9,
	}
}

// ClickReserveManifestView how screens and exports show a click reserve manifest.
type ClickReserveManifestView struct {
	Code           string
	Name           string
	Pinned         string
	Score          string
	WindowDaysText string
	Timezone       string
	Discount       string
	StoreID        string
	Amount         string
	StatusLabel    string
}

func ToClickReserveManifestView(item *ClickReserveManifest) *ClickReserveManifestView {
	return &ClickReserveManifestView{
		Code:           item.Code,
		Name:           item.Name,
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Timezone:       text.Truncate(item.Timezone, 64),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StoreID:        item.StoreID,
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveManifestViews(items []*ClickReserveManifest) []*ClickReserveManifestView {
	views := []*ClickReserveManifestView{}
	for _, item := range items {
		views = append(views, ToClickReserveManifestView(item))
	}
	return views
}

func SumClickReserveManifestView(view *ClickReserveManifestView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedScore + float64(parsedWindowDays) + parsedDiscount, nil
}

// ClickReserveManifestReport totals of click reserve manifests by name.
type ClickReserveManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveManifestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveManifestReport(title string, items []*ClickReserveManifest, clockValue clock.Clock) *ClickReserveManifestReport {
	groups := collections.GroupBy(items, func(entry *ClickReserveManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClickReserveManifest) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClickReserveManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ClickReserveManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClickReserveManifestBudgetFit counts how many amounts fit in a budget of 23299.0, in order.
func ClickReserveManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23299.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeClickReserveManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
