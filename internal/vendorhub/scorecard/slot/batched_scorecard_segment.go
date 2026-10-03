package slot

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

// BatchedScorecardSegmentStatus where a batched scorecard segment is in its life cycle.
type BatchedScorecardSegmentStatus string

const (
	BatchedScorecardSegmentStatusOpen     BatchedScorecardSegmentStatus = "open"
	BatchedScorecardSegmentStatusInReview BatchedScorecardSegmentStatus = "in_review"
	BatchedScorecardSegmentStatusResolved BatchedScorecardSegmentStatus = "resolved"
	BatchedScorecardSegmentStatusReopened BatchedScorecardSegmentStatus = "reopened"
	BatchedScorecardSegmentStatusArchived BatchedScorecardSegmentStatus = "archived"
)

// BatchedScorecardSegment is a batched scorecard segment. Its code is unique within a tenant.
type BatchedScorecardSegment struct {
	Code         string
	Name         string
	ShelfCode    string
	Archived     bool
	Rate         float64
	Limit        int
	Pinned       bool
	BatchSize    int
	LeadTimeDays int
	VendorID     string
	Status       BatchedScorecardSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedScorecardSegment) IsTerminal() bool {
	switch b.Status {
	case BatchedScorecardSegmentStatusArchived:
		return true
	}
	return false
}

func (b *BatchedScorecardSegment) CanMoveTo(next BatchedScorecardSegmentStatus) bool {
	switch b.Status {
	case BatchedScorecardSegmentStatusOpen:
		return next == BatchedScorecardSegmentStatusInReview || next == BatchedScorecardSegmentStatusResolved
	case BatchedScorecardSegmentStatusInReview:
		switch next {
		case BatchedScorecardSegmentStatusReopened:
			return true
		}
		return false
	case BatchedScorecardSegmentStatusResolved:
		return next == BatchedScorecardSegmentStatusReopened || next == BatchedScorecardSegmentStatusArchived
	case BatchedScorecardSegmentStatusReopened:
		switch next {
		case BatchedScorecardSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedScorecardSegment) MoveTo(next BatchedScorecardSegmentStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched scorecard segment %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedScorecardSegment) Label() string {
	return fmt.Sprintf("%v %v", "batched scorecard segment", b.Code)
}

func (b *BatchedScorecardSegment) WeightedValue() float64 {
	return math.Round((float64(b.Limit)+b.Rate)*100) / 100
}

func (b *BatchedScorecardSegment) Copy() *BatchedScorecardSegment {
	return &BatchedScorecardSegment{
		Code:         b.Code,
		Name:         b.Name,
		ShelfCode:    b.ShelfCode,
		Archived:     b.Archived,
		Rate:         b.Rate,
		Limit:        b.Limit,
		Pinned:       b.Pinned,
		BatchSize:    b.BatchSize,
		LeadTimeDays: b.LeadTimeDays,
		VendorID:     b.VendorID,
		Status:       b.Status,
	}
}

func (b *BatchedScorecardSegment) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedScorecardSegment starts a batched scorecard segment in status open.
func NewBatchedScorecardSegment(code string, name string) *BatchedScorecardSegment {
	return &BatchedScorecardSegment{
		Code:         code,
		Name:         name,
		ShelfCode:    "",
		Archived:     false,
		Rate:         0.0,
		Limit:        0,
		Pinned:       false,
		BatchSize:    0,
		LeadTimeDays: 0,
		VendorID:     "",
		Status:       BatchedScorecardSegmentStatusOpen,
	}
}

// BatchedScorecardSegmentStore keeps batched scorecard segments by code.
type BatchedScorecardSegmentStore interface {
	Find(code string) (*BatchedScorecardSegment, bool)
	Save(item *BatchedScorecardSegment)
	Remove(code string) bool
	List() []*BatchedScorecardSegment
}

// MemoryBatchedScorecardSegmentStore keeps records in memory, in the order they were first saved.
type MemoryBatchedScorecardSegmentStore struct {
	Items map[string]*BatchedScorecardSegment
	Order []string
}

var _ BatchedScorecardSegmentStore = (*MemoryBatchedScorecardSegmentStore)(nil)

func (m *MemoryBatchedScorecardSegmentStore) Find(code string) (*BatchedScorecardSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedScorecardSegmentStore) Save(item *BatchedScorecardSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedScorecardSegmentStore) Remove(code string) bool {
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

func (m *MemoryBatchedScorecardSegmentStore) List() []*BatchedScorecardSegment {
	out := []*BatchedScorecardSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedScorecardSegmentStore() BatchedScorecardSegmentStore {
	return &MemoryBatchedScorecardSegmentStore{Items: map[string]*BatchedScorecardSegment{}, Order: []string{}}
}

// CachedBatchedScorecardSegmentStore serves reads from a short-lived cache in front of another store.
type CachedBatchedScorecardSegmentStore struct {
	Inner  BatchedScorecardSegmentStore
	Cache  *cache.TTLCache[*BatchedScorecardSegment]
	Hits   int
	Misses int
}

var _ BatchedScorecardSegmentStore = (*CachedBatchedScorecardSegmentStore)(nil)

func (c *CachedBatchedScorecardSegmentStore) Find(code string) (*BatchedScorecardSegment, bool) {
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

func (c *CachedBatchedScorecardSegmentStore) Save(item *BatchedScorecardSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedScorecardSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedScorecardSegmentStore) List() []*BatchedScorecardSegment {
	return c.Inner.List()
}

func NewCachedBatchedScorecardSegmentStore(inner BatchedScorecardSegmentStore, ttl int, clockValue clock.Clock) BatchedScorecardSegmentStore {
	return &CachedBatchedScorecardSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedScorecardSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedScorecardSegmentQuery selects batched scorecard segments. Empty fields match all.
type BatchedScorecardSegmentQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (b *BatchedScorecardSegmentQuery) Matches(item *BatchedScorecardSegment) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.LeadTimeDays < b.MinLeadTimeDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedScorecardSegmentQuery) Apply(items []*BatchedScorecardSegment) []*BatchedScorecardSegment {
	matched := collections.Filter(items, func(candidate *BatchedScorecardSegment) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedScorecardSegments(store BatchedScorecardSegmentStore, query *BatchedScorecardSegmentQuery) []*BatchedScorecardSegment {
	return query.Apply(store.List())
}

// BatchedScorecardSegmentView how screens and exports show a batched scorecard segment.
type BatchedScorecardSegmentView struct {
	CodeText     string
	Name         string
	ShelfCode    string
	ArchivedText string
	Rate         string
	Limit        string
	Pinned       string
	BatchSize    string
	LeadTimeDays string
	VendorIDText string
	StatusLabel  string
}

func ToBatchedScorecardSegmentView(item *BatchedScorecardSegment) *BatchedScorecardSegmentView {
	return &BatchedScorecardSegmentView{
		CodeText:     item.Code,
		Name:         item.Name,
		ShelfCode:    text.Truncate(item.ShelfCode, 120),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		BatchSize:    strconv.Itoa(item.BatchSize),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		VendorIDText: item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedScorecardSegmentViews(items []*BatchedScorecardSegment) []*BatchedScorecardSegmentView {
	views := []*BatchedScorecardSegmentView{}
	for _, item := range items {
		views = append(views, ToBatchedScorecardSegmentView(item))
	}
	return views
}

func SumBatchedScorecardSegmentView(view *BatchedScorecardSegmentView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedRate + float64(parsedLimit) + float64(parsedBatchSize), nil
}

// BatchedScorecardSegmentReport totals of batched scorecard segments by name.
type BatchedScorecardSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedScorecardSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedScorecardSegmentReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"name", "count", "total", "share"})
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

func BuildBatchedScorecardSegmentReport(title string, items []*BatchedScorecardSegment, clockValue clock.Clock) *BatchedScorecardSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &BatchedScorecardSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeBatchedScorecardSegmentCode puts a batched scorecard segment code in its canonical BSS- form.
func NormalizeBatchedScorecardSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BSS-") {
		return clean
	}
	return fmt.Sprintf("BSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedScorecardSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeBatchedScorecardSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// BatchedScorecardSegmentBudgetFit counts how many amounts fit in a budget of 80333.0, in order.
func BatchedScorecardSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80333.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
