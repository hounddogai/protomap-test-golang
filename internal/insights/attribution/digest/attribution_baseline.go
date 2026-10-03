package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionBaselineStatus where a attribution baseline is in its life cycle.
type AttributionBaselineStatus string

const (
	AttributionBaselineStatusPlanned    AttributionBaselineStatus = "planned"
	AttributionBaselineStatusScheduled  AttributionBaselineStatus = "scheduled"
	AttributionBaselineStatusInProgress AttributionBaselineStatus = "in_progress"
	AttributionBaselineStatusCompleted  AttributionBaselineStatus = "completed"
	AttributionBaselineStatusCancelled  AttributionBaselineStatus = "cancelled"
)

// AttributionBaseline is a attribution baseline as the attribution team keeps it.
type AttributionBaseline struct {
	Code     string
	Name     string
	Brand    string
	Category string
	Amount   float64
	Status   AttributionBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionBaseline) IsTerminal() bool {
	switch a.Status {
	case AttributionBaselineStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionBaseline) CanMoveTo(next AttributionBaselineStatus) bool {
	switch a.Status {
	case AttributionBaselineStatusPlanned:
		switch next {
		case AttributionBaselineStatusScheduled, AttributionBaselineStatusInProgress:
			return true
		}
		return false
	case AttributionBaselineStatusScheduled:
		switch next {
		case AttributionBaselineStatusInProgress:
			return true
		}
		return false
	case AttributionBaselineStatusInProgress:
		return next == AttributionBaselineStatusCancelled
	case AttributionBaselineStatusCompleted:
		return next == AttributionBaselineStatusCancelled
	}
	return false
}

func (a *AttributionBaseline) MoveTo(next AttributionBaselineStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution baseline %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionBaseline) Label() string {
	return fmt.Sprintf("%v %v", "attribution baseline", a.Code)
}

func (a *AttributionBaseline) MeasuredValue() float64 {
	return a.Amount
}

func (a *AttributionBaseline) Copy() *AttributionBaseline {
	return &AttributionBaseline{
		Code:     a.Code,
		Name:     a.Name,
		Brand:    a.Brand,
		Category: a.Category,
		Amount:   a.Amount,
		Status:   a.Status,
	}
}

func (a *AttributionBaseline) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAttributionBaseline starts a attribution baseline in status planned.
func NewAttributionBaseline(code string, name string) *AttributionBaseline {
	return &AttributionBaseline{
		Code:     code,
		Name:     name,
		Brand:    "",
		Category: "",
		Amount:   0.0,
		Status:   AttributionBaselineStatusPlanned,
	}
}

// AttributionBaselineStore keeps attribution baselines by code.
type AttributionBaselineStore interface {
	Find(code string) (*AttributionBaseline, bool)
	Save(item *AttributionBaseline)
	Remove(code string) bool
	List() []*AttributionBaseline
}

// MemoryAttributionBaselineStore keeps records in memory, in the order they were first saved.
type MemoryAttributionBaselineStore struct {
	Items map[string]*AttributionBaseline
	Order []string
}

var _ AttributionBaselineStore = (*MemoryAttributionBaselineStore)(nil)

func (m *MemoryAttributionBaselineStore) Find(code string) (*AttributionBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionBaselineStore) Save(item *AttributionBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionBaselineStore) Remove(code string) bool {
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

func (m *MemoryAttributionBaselineStore) List() []*AttributionBaseline {
	out := []*AttributionBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionBaselineStore() AttributionBaselineStore {
	return &MemoryAttributionBaselineStore{Items: map[string]*AttributionBaseline{}, Order: []string{}}
}

// CachedAttributionBaselineStore serves reads from a short-lived cache in front of another store.
type CachedAttributionBaselineStore struct {
	Inner  AttributionBaselineStore
	Cache  *cache.TTLCache[*AttributionBaseline]
	Hits   int
	Misses int
}

var _ AttributionBaselineStore = (*CachedAttributionBaselineStore)(nil)

func (c *CachedAttributionBaselineStore) Find(code string) (*AttributionBaseline, bool) {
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

func (c *CachedAttributionBaselineStore) Save(item *AttributionBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionBaselineStore) List() []*AttributionBaseline {
	return c.Inner.List()
}

func NewCachedAttributionBaselineStore(inner AttributionBaselineStore, ttl int, clockValue clock.Clock) AttributionBaselineStore {
	return &CachedAttributionBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionBaselineQuery selects attribution baselines. Empty fields match all.
type AttributionBaselineQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AttributionBaselineQuery) Matches(item *AttributionBaseline) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionBaselineQuery) Apply(items []*AttributionBaseline) []*AttributionBaseline {
	matched := collections.Filter(items, func(candidate *AttributionBaseline) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionBaselines(store AttributionBaselineStore, query *AttributionBaselineQuery) []*AttributionBaseline {
	return query.Apply(store.List())
}

// AttributionBaselineView how screens and exports show a attribution baseline.
type AttributionBaselineView struct {
	Code         string
	Name         string
	Brand        string
	CategoryText string
	AmountText   string
	StatusLabel  string
}

func ToAttributionBaselineView(item *AttributionBaseline) *AttributionBaselineView {
	return &AttributionBaselineView{
		Code:         item.Code,
		Name:         item.Name,
		Brand:        item.Brand,
		CategoryText: text.Truncate(item.Category, 120),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionBaselineViews(items []*AttributionBaseline) []*AttributionBaselineView {
	views := []*AttributionBaselineView{}
	for _, item := range items {
		views = append(views, ToAttributionBaselineView(item))
	}
	return views
}

func SumAttributionBaselineView(view *AttributionBaselineView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// AttributionBaselineReport totals of attribution baselines by category.
type AttributionBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionBaselineReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionBaselineReport(title string, items []*AttributionBaseline, clockValue clock.Clock) *AttributionBaselineReport {
	groups := collections.GroupBy(items, func(entry *AttributionBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AttributionBaseline) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AttributionBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AttributionBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ClassifyAttributionBaseline names the band a attribution baseline score falls in.
func ClassifyAttributionBaseline(score float64) string {
	if score < 37.7 {
		return "low"
	}
	if score < 41.2 {
		return "minimal"
	}
	if score < 78.0 {
		return "critical"
	}
	if score < 91.9 {
		return "watch"
	}
	return "medium"
}
