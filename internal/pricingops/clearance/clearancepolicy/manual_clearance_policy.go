package clearancepolicy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualClearancePolicyStore keeps manual clearance policies by code.
type ManualClearancePolicyStore interface {
	Find(code string) (*ManualClearancePolicy, bool)
	Save(item *ManualClearancePolicy)
	Remove(code string) bool
	List() []*ManualClearancePolicy
}

// MemoryManualClearancePolicyStore keeps records in memory, in the order they were first saved.
type MemoryManualClearancePolicyStore struct {
	Items map[string]*ManualClearancePolicy
	Order []string
}

var _ ManualClearancePolicyStore = (*MemoryManualClearancePolicyStore)(nil)

func (m *MemoryManualClearancePolicyStore) Find(code string) (*ManualClearancePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualClearancePolicyStore) Save(item *ManualClearancePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualClearancePolicyStore) Remove(code string) bool {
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

func (m *MemoryManualClearancePolicyStore) List() []*ManualClearancePolicy {
	out := []*ManualClearancePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualClearancePolicyStore() ManualClearancePolicyStore {
	return &MemoryManualClearancePolicyStore{Items: map[string]*ManualClearancePolicy{}, Order: []string{}}
}

// CachedManualClearancePolicyStore serves reads from a short-lived cache in front of another store.
type CachedManualClearancePolicyStore struct {
	Inner  ManualClearancePolicyStore
	Cache  *cache.TTLCache[*ManualClearancePolicy]
	Hits   int
	Misses int
}

var _ ManualClearancePolicyStore = (*CachedManualClearancePolicyStore)(nil)

func (c *CachedManualClearancePolicyStore) Find(code string) (*ManualClearancePolicy, bool) {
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

func (c *CachedManualClearancePolicyStore) Save(item *ManualClearancePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualClearancePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualClearancePolicyStore) List() []*ManualClearancePolicy {
	return c.Inner.List()
}

func NewCachedManualClearancePolicyStore(inner ManualClearancePolicyStore, ttl int, clockValue clock.Clock) ManualClearancePolicyStore {
	return &CachedManualClearancePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualClearancePolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualClearancePolicyQuery selects manual clearance policies. Empty fields match all.
type ManualClearancePolicyQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (m *ManualClearancePolicyQuery) Matches(item *ManualClearancePolicy) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.Margin < m.MinMargin {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualClearancePolicyQuery) Apply(items []*ManualClearancePolicy) []*ManualClearancePolicy {
	matched := collections.Filter(items, func(candidate *ManualClearancePolicy) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualClearancePolicies(store ManualClearancePolicyStore, query *ManualClearancePolicyQuery) []*ManualClearancePolicy {
	return query.Apply(store.List())
}

// ManualClearancePolicyView how screens and exports show a manual clearance policy.
type ManualClearancePolicyView struct {
	CodeText    string
	TitleText   string
	LimitText   string
	Margin      string
	Quantity    string
	Capacity    string
	StatusLabel string
}

func ToManualClearancePolicyView(item *ManualClearancePolicy) *ManualClearancePolicyView {
	return &ManualClearancePolicyView{
		CodeText:    item.Code,
		TitleText:   item.Title,
		LimitText:   strconv.Itoa(item.Limit),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualClearancePolicyViews(items []*ManualClearancePolicy) []*ManualClearancePolicyView {
	views := []*ManualClearancePolicyView{}
	for _, item := range items {
		views = append(views, ToManualClearancePolicyView(item))
	}
	return views
}

func SumManualClearancePolicyView(view *ManualClearancePolicyView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedLimit) + parsedMargin + float64(parsedQuantity), nil
}

// ManualClearancePolicyBudgetFit counts how many amounts fit in a budget of 77209.0, in order.
func ManualClearancePolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77209.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeManualClearancePolicyCode puts a manual clearance policy code in its canonical MCP- form.
func NormalizeManualClearancePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MCP-") {
		return clean
	}
	return fmt.Sprintf("MCP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ManualClearancePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyManualClearancePolicy names the band a manual clearance policy score falls in.
func ClassifyManualClearancePolicy(score float64) string {
	if score < 11.0 {
		return "watch"
	}
	if score < 13.9 {
		return "medium"
	}
	return "high"
}
