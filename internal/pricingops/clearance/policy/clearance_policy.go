package policy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearancePolicyRule is a rule a clearance policy must pass. Check returns its problems, or none.
type ClearancePolicyRule interface {
	Check(item *ClearancePolicy) []string
}

type ClearancePolicyEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ClearancePolicyRule = (*ClearancePolicyEndsAtRangeRule)(nil)

func (c *ClearancePolicyEndsAtRangeRule) Check(item *ClearancePolicy) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearancePolicyTimezoneLengthRule struct {
	MaxLength int
}

var _ ClearancePolicyRule = (*ClearancePolicyTimezoneLengthRule)(nil)

func (c *ClearancePolicyTimezoneLengthRule) Check(item *ClearancePolicy) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearancePolicyCodePrefixRule struct {
	Prefix string
}

var _ ClearancePolicyRule = (*ClearancePolicyCodePrefixRule)(nil)

func (c *ClearancePolicyCodePrefixRule) Check(item *ClearancePolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClearancePolicyValidator runs every rule of a clearance policy.
type ClearancePolicyValidator struct {
	Rules []ClearancePolicyRule
}

func (c *ClearancePolicyValidator) Validate(item *ClearancePolicy) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearancePolicyValidator) RequireValid(item *ClearancePolicy) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearancePolicyValidator) ValidateAll(items []*ClearancePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearancePolicyValidator() *ClearancePolicyValidator {
	return &ClearancePolicyValidator{
		Rules: []ClearancePolicyRule{
			&ClearancePolicyEndsAtRangeRule{Min: 16, Max: 1000},
			&ClearancePolicyTimezoneLengthRule{MaxLength: 80},
			&ClearancePolicyCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ClearancePolicyStore keeps clearance policies by code.
type ClearancePolicyStore interface {
	Find(code string) (*ClearancePolicy, bool)
	Save(item *ClearancePolicy)
	Remove(code string) bool
	List() []*ClearancePolicy
}

// MemoryClearancePolicyStore keeps records in memory, in the order they were first saved.
type MemoryClearancePolicyStore struct {
	Items map[string]*ClearancePolicy
	Order []string
}

var _ ClearancePolicyStore = (*MemoryClearancePolicyStore)(nil)

func (m *MemoryClearancePolicyStore) Find(code string) (*ClearancePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearancePolicyStore) Save(item *ClearancePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearancePolicyStore) Remove(code string) bool {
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

func (m *MemoryClearancePolicyStore) List() []*ClearancePolicy {
	out := []*ClearancePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearancePolicyStore() ClearancePolicyStore {
	return &MemoryClearancePolicyStore{Items: map[string]*ClearancePolicy{}, Order: []string{}}
}

// CachedClearancePolicyStore serves reads from a short-lived cache in front of another store.
type CachedClearancePolicyStore struct {
	Inner  ClearancePolicyStore
	Cache  *cache.TTLCache[*ClearancePolicy]
	Hits   int
	Misses int
}

var _ ClearancePolicyStore = (*CachedClearancePolicyStore)(nil)

func (c *CachedClearancePolicyStore) Find(code string) (*ClearancePolicy, bool) {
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

func (c *CachedClearancePolicyStore) Save(item *ClearancePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearancePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearancePolicyStore) List() []*ClearancePolicy {
	return c.Inner.List()
}

func NewCachedClearancePolicyStore(inner ClearancePolicyStore, ttl int, clockValue clock.Clock) ClearancePolicyStore {
	return &CachedClearancePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearancePolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearancePolicyQuery selects clearance policies. Empty fields match all.
type ClearancePolicyQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ClearancePolicyQuery) Matches(item *ClearancePolicy) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearancePolicyQuery) Apply(items []*ClearancePolicy) []*ClearancePolicy {
	matched := collections.Filter(items, func(candidate *ClearancePolicy) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearancePolicies(store ClearancePolicyStore, query *ClearancePolicyQuery) []*ClearancePolicy {
	return query.Apply(store.List())
}

// ClearancePolicyView how screens and exports show a clearance policy.
type ClearancePolicyView struct {
	CodeText    string
	Name        string
	Rate        string
	Channel     string
	Timezone    string
	EndsAt      string
	PromoCode   string
	Segment     string
	Version     string
	ScoreText   string
	StatusLabel string
}

func ToClearancePolicyView(item *ClearancePolicy) *ClearancePolicyView {
	return &ClearancePolicyView{
		CodeText:    item.Code,
		Name:        item.Name,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Channel:     item.Channel,
		Timezone:    text.Truncate(item.Timezone, 64),
		EndsAt:      strconv.Itoa(item.EndsAt),
		PromoCode:   item.PromoCode,
		Segment:     item.Segment,
		Version:     strconv.Itoa(item.Version),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearancePolicyViews(items []*ClearancePolicy) []*ClearancePolicyView {
	views := []*ClearancePolicyView{}
	for _, item := range items {
		views = append(views, ToClearancePolicyView(item))
	}
	return views
}

func SumClearancePolicyView(view *ClearancePolicyView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedRate + float64(parsedEndsAt) + float64(parsedVersion), nil
}

// ClearancePolicyCoordinator moves clearance policies through their life cycle and keeps a journal of what it
// did.
type ClearancePolicyCoordinator struct {
	Store     ClearancePolicyStore
	Validator *ClearancePolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClearancePolicyCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearancePolicyCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance policy %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearancePolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ClearancePolicyCoordinator) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance policy %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearancePolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ClearancePolicyCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClearancePolicyCoordinator(store ClearancePolicyStore, clockValue clock.Clock) *ClearancePolicyCoordinator {
	return &ClearancePolicyCoordinator{
		Store:     store,
		Validator: DefaultClearancePolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ClearancePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeClearancePolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClearancePolicyBudgetFit counts how many amounts fit in a budget of 13028.0, in order.
func ClearancePolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13028.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
