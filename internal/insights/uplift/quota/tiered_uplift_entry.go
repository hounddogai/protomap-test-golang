package quota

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

// TieredUpliftEntryStatus where a tiered uplift entry is in its life cycle.
type TieredUpliftEntryStatus string

const (
	TieredUpliftEntryStatusPlanned    TieredUpliftEntryStatus = "planned"
	TieredUpliftEntryStatusScheduled  TieredUpliftEntryStatus = "scheduled"
	TieredUpliftEntryStatusInProgress TieredUpliftEntryStatus = "in_progress"
	TieredUpliftEntryStatusCompleted  TieredUpliftEntryStatus = "completed"
	TieredUpliftEntryStatusCancelled  TieredUpliftEntryStatus = "cancelled"
)

// TieredUpliftEntry is a tiered uplift entry. Its code is unique within a tenant.
type TieredUpliftEntry struct {
	Code         string
	Label        string
	Discount     float64
	ContactEmail string
	ShelfCode    string
	Active       bool
	UnitPrice    float64
	Aisle        string
	Status       TieredUpliftEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tue *TieredUpliftEntry) IsTerminal() bool {
	switch tue.Status {
	case TieredUpliftEntryStatusCancelled:
		return true
	}
	return false
}

func (tue *TieredUpliftEntry) CanMoveTo(next TieredUpliftEntryStatus) bool {
	switch tue.Status {
	case TieredUpliftEntryStatusPlanned:
		return next == TieredUpliftEntryStatusInProgress || next == TieredUpliftEntryStatusCompleted
	case TieredUpliftEntryStatusScheduled:
		switch next {
		case TieredUpliftEntryStatusInProgress:
			return true
		}
		return false
	case TieredUpliftEntryStatusInProgress:
		return next == TieredUpliftEntryStatusCompleted || next == TieredUpliftEntryStatusCancelled
	case TieredUpliftEntryStatusCompleted:
		switch next {
		case TieredUpliftEntryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tue *TieredUpliftEntry) MoveTo(next TieredUpliftEntryStatus) error {
	if !tue.CanMoveTo(next) {
		return fmt.Errorf("tiered uplift entry %v cannot move from %v to %v", tue.Code, tue.Status, next)
	}
	tue.Status = next
	return nil
}

func (tue *TieredUpliftEntry) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tue.Code, tue.Label)
}

func (tue *TieredUpliftEntry) ProjectedTotal() float64 {
	return math.Round((tue.UnitPrice-tue.Discount)*100) / 100
}

func (tue *TieredUpliftEntry) Copy() *TieredUpliftEntry {
	return &TieredUpliftEntry{
		Code:         tue.Code,
		Label:        tue.Label,
		Discount:     tue.Discount,
		ContactEmail: tue.ContactEmail,
		ShelfCode:    tue.ShelfCode,
		Active:       tue.Active,
		UnitPrice:    tue.UnitPrice,
		Aisle:        tue.Aisle,
		Status:       tue.Status,
	}
}

func (tue *TieredUpliftEntry) GroupKey() string {
	return text.Normalize(tue.Label)
}

// NewTieredUpliftEntry starts a tiered uplift entry in status planned.
func NewTieredUpliftEntry(code string, label string) *TieredUpliftEntry {
	return &TieredUpliftEntry{
		Code:         code,
		Label:        label,
		Discount:     0.0,
		ContactEmail: "",
		ShelfCode:    "",
		Active:       false,
		UnitPrice:    0.0,
		Aisle:        "",
		Status:       TieredUpliftEntryStatusPlanned,
	}
}

// TieredUpliftEntryStore keeps tiered uplift entries by code.
type TieredUpliftEntryStore interface {
	Find(code string) (*TieredUpliftEntry, bool)
	Save(item *TieredUpliftEntry)
	Remove(code string) bool
	List() []*TieredUpliftEntry
}

// MemoryTieredUpliftEntryStore keeps records in memory, in the order they were first saved.
type MemoryTieredUpliftEntryStore struct {
	Items map[string]*TieredUpliftEntry
	Order []string
}

var _ TieredUpliftEntryStore = (*MemoryTieredUpliftEntryStore)(nil)

func (m *MemoryTieredUpliftEntryStore) Find(code string) (*TieredUpliftEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredUpliftEntryStore) Save(item *TieredUpliftEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredUpliftEntryStore) Remove(code string) bool {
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

func (m *MemoryTieredUpliftEntryStore) List() []*TieredUpliftEntry {
	out := []*TieredUpliftEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredUpliftEntryStore() TieredUpliftEntryStore {
	return &MemoryTieredUpliftEntryStore{Items: map[string]*TieredUpliftEntry{}, Order: []string{}}
}

// CachedTieredUpliftEntryStore serves reads from a short-lived cache in front of another store.
type CachedTieredUpliftEntryStore struct {
	Inner  TieredUpliftEntryStore
	Cache  *cache.TTLCache[*TieredUpliftEntry]
	Hits   int
	Misses int
}

var _ TieredUpliftEntryStore = (*CachedTieredUpliftEntryStore)(nil)

func (c *CachedTieredUpliftEntryStore) Find(code string) (*TieredUpliftEntry, bool) {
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

func (c *CachedTieredUpliftEntryStore) Save(item *TieredUpliftEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredUpliftEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredUpliftEntryStore) List() []*TieredUpliftEntry {
	return c.Inner.List()
}

func NewCachedTieredUpliftEntryStore(inner TieredUpliftEntryStore, ttl int, clockValue clock.Clock) TieredUpliftEntryStore {
	return &CachedTieredUpliftEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredUpliftEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredUpliftEntryQuery selects tiered uplift entries. Empty fields match all.
type TieredUpliftEntryQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (tueq *TieredUpliftEntryQuery) Matches(item *TieredUpliftEntry) bool {
	if tueq.Label != "" && text.Normalize(item.Label) != text.Normalize(tueq.Label) {
		return false
	}
	if item.Discount < tueq.MinDiscount {
		return false
	}
	if len(tueq.Statuses) > 0 && !slices.Contains(tueq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tueq *TieredUpliftEntryQuery) Apply(items []*TieredUpliftEntry) []*TieredUpliftEntry {
	matched := collections.Filter(items, func(candidate *TieredUpliftEntry) bool { return tueq.Matches(candidate) })
	if tueq.Limit > 0 && len(matched) > tueq.Limit {
		return collections.Take(matched, tueq.Limit)
	}
	return matched
}

func FindTieredUpliftEntries(store TieredUpliftEntryStore, query *TieredUpliftEntryQuery) []*TieredUpliftEntry {
	return query.Apply(store.List())
}

// TieredUpliftEntryView how screens and exports show a tiered uplift entry.
type TieredUpliftEntryView struct {
	CodeText      string
	Label         string
	Discount      string
	ContactEmail  string
	ShelfCodeText string
	Active        string
	UnitPrice     string
	Aisle         string
	StatusLabel   string
}

func ToTieredUpliftEntryView(item *TieredUpliftEntry) *TieredUpliftEntryView {
	return &TieredUpliftEntryView{
		CodeText:      item.Code,
		Label:         item.Label,
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ContactEmail:  text.Truncate(item.ContactEmail, 64),
		ShelfCodeText: item.ShelfCode,
		Active:        fmt.Sprintf("%v", item.Active),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Aisle:         item.Aisle,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTieredUpliftEntryViews(items []*TieredUpliftEntry) []*TieredUpliftEntryView {
	views := []*TieredUpliftEntryView{}
	for _, item := range items {
		views = append(views, ToTieredUpliftEntryView(item))
	}
	return views
}

func SumTieredUpliftEntryView(view *TieredUpliftEntryView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedDiscount + parsedUnitPrice, nil
}

// TieredUpliftEntryReport totals of tiered uplift entries by label.
type TieredUpliftEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tuer *TieredUpliftEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tuer.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tuer.Totals[key] })
	return collections.Take(ranked, count)
}

func (tuer *TieredUpliftEntryReport) Render() string {
	tableValue := table.NewTable(tuer.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tuer.Totals)) {
		total := tuer.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tuer.Totals)) {
		total := tuer.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tuer.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredUpliftEntryReport(title string, items []*TieredUpliftEntry, clockValue clock.Clock) *TieredUpliftEntryReport {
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
	return &TieredUpliftEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeTieredUpliftEntry runs the default retry policy against a probe that succeeds late.
func ProbeTieredUpliftEntry() int {
	policy := retry.DefaultPolicy("tiered-uplift-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TieredUpliftEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyTieredUpliftEntry names the band a tiered uplift entry score falls in.
func ClassifyTieredUpliftEntry(score float64) string {
	if score < 84.1 {
		return "medium"
	}
	if score < 87.0 {
		return "elevated"
	}
	return "critical"
}
