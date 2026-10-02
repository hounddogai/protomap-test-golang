package tier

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

// WishlistPreferenceStatus where a wishlist preference is in its life cycle.
type WishlistPreferenceStatus string

const (
	WishlistPreferenceStatusPlanned    WishlistPreferenceStatus = "planned"
	WishlistPreferenceStatusScheduled  WishlistPreferenceStatus = "scheduled"
	WishlistPreferenceStatusInProgress WishlistPreferenceStatus = "in_progress"
	WishlistPreferenceStatusCompleted  WishlistPreferenceStatus = "completed"
	WishlistPreferenceStatusCancelled  WishlistPreferenceStatus = "cancelled"
)

// WishlistPreference is the record of a wishlist preference and its current status.
type WishlistPreference struct {
	Code       string
	Name       string
	Aisle      string
	MarginRate float64
	Score      float64
	Summary    string
	Status     WishlistPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistPreference) IsTerminal() bool {
	switch w.Status {
	case WishlistPreferenceStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistPreference) CanMoveTo(next WishlistPreferenceStatus) bool {
	switch w.Status {
	case WishlistPreferenceStatusPlanned:
		switch next {
		case WishlistPreferenceStatusInProgress:
			return true
		}
		return false
	case WishlistPreferenceStatusScheduled:
		return next == WishlistPreferenceStatusCompleted
	case WishlistPreferenceStatusInProgress:
		return next == WishlistPreferenceStatusCancelled
	case WishlistPreferenceStatusCompleted:
		switch next {
		case WishlistPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistPreference) MoveTo(next WishlistPreferenceStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist preference %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistPreference) Label() string {
	return fmt.Sprintf("%v %v", "wishlist preference", w.Code)
}

func (w *WishlistPreference) AdjustedTotal() float64 {
	return math.Round(w.MarginRate*w.Score*100) / 100
}

func (w *WishlistPreference) Copy() *WishlistPreference {
	return &WishlistPreference{
		Code:       w.Code,
		Name:       w.Name,
		Aisle:      w.Aisle,
		MarginRate: w.MarginRate,
		Score:      w.Score,
		Summary:    w.Summary,
		Status:     w.Status,
	}
}

func (w *WishlistPreference) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWishlistPreference starts a wishlist preference in status planned.
func NewWishlistPreference(code string, name string) *WishlistPreference {
	return &WishlistPreference{
		Code:       code,
		Name:       name,
		Aisle:      "",
		MarginRate: 0.0,
		Score:      0.0,
		Summary:    "",
		Status:     WishlistPreferenceStatusPlanned,
	}
}

// WishlistPreferenceRule is a rule a wishlist preference must pass. Check returns its problems, or none.
type WishlistPreferenceRule interface {
	Check(item *WishlistPreference) []string
}

type WishlistPreferenceMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistPreferenceRule = (*WishlistPreferenceMarginRateRangeRule)(nil)

func (w *WishlistPreferenceMarginRateRangeRule) Check(item *WishlistPreference) []string {
	value := item.MarginRate
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistPreferenceAllowedCodeRule struct {
	Allowed []string
}

var _ WishlistPreferenceRule = (*WishlistPreferenceAllowedCodeRule)(nil)

func (w *WishlistPreferenceAllowedCodeRule) Check(item *WishlistPreference) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type WishlistPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ WishlistPreferenceRule = (*WishlistPreferenceCodeLengthRule)(nil)

func (w *WishlistPreferenceCodeLengthRule) Check(item *WishlistPreference) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistPreferenceRequiredSummaryRule struct {
	Message string
}

var _ WishlistPreferenceRule = (*WishlistPreferenceRequiredSummaryRule)(nil)

func (w *WishlistPreferenceRequiredSummaryRule) Check(item *WishlistPreference) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistPreferenceValidator runs every rule of a wishlist preference.
type WishlistPreferenceValidator struct {
	Rules []WishlistPreferenceRule
}

func (w *WishlistPreferenceValidator) Validate(item *WishlistPreference) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistPreferenceValidator) RequireValid(item *WishlistPreference) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistPreferenceValidator) ValidateAll(items []*WishlistPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistPreferenceValidator() *WishlistPreferenceValidator {
	return &WishlistPreferenceValidator{
		Rules: []WishlistPreferenceRule{
			&WishlistPreferenceMarginRateRangeRule{Min: 2.0, Max: 3892.1},
			&WishlistPreferenceAllowedCodeRule{Allowed: []string{"manual", "pending"}},
			&WishlistPreferenceCodeLengthRule{MaxLength: 32},
			&WishlistPreferenceRequiredSummaryRule{Message: "wishlist preference needs a value"},
		},
	}
}

// WishlistPreferenceStore keeps wishlist preferences by code.
type WishlistPreferenceStore interface {
	Find(code string) (*WishlistPreference, bool)
	Save(item *WishlistPreference)
	Remove(code string) bool
	List() []*WishlistPreference
}

// MemoryWishlistPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryWishlistPreferenceStore struct {
	Items map[string]*WishlistPreference
	Order []string
}

var _ WishlistPreferenceStore = (*MemoryWishlistPreferenceStore)(nil)

func (m *MemoryWishlistPreferenceStore) Find(code string) (*WishlistPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistPreferenceStore) Save(item *WishlistPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistPreferenceStore) Remove(code string) bool {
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

func (m *MemoryWishlistPreferenceStore) List() []*WishlistPreference {
	out := []*WishlistPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistPreferenceStore() WishlistPreferenceStore {
	return &MemoryWishlistPreferenceStore{Items: map[string]*WishlistPreference{}, Order: []string{}}
}

// CachedWishlistPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedWishlistPreferenceStore struct {
	Inner  WishlistPreferenceStore
	Cache  *cache.TTLCache[*WishlistPreference]
	Hits   int
	Misses int
}

var _ WishlistPreferenceStore = (*CachedWishlistPreferenceStore)(nil)

func (c *CachedWishlistPreferenceStore) Find(code string) (*WishlistPreference, bool) {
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

func (c *CachedWishlistPreferenceStore) Save(item *WishlistPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistPreferenceStore) List() []*WishlistPreference {
	return c.Inner.List()
}

func NewCachedWishlistPreferenceStore(inner WishlistPreferenceStore, ttl int, clockValue clock.Clock) WishlistPreferenceStore {
	return &CachedWishlistPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistPreferenceQuery selects wishlist preferences. Empty fields match all.
type WishlistPreferenceQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (w *WishlistPreferenceQuery) Matches(item *WishlistPreference) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.MarginRate < w.MinMarginRate {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistPreferenceQuery) Apply(items []*WishlistPreference) []*WishlistPreference {
	matched := collections.Filter(items, func(candidate *WishlistPreference) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistPreferences(store WishlistPreferenceStore, query *WishlistPreferenceQuery) []*WishlistPreference {
	return query.Apply(store.List())
}

// ClassifyWishlistPreference names the band a wishlist preference score falls in.
func ClassifyWishlistPreference(score float64) string {
	if score < 19.6 {
		return "high"
	}
	if score < 70.0 {
		return "elevated"
	}
	return "critical"
}

func WishlistPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
