// Package threshold holds the commission threshold records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package threshold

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

// CommissionThresholdStatus where a commission threshold is in its life cycle.
type CommissionThresholdStatus string

const (
	CommissionThresholdStatusNew     CommissionThresholdStatus = "new"
	CommissionThresholdStatusQueued  CommissionThresholdStatus = "queued"
	CommissionThresholdStatusRunning CommissionThresholdStatus = "running"
	CommissionThresholdStatusDone    CommissionThresholdStatus = "done"
	CommissionThresholdStatusFailed  CommissionThresholdStatus = "failed"
)

// CommissionThreshold is the record of a commission threshold and its current status.
type CommissionThreshold struct {
	Code     string
	Title    string
	Unit     string
	Label    string
	Ceiling  float64
	Checksum string
	Locale   string
	Phone    string
	Status   CommissionThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionThreshold) IsTerminal() bool {
	switch c.Status {
	case CommissionThresholdStatusFailed:
		return true
	}
	return false
}

func (c *CommissionThreshold) CanMoveTo(next CommissionThresholdStatus) bool {
	switch c.Status {
	case CommissionThresholdStatusNew:
		switch next {
		case CommissionThresholdStatusRunning:
			return true
		}
		return false
	case CommissionThresholdStatusQueued:
		switch next {
		case CommissionThresholdStatusFailed:
			return true
		}
		return false
	case CommissionThresholdStatusRunning:
		switch next {
		case CommissionThresholdStatusFailed:
			return true
		}
		return false
	case CommissionThresholdStatusDone:
		switch next {
		case CommissionThresholdStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionThreshold) MoveTo(next CommissionThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CommissionThreshold) MeasuredValue() float64 {
	return c.Ceiling
}

func (c *CommissionThreshold) Copy() *CommissionThreshold {
	return &CommissionThreshold{
		Code:     c.Code,
		Title:    c.Title,
		Unit:     c.Unit,
		Label:    c.Label,
		Ceiling:  c.Ceiling,
		Checksum: c.Checksum,
		Locale:   c.Locale,
		Phone:    c.Phone,
		Status:   c.Status,
	}
}

func (c *CommissionThreshold) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCommissionThreshold starts a commission threshold in status new.
func NewCommissionThreshold(code string, title string) *CommissionThreshold {
	return &CommissionThreshold{
		Code:     code,
		Title:    title,
		Unit:     "",
		Label:    "",
		Ceiling:  0.0,
		Checksum: "",
		Locale:   "",
		Phone:    "",
		Status:   CommissionThresholdStatusNew,
	}
}

// CommissionThresholdRule is a rule a commission threshold must pass. Check returns its problems, or none.
type CommissionThresholdRule interface {
	Check(item *CommissionThreshold) []string
}

type CommissionThresholdTitleLengthRule struct {
	MaxLength int
}

var _ CommissionThresholdRule = (*CommissionThresholdTitleLengthRule)(nil)

func (c *CommissionThresholdTitleLengthRule) Check(item *CommissionThreshold) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionThresholdRequiredCodeRule struct {
	Message string
}

var _ CommissionThresholdRule = (*CommissionThresholdRequiredCodeRule)(nil)

func (c *CommissionThresholdRequiredCodeRule) Check(item *CommissionThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionThresholdAllowedTitleRule struct {
	Allowed []string
}

var _ CommissionThresholdRule = (*CommissionThresholdAllowedTitleRule)(nil)

func (c *CommissionThresholdAllowedTitleRule) Check(item *CommissionThreshold) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

// CommissionThresholdValidator runs every rule of a commission threshold.
type CommissionThresholdValidator struct {
	Rules []CommissionThresholdRule
}

func (c *CommissionThresholdValidator) Validate(item *CommissionThreshold) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionThresholdValidator) RequireValid(item *CommissionThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionThresholdValidator) ValidateAll(items []*CommissionThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionThresholdValidator() *CommissionThresholdValidator {
	return &CommissionThresholdValidator{
		Rules: []CommissionThresholdRule{
			&CommissionThresholdTitleLengthRule{MaxLength: 80},
			&CommissionThresholdRequiredCodeRule{Message: "commission threshold needs this field"},
			&CommissionThresholdAllowedTitleRule{Allowed: []string{}},
		},
	}
}

// CommissionThresholdStore keeps commission thresholds by code.
type CommissionThresholdStore interface {
	Find(code string) (*CommissionThreshold, bool)
	Save(item *CommissionThreshold)
	Remove(code string) bool
	List() []*CommissionThreshold
}

// MemoryCommissionThresholdStore keeps records in memory, in the order they were first saved.
type MemoryCommissionThresholdStore struct {
	Items map[string]*CommissionThreshold
	Order []string
}

var _ CommissionThresholdStore = (*MemoryCommissionThresholdStore)(nil)

func (m *MemoryCommissionThresholdStore) Find(code string) (*CommissionThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionThresholdStore) Save(item *CommissionThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionThresholdStore) Remove(code string) bool {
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

func (m *MemoryCommissionThresholdStore) List() []*CommissionThreshold {
	out := []*CommissionThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionThresholdStore() CommissionThresholdStore {
	return &MemoryCommissionThresholdStore{Items: map[string]*CommissionThreshold{}, Order: []string{}}
}

// CachedCommissionThresholdStore serves reads from a short-lived cache in front of another store.
type CachedCommissionThresholdStore struct {
	Inner  CommissionThresholdStore
	Cache  *cache.TTLCache[*CommissionThreshold]
	Hits   int
	Misses int
}

var _ CommissionThresholdStore = (*CachedCommissionThresholdStore)(nil)

func (c *CachedCommissionThresholdStore) Find(code string) (*CommissionThreshold, bool) {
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

func (c *CachedCommissionThresholdStore) Save(item *CommissionThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionThresholdStore) List() []*CommissionThreshold {
	return c.Inner.List()
}

func NewCachedCommissionThresholdStore(inner CommissionThresholdStore, ttl int, clockValue clock.Clock) CommissionThresholdStore {
	return &CachedCommissionThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionThresholdQuery selects commission thresholds. Empty fields match all.
type CommissionThresholdQuery struct {
	Unit       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (c *CommissionThresholdQuery) Matches(item *CommissionThreshold) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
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

func (c *CommissionThresholdQuery) Apply(items []*CommissionThreshold) []*CommissionThreshold {
	matched := collections.Filter(items, func(candidate *CommissionThreshold) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionThresholds(store CommissionThresholdStore, query *CommissionThresholdQuery) []*CommissionThreshold {
	return query.Apply(store.List())
}

// CommissionThresholdManager moves commission thresholds through their life cycle and keeps a journal of what
// it did.
type CommissionThresholdManager struct {
	Store     CommissionThresholdStore
	Validator *CommissionThresholdValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionThresholdManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionThresholdManager) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission threshold %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CommissionThresholdManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission threshold %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CommissionThresholdManager) Sweep(cutoff int) int {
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

func NewCommissionThresholdManager(store CommissionThresholdStore, clockValue clock.Clock) *CommissionThresholdManager {
	return &CommissionThresholdManager{
		Store:     store,
		Validator: DefaultCommissionThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CommissionThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func CommissionThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
