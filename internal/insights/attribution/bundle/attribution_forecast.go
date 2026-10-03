package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionForecastStatus where a attribution forecast is in its life cycle.
type AttributionForecastStatus string

const (
	AttributionForecastStatusDraft     AttributionForecastStatus = "draft"
	AttributionForecastStatusPending   AttributionForecastStatus = "pending"
	AttributionForecastStatusActive    AttributionForecastStatus = "active"
	AttributionForecastStatusSuspended AttributionForecastStatus = "suspended"
	AttributionForecastStatusClosed    AttributionForecastStatus = "closed"
)

// AttributionForecast is a attribution forecast. Its code is unique within a tenant.
type AttributionForecast struct {
	Code     string
	Title    string
	Source   string
	StartsAt int
	Summary  string
	Status   AttributionForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionForecast) IsTerminal() bool {
	switch a.Status {
	case AttributionForecastStatusClosed:
		return true
	}
	return false
}

func (a *AttributionForecast) CanMoveTo(next AttributionForecastStatus) bool {
	switch a.Status {
	case AttributionForecastStatusDraft:
		switch next {
		case AttributionForecastStatusPending, AttributionForecastStatusSuspended:
			return true
		}
		return false
	case AttributionForecastStatusPending:
		switch next {
		case AttributionForecastStatusSuspended:
			return true
		}
		return false
	case AttributionForecastStatusActive:
		return next == AttributionForecastStatusClosed
	case AttributionForecastStatusSuspended:
		return next == AttributionForecastStatusClosed
	}
	return false
}

func (a *AttributionForecast) MoveTo(next AttributionForecastStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution forecast %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.StartsAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionForecast) Label() string {
	return fmt.Sprintf("%v %v", "attribution forecast", a.Code)
}

func (a *AttributionForecast) MeasuredValue() float64 {
	return float64(a.StartsAt)
}

func (a *AttributionForecast) Copy() *AttributionForecast {
	return &AttributionForecast{
		Code:     a.Code,
		Title:    a.Title,
		Source:   a.Source,
		StartsAt: a.StartsAt,
		Summary:  a.Summary,
		Status:   a.Status,
	}
}

func (a *AttributionForecast) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAttributionForecast starts a attribution forecast in status draft.
func NewAttributionForecast(code string, title string) *AttributionForecast {
	return &AttributionForecast{
		Code:     code,
		Title:    title,
		Source:   "",
		StartsAt: 0,
		Summary:  "",
		Status:   AttributionForecastStatusDraft,
	}
}

// AttributionForecastRule is a rule a attribution forecast must pass. Check returns its problems, or none.
type AttributionForecastRule interface {
	Check(item *AttributionForecast) []string
}

type AttributionForecastStartsAtRangeRule struct {
	Min int
	Max int
}

var _ AttributionForecastRule = (*AttributionForecastStartsAtRangeRule)(nil)

func (a *AttributionForecastStartsAtRangeRule) Check(item *AttributionForecast) []string {
	value := item.StartsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionForecastSummaryLengthRule struct {
	MaxLength int
}

var _ AttributionForecastRule = (*AttributionForecastSummaryLengthRule)(nil)

func (a *AttributionForecastSummaryLengthRule) Check(item *AttributionForecast) []string {
	size := len(item.Summary)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionForecastSourceLengthRule struct {
	MaxLength int
}

var _ AttributionForecastRule = (*AttributionForecastSourceLengthRule)(nil)

func (a *AttributionForecastSourceLengthRule) Check(item *AttributionForecast) []string {
	size := len(item.Source)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AttributionForecastValidator runs every rule of a attribution forecast.
type AttributionForecastValidator struct {
	Rules []AttributionForecastRule
}

func (a *AttributionForecastValidator) Validate(item *AttributionForecast) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionForecastValidator) RequireValid(item *AttributionForecast) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionForecastValidator) ValidateAll(items []*AttributionForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionForecastValidator() *AttributionForecastValidator {
	return &AttributionForecastValidator{
		Rules: []AttributionForecastRule{
			&AttributionForecastStartsAtRangeRule{Min: 120, Max: 3600},
			&AttributionForecastSummaryLengthRule{MaxLength: 86400},
			&AttributionForecastSourceLengthRule{MaxLength: 3600},
		},
	}
}

// AttributionForecastStore keeps attribution forecasts by code.
type AttributionForecastStore interface {
	Find(code string) (*AttributionForecast, bool)
	Save(item *AttributionForecast)
	Remove(code string) bool
	List() []*AttributionForecast
}

// MemoryAttributionForecastStore keeps records in memory, in the order they were first saved.
type MemoryAttributionForecastStore struct {
	Items map[string]*AttributionForecast
	Order []string
}

var _ AttributionForecastStore = (*MemoryAttributionForecastStore)(nil)

func (m *MemoryAttributionForecastStore) Find(code string) (*AttributionForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionForecastStore) Save(item *AttributionForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionForecastStore) Remove(code string) bool {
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

func (m *MemoryAttributionForecastStore) List() []*AttributionForecast {
	out := []*AttributionForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionForecastStore() AttributionForecastStore {
	return &MemoryAttributionForecastStore{Items: map[string]*AttributionForecast{}, Order: []string{}}
}

// CachedAttributionForecastStore serves reads from a short-lived cache in front of another store.
type CachedAttributionForecastStore struct {
	Inner  AttributionForecastStore
	Cache  *cache.TTLCache[*AttributionForecast]
	Hits   int
	Misses int
}

var _ AttributionForecastStore = (*CachedAttributionForecastStore)(nil)

func (c *CachedAttributionForecastStore) Find(code string) (*AttributionForecast, bool) {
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

func (c *CachedAttributionForecastStore) Save(item *AttributionForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionForecastStore) List() []*AttributionForecast {
	return c.Inner.List()
}

func NewCachedAttributionForecastStore(inner AttributionForecastStore, ttl int, clockValue clock.Clock) AttributionForecastStore {
	return &CachedAttributionForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionForecastQuery selects attribution forecasts. Empty fields match all.
type AttributionForecastQuery struct {
	Source      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (a *AttributionForecastQuery) Matches(item *AttributionForecast) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.StartsAt < a.MinStartsAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionForecastQuery) Apply(items []*AttributionForecast) []*AttributionForecast {
	matched := collections.Filter(items, func(candidate *AttributionForecast) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionForecasts(store AttributionForecastStore, query *AttributionForecastQuery) []*AttributionForecast {
	return query.Apply(store.List())
}

// AttributionForecastManager moves attribution forecasts through their life cycle and keeps a journal of what
// it did.
type AttributionForecastManager struct {
	Store     AttributionForecastStore
	Validator *AttributionForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AttributionForecastManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionForecastManager) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution forecast %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionForecastStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AttributionForecastManager) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution forecast %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionForecastStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AttributionForecastManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionForecastManager(store AttributionForecastStore, clockValue clock.Clock) *AttributionForecastManager {
	return &AttributionForecastManager{
		Store:     store,
		Validator: DefaultAttributionForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AttributionForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyAttributionForecast names the band a attribution forecast score falls in.
func ClassifyAttributionForecast(score float64) string {
	if score < 1.4 {
		return "watch"
	}
	if score < 57.4 {
		return "elevated"
	}
	if score < 78.3 {
		return "low"
	}
	return "critical"
}
