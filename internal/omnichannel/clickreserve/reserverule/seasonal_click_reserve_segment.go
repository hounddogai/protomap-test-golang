package reserverule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalClickReserveSegmentStatus where a seasonal click reserve segment is in its life cycle.
type SeasonalClickReserveSegmentStatus string

const (
	SeasonalClickReserveSegmentStatusCreated   SeasonalClickReserveSegmentStatus = "created"
	SeasonalClickReserveSegmentStatusValidated SeasonalClickReserveSegmentStatus = "validated"
	SeasonalClickReserveSegmentStatusPublished SeasonalClickReserveSegmentStatus = "published"
	SeasonalClickReserveSegmentStatusRetired   SeasonalClickReserveSegmentStatus = "retired"
)

// SeasonalClickReserveSegment is a seasonal click reserve segment as the click reserve team keeps it.
type SeasonalClickReserveSegment struct {
	Code        string
	Label       string
	UnitPrice   float64
	Archived    bool
	PackSize    int
	ListPrice   float64
	Quantity    int
	Description string
	Status      SeasonalClickReserveSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalClickReserveSegment) IsTerminal() bool {
	switch s.Status {
	case SeasonalClickReserveSegmentStatusRetired:
		return true
	}
	return false
}

func (s *SeasonalClickReserveSegment) CanMoveTo(next SeasonalClickReserveSegmentStatus) bool {
	switch s.Status {
	case SeasonalClickReserveSegmentStatusCreated:
		switch next {
		case SeasonalClickReserveSegmentStatusRetired:
			return true
		}
		return false
	case SeasonalClickReserveSegmentStatusValidated:
		switch next {
		case SeasonalClickReserveSegmentStatusPublished, SeasonalClickReserveSegmentStatusRetired:
			return true
		}
		return false
	case SeasonalClickReserveSegmentStatusPublished:
		switch next {
		case SeasonalClickReserveSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalClickReserveSegment) MoveTo(next SeasonalClickReserveSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal click reserve segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalClickReserveSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seasonal click reserve segment", s.Code)
}

func (s *SeasonalClickReserveSegment) ProjectedValue() float64 {
	return math.Round(float64(s.PackSize)*s.ListPrice*100) / 100
}

func (s *SeasonalClickReserveSegment) Copy() *SeasonalClickReserveSegment {
	return &SeasonalClickReserveSegment{
		Code:        s.Code,
		Label:       s.Label,
		UnitPrice:   s.UnitPrice,
		Archived:    s.Archived,
		PackSize:    s.PackSize,
		ListPrice:   s.ListPrice,
		Quantity:    s.Quantity,
		Description: s.Description,
		Status:      s.Status,
	}
}

func (s *SeasonalClickReserveSegment) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalClickReserveSegment starts a seasonal click reserve segment in status created.
func NewSeasonalClickReserveSegment(code string, label string) *SeasonalClickReserveSegment {
	return &SeasonalClickReserveSegment{
		Code:        code,
		Label:       label,
		UnitPrice:   0.0,
		Archived:    false,
		PackSize:    0,
		ListPrice:   0.0,
		Quantity:    0,
		Description: "",
		Status:      SeasonalClickReserveSegmentStatusCreated,
	}
}

// SeasonalClickReserveSegmentStore keeps seasonal click reserve segments by code.
type SeasonalClickReserveSegmentStore interface {
	Find(code string) (*SeasonalClickReserveSegment, bool)
	Save(item *SeasonalClickReserveSegment)
	Remove(code string) bool
	List() []*SeasonalClickReserveSegment
}

// MemorySeasonalClickReserveSegmentStore keeps records in memory, in the order they were first saved.
type MemorySeasonalClickReserveSegmentStore struct {
	Items map[string]*SeasonalClickReserveSegment
	Order []string
}

var _ SeasonalClickReserveSegmentStore = (*MemorySeasonalClickReserveSegmentStore)(nil)

func (m *MemorySeasonalClickReserveSegmentStore) Find(code string) (*SeasonalClickReserveSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalClickReserveSegmentStore) Save(item *SeasonalClickReserveSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalClickReserveSegmentStore) Remove(code string) bool {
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

func (m *MemorySeasonalClickReserveSegmentStore) List() []*SeasonalClickReserveSegment {
	out := []*SeasonalClickReserveSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalClickReserveSegmentStore() SeasonalClickReserveSegmentStore {
	return &MemorySeasonalClickReserveSegmentStore{
		Items: map[string]*SeasonalClickReserveSegment{},
		Order: []string{},
	}
}

// CachedSeasonalClickReserveSegmentStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalClickReserveSegmentStore struct {
	Inner  SeasonalClickReserveSegmentStore
	Cache  *cache.TTLCache[*SeasonalClickReserveSegment]
	Hits   int
	Misses int
}

var _ SeasonalClickReserveSegmentStore = (*CachedSeasonalClickReserveSegmentStore)(nil)

func (c *CachedSeasonalClickReserveSegmentStore) Find(code string) (*SeasonalClickReserveSegment, bool) {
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

func (c *CachedSeasonalClickReserveSegmentStore) Save(item *SeasonalClickReserveSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalClickReserveSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalClickReserveSegmentStore) List() []*SeasonalClickReserveSegment {
	return c.Inner.List()
}

func NewCachedSeasonalClickReserveSegmentStore(inner SeasonalClickReserveSegmentStore, ttl int, clockValue clock.Clock) SeasonalClickReserveSegmentStore {
	return &CachedSeasonalClickReserveSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalClickReserveSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalClickReserveSegmentQuery selects seasonal click reserve segments. Empty fields match all.
type SeasonalClickReserveSegmentQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *SeasonalClickReserveSegmentQuery) Matches(item *SeasonalClickReserveSegment) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalClickReserveSegmentQuery) Apply(items []*SeasonalClickReserveSegment) []*SeasonalClickReserveSegment {
	matched := collections.Filter(items, func(candidate *SeasonalClickReserveSegment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalClickReserveSegments(store SeasonalClickReserveSegmentStore, query *SeasonalClickReserveSegmentQuery) []*SeasonalClickReserveSegment {
	return query.Apply(store.List())
}

// SeasonalClickReserveSegmentView how screens and exports show a seasonal click reserve segment.
type SeasonalClickReserveSegmentView struct {
	Code          string
	LabelText     string
	UnitPriceText string
	Archived      string
	PackSize      string
	ListPriceText string
	Quantity      string
	Description   string
	StatusLabel   string
}

func ToSeasonalClickReserveSegmentView(item *SeasonalClickReserveSegment) *SeasonalClickReserveSegmentView {
	return &SeasonalClickReserveSegmentView{
		Code:          item.Code,
		LabelText:     item.Label,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Archived:      fmt.Sprintf("%v", item.Archived),
		PackSize:      strconv.Itoa(item.PackSize),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Quantity:      strconv.Itoa(item.Quantity),
		Description:   text.Truncate(item.Description, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalClickReserveSegmentViews(items []*SeasonalClickReserveSegment) []*SeasonalClickReserveSegmentView {
	views := []*SeasonalClickReserveSegmentView{}
	for _, item := range items {
		views = append(views, ToSeasonalClickReserveSegmentView(item))
	}
	return views
}

func SumSeasonalClickReserveSegmentView(view *SeasonalClickReserveSegmentView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedUnitPrice + float64(parsedPackSize) + parsedListPrice, nil
}

// SeasonalClickReserveSegmentBudgetFit counts how many amounts fit in a budget of 95831.0, in order.
func SeasonalClickReserveSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95831.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySeasonalClickReserveSegment names the band a seasonal click reserve segment score falls in.
func ClassifySeasonalClickReserveSegment(score float64) string {
	if score < 55.8 {
		return "low"
	}
	if score < 61.4 {
		return "watch"
	}
	if score < 62.3 {
		return "critical"
	}
	return "high"
}
