// Package digest holds the capped planogram digest records of assortment's planogram work, and the rules,
// stores, and calculations around them.
package digest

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

// CappedPlanogramDigestStatus where a capped planogram digest is in its life cycle.
type CappedPlanogramDigestStatus string

const (
	CappedPlanogramDigestStatusProposed  CappedPlanogramDigestStatus = "proposed"
	CappedPlanogramDigestStatusApproved  CappedPlanogramDigestStatus = "approved"
	CappedPlanogramDigestStatusRejected  CappedPlanogramDigestStatus = "rejected"
	CappedPlanogramDigestStatusWithdrawn CappedPlanogramDigestStatus = "withdrawn"
)

// CappedPlanogramDigest is the record of a capped planogram digest and its current status.
type CappedPlanogramDigest struct {
	Code         string
	Label        string
	Name         string
	Amount       float64
	Reviewer     string
	Archived     bool
	LeadTimeDays int
	BasketSize   int
	FloorValue   float64
	Summary      string
	Checksum     string
	Status       CappedPlanogramDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPlanogramDigest) IsTerminal() bool {
	switch c.Status {
	case CappedPlanogramDigestStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedPlanogramDigest) CanMoveTo(next CappedPlanogramDigestStatus) bool {
	switch c.Status {
	case CappedPlanogramDigestStatusProposed:
		switch next {
		case CappedPlanogramDigestStatusApproved:
			return true
		}
		return false
	case CappedPlanogramDigestStatusApproved:
		switch next {
		case CappedPlanogramDigestStatusRejected:
			return true
		}
		return false
	case CappedPlanogramDigestStatusRejected:
		switch next {
		case CappedPlanogramDigestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPlanogramDigest) MoveTo(next CappedPlanogramDigestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped planogram digest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedPlanogramDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CappedPlanogramDigest) WeightedValue() float64 {
	return math.Round(float64(c.BasketSize)*float64(c.LeadTimeDays)*100) / 100
}

func (c *CappedPlanogramDigest) Copy() *CappedPlanogramDigest {
	return &CappedPlanogramDigest{
		Code:         c.Code,
		Label:        c.Label,
		Name:         c.Name,
		Amount:       c.Amount,
		Reviewer:     c.Reviewer,
		Archived:     c.Archived,
		LeadTimeDays: c.LeadTimeDays,
		BasketSize:   c.BasketSize,
		FloorValue:   c.FloorValue,
		Summary:      c.Summary,
		Checksum:     c.Checksum,
		Status:       c.Status,
	}
}

func (c *CappedPlanogramDigest) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedPlanogramDigest starts a capped planogram digest in status proposed.
func NewCappedPlanogramDigest(code string, label string) *CappedPlanogramDigest {
	return &CappedPlanogramDigest{
		Code:         code,
		Label:        label,
		Name:         "",
		Amount:       0.0,
		Reviewer:     "",
		Archived:     false,
		LeadTimeDays: 0,
		BasketSize:   0,
		FloorValue:   0.0,
		Summary:      "",
		Checksum:     "",
		Status:       CappedPlanogramDigestStatusProposed,
	}
}

// CappedPlanogramDigestRule is a rule a capped planogram digest must pass. Check returns its problems, or
// none.
type CappedPlanogramDigestRule interface {
	Check(item *CappedPlanogramDigest) []string
}

type CappedPlanogramDigestNameLengthRule struct {
	MaxLength int
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestNameLengthRule)(nil)

func (c *CappedPlanogramDigestNameLengthRule) Check(item *CappedPlanogramDigest) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPlanogramDigestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestLeadTimeDaysRangeRule)(nil)

func (c *CappedPlanogramDigestLeadTimeDaysRangeRule) Check(item *CappedPlanogramDigest) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

type CappedPlanogramDigestRequiredNameRule struct {
	Message string
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestRequiredNameRule)(nil)

func (c *CappedPlanogramDigestRequiredNameRule) Check(item *CappedPlanogramDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPlanogramDigestArchivedGuardRule struct {
	Limit float64
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestArchivedGuardRule)(nil)

func (c *CappedPlanogramDigestArchivedGuardRule) Check(item *CappedPlanogramDigest) []string {
	if item.Archived && item.Amount > c.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while archived", item.Amount, c.Limit)}
	}
	return []string{}
}

type CappedPlanogramDigestRequiredLabelRule struct {
	Message string
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestRequiredLabelRule)(nil)

func (c *CappedPlanogramDigestRequiredLabelRule) Check(item *CappedPlanogramDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPlanogramDigestAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CappedPlanogramDigestRule = (*CappedPlanogramDigestAmountRangeRule)(nil)

func (c *CappedPlanogramDigestAmountRangeRule) Check(item *CappedPlanogramDigest) []string {
	value := item.Amount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, c.Max))
	}
	return problems
}

// CappedPlanogramDigestValidator runs every rule of a capped planogram digest.
type CappedPlanogramDigestValidator struct {
	Rules []CappedPlanogramDigestRule
}

func (c *CappedPlanogramDigestValidator) Validate(item *CappedPlanogramDigest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedPlanogramDigestValidator) RequireValid(item *CappedPlanogramDigest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPlanogramDigestValidator) ValidateAll(items []*CappedPlanogramDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPlanogramDigestValidator() *CappedPlanogramDigestValidator {
	return &CappedPlanogramDigestValidator{
		Rules: []CappedPlanogramDigestRule{
			&CappedPlanogramDigestNameLengthRule{MaxLength: 1000},
			&CappedPlanogramDigestLeadTimeDaysRangeRule{Min: 32, Max: 80},
			&CappedPlanogramDigestRequiredNameRule{Message: "capped planogram digest needs a value"},
			&CappedPlanogramDigestArchivedGuardRule{Limit: 8.7},
			&CappedPlanogramDigestRequiredLabelRule{Message: "capped planogram digest needs a value"},
			&CappedPlanogramDigestAmountRangeRule{Min: 8.8, Max: 2421.8},
		},
	}
}

// CappedPlanogramDigestStore keeps capped planogram digests by code.
type CappedPlanogramDigestStore interface {
	Find(code string) (*CappedPlanogramDigest, bool)
	Save(item *CappedPlanogramDigest)
	Remove(code string) bool
	List() []*CappedPlanogramDigest
}

// MemoryCappedPlanogramDigestStore keeps records in memory, in the order they were first saved.
type MemoryCappedPlanogramDigestStore struct {
	Items map[string]*CappedPlanogramDigest
	Order []string
}

var _ CappedPlanogramDigestStore = (*MemoryCappedPlanogramDigestStore)(nil)

func (m *MemoryCappedPlanogramDigestStore) Find(code string) (*CappedPlanogramDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPlanogramDigestStore) Save(item *CappedPlanogramDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPlanogramDigestStore) Remove(code string) bool {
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

func (m *MemoryCappedPlanogramDigestStore) List() []*CappedPlanogramDigest {
	out := []*CappedPlanogramDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPlanogramDigestStore() CappedPlanogramDigestStore {
	return &MemoryCappedPlanogramDigestStore{Items: map[string]*CappedPlanogramDigest{}, Order: []string{}}
}

// CachedCappedPlanogramDigestStore serves reads from a short-lived cache in front of another store.
type CachedCappedPlanogramDigestStore struct {
	Inner  CappedPlanogramDigestStore
	Cache  *cache.TTLCache[*CappedPlanogramDigest]
	Hits   int
	Misses int
}

var _ CappedPlanogramDigestStore = (*CachedCappedPlanogramDigestStore)(nil)

func (c *CachedCappedPlanogramDigestStore) Find(code string) (*CappedPlanogramDigest, bool) {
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

func (c *CachedCappedPlanogramDigestStore) Save(item *CappedPlanogramDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPlanogramDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPlanogramDigestStore) List() []*CappedPlanogramDigest {
	return c.Inner.List()
}

func NewCachedCappedPlanogramDigestStore(inner CappedPlanogramDigestStore, ttl int, clockValue clock.Clock) CappedPlanogramDigestStore {
	return &CachedCappedPlanogramDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPlanogramDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPlanogramDigestQuery selects capped planogram digests. Empty fields match all.
type CappedPlanogramDigestQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CappedPlanogramDigestQuery) Matches(item *CappedPlanogramDigest) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPlanogramDigestQuery) Apply(items []*CappedPlanogramDigest) []*CappedPlanogramDigest {
	matched := collections.Filter(items, func(candidate *CappedPlanogramDigest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPlanogramDigests(store CappedPlanogramDigestStore, query *CappedPlanogramDigestQuery) []*CappedPlanogramDigest {
	return query.Apply(store.List())
}

// CappedPlanogramDigestWorkflow moves capped planogram digests through their life cycle and keeps a journal
// of what it did.
type CappedPlanogramDigestWorkflow struct {
	Store     CappedPlanogramDigestStore
	Validator *CappedPlanogramDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedPlanogramDigestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPlanogramDigestWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped planogram digest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPlanogramDigestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedPlanogramDigestWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped planogram digest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPlanogramDigestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedPlanogramDigestWorkflow) Audit(cutoff int) int {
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

func NewCappedPlanogramDigestWorkflow(store CappedPlanogramDigestStore, clockValue clock.Clock) *CappedPlanogramDigestWorkflow {
	return &CappedPlanogramDigestWorkflow{
		Store:     store,
		Validator: DefaultCappedPlanogramDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CappedPlanogramDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedPlanogramDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
