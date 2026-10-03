// Package group holds the demand group records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandGroupStatus where a demand group is in its life cycle.
type DemandGroupStatus string

const (
	DemandGroupStatusPlanned    DemandGroupStatus = "planned"
	DemandGroupStatusScheduled  DemandGroupStatus = "scheduled"
	DemandGroupStatusInProgress DemandGroupStatus = "in_progress"
	DemandGroupStatusCompleted  DemandGroupStatus = "completed"
	DemandGroupStatusCancelled  DemandGroupStatus = "cancelled"
)

// DemandGroup is one demand group, with what the planners need to act on it.
type DemandGroup struct {
	Code      string
	Name      string
	CreatedAt int
	Quantity  int
	Retries   int
	Ceiling   float64
	Margin    float64
	Locale    string
	StoreID   string
	Status    DemandGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandGroup) IsTerminal() bool {
	switch d.Status {
	case DemandGroupStatusCancelled:
		return true
	}
	return false
}

func (d *DemandGroup) CanMoveTo(next DemandGroupStatus) bool {
	switch d.Status {
	case DemandGroupStatusPlanned:
		switch next {
		case DemandGroupStatusInProgress:
			return true
		}
		return false
	case DemandGroupStatusScheduled:
		return next == DemandGroupStatusCancelled
	case DemandGroupStatusInProgress:
		return next == DemandGroupStatusCompleted
	case DemandGroupStatusCompleted:
		switch next {
		case DemandGroupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DemandGroup) MoveTo(next DemandGroupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand group %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandGroup) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DemandGroup) ProjectedValue() float64 {
	return math.Round((float64(d.Quantity)+d.Margin)*100) / 100
}

func (d *DemandGroup) Copy() *DemandGroup {
	return &DemandGroup{
		Code:      d.Code,
		Name:      d.Name,
		CreatedAt: d.CreatedAt,
		Quantity:  d.Quantity,
		Retries:   d.Retries,
		Ceiling:   d.Ceiling,
		Margin:    d.Margin,
		Locale:    d.Locale,
		StoreID:   d.StoreID,
		Status:    d.Status,
	}
}

func (d *DemandGroup) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDemandGroup starts a demand group in status planned.
func NewDemandGroup(code string, name string) *DemandGroup {
	return &DemandGroup{
		Code:      code,
		Name:      name,
		CreatedAt: 0,
		Quantity:  0,
		Retries:   0,
		Ceiling:   0.0,
		Margin:    0.0,
		Locale:    "",
		StoreID:   "",
		Status:    DemandGroupStatusPlanned,
	}
}

// DemandGroupRule is a rule a demand group must pass. Check returns its problems, or none.
type DemandGroupRule interface {
	Check(item *DemandGroup) []string
}

type DemandGroupStoreIDLengthRule struct {
	MaxLength int
}

var _ DemandGroupRule = (*DemandGroupStoreIDLengthRule)(nil)

func (d *DemandGroupStoreIDLengthRule) Check(item *DemandGroup) []string {
	size := len(item.StoreID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandGroupLocaleLengthRule struct {
	MaxLength int
}

var _ DemandGroupRule = (*DemandGroupLocaleLengthRule)(nil)

func (d *DemandGroupLocaleLengthRule) Check(item *DemandGroup) []string {
	size := len(item.Locale)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandGroupQuantityRangeRule struct {
	Min int
	Max int
}

var _ DemandGroupRule = (*DemandGroupQuantityRangeRule)(nil)

func (d *DemandGroupQuantityRangeRule) Check(item *DemandGroup) []string {
	value := item.Quantity
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DemandGroupValidator runs every rule of a demand group.
type DemandGroupValidator struct {
	Rules []DemandGroupRule
}

func (d *DemandGroupValidator) Validate(item *DemandGroup) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DemandGroupValidator) RequireValid(item *DemandGroup) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandGroupValidator) ValidateAll(items []*DemandGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandGroupValidator() *DemandGroupValidator {
	return &DemandGroupValidator{
		Rules: []DemandGroupRule{
			&DemandGroupStoreIDLengthRule{MaxLength: 64},
			&DemandGroupLocaleLengthRule{MaxLength: 16},
			&DemandGroupQuantityRangeRule{Min: 80, Max: 3600},
		},
	}
}

// DemandGroupStore keeps demand groups by code.
type DemandGroupStore interface {
	Find(code string) (*DemandGroup, bool)
	Save(item *DemandGroup)
	Remove(code string) bool
	List() []*DemandGroup
}

// MemoryDemandGroupStore keeps records in memory, in the order they were first saved.
type MemoryDemandGroupStore struct {
	Items map[string]*DemandGroup
	Order []string
}

var _ DemandGroupStore = (*MemoryDemandGroupStore)(nil)

func (m *MemoryDemandGroupStore) Find(code string) (*DemandGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandGroupStore) Save(item *DemandGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandGroupStore) Remove(code string) bool {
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

func (m *MemoryDemandGroupStore) List() []*DemandGroup {
	out := []*DemandGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandGroupStore() DemandGroupStore {
	return &MemoryDemandGroupStore{Items: map[string]*DemandGroup{}, Order: []string{}}
}

// CachedDemandGroupStore serves reads from a short-lived cache in front of another store.
type CachedDemandGroupStore struct {
	Inner  DemandGroupStore
	Cache  *cache.TTLCache[*DemandGroup]
	Hits   int
	Misses int
}

var _ DemandGroupStore = (*CachedDemandGroupStore)(nil)

func (c *CachedDemandGroupStore) Find(code string) (*DemandGroup, bool) {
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

func (c *CachedDemandGroupStore) Save(item *DemandGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandGroupStore) List() []*DemandGroup {
	return c.Inner.List()
}

func NewCachedDemandGroupStore(inner DemandGroupStore, ttl int, clockValue clock.Clock) DemandGroupStore {
	return &CachedDemandGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandGroupQuery selects demand groups. Empty fields match all.
type DemandGroupQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (d *DemandGroupQuery) Matches(item *DemandGroup) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.Margin < d.MinMargin {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandGroupQuery) Apply(items []*DemandGroup) []*DemandGroup {
	matched := collections.Filter(items, func(candidate *DemandGroup) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandGroups(store DemandGroupStore, query *DemandGroupQuery) []*DemandGroup {
	return query.Apply(store.List())
}

// DemandGroupAdjuster is one step of the demand group calculation.
type DemandGroupAdjuster interface {
	Describe() string
	Adjust(item *DemandGroup, value float64) float64
}

type PercentDemandGroupAdjuster struct {
	Percent float64
}

var _ DemandGroupAdjuster = (*PercentDemandGroupAdjuster)(nil)

func (p *PercentDemandGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandGroupAdjuster) Adjust(item *DemandGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DemandGroupCeilingOffsetAdjuster struct {
	Weight float64
}

var _ DemandGroupAdjuster = (*DemandGroupCeilingOffsetAdjuster)(nil)

func (d *DemandGroupCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", d.Weight)
}

func (d *DemandGroupCeilingOffsetAdjuster) Adjust(item *DemandGroup, value float64) float64 {
	return value + item.Ceiling*d.Weight
}

type MinimumDemandGroupAdjuster struct {
	Minimum float64
}

var _ DemandGroupAdjuster = (*MinimumDemandGroupAdjuster)(nil)

func (m *MinimumDemandGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandGroupAdjuster) Adjust(item *DemandGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDemandGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandGroupAdjuster = (*TieredDemandGroupAdjuster)(nil)

func (tdga *TieredDemandGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdga.Bounds))
}

func (tdga *TieredDemandGroupAdjuster) Adjust(item *DemandGroup, value float64) float64 {
	for index := range len(tdga.Bounds) {
		if value <= tdga.Bounds[index] && index < len(tdga.Rates) {
			return value * tdga.Rates[index]
		}
	}
	return value
}

// DemandGroupEngine runs the demand group steps in order and keeps a trace of each.
type DemandGroupEngine struct {
	Steps   []DemandGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandGroupEngine) Price(item *DemandGroup) float64 {
	current := item.ProjectedValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandGroupEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandGroupEngine) EvaluateAll(items []*DemandGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandGroupEngine() *DemandGroupEngine {
	return &DemandGroupEngine{
		Steps: []DemandGroupAdjuster{
			&PercentDemandGroupAdjuster{Percent: 25.0},
			&DemandGroupCeilingOffsetAdjuster{Weight: 1.51},
			&MinimumDemandGroupAdjuster{Minimum: 27.8},
			&TieredDemandGroupAdjuster{Bounds: []float64{1121.0, 1205.0}, Rates: []float64{1.07, 1.11}},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 44302.1,
	}
}

// DemandGroupReport totals of demand groups by locale.
type DemandGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandGroupReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDemandGroupReport(title string, items []*DemandGroup, clockValue clock.Clock) *DemandGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &DemandGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandGroupService moves demand groups through their life cycle and keeps a journal of what it did.
type DemandGroupService struct {
	Store     DemandGroupStore
	Validator *DemandGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandGroupEngine
}

func (d *DemandGroupService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandGroupService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand group %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DemandGroupService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand group %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DemandGroupService) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand group %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandGroupService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandGroupService(store DemandGroupStore, clockValue clock.Clock) *DemandGroupService {
	return &DemandGroupService{
		Store:     store,
		Validator: DefaultDemandGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandGroupEngine(),
	}
}

func MergeDemandGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DemandGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DemandGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
