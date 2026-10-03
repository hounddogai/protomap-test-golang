package template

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

// GlobalLocalizationQuotaStatus where a global localization quota is in its life cycle.
type GlobalLocalizationQuotaStatus string

const (
	GlobalLocalizationQuotaStatusDraft     GlobalLocalizationQuotaStatus = "draft"
	GlobalLocalizationQuotaStatusPending   GlobalLocalizationQuotaStatus = "pending"
	GlobalLocalizationQuotaStatusActive    GlobalLocalizationQuotaStatus = "active"
	GlobalLocalizationQuotaStatusSuspended GlobalLocalizationQuotaStatus = "suspended"
	GlobalLocalizationQuotaStatusClosed    GlobalLocalizationQuotaStatus = "closed"
)

// GlobalLocalizationQuota is the record of a global localization quota and its current status.
type GlobalLocalizationQuota struct {
	Code       string
	Title      string
	Category   string
	Region     string
	Aisle      string
	FloorValue float64
	Active     bool
	Status     GlobalLocalizationQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalLocalizationQuota) IsTerminal() bool {
	switch g.Status {
	case GlobalLocalizationQuotaStatusClosed:
		return true
	}
	return false
}

func (g *GlobalLocalizationQuota) CanMoveTo(next GlobalLocalizationQuotaStatus) bool {
	switch g.Status {
	case GlobalLocalizationQuotaStatusDraft:
		switch next {
		case GlobalLocalizationQuotaStatusActive:
			return true
		}
		return false
	case GlobalLocalizationQuotaStatusPending:
		switch next {
		case GlobalLocalizationQuotaStatusSuspended, GlobalLocalizationQuotaStatusClosed:
			return true
		}
		return false
	case GlobalLocalizationQuotaStatusActive:
		return next == GlobalLocalizationQuotaStatusClosed
	case GlobalLocalizationQuotaStatusSuspended:
		switch next {
		case GlobalLocalizationQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalLocalizationQuota) MoveTo(next GlobalLocalizationQuotaStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global localization quota %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalLocalizationQuota) Label() string {
	return fmt.Sprintf("%v %v", "global localization quota", g.Code)
}

func (g *GlobalLocalizationQuota) MeasuredValue() float64 {
	return g.FloorValue
}

func (g *GlobalLocalizationQuota) Copy() *GlobalLocalizationQuota {
	return &GlobalLocalizationQuota{
		Code:       g.Code,
		Title:      g.Title,
		Category:   g.Category,
		Region:     g.Region,
		Aisle:      g.Aisle,
		FloorValue: g.FloorValue,
		Active:     g.Active,
		Status:     g.Status,
	}
}

func (g *GlobalLocalizationQuota) GroupKey() string {
	return text.Normalize(g.Category)
}

// NewGlobalLocalizationQuota starts a global localization quota in status draft.
func NewGlobalLocalizationQuota(code string, title string) *GlobalLocalizationQuota {
	return &GlobalLocalizationQuota{
		Code:       code,
		Title:      title,
		Category:   "",
		Region:     "",
		Aisle:      "",
		FloorValue: 0.0,
		Active:     false,
		Status:     GlobalLocalizationQuotaStatusDraft,
	}
}

// GlobalLocalizationQuotaStore keeps global localization quotas by code.
type GlobalLocalizationQuotaStore interface {
	Find(code string) (*GlobalLocalizationQuota, bool)
	Save(item *GlobalLocalizationQuota)
	Remove(code string) bool
	List() []*GlobalLocalizationQuota
}

// MemoryGlobalLocalizationQuotaStore keeps records in memory, in the order they were first saved.
type MemoryGlobalLocalizationQuotaStore struct {
	Items map[string]*GlobalLocalizationQuota
	Order []string
}

var _ GlobalLocalizationQuotaStore = (*MemoryGlobalLocalizationQuotaStore)(nil)

func (m *MemoryGlobalLocalizationQuotaStore) Find(code string) (*GlobalLocalizationQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalLocalizationQuotaStore) Save(item *GlobalLocalizationQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalLocalizationQuotaStore) Remove(code string) bool {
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

func (m *MemoryGlobalLocalizationQuotaStore) List() []*GlobalLocalizationQuota {
	out := []*GlobalLocalizationQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalLocalizationQuotaStore() GlobalLocalizationQuotaStore {
	return &MemoryGlobalLocalizationQuotaStore{Items: map[string]*GlobalLocalizationQuota{}, Order: []string{}}
}

// CachedGlobalLocalizationQuotaStore serves reads from a short-lived cache in front of another store.
type CachedGlobalLocalizationQuotaStore struct {
	Inner  GlobalLocalizationQuotaStore
	Cache  *cache.TTLCache[*GlobalLocalizationQuota]
	Hits   int
	Misses int
}

var _ GlobalLocalizationQuotaStore = (*CachedGlobalLocalizationQuotaStore)(nil)

func (c *CachedGlobalLocalizationQuotaStore) Find(code string) (*GlobalLocalizationQuota, bool) {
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

func (c *CachedGlobalLocalizationQuotaStore) Save(item *GlobalLocalizationQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalLocalizationQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalLocalizationQuotaStore) List() []*GlobalLocalizationQuota {
	return c.Inner.List()
}

func NewCachedGlobalLocalizationQuotaStore(inner GlobalLocalizationQuotaStore, ttl int, clockValue clock.Clock) GlobalLocalizationQuotaStore {
	return &CachedGlobalLocalizationQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalLocalizationQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalLocalizationQuotaQuery selects global localization quotas. Empty fields match all.
type GlobalLocalizationQuotaQuery struct {
	Category      string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (g *GlobalLocalizationQuotaQuery) Matches(item *GlobalLocalizationQuota) bool {
	if g.Category != "" && text.Normalize(item.Category) != text.Normalize(g.Category) {
		return false
	}
	if item.FloorValue < g.MinFloorValue {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalLocalizationQuotaQuery) Apply(items []*GlobalLocalizationQuota) []*GlobalLocalizationQuota {
	matched := collections.Filter(items, func(candidate *GlobalLocalizationQuota) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalLocalizationQuotas(store GlobalLocalizationQuotaStore, query *GlobalLocalizationQuotaQuery) []*GlobalLocalizationQuota {
	return query.Apply(store.List())
}

// GlobalLocalizationQuotaView how screens and exports show a global localization quota.
type GlobalLocalizationQuotaView struct {
	Code         string
	Title        string
	CategoryText string
	Region       string
	AisleText    string
	FloorValue   string
	Active       string
	StatusLabel  string
}

func ToGlobalLocalizationQuotaView(item *GlobalLocalizationQuota) *GlobalLocalizationQuotaView {
	return &GlobalLocalizationQuotaView{
		Code:         text.Truncate(item.Code, 40),
		Title:        text.Truncate(item.Title, 80),
		CategoryText: text.Truncate(item.Category, 64),
		Region:       text.Truncate(item.Region, 80),
		AisleText:    item.Aisle,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalLocalizationQuotaViews(items []*GlobalLocalizationQuota) []*GlobalLocalizationQuotaView {
	views := []*GlobalLocalizationQuotaView{}
	for _, item := range items {
		views = append(views, ToGlobalLocalizationQuotaView(item))
	}
	return views
}

func SumGlobalLocalizationQuotaView(view *GlobalLocalizationQuotaView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedFloorValue, nil
}

// GlobalLocalizationQuotaReport totals of global localization quotas by category.
type GlobalLocalizationQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalLocalizationQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalLocalizationQuotaReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalLocalizationQuotaReport(title string, items []*GlobalLocalizationQuota, clockValue clock.Clock) *GlobalLocalizationQuotaReport {
	groups := collections.GroupBy(items, func(entry *GlobalLocalizationQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalLocalizationQuota) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalLocalizationQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeGlobalLocalizationQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// GlobalLocalizationQuotaBudgetFit counts how many amounts fit in a budget of 8565.0, in order.
func GlobalLocalizationQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8565.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
