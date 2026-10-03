package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotTierStatus where a pickup slot tier is in its life cycle.
type PickupSlotTierStatus string

const (
	PickupSlotTierStatusPlanned    PickupSlotTierStatus = "planned"
	PickupSlotTierStatusScheduled  PickupSlotTierStatus = "scheduled"
	PickupSlotTierStatusInProgress PickupSlotTierStatus = "in_progress"
	PickupSlotTierStatusCompleted  PickupSlotTierStatus = "completed"
	PickupSlotTierStatusCancelled  PickupSlotTierStatus = "cancelled"
)

// PickupSlotTier is a pickup slot tier as the pickup slot team keeps it.
type PickupSlotTier struct {
	Code      string
	Label     string
	Country   string
	PromoCode string
	UpdatedAt int
	Ceiling   float64
	TaxCode   string
	EndsAt    int
	Title     string
	Visible   bool
	Status    PickupSlotTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotTier) IsTerminal() bool {
	switch p.Status {
	case PickupSlotTierStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotTier) CanMoveTo(next PickupSlotTierStatus) bool {
	switch p.Status {
	case PickupSlotTierStatusPlanned:
		switch next {
		case PickupSlotTierStatusInProgress, PickupSlotTierStatusCancelled:
			return true
		}
		return false
	case PickupSlotTierStatusScheduled:
		return next == PickupSlotTierStatusInProgress
	case PickupSlotTierStatusInProgress:
		return next == PickupSlotTierStatusCompleted || next == PickupSlotTierStatusCancelled
	case PickupSlotTierStatusCompleted:
		return next == PickupSlotTierStatusCancelled
	}
	return false
}

func (p *PickupSlotTier) MoveTo(next PickupSlotTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotTier) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PickupSlotTier) NetLoad() float64 {
	return math.Round((p.Ceiling-float64(p.EndsAt))*100) / 100
}

func (p *PickupSlotTier) Copy() *PickupSlotTier {
	return &PickupSlotTier{
		Code:      p.Code,
		Label:     p.Label,
		Country:   p.Country,
		PromoCode: p.PromoCode,
		UpdatedAt: p.UpdatedAt,
		Ceiling:   p.Ceiling,
		TaxCode:   p.TaxCode,
		EndsAt:    p.EndsAt,
		Title:     p.Title,
		Visible:   p.Visible,
		Status:    p.Status,
	}
}

func (p *PickupSlotTier) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPickupSlotTier starts a pickup slot tier in status planned.
func NewPickupSlotTier(code string, label string) *PickupSlotTier {
	return &PickupSlotTier{
		Code:      code,
		Label:     label,
		Country:   "",
		PromoCode: "",
		UpdatedAt: 0,
		Ceiling:   0.0,
		TaxCode:   "",
		EndsAt:    0,
		Title:     "",
		Visible:   false,
		Status:    PickupSlotTierStatusPlanned,
	}
}

// PickupSlotTierStore keeps pickup slot tiers by code.
type PickupSlotTierStore interface {
	Find(code string) (*PickupSlotTier, bool)
	Save(item *PickupSlotTier)
	Remove(code string) bool
	List() []*PickupSlotTier
}

// MemoryPickupSlotTierStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotTierStore struct {
	Items map[string]*PickupSlotTier
	Order []string
}

var _ PickupSlotTierStore = (*MemoryPickupSlotTierStore)(nil)

func (m *MemoryPickupSlotTierStore) Find(code string) (*PickupSlotTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotTierStore) Save(item *PickupSlotTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotTierStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotTierStore) List() []*PickupSlotTier {
	out := []*PickupSlotTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotTierStore() PickupSlotTierStore {
	return &MemoryPickupSlotTierStore{Items: map[string]*PickupSlotTier{}, Order: []string{}}
}

// CachedPickupSlotTierStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotTierStore struct {
	Inner  PickupSlotTierStore
	Cache  *cache.TTLCache[*PickupSlotTier]
	Hits   int
	Misses int
}

var _ PickupSlotTierStore = (*CachedPickupSlotTierStore)(nil)

func (c *CachedPickupSlotTierStore) Find(code string) (*PickupSlotTier, bool) {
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

func (c *CachedPickupSlotTierStore) Save(item *PickupSlotTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotTierStore) List() []*PickupSlotTier {
	return c.Inner.List()
}

func NewCachedPickupSlotTierStore(inner PickupSlotTierStore, ttl int, clockValue clock.Clock) PickupSlotTierStore {
	return &CachedPickupSlotTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotTierQuery selects pickup slot tiers. Empty fields match all.
type PickupSlotTierQuery struct {
	Country    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PickupSlotTierQuery) Matches(item *PickupSlotTier) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotTierQuery) Apply(items []*PickupSlotTier) []*PickupSlotTier {
	matched := collections.Filter(items, func(candidate *PickupSlotTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotTiers(store PickupSlotTierStore, query *PickupSlotTierQuery) []*PickupSlotTier {
	return query.Apply(store.List())
}

// PickupSlotTierView how screens and exports show a pickup slot tier.
type PickupSlotTierView struct {
	Code          string
	Label         string
	Country       string
	PromoCodeText string
	UpdatedAt     string
	Ceiling       string
	TaxCodeText   string
	EndsAt        string
	TitleText     string
	Visible       string
	StatusLabel   string
}

func ToPickupSlotTierView(item *PickupSlotTier) *PickupSlotTierView {
	return &PickupSlotTierView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 80),
		Country:       item.Country,
		PromoCodeText: item.PromoCode,
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		TaxCodeText:   item.TaxCode,
		EndsAt:        strconv.Itoa(item.EndsAt),
		TitleText:     text.Truncate(item.Title, 120),
		Visible:       fmt.Sprintf("%v", item.Visible),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotTierViews(items []*PickupSlotTier) []*PickupSlotTierView {
	views := []*PickupSlotTierView{}
	for _, item := range items {
		views = append(views, ToPickupSlotTierView(item))
	}
	return views
}

func SumPickupSlotTierView(view *PickupSlotTierView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedCeiling + float64(parsedEndsAt), nil
}

// PickupSlotTierReport totals of pickup slot tiers by country.
type PickupSlotTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotTierReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotTierReport(title string, items []*PickupSlotTier, clockValue clock.Clock) *PickupSlotTierReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotTier) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergePickupSlotTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePickupSlotTier runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotTier() int {
	policy := retry.DefaultPolicy("pickup-slot-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
