package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalRebateAllocationStatus where a seasonal rebate allocation is in its life cycle.
type SeasonalRebateAllocationStatus string

const (
	SeasonalRebateAllocationStatusOpen     SeasonalRebateAllocationStatus = "open"
	SeasonalRebateAllocationStatusInReview SeasonalRebateAllocationStatus = "in_review"
	SeasonalRebateAllocationStatusResolved SeasonalRebateAllocationStatus = "resolved"
	SeasonalRebateAllocationStatusReopened SeasonalRebateAllocationStatus = "reopened"
	SeasonalRebateAllocationStatusArchived SeasonalRebateAllocationStatus = "archived"
)

// SeasonalRebateAllocation is the record of a seasonal rebate allocation and its current status.
type SeasonalRebateAllocation struct {
	Code       string
	Label      string
	Notes      string
	Revision   int
	FloorValue float64
	Visible    bool
	Status     SeasonalRebateAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalRebateAllocation) IsTerminal() bool {
	switch s.Status {
	case SeasonalRebateAllocationStatusArchived:
		return true
	}
	return false
}

func (s *SeasonalRebateAllocation) CanMoveTo(next SeasonalRebateAllocationStatus) bool {
	switch s.Status {
	case SeasonalRebateAllocationStatusOpen:
		return next == SeasonalRebateAllocationStatusArchived
	case SeasonalRebateAllocationStatusInReview:
		switch next {
		case SeasonalRebateAllocationStatusResolved, SeasonalRebateAllocationStatusArchived:
			return true
		}
		return false
	case SeasonalRebateAllocationStatusResolved:
		return next == SeasonalRebateAllocationStatusReopened || next == SeasonalRebateAllocationStatusArchived
	case SeasonalRebateAllocationStatusReopened:
		return next == SeasonalRebateAllocationStatusArchived
	}
	return false
}

func (s *SeasonalRebateAllocation) MoveTo(next SeasonalRebateAllocationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal rebate allocation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SeasonalRebateAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SeasonalRebateAllocation) ProjectedTotal() float64 {
	return math.Round(float64(s.Revision)*s.FloorValue*100) / 100
}

func (s *SeasonalRebateAllocation) Copy() *SeasonalRebateAllocation {
	return &SeasonalRebateAllocation{
		Code:       s.Code,
		Label:      s.Label,
		Notes:      s.Notes,
		Revision:   s.Revision,
		FloorValue: s.FloorValue,
		Visible:    s.Visible,
		Status:     s.Status,
	}
}

func (s *SeasonalRebateAllocation) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalRebateAllocation starts a seasonal rebate allocation in status open.
func NewSeasonalRebateAllocation(code string, label string) *SeasonalRebateAllocation {
	return &SeasonalRebateAllocation{
		Code:       code,
		Label:      label,
		Notes:      "",
		Revision:   0,
		FloorValue: 0.0,
		Visible:    false,
		Status:     SeasonalRebateAllocationStatusOpen,
	}
}

// SeasonalRebateAllocationStore keeps seasonal rebate allocations by code.
type SeasonalRebateAllocationStore interface {
	Find(code string) (*SeasonalRebateAllocation, bool)
	Save(item *SeasonalRebateAllocation)
	Remove(code string) bool
	List() []*SeasonalRebateAllocation
}

// MemorySeasonalRebateAllocationStore keeps records in memory, in the order they were first saved.
type MemorySeasonalRebateAllocationStore struct {
	Items map[string]*SeasonalRebateAllocation
	Order []string
}

var _ SeasonalRebateAllocationStore = (*MemorySeasonalRebateAllocationStore)(nil)

func (m *MemorySeasonalRebateAllocationStore) Find(code string) (*SeasonalRebateAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalRebateAllocationStore) Save(item *SeasonalRebateAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalRebateAllocationStore) Remove(code string) bool {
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

func (m *MemorySeasonalRebateAllocationStore) List() []*SeasonalRebateAllocation {
	out := []*SeasonalRebateAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalRebateAllocationStore() SeasonalRebateAllocationStore {
	return &MemorySeasonalRebateAllocationStore{
		Items: map[string]*SeasonalRebateAllocation{},
		Order: []string{},
	}
}

// CachedSeasonalRebateAllocationStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalRebateAllocationStore struct {
	Inner  SeasonalRebateAllocationStore
	Cache  *cache.TTLCache[*SeasonalRebateAllocation]
	Hits   int
	Misses int
}

var _ SeasonalRebateAllocationStore = (*CachedSeasonalRebateAllocationStore)(nil)

func (c *CachedSeasonalRebateAllocationStore) Find(code string) (*SeasonalRebateAllocation, bool) {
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

func (c *CachedSeasonalRebateAllocationStore) Save(item *SeasonalRebateAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalRebateAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalRebateAllocationStore) List() []*SeasonalRebateAllocation {
	return c.Inner.List()
}

func NewCachedSeasonalRebateAllocationStore(inner SeasonalRebateAllocationStore, ttl int, clockValue clock.Clock) SeasonalRebateAllocationStore {
	return &CachedSeasonalRebateAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalRebateAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalRebateAllocationQuery selects seasonal rebate allocations. Empty fields match all.
type SeasonalRebateAllocationQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (s *SeasonalRebateAllocationQuery) Matches(item *SeasonalRebateAllocation) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.FloorValue < s.MinFloorValue {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalRebateAllocationQuery) Apply(items []*SeasonalRebateAllocation) []*SeasonalRebateAllocation {
	matched := collections.Filter(items, func(candidate *SeasonalRebateAllocation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalRebateAllocations(store SeasonalRebateAllocationStore, query *SeasonalRebateAllocationQuery) []*SeasonalRebateAllocation {
	return query.Apply(store.List())
}

// SeasonalRebateAllocationView how screens and exports show a seasonal rebate allocation.
type SeasonalRebateAllocationView struct {
	CodeText     string
	Label        string
	Notes        string
	RevisionText string
	FloorValue   string
	VisibleText  string
	StatusLabel  string
}

func ToSeasonalRebateAllocationView(item *SeasonalRebateAllocation) *SeasonalRebateAllocationView {
	return &SeasonalRebateAllocationView{
		CodeText:     item.Code,
		Label:        item.Label,
		Notes:        item.Notes,
		RevisionText: strconv.Itoa(item.Revision),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalRebateAllocationViews(items []*SeasonalRebateAllocation) []*SeasonalRebateAllocationView {
	views := []*SeasonalRebateAllocationView{}
	for _, item := range items {
		views = append(views, ToSeasonalRebateAllocationView(item))
	}
	return views
}

func SumSeasonalRebateAllocationView(view *SeasonalRebateAllocationView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedRevision) + parsedFloorValue, nil
}

// SeasonalRebateAllocationReport totals of seasonal rebate allocations by label.
type SeasonalRebateAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalRebateAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalRebateAllocationReport) Render() string {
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

func BuildSeasonalRebateAllocationReport(title string, items []*SeasonalRebateAllocation, clockValue clock.Clock) *SeasonalRebateAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &SeasonalRebateAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSeasonalRebateAllocation runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalRebateAllocation() int {
	policy := retry.DefaultPolicy("seasonal-rebate-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SeasonalRebateAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
