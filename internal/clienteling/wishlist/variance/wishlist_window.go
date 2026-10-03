package variance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistWindowStatus where a wishlist window is in its life cycle.
type WishlistWindowStatus string

const (
	WishlistWindowStatusDraft     WishlistWindowStatus = "draft"
	WishlistWindowStatusPending   WishlistWindowStatus = "pending"
	WishlistWindowStatusActive    WishlistWindowStatus = "active"
	WishlistWindowStatusSuspended WishlistWindowStatus = "suspended"
	WishlistWindowStatusClosed    WishlistWindowStatus = "closed"
)

// WishlistWindow is one wishlist window, with what the planners need to act on it.
type WishlistWindow struct {
	Code    string
	Name    string
	Channel string
	Label   string
	Limit   int
	Status  WishlistWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistWindow) IsTerminal() bool {
	switch w.Status {
	case WishlistWindowStatusClosed:
		return true
	}
	return false
}

func (w *WishlistWindow) CanMoveTo(next WishlistWindowStatus) bool {
	switch w.Status {
	case WishlistWindowStatusDraft:
		return next == WishlistWindowStatusClosed
	case WishlistWindowStatusPending:
		switch next {
		case WishlistWindowStatusActive, WishlistWindowStatusSuspended:
			return true
		}
		return false
	case WishlistWindowStatusActive:
		switch next {
		case WishlistWindowStatusSuspended, WishlistWindowStatusClosed:
			return true
		}
		return false
	case WishlistWindowStatusSuspended:
		return next == WishlistWindowStatusClosed
	}
	return false
}

func (w *WishlistWindow) MoveTo(next WishlistWindowStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist window %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistWindow) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Name)
}

func (w *WishlistWindow) MeasuredValue() float64 {
	return float64(w.Limit)
}

func (w *WishlistWindow) Copy() *WishlistWindow {
	return &WishlistWindow{
		Code:    w.Code,
		Name:    w.Name,
		Channel: w.Channel,
		Label:   w.Label,
		Limit:   w.Limit,
		Status:  w.Status,
	}
}

func (w *WishlistWindow) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWishlistWindow starts a wishlist window in status draft.
func NewWishlistWindow(code string, name string) *WishlistWindow {
	return &WishlistWindow{
		Code:    code,
		Name:    name,
		Channel: "",
		Label:   "",
		Limit:   0,
		Status:  WishlistWindowStatusDraft,
	}
}

// WishlistWindowRule is a rule a wishlist window must pass. Check returns its problems, or none.
type WishlistWindowRule interface {
	Check(item *WishlistWindow) []string
}

type WishlistWindowLimitRangeRule struct {
	Min int
	Max int
}

var _ WishlistWindowRule = (*WishlistWindowLimitRangeRule)(nil)

func (w *WishlistWindowLimitRangeRule) Check(item *WishlistWindow) []string {
	value := item.Limit
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistWindowRequiredChannelRule struct {
	Message string
}

var _ WishlistWindowRule = (*WishlistWindowRequiredChannelRule)(nil)

func (w *WishlistWindowRequiredChannelRule) Check(item *WishlistWindow) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistWindowNameLengthRule struct {
	MaxLength int
}

var _ WishlistWindowRule = (*WishlistWindowNameLengthRule)(nil)

func (w *WishlistWindowNameLengthRule) Check(item *WishlistWindow) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistWindowCodePrefixRule struct {
	Prefix string
}

var _ WishlistWindowRule = (*WishlistWindowCodePrefixRule)(nil)

func (w *WishlistWindowCodePrefixRule) Check(item *WishlistWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

// WishlistWindowValidator runs every rule of a wishlist window.
type WishlistWindowValidator struct {
	Rules []WishlistWindowRule
}

func (w *WishlistWindowValidator) Validate(item *WishlistWindow) []string {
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

func (w *WishlistWindowValidator) RequireValid(item *WishlistWindow) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistWindowValidator) ValidateAll(items []*WishlistWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistWindowValidator() *WishlistWindowValidator {
	return &WishlistWindowValidator{
		Rules: []WishlistWindowRule{
			&WishlistWindowLimitRangeRule{Min: 120, Max: 1000},
			&WishlistWindowRequiredChannelRule{Message: "wishlist window needs a value"},
			&WishlistWindowNameLengthRule{MaxLength: 86400},
			&WishlistWindowCodePrefixRule{Prefix: "Q"},
		},
	}
}

// WishlistWindowStore keeps wishlist windows by code.
type WishlistWindowStore interface {
	Find(code string) (*WishlistWindow, bool)
	Save(item *WishlistWindow)
	Remove(code string) bool
	List() []*WishlistWindow
}

// MemoryWishlistWindowStore keeps records in memory, in the order they were first saved.
type MemoryWishlistWindowStore struct {
	Items map[string]*WishlistWindow
	Order []string
}

var _ WishlistWindowStore = (*MemoryWishlistWindowStore)(nil)

func (m *MemoryWishlistWindowStore) Find(code string) (*WishlistWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistWindowStore) Save(item *WishlistWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistWindowStore) Remove(code string) bool {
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

func (m *MemoryWishlistWindowStore) List() []*WishlistWindow {
	out := []*WishlistWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistWindowStore() WishlistWindowStore {
	return &MemoryWishlistWindowStore{Items: map[string]*WishlistWindow{}, Order: []string{}}
}

// CachedWishlistWindowStore serves reads from a short-lived cache in front of another store.
type CachedWishlistWindowStore struct {
	Inner  WishlistWindowStore
	Cache  *cache.TTLCache[*WishlistWindow]
	Hits   int
	Misses int
}

var _ WishlistWindowStore = (*CachedWishlistWindowStore)(nil)

func (c *CachedWishlistWindowStore) Find(code string) (*WishlistWindow, bool) {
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

func (c *CachedWishlistWindowStore) Save(item *WishlistWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistWindowStore) List() []*WishlistWindow {
	return c.Inner.List()
}

func NewCachedWishlistWindowStore(inner WishlistWindowStore, ttl int, clockValue clock.Clock) WishlistWindowStore {
	return &CachedWishlistWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistWindowQuery selects wishlist windows. Empty fields match all.
type WishlistWindowQuery struct {
	Channel  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (w *WishlistWindowQuery) Matches(item *WishlistWindow) bool {
	if w.Channel != "" && text.Normalize(item.Channel) != text.Normalize(w.Channel) {
		return false
	}
	if item.Limit < w.MinLimit {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistWindowQuery) Apply(items []*WishlistWindow) []*WishlistWindow {
	matched := collections.Filter(items, func(candidate *WishlistWindow) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistWindows(store WishlistWindowStore, query *WishlistWindowQuery) []*WishlistWindow {
	return query.Apply(store.List())
}

// ProbeWishlistWindow runs the default retry policy against a probe that succeeds late.
func ProbeWishlistWindow() int {
	policy := retry.DefaultPolicy("wishlist-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyWishlistWindow names the band a wishlist window score falls in.
func ClassifyWishlistWindow(score float64) string {
	if score < 34.1 {
		return "minimal"
	}
	if score < 55.8 {
		return "elevated"
	}
	return "low"
}

func MergeWishlistWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWishlistWindowCode puts a wishlist window code in its canonical WW- form.
func NormalizeWishlistWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WW-") {
		return clean
	}
	return fmt.Sprintf("WW-%v", strings.ReplaceAll(clean, " ", "-"))
}
