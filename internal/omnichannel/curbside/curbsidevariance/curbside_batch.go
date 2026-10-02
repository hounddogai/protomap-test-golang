package curbsidevariance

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

// CurbsideBatchStatus where a curbside batch is in its life cycle.
type CurbsideBatchStatus string

const (
	CurbsideBatchStatusDraft     CurbsideBatchStatus = "draft"
	CurbsideBatchStatusPending   CurbsideBatchStatus = "pending"
	CurbsideBatchStatusActive    CurbsideBatchStatus = "active"
	CurbsideBatchStatusSuspended CurbsideBatchStatus = "suspended"
	CurbsideBatchStatusClosed    CurbsideBatchStatus = "closed"
)

// CurbsideBatch is a curbside batch as the curbside team keeps it.
type CurbsideBatch struct {
	Code       string
	Title      string
	Sequence   int
	FloorValue float64
	Minimum    float64
	Currency   string
	Name       string
	Locale     string
	OwnerID    string
	Status     CurbsideBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideBatch) IsTerminal() bool {
	switch c.Status {
	case CurbsideBatchStatusClosed:
		return true
	}
	return false
}

func (c *CurbsideBatch) CanMoveTo(next CurbsideBatchStatus) bool {
	switch c.Status {
	case CurbsideBatchStatusDraft:
		return next == CurbsideBatchStatusActive
	case CurbsideBatchStatusPending:
		switch next {
		case CurbsideBatchStatusSuspended:
			return true
		}
		return false
	case CurbsideBatchStatusActive:
		switch next {
		case CurbsideBatchStatusSuspended, CurbsideBatchStatusClosed:
			return true
		}
		return false
	case CurbsideBatchStatusSuspended:
		return next == CurbsideBatchStatusClosed
	}
	return false
}

func (c *CurbsideBatch) MoveTo(next CurbsideBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideBatch) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CurbsideBatch) NetValue() float64 {
	return math.Round((c.FloorValue+float64(c.Sequence))*100) / 100
}

func (c *CurbsideBatch) Copy() *CurbsideBatch {
	return &CurbsideBatch{
		Code:       c.Code,
		Title:      c.Title,
		Sequence:   c.Sequence,
		FloorValue: c.FloorValue,
		Minimum:    c.Minimum,
		Currency:   c.Currency,
		Name:       c.Name,
		Locale:     c.Locale,
		OwnerID:    c.OwnerID,
		Status:     c.Status,
	}
}

func (c *CurbsideBatch) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCurbsideBatch starts a curbside batch in status draft.
func NewCurbsideBatch(code string, title string) *CurbsideBatch {
	return &CurbsideBatch{
		Code:       code,
		Title:      title,
		Sequence:   0,
		FloorValue: 0.0,
		Minimum:    0.0,
		Currency:   "",
		Name:       "",
		Locale:     "",
		OwnerID:    "",
		Status:     CurbsideBatchStatusDraft,
	}
}

// CurbsideBatchStore keeps curbside batches by code.
type CurbsideBatchStore interface {
	Find(code string) (*CurbsideBatch, bool)
	Save(item *CurbsideBatch)
	Remove(code string) bool
	List() []*CurbsideBatch
}

// MemoryCurbsideBatchStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideBatchStore struct {
	Items map[string]*CurbsideBatch
	Order []string
}

var _ CurbsideBatchStore = (*MemoryCurbsideBatchStore)(nil)

func (m *MemoryCurbsideBatchStore) Find(code string) (*CurbsideBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideBatchStore) Save(item *CurbsideBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideBatchStore) Remove(code string) bool {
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

func (m *MemoryCurbsideBatchStore) List() []*CurbsideBatch {
	out := []*CurbsideBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideBatchStore() CurbsideBatchStore {
	return &MemoryCurbsideBatchStore{Items: map[string]*CurbsideBatch{}, Order: []string{}}
}

// CachedCurbsideBatchStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideBatchStore struct {
	Inner  CurbsideBatchStore
	Cache  *cache.TTLCache[*CurbsideBatch]
	Hits   int
	Misses int
}

var _ CurbsideBatchStore = (*CachedCurbsideBatchStore)(nil)

func (c *CachedCurbsideBatchStore) Find(code string) (*CurbsideBatch, bool) {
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

func (c *CachedCurbsideBatchStore) Save(item *CurbsideBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideBatchStore) List() []*CurbsideBatch {
	return c.Inner.List()
}

func NewCachedCurbsideBatchStore(inner CurbsideBatchStore, ttl int, clockValue clock.Clock) CurbsideBatchStore {
	return &CachedCurbsideBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideBatch](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideBatchQuery selects curbside batches. Empty fields match all.
type CurbsideBatchQuery struct {
	Locale        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CurbsideBatchQuery) Matches(item *CurbsideBatch) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideBatchQuery) Apply(items []*CurbsideBatch) []*CurbsideBatch {
	matched := collections.Filter(items, func(candidate *CurbsideBatch) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideBatches(store CurbsideBatchStore, query *CurbsideBatchQuery) []*CurbsideBatch {
	return query.Apply(store.List())
}

// CurbsideBatchView how screens and exports show a curbside batch.
type CurbsideBatchView struct {
	CodeText    string
	TitleText   string
	Sequence    string
	FloorValue  string
	Minimum     string
	Currency    string
	Name        string
	LocaleText  string
	OwnerIDText string
	StatusLabel string
}

func ToCurbsideBatchView(item *CurbsideBatch) *CurbsideBatchView {
	return &CurbsideBatchView{
		CodeText:    item.Code,
		TitleText:   text.Truncate(item.Title, 80),
		Sequence:    strconv.Itoa(item.Sequence),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Currency:    item.Currency,
		Name:        text.Truncate(item.Name, 120),
		LocaleText:  item.Locale,
		OwnerIDText: text.Truncate(item.OwnerID, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideBatchViews(items []*CurbsideBatch) []*CurbsideBatchView {
	views := []*CurbsideBatchView{}
	for _, item := range items {
		views = append(views, ToCurbsideBatchView(item))
	}
	return views
}

func SumCurbsideBatchView(view *CurbsideBatchView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedSequence) + parsedFloorValue + parsedMinimum, nil
}

// CurbsideBatchReport totals of curbside batches by locale.
type CurbsideBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideBatchReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildCurbsideBatchReport(title string, items []*CurbsideBatch, clockValue clock.Clock) *CurbsideBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &CurbsideBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyCurbsideBatch names the band a curbside batch score falls in.
func ClassifyCurbsideBatch(score float64) string {
	if score < 61.4 {
		return "ok"
	}
	if score < 74.0 {
		return "critical"
	}
	if score < 86.5 {
		return "high"
	}
	return "medium"
}

func CurbsideBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
