// Package estimate holds the competitor quote estimate records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package estimate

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

// CompetitorQuoteEstimateStatus where a competitor quote estimate is in its life cycle.
type CompetitorQuoteEstimateStatus string

const (
	CompetitorQuoteEstimateStatusNew     CompetitorQuoteEstimateStatus = "new"
	CompetitorQuoteEstimateStatusQueued  CompetitorQuoteEstimateStatus = "queued"
	CompetitorQuoteEstimateStatusRunning CompetitorQuoteEstimateStatus = "running"
	CompetitorQuoteEstimateStatusDone    CompetitorQuoteEstimateStatus = "done"
	CompetitorQuoteEstimateStatusFailed  CompetitorQuoteEstimateStatus = "failed"
)

// CompetitorQuoteEstimate is the record of a competitor quote estimate and its current status.
type CompetitorQuoteEstimate struct {
	Code            string
	Name            string
	Tags            []string
	DurationMinutes int
	Sequence        int
	Unit            string
	UpdatedAt       int
	VendorID        string
	Status          CompetitorQuoteEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteEstimate) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteEstimateStatusFailed:
		return true
	}
	return false
}

func (c *CompetitorQuoteEstimate) CanMoveTo(next CompetitorQuoteEstimateStatus) bool {
	switch c.Status {
	case CompetitorQuoteEstimateStatusNew:
		return next == CompetitorQuoteEstimateStatusQueued
	case CompetitorQuoteEstimateStatusQueued:
		return next == CompetitorQuoteEstimateStatusFailed
	case CompetitorQuoteEstimateStatusRunning:
		return next == CompetitorQuoteEstimateStatusDone
	case CompetitorQuoteEstimateStatusDone:
		switch next {
		case CompetitorQuoteEstimateStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteEstimate) MoveTo(next CompetitorQuoteEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteEstimate) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote estimate", c.Code)
}

func (c *CompetitorQuoteEstimate) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CompetitorQuoteEstimate) NetLoad() float64 {
	return math.Round(float64(c.UpdatedAt)*float64(c.DurationMinutes)*100) / 100
}

func (c *CompetitorQuoteEstimate) Copy() *CompetitorQuoteEstimate {
	return &CompetitorQuoteEstimate{
		Code:            c.Code,
		Name:            c.Name,
		Tags:            c.Tags,
		DurationMinutes: c.DurationMinutes,
		Sequence:        c.Sequence,
		Unit:            c.Unit,
		UpdatedAt:       c.UpdatedAt,
		VendorID:        c.VendorID,
		Status:          c.Status,
	}
}

func (c *CompetitorQuoteEstimate) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCompetitorQuoteEstimate starts a competitor quote estimate in status new.
func NewCompetitorQuoteEstimate(code string, name string) *CompetitorQuoteEstimate {
	return &CompetitorQuoteEstimate{
		Code:            code,
		Name:            name,
		Tags:            []string{},
		DurationMinutes: 0,
		Sequence:        0,
		Unit:            "",
		UpdatedAt:       0,
		VendorID:        "",
		Status:          CompetitorQuoteEstimateStatusNew,
	}
}

// CompetitorQuoteEstimateRule is a rule a competitor quote estimate must pass. Check returns its problems, or
// none.
type CompetitorQuoteEstimateRule interface {
	Check(item *CompetitorQuoteEstimate) []string
}

type CompetitorQuoteEstimateAllowedNameRule struct {
	Allowed []string
}

var _ CompetitorQuoteEstimateRule = (*CompetitorQuoteEstimateAllowedNameRule)(nil)

func (c *CompetitorQuoteEstimateAllowedNameRule) Check(item *CompetitorQuoteEstimate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

type CompetitorQuoteEstimateUnitLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteEstimateRule = (*CompetitorQuoteEstimateUnitLengthRule)(nil)

func (c *CompetitorQuoteEstimateUnitLengthRule) Check(item *CompetitorQuoteEstimate) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteEstimateRequiredUnitRule struct {
	Message string
}

var _ CompetitorQuoteEstimateRule = (*CompetitorQuoteEstimateRequiredUnitRule)(nil)

func (c *CompetitorQuoteEstimateRequiredUnitRule) Check(item *CompetitorQuoteEstimate) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteEstimateRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteEstimateRule = (*CompetitorQuoteEstimateRequiredCodeRule)(nil)

func (c *CompetitorQuoteEstimateRequiredCodeRule) Check(item *CompetitorQuoteEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteEstimateRequiredVendorIDRule struct {
	Message string
}

var _ CompetitorQuoteEstimateRule = (*CompetitorQuoteEstimateRequiredVendorIDRule)(nil)

func (c *CompetitorQuoteEstimateRequiredVendorIDRule) Check(item *CompetitorQuoteEstimate) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CompetitorQuoteEstimateValidator runs every rule of a competitor quote estimate.
type CompetitorQuoteEstimateValidator struct {
	Rules []CompetitorQuoteEstimateRule
}

func (c *CompetitorQuoteEstimateValidator) Validate(item *CompetitorQuoteEstimate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteEstimateValidator) RequireValid(item *CompetitorQuoteEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteEstimateValidator) ValidateAll(items []*CompetitorQuoteEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteEstimateValidator() *CompetitorQuoteEstimateValidator {
	return &CompetitorQuoteEstimateValidator{
		Rules: []CompetitorQuoteEstimateRule{
			&CompetitorQuoteEstimateAllowedNameRule{Allowed: []string{"primary", "tiered"}},
			&CompetitorQuoteEstimateUnitLengthRule{MaxLength: 3600},
			&CompetitorQuoteEstimateRequiredUnitRule{Message: "competitor quote estimate needs a value"},
			&CompetitorQuoteEstimateRequiredCodeRule{Message: "competitor quote estimate needs an entry"},
			&CompetitorQuoteEstimateRequiredVendorIDRule{Message: "competitor quote estimate needs this field"},
		},
	}
}

// CompetitorQuoteEstimateStore keeps competitor quote estimates by code.
type CompetitorQuoteEstimateStore interface {
	Find(code string) (*CompetitorQuoteEstimate, bool)
	Save(item *CompetitorQuoteEstimate)
	Remove(code string) bool
	List() []*CompetitorQuoteEstimate
}

// MemoryCompetitorQuoteEstimateStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteEstimateStore struct {
	Items map[string]*CompetitorQuoteEstimate
	Order []string
}

var _ CompetitorQuoteEstimateStore = (*MemoryCompetitorQuoteEstimateStore)(nil)

func (m *MemoryCompetitorQuoteEstimateStore) Find(code string) (*CompetitorQuoteEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteEstimateStore) Save(item *CompetitorQuoteEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteEstimateStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteEstimateStore) List() []*CompetitorQuoteEstimate {
	out := []*CompetitorQuoteEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteEstimateStore() CompetitorQuoteEstimateStore {
	return &MemoryCompetitorQuoteEstimateStore{Items: map[string]*CompetitorQuoteEstimate{}, Order: []string{}}
}

// CachedCompetitorQuoteEstimateStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteEstimateStore struct {
	Inner  CompetitorQuoteEstimateStore
	Cache  *cache.TTLCache[*CompetitorQuoteEstimate]
	Hits   int
	Misses int
}

var _ CompetitorQuoteEstimateStore = (*CachedCompetitorQuoteEstimateStore)(nil)

func (c *CachedCompetitorQuoteEstimateStore) Find(code string) (*CompetitorQuoteEstimate, bool) {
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

func (c *CachedCompetitorQuoteEstimateStore) Save(item *CompetitorQuoteEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteEstimateStore) List() []*CompetitorQuoteEstimate {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteEstimateStore(inner CompetitorQuoteEstimateStore, ttl int, clockValue clock.Clock) CompetitorQuoteEstimateStore {
	return &CachedCompetitorQuoteEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteEstimateQuery selects competitor quote estimates. Empty fields match all.
type CompetitorQuoteEstimateQuery struct {
	Unit         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteEstimateQuery) Matches(item *CompetitorQuoteEstimate) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteEstimateQuery) Apply(items []*CompetitorQuoteEstimate) []*CompetitorQuoteEstimate {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteEstimates(store CompetitorQuoteEstimateStore, query *CompetitorQuoteEstimateQuery) []*CompetitorQuoteEstimate {
	return query.Apply(store.List())
}

// CompetitorQuoteEstimateModifier is one step of the competitor quote estimate calculation.
type CompetitorQuoteEstimateModifier interface {
	Describe() string
	Adjust(item *CompetitorQuoteEstimate, value float64) float64
}

type CapCompetitorQuoteEstimateAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteEstimateModifier = (*CapCompetitorQuoteEstimateAdjuster)(nil)

func (c *CapCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteEstimateAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCompetitorQuoteEstimateAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteEstimateModifier = (*MinimumCompetitorQuoteEstimateAdjuster)(nil)

func (m *MinimumCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteEstimateAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitCompetitorQuoteEstimateAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteEstimateModifier = (*UnitCompetitorQuoteEstimateAdjuster)(nil)

func (u *UnitCompetitorQuoteEstimateAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCompetitorQuoteEstimateAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCompetitorQuoteEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteEstimateModifier = (*FlaggedCompetitorQuoteEstimateAdjuster)(nil)

func (f *FlaggedCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteEstimateAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CompetitorQuoteEstimateSequenceOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteEstimateModifier = (*CompetitorQuoteEstimateSequenceOffsetAdjuster)(nil)

func (c *CompetitorQuoteEstimateSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", c.Weight)
}

func (c *CompetitorQuoteEstimateSequenceOffsetAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	return value + float64(item.Sequence)*c.Weight
}

type PercentCompetitorQuoteEstimateAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteEstimateModifier = (*PercentCompetitorQuoteEstimateAdjuster)(nil)

func (p *PercentCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteEstimateAdjuster) Adjust(item *CompetitorQuoteEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CompetitorQuoteEstimateEngine runs the competitor quote estimate steps in order and keeps a trace of each.
type CompetitorQuoteEstimateEngine struct {
	Steps   []CompetitorQuoteEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteEstimateEngine) Evaluate(item *CompetitorQuoteEstimate) float64 {
	current := item.NetLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteEstimateEngine) EvaluateAll(items []*CompetitorQuoteEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCompetitorQuoteEstimateEngine(flagsValue *flags.Registry) *CompetitorQuoteEstimateEngine {
	return &CompetitorQuoteEstimateEngine{
		Steps: []CompetitorQuoteEstimateModifier{
			&CapCompetitorQuoteEstimateAdjuster{Cap: 3858.0},
			&MinimumCompetitorQuoteEstimateAdjuster{Minimum: 9.4},
			&UnitCompetitorQuoteEstimateAdjuster{
				Factors: map[string]float64{"north": 1.29, "east": 1.12, "west": 0.84},
			},
			&FlaggedCompetitorQuoteEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-estimate-rolling",
				Percent: 9.2,
			},
			&CompetitorQuoteEstimateSequenceOffsetAdjuster{Weight: 1.27},
			&PercentCompetitorQuoteEstimateAdjuster{Percent: 11.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 5858.6,
	}
}

// CompetitorQuoteEstimateReport totals of competitor quote estimates by unit.
type CompetitorQuoteEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteEstimateReport) Render() string {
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

func BuildCompetitorQuoteEstimateReport(title string, items []*CompetitorQuoteEstimate, clockValue clock.Clock) *CompetitorQuoteEstimateReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteEstimate) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeCompetitorQuoteEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CompetitorQuoteEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
