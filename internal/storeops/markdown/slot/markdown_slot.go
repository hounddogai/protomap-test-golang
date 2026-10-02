// Package slot holds the markdown slot records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package slot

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

// MarkdownSlotStatus where a markdown slot is in its life cycle.
type MarkdownSlotStatus string

const (
	MarkdownSlotStatusCreated   MarkdownSlotStatus = "created"
	MarkdownSlotStatusValidated MarkdownSlotStatus = "validated"
	MarkdownSlotStatusPublished MarkdownSlotStatus = "published"
	MarkdownSlotStatusRetired   MarkdownSlotStatus = "retired"
)

// MarkdownSlot is a markdown slot. Its code is unique within a tenant.
type MarkdownSlot struct {
	Code        string
	Label       string
	VendorID    string
	Capacity    int
	Description string
	Cost        float64
	PackSize    int
	TaxCode     string
	Status      MarkdownSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownSlot) IsTerminal() bool {
	switch m.Status {
	case MarkdownSlotStatusRetired:
		return true
	}
	return false
}

func (m *MarkdownSlot) CanMoveTo(next MarkdownSlotStatus) bool {
	switch m.Status {
	case MarkdownSlotStatusCreated:
		return next == MarkdownSlotStatusValidated
	case MarkdownSlotStatusValidated:
		return next == MarkdownSlotStatusPublished || next == MarkdownSlotStatusRetired
	case MarkdownSlotStatusPublished:
		return next == MarkdownSlotStatusRetired
	}
	return false
}

func (m *MarkdownSlot) MoveTo(next MarkdownSlotStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown slot %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownSlot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *MarkdownSlot) NetValue() float64 {
	return math.Round((m.Cost+float64(m.Capacity))*100) / 100
}

func (m *MarkdownSlot) Copy() *MarkdownSlot {
	return &MarkdownSlot{
		Code:        m.Code,
		Label:       m.Label,
		VendorID:    m.VendorID,
		Capacity:    m.Capacity,
		Description: m.Description,
		Cost:        m.Cost,
		PackSize:    m.PackSize,
		TaxCode:     m.TaxCode,
		Status:      m.Status,
	}
}

func (m *MarkdownSlot) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownSlot starts a markdown slot in status created.
func NewMarkdownSlot(code string, label string) *MarkdownSlot {
	return &MarkdownSlot{
		Code:        code,
		Label:       label,
		VendorID:    "",
		Capacity:    0,
		Description: "",
		Cost:        0.0,
		PackSize:    0,
		TaxCode:     "",
		Status:      MarkdownSlotStatusCreated,
	}
}

// MarkdownSlotRule is a rule a markdown slot must pass. Check returns its problems, or none.
type MarkdownSlotRule interface {
	Check(item *MarkdownSlot) []string
}

type MarkdownSlotPackSizeRangeRule struct {
	Min int
	Max int
}

var _ MarkdownSlotRule = (*MarkdownSlotPackSizeRangeRule)(nil)

func (m *MarkdownSlotPackSizeRangeRule) Check(item *MarkdownSlot) []string {
	value := item.PackSize
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownSlotCostRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownSlotRule = (*MarkdownSlotCostRangeRule)(nil)

func (m *MarkdownSlotCostRangeRule) Check(item *MarkdownSlot) []string {
	value := item.Cost
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownSlotRequiredCodeRule struct {
	Message string
}

var _ MarkdownSlotRule = (*MarkdownSlotRequiredCodeRule)(nil)

func (m *MarkdownSlotRequiredCodeRule) Check(item *MarkdownSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownSlotValidator runs every rule of a markdown slot.
type MarkdownSlotValidator struct {
	Rules []MarkdownSlotRule
}

func (m *MarkdownSlotValidator) Validate(item *MarkdownSlot) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownSlotValidator) RequireValid(item *MarkdownSlot) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownSlotValidator) ValidateAll(items []*MarkdownSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownSlotValidator() *MarkdownSlotValidator {
	return &MarkdownSlotValidator{
		Rules: []MarkdownSlotRule{
			&MarkdownSlotPackSizeRangeRule{Min: 32, Max: 255},
			&MarkdownSlotCostRangeRule{Min: 4.1, Max: 4673.0},
			&MarkdownSlotRequiredCodeRule{Message: "markdown slot needs an entry"},
		},
	}
}

// MarkdownSlotStore keeps markdown slots by code.
type MarkdownSlotStore interface {
	Find(code string) (*MarkdownSlot, bool)
	Save(item *MarkdownSlot)
	Remove(code string) bool
	List() []*MarkdownSlot
}

// MemoryMarkdownSlotStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownSlotStore struct {
	Items map[string]*MarkdownSlot
	Order []string
}

var _ MarkdownSlotStore = (*MemoryMarkdownSlotStore)(nil)

func (m *MemoryMarkdownSlotStore) Find(code string) (*MarkdownSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownSlotStore) Save(item *MarkdownSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownSlotStore) Remove(code string) bool {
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

func (m *MemoryMarkdownSlotStore) List() []*MarkdownSlot {
	out := []*MarkdownSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownSlotStore() MarkdownSlotStore {
	return &MemoryMarkdownSlotStore{Items: map[string]*MarkdownSlot{}, Order: []string{}}
}

// CachedMarkdownSlotStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownSlotStore struct {
	Inner  MarkdownSlotStore
	Cache  *cache.TTLCache[*MarkdownSlot]
	Hits   int
	Misses int
}

var _ MarkdownSlotStore = (*CachedMarkdownSlotStore)(nil)

func (c *CachedMarkdownSlotStore) Find(code string) (*MarkdownSlot, bool) {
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

func (c *CachedMarkdownSlotStore) Save(item *MarkdownSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownSlotStore) List() []*MarkdownSlot {
	return c.Inner.List()
}

func NewCachedMarkdownSlotStore(inner MarkdownSlotStore, ttl int, clockValue clock.Clock) MarkdownSlotStore {
	return &CachedMarkdownSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownSlotQuery selects markdown slots. Empty fields match all.
type MarkdownSlotQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (m *MarkdownSlotQuery) Matches(item *MarkdownSlot) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.PackSize < m.MinPackSize {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownSlotQuery) Apply(items []*MarkdownSlot) []*MarkdownSlot {
	matched := collections.Filter(items, func(candidate *MarkdownSlot) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownSlots(store MarkdownSlotStore, query *MarkdownSlotQuery) []*MarkdownSlot {
	return query.Apply(store.List())
}

// MarkdownSlotStep is one step of the markdown slot calculation.
type MarkdownSlotStep interface {
	Describe() string
	Adjust(item *MarkdownSlot, value float64) float64
}

type FlaggedMarkdownSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownSlotStep = (*FlaggedMarkdownSlotAdjuster)(nil)

func (f *FlaggedMarkdownSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownSlotAdjuster) Adjust(item *MarkdownSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredMarkdownSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownSlotStep = (*TieredMarkdownSlotAdjuster)(nil)

func (tmsa *TieredMarkdownSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmsa.Bounds))
}

func (tmsa *TieredMarkdownSlotAdjuster) Adjust(item *MarkdownSlot, value float64) float64 {
	for index := range len(tmsa.Bounds) {
		if value <= tmsa.Bounds[index] && index < len(tmsa.Rates) {
			return value * tmsa.Rates[index]
		}
	}
	return value
}

type MarkdownSlotCapacityOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownSlotStep = (*MarkdownSlotCapacityOffsetAdjuster)(nil)

func (m *MarkdownSlotCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", m.Weight)
}

func (m *MarkdownSlotCapacityOffsetAdjuster) Adjust(item *MarkdownSlot, value float64) float64 {
	return value + float64(item.Capacity)*m.Weight
}

type PercentMarkdownSlotAdjuster struct {
	Percent float64
}

var _ MarkdownSlotStep = (*PercentMarkdownSlotAdjuster)(nil)

func (p *PercentMarkdownSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownSlotAdjuster) Adjust(item *MarkdownSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapMarkdownSlotAdjuster struct {
	Cap float64
}

var _ MarkdownSlotStep = (*CapMarkdownSlotAdjuster)(nil)

func (c *CapMarkdownSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownSlotAdjuster) Adjust(item *MarkdownSlot, value float64) float64 {
	return min(value, c.Cap)
}

// MarkdownSlotEngine runs the markdown slot steps in order and keeps a trace of each.
type MarkdownSlotEngine struct {
	Steps   []MarkdownSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownSlotEngine) Run(item *MarkdownSlot) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownSlotEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownSlotEngine) EvaluateAll(items []*MarkdownSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownSlotEngine(flagsValue *flags.Registry) *MarkdownSlotEngine {
	return &MarkdownSlotEngine{
		Steps: []MarkdownSlotStep{
			&FlaggedMarkdownSlotAdjuster{Flags: flagsValue, Flag: "markdown-slot-seasonal", Percent: -0.9},
			&TieredMarkdownSlotAdjuster{
				Bounds: []float64{1447.0, 4807.0, 7070.0, 8265.0},
				Rates:  []float64{1.08, 0.91, 1.17, 1.06},
			},
			&MarkdownSlotCapacityOffsetAdjuster{Weight: 0.41},
			&PercentMarkdownSlotAdjuster{Percent: -16.7},
			&CapMarkdownSlotAdjuster{Cap: 38044.0},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 26480.0,
	}
}

// MarkdownSlotReport totals of markdown slots by label.
type MarkdownSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownSlotReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownSlotReport(title string, items []*MarkdownSlot, clockValue clock.Clock) *MarkdownSlotReport {
	groups := collections.GroupBy(items, func(entry *MarkdownSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *MarkdownSlot) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &MarkdownSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownSlotCoordinator moves markdown slots through their life cycle and keeps a journal of what it did.
type MarkdownSlotCoordinator struct {
	Store     MarkdownSlotStore
	Validator *MarkdownSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownSlotEngine
}

func (m *MarkdownSlotCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownSlotCoordinator) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown slot %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownSlotStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *MarkdownSlotCoordinator) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown slot %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownSlotStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *MarkdownSlotCoordinator) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown slot %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownSlotCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownSlotCoordinator(store MarkdownSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownSlotCoordinator {
	return &MarkdownSlotCoordinator{
		Store:     store,
		Validator: DefaultMarkdownSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownSlotEngine(flagsValue),
	}
}

func MergeMarkdownSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func MarkdownSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MarkdownSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MarkdownSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
