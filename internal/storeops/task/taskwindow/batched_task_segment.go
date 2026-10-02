package taskwindow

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

// BatchedTaskSegmentStatus where a batched task segment is in its life cycle.
type BatchedTaskSegmentStatus string

const (
	BatchedTaskSegmentStatusOpen     BatchedTaskSegmentStatus = "open"
	BatchedTaskSegmentStatusInReview BatchedTaskSegmentStatus = "in_review"
	BatchedTaskSegmentStatusResolved BatchedTaskSegmentStatus = "resolved"
	BatchedTaskSegmentStatusReopened BatchedTaskSegmentStatus = "reopened"
	BatchedTaskSegmentStatusArchived BatchedTaskSegmentStatus = "archived"
)

// BatchedTaskSegment is one batched task segment, with what the planners need to act on it.
type BatchedTaskSegment struct {
	Code       string
	Title      string
	BatchSize  int
	BasketSize int
	PackSize   int
	Aisle      string
	Priority   int
	Active     bool
	Revision   int
	UpdatedAt  int
	Status     BatchedTaskSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedTaskSegment) IsTerminal() bool {
	switch b.Status {
	case BatchedTaskSegmentStatusArchived:
		return true
	}
	return false
}

func (b *BatchedTaskSegment) CanMoveTo(next BatchedTaskSegmentStatus) bool {
	switch b.Status {
	case BatchedTaskSegmentStatusOpen:
		return next == BatchedTaskSegmentStatusInReview
	case BatchedTaskSegmentStatusInReview:
		return next == BatchedTaskSegmentStatusResolved
	case BatchedTaskSegmentStatusResolved:
		return next == BatchedTaskSegmentStatusReopened
	case BatchedTaskSegmentStatusReopened:
		return next == BatchedTaskSegmentStatusArchived
	}
	return false
}

func (b *BatchedTaskSegment) MoveTo(next BatchedTaskSegmentStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched task segment %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	b.Revision += 1
	return nil
}

func (b *BatchedTaskSegment) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BatchedTaskSegment) NetLoad() float64 {
	return math.Round(float64(b.BatchSize)*float64(b.Priority)*100) / 100
}

func (b *BatchedTaskSegment) Copy() *BatchedTaskSegment {
	return &BatchedTaskSegment{
		Code:       b.Code,
		Title:      b.Title,
		BatchSize:  b.BatchSize,
		BasketSize: b.BasketSize,
		PackSize:   b.PackSize,
		Aisle:      b.Aisle,
		Priority:   b.Priority,
		Active:     b.Active,
		Revision:   b.Revision,
		UpdatedAt:  b.UpdatedAt,
		Status:     b.Status,
	}
}

func (b *BatchedTaskSegment) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedTaskSegment starts a batched task segment in status open.
func NewBatchedTaskSegment(code string, title string) *BatchedTaskSegment {
	return &BatchedTaskSegment{
		Code:       code,
		Title:      title,
		BatchSize:  0,
		BasketSize: 0,
		PackSize:   0,
		Aisle:      "",
		Priority:   0,
		Active:     false,
		Revision:   0,
		UpdatedAt:  0,
		Status:     BatchedTaskSegmentStatusOpen,
	}
}

// BatchedTaskSegmentStore keeps batched task segments by code.
type BatchedTaskSegmentStore interface {
	Find(code string) (*BatchedTaskSegment, bool)
	Save(item *BatchedTaskSegment)
	Remove(code string) bool
	List() []*BatchedTaskSegment
}

// MemoryBatchedTaskSegmentStore keeps records in memory, in the order they were first saved.
type MemoryBatchedTaskSegmentStore struct {
	Items map[string]*BatchedTaskSegment
	Order []string
}

var _ BatchedTaskSegmentStore = (*MemoryBatchedTaskSegmentStore)(nil)

func (m *MemoryBatchedTaskSegmentStore) Find(code string) (*BatchedTaskSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedTaskSegmentStore) Save(item *BatchedTaskSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedTaskSegmentStore) Remove(code string) bool {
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

func (m *MemoryBatchedTaskSegmentStore) List() []*BatchedTaskSegment {
	out := []*BatchedTaskSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedTaskSegmentStore() BatchedTaskSegmentStore {
	return &MemoryBatchedTaskSegmentStore{Items: map[string]*BatchedTaskSegment{}, Order: []string{}}
}

// CachedBatchedTaskSegmentStore serves reads from a short-lived cache in front of another store.
type CachedBatchedTaskSegmentStore struct {
	Inner  BatchedTaskSegmentStore
	Cache  *cache.TTLCache[*BatchedTaskSegment]
	Hits   int
	Misses int
}

var _ BatchedTaskSegmentStore = (*CachedBatchedTaskSegmentStore)(nil)

func (c *CachedBatchedTaskSegmentStore) Find(code string) (*BatchedTaskSegment, bool) {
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

func (c *CachedBatchedTaskSegmentStore) Save(item *BatchedTaskSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedTaskSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedTaskSegmentStore) List() []*BatchedTaskSegment {
	return c.Inner.List()
}

func NewCachedBatchedTaskSegmentStore(inner BatchedTaskSegmentStore, ttl int, clockValue clock.Clock) BatchedTaskSegmentStore {
	return &CachedBatchedTaskSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedTaskSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedTaskSegmentQuery selects batched task segments. Empty fields match all.
type BatchedTaskSegmentQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (b *BatchedTaskSegmentQuery) Matches(item *BatchedTaskSegment) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.UpdatedAt < b.MinUpdatedAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedTaskSegmentQuery) Apply(items []*BatchedTaskSegment) []*BatchedTaskSegment {
	matched := collections.Filter(items, func(candidate *BatchedTaskSegment) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedTaskSegments(store BatchedTaskSegmentStore, query *BatchedTaskSegmentQuery) []*BatchedTaskSegment {
	return query.Apply(store.List())
}

// BatchedTaskSegmentView how screens and exports show a batched task segment.
type BatchedTaskSegmentView struct {
	CodeText     string
	TitleText    string
	BatchSize    string
	BasketSize   string
	PackSizeText string
	Aisle        string
	Priority     string
	Active       string
	Revision     string
	UpdatedAt    string
	StatusLabel  string
}

func ToBatchedTaskSegmentView(item *BatchedTaskSegment) *BatchedTaskSegmentView {
	return &BatchedTaskSegmentView{
		CodeText:     text.Truncate(item.Code, 40),
		TitleText:    text.Truncate(item.Title, 80),
		BatchSize:    strconv.Itoa(item.BatchSize),
		BasketSize:   strconv.Itoa(item.BasketSize),
		PackSizeText: strconv.Itoa(item.PackSize),
		Aisle:        item.Aisle,
		Priority:     strconv.Itoa(item.Priority),
		Active:       fmt.Sprintf("%v", item.Active),
		Revision:     strconv.Itoa(item.Revision),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedTaskSegmentViews(items []*BatchedTaskSegment) []*BatchedTaskSegmentView {
	views := []*BatchedTaskSegmentView{}
	for _, item := range items {
		views = append(views, ToBatchedTaskSegmentView(item))
	}
	return views
}

func SumBatchedTaskSegmentView(view *BatchedTaskSegmentView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedBasketSize) + float64(parsedPackSize), nil
}

// BatchedTaskSegmentReport totals of batched task segments by title.
type BatchedTaskSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedTaskSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedTaskSegmentReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedTaskSegmentReport(title string, items []*BatchedTaskSegment, clockValue clock.Clock) *BatchedTaskSegmentReport {
	groups := collections.GroupBy(items, func(entry *BatchedTaskSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedTaskSegment) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedTaskSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeBatchedTaskSegmentCode puts a batched task segment code in its canonical BTS- form.
func NormalizeBatchedTaskSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BTS-") {
		return clean
	}
	return fmt.Sprintf("BTS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedTaskSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func BatchedTaskSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
