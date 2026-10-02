// Package storeallocation holds the adaptive ship from store allocation records of omnichannel's ship from
// store work, and the rules, stores, and calculations around them.
package storeallocation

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

// AdaptiveShipFromStoreAllocationStatus where a adaptive ship from store allocation is in its life cycle.
type AdaptiveShipFromStoreAllocationStatus string

const (
	AdaptiveShipFromStoreAllocationStatusPlanned    AdaptiveShipFromStoreAllocationStatus = "planned"
	AdaptiveShipFromStoreAllocationStatusScheduled  AdaptiveShipFromStoreAllocationStatus = "scheduled"
	AdaptiveShipFromStoreAllocationStatusInProgress AdaptiveShipFromStoreAllocationStatus = "in_progress"
	AdaptiveShipFromStoreAllocationStatusCompleted  AdaptiveShipFromStoreAllocationStatus = "completed"
	AdaptiveShipFromStoreAllocationStatusCancelled  AdaptiveShipFromStoreAllocationStatus = "cancelled"
)

// AdaptiveShipFromStoreAllocation is the record of a adaptive ship from store allocation and its current
// status.
type AdaptiveShipFromStoreAllocation struct {
	Code       string
	Name       string
	Cost       float64
	Attributes map[string]string
	ListPrice  float64
	Phone      string
	UnitPrice  float64
	Brand      string
	Visible    bool
	OwnerID    string
	Status     AdaptiveShipFromStoreAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveShipFromStoreAllocation) IsTerminal() bool {
	switch a.Status {
	case AdaptiveShipFromStoreAllocationStatusCancelled:
		return true
	}
	return false
}

func (a *AdaptiveShipFromStoreAllocation) CanMoveTo(next AdaptiveShipFromStoreAllocationStatus) bool {
	switch a.Status {
	case AdaptiveShipFromStoreAllocationStatusPlanned:
		return next == AdaptiveShipFromStoreAllocationStatusCompleted
	case AdaptiveShipFromStoreAllocationStatusScheduled:
		return next == AdaptiveShipFromStoreAllocationStatusCancelled
	case AdaptiveShipFromStoreAllocationStatusInProgress:
		switch next {
		case AdaptiveShipFromStoreAllocationStatusCancelled:
			return true
		}
		return false
	case AdaptiveShipFromStoreAllocationStatusCompleted:
		return next == AdaptiveShipFromStoreAllocationStatusCancelled
	}
	return false
}

func (a *AdaptiveShipFromStoreAllocation) MoveTo(next AdaptiveShipFromStoreAllocationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive ship from store allocation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveShipFromStoreAllocation) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AdaptiveShipFromStoreAllocation) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AdaptiveShipFromStoreAllocation) AdjustedExposure() float64 {
	return math.Round((a.ListPrice-a.Cost)*100) / 100
}

func (a *AdaptiveShipFromStoreAllocation) Copy() *AdaptiveShipFromStoreAllocation {
	return &AdaptiveShipFromStoreAllocation{
		Code:       a.Code,
		Name:       a.Name,
		Cost:       a.Cost,
		Attributes: a.Attributes,
		ListPrice:  a.ListPrice,
		Phone:      a.Phone,
		UnitPrice:  a.UnitPrice,
		Brand:      a.Brand,
		Visible:    a.Visible,
		OwnerID:    a.OwnerID,
		Status:     a.Status,
	}
}

func (a *AdaptiveShipFromStoreAllocation) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveShipFromStoreAllocation starts a adaptive ship from store allocation in status planned.
func NewAdaptiveShipFromStoreAllocation(code string, name string) *AdaptiveShipFromStoreAllocation {
	return &AdaptiveShipFromStoreAllocation{
		Code:       code,
		Name:       name,
		Cost:       0.0,
		Attributes: map[string]string{},
		ListPrice:  0.0,
		Phone:      "",
		UnitPrice:  0.0,
		Brand:      "",
		Visible:    false,
		OwnerID:    "",
		Status:     AdaptiveShipFromStoreAllocationStatusPlanned,
	}
}

// AdaptiveShipFromStoreAllocationStore keeps adaptive ship from store allocations by code.
type AdaptiveShipFromStoreAllocationStore interface {
	Find(code string) (*AdaptiveShipFromStoreAllocation, bool)
	Save(item *AdaptiveShipFromStoreAllocation)
	Remove(code string) bool
	List() []*AdaptiveShipFromStoreAllocation
}

// MemoryAdaptiveShipFromStoreAllocationStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveShipFromStoreAllocationStore struct {
	Items map[string]*AdaptiveShipFromStoreAllocation
	Order []string
}

var _ AdaptiveShipFromStoreAllocationStore = (*MemoryAdaptiveShipFromStoreAllocationStore)(nil)

func (m *MemoryAdaptiveShipFromStoreAllocationStore) Find(code string) (*AdaptiveShipFromStoreAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveShipFromStoreAllocationStore) Save(item *AdaptiveShipFromStoreAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveShipFromStoreAllocationStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveShipFromStoreAllocationStore) List() []*AdaptiveShipFromStoreAllocation {
	out := []*AdaptiveShipFromStoreAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveShipFromStoreAllocationStore() AdaptiveShipFromStoreAllocationStore {
	return &MemoryAdaptiveShipFromStoreAllocationStore{
		Items: map[string]*AdaptiveShipFromStoreAllocation{},
		Order: []string{},
	}
}

// CachedAdaptiveShipFromStoreAllocationStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveShipFromStoreAllocationStore struct {
	Inner  AdaptiveShipFromStoreAllocationStore
	Cache  *cache.TTLCache[*AdaptiveShipFromStoreAllocation]
	Hits   int
	Misses int
}

var _ AdaptiveShipFromStoreAllocationStore = (*CachedAdaptiveShipFromStoreAllocationStore)(nil)

func (c *CachedAdaptiveShipFromStoreAllocationStore) Find(code string) (*AdaptiveShipFromStoreAllocation, bool) {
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

func (c *CachedAdaptiveShipFromStoreAllocationStore) Save(item *AdaptiveShipFromStoreAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveShipFromStoreAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveShipFromStoreAllocationStore) List() []*AdaptiveShipFromStoreAllocation {
	return c.Inner.List()
}

func NewCachedAdaptiveShipFromStoreAllocationStore(inner AdaptiveShipFromStoreAllocationStore, ttl int, clockValue clock.Clock) AdaptiveShipFromStoreAllocationStore {
	return &CachedAdaptiveShipFromStoreAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveShipFromStoreAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveShipFromStoreAllocationQuery selects adaptive ship from store allocations. Empty fields match all.
type AdaptiveShipFromStoreAllocationQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (a *AdaptiveShipFromStoreAllocationQuery) Matches(item *AdaptiveShipFromStoreAllocation) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.UnitPrice < a.MinUnitPrice {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveShipFromStoreAllocationQuery) Apply(items []*AdaptiveShipFromStoreAllocation) []*AdaptiveShipFromStoreAllocation {
	matched := collections.Filter(items, func(candidate *AdaptiveShipFromStoreAllocation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveShipFromStoreAllocations(store AdaptiveShipFromStoreAllocationStore, query *AdaptiveShipFromStoreAllocationQuery) []*AdaptiveShipFromStoreAllocation {
	return query.Apply(store.List())
}

// AdaptiveShipFromStoreAllocationView how screens and exports show a adaptive ship from store allocation.
type AdaptiveShipFromStoreAllocationView struct {
	Code        string
	Name        string
	Cost        string
	ListPrice   string
	Phone       string
	UnitPrice   string
	BrandText   string
	Visible     string
	OwnerID     string
	StatusLabel string
}

func ToAdaptiveShipFromStoreAllocationView(item *AdaptiveShipFromStoreAllocation) *AdaptiveShipFromStoreAllocationView {
	return &AdaptiveShipFromStoreAllocationView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Phone:       item.Phone,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BrandText:   item.Brand,
		Visible:     fmt.Sprintf("%v", item.Visible),
		OwnerID:     item.OwnerID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveShipFromStoreAllocationViews(items []*AdaptiveShipFromStoreAllocation) []*AdaptiveShipFromStoreAllocationView {
	views := []*AdaptiveShipFromStoreAllocationView{}
	for _, item := range items {
		views = append(views, ToAdaptiveShipFromStoreAllocationView(item))
	}
	return views
}

func SumAdaptiveShipFromStoreAllocationView(view *AdaptiveShipFromStoreAllocationView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedCost + parsedListPrice + parsedUnitPrice, nil
}

// AdaptiveShipFromStoreAllocationReport totals of adaptive ship from store allocations by name.
type AdaptiveShipFromStoreAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveShipFromStoreAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveShipFromStoreAllocationReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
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

func BuildAdaptiveShipFromStoreAllocationReport(title string, items []*AdaptiveShipFromStoreAllocation, clockValue clock.Clock) *AdaptiveShipFromStoreAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &AdaptiveShipFromStoreAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAdaptiveShipFromStoreAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// AdaptiveShipFromStoreAllocationBudgetFit counts how many amounts fit in a budget of 46371.0, in order.
func AdaptiveShipFromStoreAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46371.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
