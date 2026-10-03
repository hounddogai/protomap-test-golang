package audit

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

// FeeForecastStatus where a fee forecast is in its life cycle.
type FeeForecastStatus string

const (
	FeeForecastStatusOpen     FeeForecastStatus = "open"
	FeeForecastStatusInReview FeeForecastStatus = "in_review"
	FeeForecastStatusResolved FeeForecastStatus = "resolved"
	FeeForecastStatusReopened FeeForecastStatus = "reopened"
	FeeForecastStatusArchived FeeForecastStatus = "archived"
)

// FeeForecast is one fee forecast, with what the planners need to act on it.
type FeeForecast struct {
	Code      string
	Title     string
	ExpiresAt int
	Capacity  int
	Threshold float64
	Status    FeeForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeForecast) IsTerminal() bool {
	switch f.Status {
	case FeeForecastStatusArchived:
		return true
	}
	return false
}

func (f *FeeForecast) CanMoveTo(next FeeForecastStatus) bool {
	switch f.Status {
	case FeeForecastStatusOpen:
		return next == FeeForecastStatusInReview
	case FeeForecastStatusInReview:
		switch next {
		case FeeForecastStatusReopened:
			return true
		}
		return false
	case FeeForecastStatusResolved:
		return next == FeeForecastStatusReopened || next == FeeForecastStatusArchived
	case FeeForecastStatusReopened:
		switch next {
		case FeeForecastStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FeeForecast) MoveTo(next FeeForecastStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee forecast %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FeeForecast) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FeeForecast) ProjectedLoad() float64 {
	return math.Round(float64(f.Capacity)*f.Threshold*100) / 100
}

func (f *FeeForecast) Copy() *FeeForecast {
	return &FeeForecast{
		Code:      f.Code,
		Title:     f.Title,
		ExpiresAt: f.ExpiresAt,
		Capacity:  f.Capacity,
		Threshold: f.Threshold,
		Status:    f.Status,
	}
}

func (f *FeeForecast) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFeeForecast starts a fee forecast in status open.
func NewFeeForecast(code string, title string) *FeeForecast {
	return &FeeForecast{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Capacity:  0,
		Threshold: 0.0,
		Status:    FeeForecastStatusOpen,
	}
}

// FeeForecastRule is a rule a fee forecast must pass. Check returns its problems, or none.
type FeeForecastRule interface {
	Check(item *FeeForecast) []string
}

type FeeForecastThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ FeeForecastRule = (*FeeForecastThresholdRangeRule)(nil)

func (f *FeeForecastThresholdRangeRule) Check(item *FeeForecast) []string {
	value := item.Threshold
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeForecastCodePrefixRule struct {
	Prefix string
}

var _ FeeForecastRule = (*FeeForecastCodePrefixRule)(nil)

func (f *FeeForecastCodePrefixRule) Check(item *FeeForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeForecastCapacityRangeRule struct {
	Min int
	Max int
}

var _ FeeForecastRule = (*FeeForecastCapacityRangeRule)(nil)

func (f *FeeForecastCapacityRangeRule) Check(item *FeeForecast) []string {
	value := item.Capacity
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeForecastCodeLengthRule struct {
	MaxLength int
}

var _ FeeForecastRule = (*FeeForecastCodeLengthRule)(nil)

func (f *FeeForecastCodeLengthRule) Check(item *FeeForecast) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeForecastValidator runs every rule of a fee forecast.
type FeeForecastValidator struct {
	Rules []FeeForecastRule
}

func (f *FeeForecastValidator) Validate(item *FeeForecast) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeForecastValidator) RequireValid(item *FeeForecast) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeForecastValidator) ValidateAll(items []*FeeForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeForecastValidator() *FeeForecastValidator {
	return &FeeForecastValidator{
		Rules: []FeeForecastRule{
			&FeeForecastThresholdRangeRule{Min: 7.0, Max: 4575.6},
			&FeeForecastCodePrefixRule{Prefix: "OPS"},
			&FeeForecastCapacityRangeRule{Min: 64, Max: 1000},
			&FeeForecastCodeLengthRule{MaxLength: 16},
		},
	}
}

// FeeForecastStore keeps fee forecasts by code.
type FeeForecastStore interface {
	Find(code string) (*FeeForecast, bool)
	Save(item *FeeForecast)
	Remove(code string) bool
	List() []*FeeForecast
}

// MemoryFeeForecastStore keeps records in memory, in the order they were first saved.
type MemoryFeeForecastStore struct {
	Items map[string]*FeeForecast
	Order []string
}

var _ FeeForecastStore = (*MemoryFeeForecastStore)(nil)

func (m *MemoryFeeForecastStore) Find(code string) (*FeeForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeForecastStore) Save(item *FeeForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeForecastStore) Remove(code string) bool {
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

func (m *MemoryFeeForecastStore) List() []*FeeForecast {
	out := []*FeeForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeForecastStore() FeeForecastStore {
	return &MemoryFeeForecastStore{Items: map[string]*FeeForecast{}, Order: []string{}}
}

// CachedFeeForecastStore serves reads from a short-lived cache in front of another store.
type CachedFeeForecastStore struct {
	Inner  FeeForecastStore
	Cache  *cache.TTLCache[*FeeForecast]
	Hits   int
	Misses int
}

var _ FeeForecastStore = (*CachedFeeForecastStore)(nil)

func (c *CachedFeeForecastStore) Find(code string) (*FeeForecast, bool) {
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

func (c *CachedFeeForecastStore) Save(item *FeeForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeForecastStore) List() []*FeeForecast {
	return c.Inner.List()
}

func NewCachedFeeForecastStore(inner FeeForecastStore, ttl int, clockValue clock.Clock) FeeForecastStore {
	return &CachedFeeForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeForecastQuery selects fee forecasts. Empty fields match all.
type FeeForecastQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *FeeForecastQuery) Matches(item *FeeForecast) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeForecastQuery) Apply(items []*FeeForecast) []*FeeForecast {
	matched := collections.Filter(items, func(candidate *FeeForecast) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeForecasts(store FeeForecastStore, query *FeeForecastQuery) []*FeeForecast {
	return query.Apply(store.List())
}

func MergeFeeForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeeForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
