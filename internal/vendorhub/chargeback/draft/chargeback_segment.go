package draft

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

// ChargebackSegmentStatus where a chargeback segment is in its life cycle.
type ChargebackSegmentStatus string

const (
	ChargebackSegmentStatusOpen     ChargebackSegmentStatus = "open"
	ChargebackSegmentStatusInReview ChargebackSegmentStatus = "in_review"
	ChargebackSegmentStatusResolved ChargebackSegmentStatus = "resolved"
	ChargebackSegmentStatusReopened ChargebackSegmentStatus = "reopened"
	ChargebackSegmentStatusArchived ChargebackSegmentStatus = "archived"
)

// ChargebackSegment is the record of a chargeback segment and its current status.
type ChargebackSegment struct {
	Code         string
	Name         string
	Threshold    float64
	Budget       float64
	Priority     int
	Source       string
	ReorderPoint int
	Status       ChargebackSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackSegment) IsTerminal() bool {
	switch c.Status {
	case ChargebackSegmentStatusArchived:
		return true
	}
	return false
}

func (c *ChargebackSegment) CanMoveTo(next ChargebackSegmentStatus) bool {
	switch c.Status {
	case ChargebackSegmentStatusOpen:
		return next == ChargebackSegmentStatusResolved
	case ChargebackSegmentStatusInReview:
		switch next {
		case ChargebackSegmentStatusResolved:
			return true
		}
		return false
	case ChargebackSegmentStatusResolved:
		switch next {
		case ChargebackSegmentStatusReopened, ChargebackSegmentStatusArchived:
			return true
		}
		return false
	case ChargebackSegmentStatusReopened:
		switch next {
		case ChargebackSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackSegment) MoveTo(next ChargebackSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackSegment) Label() string {
	return fmt.Sprintf("%v %v", "chargeback segment", c.Code)
}

func (c *ChargebackSegment) NetExposure() float64 {
	return math.Round((float64(c.ReorderPoint)-c.Threshold)*100) / 100
}

func (c *ChargebackSegment) Copy() *ChargebackSegment {
	return &ChargebackSegment{
		Code:         c.Code,
		Name:         c.Name,
		Threshold:    c.Threshold,
		Budget:       c.Budget,
		Priority:     c.Priority,
		Source:       c.Source,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *ChargebackSegment) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackSegment starts a chargeback segment in status open.
func NewChargebackSegment(code string, name string) *ChargebackSegment {
	return &ChargebackSegment{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		Budget:       0.0,
		Priority:     0,
		Source:       "",
		ReorderPoint: 0,
		Status:       ChargebackSegmentStatusOpen,
	}
}

// ChargebackSegmentStore keeps chargeback segments by code.
type ChargebackSegmentStore interface {
	Find(code string) (*ChargebackSegment, bool)
	Save(item *ChargebackSegment)
	Remove(code string) bool
	List() []*ChargebackSegment
}

// MemoryChargebackSegmentStore keeps records in memory, in the order they were first saved.
type MemoryChargebackSegmentStore struct {
	Items map[string]*ChargebackSegment
	Order []string
}

var _ ChargebackSegmentStore = (*MemoryChargebackSegmentStore)(nil)

func (m *MemoryChargebackSegmentStore) Find(code string) (*ChargebackSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackSegmentStore) Save(item *ChargebackSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackSegmentStore) Remove(code string) bool {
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

func (m *MemoryChargebackSegmentStore) List() []*ChargebackSegment {
	out := []*ChargebackSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackSegmentStore() ChargebackSegmentStore {
	return &MemoryChargebackSegmentStore{Items: map[string]*ChargebackSegment{}, Order: []string{}}
}

// CachedChargebackSegmentStore serves reads from a short-lived cache in front of another store.
type CachedChargebackSegmentStore struct {
	Inner  ChargebackSegmentStore
	Cache  *cache.TTLCache[*ChargebackSegment]
	Hits   int
	Misses int
}

var _ ChargebackSegmentStore = (*CachedChargebackSegmentStore)(nil)

func (c *CachedChargebackSegmentStore) Find(code string) (*ChargebackSegment, bool) {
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

func (c *CachedChargebackSegmentStore) Save(item *ChargebackSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackSegmentStore) List() []*ChargebackSegment {
	return c.Inner.List()
}

func NewCachedChargebackSegmentStore(inner ChargebackSegmentStore, ttl int, clockValue clock.Clock) ChargebackSegmentStore {
	return &CachedChargebackSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackSegmentQuery selects chargeback segments. Empty fields match all.
type ChargebackSegmentQuery struct {
	Source       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *ChargebackSegmentQuery) Matches(item *ChargebackSegment) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackSegmentQuery) Apply(items []*ChargebackSegment) []*ChargebackSegment {
	matched := collections.Filter(items, func(candidate *ChargebackSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackSegments(store ChargebackSegmentStore, query *ChargebackSegmentQuery) []*ChargebackSegment {
	return query.Apply(store.List())
}

// ChargebackSegmentView how screens and exports show a chargeback segment.
type ChargebackSegmentView struct {
	CodeText     string
	Name         string
	Threshold    string
	BudgetText   string
	Priority     string
	Source       string
	ReorderPoint string
	StatusLabel  string
}

func ToChargebackSegmentView(item *ChargebackSegment) *ChargebackSegmentView {
	return &ChargebackSegmentView{
		CodeText:     item.Code,
		Name:         item.Name,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Priority:     strconv.Itoa(item.Priority),
		Source:       item.Source,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackSegmentViews(items []*ChargebackSegment) []*ChargebackSegmentView {
	views := []*ChargebackSegmentView{}
	for _, item := range items {
		views = append(views, ToChargebackSegmentView(item))
	}
	return views
}

func SumChargebackSegmentView(view *ChargebackSegmentView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedThreshold + parsedBudget + float64(parsedPriority), nil
}

// ChargebackSegmentReport totals of chargeback segments by source.
type ChargebackSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildChargebackSegmentReport(title string, items []*ChargebackSegment, clockValue clock.Clock) *ChargebackSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &ChargebackSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ChargebackSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyChargebackSegment names the band a chargeback segment score falls in.
func ClassifyChargebackSegment(score float64) string {
	if score < 13.6 {
		return "medium"
	}
	if score < 80.0 {
		return "high"
	}
	return "watch"
}

func ChargebackSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChargebackSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
