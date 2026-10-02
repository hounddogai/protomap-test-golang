// Package disputeoverride holds the primary dispute override records of vendorhub's dispute work, and the
// rules, stores, and calculations around them.
package disputeoverride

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryDisputeOverrideStatus where a primary dispute override is in its life cycle.
type PrimaryDisputeOverrideStatus string

const (
	PrimaryDisputeOverrideStatusPlanned    PrimaryDisputeOverrideStatus = "planned"
	PrimaryDisputeOverrideStatusScheduled  PrimaryDisputeOverrideStatus = "scheduled"
	PrimaryDisputeOverrideStatusInProgress PrimaryDisputeOverrideStatus = "in_progress"
	PrimaryDisputeOverrideStatusCompleted  PrimaryDisputeOverrideStatus = "completed"
	PrimaryDisputeOverrideStatusCancelled  PrimaryDisputeOverrideStatus = "cancelled"
)

// PrimaryDisputeOverride is a primary dispute override. Its code is unique within a tenant.
type PrimaryDisputeOverride struct {
	Code            string
	Name            string
	Capacity        int
	UpdatedAt       int
	UnitPrice       float64
	Minimum         float64
	Brand           string
	Timezone        string
	Visible         bool
	DurationMinutes int
	Status          PrimaryDisputeOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryDisputeOverride) IsTerminal() bool {
	switch p.Status {
	case PrimaryDisputeOverrideStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryDisputeOverride) CanMoveTo(next PrimaryDisputeOverrideStatus) bool {
	switch p.Status {
	case PrimaryDisputeOverrideStatusPlanned:
		return next == PrimaryDisputeOverrideStatusScheduled
	case PrimaryDisputeOverrideStatusScheduled:
		return next == PrimaryDisputeOverrideStatusInProgress || next == PrimaryDisputeOverrideStatusCancelled
	case PrimaryDisputeOverrideStatusInProgress:
		return next == PrimaryDisputeOverrideStatusCompleted
	case PrimaryDisputeOverrideStatusCompleted:
		switch next {
		case PrimaryDisputeOverrideStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryDisputeOverride) MoveTo(next PrimaryDisputeOverrideStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary dispute override %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryDisputeOverride) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PrimaryDisputeOverride) WeightedExposure() float64 {
	return math.Round((p.Minimum-float64(p.UpdatedAt))*100) / 100
}

func (p *PrimaryDisputeOverride) Copy() *PrimaryDisputeOverride {
	return &PrimaryDisputeOverride{
		Code:            p.Code,
		Name:            p.Name,
		Capacity:        p.Capacity,
		UpdatedAt:       p.UpdatedAt,
		UnitPrice:       p.UnitPrice,
		Minimum:         p.Minimum,
		Brand:           p.Brand,
		Timezone:        p.Timezone,
		Visible:         p.Visible,
		DurationMinutes: p.DurationMinutes,
		Status:          p.Status,
	}
}

func (p *PrimaryDisputeOverride) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryDisputeOverride starts a primary dispute override in status planned.
func NewPrimaryDisputeOverride(code string, name string) *PrimaryDisputeOverride {
	return &PrimaryDisputeOverride{
		Code:            code,
		Name:            name,
		Capacity:        0,
		UpdatedAt:       0,
		UnitPrice:       0.0,
		Minimum:         0.0,
		Brand:           "",
		Timezone:        "",
		Visible:         false,
		DurationMinutes: 0,
		Status:          PrimaryDisputeOverrideStatusPlanned,
	}
}

// PrimaryDisputeOverrideRule is a rule a primary dispute override must pass. Check returns its problems, or
// none.
type PrimaryDisputeOverrideRule interface {
	Check(item *PrimaryDisputeOverride) []string
}

type PrimaryDisputeOverrideRequiredTimezoneRule struct {
	Message string
}

var _ PrimaryDisputeOverrideRule = (*PrimaryDisputeOverrideRequiredTimezoneRule)(nil)

func (p *PrimaryDisputeOverrideRequiredTimezoneRule) Check(item *PrimaryDisputeOverride) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryDisputeOverrideVisibleGuardRule struct {
	Limit int
}

var _ PrimaryDisputeOverrideRule = (*PrimaryDisputeOverrideVisibleGuardRule)(nil)

func (p *PrimaryDisputeOverrideVisibleGuardRule) Check(item *PrimaryDisputeOverride) []string {
	if item.Visible && item.Capacity > p.Limit {
		return []string{fmt.Sprintf("capacity %v exceeds %v while visible", item.Capacity, p.Limit)}
	}
	return []string{}
}

type PrimaryDisputeOverrideRequiredBrandRule struct {
	Message string
}

var _ PrimaryDisputeOverrideRule = (*PrimaryDisputeOverrideRequiredBrandRule)(nil)

func (p *PrimaryDisputeOverrideRequiredBrandRule) Check(item *PrimaryDisputeOverride) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryDisputeOverrideCapacityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryDisputeOverrideRule = (*PrimaryDisputeOverrideCapacityRangeRule)(nil)

func (p *PrimaryDisputeOverrideCapacityRangeRule) Check(item *PrimaryDisputeOverride) []string {
	value := item.Capacity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryDisputeOverrideValidator runs every rule of a primary dispute override.
type PrimaryDisputeOverrideValidator struct {
	Rules []PrimaryDisputeOverrideRule
}

func (p *PrimaryDisputeOverrideValidator) Validate(item *PrimaryDisputeOverride) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryDisputeOverrideValidator) RequireValid(item *PrimaryDisputeOverride) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryDisputeOverrideValidator) ValidateAll(items []*PrimaryDisputeOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryDisputeOverrideValidator() *PrimaryDisputeOverrideValidator {
	return &PrimaryDisputeOverrideValidator{
		Rules: []PrimaryDisputeOverrideRule{
			&PrimaryDisputeOverrideRequiredTimezoneRule{Message: "primary dispute override needs a value"},
			&PrimaryDisputeOverrideVisibleGuardRule{Limit: 120},
			&PrimaryDisputeOverrideRequiredBrandRule{Message: "primary dispute override needs an entry"},
			&PrimaryDisputeOverrideCapacityRangeRule{Min: 80, Max: 1000},
		},
	}
}

// PrimaryDisputeOverrideStore keeps primary dispute overrides by code.
type PrimaryDisputeOverrideStore interface {
	Find(code string) (*PrimaryDisputeOverride, bool)
	Save(item *PrimaryDisputeOverride)
	Remove(code string) bool
	List() []*PrimaryDisputeOverride
}

// MemoryPrimaryDisputeOverrideStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryDisputeOverrideStore struct {
	Items map[string]*PrimaryDisputeOverride
	Order []string
}

var _ PrimaryDisputeOverrideStore = (*MemoryPrimaryDisputeOverrideStore)(nil)

func (m *MemoryPrimaryDisputeOverrideStore) Find(code string) (*PrimaryDisputeOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryDisputeOverrideStore) Save(item *PrimaryDisputeOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryDisputeOverrideStore) Remove(code string) bool {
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

func (m *MemoryPrimaryDisputeOverrideStore) List() []*PrimaryDisputeOverride {
	out := []*PrimaryDisputeOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryDisputeOverrideStore() PrimaryDisputeOverrideStore {
	return &MemoryPrimaryDisputeOverrideStore{Items: map[string]*PrimaryDisputeOverride{}, Order: []string{}}
}

// CachedPrimaryDisputeOverrideStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryDisputeOverrideStore struct {
	Inner  PrimaryDisputeOverrideStore
	Cache  *cache.TTLCache[*PrimaryDisputeOverride]
	Hits   int
	Misses int
}

var _ PrimaryDisputeOverrideStore = (*CachedPrimaryDisputeOverrideStore)(nil)

func (c *CachedPrimaryDisputeOverrideStore) Find(code string) (*PrimaryDisputeOverride, bool) {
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

func (c *CachedPrimaryDisputeOverrideStore) Save(item *PrimaryDisputeOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryDisputeOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryDisputeOverrideStore) List() []*PrimaryDisputeOverride {
	return c.Inner.List()
}

func NewCachedPrimaryDisputeOverrideStore(inner PrimaryDisputeOverrideStore, ttl int, clockValue clock.Clock) PrimaryDisputeOverrideStore {
	return &CachedPrimaryDisputeOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryDisputeOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryDisputeOverrideQuery selects primary dispute overrides. Empty fields match all.
type PrimaryDisputeOverrideQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PrimaryDisputeOverrideQuery) Matches(item *PrimaryDisputeOverride) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryDisputeOverrideQuery) Apply(items []*PrimaryDisputeOverride) []*PrimaryDisputeOverride {
	matched := collections.Filter(items, func(candidate *PrimaryDisputeOverride) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryDisputeOverrides(store PrimaryDisputeOverrideStore, query *PrimaryDisputeOverrideQuery) []*PrimaryDisputeOverride {
	return query.Apply(store.List())
}

// PrimaryDisputeOverrideStep is one step of the primary dispute override calculation.
type PrimaryDisputeOverrideStep interface {
	Describe() string
	Adjust(item *PrimaryDisputeOverride, value float64) float64
}

type TieredPrimaryDisputeOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryDisputeOverrideStep = (*TieredPrimaryDisputeOverrideAdjuster)(nil)

func (tpdoa *TieredPrimaryDisputeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpdoa.Bounds))
}

func (tpdoa *TieredPrimaryDisputeOverrideAdjuster) Adjust(item *PrimaryDisputeOverride, value float64) float64 {
	for index := range len(tpdoa.Bounds) {
		if value <= tpdoa.Bounds[index] && index < len(tpdoa.Rates) {
			return value * tpdoa.Rates[index]
		}
	}
	return value
}

type CapPrimaryDisputeOverrideAdjuster struct {
	Cap float64
}

var _ PrimaryDisputeOverrideStep = (*CapPrimaryDisputeOverrideAdjuster)(nil)

func (c *CapPrimaryDisputeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryDisputeOverrideAdjuster) Adjust(item *PrimaryDisputeOverride, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPrimaryDisputeOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryDisputeOverrideStep = (*FlaggedPrimaryDisputeOverrideAdjuster)(nil)

func (f *FlaggedPrimaryDisputeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryDisputeOverrideAdjuster) Adjust(item *PrimaryDisputeOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NamePrimaryDisputeOverrideAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryDisputeOverrideStep = (*NamePrimaryDisputeOverrideAdjuster)(nil)

func (n *NamePrimaryDisputeOverrideAdjuster) Describe() string {
	return "by name"
}

func (n *NamePrimaryDisputeOverrideAdjuster) Adjust(item *PrimaryDisputeOverride, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PrimaryDisputeOverrideEngine runs the primary dispute override steps in order and keeps a trace of each.
type PrimaryDisputeOverrideEngine struct {
	Steps   []PrimaryDisputeOverrideStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryDisputeOverrideEngine) Evaluate(item *PrimaryDisputeOverride) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryDisputeOverrideEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryDisputeOverrideEngine) EvaluateAll(items []*PrimaryDisputeOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryDisputeOverrideEngine(flagsValue *flags.Registry) *PrimaryDisputeOverrideEngine {
	return &PrimaryDisputeOverrideEngine{
		Steps: []PrimaryDisputeOverrideStep{
			&TieredPrimaryDisputeOverrideAdjuster{
				Bounds: []float64{473.0, 4243.0, 4497.0, 6851.0},
				Rates:  []float64{0.81, 0.96, 0.81, 1.16},
			},
			&CapPrimaryDisputeOverrideAdjuster{Cap: 25597.0},
			&FlaggedPrimaryDisputeOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-dispute-override-fallback",
				Percent: -0.5,
			},
			&NamePrimaryDisputeOverrideAdjuster{Factors: map[string]float64{"online": 1.36, "central": 1.26}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 36836.5,
	}
}

// PrimaryDisputeOverrideReport totals of primary dispute overrides by name.
type PrimaryDisputeOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryDisputeOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryDisputeOverrideReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPrimaryDisputeOverrideReport(title string, items []*PrimaryDisputeOverride, clockValue clock.Clock) *PrimaryDisputeOverrideReport {
	groups := collections.GroupBy(items, func(entry *PrimaryDisputeOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryDisputeOverride) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryDisputeOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryDisputeOverrideCoordinator moves primary dispute overrides through their life cycle and keeps a
// journal of what it did.
type PrimaryDisputeOverrideCoordinator struct {
	Store     PrimaryDisputeOverrideStore
	Validator *PrimaryDisputeOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryDisputeOverrideEngine
}

func (p *PrimaryDisputeOverrideCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryDisputeOverrideCoordinator) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary dispute override %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryDisputeOverrideStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PrimaryDisputeOverrideCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary dispute override %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryDisputeOverrideStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PrimaryDisputeOverrideCoordinator) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary dispute override %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryDisputeOverrideCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryDisputeOverrideCoordinator(store PrimaryDisputeOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryDisputeOverrideCoordinator {
	return &PrimaryDisputeOverrideCoordinator{
		Store:     store,
		Validator: DefaultPrimaryDisputeOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryDisputeOverrideEngine(flagsValue),
	}
}

// NormalizePrimaryDisputeOverrideCode puts a primary dispute override code in its canonical PDO- form.
func NormalizePrimaryDisputeOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PDO-") {
		return clean
	}
	return fmt.Sprintf("PDO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePrimaryDisputeOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
