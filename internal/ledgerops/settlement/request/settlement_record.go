package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementRecordStatus where a settlement record is in its life cycle.
type SettlementRecordStatus string

const (
	SettlementRecordStatusPlanned    SettlementRecordStatus = "planned"
	SettlementRecordStatusScheduled  SettlementRecordStatus = "scheduled"
	SettlementRecordStatusInProgress SettlementRecordStatus = "in_progress"
	SettlementRecordStatusCompleted  SettlementRecordStatus = "completed"
	SettlementRecordStatusCancelled  SettlementRecordStatus = "cancelled"
)

// SettlementRecord is one settlement record, with what the planners need to act on it.
type SettlementRecord struct {
	Code     string
	Label    string
	Visible  bool
	Archived bool
	Cost     float64
	StoreID  string
	StartsAt int
	Status   SettlementRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementRecord) IsTerminal() bool {
	switch s.Status {
	case SettlementRecordStatusCancelled:
		return true
	}
	return false
}

func (s *SettlementRecord) CanMoveTo(next SettlementRecordStatus) bool {
	switch s.Status {
	case SettlementRecordStatusPlanned:
		return next == SettlementRecordStatusCancelled
	case SettlementRecordStatusScheduled:
		return next == SettlementRecordStatusCancelled
	case SettlementRecordStatusInProgress:
		return next == SettlementRecordStatusCompleted || next == SettlementRecordStatusCancelled
	case SettlementRecordStatusCompleted:
		switch next {
		case SettlementRecordStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementRecord) MoveTo(next SettlementRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementRecord) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SettlementRecord) AdjustedExposure() float64 {
	return math.Round((s.Cost-float64(s.StartsAt))*100) / 100
}

func (s *SettlementRecord) Copy() *SettlementRecord {
	return &SettlementRecord{
		Code:     s.Code,
		Label:    s.Label,
		Visible:  s.Visible,
		Archived: s.Archived,
		Cost:     s.Cost,
		StoreID:  s.StoreID,
		StartsAt: s.StartsAt,
		Status:   s.Status,
	}
}

func (s *SettlementRecord) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementRecord starts a settlement record in status planned.
func NewSettlementRecord(code string, label string) *SettlementRecord {
	return &SettlementRecord{
		Code:     code,
		Label:    label,
		Visible:  false,
		Archived: false,
		Cost:     0.0,
		StoreID:  "",
		StartsAt: 0,
		Status:   SettlementRecordStatusPlanned,
	}
}

// SettlementRecordStore keeps settlement records by code.
type SettlementRecordStore interface {
	Find(code string) (*SettlementRecord, bool)
	Save(item *SettlementRecord)
	Remove(code string) bool
	List() []*SettlementRecord
}

// MemorySettlementRecordStore keeps records in memory, in the order they were first saved.
type MemorySettlementRecordStore struct {
	Items map[string]*SettlementRecord
	Order []string
}

var _ SettlementRecordStore = (*MemorySettlementRecordStore)(nil)

func (m *MemorySettlementRecordStore) Find(code string) (*SettlementRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementRecordStore) Save(item *SettlementRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementRecordStore) Remove(code string) bool {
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

func (m *MemorySettlementRecordStore) List() []*SettlementRecord {
	out := []*SettlementRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementRecordStore() SettlementRecordStore {
	return &MemorySettlementRecordStore{Items: map[string]*SettlementRecord{}, Order: []string{}}
}

// CachedSettlementRecordStore serves reads from a short-lived cache in front of another store.
type CachedSettlementRecordStore struct {
	Inner  SettlementRecordStore
	Cache  *cache.TTLCache[*SettlementRecord]
	Hits   int
	Misses int
}

var _ SettlementRecordStore = (*CachedSettlementRecordStore)(nil)

func (c *CachedSettlementRecordStore) Find(code string) (*SettlementRecord, bool) {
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

func (c *CachedSettlementRecordStore) Save(item *SettlementRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementRecordStore) List() []*SettlementRecord {
	return c.Inner.List()
}

func NewCachedSettlementRecordStore(inner SettlementRecordStore, ttl int, clockValue clock.Clock) SettlementRecordStore {
	return &CachedSettlementRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementRecordQuery selects settlement records. Empty fields match all.
type SettlementRecordQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *SettlementRecordQuery) Matches(item *SettlementRecord) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementRecordQuery) Apply(items []*SettlementRecord) []*SettlementRecord {
	matched := collections.Filter(items, func(candidate *SettlementRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementRecords(store SettlementRecordStore, query *SettlementRecordQuery) []*SettlementRecord {
	return query.Apply(store.List())
}

// SettlementRecordView how screens and exports show a settlement record.
type SettlementRecordView struct {
	CodeText    string
	Label       string
	Visible     string
	Archived    string
	Cost        string
	StoreID     string
	StartsAt    string
	StatusLabel string
}

func ToSettlementRecordView(item *SettlementRecord) *SettlementRecordView {
	return &SettlementRecordView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 40),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StoreID:     text.Truncate(item.StoreID, 40),
		StartsAt:    strconv.Itoa(item.StartsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementRecordViews(items []*SettlementRecord) []*SettlementRecordView {
	views := []*SettlementRecordView{}
	for _, item := range items {
		views = append(views, ToSettlementRecordView(item))
	}
	return views
}

func SumSettlementRecordView(view *SettlementRecordView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedCost + float64(parsedStartsAt), nil
}

// SettlementRecordReport totals of settlement records by label.
type SettlementRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementRecordReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSettlementRecordReport(title string, items []*SettlementRecord, clockValue clock.Clock) *SettlementRecordReport {
	groups := collections.GroupBy(items, func(entry *SettlementRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SettlementRecord) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SettlementRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func SettlementRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func SettlementRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
