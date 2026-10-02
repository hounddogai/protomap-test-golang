package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceMilestoneStatus where a clearance milestone is in its life cycle.
type ClearanceMilestoneStatus string

const (
	ClearanceMilestoneStatusRequested ClearanceMilestoneStatus = "requested"
	ClearanceMilestoneStatusGranted   ClearanceMilestoneStatus = "granted"
	ClearanceMilestoneStatusRevoked   ClearanceMilestoneStatus = "revoked"
	ClearanceMilestoneStatusExpired   ClearanceMilestoneStatus = "expired"
)

// ClearanceMilestone is a clearance milestone. Its code is unique within a tenant.
type ClearanceMilestone struct {
	Code         string
	Name         string
	SKU          string
	Margin       float64
	Checksum     string
	ContactEmail string
	Weight       float64
	Status       ClearanceMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceMilestone) IsTerminal() bool {
	switch c.Status {
	case ClearanceMilestoneStatusExpired:
		return true
	}
	return false
}

func (c *ClearanceMilestone) CanMoveTo(next ClearanceMilestoneStatus) bool {
	switch c.Status {
	case ClearanceMilestoneStatusRequested:
		switch next {
		case ClearanceMilestoneStatusRevoked, ClearanceMilestoneStatusExpired:
			return true
		}
		return false
	case ClearanceMilestoneStatusGranted:
		return next == ClearanceMilestoneStatusRevoked
	case ClearanceMilestoneStatusRevoked:
		switch next {
		case ClearanceMilestoneStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceMilestone) MoveTo(next ClearanceMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClearanceMilestone) AdjustedExposure() float64 {
	return math.Round((c.Margin-c.Weight)*100) / 100
}

func (c *ClearanceMilestone) Copy() *ClearanceMilestone {
	return &ClearanceMilestone{
		Code:         c.Code,
		Name:         c.Name,
		SKU:          c.SKU,
		Margin:       c.Margin,
		Checksum:     c.Checksum,
		ContactEmail: c.ContactEmail,
		Weight:       c.Weight,
		Status:       c.Status,
	}
}

func (c *ClearanceMilestone) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClearanceMilestone starts a clearance milestone in status requested.
func NewClearanceMilestone(code string, name string) *ClearanceMilestone {
	return &ClearanceMilestone{
		Code:         code,
		Name:         name,
		SKU:          "",
		Margin:       0.0,
		Checksum:     "",
		ContactEmail: "",
		Weight:       0.0,
		Status:       ClearanceMilestoneStatusRequested,
	}
}

// ClearanceMilestoneStore keeps clearance milestones by code.
type ClearanceMilestoneStore interface {
	Find(code string) (*ClearanceMilestone, bool)
	Save(item *ClearanceMilestone)
	Remove(code string) bool
	List() []*ClearanceMilestone
}

// MemoryClearanceMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryClearanceMilestoneStore struct {
	Items map[string]*ClearanceMilestone
	Order []string
}

var _ ClearanceMilestoneStore = (*MemoryClearanceMilestoneStore)(nil)

func (m *MemoryClearanceMilestoneStore) Find(code string) (*ClearanceMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceMilestoneStore) Save(item *ClearanceMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceMilestoneStore) Remove(code string) bool {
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

func (m *MemoryClearanceMilestoneStore) List() []*ClearanceMilestone {
	out := []*ClearanceMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceMilestoneStore() ClearanceMilestoneStore {
	return &MemoryClearanceMilestoneStore{Items: map[string]*ClearanceMilestone{}, Order: []string{}}
}

// CachedClearanceMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedClearanceMilestoneStore struct {
	Inner  ClearanceMilestoneStore
	Cache  *cache.TTLCache[*ClearanceMilestone]
	Hits   int
	Misses int
}

var _ ClearanceMilestoneStore = (*CachedClearanceMilestoneStore)(nil)

func (c *CachedClearanceMilestoneStore) Find(code string) (*ClearanceMilestone, bool) {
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

func (c *CachedClearanceMilestoneStore) Save(item *ClearanceMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceMilestoneStore) List() []*ClearanceMilestone {
	return c.Inner.List()
}

func NewCachedClearanceMilestoneStore(inner ClearanceMilestoneStore, ttl int, clockValue clock.Clock) ClearanceMilestoneStore {
	return &CachedClearanceMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceMilestoneQuery selects clearance milestones. Empty fields match all.
type ClearanceMilestoneQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ClearanceMilestoneQuery) Matches(item *ClearanceMilestone) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceMilestoneQuery) Apply(items []*ClearanceMilestone) []*ClearanceMilestone {
	matched := collections.Filter(items, func(candidate *ClearanceMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceMilestones(store ClearanceMilestoneStore, query *ClearanceMilestoneQuery) []*ClearanceMilestone {
	return query.Apply(store.List())
}

// ClearanceMilestoneModifier is one step of the clearance milestone calculation.
type ClearanceMilestoneModifier interface {
	Describe() string
	Adjust(item *ClearanceMilestone, value float64) float64
}

type PercentClearanceMilestoneAdjuster struct {
	Percent float64
}

var _ ClearanceMilestoneModifier = (*PercentClearanceMilestoneAdjuster)(nil)

func (p *PercentClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapClearanceMilestoneAdjuster struct {
	Cap float64
}

var _ ClearanceMilestoneModifier = (*CapClearanceMilestoneAdjuster)(nil)

func (c *CapClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClearanceMilestoneAdjuster struct {
	Step float64
}

var _ ClearanceMilestoneModifier = (*RoundingClearanceMilestoneAdjuster)(nil)

func (r *RoundingClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameClearanceMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceMilestoneModifier = (*NameClearanceMilestoneAdjuster)(nil)

func (n *NameClearanceMilestoneAdjuster) Describe() string {
	return "by name"
}

func (n *NameClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredClearanceMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceMilestoneModifier = (*TieredClearanceMilestoneAdjuster)(nil)

func (tcma *TieredClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type FlaggedClearanceMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceMilestoneModifier = (*FlaggedClearanceMilestoneAdjuster)(nil)

func (f *FlaggedClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceMilestoneAdjuster) Adjust(item *ClearanceMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ClearanceMilestoneEngine runs the clearance milestone steps in order and keeps a trace of each.
type ClearanceMilestoneEngine struct {
	Steps   []ClearanceMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceMilestoneEngine) Compute(item *ClearanceMilestone) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceMilestoneEngine) EvaluateAll(items []*ClearanceMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClearanceMilestoneEngine(flagsValue *flags.Registry) *ClearanceMilestoneEngine {
	return &ClearanceMilestoneEngine{
		Steps: []ClearanceMilestoneModifier{
			&PercentClearanceMilestoneAdjuster{Percent: 18.4},
			&CapClearanceMilestoneAdjuster{Cap: 7454.0},
			&RoundingClearanceMilestoneAdjuster{Step: 0.05},
			&NameClearanceMilestoneAdjuster{Factors: map[string]float64{"east": 0.9}},
			&TieredClearanceMilestoneAdjuster{
				Bounds: []float64{2206.0, 6588.0, 6860.0},
				Rates:  []float64{1.01, 1.1, 1.06},
			},
			&FlaggedClearanceMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-milestone-weighted",
				Percent: -3.8,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 55765.2,
	}
}

// ClearanceMilestoneReport totals of clearance milestones by name.
type ClearanceMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceMilestoneReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildClearanceMilestoneReport(title string, items []*ClearanceMilestone, clockValue clock.Clock) *ClearanceMilestoneReport {
	groups := collections.GroupBy(items, func(entry *ClearanceMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceMilestone) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeClearanceMilestone runs the default retry policy against a probe that succeeds late.
func ProbeClearanceMilestone() int {
	policyValue := retry.DefaultPolicy("clearance-milestone")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeClearanceMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeClearanceMilestoneCode puts a clearance milestone code in its canonical CM- form.
func NormalizeClearanceMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClearanceMilestone names the band a clearance milestone score falls in.
func ClassifyClearanceMilestone(score float64) string {
	if score < 29.6 {
		return "watch"
	}
	if score < 59.7 {
		return "elevated"
	}
	if score < 84.2 {
		return "medium"
	}
	if score < 84.5 {
		return "minimal"
	}
	return "critical"
}
