package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelSegmentStatus where a funnel segment is in its life cycle.
type FunnelSegmentStatus string

const (
	FunnelSegmentStatusDraft     FunnelSegmentStatus = "draft"
	FunnelSegmentStatusPending   FunnelSegmentStatus = "pending"
	FunnelSegmentStatusActive    FunnelSegmentStatus = "active"
	FunnelSegmentStatusSuspended FunnelSegmentStatus = "suspended"
	FunnelSegmentStatusClosed    FunnelSegmentStatus = "closed"
)

// FunnelSegment is a funnel segment as the funnel team keeps it.
type FunnelSegment struct {
	Code      string
	Title     string
	OwnerID   string
	Tags      []string
	Limit     int
	BatchSize int
	Amount    float64
	Segment   string
	Active    bool
	Country   string
	Status    FunnelSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelSegment) IsTerminal() bool {
	switch f.Status {
	case FunnelSegmentStatusClosed:
		return true
	}
	return false
}

func (f *FunnelSegment) CanMoveTo(next FunnelSegmentStatus) bool {
	switch f.Status {
	case FunnelSegmentStatusDraft:
		return next == FunnelSegmentStatusPending || next == FunnelSegmentStatusActive
	case FunnelSegmentStatusPending:
		switch next {
		case FunnelSegmentStatusActive:
			return true
		}
		return false
	case FunnelSegmentStatusActive:
		return next == FunnelSegmentStatusClosed
	case FunnelSegmentStatusSuspended:
		return next == FunnelSegmentStatusClosed
	}
	return false
}

func (f *FunnelSegment) MoveTo(next FunnelSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelSegment) Label() string {
	return fmt.Sprintf("%v %v", "funnel segment", f.Code)
}

func (f *FunnelSegment) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FunnelSegment) EffectiveTotal() float64 {
	return math.Round((f.Amount+float64(f.Limit))*100) / 100
}

func (f *FunnelSegment) Copy() *FunnelSegment {
	return &FunnelSegment{
		Code:      f.Code,
		Title:     f.Title,
		OwnerID:   f.OwnerID,
		Tags:      f.Tags,
		Limit:     f.Limit,
		BatchSize: f.BatchSize,
		Amount:    f.Amount,
		Segment:   f.Segment,
		Active:    f.Active,
		Country:   f.Country,
		Status:    f.Status,
	}
}

func (f *FunnelSegment) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFunnelSegment starts a funnel segment in status draft.
func NewFunnelSegment(code string, title string) *FunnelSegment {
	return &FunnelSegment{
		Code:      code,
		Title:     title,
		OwnerID:   "",
		Tags:      []string{},
		Limit:     0,
		BatchSize: 0,
		Amount:    0.0,
		Segment:   "",
		Active:    false,
		Country:   "",
		Status:    FunnelSegmentStatusDraft,
	}
}

// FunnelSegmentStore keeps funnel segments by code.
type FunnelSegmentStore interface {
	Find(code string) (*FunnelSegment, bool)
	Save(item *FunnelSegment)
	Remove(code string) bool
	List() []*FunnelSegment
}

// MemoryFunnelSegmentStore keeps records in memory, in the order they were first saved.
type MemoryFunnelSegmentStore struct {
	Items map[string]*FunnelSegment
	Order []string
}

var _ FunnelSegmentStore = (*MemoryFunnelSegmentStore)(nil)

func (m *MemoryFunnelSegmentStore) Find(code string) (*FunnelSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelSegmentStore) Save(item *FunnelSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelSegmentStore) Remove(code string) bool {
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

func (m *MemoryFunnelSegmentStore) List() []*FunnelSegment {
	out := []*FunnelSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelSegmentStore() FunnelSegmentStore {
	return &MemoryFunnelSegmentStore{Items: map[string]*FunnelSegment{}, Order: []string{}}
}

// CachedFunnelSegmentStore serves reads from a short-lived cache in front of another store.
type CachedFunnelSegmentStore struct {
	Inner  FunnelSegmentStore
	Cache  *cache.TTLCache[*FunnelSegment]
	Hits   int
	Misses int
}

var _ FunnelSegmentStore = (*CachedFunnelSegmentStore)(nil)

func (c *CachedFunnelSegmentStore) Find(code string) (*FunnelSegment, bool) {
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

func (c *CachedFunnelSegmentStore) Save(item *FunnelSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelSegmentStore) List() []*FunnelSegment {
	return c.Inner.List()
}

func NewCachedFunnelSegmentStore(inner FunnelSegmentStore, ttl int, clockValue clock.Clock) FunnelSegmentStore {
	return &CachedFunnelSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelSegmentQuery selects funnel segments. Empty fields match all.
type FunnelSegmentQuery struct {
	Segment  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (f *FunnelSegmentQuery) Matches(item *FunnelSegment) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Limit < f.MinLimit {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelSegmentQuery) Apply(items []*FunnelSegment) []*FunnelSegment {
	matched := collections.Filter(items, func(candidate *FunnelSegment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelSegments(store FunnelSegmentStore, query *FunnelSegmentQuery) []*FunnelSegment {
	return query.Apply(store.List())
}

// FunnelSegmentView how screens and exports show a funnel segment.
type FunnelSegmentView struct {
	Code          string
	Title         string
	OwnerIDText   string
	Limit         string
	BatchSizeText string
	Amount        string
	Segment       string
	Active        string
	Country       string
	StatusLabel   string
}

func ToFunnelSegmentView(item *FunnelSegment) *FunnelSegmentView {
	return &FunnelSegmentView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 64),
		OwnerIDText:   item.OwnerID,
		Limit:         strconv.Itoa(item.Limit),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Segment:       item.Segment,
		Active:        fmt.Sprintf("%v", item.Active),
		Country:       item.Country,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelSegmentViews(items []*FunnelSegment) []*FunnelSegmentView {
	views := []*FunnelSegmentView{}
	for _, item := range items {
		views = append(views, ToFunnelSegmentView(item))
	}
	return views
}

func SumFunnelSegmentView(view *FunnelSegmentView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedLimit) + float64(parsedBatchSize) + parsedAmount, nil
}

func FunnelSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeFunnelSegmentCode puts a funnel segment code in its canonical FS- form.
func NormalizeFunnelSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
