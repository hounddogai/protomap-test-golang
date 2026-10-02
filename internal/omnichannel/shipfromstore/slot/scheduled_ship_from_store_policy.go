package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledShipFromStorePolicyRule is a rule a scheduled ship from store policy must pass. Check returns its
// problems, or none.
type ScheduledShipFromStorePolicyRule interface {
	Check(item *ScheduledShipFromStorePolicy) []string
}

type ScheduledShipFromStorePolicyRequiredNameRule struct {
	Message string
}

var _ ScheduledShipFromStorePolicyRule = (*ScheduledShipFromStorePolicyRequiredNameRule)(nil)

func (s *ScheduledShipFromStorePolicyRequiredNameRule) Check(item *ScheduledShipFromStorePolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledShipFromStorePolicyDescriptionLengthRule struct {
	MaxLength int
}

var _ ScheduledShipFromStorePolicyRule = (*ScheduledShipFromStorePolicyDescriptionLengthRule)(nil)

func (s *ScheduledShipFromStorePolicyDescriptionLengthRule) Check(item *ScheduledShipFromStorePolicy) []string {
	size := len(item.Description)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledShipFromStorePolicyCodePrefixRule struct {
	Prefix string
}

var _ ScheduledShipFromStorePolicyRule = (*ScheduledShipFromStorePolicyCodePrefixRule)(nil)

func (s *ScheduledShipFromStorePolicyCodePrefixRule) Check(item *ScheduledShipFromStorePolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledShipFromStorePolicyRequiredContactEmailRule struct {
	Message string
}

var _ ScheduledShipFromStorePolicyRule = (*ScheduledShipFromStorePolicyRequiredContactEmailRule)(nil)

func (s *ScheduledShipFromStorePolicyRequiredContactEmailRule) Check(item *ScheduledShipFromStorePolicy) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledShipFromStorePolicyRequiredCodeRule struct {
	Message string
}

var _ ScheduledShipFromStorePolicyRule = (*ScheduledShipFromStorePolicyRequiredCodeRule)(nil)

func (s *ScheduledShipFromStorePolicyRequiredCodeRule) Check(item *ScheduledShipFromStorePolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledShipFromStorePolicyValidator runs every rule of a scheduled ship from store policy.
type ScheduledShipFromStorePolicyValidator struct {
	Rules []ScheduledShipFromStorePolicyRule
}

func (s *ScheduledShipFromStorePolicyValidator) Validate(item *ScheduledShipFromStorePolicy) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScheduledShipFromStorePolicyValidator) RequireValid(item *ScheduledShipFromStorePolicy) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledShipFromStorePolicyValidator) ValidateAll(items []*ScheduledShipFromStorePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledShipFromStorePolicyValidator() *ScheduledShipFromStorePolicyValidator {
	return &ScheduledShipFromStorePolicyValidator{
		Rules: []ScheduledShipFromStorePolicyRule{
			&ScheduledShipFromStorePolicyRequiredNameRule{
				Message: "scheduled ship from store policy needs this field",
			},
			&ScheduledShipFromStorePolicyDescriptionLengthRule{MaxLength: 32},
			&ScheduledShipFromStorePolicyCodePrefixRule{Prefix: "Q"},
			&ScheduledShipFromStorePolicyRequiredContactEmailRule{
				Message: "scheduled ship from store policy needs this field",
			},
			&ScheduledShipFromStorePolicyRequiredCodeRule{
				Message: "scheduled ship from store policy needs a value",
			},
		},
	}
}

// ScheduledShipFromStorePolicyStore keeps scheduled ship from store policies by code.
type ScheduledShipFromStorePolicyStore interface {
	Find(code string) (*ScheduledShipFromStorePolicy, bool)
	Save(item *ScheduledShipFromStorePolicy)
	Remove(code string) bool
	List() []*ScheduledShipFromStorePolicy
}

// MemoryScheduledShipFromStorePolicyStore keeps records in memory, in the order they were first saved.
type MemoryScheduledShipFromStorePolicyStore struct {
	Items map[string]*ScheduledShipFromStorePolicy
	Order []string
}

var _ ScheduledShipFromStorePolicyStore = (*MemoryScheduledShipFromStorePolicyStore)(nil)

func (m *MemoryScheduledShipFromStorePolicyStore) Find(code string) (*ScheduledShipFromStorePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledShipFromStorePolicyStore) Save(item *ScheduledShipFromStorePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledShipFromStorePolicyStore) Remove(code string) bool {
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

func (m *MemoryScheduledShipFromStorePolicyStore) List() []*ScheduledShipFromStorePolicy {
	out := []*ScheduledShipFromStorePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledShipFromStorePolicyStore() ScheduledShipFromStorePolicyStore {
	return &MemoryScheduledShipFromStorePolicyStore{
		Items: map[string]*ScheduledShipFromStorePolicy{},
		Order: []string{},
	}
}

// CachedScheduledShipFromStorePolicyStore serves reads from a short-lived cache in front of another store.
type CachedScheduledShipFromStorePolicyStore struct {
	Inner  ScheduledShipFromStorePolicyStore
	Cache  *cache.TTLCache[*ScheduledShipFromStorePolicy]
	Hits   int
	Misses int
}

var _ ScheduledShipFromStorePolicyStore = (*CachedScheduledShipFromStorePolicyStore)(nil)

func (c *CachedScheduledShipFromStorePolicyStore) Find(code string) (*ScheduledShipFromStorePolicy, bool) {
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

func (c *CachedScheduledShipFromStorePolicyStore) Save(item *ScheduledShipFromStorePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledShipFromStorePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledShipFromStorePolicyStore) List() []*ScheduledShipFromStorePolicy {
	return c.Inner.List()
}

func NewCachedScheduledShipFromStorePolicyStore(inner ScheduledShipFromStorePolicyStore, ttl int, clockValue clock.Clock) ScheduledShipFromStorePolicyStore {
	return &CachedScheduledShipFromStorePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledShipFromStorePolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledShipFromStorePolicyQuery selects scheduled ship from store policies. Empty fields match all.
type ScheduledShipFromStorePolicyQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (s *ScheduledShipFromStorePolicyQuery) Matches(item *ScheduledShipFromStorePolicy) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Attempts < s.MinAttempts {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledShipFromStorePolicyQuery) Apply(items []*ScheduledShipFromStorePolicy) []*ScheduledShipFromStorePolicy {
	matched := collections.Filter(items, func(candidate *ScheduledShipFromStorePolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledShipFromStorePolicies(store ScheduledShipFromStorePolicyStore, query *ScheduledShipFromStorePolicyQuery) []*ScheduledShipFromStorePolicy {
	return query.Apply(store.List())
}

func MergeScheduledShipFromStorePolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeScheduledShipFromStorePolicyCode puts a scheduled ship from store policy code in its canonical
// SSFSP- form.
func NormalizeScheduledShipFromStorePolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSFSP-") {
		return clean
	}
	return fmt.Sprintf("SSFSP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledShipFromStorePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func ScheduledShipFromStorePolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
