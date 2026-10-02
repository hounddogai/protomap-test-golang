package preference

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

// TaskPolicyRule is a rule a task policy must pass. Check returns its problems, or none.
type TaskPolicyRule interface {
	Check(item *TaskPolicy) []string
}

type TaskPolicyBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ TaskPolicyRule = (*TaskPolicyBudgetRangeRule)(nil)

func (tpbrr *TaskPolicyBudgetRangeRule) Check(item *TaskPolicy) []string {
	value := item.Budget
	problems := []string{}
	if value < tpbrr.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, tpbrr.Min))
	}
	if value > tpbrr.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, tpbrr.Max))
	}
	return problems
}

type TaskPolicyRequiredLabelRule struct {
	Message string
}

var _ TaskPolicyRule = (*TaskPolicyRequiredLabelRule)(nil)

func (tprlr *TaskPolicyRequiredLabelRule) Check(item *TaskPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tprlr.Message}
	}
	return []string{}
}

type TaskPolicyLabelLengthRule struct {
	MaxLength int
}

var _ TaskPolicyRule = (*TaskPolicyLabelLengthRule)(nil)

func (tpllr *TaskPolicyLabelLengthRule) Check(item *TaskPolicy) []string {
	size := len(item.Label)
	if size > tpllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tpllr.MaxLength)}
	}
	return []string{}
}

// TaskPolicyValidator runs every rule of a task policy.
type TaskPolicyValidator struct {
	Rules []TaskPolicyRule
}

func (tpv *TaskPolicyValidator) Validate(item *TaskPolicy) []string {
	problems := []string{}
	for _, rule := range tpv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpv *TaskPolicyValidator) RequireValid(item *TaskPolicy) error {
	problems := tpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpv *TaskPolicyValidator) ValidateAll(items []*TaskPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskPolicyValidator() *TaskPolicyValidator {
	return &TaskPolicyValidator{
		Rules: []TaskPolicyRule{
			&TaskPolicyBudgetRangeRule{Min: 5.9, Max: 4929.1},
			&TaskPolicyRequiredLabelRule{Message: "task policy needs a value"},
			&TaskPolicyLabelLengthRule{MaxLength: 16},
		},
	}
}

// TaskPolicyStore keeps task policies by code.
type TaskPolicyStore interface {
	Find(code string) (*TaskPolicy, bool)
	Save(item *TaskPolicy)
	Remove(code string) bool
	List() []*TaskPolicy
}

// MemoryTaskPolicyStore keeps records in memory, in the order they were first saved.
type MemoryTaskPolicyStore struct {
	Items map[string]*TaskPolicy
	Order []string
}

var _ TaskPolicyStore = (*MemoryTaskPolicyStore)(nil)

func (m *MemoryTaskPolicyStore) Find(code string) (*TaskPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskPolicyStore) Save(item *TaskPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskPolicyStore) Remove(code string) bool {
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

func (m *MemoryTaskPolicyStore) List() []*TaskPolicy {
	out := []*TaskPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskPolicyStore() TaskPolicyStore {
	return &MemoryTaskPolicyStore{Items: map[string]*TaskPolicy{}, Order: []string{}}
}

// CachedTaskPolicyStore serves reads from a short-lived cache in front of another store.
type CachedTaskPolicyStore struct {
	Inner  TaskPolicyStore
	Cache  *cache.TTLCache[*TaskPolicy]
	Hits   int
	Misses int
}

var _ TaskPolicyStore = (*CachedTaskPolicyStore)(nil)

func (c *CachedTaskPolicyStore) Find(code string) (*TaskPolicy, bool) {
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

func (c *CachedTaskPolicyStore) Save(item *TaskPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskPolicyStore) List() []*TaskPolicy {
	return c.Inner.List()
}

func NewCachedTaskPolicyStore(inner TaskPolicyStore, ttl int, clockValue clock.Clock) TaskPolicyStore {
	return &CachedTaskPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskPolicyQuery selects task policies. Empty fields match all.
type TaskPolicyQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (tpq *TaskPolicyQuery) Matches(item *TaskPolicy) bool {
	if tpq.Title != "" && text.Normalize(item.Title) != text.Normalize(tpq.Title) {
		return false
	}
	if item.Budget < tpq.MinBudget {
		return false
	}
	if len(tpq.Statuses) > 0 && !slices.Contains(tpq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpq *TaskPolicyQuery) Apply(items []*TaskPolicy) []*TaskPolicy {
	matched := collections.Filter(items, func(candidate *TaskPolicy) bool { return tpq.Matches(candidate) })
	if tpq.Limit > 0 && len(matched) > tpq.Limit {
		return collections.Take(matched, tpq.Limit)
	}
	return matched
}

func FindTaskPolicies(store TaskPolicyStore, query *TaskPolicyQuery) []*TaskPolicy {
	return query.Apply(store.List())
}

// TaskPolicyDesk moves task policies through their life cycle and keeps a journal of what it did.
type TaskPolicyDesk struct {
	Store     TaskPolicyStore
	Validator *TaskPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (tpd *TaskPolicyDesk) note(message string) {
	tpd.Journal = append(tpd.Journal, fmt.Sprintf("%v %v", tpd.Clock.Now(), message))
}

func (tpd *TaskPolicyDesk) Open(code string) error {
	item, ok := tpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("task policy %v not found", code)
	}
	if err := tpd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskPolicyStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpd.Store.Save(item)
	tpd.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tpd *TaskPolicyDesk) Settle(code string, reason string) error {
	item, ok := tpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("task policy %v not found", code)
	}
	if item.IsTerminal() {
		tpd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskPolicyStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpd.Store.Save(item)
	tpd.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tpd *TaskPolicyDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range tpd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := tpd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskPolicyDesk(store TaskPolicyStore, clockValue clock.Clock) *TaskPolicyDesk {
	return &TaskPolicyDesk{
		Store:     store,
		Validator: DefaultTaskPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeTaskPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// TaskPolicyBudgetFit counts how many amounts fit in a budget of 25338.0, in order.
func TaskPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25338.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTaskPolicyCode puts a task policy code in its canonical TP- form.
func NormalizeTaskPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TP-") {
		return clean
	}
	return fmt.Sprintf("TP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TaskPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
