package review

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

// PrimaryLocalizationPolicyRule is a rule a primary localization policy must pass. Check returns its
// problems, or none.
type PrimaryLocalizationPolicyRule interface {
	Check(item *PrimaryLocalizationPolicy) []string
}

type PrimaryLocalizationPolicyNotesLengthRule struct {
	MaxLength int
}

var _ PrimaryLocalizationPolicyRule = (*PrimaryLocalizationPolicyNotesLengthRule)(nil)

func (p *PrimaryLocalizationPolicyNotesLengthRule) Check(item *PrimaryLocalizationPolicy) []string {
	size := len(item.Notes)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryLocalizationPolicyMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryLocalizationPolicyRule = (*PrimaryLocalizationPolicyMaximumRangeRule)(nil)

func (p *PrimaryLocalizationPolicyMaximumRangeRule) Check(item *PrimaryLocalizationPolicy) []string {
	value := item.Maximum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryLocalizationPolicyVisibleGuardRule struct {
	Limit float64
}

var _ PrimaryLocalizationPolicyRule = (*PrimaryLocalizationPolicyVisibleGuardRule)(nil)

func (p *PrimaryLocalizationPolicyVisibleGuardRule) Check(item *PrimaryLocalizationPolicy) []string {
	if item.Visible && item.Cost > p.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while visible", item.Cost, p.Limit)}
	}
	return []string{}
}

type PrimaryLocalizationPolicyCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryLocalizationPolicyRule = (*PrimaryLocalizationPolicyCodeLengthRule)(nil)

func (p *PrimaryLocalizationPolicyCodeLengthRule) Check(item *PrimaryLocalizationPolicy) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryLocalizationPolicyValidator runs every rule of a primary localization policy.
type PrimaryLocalizationPolicyValidator struct {
	Rules []PrimaryLocalizationPolicyRule
}

func (p *PrimaryLocalizationPolicyValidator) Validate(item *PrimaryLocalizationPolicy) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryLocalizationPolicyValidator) RequireValid(item *PrimaryLocalizationPolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryLocalizationPolicyValidator) ValidateAll(items []*PrimaryLocalizationPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryLocalizationPolicyValidator() *PrimaryLocalizationPolicyValidator {
	return &PrimaryLocalizationPolicyValidator{
		Rules: []PrimaryLocalizationPolicyRule{
			&PrimaryLocalizationPolicyNotesLengthRule{MaxLength: 1000},
			&PrimaryLocalizationPolicyMaximumRangeRule{Min: 9.9, Max: 262.3},
			&PrimaryLocalizationPolicyVisibleGuardRule{Limit: 6.5},
			&PrimaryLocalizationPolicyCodeLengthRule{MaxLength: 80},
		},
	}
}

// PrimaryLocalizationPolicyStore keeps primary localization policies by code.
type PrimaryLocalizationPolicyStore interface {
	Find(code string) (*PrimaryLocalizationPolicy, bool)
	Save(item *PrimaryLocalizationPolicy)
	Remove(code string) bool
	List() []*PrimaryLocalizationPolicy
}

// MemoryPrimaryLocalizationPolicyStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryLocalizationPolicyStore struct {
	Items map[string]*PrimaryLocalizationPolicy
	Order []string
}

var _ PrimaryLocalizationPolicyStore = (*MemoryPrimaryLocalizationPolicyStore)(nil)

func (m *MemoryPrimaryLocalizationPolicyStore) Find(code string) (*PrimaryLocalizationPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryLocalizationPolicyStore) Save(item *PrimaryLocalizationPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryLocalizationPolicyStore) Remove(code string) bool {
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

func (m *MemoryPrimaryLocalizationPolicyStore) List() []*PrimaryLocalizationPolicy {
	out := []*PrimaryLocalizationPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryLocalizationPolicyStore() PrimaryLocalizationPolicyStore {
	return &MemoryPrimaryLocalizationPolicyStore{
		Items: map[string]*PrimaryLocalizationPolicy{},
		Order: []string{},
	}
}

// CachedPrimaryLocalizationPolicyStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryLocalizationPolicyStore struct {
	Inner  PrimaryLocalizationPolicyStore
	Cache  *cache.TTLCache[*PrimaryLocalizationPolicy]
	Hits   int
	Misses int
}

var _ PrimaryLocalizationPolicyStore = (*CachedPrimaryLocalizationPolicyStore)(nil)

func (c *CachedPrimaryLocalizationPolicyStore) Find(code string) (*PrimaryLocalizationPolicy, bool) {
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

func (c *CachedPrimaryLocalizationPolicyStore) Save(item *PrimaryLocalizationPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryLocalizationPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryLocalizationPolicyStore) List() []*PrimaryLocalizationPolicy {
	return c.Inner.List()
}

func NewCachedPrimaryLocalizationPolicyStore(inner PrimaryLocalizationPolicyStore, ttl int, clockValue clock.Clock) PrimaryLocalizationPolicyStore {
	return &CachedPrimaryLocalizationPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryLocalizationPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryLocalizationPolicyQuery selects primary localization policies. Empty fields match all.
type PrimaryLocalizationPolicyQuery struct {
	Category    string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PrimaryLocalizationPolicyQuery) Matches(item *PrimaryLocalizationPolicy) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryLocalizationPolicyQuery) Apply(items []*PrimaryLocalizationPolicy) []*PrimaryLocalizationPolicy {
	matched := collections.Filter(items, func(candidate *PrimaryLocalizationPolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryLocalizationPolicies(store PrimaryLocalizationPolicyStore, query *PrimaryLocalizationPolicyQuery) []*PrimaryLocalizationPolicy {
	return query.Apply(store.List())
}

// PrimaryLocalizationPolicyManager moves primary localization policies through their life cycle and keeps a
// journal of what it did.
type PrimaryLocalizationPolicyManager struct {
	Store     PrimaryLocalizationPolicyStore
	Validator *PrimaryLocalizationPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryLocalizationPolicyManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryLocalizationPolicyManager) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary localization policy %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryLocalizationPolicyStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryLocalizationPolicyManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary localization policy %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryLocalizationPolicyStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryLocalizationPolicyManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryLocalizationPolicyManager(store PrimaryLocalizationPolicyStore, clockValue clock.Clock) *PrimaryLocalizationPolicyManager {
	return &PrimaryLocalizationPolicyManager{
		Store:     store,
		Validator: DefaultPrimaryLocalizationPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PrimaryLocalizationPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPrimaryLocalizationPolicy names the band a primary localization policy score falls in.
func ClassifyPrimaryLocalizationPolicy(score float64) string {
	if score < 21.5 {
		return "elevated"
	}
	if score < 40.3 {
		return "low"
	}
	if score < 51.9 {
		return "ok"
	}
	if score < 54.9 {
		return "critical"
	}
	return "medium"
}

// ProbePrimaryLocalizationPolicy runs the default retry policy against a probe that succeeds late.
func ProbePrimaryLocalizationPolicy() int {
	policy := retry.DefaultPolicy("primary-localization-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PrimaryLocalizationPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
