// Package preference holds the basket preference records of insights's basket work, and the rules, stores,
// and calculations around them.
package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketPreferenceStatus where a basket preference is in its life cycle.
type BasketPreferenceStatus string

const (
	BasketPreferenceStatusIdle     BasketPreferenceStatus = "idle"
	BasketPreferenceStatusWarming  BasketPreferenceStatus = "warming"
	BasketPreferenceStatusReady    BasketPreferenceStatus = "ready"
	BasketPreferenceStatusDraining BasketPreferenceStatus = "draining"
	BasketPreferenceStatusStopped  BasketPreferenceStatus = "stopped"
)

// BasketPreference is one basket preference, with what the planners need to act on it.
type BasketPreference struct {
	Code      string
	Label     string
	ShelfCode string
	CreatedAt int
	StartsAt  int
	Threshold float64
	StoreID   string
	UnitPrice float64
	UpdatedAt int
	Status    BasketPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketPreference) IsTerminal() bool {
	switch b.Status {
	case BasketPreferenceStatusStopped:
		return true
	}
	return false
}

func (b *BasketPreference) CanMoveTo(next BasketPreferenceStatus) bool {
	switch b.Status {
	case BasketPreferenceStatusIdle:
		switch next {
		case BasketPreferenceStatusWarming, BasketPreferenceStatusReady:
			return true
		}
		return false
	case BasketPreferenceStatusWarming:
		return next == BasketPreferenceStatusStopped
	case BasketPreferenceStatusReady:
		return next == BasketPreferenceStatusStopped
	case BasketPreferenceStatusDraining:
		switch next {
		case BasketPreferenceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BasketPreference) MoveTo(next BasketPreferenceStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket preference %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	return nil
}

func (b *BasketPreference) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BasketPreference) AdjustedExposure() float64 {
	return math.Round(b.UnitPrice*float64(b.CreatedAt)*100) / 100
}

func (b *BasketPreference) Copy() *BasketPreference {
	return &BasketPreference{
		Code:      b.Code,
		Label:     b.Label,
		ShelfCode: b.ShelfCode,
		CreatedAt: b.CreatedAt,
		StartsAt:  b.StartsAt,
		Threshold: b.Threshold,
		StoreID:   b.StoreID,
		UnitPrice: b.UnitPrice,
		UpdatedAt: b.UpdatedAt,
		Status:    b.Status,
	}
}

func (b *BasketPreference) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBasketPreference starts a basket preference in status idle.
func NewBasketPreference(code string, label string) *BasketPreference {
	return &BasketPreference{
		Code:      code,
		Label:     label,
		ShelfCode: "",
		CreatedAt: 0,
		StartsAt:  0,
		Threshold: 0.0,
		StoreID:   "",
		UnitPrice: 0.0,
		UpdatedAt: 0,
		Status:    BasketPreferenceStatusIdle,
	}
}

// BasketPreferenceStore keeps basket preferences by code.
type BasketPreferenceStore interface {
	Find(code string) (*BasketPreference, bool)
	Save(item *BasketPreference)
	Remove(code string) bool
	List() []*BasketPreference
}

// MemoryBasketPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryBasketPreferenceStore struct {
	Items map[string]*BasketPreference
	Order []string
}

var _ BasketPreferenceStore = (*MemoryBasketPreferenceStore)(nil)

func (m *MemoryBasketPreferenceStore) Find(code string) (*BasketPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketPreferenceStore) Save(item *BasketPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketPreferenceStore) Remove(code string) bool {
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

func (m *MemoryBasketPreferenceStore) List() []*BasketPreference {
	out := []*BasketPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketPreferenceStore() BasketPreferenceStore {
	return &MemoryBasketPreferenceStore{Items: map[string]*BasketPreference{}, Order: []string{}}
}

// CachedBasketPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedBasketPreferenceStore struct {
	Inner  BasketPreferenceStore
	Cache  *cache.TTLCache[*BasketPreference]
	Hits   int
	Misses int
}

var _ BasketPreferenceStore = (*CachedBasketPreferenceStore)(nil)

func (c *CachedBasketPreferenceStore) Find(code string) (*BasketPreference, bool) {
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

func (c *CachedBasketPreferenceStore) Save(item *BasketPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketPreferenceStore) List() []*BasketPreference {
	return c.Inner.List()
}

func NewCachedBasketPreferenceStore(inner BasketPreferenceStore, ttl int, clockValue clock.Clock) BasketPreferenceStore {
	return &CachedBasketPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketPreferenceQuery selects basket preferences. Empty fields match all.
type BasketPreferenceQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (b *BasketPreferenceQuery) Matches(item *BasketPreference) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.StartsAt < b.MinStartsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketPreferenceQuery) Apply(items []*BasketPreference) []*BasketPreference {
	matched := collections.Filter(items, func(candidate *BasketPreference) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketPreferences(store BasketPreferenceStore, query *BasketPreferenceQuery) []*BasketPreference {
	return query.Apply(store.List())
}

// BasketPreferenceFactor is one step of the basket preference calculation.
type BasketPreferenceFactor interface {
	Describe() string
	Adjust(item *BasketPreference, value float64) float64
}

type CapBasketPreferenceAdjuster struct {
	Cap float64
}

var _ BasketPreferenceFactor = (*CapBasketPreferenceAdjuster)(nil)

func (c *CapBasketPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketPreferenceAdjuster) Adjust(item *BasketPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBasketPreferenceAdjuster struct {
	Minimum float64
}

var _ BasketPreferenceFactor = (*MinimumBasketPreferenceAdjuster)(nil)

func (m *MinimumBasketPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketPreferenceAdjuster) Adjust(item *BasketPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBasketPreferenceAdjuster struct {
	Percent float64
}

var _ BasketPreferenceFactor = (*PercentBasketPreferenceAdjuster)(nil)

func (p *PercentBasketPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketPreferenceAdjuster) Adjust(item *BasketPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelBasketPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ BasketPreferenceFactor = (*LabelBasketPreferenceAdjuster)(nil)

func (l *LabelBasketPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBasketPreferenceAdjuster) Adjust(item *BasketPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingBasketPreferenceAdjuster struct {
	Step float64
}

var _ BasketPreferenceFactor = (*RoundingBasketPreferenceAdjuster)(nil)

func (r *RoundingBasketPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketPreferenceAdjuster) Adjust(item *BasketPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BasketPreferenceEngine runs the basket preference steps in order and keeps a trace of each.
type BasketPreferenceEngine struct {
	Steps   []BasketPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketPreferenceEngine) Price(item *BasketPreference) float64 {
	current := item.AdjustedExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketPreferenceEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketPreferenceEngine) EvaluateAll(items []*BasketPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketPreferenceEngine() *BasketPreferenceEngine {
	return &BasketPreferenceEngine{
		Steps: []BasketPreferenceFactor{
			&CapBasketPreferenceAdjuster{Cap: 17631.0},
			&MinimumBasketPreferenceAdjuster{Minimum: 4.8},
			&PercentBasketPreferenceAdjuster{Percent: 19.8},
			&LabelBasketPreferenceAdjuster{Factors: map[string]float64{"north": 0.76}},
			&RoundingBasketPreferenceAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 38025.4,
	}
}

// BasketPreferenceView how screens and exports show a basket preference.
type BasketPreferenceView struct {
	CodeText      string
	Label         string
	ShelfCode     string
	CreatedAtText string
	StartsAt      string
	Threshold     string
	StoreIDText   string
	UnitPriceText string
	UpdatedAt     string
	StatusLabel   string
}

func ToBasketPreferenceView(item *BasketPreference) *BasketPreferenceView {
	return &BasketPreferenceView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 80),
		ShelfCode:     item.ShelfCode,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StoreIDText:   item.StoreID,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBasketPreferenceViews(items []*BasketPreference) []*BasketPreferenceView {
	views := []*BasketPreferenceView{}
	for _, item := range items {
		views = append(views, ToBasketPreferenceView(item))
	}
	return views
}

func SumBasketPreferenceView(view *BasketPreferenceView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedStartsAt) + parsedThreshold, nil
}

// BasketPreferenceReport totals of basket preferences by label.
type BasketPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketPreferenceReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketPreferenceReport(title string, items []*BasketPreference, clockValue clock.Clock) *BasketPreferenceReport {
	groups := collections.GroupBy(items, func(entry *BasketPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketPreference) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BasketPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeBasketPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
