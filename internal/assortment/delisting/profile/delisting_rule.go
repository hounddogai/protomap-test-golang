package profile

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

// DelistingRuleStatus where a delisting rule is in its life cycle.
type DelistingRuleStatus string

const (
	DelistingRuleStatusPlanned    DelistingRuleStatus = "planned"
	DelistingRuleStatusScheduled  DelistingRuleStatus = "scheduled"
	DelistingRuleStatusInProgress DelistingRuleStatus = "in_progress"
	DelistingRuleStatusCompleted  DelistingRuleStatus = "completed"
	DelistingRuleStatusCancelled  DelistingRuleStatus = "cancelled"
)

// DelistingRule is one delisting rule, with what the planners need to act on it.
type DelistingRule struct {
	Code        string
	Label       string
	ExternalRef string
	Aisle       string
	Pinned      bool
	Discount    float64
	Status      DelistingRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingRule) IsTerminal() bool {
	switch d.Status {
	case DelistingRuleStatusCancelled:
		return true
	}
	return false
}

func (d *DelistingRule) CanMoveTo(next DelistingRuleStatus) bool {
	switch d.Status {
	case DelistingRuleStatusPlanned:
		switch next {
		case DelistingRuleStatusScheduled, DelistingRuleStatusCompleted:
			return true
		}
		return false
	case DelistingRuleStatusScheduled:
		return next == DelistingRuleStatusInProgress || next == DelistingRuleStatusCompleted
	case DelistingRuleStatusInProgress:
		return next == DelistingRuleStatusCompleted
	case DelistingRuleStatusCompleted:
		return next == DelistingRuleStatusCancelled
	}
	return false
}

func (d *DelistingRule) MoveTo(next DelistingRuleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting rule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DelistingRule) MeasuredValue() float64 {
	return d.Discount
}

func (d *DelistingRule) Copy() *DelistingRule {
	return &DelistingRule{
		Code:        d.Code,
		Label:       d.Label,
		ExternalRef: d.ExternalRef,
		Aisle:       d.Aisle,
		Pinned:      d.Pinned,
		Discount:    d.Discount,
		Status:      d.Status,
	}
}

func (d *DelistingRule) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingRule starts a delisting rule in status planned.
func NewDelistingRule(code string, label string) *DelistingRule {
	return &DelistingRule{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Aisle:       "",
		Pinned:      false,
		Discount:    0.0,
		Status:      DelistingRuleStatusPlanned,
	}
}

// DelistingRuleRule is a rule a delisting rule must pass. Check returns its problems, or none.
type DelistingRuleRule interface {
	Check(item *DelistingRule) []string
}

type DelistingRuleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingRuleRule = (*DelistingRuleDiscountRangeRule)(nil)

func (d *DelistingRuleDiscountRangeRule) Check(item *DelistingRule) []string {
	value := item.Discount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingRuleLabelLengthRule struct {
	MaxLength int
}

var _ DelistingRuleRule = (*DelistingRuleLabelLengthRule)(nil)

func (d *DelistingRuleLabelLengthRule) Check(item *DelistingRule) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingRuleCodeLengthRule struct {
	MaxLength int
}

var _ DelistingRuleRule = (*DelistingRuleCodeLengthRule)(nil)

func (d *DelistingRuleCodeLengthRule) Check(item *DelistingRule) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingRuleValidator runs every rule of a delisting rule.
type DelistingRuleValidator struct {
	Rules []DelistingRuleRule
}

func (d *DelistingRuleValidator) Validate(item *DelistingRule) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingRuleValidator) RequireValid(item *DelistingRule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingRuleValidator) ValidateAll(items []*DelistingRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingRuleValidator() *DelistingRuleValidator {
	return &DelistingRuleValidator{
		Rules: []DelistingRuleRule{
			&DelistingRuleDiscountRangeRule{Min: 8.0, Max: 1853.5},
			&DelistingRuleLabelLengthRule{MaxLength: 3600},
			&DelistingRuleCodeLengthRule{MaxLength: 80},
		},
	}
}

// DelistingRuleStore keeps delisting rules by code.
type DelistingRuleStore interface {
	Find(code string) (*DelistingRule, bool)
	Save(item *DelistingRule)
	Remove(code string) bool
	List() []*DelistingRule
}

// MemoryDelistingRuleStore keeps records in memory, in the order they were first saved.
type MemoryDelistingRuleStore struct {
	Items map[string]*DelistingRule
	Order []string
}

var _ DelistingRuleStore = (*MemoryDelistingRuleStore)(nil)

func (m *MemoryDelistingRuleStore) Find(code string) (*DelistingRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingRuleStore) Save(item *DelistingRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingRuleStore) Remove(code string) bool {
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

func (m *MemoryDelistingRuleStore) List() []*DelistingRule {
	out := []*DelistingRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingRuleStore() DelistingRuleStore {
	return &MemoryDelistingRuleStore{Items: map[string]*DelistingRule{}, Order: []string{}}
}

// CachedDelistingRuleStore serves reads from a short-lived cache in front of another store.
type CachedDelistingRuleStore struct {
	Inner  DelistingRuleStore
	Cache  *cache.TTLCache[*DelistingRule]
	Hits   int
	Misses int
}

var _ DelistingRuleStore = (*CachedDelistingRuleStore)(nil)

func (c *CachedDelistingRuleStore) Find(code string) (*DelistingRule, bool) {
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

func (c *CachedDelistingRuleStore) Save(item *DelistingRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingRuleStore) List() []*DelistingRule {
	return c.Inner.List()
}

func NewCachedDelistingRuleStore(inner DelistingRuleStore, ttl int, clockValue clock.Clock) DelistingRuleStore {
	return &CachedDelistingRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingRuleQuery selects delisting rules. Empty fields match all.
type DelistingRuleQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (d *DelistingRuleQuery) Matches(item *DelistingRule) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Discount < d.MinDiscount {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingRuleQuery) Apply(items []*DelistingRule) []*DelistingRule {
	matched := collections.Filter(items, func(candidate *DelistingRule) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingRules(store DelistingRuleStore, query *DelistingRuleQuery) []*DelistingRule {
	return query.Apply(store.List())
}

// DelistingRuleService moves delisting rules through their life cycle and keeps a journal of what it did.
type DelistingRuleService struct {
	Store     DelistingRuleStore
	Validator *DelistingRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DelistingRuleService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingRuleService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting rule %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingRuleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DelistingRuleService) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting rule %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingRuleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DelistingRuleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDelistingRuleService(store DelistingRuleStore, clockValue clock.Clock) *DelistingRuleService {
	return &DelistingRuleService{
		Store:     store,
		Validator: DefaultDelistingRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DelistingRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DelistingRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
