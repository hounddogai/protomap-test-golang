// Package baseline holds the global cash drawer baseline records of storeops's cash drawer work, and the
// rules, stores, and calculations around them.
package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCashDrawerBaselineStatus where a global cash drawer baseline is in its life cycle.
type GlobalCashDrawerBaselineStatus string

const (
	GlobalCashDrawerBaselineStatusIdle     GlobalCashDrawerBaselineStatus = "idle"
	GlobalCashDrawerBaselineStatusWarming  GlobalCashDrawerBaselineStatus = "warming"
	GlobalCashDrawerBaselineStatusReady    GlobalCashDrawerBaselineStatus = "ready"
	GlobalCashDrawerBaselineStatusDraining GlobalCashDrawerBaselineStatus = "draining"
	GlobalCashDrawerBaselineStatusStopped  GlobalCashDrawerBaselineStatus = "stopped"
)

// GlobalCashDrawerBaseline is a global cash drawer baseline. Its code is unique within a tenant.
type GlobalCashDrawerBaseline struct {
	Code      string
	Name      string
	UnitPrice float64
	Sequence  int
	TaxCode   string
	Quantity  int
	Version   int
	Retries   int
	Region    string
	Status    GlobalCashDrawerBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCashDrawerBaseline) IsTerminal() bool {
	switch g.Status {
	case GlobalCashDrawerBaselineStatusStopped:
		return true
	}
	return false
}

func (g *GlobalCashDrawerBaseline) CanMoveTo(next GlobalCashDrawerBaselineStatus) bool {
	switch g.Status {
	case GlobalCashDrawerBaselineStatusIdle:
		switch next {
		case GlobalCashDrawerBaselineStatusWarming, GlobalCashDrawerBaselineStatusReady:
			return true
		}
		return false
	case GlobalCashDrawerBaselineStatusWarming:
		return next == GlobalCashDrawerBaselineStatusDraining || next == GlobalCashDrawerBaselineStatusStopped
	case GlobalCashDrawerBaselineStatusReady:
		switch next {
		case GlobalCashDrawerBaselineStatusDraining, GlobalCashDrawerBaselineStatusStopped:
			return true
		}
		return false
	case GlobalCashDrawerBaselineStatusDraining:
		return next == GlobalCashDrawerBaselineStatusStopped
	}
	return false
}

func (g *GlobalCashDrawerBaseline) MoveTo(next GlobalCashDrawerBaselineStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global cash drawer baseline %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Version += 1
	return nil
}

func (g *GlobalCashDrawerBaseline) Label() string {
	return fmt.Sprintf("%v %v", "global cash drawer baseline", g.Code)
}

func (g *GlobalCashDrawerBaseline) NetVolume() float64 {
	return math.Round(float64(g.Version)*float64(g.Sequence)*100) / 100
}

func (g *GlobalCashDrawerBaseline) Copy() *GlobalCashDrawerBaseline {
	return &GlobalCashDrawerBaseline{
		Code:      g.Code,
		Name:      g.Name,
		UnitPrice: g.UnitPrice,
		Sequence:  g.Sequence,
		TaxCode:   g.TaxCode,
		Quantity:  g.Quantity,
		Version:   g.Version,
		Retries:   g.Retries,
		Region:    g.Region,
		Status:    g.Status,
	}
}

func (g *GlobalCashDrawerBaseline) GroupKey() string {
	return text.Normalize(g.Region)
}

// NewGlobalCashDrawerBaseline starts a global cash drawer baseline in status idle.
func NewGlobalCashDrawerBaseline(code string, name string) *GlobalCashDrawerBaseline {
	return &GlobalCashDrawerBaseline{
		Code:      code,
		Name:      name,
		UnitPrice: 0.0,
		Sequence:  0,
		TaxCode:   "",
		Quantity:  0,
		Version:   0,
		Retries:   0,
		Region:    "",
		Status:    GlobalCashDrawerBaselineStatusIdle,
	}
}

// GlobalCashDrawerBaselineRule is a rule a global cash drawer baseline must pass. Check returns its problems,
// or none.
type GlobalCashDrawerBaselineRule interface {
	Check(item *GlobalCashDrawerBaseline) []string
}

type GlobalCashDrawerBaselineCodePrefixRule struct {
	Prefix string
}

var _ GlobalCashDrawerBaselineRule = (*GlobalCashDrawerBaselineCodePrefixRule)(nil)

func (g *GlobalCashDrawerBaselineCodePrefixRule) Check(item *GlobalCashDrawerBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalCashDrawerBaselineRequiredRegionRule struct {
	Message string
}

var _ GlobalCashDrawerBaselineRule = (*GlobalCashDrawerBaselineRequiredRegionRule)(nil)

func (g *GlobalCashDrawerBaselineRequiredRegionRule) Check(item *GlobalCashDrawerBaseline) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCashDrawerBaselineTaxCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCashDrawerBaselineRule = (*GlobalCashDrawerBaselineTaxCodeLengthRule)(nil)

func (g *GlobalCashDrawerBaselineTaxCodeLengthRule) Check(item *GlobalCashDrawerBaseline) []string {
	size := len(item.TaxCode)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalCashDrawerBaselineValidator runs every rule of a global cash drawer baseline.
type GlobalCashDrawerBaselineValidator struct {
	Rules []GlobalCashDrawerBaselineRule
}

func (g *GlobalCashDrawerBaselineValidator) Validate(item *GlobalCashDrawerBaseline) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCashDrawerBaselineValidator) RequireValid(item *GlobalCashDrawerBaseline) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCashDrawerBaselineValidator) ValidateAll(items []*GlobalCashDrawerBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCashDrawerBaselineValidator() *GlobalCashDrawerBaselineValidator {
	return &GlobalCashDrawerBaselineValidator{
		Rules: []GlobalCashDrawerBaselineRule{
			&GlobalCashDrawerBaselineCodePrefixRule{Prefix: "ACM"},
			&GlobalCashDrawerBaselineRequiredRegionRule{Message: "global cash drawer baseline needs an entry"},
			&GlobalCashDrawerBaselineTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// GlobalCashDrawerBaselineStore keeps global cash drawer baselines by code.
type GlobalCashDrawerBaselineStore interface {
	Find(code string) (*GlobalCashDrawerBaseline, bool)
	Save(item *GlobalCashDrawerBaseline)
	Remove(code string) bool
	List() []*GlobalCashDrawerBaseline
}

// MemoryGlobalCashDrawerBaselineStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCashDrawerBaselineStore struct {
	Items map[string]*GlobalCashDrawerBaseline
	Order []string
}

var _ GlobalCashDrawerBaselineStore = (*MemoryGlobalCashDrawerBaselineStore)(nil)

func (m *MemoryGlobalCashDrawerBaselineStore) Find(code string) (*GlobalCashDrawerBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCashDrawerBaselineStore) Save(item *GlobalCashDrawerBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCashDrawerBaselineStore) Remove(code string) bool {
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

func (m *MemoryGlobalCashDrawerBaselineStore) List() []*GlobalCashDrawerBaseline {
	out := []*GlobalCashDrawerBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCashDrawerBaselineStore() GlobalCashDrawerBaselineStore {
	return &MemoryGlobalCashDrawerBaselineStore{
		Items: map[string]*GlobalCashDrawerBaseline{},
		Order: []string{},
	}
}

// CachedGlobalCashDrawerBaselineStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCashDrawerBaselineStore struct {
	Inner  GlobalCashDrawerBaselineStore
	Cache  *cache.TTLCache[*GlobalCashDrawerBaseline]
	Hits   int
	Misses int
}

var _ GlobalCashDrawerBaselineStore = (*CachedGlobalCashDrawerBaselineStore)(nil)

func (c *CachedGlobalCashDrawerBaselineStore) Find(code string) (*GlobalCashDrawerBaseline, bool) {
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

func (c *CachedGlobalCashDrawerBaselineStore) Save(item *GlobalCashDrawerBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCashDrawerBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCashDrawerBaselineStore) List() []*GlobalCashDrawerBaseline {
	return c.Inner.List()
}

func NewCachedGlobalCashDrawerBaselineStore(inner GlobalCashDrawerBaselineStore, ttl int, clockValue clock.Clock) GlobalCashDrawerBaselineStore {
	return &CachedGlobalCashDrawerBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCashDrawerBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCashDrawerBaselineQuery selects global cash drawer baselines. Empty fields match all.
type GlobalCashDrawerBaselineQuery struct {
	Region       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (g *GlobalCashDrawerBaselineQuery) Matches(item *GlobalCashDrawerBaseline) bool {
	if g.Region != "" && text.Normalize(item.Region) != text.Normalize(g.Region) {
		return false
	}
	if item.UnitPrice < g.MinUnitPrice {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCashDrawerBaselineQuery) Apply(items []*GlobalCashDrawerBaseline) []*GlobalCashDrawerBaseline {
	matched := collections.Filter(items, func(candidate *GlobalCashDrawerBaseline) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCashDrawerBaselines(store GlobalCashDrawerBaselineStore, query *GlobalCashDrawerBaselineQuery) []*GlobalCashDrawerBaseline {
	return query.Apply(store.List())
}

// GlobalCashDrawerBaselineFactor is one step of the global cash drawer baseline calculation.
type GlobalCashDrawerBaselineFactor interface {
	Describe() string
	Adjust(item *GlobalCashDrawerBaseline, value float64) float64
}

type RegionGlobalCashDrawerBaselineAdjuster struct {
	Factors map[string]float64
}

var _ GlobalCashDrawerBaselineFactor = (*RegionGlobalCashDrawerBaselineAdjuster)(nil)

func (r *RegionGlobalCashDrawerBaselineAdjuster) Describe() string {
	return "by region"
}

func (r *RegionGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumGlobalCashDrawerBaselineAdjuster struct {
	Minimum float64
}

var _ GlobalCashDrawerBaselineFactor = (*MinimumGlobalCashDrawerBaselineAdjuster)(nil)

func (m *MinimumGlobalCashDrawerBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredGlobalCashDrawerBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalCashDrawerBaselineFactor = (*TieredGlobalCashDrawerBaselineAdjuster)(nil)

func (tgcdba *TieredGlobalCashDrawerBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgcdba.Bounds))
}

func (tgcdba *TieredGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	for index := range len(tgcdba.Bounds) {
		if value <= tgcdba.Bounds[index] && index < len(tgcdba.Rates) {
			return value * tgcdba.Rates[index]
		}
	}
	return value
}

type RoundingGlobalCashDrawerBaselineAdjuster struct {
	Step float64
}

var _ GlobalCashDrawerBaselineFactor = (*RoundingGlobalCashDrawerBaselineAdjuster)(nil)

func (r *RoundingGlobalCashDrawerBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedGlobalCashDrawerBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCashDrawerBaselineFactor = (*FlaggedGlobalCashDrawerBaselineAdjuster)(nil)

func (f *FlaggedGlobalCashDrawerBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapGlobalCashDrawerBaselineAdjuster struct {
	Cap float64
}

var _ GlobalCashDrawerBaselineFactor = (*CapGlobalCashDrawerBaselineAdjuster)(nil)

func (c *CapGlobalCashDrawerBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalCashDrawerBaselineAdjuster) Adjust(item *GlobalCashDrawerBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// GlobalCashDrawerBaselineEngine runs the global cash drawer baseline steps in order and keeps a trace of
// each.
type GlobalCashDrawerBaselineEngine struct {
	Steps   []GlobalCashDrawerBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCashDrawerBaselineEngine) Run(item *GlobalCashDrawerBaseline) float64 {
	current := item.NetVolume()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCashDrawerBaselineEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCashDrawerBaselineEngine) EvaluateAll(items []*GlobalCashDrawerBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalCashDrawerBaselineEngine(flagsValue *flags.Registry) *GlobalCashDrawerBaselineEngine {
	return &GlobalCashDrawerBaselineEngine{
		Steps: []GlobalCashDrawerBaselineFactor{
			&RegionGlobalCashDrawerBaselineAdjuster{Factors: map[string]float64{"south": 1.21}},
			&MinimumGlobalCashDrawerBaselineAdjuster{Minimum: 40.5},
			&TieredGlobalCashDrawerBaselineAdjuster{
				Bounds: []float64{83.0, 6076.0},
				Rates:  []float64{1.05, 0.99},
			},
			&RoundingGlobalCashDrawerBaselineAdjuster{Step: 0.25},
			&FlaggedGlobalCashDrawerBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "global-cash-drawer-baseline-rolling",
				Percent: -6.2,
			},
			&CapGlobalCashDrawerBaselineAdjuster{Cap: 4661.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 21389.8,
	}
}

// GlobalCashDrawerBaselineWorkflow moves global cash drawer baselines through their life cycle and keeps a
// journal of what it did.
type GlobalCashDrawerBaselineWorkflow struct {
	Store     GlobalCashDrawerBaselineStore
	Validator *GlobalCashDrawerBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalCashDrawerBaselineEngine
}

func (g *GlobalCashDrawerBaselineWorkflow) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCashDrawerBaselineWorkflow) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cash drawer baseline %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCashDrawerBaselineStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (g *GlobalCashDrawerBaselineWorkflow) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cash drawer baseline %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCashDrawerBaselineStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (g *GlobalCashDrawerBaselineWorkflow) Score(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global cash drawer baseline %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalCashDrawerBaselineWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalCashDrawerBaselineWorkflow(store GlobalCashDrawerBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalCashDrawerBaselineWorkflow {
	return &GlobalCashDrawerBaselineWorkflow{
		Store:     store,
		Validator: DefaultGlobalCashDrawerBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalCashDrawerBaselineEngine(flagsValue),
	}
}

func GlobalCashDrawerBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func GlobalCashDrawerBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyGlobalCashDrawerBaseline names the band a global cash drawer baseline score falls in.
func ClassifyGlobalCashDrawerBaseline(score float64) string {
	if score < 4.2 {
		return "minimal"
	}
	if score < 4.5 {
		return "elevated"
	}
	if score < 15.6 {
		return "watch"
	}
	if score < 44.1 {
		return "medium"
	}
	return "low"
}
