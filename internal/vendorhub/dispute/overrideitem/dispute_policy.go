package overrideitem

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputePolicyRule is a rule a dispute policy must pass. Check returns its problems, or none.
type DisputePolicyRule interface {
	Check(item *DisputePolicy) []string
}

type DisputePolicyAllowedNameRule struct {
	Allowed []string
}

var _ DisputePolicyRule = (*DisputePolicyAllowedNameRule)(nil)

func (d *DisputePolicyAllowedNameRule) Check(item *DisputePolicy) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type DisputePolicyRequiredNameRule struct {
	Message string
}

var _ DisputePolicyRule = (*DisputePolicyRequiredNameRule)(nil)

func (d *DisputePolicyRequiredNameRule) Check(item *DisputePolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputePolicyAttemptsRangeRule struct {
	Min int
	Max int
}

var _ DisputePolicyRule = (*DisputePolicyAttemptsRangeRule)(nil)

func (d *DisputePolicyAttemptsRangeRule) Check(item *DisputePolicy) []string {
	value := item.Attempts
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DisputePolicyValidator runs every rule of a dispute policy.
type DisputePolicyValidator struct {
	Rules []DisputePolicyRule
}

func (d *DisputePolicyValidator) Validate(item *DisputePolicy) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DisputePolicyValidator) RequireValid(item *DisputePolicy) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputePolicyValidator) ValidateAll(items []*DisputePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputePolicyValidator() *DisputePolicyValidator {
	return &DisputePolicyValidator{
		Rules: []DisputePolicyRule{
			&DisputePolicyAllowedNameRule{Allowed: []string{"strict"}},
			&DisputePolicyRequiredNameRule{Message: "dispute policy needs this field"},
			&DisputePolicyAttemptsRangeRule{Min: 16, Max: 120},
		},
	}
}

// DisputePolicyStore keeps dispute policies by code.
type DisputePolicyStore interface {
	Find(code string) (*DisputePolicy, bool)
	Save(item *DisputePolicy)
	Remove(code string) bool
	List() []*DisputePolicy
}

// MemoryDisputePolicyStore keeps records in memory, in the order they were first saved.
type MemoryDisputePolicyStore struct {
	Items map[string]*DisputePolicy
	Order []string
}

var _ DisputePolicyStore = (*MemoryDisputePolicyStore)(nil)

func (m *MemoryDisputePolicyStore) Find(code string) (*DisputePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputePolicyStore) Save(item *DisputePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputePolicyStore) Remove(code string) bool {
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

func (m *MemoryDisputePolicyStore) List() []*DisputePolicy {
	out := []*DisputePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputePolicyStore() DisputePolicyStore {
	return &MemoryDisputePolicyStore{Items: map[string]*DisputePolicy{}, Order: []string{}}
}

// CachedDisputePolicyStore serves reads from a short-lived cache in front of another store.
type CachedDisputePolicyStore struct {
	Inner  DisputePolicyStore
	Cache  *cache.TTLCache[*DisputePolicy]
	Hits   int
	Misses int
}

var _ DisputePolicyStore = (*CachedDisputePolicyStore)(nil)

func (c *CachedDisputePolicyStore) Find(code string) (*DisputePolicy, bool) {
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

func (c *CachedDisputePolicyStore) Save(item *DisputePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputePolicyStore) List() []*DisputePolicy {
	return c.Inner.List()
}

func NewCachedDisputePolicyStore(inner DisputePolicyStore, ttl int, clockValue clock.Clock) DisputePolicyStore {
	return &CachedDisputePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputePolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputePolicyQuery selects dispute policies. Empty fields match all.
type DisputePolicyQuery struct {
	Region      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (d *DisputePolicyQuery) Matches(item *DisputePolicy) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.Attempts < d.MinAttempts {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputePolicyQuery) Apply(items []*DisputePolicy) []*DisputePolicy {
	matched := collections.Filter(items, func(candidate *DisputePolicy) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputePolicies(store DisputePolicyStore, query *DisputePolicyQuery) []*DisputePolicy {
	return query.Apply(store.List())
}

// DisputePolicyBudgetFit counts how many amounts fit in a budget of 1189.0, in order.
func DisputePolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1189.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputePolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyDisputePolicy names the band a dispute policy score falls in.
func ClassifyDisputePolicy(score float64) string {
	if score < 6.8 {
		return "low"
	}
	if score < 81.5 {
		return "elevated"
	}
	if score < 86.0 {
		return "watch"
	}
	return "medium"
}

func DisputePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
