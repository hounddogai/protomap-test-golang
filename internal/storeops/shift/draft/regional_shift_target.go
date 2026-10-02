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

// RegionalShiftTargetStatus where a regional shift target is in its life cycle.
type RegionalShiftTargetStatus string

const (
	RegionalShiftTargetStatusIdle     RegionalShiftTargetStatus = "idle"
	RegionalShiftTargetStatusWarming  RegionalShiftTargetStatus = "warming"
	RegionalShiftTargetStatusReady    RegionalShiftTargetStatus = "ready"
	RegionalShiftTargetStatusDraining RegionalShiftTargetStatus = "draining"
	RegionalShiftTargetStatusStopped  RegionalShiftTargetStatus = "stopped"
)

// RegionalShiftTarget is a regional shift target. Its code is unique within a tenant.
type RegionalShiftTarget struct {
	Code     string
	Name     string
	Label    string
	Notes    string
	StoreID  string
	Discount float64
	Locale   string
	SKU      string
	Budget   float64
	Approved bool
	Visible  bool
	Status   RegionalShiftTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalShiftTarget) IsTerminal() bool {
	switch r.Status {
	case RegionalShiftTargetStatusStopped:
		return true
	}
	return false
}

func (r *RegionalShiftTarget) CanMoveTo(next RegionalShiftTargetStatus) bool {
	switch r.Status {
	case RegionalShiftTargetStatusIdle:
		return next == RegionalShiftTargetStatusWarming || next == RegionalShiftTargetStatusDraining
	case RegionalShiftTargetStatusWarming:
		return next == RegionalShiftTargetStatusDraining || next == RegionalShiftTargetStatusStopped
	case RegionalShiftTargetStatusReady:
		return next == RegionalShiftTargetStatusStopped
	case RegionalShiftTargetStatusDraining:
		return next == RegionalShiftTargetStatusStopped
	}
	return false
}

func (r *RegionalShiftTarget) MoveTo(next RegionalShiftTargetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional shift target %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalShiftTarget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional shift target", r.Code)
}

func (r *RegionalShiftTarget) AdjustedValue() float64 {
	return math.Round((r.Discount-r.Budget)*100) / 100
}

func (r *RegionalShiftTarget) Copy() *RegionalShiftTarget {
	return &RegionalShiftTarget{
		Code:     r.Code,
		Name:     r.Name,
		Label:    r.Label,
		Notes:    r.Notes,
		StoreID:  r.StoreID,
		Discount: r.Discount,
		Locale:   r.Locale,
		SKU:      r.SKU,
		Budget:   r.Budget,
		Approved: r.Approved,
		Visible:  r.Visible,
		Status:   r.Status,
	}
}

func (r *RegionalShiftTarget) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalShiftTarget starts a regional shift target in status idle.
func NewRegionalShiftTarget(code string, name string) *RegionalShiftTarget {
	return &RegionalShiftTarget{
		Code:     code,
		Name:     name,
		Label:    "",
		Notes:    "",
		StoreID:  "",
		Discount: 0.0,
		Locale:   "",
		SKU:      "",
		Budget:   0.0,
		Approved: false,
		Visible:  false,
		Status:   RegionalShiftTargetStatusIdle,
	}
}

// RegionalShiftTargetStore keeps regional shift targets by code.
type RegionalShiftTargetStore interface {
	Find(code string) (*RegionalShiftTarget, bool)
	Save(item *RegionalShiftTarget)
	Remove(code string) bool
	List() []*RegionalShiftTarget
}

// MemoryRegionalShiftTargetStore keeps records in memory, in the order they were first saved.
type MemoryRegionalShiftTargetStore struct {
	Items map[string]*RegionalShiftTarget
	Order []string
}

var _ RegionalShiftTargetStore = (*MemoryRegionalShiftTargetStore)(nil)

func (m *MemoryRegionalShiftTargetStore) Find(code string) (*RegionalShiftTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalShiftTargetStore) Save(item *RegionalShiftTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalShiftTargetStore) Remove(code string) bool {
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

func (m *MemoryRegionalShiftTargetStore) List() []*RegionalShiftTarget {
	out := []*RegionalShiftTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalShiftTargetStore() RegionalShiftTargetStore {
	return &MemoryRegionalShiftTargetStore{Items: map[string]*RegionalShiftTarget{}, Order: []string{}}
}

// CachedRegionalShiftTargetStore serves reads from a short-lived cache in front of another store.
type CachedRegionalShiftTargetStore struct {
	Inner  RegionalShiftTargetStore
	Cache  *cache.TTLCache[*RegionalShiftTarget]
	Hits   int
	Misses int
}

var _ RegionalShiftTargetStore = (*CachedRegionalShiftTargetStore)(nil)

func (c *CachedRegionalShiftTargetStore) Find(code string) (*RegionalShiftTarget, bool) {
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

func (c *CachedRegionalShiftTargetStore) Save(item *RegionalShiftTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalShiftTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalShiftTargetStore) List() []*RegionalShiftTarget {
	return c.Inner.List()
}

func NewCachedRegionalShiftTargetStore(inner RegionalShiftTargetStore, ttl int, clockValue clock.Clock) RegionalShiftTargetStore {
	return &CachedRegionalShiftTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalShiftTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalShiftTargetQuery selects regional shift targets. Empty fields match all.
type RegionalShiftTargetQuery struct {
	Locale    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RegionalShiftTargetQuery) Matches(item *RegionalShiftTarget) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalShiftTargetQuery) Apply(items []*RegionalShiftTarget) []*RegionalShiftTarget {
	matched := collections.Filter(items, func(candidate *RegionalShiftTarget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalShiftTargets(store RegionalShiftTargetStore, query *RegionalShiftTargetQuery) []*RegionalShiftTarget {
	return query.Apply(store.List())
}

// RegionalShiftTargetView how screens and exports show a regional shift target.
type RegionalShiftTargetView struct {
	Code        string
	Name        string
	Label       string
	Notes       string
	StoreIDText string
	Discount    string
	LocaleText  string
	SKU         string
	Budget      string
	Approved    string
	Visible     string
	StatusLabel string
}

func ToRegionalShiftTargetView(item *RegionalShiftTarget) *RegionalShiftTargetView {
	return &RegionalShiftTargetView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		Label:       item.Label,
		Notes:       item.Notes,
		StoreIDText: item.StoreID,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		LocaleText:  item.Locale,
		SKU:         text.Truncate(item.SKU, 120),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Approved:    fmt.Sprintf("%v", item.Approved),
		Visible:     fmt.Sprintf("%v", item.Visible),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalShiftTargetViews(items []*RegionalShiftTarget) []*RegionalShiftTargetView {
	views := []*RegionalShiftTargetView{}
	for _, item := range items {
		views = append(views, ToRegionalShiftTargetView(item))
	}
	return views
}

func SumRegionalShiftTargetView(view *RegionalShiftTargetView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedDiscount + parsedBudget, nil
}

// RegionalShiftTargetReport totals of regional shift targets by locale.
type RegionalShiftTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalShiftTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalShiftTargetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalShiftTargetReport(title string, items []*RegionalShiftTarget, clockValue clock.Clock) *RegionalShiftTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &RegionalShiftTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRegionalShiftTargetCode puts a regional shift target code in its canonical RST- form.
func NormalizeRegionalShiftTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RST-") {
		return clean
	}
	return fmt.Sprintf("RST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRegionalShiftTarget names the band a regional shift target score falls in.
func ClassifyRegionalShiftTarget(score float64) string {
	if score < 3.2 {
		return "ok"
	}
	if score < 12.3 {
		return "minimal"
	}
	if score < 41.4 {
		return "high"
	}
	if score < 74.1 {
		return "watch"
	}
	return "elevated"
}
