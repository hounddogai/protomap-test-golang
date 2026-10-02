package reservation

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

// EndlessAisleProfileStatus where a endless aisle profile is in its life cycle.
type EndlessAisleProfileStatus string

const (
	EndlessAisleProfileStatusIdle     EndlessAisleProfileStatus = "idle"
	EndlessAisleProfileStatusWarming  EndlessAisleProfileStatus = "warming"
	EndlessAisleProfileStatusReady    EndlessAisleProfileStatus = "ready"
	EndlessAisleProfileStatusDraining EndlessAisleProfileStatus = "draining"
	EndlessAisleProfileStatusStopped  EndlessAisleProfileStatus = "stopped"
)

// EndlessAisleProfile is the record of a endless aisle profile and its current status.
type EndlessAisleProfile struct {
	Code            string
	Name            string
	Retries         int
	Weight          float64
	Summary         string
	Cost            float64
	GraceDays       int
	Ratio           float64
	DurationMinutes int
	Label           string
	Maximum         float64
	Status          EndlessAisleProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleProfile) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleProfileStatusStopped:
		return true
	}
	return false
}

func (e *EndlessAisleProfile) CanMoveTo(next EndlessAisleProfileStatus) bool {
	switch e.Status {
	case EndlessAisleProfileStatusIdle:
		switch next {
		case EndlessAisleProfileStatusReady, EndlessAisleProfileStatusStopped:
			return true
		}
		return false
	case EndlessAisleProfileStatusWarming:
		switch next {
		case EndlessAisleProfileStatusStopped:
			return true
		}
		return false
	case EndlessAisleProfileStatusReady:
		switch next {
		case EndlessAisleProfileStatusDraining, EndlessAisleProfileStatusStopped:
			return true
		}
		return false
	case EndlessAisleProfileStatusDraining:
		switch next {
		case EndlessAisleProfileStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleProfile) MoveTo(next EndlessAisleProfileStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle profile %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleProfile) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *EndlessAisleProfile) EffectiveValue() float64 {
	return math.Round((e.Maximum-e.Cost)*100) / 100
}

func (e *EndlessAisleProfile) Copy() *EndlessAisleProfile {
	return &EndlessAisleProfile{
		Code:            e.Code,
		Name:            e.Name,
		Retries:         e.Retries,
		Weight:          e.Weight,
		Summary:         e.Summary,
		Cost:            e.Cost,
		GraceDays:       e.GraceDays,
		Ratio:           e.Ratio,
		DurationMinutes: e.DurationMinutes,
		Label:           e.Label,
		Maximum:         e.Maximum,
		Status:          e.Status,
	}
}

func (e *EndlessAisleProfile) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleProfile starts a endless aisle profile in status idle.
func NewEndlessAisleProfile(code string, name string) *EndlessAisleProfile {
	return &EndlessAisleProfile{
		Code:            code,
		Name:            name,
		Retries:         0,
		Weight:          0.0,
		Summary:         "",
		Cost:            0.0,
		GraceDays:       0,
		Ratio:           0.0,
		DurationMinutes: 0,
		Label:           "",
		Maximum:         0.0,
		Status:          EndlessAisleProfileStatusIdle,
	}
}

// EndlessAisleProfileRule is a rule a endless aisle profile must pass. Check returns its problems, or none.
type EndlessAisleProfileRule interface {
	Check(item *EndlessAisleProfile) []string
}

type EndlessAisleProfileWeightRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleProfileRule = (*EndlessAisleProfileWeightRangeRule)(nil)

func (e *EndlessAisleProfileWeightRangeRule) Check(item *EndlessAisleProfile) []string {
	value := item.Weight
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleProfileNameLengthRule struct {
	MaxLength int
}

var _ EndlessAisleProfileRule = (*EndlessAisleProfileNameLengthRule)(nil)

func (e *EndlessAisleProfileNameLengthRule) Check(item *EndlessAisleProfile) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleProfileGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleProfileRule = (*EndlessAisleProfileGraceDaysRangeRule)(nil)

func (e *EndlessAisleProfileGraceDaysRangeRule) Check(item *EndlessAisleProfile) []string {
	value := item.GraceDays
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleProfileRetriesRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleProfileRule = (*EndlessAisleProfileRetriesRangeRule)(nil)

func (e *EndlessAisleProfileRetriesRangeRule) Check(item *EndlessAisleProfile) []string {
	value := item.Retries
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

// EndlessAisleProfileValidator runs every rule of a endless aisle profile.
type EndlessAisleProfileValidator struct {
	Rules []EndlessAisleProfileRule
}

func (e *EndlessAisleProfileValidator) Validate(item *EndlessAisleProfile) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleProfileValidator) RequireValid(item *EndlessAisleProfile) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleProfileValidator) ValidateAll(items []*EndlessAisleProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleProfileValidator() *EndlessAisleProfileValidator {
	return &EndlessAisleProfileValidator{
		Rules: []EndlessAisleProfileRule{
			&EndlessAisleProfileWeightRangeRule{Min: 3.1, Max: 4175.2},
			&EndlessAisleProfileNameLengthRule{MaxLength: 255},
			&EndlessAisleProfileGraceDaysRangeRule{Min: 64, Max: 86400},
			&EndlessAisleProfileRetriesRangeRule{Min: 80, Max: 80},
		},
	}
}

// EndlessAisleProfileStore keeps endless aisle profiles by code.
type EndlessAisleProfileStore interface {
	Find(code string) (*EndlessAisleProfile, bool)
	Save(item *EndlessAisleProfile)
	Remove(code string) bool
	List() []*EndlessAisleProfile
}

// MemoryEndlessAisleProfileStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleProfileStore struct {
	Items map[string]*EndlessAisleProfile
	Order []string
}

var _ EndlessAisleProfileStore = (*MemoryEndlessAisleProfileStore)(nil)

func (m *MemoryEndlessAisleProfileStore) Find(code string) (*EndlessAisleProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleProfileStore) Save(item *EndlessAisleProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleProfileStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleProfileStore) List() []*EndlessAisleProfile {
	out := []*EndlessAisleProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleProfileStore() EndlessAisleProfileStore {
	return &MemoryEndlessAisleProfileStore{Items: map[string]*EndlessAisleProfile{}, Order: []string{}}
}

// CachedEndlessAisleProfileStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleProfileStore struct {
	Inner  EndlessAisleProfileStore
	Cache  *cache.TTLCache[*EndlessAisleProfile]
	Hits   int
	Misses int
}

var _ EndlessAisleProfileStore = (*CachedEndlessAisleProfileStore)(nil)

func (c *CachedEndlessAisleProfileStore) Find(code string) (*EndlessAisleProfile, bool) {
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

func (c *CachedEndlessAisleProfileStore) Save(item *EndlessAisleProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleProfileStore) List() []*EndlessAisleProfile {
	return c.Inner.List()
}

func NewCachedEndlessAisleProfileStore(inner EndlessAisleProfileStore, ttl int, clockValue clock.Clock) EndlessAisleProfileStore {
	return &CachedEndlessAisleProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleProfileQuery selects endless aisle profiles. Empty fields match all.
type EndlessAisleProfileQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleProfileQuery) Matches(item *EndlessAisleProfile) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.Weight < e.MinWeight {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleProfileQuery) Apply(items []*EndlessAisleProfile) []*EndlessAisleProfile {
	matched := collections.Filter(items, func(candidate *EndlessAisleProfile) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleProfiles(store EndlessAisleProfileStore, query *EndlessAisleProfileQuery) []*EndlessAisleProfile {
	return query.Apply(store.List())
}

// EndlessAisleProfileCoordinator moves endless aisle profiles through their life cycle and keeps a journal of
// what it did.
type EndlessAisleProfileCoordinator struct {
	Store     EndlessAisleProfileStore
	Validator *EndlessAisleProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleProfileCoordinator) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleProfileCoordinator) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle profile %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleProfileStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (e *EndlessAisleProfileCoordinator) Complete(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle profile %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleProfileStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (e *EndlessAisleProfileCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleProfileCoordinator(store EndlessAisleProfileStore, clockValue clock.Clock) *EndlessAisleProfileCoordinator {
	return &EndlessAisleProfileCoordinator{
		Store:     store,
		Validator: DefaultEndlessAisleProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func EndlessAisleProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
