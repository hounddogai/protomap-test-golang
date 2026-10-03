package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookPolicyRule is a rule a lookbook policy must pass. Check returns its problems, or none.
type LookbookPolicyRule interface {
	Check(item *LookbookPolicy) []string
}

type LookbookPolicyCapacityRangeRule struct {
	Min int
	Max int
}

var _ LookbookPolicyRule = (*LookbookPolicyCapacityRangeRule)(nil)

func (l *LookbookPolicyCapacityRangeRule) Check(item *LookbookPolicy) []string {
	value := item.Capacity
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookPolicyApprovedGuardRule struct {
	Limit int
}

var _ LookbookPolicyRule = (*LookbookPolicyApprovedGuardRule)(nil)

func (l *LookbookPolicyApprovedGuardRule) Check(item *LookbookPolicy) []string {
	if item.Approved && item.Priority > l.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while approved", item.Priority, l.Limit)}
	}
	return []string{}
}

type LookbookPolicyRequiredNotesRule struct {
	Message string
}

var _ LookbookPolicyRule = (*LookbookPolicyRequiredNotesRule)(nil)

func (l *LookbookPolicyRequiredNotesRule) Check(item *LookbookPolicy) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookPolicyRequiredCodeRule struct {
	Message string
}

var _ LookbookPolicyRule = (*LookbookPolicyRequiredCodeRule)(nil)

func (l *LookbookPolicyRequiredCodeRule) Check(item *LookbookPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookPolicyRequiredTitleRule struct {
	Message string
}

var _ LookbookPolicyRule = (*LookbookPolicyRequiredTitleRule)(nil)

func (l *LookbookPolicyRequiredTitleRule) Check(item *LookbookPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookPolicyRequiredNameRule struct {
	Message string
}

var _ LookbookPolicyRule = (*LookbookPolicyRequiredNameRule)(nil)

func (l *LookbookPolicyRequiredNameRule) Check(item *LookbookPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookPolicyValidator runs every rule of a lookbook policy.
type LookbookPolicyValidator struct {
	Rules []LookbookPolicyRule
}

func (l *LookbookPolicyValidator) Validate(item *LookbookPolicy) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookPolicyValidator) RequireValid(item *LookbookPolicy) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookPolicyValidator) ValidateAll(items []*LookbookPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookPolicyValidator() *LookbookPolicyValidator {
	return &LookbookPolicyValidator{
		Rules: []LookbookPolicyRule{
			&LookbookPolicyCapacityRangeRule{Min: 16, Max: 3600},
			&LookbookPolicyApprovedGuardRule{Limit: 80},
			&LookbookPolicyRequiredNotesRule{Message: "lookbook policy needs an entry"},
			&LookbookPolicyRequiredCodeRule{Message: "lookbook policy needs a value"},
			&LookbookPolicyRequiredTitleRule{Message: "lookbook policy needs this field"},
			&LookbookPolicyRequiredNameRule{Message: "lookbook policy needs an entry"},
		},
	}
}

// LookbookPolicyStore keeps lookbook policies by code.
type LookbookPolicyStore interface {
	Find(code string) (*LookbookPolicy, bool)
	Save(item *LookbookPolicy)
	Remove(code string) bool
	List() []*LookbookPolicy
}

// MemoryLookbookPolicyStore keeps records in memory, in the order they were first saved.
type MemoryLookbookPolicyStore struct {
	Items map[string]*LookbookPolicy
	Order []string
}

var _ LookbookPolicyStore = (*MemoryLookbookPolicyStore)(nil)

func (m *MemoryLookbookPolicyStore) Find(code string) (*LookbookPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookPolicyStore) Save(item *LookbookPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookPolicyStore) Remove(code string) bool {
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

func (m *MemoryLookbookPolicyStore) List() []*LookbookPolicy {
	out := []*LookbookPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookPolicyStore() LookbookPolicyStore {
	return &MemoryLookbookPolicyStore{Items: map[string]*LookbookPolicy{}, Order: []string{}}
}

// CachedLookbookPolicyStore serves reads from a short-lived cache in front of another store.
type CachedLookbookPolicyStore struct {
	Inner  LookbookPolicyStore
	Cache  *cache.TTLCache[*LookbookPolicy]
	Hits   int
	Misses int
}

var _ LookbookPolicyStore = (*CachedLookbookPolicyStore)(nil)

func (c *CachedLookbookPolicyStore) Find(code string) (*LookbookPolicy, bool) {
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

func (c *CachedLookbookPolicyStore) Save(item *LookbookPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookPolicyStore) List() []*LookbookPolicy {
	return c.Inner.List()
}

func NewCachedLookbookPolicyStore(inner LookbookPolicyStore, ttl int, clockValue clock.Clock) LookbookPolicyStore {
	return &CachedLookbookPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookPolicyQuery selects lookbook policies. Empty fields match all.
type LookbookPolicyQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (l *LookbookPolicyQuery) Matches(item *LookbookPolicy) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Budget < l.MinBudget {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookPolicyQuery) Apply(items []*LookbookPolicy) []*LookbookPolicy {
	matched := collections.Filter(items, func(candidate *LookbookPolicy) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookPolicies(store LookbookPolicyStore, query *LookbookPolicyQuery) []*LookbookPolicy {
	return query.Apply(store.List())
}

// LookbookPolicyCoordinator moves lookbook policies through their life cycle and keeps a journal of what it
// did.
type LookbookPolicyCoordinator struct {
	Store     LookbookPolicyStore
	Validator *LookbookPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LookbookPolicyCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookPolicyCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook policy %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookPolicyStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LookbookPolicyCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook policy %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookPolicyStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LookbookPolicyCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookPolicyCoordinator(store LookbookPolicyStore, clockValue clock.Clock) *LookbookPolicyCoordinator {
	return &LookbookPolicyCoordinator{
		Store:     store,
		Validator: DefaultLookbookPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LookbookPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeLookbookPolicy runs the default retry policy against a probe that succeeds late.
func ProbeLookbookPolicy() int {
	policy := retry.DefaultPolicy("lookbook-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LookbookPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
