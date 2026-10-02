package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideTargetStatus where a curbside target is in its life cycle.
type CurbsideTargetStatus string

const (
	CurbsideTargetStatusOpen     CurbsideTargetStatus = "open"
	CurbsideTargetStatusInReview CurbsideTargetStatus = "in_review"
	CurbsideTargetStatusResolved CurbsideTargetStatus = "resolved"
	CurbsideTargetStatusReopened CurbsideTargetStatus = "reopened"
	CurbsideTargetStatusArchived CurbsideTargetStatus = "archived"
)

// CurbsideTarget is the record of a curbside target and its current status.
type CurbsideTarget struct {
	Code       string
	Label      string
	OwnerID    string
	Currency   string
	ShelfCode  string
	Region     string
	MarginRate float64
	Country    string
	Discount   float64
	Ceiling    float64
	Timezone   string
	Status     CurbsideTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideTarget) IsTerminal() bool {
	switch c.Status {
	case CurbsideTargetStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideTarget) CanMoveTo(next CurbsideTargetStatus) bool {
	switch c.Status {
	case CurbsideTargetStatusOpen:
		switch next {
		case CurbsideTargetStatusReopened, CurbsideTargetStatusArchived:
			return true
		}
		return false
	case CurbsideTargetStatusInReview:
		return next == CurbsideTargetStatusReopened || next == CurbsideTargetStatusArchived
	case CurbsideTargetStatusResolved:
		return next == CurbsideTargetStatusReopened || next == CurbsideTargetStatusArchived
	case CurbsideTargetStatusReopened:
		switch next {
		case CurbsideTargetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideTarget) MoveTo(next CurbsideTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideTarget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CurbsideTarget) AdjustedExposure() float64 {
	return math.Round((c.Ceiling-c.MarginRate)*100) / 100
}

func (c *CurbsideTarget) Copy() *CurbsideTarget {
	return &CurbsideTarget{
		Code:       c.Code,
		Label:      c.Label,
		OwnerID:    c.OwnerID,
		Currency:   c.Currency,
		ShelfCode:  c.ShelfCode,
		Region:     c.Region,
		MarginRate: c.MarginRate,
		Country:    c.Country,
		Discount:   c.Discount,
		Ceiling:    c.Ceiling,
		Timezone:   c.Timezone,
		Status:     c.Status,
	}
}

func (c *CurbsideTarget) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCurbsideTarget starts a curbside target in status open.
func NewCurbsideTarget(code string, label string) *CurbsideTarget {
	return &CurbsideTarget{
		Code:       code,
		Label:      label,
		OwnerID:    "",
		Currency:   "",
		ShelfCode:  "",
		Region:     "",
		MarginRate: 0.0,
		Country:    "",
		Discount:   0.0,
		Ceiling:    0.0,
		Timezone:   "",
		Status:     CurbsideTargetStatusOpen,
	}
}

// CurbsideTargetRule is a rule a curbside target must pass. Check returns its problems, or none.
type CurbsideTargetRule interface {
	Check(item *CurbsideTarget) []string
}

type CurbsideTargetMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideTargetRule = (*CurbsideTargetMarginRateRangeRule)(nil)

func (c *CurbsideTargetMarginRateRangeRule) Check(item *CurbsideTarget) []string {
	value := item.MarginRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideTargetRequiredLabelRule struct {
	Message string
}

var _ CurbsideTargetRule = (*CurbsideTargetRequiredLabelRule)(nil)

func (c *CurbsideTargetRequiredLabelRule) Check(item *CurbsideTarget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideTargetOwnerIDLengthRule struct {
	MaxLength int
}

var _ CurbsideTargetRule = (*CurbsideTargetOwnerIDLengthRule)(nil)

func (c *CurbsideTargetOwnerIDLengthRule) Check(item *CurbsideTarget) []string {
	size := len(item.OwnerID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideTargetCurrencyLengthRule struct {
	MaxLength int
}

var _ CurbsideTargetRule = (*CurbsideTargetCurrencyLengthRule)(nil)

func (c *CurbsideTargetCurrencyLengthRule) Check(item *CurbsideTarget) []string {
	size := len(item.Currency)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideTargetValidator runs every rule of a curbside target.
type CurbsideTargetValidator struct {
	Rules []CurbsideTargetRule
}

func (c *CurbsideTargetValidator) Validate(item *CurbsideTarget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideTargetValidator) RequireValid(item *CurbsideTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideTargetValidator) ValidateAll(items []*CurbsideTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideTargetValidator() *CurbsideTargetValidator {
	return &CurbsideTargetValidator{
		Rules: []CurbsideTargetRule{
			&CurbsideTargetMarginRateRangeRule{Min: 2.2, Max: 1461.1},
			&CurbsideTargetRequiredLabelRule{Message: "curbside target needs a value"},
			&CurbsideTargetOwnerIDLengthRule{MaxLength: 32},
			&CurbsideTargetCurrencyLengthRule{MaxLength: 255},
		},
	}
}

// CurbsideTargetStore keeps curbside targets by code.
type CurbsideTargetStore interface {
	Find(code string) (*CurbsideTarget, bool)
	Save(item *CurbsideTarget)
	Remove(code string) bool
	List() []*CurbsideTarget
}

// MemoryCurbsideTargetStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideTargetStore struct {
	Items map[string]*CurbsideTarget
	Order []string
}

var _ CurbsideTargetStore = (*MemoryCurbsideTargetStore)(nil)

func (m *MemoryCurbsideTargetStore) Find(code string) (*CurbsideTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideTargetStore) Save(item *CurbsideTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideTargetStore) Remove(code string) bool {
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

func (m *MemoryCurbsideTargetStore) List() []*CurbsideTarget {
	out := []*CurbsideTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideTargetStore() CurbsideTargetStore {
	return &MemoryCurbsideTargetStore{Items: map[string]*CurbsideTarget{}, Order: []string{}}
}

// CachedCurbsideTargetStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideTargetStore struct {
	Inner  CurbsideTargetStore
	Cache  *cache.TTLCache[*CurbsideTarget]
	Hits   int
	Misses int
}

var _ CurbsideTargetStore = (*CachedCurbsideTargetStore)(nil)

func (c *CachedCurbsideTargetStore) Find(code string) (*CurbsideTarget, bool) {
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

func (c *CachedCurbsideTargetStore) Save(item *CurbsideTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideTargetStore) List() []*CurbsideTarget {
	return c.Inner.List()
}

func NewCachedCurbsideTargetStore(inner CurbsideTargetStore, ttl int, clockValue clock.Clock) CurbsideTargetStore {
	return &CachedCurbsideTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideTargetQuery selects curbside targets. Empty fields match all.
type CurbsideTargetQuery struct {
	Region     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (c *CurbsideTargetQuery) Matches(item *CurbsideTarget) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Ceiling < c.MinCeiling {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideTargetQuery) Apply(items []*CurbsideTarget) []*CurbsideTarget {
	matched := collections.Filter(items, func(candidate *CurbsideTarget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideTargets(store CurbsideTargetStore, query *CurbsideTargetQuery) []*CurbsideTarget {
	return query.Apply(store.List())
}

// CurbsideTargetManager moves curbside targets through their life cycle and keeps a journal of what it did.
type CurbsideTargetManager struct {
	Store     CurbsideTargetStore
	Validator *CurbsideTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideTargetManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideTargetManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside target %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideTargetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CurbsideTargetManager) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside target %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideTargetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CurbsideTargetManager) Scan(cutoff int) int {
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

func NewCurbsideTargetManager(store CurbsideTargetStore, clockValue clock.Clock) *CurbsideTargetManager {
	return &CurbsideTargetManager{
		Store:     store,
		Validator: DefaultCurbsideTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeCurbsideTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyCurbsideTarget names the band a curbside target score falls in.
func ClassifyCurbsideTarget(score float64) string {
	if score < 47.6 {
		return "watch"
	}
	if score < 64.9 {
		return "ok"
	}
	if score < 79.1 {
		return "low"
	}
	if score < 95.1 {
		return "medium"
	}
	return "critical"
}
