package cycle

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

// RegionalStylistGroupStatus where a regional stylist group is in its life cycle.
type RegionalStylistGroupStatus string

const (
	RegionalStylistGroupStatusDraft     RegionalStylistGroupStatus = "draft"
	RegionalStylistGroupStatusPending   RegionalStylistGroupStatus = "pending"
	RegionalStylistGroupStatusActive    RegionalStylistGroupStatus = "active"
	RegionalStylistGroupStatusSuspended RegionalStylistGroupStatus = "suspended"
	RegionalStylistGroupStatusClosed    RegionalStylistGroupStatus = "closed"
)

// RegionalStylistGroup is the record of a regional stylist group and its current status.
type RegionalStylistGroup struct {
	Code       string
	Name       string
	FloorValue float64
	Rate       float64
	ListPrice  float64
	GraceDays  int
	Currency   string
	Weight     float64
	Limit      int
	Status     RegionalStylistGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalStylistGroup) IsTerminal() bool {
	switch r.Status {
	case RegionalStylistGroupStatusClosed:
		return true
	}
	return false
}

func (r *RegionalStylistGroup) CanMoveTo(next RegionalStylistGroupStatus) bool {
	switch r.Status {
	case RegionalStylistGroupStatusDraft:
		return next == RegionalStylistGroupStatusActive
	case RegionalStylistGroupStatusPending:
		switch next {
		case RegionalStylistGroupStatusActive:
			return true
		}
		return false
	case RegionalStylistGroupStatusActive:
		return next == RegionalStylistGroupStatusSuspended || next == RegionalStylistGroupStatusClosed
	case RegionalStylistGroupStatusSuspended:
		return next == RegionalStylistGroupStatusClosed
	}
	return false
}

func (r *RegionalStylistGroup) MoveTo(next RegionalStylistGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional stylist group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalStylistGroup) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RegionalStylistGroup) NetVolume() float64 {
	return math.Round((r.Weight+float64(r.Limit))*100) / 100
}

func (r *RegionalStylistGroup) Copy() *RegionalStylistGroup {
	return &RegionalStylistGroup{
		Code:       r.Code,
		Name:       r.Name,
		FloorValue: r.FloorValue,
		Rate:       r.Rate,
		ListPrice:  r.ListPrice,
		GraceDays:  r.GraceDays,
		Currency:   r.Currency,
		Weight:     r.Weight,
		Limit:      r.Limit,
		Status:     r.Status,
	}
}

func (r *RegionalStylistGroup) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalStylistGroup starts a regional stylist group in status draft.
func NewRegionalStylistGroup(code string, name string) *RegionalStylistGroup {
	return &RegionalStylistGroup{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		Rate:       0.0,
		ListPrice:  0.0,
		GraceDays:  0,
		Currency:   "",
		Weight:     0.0,
		Limit:      0,
		Status:     RegionalStylistGroupStatusDraft,
	}
}

// RegionalStylistGroupStore keeps regional stylist groups by code.
type RegionalStylistGroupStore interface {
	Find(code string) (*RegionalStylistGroup, bool)
	Save(item *RegionalStylistGroup)
	Remove(code string) bool
	List() []*RegionalStylistGroup
}

// MemoryRegionalStylistGroupStore keeps records in memory, in the order they were first saved.
type MemoryRegionalStylistGroupStore struct {
	Items map[string]*RegionalStylistGroup
	Order []string
}

var _ RegionalStylistGroupStore = (*MemoryRegionalStylistGroupStore)(nil)

func (m *MemoryRegionalStylistGroupStore) Find(code string) (*RegionalStylistGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalStylistGroupStore) Save(item *RegionalStylistGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalStylistGroupStore) Remove(code string) bool {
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

func (m *MemoryRegionalStylistGroupStore) List() []*RegionalStylistGroup {
	out := []*RegionalStylistGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalStylistGroupStore() RegionalStylistGroupStore {
	return &MemoryRegionalStylistGroupStore{Items: map[string]*RegionalStylistGroup{}, Order: []string{}}
}

// CachedRegionalStylistGroupStore serves reads from a short-lived cache in front of another store.
type CachedRegionalStylistGroupStore struct {
	Inner  RegionalStylistGroupStore
	Cache  *cache.TTLCache[*RegionalStylistGroup]
	Hits   int
	Misses int
}

var _ RegionalStylistGroupStore = (*CachedRegionalStylistGroupStore)(nil)

func (c *CachedRegionalStylistGroupStore) Find(code string) (*RegionalStylistGroup, bool) {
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

func (c *CachedRegionalStylistGroupStore) Save(item *RegionalStylistGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalStylistGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalStylistGroupStore) List() []*RegionalStylistGroup {
	return c.Inner.List()
}

func NewCachedRegionalStylistGroupStore(inner RegionalStylistGroupStore, ttl int, clockValue clock.Clock) RegionalStylistGroupStore {
	return &CachedRegionalStylistGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalStylistGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalStylistGroupQuery selects regional stylist groups. Empty fields match all.
type RegionalStylistGroupQuery struct {
	Name     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (r *RegionalStylistGroupQuery) Matches(item *RegionalStylistGroup) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Limit < r.MinLimit {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalStylistGroupQuery) Apply(items []*RegionalStylistGroup) []*RegionalStylistGroup {
	matched := collections.Filter(items, func(candidate *RegionalStylistGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalStylistGroups(store RegionalStylistGroupStore, query *RegionalStylistGroupQuery) []*RegionalStylistGroup {
	return query.Apply(store.List())
}

// RegionalStylistGroupView how screens and exports show a regional stylist group.
type RegionalStylistGroupView struct {
	Code          string
	Name          string
	FloorValue    string
	RateText      string
	ListPrice     string
	GraceDaysText string
	Currency      string
	WeightText    string
	Limit         string
	StatusLabel   string
}

func ToRegionalStylistGroupView(item *RegionalStylistGroup) *RegionalStylistGroupView {
	return &RegionalStylistGroupView{
		Code:          text.Truncate(item.Code, 40),
		Name:          item.Name,
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		RateText:      strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Currency:      item.Currency,
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Limit:         strconv.Itoa(item.Limit),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalStylistGroupViews(items []*RegionalStylistGroup) []*RegionalStylistGroupView {
	views := []*RegionalStylistGroupView{}
	for _, item := range items {
		views = append(views, ToRegionalStylistGroupView(item))
	}
	return views
}

func SumRegionalStylistGroupView(view *RegionalStylistGroupView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedFloorValue + parsedRate + parsedListPrice, nil
}

// ClassifyRegionalStylistGroup names the band a regional stylist group score falls in.
func ClassifyRegionalStylistGroup(score float64) string {
	if score < 23.9 {
		return "minimal"
	}
	if score < 54.5 {
		return "critical"
	}
	if score < 84.1 {
		return "low"
	}
	return "medium"
}

func MergeRegionalStylistGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalStylistGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
