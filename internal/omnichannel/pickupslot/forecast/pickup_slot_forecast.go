// Package forecast holds the pickup slot forecast records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package forecast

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

// PickupSlotForecastStatus where a pickup slot forecast is in its life cycle.
type PickupSlotForecastStatus string

const (
	PickupSlotForecastStatusDraft     PickupSlotForecastStatus = "draft"
	PickupSlotForecastStatusPending   PickupSlotForecastStatus = "pending"
	PickupSlotForecastStatusActive    PickupSlotForecastStatus = "active"
	PickupSlotForecastStatusSuspended PickupSlotForecastStatus = "suspended"
	PickupSlotForecastStatusClosed    PickupSlotForecastStatus = "closed"
)

// PickupSlotForecast is a pickup slot forecast as the pickup slot team keeps it.
type PickupSlotForecast struct {
	Code      string
	Title     string
	Approved  bool
	Revision  int
	Maximum   float64
	GraceDays int
	Status    PickupSlotForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotForecast) IsTerminal() bool {
	switch p.Status {
	case PickupSlotForecastStatusClosed:
		return true
	}
	return false
}

func (p *PickupSlotForecast) CanMoveTo(next PickupSlotForecastStatus) bool {
	switch p.Status {
	case PickupSlotForecastStatusDraft:
		return next == PickupSlotForecastStatusActive || next == PickupSlotForecastStatusSuspended
	case PickupSlotForecastStatusPending:
		return next == PickupSlotForecastStatusSuspended
	case PickupSlotForecastStatusActive:
		return next == PickupSlotForecastStatusSuspended || next == PickupSlotForecastStatusClosed
	case PickupSlotForecastStatusSuspended:
		switch next {
		case PickupSlotForecastStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotForecast) MoveTo(next PickupSlotForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PickupSlotForecast) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PickupSlotForecast) EffectiveLoad() float64 {
	return math.Round(float64(p.GraceDays)*p.Maximum*100) / 100
}

func (p *PickupSlotForecast) Copy() *PickupSlotForecast {
	return &PickupSlotForecast{
		Code:      p.Code,
		Title:     p.Title,
		Approved:  p.Approved,
		Revision:  p.Revision,
		Maximum:   p.Maximum,
		GraceDays: p.GraceDays,
		Status:    p.Status,
	}
}

func (p *PickupSlotForecast) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPickupSlotForecast starts a pickup slot forecast in status draft.
func NewPickupSlotForecast(code string, title string) *PickupSlotForecast {
	return &PickupSlotForecast{
		Code:      code,
		Title:     title,
		Approved:  false,
		Revision:  0,
		Maximum:   0.0,
		GraceDays: 0,
		Status:    PickupSlotForecastStatusDraft,
	}
}

// PickupSlotForecastRule is a rule a pickup slot forecast must pass. Check returns its problems, or none.
type PickupSlotForecastRule interface {
	Check(item *PickupSlotForecast) []string
}

type PickupSlotForecastRequiredCodeRule struct {
	Message string
}

var _ PickupSlotForecastRule = (*PickupSlotForecastRequiredCodeRule)(nil)

func (p *PickupSlotForecastRequiredCodeRule) Check(item *PickupSlotForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotForecastAllowedTitleRule struct {
	Allowed []string
}

var _ PickupSlotForecastRule = (*PickupSlotForecastAllowedTitleRule)(nil)

func (p *PickupSlotForecastAllowedTitleRule) Check(item *PickupSlotForecast) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type PickupSlotForecastApprovedGuardRule struct {
	Limit int
}

var _ PickupSlotForecastRule = (*PickupSlotForecastApprovedGuardRule)(nil)

func (p *PickupSlotForecastApprovedGuardRule) Check(item *PickupSlotForecast) []string {
	if item.Approved && item.Revision > p.Limit {
		return []string{fmt.Sprintf("revision %v exceeds %v while approved", item.Revision, p.Limit)}
	}
	return []string{}
}

// PickupSlotForecastValidator runs every rule of a pickup slot forecast.
type PickupSlotForecastValidator struct {
	Rules []PickupSlotForecastRule
}

func (p *PickupSlotForecastValidator) Validate(item *PickupSlotForecast) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotForecastValidator) RequireValid(item *PickupSlotForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotForecastValidator) ValidateAll(items []*PickupSlotForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotForecastValidator() *PickupSlotForecastValidator {
	return &PickupSlotForecastValidator{
		Rules: []PickupSlotForecastRule{
			&PickupSlotForecastRequiredCodeRule{Message: "pickup slot forecast needs this field"},
			&PickupSlotForecastAllowedTitleRule{Allowed: []string{}},
			&PickupSlotForecastApprovedGuardRule{Limit: 3600},
		},
	}
}

// PickupSlotForecastStore keeps pickup slot forecasts by code.
type PickupSlotForecastStore interface {
	Find(code string) (*PickupSlotForecast, bool)
	Save(item *PickupSlotForecast)
	Remove(code string) bool
	List() []*PickupSlotForecast
}

// MemoryPickupSlotForecastStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotForecastStore struct {
	Items map[string]*PickupSlotForecast
	Order []string
}

var _ PickupSlotForecastStore = (*MemoryPickupSlotForecastStore)(nil)

func (m *MemoryPickupSlotForecastStore) Find(code string) (*PickupSlotForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotForecastStore) Save(item *PickupSlotForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotForecastStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotForecastStore) List() []*PickupSlotForecast {
	out := []*PickupSlotForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotForecastStore() PickupSlotForecastStore {
	return &MemoryPickupSlotForecastStore{Items: map[string]*PickupSlotForecast{}, Order: []string{}}
}

// CachedPickupSlotForecastStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotForecastStore struct {
	Inner  PickupSlotForecastStore
	Cache  *cache.TTLCache[*PickupSlotForecast]
	Hits   int
	Misses int
}

var _ PickupSlotForecastStore = (*CachedPickupSlotForecastStore)(nil)

func (c *CachedPickupSlotForecastStore) Find(code string) (*PickupSlotForecast, bool) {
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

func (c *CachedPickupSlotForecastStore) Save(item *PickupSlotForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotForecastStore) List() []*PickupSlotForecast {
	return c.Inner.List()
}

func NewCachedPickupSlotForecastStore(inner PickupSlotForecastStore, ttl int, clockValue clock.Clock) PickupSlotForecastStore {
	return &CachedPickupSlotForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotForecastQuery selects pickup slot forecasts. Empty fields match all.
type PickupSlotForecastQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (p *PickupSlotForecastQuery) Matches(item *PickupSlotForecast) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Revision < p.MinRevision {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotForecastQuery) Apply(items []*PickupSlotForecast) []*PickupSlotForecast {
	matched := collections.Filter(items, func(candidate *PickupSlotForecast) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotForecasts(store PickupSlotForecastStore, query *PickupSlotForecastQuery) []*PickupSlotForecast {
	return query.Apply(store.List())
}

// NormalizePickupSlotForecastCode puts a pickup slot forecast code in its canonical PSF- form.
func NormalizePickupSlotForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSF-") {
		return clean
	}
	return fmt.Sprintf("PSF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PickupSlotForecastBudgetFit counts how many amounts fit in a budget of 43329.0, in order.
func PickupSlotForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43329.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
