package entry

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelSlotStatus where a funnel slot is in its life cycle.
type FunnelSlotStatus string

const (
	FunnelSlotStatusDraft     FunnelSlotStatus = "draft"
	FunnelSlotStatusPending   FunnelSlotStatus = "pending"
	FunnelSlotStatusActive    FunnelSlotStatus = "active"
	FunnelSlotStatusSuspended FunnelSlotStatus = "suspended"
	FunnelSlotStatusClosed    FunnelSlotStatus = "closed"
)

// FunnelSlot is the record of a funnel slot and its current status.
type FunnelSlot struct {
	Code       string
	Label      string
	ExpiresAt  int
	Attributes map[string]string
	Channel    string
	Phone      string
	Sequence   int
	Status     FunnelSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelSlot) IsTerminal() bool {
	switch f.Status {
	case FunnelSlotStatusClosed:
		return true
	}
	return false
}

func (f *FunnelSlot) CanMoveTo(next FunnelSlotStatus) bool {
	switch f.Status {
	case FunnelSlotStatusDraft:
		switch next {
		case FunnelSlotStatusPending:
			return true
		}
		return false
	case FunnelSlotStatusPending:
		switch next {
		case FunnelSlotStatusActive:
			return true
		}
		return false
	case FunnelSlotStatusActive:
		switch next {
		case FunnelSlotStatusSuspended, FunnelSlotStatusClosed:
			return true
		}
		return false
	case FunnelSlotStatusSuspended:
		switch next {
		case FunnelSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelSlot) MoveTo(next FunnelSlotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel slot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FunnelSlot) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FunnelSlot) NetValue() float64 {
	return math.Round(float64(f.Sequence)*float64(f.ExpiresAt)*100) / 100
}

func (f *FunnelSlot) Copy() *FunnelSlot {
	return &FunnelSlot{
		Code:       f.Code,
		Label:      f.Label,
		ExpiresAt:  f.ExpiresAt,
		Attributes: f.Attributes,
		Channel:    f.Channel,
		Phone:      f.Phone,
		Sequence:   f.Sequence,
		Status:     f.Status,
	}
}

func (f *FunnelSlot) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFunnelSlot starts a funnel slot in status draft.
func NewFunnelSlot(code string, label string) *FunnelSlot {
	return &FunnelSlot{
		Code:       code,
		Label:      label,
		ExpiresAt:  0,
		Attributes: map[string]string{},
		Channel:    "",
		Phone:      "",
		Sequence:   0,
		Status:     FunnelSlotStatusDraft,
	}
}

// FunnelSlotStore keeps funnel slots by code.
type FunnelSlotStore interface {
	Find(code string) (*FunnelSlot, bool)
	Save(item *FunnelSlot)
	Remove(code string) bool
	List() []*FunnelSlot
}

// MemoryFunnelSlotStore keeps records in memory, in the order they were first saved.
type MemoryFunnelSlotStore struct {
	Items map[string]*FunnelSlot
	Order []string
}

var _ FunnelSlotStore = (*MemoryFunnelSlotStore)(nil)

func (m *MemoryFunnelSlotStore) Find(code string) (*FunnelSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelSlotStore) Save(item *FunnelSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelSlotStore) Remove(code string) bool {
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

func (m *MemoryFunnelSlotStore) List() []*FunnelSlot {
	out := []*FunnelSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelSlotStore() FunnelSlotStore {
	return &MemoryFunnelSlotStore{Items: map[string]*FunnelSlot{}, Order: []string{}}
}

// CachedFunnelSlotStore serves reads from a short-lived cache in front of another store.
type CachedFunnelSlotStore struct {
	Inner  FunnelSlotStore
	Cache  *cache.TTLCache[*FunnelSlot]
	Hits   int
	Misses int
}

var _ FunnelSlotStore = (*CachedFunnelSlotStore)(nil)

func (c *CachedFunnelSlotStore) Find(code string) (*FunnelSlot, bool) {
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

func (c *CachedFunnelSlotStore) Save(item *FunnelSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelSlotStore) List() []*FunnelSlot {
	return c.Inner.List()
}

func NewCachedFunnelSlotStore(inner FunnelSlotStore, ttl int, clockValue clock.Clock) FunnelSlotStore {
	return &CachedFunnelSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelSlotQuery selects funnel slots. Empty fields match all.
type FunnelSlotQuery struct {
	Channel      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (f *FunnelSlotQuery) Matches(item *FunnelSlot) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.ExpiresAt < f.MinExpiresAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelSlotQuery) Apply(items []*FunnelSlot) []*FunnelSlot {
	matched := collections.Filter(items, func(candidate *FunnelSlot) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelSlots(store FunnelSlotStore, query *FunnelSlotQuery) []*FunnelSlot {
	return query.Apply(store.List())
}

// FunnelSlotView how screens and exports show a funnel slot.
type FunnelSlotView struct {
	Code        string
	Label       string
	ExpiresAt   string
	ChannelText string
	Phone       string
	Sequence    string
	StatusLabel string
}

func ToFunnelSlotView(item *FunnelSlot) *FunnelSlotView {
	return &FunnelSlotView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		ChannelText: item.Channel,
		Phone:       text.Truncate(item.Phone, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelSlotViews(items []*FunnelSlot) []*FunnelSlotView {
	views := []*FunnelSlotView{}
	for _, item := range items {
		views = append(views, ToFunnelSlotView(item))
	}
	return views
}

func SumFunnelSlotView(view *FunnelSlotView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedSequence), nil
}

func FunnelSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergeFunnelSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFunnelSlotCode puts a funnel slot code in its canonical FS- form.
func NormalizeFunnelSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
