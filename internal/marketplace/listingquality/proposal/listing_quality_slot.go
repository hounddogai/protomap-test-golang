package proposal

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

// ListingQualitySlotStatus where a listing quality slot is in its life cycle.
type ListingQualitySlotStatus string

const (
	ListingQualitySlotStatusIdle     ListingQualitySlotStatus = "idle"
	ListingQualitySlotStatusWarming  ListingQualitySlotStatus = "warming"
	ListingQualitySlotStatusReady    ListingQualitySlotStatus = "ready"
	ListingQualitySlotStatusDraining ListingQualitySlotStatus = "draining"
	ListingQualitySlotStatusStopped  ListingQualitySlotStatus = "stopped"
)

// ListingQualitySlot is a listing quality slot. Its code is unique within a tenant.
type ListingQualitySlot struct {
	Code       string
	Title      string
	Visible    bool
	MarginRate float64
	Checksum   string
	WindowDays int
	Status     ListingQualitySlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualitySlot) IsTerminal() bool {
	switch l.Status {
	case ListingQualitySlotStatusStopped:
		return true
	}
	return false
}

func (l *ListingQualitySlot) CanMoveTo(next ListingQualitySlotStatus) bool {
	switch l.Status {
	case ListingQualitySlotStatusIdle:
		return next == ListingQualitySlotStatusStopped
	case ListingQualitySlotStatusWarming:
		return next == ListingQualitySlotStatusReady || next == ListingQualitySlotStatusDraining
	case ListingQualitySlotStatusReady:
		switch next {
		case ListingQualitySlotStatusDraining, ListingQualitySlotStatusStopped:
			return true
		}
		return false
	case ListingQualitySlotStatusDraining:
		switch next {
		case ListingQualitySlotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualitySlot) MoveTo(next ListingQualitySlotStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality slot %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualitySlot) Label() string {
	return fmt.Sprintf("%v %v", "listing quality slot", l.Code)
}

func (l *ListingQualitySlot) AdjustedLoad() float64 {
	return math.Round((float64(l.WindowDays)-l.MarginRate)*100) / 100
}

func (l *ListingQualitySlot) Copy() *ListingQualitySlot {
	return &ListingQualitySlot{
		Code:       l.Code,
		Title:      l.Title,
		Visible:    l.Visible,
		MarginRate: l.MarginRate,
		Checksum:   l.Checksum,
		WindowDays: l.WindowDays,
		Status:     l.Status,
	}
}

func (l *ListingQualitySlot) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualitySlot starts a listing quality slot in status idle.
func NewListingQualitySlot(code string, title string) *ListingQualitySlot {
	return &ListingQualitySlot{
		Code:       code,
		Title:      title,
		Visible:    false,
		MarginRate: 0.0,
		Checksum:   "",
		WindowDays: 0,
		Status:     ListingQualitySlotStatusIdle,
	}
}

// ListingQualitySlotRule is a rule a listing quality slot must pass. Check returns its problems, or none.
type ListingQualitySlotRule interface {
	Check(item *ListingQualitySlot) []string
}

type ListingQualitySlotWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ListingQualitySlotRule = (*ListingQualitySlotWindowDaysRangeRule)(nil)

func (l *ListingQualitySlotWindowDaysRangeRule) Check(item *ListingQualitySlot) []string {
	value := item.WindowDays
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySlotTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualitySlotRule = (*ListingQualitySlotTitleLengthRule)(nil)

func (l *ListingQualitySlotTitleLengthRule) Check(item *ListingQualitySlot) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualitySlotChecksumLengthRule struct {
	MaxLength int
}

var _ ListingQualitySlotRule = (*ListingQualitySlotChecksumLengthRule)(nil)

func (l *ListingQualitySlotChecksumLengthRule) Check(item *ListingQualitySlot) []string {
	size := len(item.Checksum)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualitySlotValidator runs every rule of a listing quality slot.
type ListingQualitySlotValidator struct {
	Rules []ListingQualitySlotRule
}

func (l *ListingQualitySlotValidator) Validate(item *ListingQualitySlot) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualitySlotValidator) RequireValid(item *ListingQualitySlot) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualitySlotValidator) ValidateAll(items []*ListingQualitySlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualitySlotValidator() *ListingQualitySlotValidator {
	return &ListingQualitySlotValidator{
		Rules: []ListingQualitySlotRule{
			&ListingQualitySlotWindowDaysRangeRule{Min: 64, Max: 86400},
			&ListingQualitySlotTitleLengthRule{MaxLength: 255},
			&ListingQualitySlotChecksumLengthRule{MaxLength: 86400},
		},
	}
}

// ListingQualitySlotStore keeps listing quality slots by code.
type ListingQualitySlotStore interface {
	Find(code string) (*ListingQualitySlot, bool)
	Save(item *ListingQualitySlot)
	Remove(code string) bool
	List() []*ListingQualitySlot
}

// MemoryListingQualitySlotStore keeps records in memory, in the order they were first saved.
type MemoryListingQualitySlotStore struct {
	Items map[string]*ListingQualitySlot
	Order []string
}

var _ ListingQualitySlotStore = (*MemoryListingQualitySlotStore)(nil)

func (m *MemoryListingQualitySlotStore) Find(code string) (*ListingQualitySlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualitySlotStore) Save(item *ListingQualitySlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualitySlotStore) Remove(code string) bool {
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

func (m *MemoryListingQualitySlotStore) List() []*ListingQualitySlot {
	out := []*ListingQualitySlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualitySlotStore() ListingQualitySlotStore {
	return &MemoryListingQualitySlotStore{Items: map[string]*ListingQualitySlot{}, Order: []string{}}
}

// CachedListingQualitySlotStore serves reads from a short-lived cache in front of another store.
type CachedListingQualitySlotStore struct {
	Inner  ListingQualitySlotStore
	Cache  *cache.TTLCache[*ListingQualitySlot]
	Hits   int
	Misses int
}

var _ ListingQualitySlotStore = (*CachedListingQualitySlotStore)(nil)

func (c *CachedListingQualitySlotStore) Find(code string) (*ListingQualitySlot, bool) {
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

func (c *CachedListingQualitySlotStore) Save(item *ListingQualitySlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualitySlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualitySlotStore) List() []*ListingQualitySlot {
	return c.Inner.List()
}

func NewCachedListingQualitySlotStore(inner ListingQualitySlotStore, ttl int, clockValue clock.Clock) ListingQualitySlotStore {
	return &CachedListingQualitySlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualitySlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualitySlotQuery selects listing quality slots. Empty fields match all.
type ListingQualitySlotQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *ListingQualitySlotQuery) Matches(item *ListingQualitySlot) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.MarginRate < l.MinMarginRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualitySlotQuery) Apply(items []*ListingQualitySlot) []*ListingQualitySlot {
	matched := collections.Filter(items, func(candidate *ListingQualitySlot) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualitySlots(store ListingQualitySlotStore, query *ListingQualitySlotQuery) []*ListingQualitySlot {
	return query.Apply(store.List())
}

// NormalizeListingQualitySlotCode puts a listing quality slot code in its canonical LQS- form.
func NormalizeListingQualitySlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQS-") {
		return clean
	}
	return fmt.Sprintf("LQS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeListingQualitySlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
