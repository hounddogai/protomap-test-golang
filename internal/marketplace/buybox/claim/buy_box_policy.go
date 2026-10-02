package claim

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

// BuyBoxPolicyStore keeps buy box policies by code.
type BuyBoxPolicyStore interface {
	Find(code string) (*BuyBoxPolicy, bool)
	Save(item *BuyBoxPolicy)
	Remove(code string) bool
	List() []*BuyBoxPolicy
}

// MemoryBuyBoxPolicyStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxPolicyStore struct {
	Items map[string]*BuyBoxPolicy
	Order []string
}

var _ BuyBoxPolicyStore = (*MemoryBuyBoxPolicyStore)(nil)

func (m *MemoryBuyBoxPolicyStore) Find(code string) (*BuyBoxPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxPolicyStore) Save(item *BuyBoxPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxPolicyStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxPolicyStore) List() []*BuyBoxPolicy {
	out := []*BuyBoxPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxPolicyStore() BuyBoxPolicyStore {
	return &MemoryBuyBoxPolicyStore{Items: map[string]*BuyBoxPolicy{}, Order: []string{}}
}

// CachedBuyBoxPolicyStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxPolicyStore struct {
	Inner  BuyBoxPolicyStore
	Cache  *cache.TTLCache[*BuyBoxPolicy]
	Hits   int
	Misses int
}

var _ BuyBoxPolicyStore = (*CachedBuyBoxPolicyStore)(nil)

func (c *CachedBuyBoxPolicyStore) Find(code string) (*BuyBoxPolicy, bool) {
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

func (c *CachedBuyBoxPolicyStore) Save(item *BuyBoxPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxPolicyStore) List() []*BuyBoxPolicy {
	return c.Inner.List()
}

func NewCachedBuyBoxPolicyStore(inner BuyBoxPolicyStore, ttl int, clockValue clock.Clock) BuyBoxPolicyStore {
	return &CachedBuyBoxPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxPolicyQuery selects buy box policies. Empty fields match all.
type BuyBoxPolicyQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (b *BuyBoxPolicyQuery) Matches(item *BuyBoxPolicy) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Amount < b.MinAmount {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxPolicyQuery) Apply(items []*BuyBoxPolicy) []*BuyBoxPolicy {
	matched := collections.Filter(items, func(candidate *BuyBoxPolicy) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxPolicies(store BuyBoxPolicyStore, query *BuyBoxPolicyQuery) []*BuyBoxPolicy {
	return query.Apply(store.List())
}

// BuyBoxPolicyView how screens and exports show a buy box policy.
type BuyBoxPolicyView struct {
	Code        string
	LabelText   string
	Name        string
	Approved    string
	Archived    string
	Amount      string
	StatusLabel string
}

func ToBuyBoxPolicyView(item *BuyBoxPolicy) *BuyBoxPolicyView {
	return &BuyBoxPolicyView{
		Code:        item.Code,
		LabelText:   item.Label,
		Name:        text.Truncate(item.Name, 120),
		Approved:    fmt.Sprintf("%v", item.Approved),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxPolicyViews(items []*BuyBoxPolicy) []*BuyBoxPolicyView {
	views := []*BuyBoxPolicyView{}
	for _, item := range items {
		views = append(views, ToBuyBoxPolicyView(item))
	}
	return views
}

func SumBuyBoxPolicyView(view *BuyBoxPolicyView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// BuyBoxPolicyReport totals of buy box policies by label.
type BuyBoxPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxPolicyReport) Render() string {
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

func BuildBuyBoxPolicyReport(title string, items []*BuyBoxPolicy, clockValue clock.Clock) *BuyBoxPolicyReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxPolicy) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxPolicyBudgetFit counts how many amounts fit in a budget of 67543.0, in order.
func BuyBoxPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67543.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BuyBoxPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BuyBoxPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
