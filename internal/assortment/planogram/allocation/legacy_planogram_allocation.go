// Package allocation holds the legacy planogram allocation records of assortment's planogram work, and the
// rules, stores, and calculations around them.
package allocation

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

// LegacyPlanogramAllocationStatus where a legacy planogram allocation is in its life cycle.
type LegacyPlanogramAllocationStatus string

const (
	LegacyPlanogramAllocationStatusCreated   LegacyPlanogramAllocationStatus = "created"
	LegacyPlanogramAllocationStatusValidated LegacyPlanogramAllocationStatus = "validated"
	LegacyPlanogramAllocationStatusPublished LegacyPlanogramAllocationStatus = "published"
	LegacyPlanogramAllocationStatusRetired   LegacyPlanogramAllocationStatus = "retired"
)

// LegacyPlanogramAllocation is a legacy planogram allocation. Its code is unique within a tenant.
type LegacyPlanogramAllocation struct {
	Code            string
	Name            string
	WindowDays      int
	DurationMinutes int
	Channel         string
	Limit           int
	Status          LegacyPlanogramAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyPlanogramAllocation) IsTerminal() bool {
	switch l.Status {
	case LegacyPlanogramAllocationStatusRetired:
		return true
	}
	return false
}

func (l *LegacyPlanogramAllocation) CanMoveTo(next LegacyPlanogramAllocationStatus) bool {
	switch l.Status {
	case LegacyPlanogramAllocationStatusCreated:
		switch next {
		case LegacyPlanogramAllocationStatusPublished, LegacyPlanogramAllocationStatusRetired:
			return true
		}
		return false
	case LegacyPlanogramAllocationStatusValidated:
		return next == LegacyPlanogramAllocationStatusRetired
	case LegacyPlanogramAllocationStatusPublished:
		return next == LegacyPlanogramAllocationStatusRetired
	}
	return false
}

func (l *LegacyPlanogramAllocation) MoveTo(next LegacyPlanogramAllocationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy planogram allocation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyPlanogramAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LegacyPlanogramAllocation) EffectiveExposure() float64 {
	return math.Round((float64(l.Limit)+float64(l.DurationMinutes))*100) / 100
}

func (l *LegacyPlanogramAllocation) Copy() *LegacyPlanogramAllocation {
	return &LegacyPlanogramAllocation{
		Code:            l.Code,
		Name:            l.Name,
		WindowDays:      l.WindowDays,
		DurationMinutes: l.DurationMinutes,
		Channel:         l.Channel,
		Limit:           l.Limit,
		Status:          l.Status,
	}
}

func (l *LegacyPlanogramAllocation) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyPlanogramAllocation starts a legacy planogram allocation in status created.
func NewLegacyPlanogramAllocation(code string, name string) *LegacyPlanogramAllocation {
	return &LegacyPlanogramAllocation{
		Code:            code,
		Name:            name,
		WindowDays:      0,
		DurationMinutes: 0,
		Channel:         "",
		Limit:           0,
		Status:          LegacyPlanogramAllocationStatusCreated,
	}
}

// LegacyPlanogramAllocationRule is a rule a legacy planogram allocation must pass. Check returns its
// problems, or none.
type LegacyPlanogramAllocationRule interface {
	Check(item *LegacyPlanogramAllocation) []string
}

type LegacyPlanogramAllocationNameLengthRule struct {
	MaxLength int
}

var _ LegacyPlanogramAllocationRule = (*LegacyPlanogramAllocationNameLengthRule)(nil)

func (l *LegacyPlanogramAllocationNameLengthRule) Check(item *LegacyPlanogramAllocation) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPlanogramAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyPlanogramAllocationRule = (*LegacyPlanogramAllocationAllowedCodeRule)(nil)

func (l *LegacyPlanogramAllocationAllowedCodeRule) Check(item *LegacyPlanogramAllocation) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type LegacyPlanogramAllocationCodeLengthRule struct {
	MaxLength int
}

var _ LegacyPlanogramAllocationRule = (*LegacyPlanogramAllocationCodeLengthRule)(nil)

func (l *LegacyPlanogramAllocationCodeLengthRule) Check(item *LegacyPlanogramAllocation) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPlanogramAllocationRequiredCodeRule struct {
	Message string
}

var _ LegacyPlanogramAllocationRule = (*LegacyPlanogramAllocationRequiredCodeRule)(nil)

func (l *LegacyPlanogramAllocationRequiredCodeRule) Check(item *LegacyPlanogramAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyPlanogramAllocationValidator runs every rule of a legacy planogram allocation.
type LegacyPlanogramAllocationValidator struct {
	Rules []LegacyPlanogramAllocationRule
}

func (l *LegacyPlanogramAllocationValidator) Validate(item *LegacyPlanogramAllocation) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyPlanogramAllocationValidator) RequireValid(item *LegacyPlanogramAllocation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyPlanogramAllocationValidator) ValidateAll(items []*LegacyPlanogramAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyPlanogramAllocationValidator() *LegacyPlanogramAllocationValidator {
	return &LegacyPlanogramAllocationValidator{
		Rules: []LegacyPlanogramAllocationRule{
			&LegacyPlanogramAllocationNameLengthRule{MaxLength: 3600},
			&LegacyPlanogramAllocationAllowedCodeRule{Allowed: []string{}},
			&LegacyPlanogramAllocationCodeLengthRule{MaxLength: 120},
			&LegacyPlanogramAllocationRequiredCodeRule{Message: "legacy planogram allocation needs a value"},
		},
	}
}

// LegacyPlanogramAllocationStore keeps legacy planogram allocations by code.
type LegacyPlanogramAllocationStore interface {
	Find(code string) (*LegacyPlanogramAllocation, bool)
	Save(item *LegacyPlanogramAllocation)
	Remove(code string) bool
	List() []*LegacyPlanogramAllocation
}

// MemoryLegacyPlanogramAllocationStore keeps records in memory, in the order they were first saved.
type MemoryLegacyPlanogramAllocationStore struct {
	Items map[string]*LegacyPlanogramAllocation
	Order []string
}

var _ LegacyPlanogramAllocationStore = (*MemoryLegacyPlanogramAllocationStore)(nil)

func (m *MemoryLegacyPlanogramAllocationStore) Find(code string) (*LegacyPlanogramAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyPlanogramAllocationStore) Save(item *LegacyPlanogramAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyPlanogramAllocationStore) Remove(code string) bool {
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

func (m *MemoryLegacyPlanogramAllocationStore) List() []*LegacyPlanogramAllocation {
	out := []*LegacyPlanogramAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyPlanogramAllocationStore() LegacyPlanogramAllocationStore {
	return &MemoryLegacyPlanogramAllocationStore{
		Items: map[string]*LegacyPlanogramAllocation{},
		Order: []string{},
	}
}

// CachedLegacyPlanogramAllocationStore serves reads from a short-lived cache in front of another store.
type CachedLegacyPlanogramAllocationStore struct {
	Inner  LegacyPlanogramAllocationStore
	Cache  *cache.TTLCache[*LegacyPlanogramAllocation]
	Hits   int
	Misses int
}

var _ LegacyPlanogramAllocationStore = (*CachedLegacyPlanogramAllocationStore)(nil)

func (c *CachedLegacyPlanogramAllocationStore) Find(code string) (*LegacyPlanogramAllocation, bool) {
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

func (c *CachedLegacyPlanogramAllocationStore) Save(item *LegacyPlanogramAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyPlanogramAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyPlanogramAllocationStore) List() []*LegacyPlanogramAllocation {
	return c.Inner.List()
}

func NewCachedLegacyPlanogramAllocationStore(inner LegacyPlanogramAllocationStore, ttl int, clockValue clock.Clock) LegacyPlanogramAllocationStore {
	return &CachedLegacyPlanogramAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyPlanogramAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyPlanogramAllocationQuery selects legacy planogram allocations. Empty fields match all.
type LegacyPlanogramAllocationQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (l *LegacyPlanogramAllocationQuery) Matches(item *LegacyPlanogramAllocation) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.WindowDays < l.MinWindowDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyPlanogramAllocationQuery) Apply(items []*LegacyPlanogramAllocation) []*LegacyPlanogramAllocation {
	matched := collections.Filter(items, func(candidate *LegacyPlanogramAllocation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyPlanogramAllocations(store LegacyPlanogramAllocationStore, query *LegacyPlanogramAllocationQuery) []*LegacyPlanogramAllocation {
	return query.Apply(store.List())
}

// LegacyPlanogramAllocationDesk moves legacy planogram allocations through their life cycle and keeps a
// journal of what it did.
type LegacyPlanogramAllocationDesk struct {
	Store     LegacyPlanogramAllocationStore
	Validator *LegacyPlanogramAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyPlanogramAllocationDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyPlanogramAllocationDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy planogram allocation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyPlanogramAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LegacyPlanogramAllocationDesk) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy planogram allocation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyPlanogramAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LegacyPlanogramAllocationDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLegacyPlanogramAllocationDesk(store LegacyPlanogramAllocationStore, clockValue clock.Clock) *LegacyPlanogramAllocationDesk {
	return &LegacyPlanogramAllocationDesk{
		Store:     store,
		Validator: DefaultLegacyPlanogramAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeLegacyPlanogramAllocationCode puts a legacy planogram allocation code in its canonical LPA- form.
func NormalizeLegacyPlanogramAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPA-") {
		return clean
	}
	return fmt.Sprintf("LPA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLegacyPlanogramAllocation runs the default retry policy against a probe that succeeds late.
func ProbeLegacyPlanogramAllocation() int {
	policy := retry.DefaultPolicy("legacy-planogram-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyPlanogramAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
