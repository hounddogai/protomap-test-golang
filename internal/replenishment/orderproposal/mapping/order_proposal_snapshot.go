package mapping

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

// OrderProposalSnapshotStatus where a order proposal snapshot is in its life cycle.
type OrderProposalSnapshotStatus string

const (
	OrderProposalSnapshotStatusCreated   OrderProposalSnapshotStatus = "created"
	OrderProposalSnapshotStatusValidated OrderProposalSnapshotStatus = "validated"
	OrderProposalSnapshotStatusPublished OrderProposalSnapshotStatus = "published"
	OrderProposalSnapshotStatusRetired   OrderProposalSnapshotStatus = "retired"
)

// OrderProposalSnapshot is one order proposal snapshot, with what the planners need to act on it.
type OrderProposalSnapshot struct {
	Code      string
	Title     string
	UnitPrice float64
	Maximum   float64
	Score     float64
	Notes     string
	Reviewer  string
	Sequence  int
	GraceDays int
	Channel   string
	Status    OrderProposalSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalSnapshot) IsTerminal() bool {
	switch o.Status {
	case OrderProposalSnapshotStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalSnapshot) CanMoveTo(next OrderProposalSnapshotStatus) bool {
	switch o.Status {
	case OrderProposalSnapshotStatusCreated:
		return next == OrderProposalSnapshotStatusPublished
	case OrderProposalSnapshotStatusValidated:
		return next == OrderProposalSnapshotStatusRetired
	case OrderProposalSnapshotStatusPublished:
		switch next {
		case OrderProposalSnapshotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalSnapshot) MoveTo(next OrderProposalSnapshotStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal snapshot %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalSnapshot) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalSnapshot) EffectiveExposure() float64 {
	return math.Round((float64(o.Sequence)+float64(o.GraceDays))*100) / 100
}

func (o *OrderProposalSnapshot) Copy() *OrderProposalSnapshot {
	return &OrderProposalSnapshot{
		Code:      o.Code,
		Title:     o.Title,
		UnitPrice: o.UnitPrice,
		Maximum:   o.Maximum,
		Score:     o.Score,
		Notes:     o.Notes,
		Reviewer:  o.Reviewer,
		Sequence:  o.Sequence,
		GraceDays: o.GraceDays,
		Channel:   o.Channel,
		Status:    o.Status,
	}
}

func (o *OrderProposalSnapshot) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOrderProposalSnapshot starts a order proposal snapshot in status created.
func NewOrderProposalSnapshot(code string, title string) *OrderProposalSnapshot {
	return &OrderProposalSnapshot{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		Maximum:   0.0,
		Score:     0.0,
		Notes:     "",
		Reviewer:  "",
		Sequence:  0,
		GraceDays: 0,
		Channel:   "",
		Status:    OrderProposalSnapshotStatusCreated,
	}
}

// OrderProposalSnapshotStore keeps order proposal snapshots by code.
type OrderProposalSnapshotStore interface {
	Find(code string) (*OrderProposalSnapshot, bool)
	Save(item *OrderProposalSnapshot)
	Remove(code string) bool
	List() []*OrderProposalSnapshot
}

// MemoryOrderProposalSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalSnapshotStore struct {
	Items map[string]*OrderProposalSnapshot
	Order []string
}

var _ OrderProposalSnapshotStore = (*MemoryOrderProposalSnapshotStore)(nil)

func (m *MemoryOrderProposalSnapshotStore) Find(code string) (*OrderProposalSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalSnapshotStore) Save(item *OrderProposalSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalSnapshotStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalSnapshotStore) List() []*OrderProposalSnapshot {
	out := []*OrderProposalSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalSnapshotStore() OrderProposalSnapshotStore {
	return &MemoryOrderProposalSnapshotStore{Items: map[string]*OrderProposalSnapshot{}, Order: []string{}}
}

// CachedOrderProposalSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalSnapshotStore struct {
	Inner  OrderProposalSnapshotStore
	Cache  *cache.TTLCache[*OrderProposalSnapshot]
	Hits   int
	Misses int
}

var _ OrderProposalSnapshotStore = (*CachedOrderProposalSnapshotStore)(nil)

func (c *CachedOrderProposalSnapshotStore) Find(code string) (*OrderProposalSnapshot, bool) {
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

func (c *CachedOrderProposalSnapshotStore) Save(item *OrderProposalSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalSnapshotStore) List() []*OrderProposalSnapshot {
	return c.Inner.List()
}

func NewCachedOrderProposalSnapshotStore(inner OrderProposalSnapshotStore, ttl int, clockValue clock.Clock) OrderProposalSnapshotStore {
	return &CachedOrderProposalSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalSnapshotQuery selects order proposal snapshots. Empty fields match all.
type OrderProposalSnapshotQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (o *OrderProposalSnapshotQuery) Matches(item *OrderProposalSnapshot) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.UnitPrice < o.MinUnitPrice {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalSnapshotQuery) Apply(items []*OrderProposalSnapshot) []*OrderProposalSnapshot {
	matched := collections.Filter(items, func(candidate *OrderProposalSnapshot) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalSnapshots(store OrderProposalSnapshotStore, query *OrderProposalSnapshotQuery) []*OrderProposalSnapshot {
	return query.Apply(store.List())
}

// OrderProposalSnapshotView how screens and exports show a order proposal snapshot.
type OrderProposalSnapshotView struct {
	Code          string
	Title         string
	UnitPrice     string
	Maximum       string
	Score         string
	Notes         string
	Reviewer      string
	Sequence      string
	GraceDaysText string
	Channel       string
	StatusLabel   string
}

func ToOrderProposalSnapshotView(item *OrderProposalSnapshot) *OrderProposalSnapshotView {
	return &OrderProposalSnapshotView{
		Code:          text.Truncate(item.Code, 120),
		Title:         item.Title,
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		Notes:         item.Notes,
		Reviewer:      item.Reviewer,
		Sequence:      strconv.Itoa(item.Sequence),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Channel:       item.Channel,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalSnapshotViews(items []*OrderProposalSnapshot) []*OrderProposalSnapshotView {
	views := []*OrderProposalSnapshotView{}
	for _, item := range items {
		views = append(views, ToOrderProposalSnapshotView(item))
	}
	return views
}

func SumOrderProposalSnapshotView(view *OrderProposalSnapshotView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedUnitPrice + parsedMaximum + parsedScore, nil
}

// OrderProposalSnapshotReport totals of order proposal snapshots by channel.
type OrderProposalSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalSnapshotReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalSnapshotReport(title string, items []*OrderProposalSnapshot, clockValue clock.Clock) *OrderProposalSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &OrderProposalSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeOrderProposalSnapshotCode puts a order proposal snapshot code in its canonical OPS- form.
func NormalizeOrderProposalSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPS-") {
		return clean
	}
	return fmt.Sprintf("OPS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OrderProposalSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeOrderProposalSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
