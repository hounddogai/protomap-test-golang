// Package plan holds the clearance plan records of pricingops's clearance work, and the rules, stores, and
// calculations around them.
package plan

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

// ClearancePlanStatus where a clearance plan is in its life cycle.
type ClearancePlanStatus string

const (
	ClearancePlanStatusIdle     ClearancePlanStatus = "idle"
	ClearancePlanStatusWarming  ClearancePlanStatus = "warming"
	ClearancePlanStatusReady    ClearancePlanStatus = "ready"
	ClearancePlanStatusDraining ClearancePlanStatus = "draining"
	ClearancePlanStatusStopped  ClearancePlanStatus = "stopped"
)

// ClearancePlan is one clearance plan, with what the planners need to act on it.
type ClearancePlan struct {
	Code         string
	Label        string
	ExpiresAt    int
	Timezone     string
	BatchSize    int
	VendorID     string
	DiscountRate float64
	ReorderPoint int
	Approved     bool
	Pinned       bool
	Status       ClearancePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearancePlan) IsTerminal() bool {
	switch c.Status {
	case ClearancePlanStatusStopped:
		return true
	}
	return false
}

func (c *ClearancePlan) CanMoveTo(next ClearancePlanStatus) bool {
	switch c.Status {
	case ClearancePlanStatusIdle:
		switch next {
		case ClearancePlanStatusWarming, ClearancePlanStatusStopped:
			return true
		}
		return false
	case ClearancePlanStatusWarming:
		return next == ClearancePlanStatusStopped
	case ClearancePlanStatusReady:
		switch next {
		case ClearancePlanStatusDraining, ClearancePlanStatusStopped:
			return true
		}
		return false
	case ClearancePlanStatusDraining:
		switch next {
		case ClearancePlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *ClearancePlan) MoveTo(next ClearancePlanStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance plan %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ClearancePlan) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ClearancePlan) ProjectedVolume() float64 {
	return math.Round(float64(c.ReorderPoint)*c.DiscountRate*100) / 100
}

func (c *ClearancePlan) Copy() *ClearancePlan {
	return &ClearancePlan{
		Code:         c.Code,
		Label:        c.Label,
		ExpiresAt:    c.ExpiresAt,
		Timezone:     c.Timezone,
		BatchSize:    c.BatchSize,
		VendorID:     c.VendorID,
		DiscountRate: c.DiscountRate,
		ReorderPoint: c.ReorderPoint,
		Approved:     c.Approved,
		Pinned:       c.Pinned,
		Status:       c.Status,
	}
}

func (c *ClearancePlan) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClearancePlan starts a clearance plan in status idle.
func NewClearancePlan(code string, label string) *ClearancePlan {
	return &ClearancePlan{
		Code:         code,
		Label:        label,
		ExpiresAt:    0,
		Timezone:     "",
		BatchSize:    0,
		VendorID:     "",
		DiscountRate: 0.0,
		ReorderPoint: 0,
		Approved:     false,
		Pinned:       false,
		Status:       ClearancePlanStatusIdle,
	}
}

// ClearancePlanRule is a rule a clearance plan must pass. Check returns its problems, or none.
type ClearancePlanRule interface {
	Check(item *ClearancePlan) []string
}

type ClearancePlanCodeLengthRule struct {
	MaxLength int
}

var _ ClearancePlanRule = (*ClearancePlanCodeLengthRule)(nil)

func (c *ClearancePlanCodeLengthRule) Check(item *ClearancePlan) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearancePlanCodePrefixRule struct {
	Prefix string
}

var _ ClearancePlanRule = (*ClearancePlanCodePrefixRule)(nil)

func (c *ClearancePlanCodePrefixRule) Check(item *ClearancePlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearancePlanRequiredLabelRule struct {
	Message string
}

var _ ClearancePlanRule = (*ClearancePlanRequiredLabelRule)(nil)

func (c *ClearancePlanRequiredLabelRule) Check(item *ClearancePlan) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearancePlanTimezoneLengthRule struct {
	MaxLength int
}

var _ ClearancePlanRule = (*ClearancePlanTimezoneLengthRule)(nil)

func (c *ClearancePlanTimezoneLengthRule) Check(item *ClearancePlan) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearancePlanVendorIDLengthRule struct {
	MaxLength int
}

var _ ClearancePlanRule = (*ClearancePlanVendorIDLengthRule)(nil)

func (c *ClearancePlanVendorIDLengthRule) Check(item *ClearancePlan) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearancePlanRequiredCodeRule struct {
	Message string
}

var _ ClearancePlanRule = (*ClearancePlanRequiredCodeRule)(nil)

func (c *ClearancePlanRequiredCodeRule) Check(item *ClearancePlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearancePlanValidator runs every rule of a clearance plan.
type ClearancePlanValidator struct {
	Rules []ClearancePlanRule
}

func (c *ClearancePlanValidator) Validate(item *ClearancePlan) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearancePlanValidator) RequireValid(item *ClearancePlan) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearancePlanValidator) ValidateAll(items []*ClearancePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearancePlanValidator() *ClearancePlanValidator {
	return &ClearancePlanValidator{
		Rules: []ClearancePlanRule{
			&ClearancePlanCodeLengthRule{MaxLength: 32},
			&ClearancePlanCodePrefixRule{Prefix: "REF"},
			&ClearancePlanRequiredLabelRule{Message: "clearance plan needs this field"},
			&ClearancePlanTimezoneLengthRule{MaxLength: 120},
			&ClearancePlanVendorIDLengthRule{MaxLength: 80},
			&ClearancePlanRequiredCodeRule{Message: "clearance plan needs this field"},
		},
	}
}

// ClearancePlanStore keeps clearance plans by code.
type ClearancePlanStore interface {
	Find(code string) (*ClearancePlan, bool)
	Save(item *ClearancePlan)
	Remove(code string) bool
	List() []*ClearancePlan
}

// MemoryClearancePlanStore keeps records in memory, in the order they were first saved.
type MemoryClearancePlanStore struct {
	Items map[string]*ClearancePlan
	Order []string
}

var _ ClearancePlanStore = (*MemoryClearancePlanStore)(nil)

func (m *MemoryClearancePlanStore) Find(code string) (*ClearancePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearancePlanStore) Save(item *ClearancePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearancePlanStore) Remove(code string) bool {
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

func (m *MemoryClearancePlanStore) List() []*ClearancePlan {
	out := []*ClearancePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearancePlanStore() ClearancePlanStore {
	return &MemoryClearancePlanStore{Items: map[string]*ClearancePlan{}, Order: []string{}}
}

// CachedClearancePlanStore serves reads from a short-lived cache in front of another store.
type CachedClearancePlanStore struct {
	Inner  ClearancePlanStore
	Cache  *cache.TTLCache[*ClearancePlan]
	Hits   int
	Misses int
}

var _ ClearancePlanStore = (*CachedClearancePlanStore)(nil)

func (c *CachedClearancePlanStore) Find(code string) (*ClearancePlan, bool) {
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

func (c *CachedClearancePlanStore) Save(item *ClearancePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearancePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearancePlanStore) List() []*ClearancePlan {
	return c.Inner.List()
}

func NewCachedClearancePlanStore(inner ClearancePlanStore, ttl int, clockValue clock.Clock) ClearancePlanStore {
	return &CachedClearancePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearancePlan](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearancePlanQuery selects clearance plans. Empty fields match all.
type ClearancePlanQuery struct {
	Label        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (c *ClearancePlanQuery) Matches(item *ClearancePlan) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.BatchSize < c.MinBatchSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearancePlanQuery) Apply(items []*ClearancePlan) []*ClearancePlan {
	matched := collections.Filter(items, func(candidate *ClearancePlan) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearancePlans(store ClearancePlanStore, query *ClearancePlanQuery) []*ClearancePlan {
	return query.Apply(store.List())
}

// ClearancePlanModifier is one step of the clearance plan calculation.
type ClearancePlanModifier interface {
	Describe() string
	Adjust(item *ClearancePlan, value float64) float64
}

type FlaggedClearancePlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearancePlanModifier = (*FlaggedClearancePlanAdjuster)(nil)

func (f *FlaggedClearancePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearancePlanAdjuster) Adjust(item *ClearancePlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentClearancePlanAdjuster struct {
	Percent float64
}

var _ ClearancePlanModifier = (*PercentClearancePlanAdjuster)(nil)

func (p *PercentClearancePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearancePlanAdjuster) Adjust(item *ClearancePlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClearancePlanAdjuster struct {
	Minimum float64
}

var _ ClearancePlanModifier = (*MinimumClearancePlanAdjuster)(nil)

func (m *MinimumClearancePlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearancePlanAdjuster) Adjust(item *ClearancePlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ClearancePlanExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ ClearancePlanModifier = (*ClearancePlanExpiresAtOffsetAdjuster)(nil)

func (c *ClearancePlanExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", c.Weight)
}

func (c *ClearancePlanExpiresAtOffsetAdjuster) Adjust(item *ClearancePlan, value float64) float64 {
	return value + float64(item.ExpiresAt)*c.Weight
}

type TieredClearancePlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearancePlanModifier = (*TieredClearancePlanAdjuster)(nil)

func (tcpa *TieredClearancePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredClearancePlanAdjuster) Adjust(item *ClearancePlan, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

// ClearancePlanEngine runs the clearance plan steps in order and keeps a trace of each.
type ClearancePlanEngine struct {
	Steps   []ClearancePlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearancePlanEngine) Evaluate(item *ClearancePlan) float64 {
	current := item.ProjectedVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearancePlanEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearancePlanEngine) EvaluateAll(items []*ClearancePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClearancePlanEngine(flagsValue *flags.Registry) *ClearancePlanEngine {
	return &ClearancePlanEngine{
		Steps: []ClearancePlanModifier{
			&FlaggedClearancePlanAdjuster{Flags: flagsValue, Flag: "clearance-plan-regional", Percent: 3.8},
			&PercentClearancePlanAdjuster{Percent: 7.3},
			&MinimumClearancePlanAdjuster{Minimum: 16.0},
			&ClearancePlanExpiresAtOffsetAdjuster{Weight: 0.61},
			&TieredClearancePlanAdjuster{
				Bounds: []float64{3120.0, 5051.0, 6334.0},
				Rates:  []float64{0.82, 0.84, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 24156.6,
	}
}

// ClearancePlanReport totals of clearance plans by label.
type ClearancePlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearancePlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearancePlanReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildClearancePlanReport(title string, items []*ClearancePlan, clockValue clock.Clock) *ClearancePlanReport {
	groups := collections.GroupBy(items, func(entry *ClearancePlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearancePlan) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearancePlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearancePlanWorkflow moves clearance plans through their life cycle and keeps a journal of what it did.
type ClearancePlanWorkflow struct {
	Store     ClearancePlanStore
	Validator *ClearancePlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClearancePlanEngine
}

func (c *ClearancePlanWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearancePlanWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance plan %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearancePlanStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *ClearancePlanWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance plan %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearancePlanStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *ClearancePlanWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("clearance plan %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClearancePlanWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClearancePlanWorkflow(store ClearancePlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClearancePlanWorkflow {
	return &ClearancePlanWorkflow{
		Store:     store,
		Validator: DefaultClearancePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClearancePlanEngine(flagsValue),
	}
}

func MergeClearancePlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeClearancePlan runs the default retry policy against a probe that succeeds late.
func ProbeClearancePlan() int {
	policy := retry.DefaultPolicy("clearance-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
