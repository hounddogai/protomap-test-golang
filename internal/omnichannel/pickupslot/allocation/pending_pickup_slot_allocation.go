// Package allocation holds the pending pickup slot allocation records of omnichannel's pickup slot work, and
// the rules, stores, and calculations around them.
package allocation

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

// PendingPickupSlotAllocationStatus where a pending pickup slot allocation is in its life cycle.
type PendingPickupSlotAllocationStatus string

const (
	PendingPickupSlotAllocationStatusCreated   PendingPickupSlotAllocationStatus = "created"
	PendingPickupSlotAllocationStatusValidated PendingPickupSlotAllocationStatus = "validated"
	PendingPickupSlotAllocationStatusPublished PendingPickupSlotAllocationStatus = "published"
	PendingPickupSlotAllocationStatusRetired   PendingPickupSlotAllocationStatus = "retired"
)

// PendingPickupSlotAllocation is one pending pickup slot allocation, with what the planners need to act on
// it.
type PendingPickupSlotAllocation struct {
	Code         string
	Title        string
	Brand        string
	Checksum     string
	ShelfCode    string
	ReorderPoint int
	Timezone     string
	ListPrice    float64
	Region       string
	Status       PendingPickupSlotAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPickupSlotAllocation) IsTerminal() bool {
	switch p.Status {
	case PendingPickupSlotAllocationStatusRetired:
		return true
	}
	return false
}

func (p *PendingPickupSlotAllocation) CanMoveTo(next PendingPickupSlotAllocationStatus) bool {
	switch p.Status {
	case PendingPickupSlotAllocationStatusCreated:
		switch next {
		case PendingPickupSlotAllocationStatusValidated:
			return true
		}
		return false
	case PendingPickupSlotAllocationStatusValidated:
		return next == PendingPickupSlotAllocationStatusPublished || next == PendingPickupSlotAllocationStatusRetired
	case PendingPickupSlotAllocationStatusPublished:
		return next == PendingPickupSlotAllocationStatusRetired
	}
	return false
}

func (p *PendingPickupSlotAllocation) MoveTo(next PendingPickupSlotAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending pickup slot allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPickupSlotAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PendingPickupSlotAllocation) EffectiveExposure() float64 {
	return math.Round((float64(p.ReorderPoint)+p.ListPrice)*100) / 100
}

func (p *PendingPickupSlotAllocation) Copy() *PendingPickupSlotAllocation {
	return &PendingPickupSlotAllocation{
		Code:         p.Code,
		Title:        p.Title,
		Brand:        p.Brand,
		Checksum:     p.Checksum,
		ShelfCode:    p.ShelfCode,
		ReorderPoint: p.ReorderPoint,
		Timezone:     p.Timezone,
		ListPrice:    p.ListPrice,
		Region:       p.Region,
		Status:       p.Status,
	}
}

func (p *PendingPickupSlotAllocation) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPendingPickupSlotAllocation starts a pending pickup slot allocation in status created.
func NewPendingPickupSlotAllocation(code string, title string) *PendingPickupSlotAllocation {
	return &PendingPickupSlotAllocation{
		Code:         code,
		Title:        title,
		Brand:        "",
		Checksum:     "",
		ShelfCode:    "",
		ReorderPoint: 0,
		Timezone:     "",
		ListPrice:    0.0,
		Region:       "",
		Status:       PendingPickupSlotAllocationStatusCreated,
	}
}

// PendingPickupSlotAllocationRule is a rule a pending pickup slot allocation must pass. Check returns its
// problems, or none.
type PendingPickupSlotAllocationRule interface {
	Check(item *PendingPickupSlotAllocation) []string
}

type PendingPickupSlotAllocationCodePrefixRule struct {
	Prefix string
}

var _ PendingPickupSlotAllocationRule = (*PendingPickupSlotAllocationCodePrefixRule)(nil)

func (p *PendingPickupSlotAllocationCodePrefixRule) Check(item *PendingPickupSlotAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingPickupSlotAllocationRequiredBrandRule struct {
	Message string
}

var _ PendingPickupSlotAllocationRule = (*PendingPickupSlotAllocationRequiredBrandRule)(nil)

func (p *PendingPickupSlotAllocationRequiredBrandRule) Check(item *PendingPickupSlotAllocation) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingPickupSlotAllocationChecksumLengthRule struct {
	MaxLength int
}

var _ PendingPickupSlotAllocationRule = (*PendingPickupSlotAllocationChecksumLengthRule)(nil)

func (p *PendingPickupSlotAllocationChecksumLengthRule) Check(item *PendingPickupSlotAllocation) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPickupSlotAllocationReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PendingPickupSlotAllocationRule = (*PendingPickupSlotAllocationReorderPointRangeRule)(nil)

func (p *PendingPickupSlotAllocationReorderPointRangeRule) Check(item *PendingPickupSlotAllocation) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, p.Max))
	}
	return problems
}

type PendingPickupSlotAllocationRequiredChecksumRule struct {
	Message string
}

var _ PendingPickupSlotAllocationRule = (*PendingPickupSlotAllocationRequiredChecksumRule)(nil)

func (p *PendingPickupSlotAllocationRequiredChecksumRule) Check(item *PendingPickupSlotAllocation) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingPickupSlotAllocationValidator runs every rule of a pending pickup slot allocation.
type PendingPickupSlotAllocationValidator struct {
	Rules []PendingPickupSlotAllocationRule
}

func (p *PendingPickupSlotAllocationValidator) Validate(item *PendingPickupSlotAllocation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingPickupSlotAllocationValidator) RequireValid(item *PendingPickupSlotAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPickupSlotAllocationValidator) ValidateAll(items []*PendingPickupSlotAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPickupSlotAllocationValidator() *PendingPickupSlotAllocationValidator {
	return &PendingPickupSlotAllocationValidator{
		Rules: []PendingPickupSlotAllocationRule{
			&PendingPickupSlotAllocationCodePrefixRule{Prefix: "OPS"},
			&PendingPickupSlotAllocationRequiredBrandRule{
				Message: "pending pickup slot allocation needs a value",
			},
			&PendingPickupSlotAllocationChecksumLengthRule{MaxLength: 3600},
			&PendingPickupSlotAllocationReorderPointRangeRule{Min: 16, Max: 120},
			&PendingPickupSlotAllocationRequiredChecksumRule{
				Message: "pending pickup slot allocation needs an entry",
			},
		},
	}
}

// PendingPickupSlotAllocationStore keeps pending pickup slot allocations by code.
type PendingPickupSlotAllocationStore interface {
	Find(code string) (*PendingPickupSlotAllocation, bool)
	Save(item *PendingPickupSlotAllocation)
	Remove(code string) bool
	List() []*PendingPickupSlotAllocation
}

// MemoryPendingPickupSlotAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPendingPickupSlotAllocationStore struct {
	Items map[string]*PendingPickupSlotAllocation
	Order []string
}

var _ PendingPickupSlotAllocationStore = (*MemoryPendingPickupSlotAllocationStore)(nil)

func (m *MemoryPendingPickupSlotAllocationStore) Find(code string) (*PendingPickupSlotAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPickupSlotAllocationStore) Save(item *PendingPickupSlotAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPickupSlotAllocationStore) Remove(code string) bool {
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

func (m *MemoryPendingPickupSlotAllocationStore) List() []*PendingPickupSlotAllocation {
	out := []*PendingPickupSlotAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPickupSlotAllocationStore() PendingPickupSlotAllocationStore {
	return &MemoryPendingPickupSlotAllocationStore{
		Items: map[string]*PendingPickupSlotAllocation{},
		Order: []string{},
	}
}

// CachedPendingPickupSlotAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPendingPickupSlotAllocationStore struct {
	Inner  PendingPickupSlotAllocationStore
	Cache  *cache.TTLCache[*PendingPickupSlotAllocation]
	Hits   int
	Misses int
}

var _ PendingPickupSlotAllocationStore = (*CachedPendingPickupSlotAllocationStore)(nil)

func (c *CachedPendingPickupSlotAllocationStore) Find(code string) (*PendingPickupSlotAllocation, bool) {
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

func (c *CachedPendingPickupSlotAllocationStore) Save(item *PendingPickupSlotAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPickupSlotAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPickupSlotAllocationStore) List() []*PendingPickupSlotAllocation {
	return c.Inner.List()
}

func NewCachedPendingPickupSlotAllocationStore(inner PendingPickupSlotAllocationStore, ttl int, clockValue clock.Clock) PendingPickupSlotAllocationStore {
	return &CachedPendingPickupSlotAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPickupSlotAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPickupSlotAllocationQuery selects pending pickup slot allocations. Empty fields match all.
type PendingPickupSlotAllocationQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PendingPickupSlotAllocationQuery) Matches(item *PendingPickupSlotAllocation) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPickupSlotAllocationQuery) Apply(items []*PendingPickupSlotAllocation) []*PendingPickupSlotAllocation {
	matched := collections.Filter(items, func(candidate *PendingPickupSlotAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPickupSlotAllocations(store PendingPickupSlotAllocationStore, query *PendingPickupSlotAllocationQuery) []*PendingPickupSlotAllocation {
	return query.Apply(store.List())
}

// PendingPickupSlotAllocationFactor is one step of the pending pickup slot allocation calculation.
type PendingPickupSlotAllocationFactor interface {
	Describe() string
	Adjust(item *PendingPickupSlotAllocation, value float64) float64
}

type RoundingPendingPickupSlotAllocationAdjuster struct {
	Step float64
}

var _ PendingPickupSlotAllocationFactor = (*RoundingPendingPickupSlotAllocationAdjuster)(nil)

func (r *RoundingPendingPickupSlotAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingPickupSlotAllocationAdjuster) Adjust(item *PendingPickupSlotAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPendingPickupSlotAllocationAdjuster struct {
	Minimum float64
}

var _ PendingPickupSlotAllocationFactor = (*MinimumPendingPickupSlotAllocationAdjuster)(nil)

func (m *MinimumPendingPickupSlotAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingPickupSlotAllocationAdjuster) Adjust(item *PendingPickupSlotAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPendingPickupSlotAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingPickupSlotAllocationFactor = (*FlaggedPendingPickupSlotAllocationAdjuster)(nil)

func (f *FlaggedPendingPickupSlotAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingPickupSlotAllocationAdjuster) Adjust(item *PendingPickupSlotAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPendingPickupSlotAllocationAdjuster struct {
	Percent float64
}

var _ PendingPickupSlotAllocationFactor = (*PercentPendingPickupSlotAllocationAdjuster)(nil)

func (p *PercentPendingPickupSlotAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingPickupSlotAllocationAdjuster) Adjust(item *PendingPickupSlotAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PendingPickupSlotAllocationEngine runs the pending pickup slot allocation steps in order and keeps a trace
// of each.
type PendingPickupSlotAllocationEngine struct {
	Steps   []PendingPickupSlotAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPickupSlotAllocationEngine) Evaluate(item *PendingPickupSlotAllocation) float64 {
	current := item.EffectiveExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingPickupSlotAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPickupSlotAllocationEngine) EvaluateAll(items []*PendingPickupSlotAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingPickupSlotAllocationEngine(flagsValue *flags.Registry) *PendingPickupSlotAllocationEngine {
	return &PendingPickupSlotAllocationEngine{
		Steps: []PendingPickupSlotAllocationFactor{
			&RoundingPendingPickupSlotAllocationAdjuster{Step: 0.5},
			&MinimumPendingPickupSlotAllocationAdjuster{Minimum: 24.1},
			&FlaggedPendingPickupSlotAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-pickup-slot-allocation-default",
				Percent: 4.8,
			},
			&PercentPendingPickupSlotAllocationAdjuster{Percent: -10.3},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 77390.9,
	}
}

// PendingPickupSlotAllocationReport totals of pending pickup slot allocations by region.
type PendingPickupSlotAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingPickupSlotAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingPickupSlotAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingPickupSlotAllocationReport(title string, items []*PendingPickupSlotAllocation, clockValue clock.Clock) *PendingPickupSlotAllocationReport {
	groups := collections.GroupBy(items, func(entry *PendingPickupSlotAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingPickupSlotAllocation) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingPickupSlotAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PendingPickupSlotAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// PendingPickupSlotAllocationBudgetFit counts how many amounts fit in a budget of 91344.0, in order.
func PendingPickupSlotAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91344.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingPickupSlotAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePendingPickupSlotAllocationCode puts a pending pickup slot allocation code in its canonical PPSA-
// form.
func NormalizePendingPickupSlotAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPSA-") {
		return clean
	}
	return fmt.Sprintf("PPSA-%v", strings.ReplaceAll(clean, " ", "-"))
}
