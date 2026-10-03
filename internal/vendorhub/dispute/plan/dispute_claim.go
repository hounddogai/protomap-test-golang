package plan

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

// DisputeClaimStatus where a dispute claim is in its life cycle.
type DisputeClaimStatus string

const (
	DisputeClaimStatusNew     DisputeClaimStatus = "new"
	DisputeClaimStatusQueued  DisputeClaimStatus = "queued"
	DisputeClaimStatusRunning DisputeClaimStatus = "running"
	DisputeClaimStatusDone    DisputeClaimStatus = "done"
	DisputeClaimStatusFailed  DisputeClaimStatus = "failed"
)

// DisputeClaim is a dispute claim. Its code is unique within a tenant.
type DisputeClaim struct {
	Code         string
	Title        string
	Summary      string
	Active       bool
	Segment      string
	Archived     bool
	Revision     int
	DiscountRate float64
	Threshold    float64
	Amount       float64
	Notes        string
	Status       DisputeClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeClaim) IsTerminal() bool {
	switch d.Status {
	case DisputeClaimStatusFailed:
		return true
	}
	return false
}

func (d *DisputeClaim) CanMoveTo(next DisputeClaimStatus) bool {
	switch d.Status {
	case DisputeClaimStatusNew:
		switch next {
		case DisputeClaimStatusRunning, DisputeClaimStatusDone:
			return true
		}
		return false
	case DisputeClaimStatusQueued:
		switch next {
		case DisputeClaimStatusDone, DisputeClaimStatusFailed:
			return true
		}
		return false
	case DisputeClaimStatusRunning:
		return next == DisputeClaimStatusDone || next == DisputeClaimStatusFailed
	case DisputeClaimStatusDone:
		return next == DisputeClaimStatusFailed
	}
	return false
}

func (d *DisputeClaim) MoveTo(next DisputeClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DisputeClaim) Label() string {
	return fmt.Sprintf("%v %v", "dispute claim", d.Code)
}

func (d *DisputeClaim) AdjustedTotal() float64 {
	return math.Round((float64(d.Revision)-d.Threshold)*100) / 100
}

func (d *DisputeClaim) Copy() *DisputeClaim {
	return &DisputeClaim{
		Code:         d.Code,
		Title:        d.Title,
		Summary:      d.Summary,
		Active:       d.Active,
		Segment:      d.Segment,
		Archived:     d.Archived,
		Revision:     d.Revision,
		DiscountRate: d.DiscountRate,
		Threshold:    d.Threshold,
		Amount:       d.Amount,
		Notes:        d.Notes,
		Status:       d.Status,
	}
}

func (d *DisputeClaim) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeClaim starts a dispute claim in status new.
func NewDisputeClaim(code string, title string) *DisputeClaim {
	return &DisputeClaim{
		Code:         code,
		Title:        title,
		Summary:      "",
		Active:       false,
		Segment:      "",
		Archived:     false,
		Revision:     0,
		DiscountRate: 0.0,
		Threshold:    0.0,
		Amount:       0.0,
		Notes:        "",
		Status:       DisputeClaimStatusNew,
	}
}

// DisputeClaimStore keeps dispute claims by code.
type DisputeClaimStore interface {
	Find(code string) (*DisputeClaim, bool)
	Save(item *DisputeClaim)
	Remove(code string) bool
	List() []*DisputeClaim
}

// MemoryDisputeClaimStore keeps records in memory, in the order they were first saved.
type MemoryDisputeClaimStore struct {
	Items map[string]*DisputeClaim
	Order []string
}

var _ DisputeClaimStore = (*MemoryDisputeClaimStore)(nil)

func (m *MemoryDisputeClaimStore) Find(code string) (*DisputeClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeClaimStore) Save(item *DisputeClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeClaimStore) Remove(code string) bool {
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

func (m *MemoryDisputeClaimStore) List() []*DisputeClaim {
	out := []*DisputeClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeClaimStore() DisputeClaimStore {
	return &MemoryDisputeClaimStore{Items: map[string]*DisputeClaim{}, Order: []string{}}
}

// CachedDisputeClaimStore serves reads from a short-lived cache in front of another store.
type CachedDisputeClaimStore struct {
	Inner  DisputeClaimStore
	Cache  *cache.TTLCache[*DisputeClaim]
	Hits   int
	Misses int
}

var _ DisputeClaimStore = (*CachedDisputeClaimStore)(nil)

func (c *CachedDisputeClaimStore) Find(code string) (*DisputeClaim, bool) {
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

func (c *CachedDisputeClaimStore) Save(item *DisputeClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeClaimStore) List() []*DisputeClaim {
	return c.Inner.List()
}

func NewCachedDisputeClaimStore(inner DisputeClaimStore, ttl int, clockValue clock.Clock) DisputeClaimStore {
	return &CachedDisputeClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeClaimQuery selects dispute claims. Empty fields match all.
type DisputeClaimQuery struct {
	Segment      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (d *DisputeClaimQuery) Matches(item *DisputeClaim) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Threshold < d.MinThreshold {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeClaimQuery) Apply(items []*DisputeClaim) []*DisputeClaim {
	matched := collections.Filter(items, func(candidate *DisputeClaim) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeClaims(store DisputeClaimStore, query *DisputeClaimQuery) []*DisputeClaim {
	return query.Apply(store.List())
}

// DisputeClaimView how screens and exports show a dispute claim.
type DisputeClaimView struct {
	CodeText     string
	Title        string
	Summary      string
	Active       string
	SegmentText  string
	Archived     string
	Revision     string
	DiscountRate string
	Threshold    string
	Amount       string
	NotesText    string
	StatusLabel  string
}

func ToDisputeClaimView(item *DisputeClaim) *DisputeClaimView {
	return &DisputeClaimView{
		CodeText:     text.Truncate(item.Code, 40),
		Title:        item.Title,
		Summary:      text.Truncate(item.Summary, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		SegmentText:  item.Segment,
		Archived:     fmt.Sprintf("%v", item.Archived),
		Revision:     strconv.Itoa(item.Revision),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		NotesText:    text.Truncate(item.Notes, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeClaimViews(items []*DisputeClaim) []*DisputeClaimView {
	views := []*DisputeClaimView{}
	for _, item := range items {
		views = append(views, ToDisputeClaimView(item))
	}
	return views
}

func SumDisputeClaimView(view *DisputeClaimView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedRevision) + parsedDiscountRate + parsedThreshold, nil
}

// DisputeClaimReport totals of dispute claims by segment.
type DisputeClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeClaimReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeClaimReport(title string, items []*DisputeClaim, clockValue clock.Clock) *DisputeClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &DisputeClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeDisputeClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DisputeClaimBudgetFit counts how many amounts fit in a budget of 55405.0, in order.
func DisputeClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55405.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputeClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
