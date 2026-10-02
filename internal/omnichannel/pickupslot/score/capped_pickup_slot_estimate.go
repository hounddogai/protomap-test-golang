package score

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

// CappedPickupSlotEstimateStatus where a capped pickup slot estimate is in its life cycle.
type CappedPickupSlotEstimateStatus string

const (
	CappedPickupSlotEstimateStatusOpen     CappedPickupSlotEstimateStatus = "open"
	CappedPickupSlotEstimateStatusInReview CappedPickupSlotEstimateStatus = "in_review"
	CappedPickupSlotEstimateStatusResolved CappedPickupSlotEstimateStatus = "resolved"
	CappedPickupSlotEstimateStatusReopened CappedPickupSlotEstimateStatus = "reopened"
	CappedPickupSlotEstimateStatusArchived CappedPickupSlotEstimateStatus = "archived"
)

// CappedPickupSlotEstimate is a capped pickup slot estimate as the pickup slot team keeps it.
type CappedPickupSlotEstimate struct {
	Code        string
	Name        string
	Timezone    string
	Description string
	Revision    int
	Unit        string
	Status      CappedPickupSlotEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPickupSlotEstimate) IsTerminal() bool {
	switch c.Status {
	case CappedPickupSlotEstimateStatusArchived:
		return true
	}
	return false
}

func (c *CappedPickupSlotEstimate) CanMoveTo(next CappedPickupSlotEstimateStatus) bool {
	switch c.Status {
	case CappedPickupSlotEstimateStatusOpen:
		return next == CappedPickupSlotEstimateStatusReopened
	case CappedPickupSlotEstimateStatusInReview:
		switch next {
		case CappedPickupSlotEstimateStatusResolved:
			return true
		}
		return false
	case CappedPickupSlotEstimateStatusResolved:
		return next == CappedPickupSlotEstimateStatusReopened || next == CappedPickupSlotEstimateStatusArchived
	case CappedPickupSlotEstimateStatusReopened:
		return next == CappedPickupSlotEstimateStatusArchived
	}
	return false
}

func (c *CappedPickupSlotEstimate) MoveTo(next CappedPickupSlotEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped pickup slot estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CappedPickupSlotEstimate) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CappedPickupSlotEstimate) MeasuredValue() float64 {
	return float64(c.Revision)
}

func (c *CappedPickupSlotEstimate) Copy() *CappedPickupSlotEstimate {
	return &CappedPickupSlotEstimate{
		Code:        c.Code,
		Name:        c.Name,
		Timezone:    c.Timezone,
		Description: c.Description,
		Revision:    c.Revision,
		Unit:        c.Unit,
		Status:      c.Status,
	}
}

func (c *CappedPickupSlotEstimate) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedPickupSlotEstimate starts a capped pickup slot estimate in status open.
func NewCappedPickupSlotEstimate(code string, name string) *CappedPickupSlotEstimate {
	return &CappedPickupSlotEstimate{
		Code:        code,
		Name:        name,
		Timezone:    "",
		Description: "",
		Revision:    0,
		Unit:        "",
		Status:      CappedPickupSlotEstimateStatusOpen,
	}
}

// CappedPickupSlotEstimateRule is a rule a capped pickup slot estimate must pass. Check returns its problems,
// or none.
type CappedPickupSlotEstimateRule interface {
	Check(item *CappedPickupSlotEstimate) []string
}

type CappedPickupSlotEstimateDescriptionLengthRule struct {
	MaxLength int
}

var _ CappedPickupSlotEstimateRule = (*CappedPickupSlotEstimateDescriptionLengthRule)(nil)

func (c *CappedPickupSlotEstimateDescriptionLengthRule) Check(item *CappedPickupSlotEstimate) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPickupSlotEstimateCodeLengthRule struct {
	MaxLength int
}

var _ CappedPickupSlotEstimateRule = (*CappedPickupSlotEstimateCodeLengthRule)(nil)

func (c *CappedPickupSlotEstimateCodeLengthRule) Check(item *CappedPickupSlotEstimate) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPickupSlotEstimateAllowedNameRule struct {
	Allowed []string
}

var _ CappedPickupSlotEstimateRule = (*CappedPickupSlotEstimateAllowedNameRule)(nil)

func (c *CappedPickupSlotEstimateAllowedNameRule) Check(item *CappedPickupSlotEstimate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

// CappedPickupSlotEstimateValidator runs every rule of a capped pickup slot estimate.
type CappedPickupSlotEstimateValidator struct {
	Rules []CappedPickupSlotEstimateRule
}

func (c *CappedPickupSlotEstimateValidator) Validate(item *CappedPickupSlotEstimate) []string {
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

func (c *CappedPickupSlotEstimateValidator) RequireValid(item *CappedPickupSlotEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPickupSlotEstimateValidator) ValidateAll(items []*CappedPickupSlotEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPickupSlotEstimateValidator() *CappedPickupSlotEstimateValidator {
	return &CappedPickupSlotEstimateValidator{
		Rules: []CappedPickupSlotEstimateRule{
			&CappedPickupSlotEstimateDescriptionLengthRule{MaxLength: 16},
			&CappedPickupSlotEstimateCodeLengthRule{MaxLength: 16},
			&CappedPickupSlotEstimateAllowedNameRule{Allowed: []string{"seasonal", "tiered"}},
		},
	}
}

// CappedPickupSlotEstimateStore keeps capped pickup slot estimates by code.
type CappedPickupSlotEstimateStore interface {
	Find(code string) (*CappedPickupSlotEstimate, bool)
	Save(item *CappedPickupSlotEstimate)
	Remove(code string) bool
	List() []*CappedPickupSlotEstimate
}

// MemoryCappedPickupSlotEstimateStore keeps records in memory, in the order they were first saved.
type MemoryCappedPickupSlotEstimateStore struct {
	Items map[string]*CappedPickupSlotEstimate
	Order []string
}

var _ CappedPickupSlotEstimateStore = (*MemoryCappedPickupSlotEstimateStore)(nil)

func (m *MemoryCappedPickupSlotEstimateStore) Find(code string) (*CappedPickupSlotEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPickupSlotEstimateStore) Save(item *CappedPickupSlotEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPickupSlotEstimateStore) Remove(code string) bool {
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

func (m *MemoryCappedPickupSlotEstimateStore) List() []*CappedPickupSlotEstimate {
	out := []*CappedPickupSlotEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPickupSlotEstimateStore() CappedPickupSlotEstimateStore {
	return &MemoryCappedPickupSlotEstimateStore{
		Items: map[string]*CappedPickupSlotEstimate{},
		Order: []string{},
	}
}

// CachedCappedPickupSlotEstimateStore serves reads from a short-lived cache in front of another store.
type CachedCappedPickupSlotEstimateStore struct {
	Inner  CappedPickupSlotEstimateStore
	Cache  *cache.TTLCache[*CappedPickupSlotEstimate]
	Hits   int
	Misses int
}

var _ CappedPickupSlotEstimateStore = (*CachedCappedPickupSlotEstimateStore)(nil)

func (c *CachedCappedPickupSlotEstimateStore) Find(code string) (*CappedPickupSlotEstimate, bool) {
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

func (c *CachedCappedPickupSlotEstimateStore) Save(item *CappedPickupSlotEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPickupSlotEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPickupSlotEstimateStore) List() []*CappedPickupSlotEstimate {
	return c.Inner.List()
}

func NewCachedCappedPickupSlotEstimateStore(inner CappedPickupSlotEstimateStore, ttl int, clockValue clock.Clock) CappedPickupSlotEstimateStore {
	return &CachedCappedPickupSlotEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPickupSlotEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPickupSlotEstimateQuery selects capped pickup slot estimates. Empty fields match all.
type CappedPickupSlotEstimateQuery struct {
	Unit        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *CappedPickupSlotEstimateQuery) Matches(item *CappedPickupSlotEstimate) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPickupSlotEstimateQuery) Apply(items []*CappedPickupSlotEstimate) []*CappedPickupSlotEstimate {
	matched := collections.Filter(items, func(candidate *CappedPickupSlotEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPickupSlotEstimates(store CappedPickupSlotEstimateStore, query *CappedPickupSlotEstimateQuery) []*CappedPickupSlotEstimate {
	return query.Apply(store.List())
}

// CappedPickupSlotEstimateFactor is one step of the capped pickup slot estimate calculation.
type CappedPickupSlotEstimateFactor interface {
	Describe() string
	Adjust(item *CappedPickupSlotEstimate, value float64) float64
}

type PercentCappedPickupSlotEstimateAdjuster struct {
	Percent float64
}

var _ CappedPickupSlotEstimateFactor = (*PercentCappedPickupSlotEstimateAdjuster)(nil)

func (p *PercentCappedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCappedPickupSlotEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedPickupSlotEstimateFactor = (*FlaggedCappedPickupSlotEstimateAdjuster)(nil)

func (f *FlaggedCappedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCappedPickupSlotEstimateAdjuster struct {
	Cap float64
}

var _ CappedPickupSlotEstimateFactor = (*CapCappedPickupSlotEstimateAdjuster)(nil)

func (c *CapCappedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCappedPickupSlotEstimateAdjuster struct {
	Minimum float64
}

var _ CappedPickupSlotEstimateFactor = (*MinimumCappedPickupSlotEstimateAdjuster)(nil)

func (m *MinimumCappedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitCappedPickupSlotEstimateAdjuster struct {
	Factors map[string]float64
}

var _ CappedPickupSlotEstimateFactor = (*UnitCappedPickupSlotEstimateAdjuster)(nil)

func (u *UnitCappedPickupSlotEstimateAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCappedPickupSlotEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedPickupSlotEstimateFactor = (*TieredCappedPickupSlotEstimateAdjuster)(nil)

func (tcpsea *TieredCappedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpsea.Bounds))
}

func (tcpsea *TieredCappedPickupSlotEstimateAdjuster) Adjust(item *CappedPickupSlotEstimate, value float64) float64 {
	for index := range len(tcpsea.Bounds) {
		if value <= tcpsea.Bounds[index] && index < len(tcpsea.Rates) {
			return value * tcpsea.Rates[index]
		}
	}
	return value
}

// CappedPickupSlotEstimateEngine runs the capped pickup slot estimate steps in order and keeps a trace of
// each.
type CappedPickupSlotEstimateEngine struct {
	Steps   []CappedPickupSlotEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedPickupSlotEstimateEngine) Compute(item *CappedPickupSlotEstimate) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedPickupSlotEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedPickupSlotEstimateEngine) EvaluateAll(items []*CappedPickupSlotEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedPickupSlotEstimateEngine(flagsValue *flags.Registry) *CappedPickupSlotEstimateEngine {
	return &CappedPickupSlotEstimateEngine{
		Steps: []CappedPickupSlotEstimateFactor{
			&PercentCappedPickupSlotEstimateAdjuster{Percent: 23.4},
			&FlaggedCappedPickupSlotEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-pickup-slot-estimate-legacy",
				Percent: 7.0,
			},
			&CapCappedPickupSlotEstimateAdjuster{Cap: 33034.0},
			&MinimumCappedPickupSlotEstimateAdjuster{Minimum: 41.1},
			&UnitCappedPickupSlotEstimateAdjuster{Factors: map[string]float64{"east": 1.16, "west": 1.11}},
			&TieredCappedPickupSlotEstimateAdjuster{
				Bounds: []float64{3909.0, 4688.0, 5102.0, 6308.0},
				Rates:  []float64{0.86, 0.8, 0.95, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 37136.9,
	}
}

// CappedPickupSlotEstimateReport totals of capped pickup slot estimates by unit.
type CappedPickupSlotEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedPickupSlotEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedPickupSlotEstimateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCappedPickupSlotEstimateReport(title string, items []*CappedPickupSlotEstimate, clockValue clock.Clock) *CappedPickupSlotEstimateReport {
	groups := collections.GroupBy(items, func(entry *CappedPickupSlotEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedPickupSlotEstimate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedPickupSlotEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedPickupSlotEstimateManager moves capped pickup slot estimates through their life cycle and keeps a
// journal of what it did.
type CappedPickupSlotEstimateManager struct {
	Store     CappedPickupSlotEstimateStore
	Validator *CappedPickupSlotEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedPickupSlotEstimateEngine
}

func (c *CappedPickupSlotEstimateManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPickupSlotEstimateManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped pickup slot estimate %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPickupSlotEstimateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CappedPickupSlotEstimateManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped pickup slot estimate %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPickupSlotEstimateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CappedPickupSlotEstimateManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped pickup slot estimate %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedPickupSlotEstimateManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCappedPickupSlotEstimateManager(store CappedPickupSlotEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedPickupSlotEstimateManager {
	return &CappedPickupSlotEstimateManager{
		Store:     store,
		Validator: DefaultCappedPickupSlotEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedPickupSlotEstimateEngine(flagsValue),
	}
}

func CappedPickupSlotEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedPickupSlotEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
