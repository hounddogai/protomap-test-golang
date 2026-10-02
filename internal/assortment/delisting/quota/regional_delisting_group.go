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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalDelistingGroupStatus where a regional delisting group is in its life cycle.
type RegionalDelistingGroupStatus string

const (
	RegionalDelistingGroupStatusProposed  RegionalDelistingGroupStatus = "proposed"
	RegionalDelistingGroupStatusApproved  RegionalDelistingGroupStatus = "approved"
	RegionalDelistingGroupStatusRejected  RegionalDelistingGroupStatus = "rejected"
	RegionalDelistingGroupStatusWithdrawn RegionalDelistingGroupStatus = "withdrawn"
)

// RegionalDelistingGroup is a regional delisting group. Its code is unique within a tenant.
type RegionalDelistingGroup struct {
	Code         string
	Name         string
	BatchSize    int
	Rate         float64
	Revision     int
	PackSize     int
	DiscountRate float64
	Tags         []string
	BasketSize   int
	Ceiling      float64
	Status       RegionalDelistingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalDelistingGroup) IsTerminal() bool {
	switch r.Status {
	case RegionalDelistingGroupStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalDelistingGroup) CanMoveTo(next RegionalDelistingGroupStatus) bool {
	switch r.Status {
	case RegionalDelistingGroupStatusProposed:
		switch next {
		case RegionalDelistingGroupStatusRejected:
			return true
		}
		return false
	case RegionalDelistingGroupStatusApproved:
		switch next {
		case RegionalDelistingGroupStatusRejected, RegionalDelistingGroupStatusWithdrawn:
			return true
		}
		return false
	case RegionalDelistingGroupStatusRejected:
		switch next {
		case RegionalDelistingGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalDelistingGroup) MoveTo(next RegionalDelistingGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional delisting group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RegionalDelistingGroup) Label() string {
	return fmt.Sprintf("%v %v", "regional delisting group", r.Code)
}

func (r *RegionalDelistingGroup) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RegionalDelistingGroup) EffectiveVolume() float64 {
	return math.Round((float64(r.Revision)+r.DiscountRate)*100) / 100
}

func (r *RegionalDelistingGroup) Copy() *RegionalDelistingGroup {
	return &RegionalDelistingGroup{
		Code:         r.Code,
		Name:         r.Name,
		BatchSize:    r.BatchSize,
		Rate:         r.Rate,
		Revision:     r.Revision,
		PackSize:     r.PackSize,
		DiscountRate: r.DiscountRate,
		Tags:         r.Tags,
		BasketSize:   r.BasketSize,
		Ceiling:      r.Ceiling,
		Status:       r.Status,
	}
}

func (r *RegionalDelistingGroup) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalDelistingGroup starts a regional delisting group in status proposed.
func NewRegionalDelistingGroup(code string, name string) *RegionalDelistingGroup {
	return &RegionalDelistingGroup{
		Code:         code,
		Name:         name,
		BatchSize:    0,
		Rate:         0.0,
		Revision:     0,
		PackSize:     0,
		DiscountRate: 0.0,
		Tags:         []string{},
		BasketSize:   0,
		Ceiling:      0.0,
		Status:       RegionalDelistingGroupStatusProposed,
	}
}

// RegionalDelistingGroupStore keeps regional delisting groups by code.
type RegionalDelistingGroupStore interface {
	Find(code string) (*RegionalDelistingGroup, bool)
	Save(item *RegionalDelistingGroup)
	Remove(code string) bool
	List() []*RegionalDelistingGroup
}

// MemoryRegionalDelistingGroupStore keeps records in memory, in the order they were first saved.
type MemoryRegionalDelistingGroupStore struct {
	Items map[string]*RegionalDelistingGroup
	Order []string
}

var _ RegionalDelistingGroupStore = (*MemoryRegionalDelistingGroupStore)(nil)

func (m *MemoryRegionalDelistingGroupStore) Find(code string) (*RegionalDelistingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalDelistingGroupStore) Save(item *RegionalDelistingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalDelistingGroupStore) Remove(code string) bool {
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

func (m *MemoryRegionalDelistingGroupStore) List() []*RegionalDelistingGroup {
	out := []*RegionalDelistingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalDelistingGroupStore() RegionalDelistingGroupStore {
	return &MemoryRegionalDelistingGroupStore{Items: map[string]*RegionalDelistingGroup{}, Order: []string{}}
}

// CachedRegionalDelistingGroupStore serves reads from a short-lived cache in front of another store.
type CachedRegionalDelistingGroupStore struct {
	Inner  RegionalDelistingGroupStore
	Cache  *cache.TTLCache[*RegionalDelistingGroup]
	Hits   int
	Misses int
}

var _ RegionalDelistingGroupStore = (*CachedRegionalDelistingGroupStore)(nil)

func (c *CachedRegionalDelistingGroupStore) Find(code string) (*RegionalDelistingGroup, bool) {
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

func (c *CachedRegionalDelistingGroupStore) Save(item *RegionalDelistingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalDelistingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalDelistingGroupStore) List() []*RegionalDelistingGroup {
	return c.Inner.List()
}

func NewCachedRegionalDelistingGroupStore(inner RegionalDelistingGroupStore, ttl int, clockValue clock.Clock) RegionalDelistingGroupStore {
	return &CachedRegionalDelistingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalDelistingGroup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalDelistingGroupQuery selects regional delisting groups. Empty fields match all.
type RegionalDelistingGroupQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RegionalDelistingGroupQuery) Matches(item *RegionalDelistingGroup) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.DiscountRate < r.MinDiscountRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalDelistingGroupQuery) Apply(items []*RegionalDelistingGroup) []*RegionalDelistingGroup {
	matched := collections.Filter(items, func(candidate *RegionalDelistingGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalDelistingGroups(store RegionalDelistingGroupStore, query *RegionalDelistingGroupQuery) []*RegionalDelistingGroup {
	return query.Apply(store.List())
}

// RegionalDelistingGroupView how screens and exports show a regional delisting group.
type RegionalDelistingGroupView struct {
	Code         string
	NameText     string
	BatchSize    string
	Rate         string
	Revision     string
	PackSize     string
	DiscountRate string
	BasketSize   string
	CeilingText  string
	StatusLabel  string
}

func ToRegionalDelistingGroupView(item *RegionalDelistingGroup) *RegionalDelistingGroupView {
	return &RegionalDelistingGroupView{
		Code:         item.Code,
		NameText:     item.Name,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		PackSize:     strconv.Itoa(item.PackSize),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalDelistingGroupViews(items []*RegionalDelistingGroup) []*RegionalDelistingGroupView {
	views := []*RegionalDelistingGroupView{}
	for _, item := range items {
		views = append(views, ToRegionalDelistingGroupView(item))
	}
	return views
}

func SumRegionalDelistingGroupView(view *RegionalDelistingGroupView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedBatchSize) + parsedRate + float64(parsedRevision), nil
}

// RegionalDelistingGroupReport totals of regional delisting groups by name.
type RegionalDelistingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalDelistingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalDelistingGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRegionalDelistingGroupReport(title string, items []*RegionalDelistingGroup, clockValue clock.Clock) *RegionalDelistingGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &RegionalDelistingGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRegionalDelistingGroupCode puts a regional delisting group code in its canonical RDG- form.
func NormalizeRegionalDelistingGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RDG-") {
		return clean
	}
	return fmt.Sprintf("RDG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalDelistingGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRegionalDelistingGroup names the band a regional delisting group score falls in.
func ClassifyRegionalDelistingGroup(score float64) string {
	if score < 7.3 {
		return "medium"
	}
	if score < 33.9 {
		return "high"
	}
	if score < 68.1 {
		return "critical"
	}
	return "minimal"
}

// RegionalDelistingGroupBudgetFit counts how many amounts fit in a budget of 2917.0, in order.
func RegionalDelistingGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2917.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
