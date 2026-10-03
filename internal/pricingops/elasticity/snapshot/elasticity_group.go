package snapshot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityGroupStatus where a elasticity group is in its life cycle.
type ElasticityGroupStatus string

const (
	ElasticityGroupStatusDraft     ElasticityGroupStatus = "draft"
	ElasticityGroupStatusPending   ElasticityGroupStatus = "pending"
	ElasticityGroupStatusActive    ElasticityGroupStatus = "active"
	ElasticityGroupStatusSuspended ElasticityGroupStatus = "suspended"
	ElasticityGroupStatusClosed    ElasticityGroupStatus = "closed"
)

// ElasticityGroup is a elasticity group as the elasticity team keeps it.
type ElasticityGroup struct {
	Code      string
	Name      string
	Maximum   float64
	Visible   bool
	ShelfCode string
	GraceDays int
	CreatedAt int
	Status    ElasticityGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityGroup) IsTerminal() bool {
	switch e.Status {
	case ElasticityGroupStatusClosed:
		return true
	}
	return false
}

func (e *ElasticityGroup) CanMoveTo(next ElasticityGroupStatus) bool {
	switch e.Status {
	case ElasticityGroupStatusDraft:
		return next == ElasticityGroupStatusSuspended || next == ElasticityGroupStatusClosed
	case ElasticityGroupStatusPending:
		return next == ElasticityGroupStatusSuspended || next == ElasticityGroupStatusClosed
	case ElasticityGroupStatusActive:
		return next == ElasticityGroupStatusClosed
	case ElasticityGroupStatusSuspended:
		switch next {
		case ElasticityGroupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityGroup) MoveTo(next ElasticityGroupStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity group %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityGroup) Label() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Name)
}

func (e *ElasticityGroup) NetTotal() float64 {
	return math.Round((e.Maximum-float64(e.GraceDays))*100) / 100
}

func (e *ElasticityGroup) Copy() *ElasticityGroup {
	return &ElasticityGroup{
		Code:      e.Code,
		Name:      e.Name,
		Maximum:   e.Maximum,
		Visible:   e.Visible,
		ShelfCode: e.ShelfCode,
		GraceDays: e.GraceDays,
		CreatedAt: e.CreatedAt,
		Status:    e.Status,
	}
}

func (e *ElasticityGroup) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewElasticityGroup starts a elasticity group in status draft.
func NewElasticityGroup(code string, name string) *ElasticityGroup {
	return &ElasticityGroup{
		Code:      code,
		Name:      name,
		Maximum:   0.0,
		Visible:   false,
		ShelfCode: "",
		GraceDays: 0,
		CreatedAt: 0,
		Status:    ElasticityGroupStatusDraft,
	}
}

// ElasticityGroupStore keeps elasticity groups by code.
type ElasticityGroupStore interface {
	Find(code string) (*ElasticityGroup, bool)
	Save(item *ElasticityGroup)
	Remove(code string) bool
	List() []*ElasticityGroup
}

// MemoryElasticityGroupStore keeps records in memory, in the order they were first saved.
type MemoryElasticityGroupStore struct {
	Items map[string]*ElasticityGroup
	Order []string
}

var _ ElasticityGroupStore = (*MemoryElasticityGroupStore)(nil)

func (m *MemoryElasticityGroupStore) Find(code string) (*ElasticityGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityGroupStore) Save(item *ElasticityGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityGroupStore) Remove(code string) bool {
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

func (m *MemoryElasticityGroupStore) List() []*ElasticityGroup {
	out := []*ElasticityGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityGroupStore() ElasticityGroupStore {
	return &MemoryElasticityGroupStore{Items: map[string]*ElasticityGroup{}, Order: []string{}}
}

// CachedElasticityGroupStore serves reads from a short-lived cache in front of another store.
type CachedElasticityGroupStore struct {
	Inner  ElasticityGroupStore
	Cache  *cache.TTLCache[*ElasticityGroup]
	Hits   int
	Misses int
}

var _ ElasticityGroupStore = (*CachedElasticityGroupStore)(nil)

func (c *CachedElasticityGroupStore) Find(code string) (*ElasticityGroup, bool) {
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

func (c *CachedElasticityGroupStore) Save(item *ElasticityGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityGroupStore) List() []*ElasticityGroup {
	return c.Inner.List()
}

func NewCachedElasticityGroupStore(inner ElasticityGroupStore, ttl int, clockValue clock.Clock) ElasticityGroupStore {
	return &CachedElasticityGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityGroupQuery selects elasticity groups. Empty fields match all.
type ElasticityGroupQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (e *ElasticityGroupQuery) Matches(item *ElasticityGroup) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.GraceDays < e.MinGraceDays {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityGroupQuery) Apply(items []*ElasticityGroup) []*ElasticityGroup {
	matched := collections.Filter(items, func(candidate *ElasticityGroup) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityGroups(store ElasticityGroupStore, query *ElasticityGroupQuery) []*ElasticityGroup {
	return query.Apply(store.List())
}

// ElasticityGroupStep is one step of the elasticity group calculation.
type ElasticityGroupStep interface {
	Describe() string
	Adjust(item *ElasticityGroup, value float64) float64
}

type MinimumElasticityGroupAdjuster struct {
	Minimum float64
}

var _ ElasticityGroupStep = (*MinimumElasticityGroupAdjuster)(nil)

func (m *MinimumElasticityGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityGroupAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ElasticityGroupCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityGroupStep = (*ElasticityGroupCreatedAtOffsetAdjuster)(nil)

func (e *ElasticityGroupCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", e.Weight)
}

func (e *ElasticityGroupCreatedAtOffsetAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	return value + float64(item.CreatedAt)*e.Weight
}

type CapElasticityGroupAdjuster struct {
	Cap float64
}

var _ ElasticityGroupStep = (*CapElasticityGroupAdjuster)(nil)

func (c *CapElasticityGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityGroupAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	return min(value, c.Cap)
}

type NameElasticityGroupAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityGroupStep = (*NameElasticityGroupAdjuster)(nil)

func (n *NameElasticityGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameElasticityGroupAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedElasticityGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityGroupStep = (*FlaggedElasticityGroupAdjuster)(nil)

func (f *FlaggedElasticityGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityGroupAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentElasticityGroupAdjuster struct {
	Percent float64
}

var _ ElasticityGroupStep = (*PercentElasticityGroupAdjuster)(nil)

func (p *PercentElasticityGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityGroupAdjuster) Adjust(item *ElasticityGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ElasticityGroupEngine runs the elasticity group steps in order and keeps a trace of each.
type ElasticityGroupEngine struct {
	Steps   []ElasticityGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityGroupEngine) Evaluate(item *ElasticityGroup) float64 {
	current := item.NetTotal()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityGroupEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityGroupEngine) EvaluateAll(items []*ElasticityGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultElasticityGroupEngine(flagsValue *flags.Registry) *ElasticityGroupEngine {
	return &ElasticityGroupEngine{
		Steps: []ElasticityGroupStep{
			&MinimumElasticityGroupAdjuster{Minimum: 1.1},
			&ElasticityGroupCreatedAtOffsetAdjuster{Weight: 1.98},
			&CapElasticityGroupAdjuster{Cap: 22765.0},
			&NameElasticityGroupAdjuster{Factors: map[string]float64{"online": 1.0}},
			&FlaggedElasticityGroupAdjuster{Flags: flagsValue, Flag: "elasticity-group-capped", Percent: -2.9},
			&PercentElasticityGroupAdjuster{Percent: -15.8},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 62702.3,
	}
}

// ElasticityGroupView how screens and exports show a elasticity group.
type ElasticityGroupView struct {
	Code        string
	Name        string
	Maximum     string
	VisibleText string
	ShelfCode   string
	GraceDays   string
	CreatedAt   string
	StatusLabel string
}

func ToElasticityGroupView(item *ElasticityGroup) *ElasticityGroupView {
	return &ElasticityGroupView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		VisibleText: fmt.Sprintf("%v", item.Visible),
		ShelfCode:   item.ShelfCode,
		GraceDays:   strconv.Itoa(item.GraceDays),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityGroupViews(items []*ElasticityGroup) []*ElasticityGroupView {
	views := []*ElasticityGroupView{}
	for _, item := range items {
		views = append(views, ToElasticityGroupView(item))
	}
	return views
}

func SumElasticityGroupView(view *ElasticityGroupView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedMaximum + float64(parsedGraceDays) + float64(parsedCreatedAt), nil
}

// ElasticityGroupReport totals of elasticity groups by name.
type ElasticityGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityGroupReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityGroupReport(title string, items []*ElasticityGroup, clockValue clock.Clock) *ElasticityGroupReport {
	groups := collections.GroupBy(items, func(entry *ElasticityGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityGroup) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeElasticityGroup runs the default retry policy against a probe that succeeds late.
func ProbeElasticityGroup() int {
	policy := retry.DefaultPolicy("elasticity-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ElasticityGroupBudgetFit counts how many amounts fit in a budget of 85007.0, in order.
func ElasticityGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85007.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
