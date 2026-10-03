package remittanceclaim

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

// RemittanceGroupStatus where a remittance group is in its life cycle.
type RemittanceGroupStatus string

const (
	RemittanceGroupStatusOpen     RemittanceGroupStatus = "open"
	RemittanceGroupStatusInReview RemittanceGroupStatus = "in_review"
	RemittanceGroupStatusResolved RemittanceGroupStatus = "resolved"
	RemittanceGroupStatusReopened RemittanceGroupStatus = "reopened"
	RemittanceGroupStatusArchived RemittanceGroupStatus = "archived"
)

// RemittanceGroup is a remittance group. Its code is unique within a tenant.
type RemittanceGroup struct {
	Code         string
	Name         string
	Ratio        float64
	Retries      int
	Summary      string
	Active       bool
	ContactEmail string
	Source       string
	Phone        string
	Status       RemittanceGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceGroup) IsTerminal() bool {
	switch r.Status {
	case RemittanceGroupStatusArchived:
		return true
	}
	return false
}

func (r *RemittanceGroup) CanMoveTo(next RemittanceGroupStatus) bool {
	switch r.Status {
	case RemittanceGroupStatusOpen:
		switch next {
		case RemittanceGroupStatusArchived:
			return true
		}
		return false
	case RemittanceGroupStatusInReview:
		switch next {
		case RemittanceGroupStatusResolved, RemittanceGroupStatusArchived:
			return true
		}
		return false
	case RemittanceGroupStatusResolved:
		return next == RemittanceGroupStatusReopened || next == RemittanceGroupStatusArchived
	case RemittanceGroupStatusReopened:
		switch next {
		case RemittanceGroupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceGroup) MoveTo(next RemittanceGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceGroup) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RemittanceGroup) WeightedLoad() float64 {
	return math.Round(r.Ratio*float64(r.Retries)*100) / 100
}

func (r *RemittanceGroup) Copy() *RemittanceGroup {
	return &RemittanceGroup{
		Code:         r.Code,
		Name:         r.Name,
		Ratio:        r.Ratio,
		Retries:      r.Retries,
		Summary:      r.Summary,
		Active:       r.Active,
		ContactEmail: r.ContactEmail,
		Source:       r.Source,
		Phone:        r.Phone,
		Status:       r.Status,
	}
}

func (r *RemittanceGroup) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRemittanceGroup starts a remittance group in status open.
func NewRemittanceGroup(code string, name string) *RemittanceGroup {
	return &RemittanceGroup{
		Code:         code,
		Name:         name,
		Ratio:        0.0,
		Retries:      0,
		Summary:      "",
		Active:       false,
		ContactEmail: "",
		Source:       "",
		Phone:        "",
		Status:       RemittanceGroupStatusOpen,
	}
}

// RemittanceGroupStore keeps remittance groups by code.
type RemittanceGroupStore interface {
	Find(code string) (*RemittanceGroup, bool)
	Save(item *RemittanceGroup)
	Remove(code string) bool
	List() []*RemittanceGroup
}

// MemoryRemittanceGroupStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceGroupStore struct {
	Items map[string]*RemittanceGroup
	Order []string
}

var _ RemittanceGroupStore = (*MemoryRemittanceGroupStore)(nil)

func (m *MemoryRemittanceGroupStore) Find(code string) (*RemittanceGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceGroupStore) Save(item *RemittanceGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceGroupStore) Remove(code string) bool {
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

func (m *MemoryRemittanceGroupStore) List() []*RemittanceGroup {
	out := []*RemittanceGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceGroupStore() RemittanceGroupStore {
	return &MemoryRemittanceGroupStore{Items: map[string]*RemittanceGroup{}, Order: []string{}}
}

// CachedRemittanceGroupStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceGroupStore struct {
	Inner  RemittanceGroupStore
	Cache  *cache.TTLCache[*RemittanceGroup]
	Hits   int
	Misses int
}

var _ RemittanceGroupStore = (*CachedRemittanceGroupStore)(nil)

func (c *CachedRemittanceGroupStore) Find(code string) (*RemittanceGroup, bool) {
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

func (c *CachedRemittanceGroupStore) Save(item *RemittanceGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceGroupStore) List() []*RemittanceGroup {
	return c.Inner.List()
}

func NewCachedRemittanceGroupStore(inner RemittanceGroupStore, ttl int, clockValue clock.Clock) RemittanceGroupStore {
	return &CachedRemittanceGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceGroupQuery selects remittance groups. Empty fields match all.
type RemittanceGroupQuery struct {
	Source   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RemittanceGroupQuery) Matches(item *RemittanceGroup) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceGroupQuery) Apply(items []*RemittanceGroup) []*RemittanceGroup {
	matched := collections.Filter(items, func(candidate *RemittanceGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceGroups(store RemittanceGroupStore, query *RemittanceGroupQuery) []*RemittanceGroup {
	return query.Apply(store.List())
}

// RemittanceGroupModifier is one step of the remittance group calculation.
type RemittanceGroupModifier interface {
	Describe() string
	Adjust(item *RemittanceGroup, value float64) float64
}

type RoundingRemittanceGroupAdjuster struct {
	Step float64
}

var _ RemittanceGroupModifier = (*RoundingRemittanceGroupAdjuster)(nil)

func (r *RoundingRemittanceGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceGroupAdjuster) Adjust(item *RemittanceGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRemittanceGroupAdjuster struct {
	Percent float64
}

var _ RemittanceGroupModifier = (*PercentRemittanceGroupAdjuster)(nil)

func (p *PercentRemittanceGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceGroupAdjuster) Adjust(item *RemittanceGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRemittanceGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceGroupModifier = (*FlaggedRemittanceGroupAdjuster)(nil)

func (f *FlaggedRemittanceGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceGroupAdjuster) Adjust(item *RemittanceGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RemittanceGroupRatioOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceGroupModifier = (*RemittanceGroupRatioOffsetAdjuster)(nil)

func (r *RemittanceGroupRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", r.Weight)
}

func (r *RemittanceGroupRatioOffsetAdjuster) Adjust(item *RemittanceGroup, value float64) float64 {
	return value + item.Ratio*r.Weight
}

// RemittanceGroupEngine runs the remittance group steps in order and keeps a trace of each.
type RemittanceGroupEngine struct {
	Steps   []RemittanceGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceGroupEngine) Run(item *RemittanceGroup) float64 {
	current := item.WeightedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceGroupEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceGroupEngine) EvaluateAll(items []*RemittanceGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRemittanceGroupEngine(flagsValue *flags.Registry) *RemittanceGroupEngine {
	return &RemittanceGroupEngine{
		Steps: []RemittanceGroupModifier{
			&RoundingRemittanceGroupAdjuster{Step: 5.0},
			&PercentRemittanceGroupAdjuster{Percent: -9.0},
			&FlaggedRemittanceGroupAdjuster{Flags: flagsValue, Flag: "remittance-group-primary", Percent: -6.0},
			&RemittanceGroupRatioOffsetAdjuster{Weight: 1.56},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 24087.2,
	}
}

// RemittanceGroupReport totals of remittance groups by source.
type RemittanceGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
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

func BuildRemittanceGroupReport(title string, items []*RemittanceGroup, clockValue clock.Clock) *RemittanceGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &RemittanceGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeRemittanceGroupCode puts a remittance group code in its canonical RG- form.
func NormalizeRemittanceGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RG-") {
		return clean
	}
	return fmt.Sprintf("RG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RemittanceGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func RemittanceGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
