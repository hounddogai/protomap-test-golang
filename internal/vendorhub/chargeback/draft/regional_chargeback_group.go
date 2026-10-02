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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalChargebackGroupStatus where a regional chargeback group is in its life cycle.
type RegionalChargebackGroupStatus string

const (
	RegionalChargebackGroupStatusNew     RegionalChargebackGroupStatus = "new"
	RegionalChargebackGroupStatusQueued  RegionalChargebackGroupStatus = "queued"
	RegionalChargebackGroupStatusRunning RegionalChargebackGroupStatus = "running"
	RegionalChargebackGroupStatusDone    RegionalChargebackGroupStatus = "done"
	RegionalChargebackGroupStatusFailed  RegionalChargebackGroupStatus = "failed"
)

// RegionalChargebackGroup is a regional chargeback group. Its code is unique within a tenant.
type RegionalChargebackGroup struct {
	Code       string
	Name       string
	Weight     float64
	Attributes map[string]string
	PackSize   int
	Category   string
	Notes      string
	Label      string
	Status     RegionalChargebackGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalChargebackGroup) IsTerminal() bool {
	switch r.Status {
	case RegionalChargebackGroupStatusFailed:
		return true
	}
	return false
}

func (r *RegionalChargebackGroup) CanMoveTo(next RegionalChargebackGroupStatus) bool {
	switch r.Status {
	case RegionalChargebackGroupStatusNew:
		switch next {
		case RegionalChargebackGroupStatusDone:
			return true
		}
		return false
	case RegionalChargebackGroupStatusQueued:
		switch next {
		case RegionalChargebackGroupStatusDone:
			return true
		}
		return false
	case RegionalChargebackGroupStatusRunning:
		return next == RegionalChargebackGroupStatusDone || next == RegionalChargebackGroupStatusFailed
	case RegionalChargebackGroupStatusDone:
		switch next {
		case RegionalChargebackGroupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalChargebackGroup) MoveTo(next RegionalChargebackGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional chargeback group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalChargebackGroup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalChargebackGroup) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalChargebackGroup) ProjectedValue() float64 {
	return math.Round(r.Weight*float64(r.PackSize)*100) / 100
}

func (r *RegionalChargebackGroup) Copy() *RegionalChargebackGroup {
	return &RegionalChargebackGroup{
		Code:       r.Code,
		Name:       r.Name,
		Weight:     r.Weight,
		Attributes: r.Attributes,
		PackSize:   r.PackSize,
		Category:   r.Category,
		Notes:      r.Notes,
		Label:      r.Label,
		Status:     r.Status,
	}
}

func (r *RegionalChargebackGroup) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRegionalChargebackGroup starts a regional chargeback group in status new.
func NewRegionalChargebackGroup(code string, name string) *RegionalChargebackGroup {
	return &RegionalChargebackGroup{
		Code:       code,
		Name:       name,
		Weight:     0.0,
		Attributes: map[string]string{},
		PackSize:   0,
		Category:   "",
		Notes:      "",
		Label:      "",
		Status:     RegionalChargebackGroupStatusNew,
	}
}

// RegionalChargebackGroupStore keeps regional chargeback groups by code.
type RegionalChargebackGroupStore interface {
	Find(code string) (*RegionalChargebackGroup, bool)
	Save(item *RegionalChargebackGroup)
	Remove(code string) bool
	List() []*RegionalChargebackGroup
}

// MemoryRegionalChargebackGroupStore keeps records in memory, in the order they were first saved.
type MemoryRegionalChargebackGroupStore struct {
	Items map[string]*RegionalChargebackGroup
	Order []string
}

var _ RegionalChargebackGroupStore = (*MemoryRegionalChargebackGroupStore)(nil)

func (m *MemoryRegionalChargebackGroupStore) Find(code string) (*RegionalChargebackGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalChargebackGroupStore) Save(item *RegionalChargebackGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalChargebackGroupStore) Remove(code string) bool {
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

func (m *MemoryRegionalChargebackGroupStore) List() []*RegionalChargebackGroup {
	out := []*RegionalChargebackGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalChargebackGroupStore() RegionalChargebackGroupStore {
	return &MemoryRegionalChargebackGroupStore{Items: map[string]*RegionalChargebackGroup{}, Order: []string{}}
}

// CachedRegionalChargebackGroupStore serves reads from a short-lived cache in front of another store.
type CachedRegionalChargebackGroupStore struct {
	Inner  RegionalChargebackGroupStore
	Cache  *cache.TTLCache[*RegionalChargebackGroup]
	Hits   int
	Misses int
}

var _ RegionalChargebackGroupStore = (*CachedRegionalChargebackGroupStore)(nil)

func (c *CachedRegionalChargebackGroupStore) Find(code string) (*RegionalChargebackGroup, bool) {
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

func (c *CachedRegionalChargebackGroupStore) Save(item *RegionalChargebackGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalChargebackGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalChargebackGroupStore) List() []*RegionalChargebackGroup {
	return c.Inner.List()
}

func NewCachedRegionalChargebackGroupStore(inner RegionalChargebackGroupStore, ttl int, clockValue clock.Clock) RegionalChargebackGroupStore {
	return &CachedRegionalChargebackGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalChargebackGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalChargebackGroupQuery selects regional chargeback groups. Empty fields match all.
type RegionalChargebackGroupQuery struct {
	Category  string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RegionalChargebackGroupQuery) Matches(item *RegionalChargebackGroup) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalChargebackGroupQuery) Apply(items []*RegionalChargebackGroup) []*RegionalChargebackGroup {
	matched := collections.Filter(items, func(candidate *RegionalChargebackGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalChargebackGroups(store RegionalChargebackGroupStore, query *RegionalChargebackGroupQuery) []*RegionalChargebackGroup {
	return query.Apply(store.List())
}

// RegionalChargebackGroupAdjuster is one step of the regional chargeback group calculation.
type RegionalChargebackGroupAdjuster interface {
	Describe() string
	Adjust(item *RegionalChargebackGroup, value float64) float64
}

type RegionalChargebackGroupWeightOffsetAdjuster struct {
	Weight float64
}

var _ RegionalChargebackGroupAdjuster = (*RegionalChargebackGroupWeightOffsetAdjuster)(nil)

func (r *RegionalChargebackGroupWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", r.Weight)
}

func (r *RegionalChargebackGroupWeightOffsetAdjuster) Adjust(item *RegionalChargebackGroup, value float64) float64 {
	return value + item.Weight*r.Weight
}

type TieredRegionalChargebackGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalChargebackGroupAdjuster = (*TieredRegionalChargebackGroupAdjuster)(nil)

func (trcga *TieredRegionalChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcga.Bounds))
}

func (trcga *TieredRegionalChargebackGroupAdjuster) Adjust(item *RegionalChargebackGroup, value float64) float64 {
	for index := range len(trcga.Bounds) {
		if value <= trcga.Bounds[index] && index < len(trcga.Rates) {
			return value * trcga.Rates[index]
		}
	}
	return value
}

type CapRegionalChargebackGroupAdjuster struct {
	Cap float64
}

var _ RegionalChargebackGroupAdjuster = (*CapRegionalChargebackGroupAdjuster)(nil)

func (c *CapRegionalChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalChargebackGroupAdjuster) Adjust(item *RegionalChargebackGroup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRegionalChargebackGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalChargebackGroupAdjuster = (*FlaggedRegionalChargebackGroupAdjuster)(nil)

func (f *FlaggedRegionalChargebackGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalChargebackGroupAdjuster) Adjust(item *RegionalChargebackGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalChargebackGroupEngine runs the regional chargeback group steps in order and keeps a trace of each.
type RegionalChargebackGroupEngine struct {
	Steps   []RegionalChargebackGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalChargebackGroupEngine) Run(item *RegionalChargebackGroup) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalChargebackGroupEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalChargebackGroupEngine) EvaluateAll(items []*RegionalChargebackGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalChargebackGroupEngine(flagsValue *flags.Registry) *RegionalChargebackGroupEngine {
	return &RegionalChargebackGroupEngine{
		Steps: []RegionalChargebackGroupAdjuster{
			&RegionalChargebackGroupWeightOffsetAdjuster{Weight: 1.22},
			&TieredRegionalChargebackGroupAdjuster{
				Bounds: []float64{1345.0, 5357.0, 8409.0, 8618.0},
				Rates:  []float64{1.02, 1.18, 0.98, 1.05},
			},
			&CapRegionalChargebackGroupAdjuster{Cap: 33655.0},
			&FlaggedRegionalChargebackGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-chargeback-group-fallback",
				Percent: -6.8,
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 60177.1,
	}
}

// RegionalChargebackGroupReport totals of regional chargeback groups by category.
type RegionalChargebackGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalChargebackGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalChargebackGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"category", "count", "total", "share"})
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

func BuildRegionalChargebackGroupReport(title string, items []*RegionalChargebackGroup, clockValue clock.Clock) *RegionalChargebackGroupReport {
	groups := collections.GroupBy(items, func(entry *RegionalChargebackGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalChargebackGroup) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalChargebackGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalChargebackGroupBudgetFit counts how many amounts fit in a budget of 33071.0, in order.
func RegionalChargebackGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33071.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeRegionalChargebackGroupCode puts a regional chargeback group code in its canonical RCG- form.
func NormalizeRegionalChargebackGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCG-") {
		return clean
	}
	return fmt.Sprintf("RCG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalChargebackGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
