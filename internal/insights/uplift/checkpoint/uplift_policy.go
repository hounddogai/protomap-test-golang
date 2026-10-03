package checkpoint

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

// UpliftPolicyRule is a rule a uplift policy must pass. Check returns its problems, or none.
type UpliftPolicyRule interface {
	Check(item *UpliftPolicy) []string
}

type UpliftPolicyAttemptsRangeRule struct {
	Min int
	Max int
}

var _ UpliftPolicyRule = (*UpliftPolicyAttemptsRangeRule)(nil)

func (u *UpliftPolicyAttemptsRangeRule) Check(item *UpliftPolicy) []string {
	value := item.Attempts
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftPolicyRequiredLabelRule struct {
	Message string
}

var _ UpliftPolicyRule = (*UpliftPolicyRequiredLabelRule)(nil)

func (u *UpliftPolicyRequiredLabelRule) Check(item *UpliftPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftPolicyCodeLengthRule struct {
	MaxLength int
}

var _ UpliftPolicyRule = (*UpliftPolicyCodeLengthRule)(nil)

func (u *UpliftPolicyCodeLengthRule) Check(item *UpliftPolicy) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftPolicyAmountRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftPolicyRule = (*UpliftPolicyAmountRangeRule)(nil)

func (u *UpliftPolicyAmountRangeRule) Check(item *UpliftPolicy) []string {
	value := item.Amount
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftPolicyRequiredCodeRule struct {
	Message string
}

var _ UpliftPolicyRule = (*UpliftPolicyRequiredCodeRule)(nil)

func (u *UpliftPolicyRequiredCodeRule) Check(item *UpliftPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftPolicyValidator runs every rule of a uplift policy.
type UpliftPolicyValidator struct {
	Rules []UpliftPolicyRule
}

func (u *UpliftPolicyValidator) Validate(item *UpliftPolicy) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftPolicyValidator) RequireValid(item *UpliftPolicy) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftPolicyValidator) ValidateAll(items []*UpliftPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftPolicyValidator() *UpliftPolicyValidator {
	return &UpliftPolicyValidator{
		Rules: []UpliftPolicyRule{
			&UpliftPolicyAttemptsRangeRule{Min: 32, Max: 1000},
			&UpliftPolicyRequiredLabelRule{Message: "uplift policy needs this field"},
			&UpliftPolicyCodeLengthRule{MaxLength: 86400},
			&UpliftPolicyAmountRangeRule{Min: 4.8, Max: 3107.1},
			&UpliftPolicyRequiredCodeRule{Message: "uplift policy needs an entry"},
		},
	}
}

// UpliftPolicyStore keeps uplift policies by code.
type UpliftPolicyStore interface {
	Find(code string) (*UpliftPolicy, bool)
	Save(item *UpliftPolicy)
	Remove(code string) bool
	List() []*UpliftPolicy
}

// MemoryUpliftPolicyStore keeps records in memory, in the order they were first saved.
type MemoryUpliftPolicyStore struct {
	Items map[string]*UpliftPolicy
	Order []string
}

var _ UpliftPolicyStore = (*MemoryUpliftPolicyStore)(nil)

func (m *MemoryUpliftPolicyStore) Find(code string) (*UpliftPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftPolicyStore) Save(item *UpliftPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftPolicyStore) Remove(code string) bool {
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

func (m *MemoryUpliftPolicyStore) List() []*UpliftPolicy {
	out := []*UpliftPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftPolicyStore() UpliftPolicyStore {
	return &MemoryUpliftPolicyStore{Items: map[string]*UpliftPolicy{}, Order: []string{}}
}

// CachedUpliftPolicyStore serves reads from a short-lived cache in front of another store.
type CachedUpliftPolicyStore struct {
	Inner  UpliftPolicyStore
	Cache  *cache.TTLCache[*UpliftPolicy]
	Hits   int
	Misses int
}

var _ UpliftPolicyStore = (*CachedUpliftPolicyStore)(nil)

func (c *CachedUpliftPolicyStore) Find(code string) (*UpliftPolicy, bool) {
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

func (c *CachedUpliftPolicyStore) Save(item *UpliftPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftPolicyStore) List() []*UpliftPolicy {
	return c.Inner.List()
}

func NewCachedUpliftPolicyStore(inner UpliftPolicyStore, ttl int, clockValue clock.Clock) UpliftPolicyStore {
	return &CachedUpliftPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftPolicyQuery selects uplift policies. Empty fields match all.
type UpliftPolicyQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (u *UpliftPolicyQuery) Matches(item *UpliftPolicy) bool {
	if u.Label != "" && text.Normalize(item.Label) != text.Normalize(u.Label) {
		return false
	}
	if item.Attempts < u.MinAttempts {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftPolicyQuery) Apply(items []*UpliftPolicy) []*UpliftPolicy {
	matched := collections.Filter(items, func(candidate *UpliftPolicy) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftPolicies(store UpliftPolicyStore, query *UpliftPolicyQuery) []*UpliftPolicy {
	return query.Apply(store.List())
}

// UpliftPolicyService moves uplift policies through their life cycle and keeps a journal of what it did.
type UpliftPolicyService struct {
	Store     UpliftPolicyStore
	Validator *UpliftPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (u *UpliftPolicyService) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftPolicyService) Open(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift policy %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftPolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (u *UpliftPolicyService) Settle(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift policy %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftPolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (u *UpliftPolicyService) Scan(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftPolicyService(store UpliftPolicyStore, clockValue clock.Clock) *UpliftPolicyService {
	return &UpliftPolicyService{
		Store:     store,
		Validator: DefaultUpliftPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// UpliftPolicyBudgetFit counts how many amounts fit in a budget of 18371.0, in order.
func UpliftPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18371.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func UpliftPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func UpliftPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
