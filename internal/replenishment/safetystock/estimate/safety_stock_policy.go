package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockPolicyStore keeps safety stock policies by code.
type SafetyStockPolicyStore interface {
	Find(code string) (*SafetyStockPolicy, bool)
	Save(item *SafetyStockPolicy)
	Remove(code string) bool
	List() []*SafetyStockPolicy
}

// MemorySafetyStockPolicyStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockPolicyStore struct {
	Items map[string]*SafetyStockPolicy
	Order []string
}

var _ SafetyStockPolicyStore = (*MemorySafetyStockPolicyStore)(nil)

func (m *MemorySafetyStockPolicyStore) Find(code string) (*SafetyStockPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockPolicyStore) Save(item *SafetyStockPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockPolicyStore) Remove(code string) bool {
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

func (m *MemorySafetyStockPolicyStore) List() []*SafetyStockPolicy {
	out := []*SafetyStockPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockPolicyStore() SafetyStockPolicyStore {
	return &MemorySafetyStockPolicyStore{Items: map[string]*SafetyStockPolicy{}, Order: []string{}}
}

// CachedSafetyStockPolicyStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockPolicyStore struct {
	Inner  SafetyStockPolicyStore
	Cache  *cache.TTLCache[*SafetyStockPolicy]
	Hits   int
	Misses int
}

var _ SafetyStockPolicyStore = (*CachedSafetyStockPolicyStore)(nil)

func (c *CachedSafetyStockPolicyStore) Find(code string) (*SafetyStockPolicy, bool) {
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

func (c *CachedSafetyStockPolicyStore) Save(item *SafetyStockPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockPolicyStore) List() []*SafetyStockPolicy {
	return c.Inner.List()
}

func NewCachedSafetyStockPolicyStore(inner SafetyStockPolicyStore, ttl int, clockValue clock.Clock) SafetyStockPolicyStore {
	return &CachedSafetyStockPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockPolicyQuery selects safety stock policies. Empty fields match all.
type SafetyStockPolicyQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *SafetyStockPolicyQuery) Matches(item *SafetyStockPolicy) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockPolicyQuery) Apply(items []*SafetyStockPolicy) []*SafetyStockPolicy {
	matched := collections.Filter(items, func(candidate *SafetyStockPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockPolicies(store SafetyStockPolicyStore, query *SafetyStockPolicyQuery) []*SafetyStockPolicy {
	return query.Apply(store.List())
}

// SafetyStockPolicyView how screens and exports show a safety stock policy.
type SafetyStockPolicyView struct {
	Code            string
	Label           string
	Timezone        string
	DiscountText    string
	Summary         string
	RetriesText     string
	Aisle           string
	DurationMinutes string
	StatusLabel     string
}

func ToSafetyStockPolicyView(item *SafetyStockPolicy) *SafetyStockPolicyView {
	return &SafetyStockPolicyView{
		Code:            item.Code,
		Label:           item.Label,
		Timezone:        text.Truncate(item.Timezone, 64),
		DiscountText:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Summary:         text.Truncate(item.Summary, 80),
		RetriesText:     strconv.Itoa(item.Retries),
		Aisle:           item.Aisle,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockPolicyViews(items []*SafetyStockPolicy) []*SafetyStockPolicyView {
	views := []*SafetyStockPolicyView{}
	for _, item := range items {
		views = append(views, ToSafetyStockPolicyView(item))
	}
	return views
}

func SumSafetyStockPolicyView(view *SafetyStockPolicyView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedDiscount + float64(parsedRetries) + float64(parsedDurationMinutes), nil
}

// SafetyStockPolicyReport totals of safety stock policies by label.
type SafetyStockPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockPolicyReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockPolicyReport(title string, items []*SafetyStockPolicy, clockValue clock.Clock) *SafetyStockPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &SafetyStockPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockPolicyBudgetFit counts how many amounts fit in a budget of 89506.0, in order.
func SafetyStockPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89506.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeSafetyStockPolicy runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockPolicy() int {
	policy := retry.DefaultPolicy("safety-stock-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
