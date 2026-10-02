package drawerschedule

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

// CashDrawerRuleStatus where a cash drawer rule is in its life cycle.
type CashDrawerRuleStatus string

const (
	CashDrawerRuleStatusIdle     CashDrawerRuleStatus = "idle"
	CashDrawerRuleStatusWarming  CashDrawerRuleStatus = "warming"
	CashDrawerRuleStatusReady    CashDrawerRuleStatus = "ready"
	CashDrawerRuleStatusDraining CashDrawerRuleStatus = "draining"
	CashDrawerRuleStatusStopped  CashDrawerRuleStatus = "stopped"
)

// CashDrawerRule is the record of a cash drawer rule and its current status.
type CashDrawerRule struct {
	Code       string
	Name       string
	UnitPrice  float64
	Currency   string
	Rate       float64
	BasketSize int
	Status     CashDrawerRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerRule) IsTerminal() bool {
	switch c.Status {
	case CashDrawerRuleStatusStopped:
		return true
	}
	return false
}

func (c *CashDrawerRule) CanMoveTo(next CashDrawerRuleStatus) bool {
	switch c.Status {
	case CashDrawerRuleStatusIdle:
		switch next {
		case CashDrawerRuleStatusWarming, CashDrawerRuleStatusReady:
			return true
		}
		return false
	case CashDrawerRuleStatusWarming:
		return next == CashDrawerRuleStatusStopped
	case CashDrawerRuleStatusReady:
		return next == CashDrawerRuleStatusStopped
	case CashDrawerRuleStatusDraining:
		return next == CashDrawerRuleStatusStopped
	}
	return false
}

func (c *CashDrawerRule) MoveTo(next CashDrawerRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerRule) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CashDrawerRule) AdjustedExposure() float64 {
	return math.Round((float64(c.BasketSize)-c.Rate)*100) / 100
}

func (c *CashDrawerRule) Copy() *CashDrawerRule {
	return &CashDrawerRule{
		Code:       c.Code,
		Name:       c.Name,
		UnitPrice:  c.UnitPrice,
		Currency:   c.Currency,
		Rate:       c.Rate,
		BasketSize: c.BasketSize,
		Status:     c.Status,
	}
}

func (c *CashDrawerRule) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerRule starts a cash drawer rule in status idle.
func NewCashDrawerRule(code string, name string) *CashDrawerRule {
	return &CashDrawerRule{
		Code:       code,
		Name:       name,
		UnitPrice:  0.0,
		Currency:   "",
		Rate:       0.0,
		BasketSize: 0,
		Status:     CashDrawerRuleStatusIdle,
	}
}

// CashDrawerRuleRule is a rule a cash drawer rule must pass. Check returns its problems, or none.
type CashDrawerRuleRule interface {
	Check(item *CashDrawerRule) []string
}

type CashDrawerRuleCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerRuleRule = (*CashDrawerRuleCodePrefixRule)(nil)

func (c *CashDrawerRuleCodePrefixRule) Check(item *CashDrawerRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerRuleRequiredCodeRule struct {
	Message string
}

var _ CashDrawerRuleRule = (*CashDrawerRuleRequiredCodeRule)(nil)

func (c *CashDrawerRuleRequiredCodeRule) Check(item *CashDrawerRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerRuleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerRuleRule = (*CashDrawerRuleUnitPriceRangeRule)(nil)

func (c *CashDrawerRuleUnitPriceRangeRule) Check(item *CashDrawerRule) []string {
	value := item.UnitPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerRuleRequiredCurrencyRule struct {
	Message string
}

var _ CashDrawerRuleRule = (*CashDrawerRuleRequiredCurrencyRule)(nil)

func (c *CashDrawerRuleRequiredCurrencyRule) Check(item *CashDrawerRule) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerRuleBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerRuleRule = (*CashDrawerRuleBasketSizeRangeRule)(nil)

func (c *CashDrawerRuleBasketSizeRangeRule) Check(item *CashDrawerRule) []string {
	value := item.BasketSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CashDrawerRuleValidator runs every rule of a cash drawer rule.
type CashDrawerRuleValidator struct {
	Rules []CashDrawerRuleRule
}

func (c *CashDrawerRuleValidator) Validate(item *CashDrawerRule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerRuleValidator) RequireValid(item *CashDrawerRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerRuleValidator) ValidateAll(items []*CashDrawerRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerRuleValidator() *CashDrawerRuleValidator {
	return &CashDrawerRuleValidator{
		Rules: []CashDrawerRuleRule{
			&CashDrawerRuleCodePrefixRule{Prefix: "X"},
			&CashDrawerRuleRequiredCodeRule{Message: "cash drawer rule needs an entry"},
			&CashDrawerRuleUnitPriceRangeRule{Min: 0.7, Max: 2948.0},
			&CashDrawerRuleRequiredCurrencyRule{Message: "cash drawer rule needs an entry"},
			&CashDrawerRuleBasketSizeRangeRule{Min: 64, Max: 255},
		},
	}
}

// CashDrawerRuleStore keeps cash drawer rules by code.
type CashDrawerRuleStore interface {
	Find(code string) (*CashDrawerRule, bool)
	Save(item *CashDrawerRule)
	Remove(code string) bool
	List() []*CashDrawerRule
}

// MemoryCashDrawerRuleStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerRuleStore struct {
	Items map[string]*CashDrawerRule
	Order []string
}

var _ CashDrawerRuleStore = (*MemoryCashDrawerRuleStore)(nil)

func (m *MemoryCashDrawerRuleStore) Find(code string) (*CashDrawerRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerRuleStore) Save(item *CashDrawerRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerRuleStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerRuleStore) List() []*CashDrawerRule {
	out := []*CashDrawerRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerRuleStore() CashDrawerRuleStore {
	return &MemoryCashDrawerRuleStore{Items: map[string]*CashDrawerRule{}, Order: []string{}}
}

// CachedCashDrawerRuleStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerRuleStore struct {
	Inner  CashDrawerRuleStore
	Cache  *cache.TTLCache[*CashDrawerRule]
	Hits   int
	Misses int
}

var _ CashDrawerRuleStore = (*CachedCashDrawerRuleStore)(nil)

func (c *CachedCashDrawerRuleStore) Find(code string) (*CashDrawerRule, bool) {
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

func (c *CachedCashDrawerRuleStore) Save(item *CashDrawerRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerRuleStore) List() []*CashDrawerRule {
	return c.Inner.List()
}

func NewCachedCashDrawerRuleStore(inner CashDrawerRuleStore, ttl int, clockValue clock.Clock) CashDrawerRuleStore {
	return &CachedCashDrawerRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerRuleQuery selects cash drawer rules. Empty fields match all.
type CashDrawerRuleQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *CashDrawerRuleQuery) Matches(item *CashDrawerRule) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerRuleQuery) Apply(items []*CashDrawerRule) []*CashDrawerRule {
	matched := collections.Filter(items, func(candidate *CashDrawerRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerRules(store CashDrawerRuleStore, query *CashDrawerRuleQuery) []*CashDrawerRule {
	return query.Apply(store.List())
}

// CashDrawerRuleManager moves cash drawer rules through their life cycle and keeps a journal of what it did.
type CashDrawerRuleManager struct {
	Store     CashDrawerRuleStore
	Validator *CashDrawerRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CashDrawerRuleManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerRuleManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer rule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerRuleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CashDrawerRuleManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer rule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerRuleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CashDrawerRuleManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCashDrawerRuleManager(store CashDrawerRuleStore, clockValue clock.Clock) *CashDrawerRuleManager {
	return &CashDrawerRuleManager{
		Store:     store,
		Validator: DefaultCashDrawerRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CashDrawerRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCashDrawerRule runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerRule() int {
	policy := retry.DefaultPolicy("cash-drawer-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyCashDrawerRule names the band a cash drawer rule score falls in.
func ClassifyCashDrawerRule(score float64) string {
	if score < 29.7 {
		return "elevated"
	}
	if score < 48.5 {
		return "minimal"
	}
	if score < 59.8 {
		return "low"
	}
	if score < 86.0 {
		return "ok"
	}
	return "medium"
}

func CashDrawerRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
