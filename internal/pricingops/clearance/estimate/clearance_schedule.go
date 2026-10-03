package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceScheduleStatus where a clearance schedule is in its life cycle.
type ClearanceScheduleStatus string

const (
	ClearanceScheduleStatusProposed  ClearanceScheduleStatus = "proposed"
	ClearanceScheduleStatusApproved  ClearanceScheduleStatus = "approved"
	ClearanceScheduleStatusRejected  ClearanceScheduleStatus = "rejected"
	ClearanceScheduleStatusWithdrawn ClearanceScheduleStatus = "withdrawn"
)

// ClearanceSchedule is the record of a clearance schedule and its current status.
type ClearanceSchedule struct {
	Code     string
	Name     string
	Reviewer string
	Currency string
	Score    float64
	Status   ClearanceScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceSchedule) IsTerminal() bool {
	switch c.Status {
	case ClearanceScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClearanceSchedule) CanMoveTo(next ClearanceScheduleStatus) bool {
	switch c.Status {
	case ClearanceScheduleStatusProposed:
		return next == ClearanceScheduleStatusApproved || next == ClearanceScheduleStatusWithdrawn
	case ClearanceScheduleStatusApproved:
		return next == ClearanceScheduleStatusRejected || next == ClearanceScheduleStatusWithdrawn
	case ClearanceScheduleStatusRejected:
		return next == ClearanceScheduleStatusWithdrawn
	}
	return false
}

func (c *ClearanceSchedule) MoveTo(next ClearanceScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceSchedule) Label() string {
	return fmt.Sprintf("%v %v", "clearance schedule", c.Code)
}

func (c *ClearanceSchedule) MeasuredValue() float64 {
	return c.Score
}

func (c *ClearanceSchedule) Copy() *ClearanceSchedule {
	return &ClearanceSchedule{
		Code:     c.Code,
		Name:     c.Name,
		Reviewer: c.Reviewer,
		Currency: c.Currency,
		Score:    c.Score,
		Status:   c.Status,
	}
}

func (c *ClearanceSchedule) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClearanceSchedule starts a clearance schedule in status proposed.
func NewClearanceSchedule(code string, name string) *ClearanceSchedule {
	return &ClearanceSchedule{
		Code:     code,
		Name:     name,
		Reviewer: "",
		Currency: "",
		Score:    0.0,
		Status:   ClearanceScheduleStatusProposed,
	}
}

// ClearanceScheduleStore keeps clearance schedules by code.
type ClearanceScheduleStore interface {
	Find(code string) (*ClearanceSchedule, bool)
	Save(item *ClearanceSchedule)
	Remove(code string) bool
	List() []*ClearanceSchedule
}

// MemoryClearanceScheduleStore keeps records in memory, in the order they were first saved.
type MemoryClearanceScheduleStore struct {
	Items map[string]*ClearanceSchedule
	Order []string
}

var _ ClearanceScheduleStore = (*MemoryClearanceScheduleStore)(nil)

func (m *MemoryClearanceScheduleStore) Find(code string) (*ClearanceSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceScheduleStore) Save(item *ClearanceSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceScheduleStore) Remove(code string) bool {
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

func (m *MemoryClearanceScheduleStore) List() []*ClearanceSchedule {
	out := []*ClearanceSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceScheduleStore() ClearanceScheduleStore {
	return &MemoryClearanceScheduleStore{Items: map[string]*ClearanceSchedule{}, Order: []string{}}
}

// CachedClearanceScheduleStore serves reads from a short-lived cache in front of another store.
type CachedClearanceScheduleStore struct {
	Inner  ClearanceScheduleStore
	Cache  *cache.TTLCache[*ClearanceSchedule]
	Hits   int
	Misses int
}

var _ ClearanceScheduleStore = (*CachedClearanceScheduleStore)(nil)

func (c *CachedClearanceScheduleStore) Find(code string) (*ClearanceSchedule, bool) {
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

func (c *CachedClearanceScheduleStore) Save(item *ClearanceSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceScheduleStore) List() []*ClearanceSchedule {
	return c.Inner.List()
}

func NewCachedClearanceScheduleStore(inner ClearanceScheduleStore, ttl int, clockValue clock.Clock) ClearanceScheduleStore {
	return &CachedClearanceScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceScheduleQuery selects clearance schedules. Empty fields match all.
type ClearanceScheduleQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ClearanceScheduleQuery) Matches(item *ClearanceSchedule) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceScheduleQuery) Apply(items []*ClearanceSchedule) []*ClearanceSchedule {
	matched := collections.Filter(items, func(candidate *ClearanceSchedule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceSchedules(store ClearanceScheduleStore, query *ClearanceScheduleQuery) []*ClearanceSchedule {
	return query.Apply(store.List())
}

// ClearanceScheduleReport totals of clearance schedules by name.
type ClearanceScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceScheduleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClearanceScheduleReport(title string, items []*ClearanceSchedule, clockValue clock.Clock) *ClearanceScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ClearanceScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeClearanceScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClearanceScheduleBudgetFit counts how many amounts fit in a budget of 35675.0, in order.
func ClearanceScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35675.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClearanceScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyClearanceSchedule names the band a clearance schedule score falls in.
func ClassifyClearanceSchedule(score float64) string {
	if score < 20.1 {
		return "medium"
	}
	if score < 60.8 {
		return "high"
	}
	if score < 61.0 {
		return "critical"
	}
	return "watch"
}
