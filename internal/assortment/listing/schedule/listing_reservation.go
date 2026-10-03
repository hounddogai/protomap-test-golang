package schedule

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

// ListingReservationStatus where a listing reservation is in its life cycle.
type ListingReservationStatus string

const (
	ListingReservationStatusProposed  ListingReservationStatus = "proposed"
	ListingReservationStatusApproved  ListingReservationStatus = "approved"
	ListingReservationStatusRejected  ListingReservationStatus = "rejected"
	ListingReservationStatusWithdrawn ListingReservationStatus = "withdrawn"
)

// ListingReservation is one listing reservation, with what the planners need to act on it.
type ListingReservation struct {
	Code       string
	Label      string
	Ceiling    float64
	ShelfCode  string
	ListPrice  float64
	Attributes map[string]string
	Priority   int
	MarginRate float64
	Revision   int
	Name       string
	Cost       float64
	Status     ListingReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingReservation) IsTerminal() bool {
	switch l.Status {
	case ListingReservationStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingReservation) CanMoveTo(next ListingReservationStatus) bool {
	switch l.Status {
	case ListingReservationStatusProposed:
		return next == ListingReservationStatusRejected
	case ListingReservationStatusApproved:
		switch next {
		case ListingReservationStatusRejected, ListingReservationStatusWithdrawn:
			return true
		}
		return false
	case ListingReservationStatusRejected:
		switch next {
		case ListingReservationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingReservation) MoveTo(next ListingReservationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing reservation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *ListingReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing reservation", l.Code)
}

func (l *ListingReservation) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *ListingReservation) AdjustedExposure() float64 {
	return math.Round(float64(l.Priority)*l.MarginRate*100) / 100
}

func (l *ListingReservation) Copy() *ListingReservation {
	return &ListingReservation{
		Code:       l.Code,
		Label:      l.Label,
		Ceiling:    l.Ceiling,
		ShelfCode:  l.ShelfCode,
		ListPrice:  l.ListPrice,
		Attributes: l.Attributes,
		Priority:   l.Priority,
		MarginRate: l.MarginRate,
		Revision:   l.Revision,
		Name:       l.Name,
		Cost:       l.Cost,
		Status:     l.Status,
	}
}

func (l *ListingReservation) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingReservation starts a listing reservation in status proposed.
func NewListingReservation(code string, label string) *ListingReservation {
	return &ListingReservation{
		Code:       code,
		Label:      label,
		Ceiling:    0.0,
		ShelfCode:  "",
		ListPrice:  0.0,
		Attributes: map[string]string{},
		Priority:   0,
		MarginRate: 0.0,
		Revision:   0,
		Name:       "",
		Cost:       0.0,
		Status:     ListingReservationStatusProposed,
	}
}

// ListingReservationStore keeps listing reservations by code.
type ListingReservationStore interface {
	Find(code string) (*ListingReservation, bool)
	Save(item *ListingReservation)
	Remove(code string) bool
	List() []*ListingReservation
}

// MemoryListingReservationStore keeps records in memory, in the order they were first saved.
type MemoryListingReservationStore struct {
	Items map[string]*ListingReservation
	Order []string
}

var _ ListingReservationStore = (*MemoryListingReservationStore)(nil)

func (m *MemoryListingReservationStore) Find(code string) (*ListingReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingReservationStore) Save(item *ListingReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingReservationStore) Remove(code string) bool {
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

func (m *MemoryListingReservationStore) List() []*ListingReservation {
	out := []*ListingReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingReservationStore() ListingReservationStore {
	return &MemoryListingReservationStore{Items: map[string]*ListingReservation{}, Order: []string{}}
}

// CachedListingReservationStore serves reads from a short-lived cache in front of another store.
type CachedListingReservationStore struct {
	Inner  ListingReservationStore
	Cache  *cache.TTLCache[*ListingReservation]
	Hits   int
	Misses int
}

var _ ListingReservationStore = (*CachedListingReservationStore)(nil)

func (c *CachedListingReservationStore) Find(code string) (*ListingReservation, bool) {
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

func (c *CachedListingReservationStore) Save(item *ListingReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingReservationStore) List() []*ListingReservation {
	return c.Inner.List()
}

func NewCachedListingReservationStore(inner ListingReservationStore, ttl int, clockValue clock.Clock) ListingReservationStore {
	return &CachedListingReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingReservationQuery selects listing reservations. Empty fields match all.
type ListingReservationQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *ListingReservationQuery) Matches(item *ListingReservation) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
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

func (l *ListingReservationQuery) Apply(items []*ListingReservation) []*ListingReservation {
	matched := collections.Filter(items, func(candidate *ListingReservation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingReservations(store ListingReservationStore, query *ListingReservationQuery) []*ListingReservation {
	return query.Apply(store.List())
}

// ListingReservationView how screens and exports show a listing reservation.
type ListingReservationView struct {
	CodeText       string
	Label          string
	Ceiling        string
	ShelfCodeText  string
	ListPrice      string
	Priority       string
	MarginRateText string
	RevisionText   string
	NameText       string
	Cost           string
	StatusLabel    string
}

func ToListingReservationView(item *ListingReservation) *ListingReservationView {
	return &ListingReservationView{
		CodeText:       text.Truncate(item.Code, 120),
		Label:          item.Label,
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ShelfCodeText:  item.ShelfCode,
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Priority:       strconv.Itoa(item.Priority),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		RevisionText:   strconv.Itoa(item.Revision),
		NameText:       text.Truncate(item.Name, 120),
		Cost:           strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToListingReservationViews(items []*ListingReservation) []*ListingReservationView {
	views := []*ListingReservationView{}
	for _, item := range items {
		views = append(views, ToListingReservationView(item))
	}
	return views
}

func SumListingReservationView(view *ListingReservationView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedCeiling + parsedListPrice + float64(parsedPriority), nil
}

func ListingReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ListingReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyListingReservation names the band a listing reservation score falls in.
func ClassifyListingReservation(score float64) string {
	if score < 43.8 {
		return "minimal"
	}
	if score < 99.6 {
		return "low"
	}
	return "high"
}
