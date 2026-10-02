package adjustment

import (
	"fmt"
	"maps"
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

// ListingBundleStatus where a listing bundle is in its life cycle.
type ListingBundleStatus string

const (
	ListingBundleStatusOpen     ListingBundleStatus = "open"
	ListingBundleStatusInReview ListingBundleStatus = "in_review"
	ListingBundleStatusResolved ListingBundleStatus = "resolved"
	ListingBundleStatusReopened ListingBundleStatus = "reopened"
	ListingBundleStatusArchived ListingBundleStatus = "archived"
)

// ListingBundle is one listing bundle, with what the planners need to act on it.
type ListingBundle struct {
	Code        string
	Label       string
	GraceDays   int
	Title       string
	ExternalRef string
	Status      ListingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingBundle) IsTerminal() bool {
	switch l.Status {
	case ListingBundleStatusArchived:
		return true
	}
	return false
}

func (l *ListingBundle) CanMoveTo(next ListingBundleStatus) bool {
	switch l.Status {
	case ListingBundleStatusOpen:
		switch next {
		case ListingBundleStatusResolved:
			return true
		}
		return false
	case ListingBundleStatusInReview:
		return next == ListingBundleStatusArchived
	case ListingBundleStatusResolved:
		switch next {
		case ListingBundleStatusReopened, ListingBundleStatusArchived:
			return true
		}
		return false
	case ListingBundleStatusReopened:
		return next == ListingBundleStatusArchived
	}
	return false
}

func (l *ListingBundle) MoveTo(next ListingBundleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing bundle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingBundle) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *ListingBundle) MeasuredValue() float64 {
	return float64(l.GraceDays)
}

func (l *ListingBundle) Copy() *ListingBundle {
	return &ListingBundle{
		Code:        l.Code,
		Label:       l.Label,
		GraceDays:   l.GraceDays,
		Title:       l.Title,
		ExternalRef: l.ExternalRef,
		Status:      l.Status,
	}
}

func (l *ListingBundle) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingBundle starts a listing bundle in status open.
func NewListingBundle(code string, label string) *ListingBundle {
	return &ListingBundle{
		Code:        code,
		Label:       label,
		GraceDays:   0,
		Title:       "",
		ExternalRef: "",
		Status:      ListingBundleStatusOpen,
	}
}

// ListingBundleStore keeps listing bundles by code.
type ListingBundleStore interface {
	Find(code string) (*ListingBundle, bool)
	Save(item *ListingBundle)
	Remove(code string) bool
	List() []*ListingBundle
}

// MemoryListingBundleStore keeps records in memory, in the order they were first saved.
type MemoryListingBundleStore struct {
	Items map[string]*ListingBundle
	Order []string
}

var _ ListingBundleStore = (*MemoryListingBundleStore)(nil)

func (m *MemoryListingBundleStore) Find(code string) (*ListingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingBundleStore) Save(item *ListingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingBundleStore) Remove(code string) bool {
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

func (m *MemoryListingBundleStore) List() []*ListingBundle {
	out := []*ListingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingBundleStore() ListingBundleStore {
	return &MemoryListingBundleStore{Items: map[string]*ListingBundle{}, Order: []string{}}
}

// CachedListingBundleStore serves reads from a short-lived cache in front of another store.
type CachedListingBundleStore struct {
	Inner  ListingBundleStore
	Cache  *cache.TTLCache[*ListingBundle]
	Hits   int
	Misses int
}

var _ ListingBundleStore = (*CachedListingBundleStore)(nil)

func (c *CachedListingBundleStore) Find(code string) (*ListingBundle, bool) {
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

func (c *CachedListingBundleStore) Save(item *ListingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingBundleStore) List() []*ListingBundle {
	return c.Inner.List()
}

func NewCachedListingBundleStore(inner ListingBundleStore, ttl int, clockValue clock.Clock) ListingBundleStore {
	return &CachedListingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingBundleQuery selects listing bundles. Empty fields match all.
type ListingBundleQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (l *ListingBundleQuery) Matches(item *ListingBundle) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.GraceDays < l.MinGraceDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingBundleQuery) Apply(items []*ListingBundle) []*ListingBundle {
	matched := collections.Filter(items, func(candidate *ListingBundle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingBundles(store ListingBundleStore, query *ListingBundleQuery) []*ListingBundle {
	return query.Apply(store.List())
}

// ListingBundleReport totals of listing bundles by label.
type ListingBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingBundleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildListingBundleReport(title string, items []*ListingBundle, clockValue clock.Clock) *ListingBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ListingBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeListingBundleCode puts a listing bundle code in its canonical LB- form.
func NormalizeListingBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LB-") {
		return clean
	}
	return fmt.Sprintf("LB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
