package snapshot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledVarianceRecordStatus where a scheduled variance record is in its life cycle.
type ScheduledVarianceRecordStatus string

const (
	ScheduledVarianceRecordStatusNew     ScheduledVarianceRecordStatus = "new"
	ScheduledVarianceRecordStatusQueued  ScheduledVarianceRecordStatus = "queued"
	ScheduledVarianceRecordStatusRunning ScheduledVarianceRecordStatus = "running"
	ScheduledVarianceRecordStatusDone    ScheduledVarianceRecordStatus = "done"
	ScheduledVarianceRecordStatusFailed  ScheduledVarianceRecordStatus = "failed"
)

// ScheduledVarianceRecord is a scheduled variance record as the variance team keeps it.
type ScheduledVarianceRecord struct {
	Code      string
	Name      string
	Timezone  string
	UnitPrice float64
	Visible   bool
	Status    ScheduledVarianceRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledVarianceRecord) IsTerminal() bool {
	switch s.Status {
	case ScheduledVarianceRecordStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledVarianceRecord) CanMoveTo(next ScheduledVarianceRecordStatus) bool {
	switch s.Status {
	case ScheduledVarianceRecordStatusNew:
		return next == ScheduledVarianceRecordStatusQueued || next == ScheduledVarianceRecordStatusDone
	case ScheduledVarianceRecordStatusQueued:
		return next == ScheduledVarianceRecordStatusDone || next == ScheduledVarianceRecordStatusFailed
	case ScheduledVarianceRecordStatusRunning:
		switch next {
		case ScheduledVarianceRecordStatusDone:
			return true
		}
		return false
	case ScheduledVarianceRecordStatusDone:
		switch next {
		case ScheduledVarianceRecordStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledVarianceRecord) MoveTo(next ScheduledVarianceRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled variance record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledVarianceRecord) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledVarianceRecord) MeasuredValue() float64 {
	return s.UnitPrice
}

func (s *ScheduledVarianceRecord) Copy() *ScheduledVarianceRecord {
	return &ScheduledVarianceRecord{
		Code:      s.Code,
		Name:      s.Name,
		Timezone:  s.Timezone,
		UnitPrice: s.UnitPrice,
		Visible:   s.Visible,
		Status:    s.Status,
	}
}

func (s *ScheduledVarianceRecord) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledVarianceRecord starts a scheduled variance record in status new.
func NewScheduledVarianceRecord(code string, name string) *ScheduledVarianceRecord {
	return &ScheduledVarianceRecord{
		Code:      code,
		Name:      name,
		Timezone:  "",
		UnitPrice: 0.0,
		Visible:   false,
		Status:    ScheduledVarianceRecordStatusNew,
	}
}

// ScheduledVarianceRecordStore keeps scheduled variance records by code.
type ScheduledVarianceRecordStore interface {
	Find(code string) (*ScheduledVarianceRecord, bool)
	Save(item *ScheduledVarianceRecord)
	Remove(code string) bool
	List() []*ScheduledVarianceRecord
}

// MemoryScheduledVarianceRecordStore keeps records in memory, in the order they were first saved.
type MemoryScheduledVarianceRecordStore struct {
	Items map[string]*ScheduledVarianceRecord
	Order []string
}

var _ ScheduledVarianceRecordStore = (*MemoryScheduledVarianceRecordStore)(nil)

func (m *MemoryScheduledVarianceRecordStore) Find(code string) (*ScheduledVarianceRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledVarianceRecordStore) Save(item *ScheduledVarianceRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledVarianceRecordStore) Remove(code string) bool {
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

func (m *MemoryScheduledVarianceRecordStore) List() []*ScheduledVarianceRecord {
	out := []*ScheduledVarianceRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledVarianceRecordStore() ScheduledVarianceRecordStore {
	return &MemoryScheduledVarianceRecordStore{Items: map[string]*ScheduledVarianceRecord{}, Order: []string{}}
}

// CachedScheduledVarianceRecordStore serves reads from a short-lived cache in front of another store.
type CachedScheduledVarianceRecordStore struct {
	Inner  ScheduledVarianceRecordStore
	Cache  *cache.TTLCache[*ScheduledVarianceRecord]
	Hits   int
	Misses int
}

var _ ScheduledVarianceRecordStore = (*CachedScheduledVarianceRecordStore)(nil)

func (c *CachedScheduledVarianceRecordStore) Find(code string) (*ScheduledVarianceRecord, bool) {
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

func (c *CachedScheduledVarianceRecordStore) Save(item *ScheduledVarianceRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledVarianceRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledVarianceRecordStore) List() []*ScheduledVarianceRecord {
	return c.Inner.List()
}

func NewCachedScheduledVarianceRecordStore(inner ScheduledVarianceRecordStore, ttl int, clockValue clock.Clock) ScheduledVarianceRecordStore {
	return &CachedScheduledVarianceRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledVarianceRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledVarianceRecordQuery selects scheduled variance records. Empty fields match all.
type ScheduledVarianceRecordQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (s *ScheduledVarianceRecordQuery) Matches(item *ScheduledVarianceRecord) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.UnitPrice < s.MinUnitPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledVarianceRecordQuery) Apply(items []*ScheduledVarianceRecord) []*ScheduledVarianceRecord {
	matched := collections.Filter(items, func(candidate *ScheduledVarianceRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledVarianceRecords(store ScheduledVarianceRecordStore, query *ScheduledVarianceRecordQuery) []*ScheduledVarianceRecord {
	return query.Apply(store.List())
}

// ScheduledVarianceRecordView how screens and exports show a scheduled variance record.
type ScheduledVarianceRecordView struct {
	CodeText     string
	Name         string
	TimezoneText string
	UnitPrice    string
	Visible      string
	StatusLabel  string
}

func ToScheduledVarianceRecordView(item *ScheduledVarianceRecord) *ScheduledVarianceRecordView {
	return &ScheduledVarianceRecordView{
		CodeText:     text.Truncate(item.Code, 80),
		Name:         text.Truncate(item.Name, 40),
		TimezoneText: item.Timezone,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledVarianceRecordViews(items []*ScheduledVarianceRecord) []*ScheduledVarianceRecordView {
	views := []*ScheduledVarianceRecordView{}
	for _, item := range items {
		views = append(views, ToScheduledVarianceRecordView(item))
	}
	return views
}

func SumScheduledVarianceRecordView(view *ScheduledVarianceRecordView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// ScheduledVarianceRecordReport totals of scheduled variance records by name.
type ScheduledVarianceRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledVarianceRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledVarianceRecordReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledVarianceRecordReport(title string, items []*ScheduledVarianceRecord, clockValue clock.Clock) *ScheduledVarianceRecordReport {
	groups := collections.GroupBy(items, func(entry *ScheduledVarianceRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledVarianceRecord) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledVarianceRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledVarianceRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledVarianceRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
