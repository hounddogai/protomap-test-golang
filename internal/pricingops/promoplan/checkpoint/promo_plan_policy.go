package checkpoint

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanPolicyRule is a rule a promo plan policy must pass. Check returns its problems, or none.
type PromoPlanPolicyRule interface {
	Check(item *PromoPlanPolicy) []string
}

type PromoPlanPolicyRequiredCountryRule struct {
	Message string
}

var _ PromoPlanPolicyRule = (*PromoPlanPolicyRequiredCountryRule)(nil)

func (p *PromoPlanPolicyRequiredCountryRule) Check(item *PromoPlanPolicy) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanPolicyStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanPolicyRule = (*PromoPlanPolicyStartsAtRangeRule)(nil)

func (p *PromoPlanPolicyStartsAtRangeRule) Check(item *PromoPlanPolicy) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanPolicyRequiredLabelRule struct {
	Message string
}

var _ PromoPlanPolicyRule = (*PromoPlanPolicyRequiredLabelRule)(nil)

func (p *PromoPlanPolicyRequiredLabelRule) Check(item *PromoPlanPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanPolicyValidator runs every rule of a promo plan policy.
type PromoPlanPolicyValidator struct {
	Rules []PromoPlanPolicyRule
}

func (p *PromoPlanPolicyValidator) Validate(item *PromoPlanPolicy) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanPolicyValidator) RequireValid(item *PromoPlanPolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanPolicyValidator) ValidateAll(items []*PromoPlanPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanPolicyValidator() *PromoPlanPolicyValidator {
	return &PromoPlanPolicyValidator{
		Rules: []PromoPlanPolicyRule{
			&PromoPlanPolicyRequiredCountryRule{Message: "promo plan policy needs an entry"},
			&PromoPlanPolicyStartsAtRangeRule{Min: 64, Max: 3600},
			&PromoPlanPolicyRequiredLabelRule{Message: "promo plan policy needs an entry"},
		},
	}
}

// PromoPlanPolicyStore keeps promo plan policies by code.
type PromoPlanPolicyStore interface {
	Find(code string) (*PromoPlanPolicy, bool)
	Save(item *PromoPlanPolicy)
	Remove(code string) bool
	List() []*PromoPlanPolicy
}

// MemoryPromoPlanPolicyStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanPolicyStore struct {
	Items map[string]*PromoPlanPolicy
	Order []string
}

var _ PromoPlanPolicyStore = (*MemoryPromoPlanPolicyStore)(nil)

func (m *MemoryPromoPlanPolicyStore) Find(code string) (*PromoPlanPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanPolicyStore) Save(item *PromoPlanPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanPolicyStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanPolicyStore) List() []*PromoPlanPolicy {
	out := []*PromoPlanPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanPolicyStore() PromoPlanPolicyStore {
	return &MemoryPromoPlanPolicyStore{Items: map[string]*PromoPlanPolicy{}, Order: []string{}}
}

// CachedPromoPlanPolicyStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanPolicyStore struct {
	Inner  PromoPlanPolicyStore
	Cache  *cache.TTLCache[*PromoPlanPolicy]
	Hits   int
	Misses int
}

var _ PromoPlanPolicyStore = (*CachedPromoPlanPolicyStore)(nil)

func (c *CachedPromoPlanPolicyStore) Find(code string) (*PromoPlanPolicy, bool) {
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

func (c *CachedPromoPlanPolicyStore) Save(item *PromoPlanPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanPolicyStore) List() []*PromoPlanPolicy {
	return c.Inner.List()
}

func NewCachedPromoPlanPolicyStore(inner PromoPlanPolicyStore, ttl int, clockValue clock.Clock) PromoPlanPolicyStore {
	return &CachedPromoPlanPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanPolicyQuery selects promo plan policies. Empty fields match all.
type PromoPlanPolicyQuery struct {
	Country  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (p *PromoPlanPolicyQuery) Matches(item *PromoPlanPolicy) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Limit < p.MinLimit {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanPolicyQuery) Apply(items []*PromoPlanPolicy) []*PromoPlanPolicy {
	matched := collections.Filter(items, func(candidate *PromoPlanPolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanPolicies(store PromoPlanPolicyStore, query *PromoPlanPolicyQuery) []*PromoPlanPolicy {
	return query.Apply(store.List())
}

// PromoPlanPolicyView how screens and exports show a promo plan policy.
type PromoPlanPolicyView struct {
	Code         string
	Label        string
	Visible      string
	Rate         string
	StartsAt     string
	CapacityText string
	Country      string
	LimitText    string
	LeadTimeDays string
	StatusLabel  string
}

func ToPromoPlanPolicyView(item *PromoPlanPolicy) *PromoPlanPolicyView {
	return &PromoPlanPolicyView{
		Code:         text.Truncate(item.Code, 40),
		Label:        text.Truncate(item.Label, 120),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StartsAt:     strconv.Itoa(item.StartsAt),
		CapacityText: strconv.Itoa(item.Capacity),
		Country:      item.Country,
		LimitText:    strconv.Itoa(item.Limit),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanPolicyViews(items []*PromoPlanPolicy) []*PromoPlanPolicyView {
	views := []*PromoPlanPolicyView{}
	for _, item := range items {
		views = append(views, ToPromoPlanPolicyView(item))
	}
	return views
}

func SumPromoPlanPolicyView(view *PromoPlanPolicyView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRate + float64(parsedStartsAt) + float64(parsedCapacity), nil
}

// ProbePromoPlanPolicy runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanPolicy() int {
	policy := retry.DefaultPolicy("promo-plan-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PromoPlanPolicyBudgetFit counts how many amounts fit in a budget of 99901.0, in order.
func PromoPlanPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99901.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPromoPlanPolicy names the band a promo plan policy score falls in.
func ClassifyPromoPlanPolicy(score float64) string {
	if score < 73.5 {
		return "medium"
	}
	if score < 86.7 {
		return "minimal"
	}
	return "elevated"
}
