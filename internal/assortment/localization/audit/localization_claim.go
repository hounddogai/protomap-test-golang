package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationClaimStatus where a localization claim is in its life cycle.
type LocalizationClaimStatus string

const (
	LocalizationClaimStatusIdle     LocalizationClaimStatus = "idle"
	LocalizationClaimStatusWarming  LocalizationClaimStatus = "warming"
	LocalizationClaimStatusReady    LocalizationClaimStatus = "ready"
	LocalizationClaimStatusDraining LocalizationClaimStatus = "draining"
	LocalizationClaimStatusStopped  LocalizationClaimStatus = "stopped"
)

// LocalizationClaim is a localization claim. Its code is unique within a tenant.
type LocalizationClaim struct {
	Code         string
	Label        string
	ExternalRef  string
	ShelfCode    string
	ReorderPoint int
	Margin       float64
	Checksum     string
	Segment      string
	Capacity     int
	Status       LocalizationClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationClaim) IsTerminal() bool {
	switch l.Status {
	case LocalizationClaimStatusStopped:
		return true
	}
	return false
}

func (l *LocalizationClaim) CanMoveTo(next LocalizationClaimStatus) bool {
	switch l.Status {
	case LocalizationClaimStatusIdle:
		switch next {
		case LocalizationClaimStatusDraining, LocalizationClaimStatusStopped:
			return true
		}
		return false
	case LocalizationClaimStatusWarming:
		switch next {
		case LocalizationClaimStatusDraining:
			return true
		}
		return false
	case LocalizationClaimStatusReady:
		return next == LocalizationClaimStatusDraining
	case LocalizationClaimStatusDraining:
		switch next {
		case LocalizationClaimStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationClaim) MoveTo(next LocalizationClaimStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization claim %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *LocalizationClaim) ProjectedTotal() float64 {
	return math.Round((l.Margin+float64(l.Capacity))*100) / 100
}

func (l *LocalizationClaim) Copy() *LocalizationClaim {
	return &LocalizationClaim{
		Code:         l.Code,
		Label:        l.Label,
		ExternalRef:  l.ExternalRef,
		ShelfCode:    l.ShelfCode,
		ReorderPoint: l.ReorderPoint,
		Margin:       l.Margin,
		Checksum:     l.Checksum,
		Segment:      l.Segment,
		Capacity:     l.Capacity,
		Status:       l.Status,
	}
}

func (l *LocalizationClaim) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationClaim starts a localization claim in status idle.
func NewLocalizationClaim(code string, label string) *LocalizationClaim {
	return &LocalizationClaim{
		Code:         code,
		Label:        label,
		ExternalRef:  "",
		ShelfCode:    "",
		ReorderPoint: 0,
		Margin:       0.0,
		Checksum:     "",
		Segment:      "",
		Capacity:     0,
		Status:       LocalizationClaimStatusIdle,
	}
}

// LocalizationClaimRule is a rule a localization claim must pass. Check returns its problems, or none.
type LocalizationClaimRule interface {
	Check(item *LocalizationClaim) []string
}

type LocalizationClaimExternalRefLengthRule struct {
	MaxLength int
}

var _ LocalizationClaimRule = (*LocalizationClaimExternalRefLengthRule)(nil)

func (l *LocalizationClaimExternalRefLengthRule) Check(item *LocalizationClaim) []string {
	size := len(item.ExternalRef)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationClaimCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationClaimRule = (*LocalizationClaimCodeLengthRule)(nil)

func (l *LocalizationClaimCodeLengthRule) Check(item *LocalizationClaim) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationClaimRequiredCodeRule struct {
	Message string
}

var _ LocalizationClaimRule = (*LocalizationClaimRequiredCodeRule)(nil)

func (l *LocalizationClaimRequiredCodeRule) Check(item *LocalizationClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationClaimValidator runs every rule of a localization claim.
type LocalizationClaimValidator struct {
	Rules []LocalizationClaimRule
}

func (l *LocalizationClaimValidator) Validate(item *LocalizationClaim) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationClaimValidator) RequireValid(item *LocalizationClaim) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationClaimValidator) ValidateAll(items []*LocalizationClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationClaimValidator() *LocalizationClaimValidator {
	return &LocalizationClaimValidator{
		Rules: []LocalizationClaimRule{
			&LocalizationClaimExternalRefLengthRule{MaxLength: 3600},
			&LocalizationClaimCodeLengthRule{MaxLength: 16},
			&LocalizationClaimRequiredCodeRule{Message: "localization claim needs this field"},
		},
	}
}

// LocalizationClaimStore keeps localization claims by code.
type LocalizationClaimStore interface {
	Find(code string) (*LocalizationClaim, bool)
	Save(item *LocalizationClaim)
	Remove(code string) bool
	List() []*LocalizationClaim
}

// MemoryLocalizationClaimStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationClaimStore struct {
	Items map[string]*LocalizationClaim
	Order []string
}

var _ LocalizationClaimStore = (*MemoryLocalizationClaimStore)(nil)

func (m *MemoryLocalizationClaimStore) Find(code string) (*LocalizationClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationClaimStore) Save(item *LocalizationClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationClaimStore) Remove(code string) bool {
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

func (m *MemoryLocalizationClaimStore) List() []*LocalizationClaim {
	out := []*LocalizationClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationClaimStore() LocalizationClaimStore {
	return &MemoryLocalizationClaimStore{Items: map[string]*LocalizationClaim{}, Order: []string{}}
}

// CachedLocalizationClaimStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationClaimStore struct {
	Inner  LocalizationClaimStore
	Cache  *cache.TTLCache[*LocalizationClaim]
	Hits   int
	Misses int
}

var _ LocalizationClaimStore = (*CachedLocalizationClaimStore)(nil)

func (c *CachedLocalizationClaimStore) Find(code string) (*LocalizationClaim, bool) {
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

func (c *CachedLocalizationClaimStore) Save(item *LocalizationClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationClaimStore) List() []*LocalizationClaim {
	return c.Inner.List()
}

func NewCachedLocalizationClaimStore(inner LocalizationClaimStore, ttl int, clockValue clock.Clock) LocalizationClaimStore {
	return &CachedLocalizationClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationClaimQuery selects localization claims. Empty fields match all.
type LocalizationClaimQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *LocalizationClaimQuery) Matches(item *LocalizationClaim) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationClaimQuery) Apply(items []*LocalizationClaim) []*LocalizationClaim {
	matched := collections.Filter(items, func(candidate *LocalizationClaim) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationClaims(store LocalizationClaimStore, query *LocalizationClaimQuery) []*LocalizationClaim {
	return query.Apply(store.List())
}

// LocalizationClaimCoordinator moves localization claims through their life cycle and keeps a journal of what
// it did.
type LocalizationClaimCoordinator struct {
	Store     LocalizationClaimStore
	Validator *LocalizationClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LocalizationClaimCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationClaimCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization claim %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationClaimStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LocalizationClaimCoordinator) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization claim %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationClaimStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LocalizationClaimCoordinator) Audit(cutoff int) int {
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

func NewLocalizationClaimCoordinator(store LocalizationClaimStore, clockValue clock.Clock) *LocalizationClaimCoordinator {
	return &LocalizationClaimCoordinator{
		Store:     store,
		Validator: DefaultLocalizationClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeLocalizationClaim runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationClaim() int {
	policy := retry.DefaultPolicy("localization-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LocalizationClaimBudgetFit counts how many amounts fit in a budget of 78715.0, in order.
func LocalizationClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78715.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
