package request

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunPolicyStore keeps forecast run policies by code.
type ForecastRunPolicyStore interface {
	Find(code string) (*ForecastRunPolicy, bool)
	Save(item *ForecastRunPolicy)
	Remove(code string) bool
	List() []*ForecastRunPolicy
}

// MemoryForecastRunPolicyStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunPolicyStore struct {
	Items map[string]*ForecastRunPolicy
	Order []string
}

var _ ForecastRunPolicyStore = (*MemoryForecastRunPolicyStore)(nil)

func (m *MemoryForecastRunPolicyStore) Find(code string) (*ForecastRunPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunPolicyStore) Save(item *ForecastRunPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunPolicyStore) Remove(code string) bool {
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

func (m *MemoryForecastRunPolicyStore) List() []*ForecastRunPolicy {
	out := []*ForecastRunPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunPolicyStore() ForecastRunPolicyStore {
	return &MemoryForecastRunPolicyStore{Items: map[string]*ForecastRunPolicy{}, Order: []string{}}
}

// CachedForecastRunPolicyStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunPolicyStore struct {
	Inner  ForecastRunPolicyStore
	Cache  *cache.TTLCache[*ForecastRunPolicy]
	Hits   int
	Misses int
}

var _ ForecastRunPolicyStore = (*CachedForecastRunPolicyStore)(nil)

func (c *CachedForecastRunPolicyStore) Find(code string) (*ForecastRunPolicy, bool) {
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

func (c *CachedForecastRunPolicyStore) Save(item *ForecastRunPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunPolicyStore) List() []*ForecastRunPolicy {
	return c.Inner.List()
}

func NewCachedForecastRunPolicyStore(inner ForecastRunPolicyStore, ttl int, clockValue clock.Clock) ForecastRunPolicyStore {
	return &CachedForecastRunPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunPolicyQuery selects forecast run policies. Empty fields match all.
type ForecastRunPolicyQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (f *ForecastRunPolicyQuery) Matches(item *ForecastRunPolicy) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.UpdatedAt < f.MinUpdatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunPolicyQuery) Apply(items []*ForecastRunPolicy) []*ForecastRunPolicy {
	matched := collections.Filter(items, func(candidate *ForecastRunPolicy) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunPolicies(store ForecastRunPolicyStore, query *ForecastRunPolicyQuery) []*ForecastRunPolicy {
	return query.Apply(store.List())
}

// ForecastRunPolicyView how screens and exports show a forecast run policy.
type ForecastRunPolicyView struct {
	Code         string
	Name         string
	StoreID      string
	CapacityText string
	Aisle        string
	UpdatedAt    string
	DiscountRate string
	Category     string
	Archived     string
	PhoneText    string
	Discount     string
	StatusLabel  string
}

func ToForecastRunPolicyView(item *ForecastRunPolicy) *ForecastRunPolicyView {
	return &ForecastRunPolicyView{
		Code:         item.Code,
		Name:         item.Name,
		StoreID:      text.Truncate(item.StoreID, 120),
		CapacityText: strconv.Itoa(item.Capacity),
		Aisle:        item.Aisle,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Category:     item.Category,
		Archived:     fmt.Sprintf("%v", item.Archived),
		PhoneText:    item.Phone,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunPolicyViews(items []*ForecastRunPolicy) []*ForecastRunPolicyView {
	views := []*ForecastRunPolicyView{}
	for _, item := range items {
		views = append(views, ToForecastRunPolicyView(item))
	}
	return views
}

func SumForecastRunPolicyView(view *ForecastRunPolicyView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedUpdatedAt) + parsedDiscountRate, nil
}

func ForecastRunPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func ForecastRunPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
