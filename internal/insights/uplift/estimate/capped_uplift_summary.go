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

// CappedUpliftSummaryStatus where a capped uplift summary is in its life cycle.
type CappedUpliftSummaryStatus string

const (
	CappedUpliftSummaryStatusIdle     CappedUpliftSummaryStatus = "idle"
	CappedUpliftSummaryStatusWarming  CappedUpliftSummaryStatus = "warming"
	CappedUpliftSummaryStatusReady    CappedUpliftSummaryStatus = "ready"
	CappedUpliftSummaryStatusDraining CappedUpliftSummaryStatus = "draining"
	CappedUpliftSummaryStatusStopped  CappedUpliftSummaryStatus = "stopped"
)

// CappedUpliftSummary is a capped uplift summary as the uplift team keeps it.
type CappedUpliftSummary struct {
	Code         string
	Title        string
	Maximum      float64
	ExpiresAt    int
	WindowDays   int
	Notes        string
	ReorderPoint int
	LeadTimeDays int
	ShelfCode    string
	Minimum      float64
	Status       CappedUpliftSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedUpliftSummary) IsTerminal() bool {
	switch c.Status {
	case CappedUpliftSummaryStatusStopped:
		return true
	}
	return false
}

func (c *CappedUpliftSummary) CanMoveTo(next CappedUpliftSummaryStatus) bool {
	switch c.Status {
	case CappedUpliftSummaryStatusIdle:
		return next == CappedUpliftSummaryStatusWarming || next == CappedUpliftSummaryStatusStopped
	case CappedUpliftSummaryStatusWarming:
		return next == CappedUpliftSummaryStatusReady || next == CappedUpliftSummaryStatusDraining
	case CappedUpliftSummaryStatusReady:
		return next == CappedUpliftSummaryStatusDraining || next == CappedUpliftSummaryStatusStopped
	case CappedUpliftSummaryStatusDraining:
		return next == CappedUpliftSummaryStatusStopped
	}
	return false
}

func (c *CappedUpliftSummary) MoveTo(next CappedUpliftSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped uplift summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CappedUpliftSummary) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CappedUpliftSummary) EffectiveExposure() float64 {
	return math.Round(float64(c.ExpiresAt)*float64(c.WindowDays)*100) / 100
}

func (c *CappedUpliftSummary) Copy() *CappedUpliftSummary {
	return &CappedUpliftSummary{
		Code:         c.Code,
		Title:        c.Title,
		Maximum:      c.Maximum,
		ExpiresAt:    c.ExpiresAt,
		WindowDays:   c.WindowDays,
		Notes:        c.Notes,
		ReorderPoint: c.ReorderPoint,
		LeadTimeDays: c.LeadTimeDays,
		ShelfCode:    c.ShelfCode,
		Minimum:      c.Minimum,
		Status:       c.Status,
	}
}

func (c *CappedUpliftSummary) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedUpliftSummary starts a capped uplift summary in status idle.
func NewCappedUpliftSummary(code string, title string) *CappedUpliftSummary {
	return &CappedUpliftSummary{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		ExpiresAt:    0,
		WindowDays:   0,
		Notes:        "",
		ReorderPoint: 0,
		LeadTimeDays: 0,
		ShelfCode:    "",
		Minimum:      0.0,
		Status:       CappedUpliftSummaryStatusIdle,
	}
}

// CappedUpliftSummaryRule is a rule a capped uplift summary must pass. Check returns its problems, or none.
type CappedUpliftSummaryRule interface {
	Check(item *CappedUpliftSummary) []string
}

type CappedUpliftSummaryTitleLengthRule struct {
	MaxLength int
}

var _ CappedUpliftSummaryRule = (*CappedUpliftSummaryTitleLengthRule)(nil)

func (c *CappedUpliftSummaryTitleLengthRule) Check(item *CappedUpliftSummary) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedUpliftSummaryExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ CappedUpliftSummaryRule = (*CappedUpliftSummaryExpiresAtRangeRule)(nil)

func (c *CappedUpliftSummaryExpiresAtRangeRule) Check(item *CappedUpliftSummary) []string {
	value := item.ExpiresAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedUpliftSummaryCodePrefixRule struct {
	Prefix string
}

var _ CappedUpliftSummaryRule = (*CappedUpliftSummaryCodePrefixRule)(nil)

func (c *CappedUpliftSummaryCodePrefixRule) Check(item *CappedUpliftSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedUpliftSummaryRequiredTitleRule struct {
	Message string
}

var _ CappedUpliftSummaryRule = (*CappedUpliftSummaryRequiredTitleRule)(nil)

func (c *CappedUpliftSummaryRequiredTitleRule) Check(item *CappedUpliftSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedUpliftSummaryValidator runs every rule of a capped uplift summary.
type CappedUpliftSummaryValidator struct {
	Rules []CappedUpliftSummaryRule
}

func (c *CappedUpliftSummaryValidator) Validate(item *CappedUpliftSummary) []string {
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

func (c *CappedUpliftSummaryValidator) RequireValid(item *CappedUpliftSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedUpliftSummaryValidator) ValidateAll(items []*CappedUpliftSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedUpliftSummaryValidator() *CappedUpliftSummaryValidator {
	return &CappedUpliftSummaryValidator{
		Rules: []CappedUpliftSummaryRule{
			&CappedUpliftSummaryTitleLengthRule{MaxLength: 86400},
			&CappedUpliftSummaryExpiresAtRangeRule{Min: 64, Max: 1000},
			&CappedUpliftSummaryCodePrefixRule{Prefix: "REF"},
			&CappedUpliftSummaryRequiredTitleRule{Message: "capped uplift summary needs this field"},
		},
	}
}

// CappedUpliftSummaryStore keeps capped uplift summaries by code.
type CappedUpliftSummaryStore interface {
	Find(code string) (*CappedUpliftSummary, bool)
	Save(item *CappedUpliftSummary)
	Remove(code string) bool
	List() []*CappedUpliftSummary
}

// MemoryCappedUpliftSummaryStore keeps records in memory, in the order they were first saved.
type MemoryCappedUpliftSummaryStore struct {
	Items map[string]*CappedUpliftSummary
	Order []string
}

var _ CappedUpliftSummaryStore = (*MemoryCappedUpliftSummaryStore)(nil)

func (m *MemoryCappedUpliftSummaryStore) Find(code string) (*CappedUpliftSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedUpliftSummaryStore) Save(item *CappedUpliftSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedUpliftSummaryStore) Remove(code string) bool {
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

func (m *MemoryCappedUpliftSummaryStore) List() []*CappedUpliftSummary {
	out := []*CappedUpliftSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedUpliftSummaryStore() CappedUpliftSummaryStore {
	return &MemoryCappedUpliftSummaryStore{Items: map[string]*CappedUpliftSummary{}, Order: []string{}}
}

// CachedCappedUpliftSummaryStore serves reads from a short-lived cache in front of another store.
type CachedCappedUpliftSummaryStore struct {
	Inner  CappedUpliftSummaryStore
	Cache  *cache.TTLCache[*CappedUpliftSummary]
	Hits   int
	Misses int
}

var _ CappedUpliftSummaryStore = (*CachedCappedUpliftSummaryStore)(nil)

func (c *CachedCappedUpliftSummaryStore) Find(code string) (*CappedUpliftSummary, bool) {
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

func (c *CachedCappedUpliftSummaryStore) Save(item *CappedUpliftSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedUpliftSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedUpliftSummaryStore) List() []*CappedUpliftSummary {
	return c.Inner.List()
}

func NewCachedCappedUpliftSummaryStore(inner CappedUpliftSummaryStore, ttl int, clockValue clock.Clock) CappedUpliftSummaryStore {
	return &CachedCappedUpliftSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedUpliftSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedUpliftSummaryQuery selects capped uplift summaries. Empty fields match all.
type CappedUpliftSummaryQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CappedUpliftSummaryQuery) Matches(item *CappedUpliftSummary) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedUpliftSummaryQuery) Apply(items []*CappedUpliftSummary) []*CappedUpliftSummary {
	matched := collections.Filter(items, func(candidate *CappedUpliftSummary) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedUpliftSummaries(store CappedUpliftSummaryStore, query *CappedUpliftSummaryQuery) []*CappedUpliftSummary {
	return query.Apply(store.List())
}

// CappedUpliftSummaryStep is one step of the capped uplift summary calculation.
type CappedUpliftSummaryStep interface {
	Describe() string
	Adjust(item *CappedUpliftSummary, value float64) float64
}

type TitleCappedUpliftSummaryAdjuster struct {
	Factors map[string]float64
}

var _ CappedUpliftSummaryStep = (*TitleCappedUpliftSummaryAdjuster)(nil)

func (tcusa *TitleCappedUpliftSummaryAdjuster) Describe() string {
	return "by title"
}

func (tcusa *TitleCappedUpliftSummaryAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	factor, ok := tcusa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedUpliftSummaryWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ CappedUpliftSummaryStep = (*CappedUpliftSummaryWindowDaysOffsetAdjuster)(nil)

func (c *CappedUpliftSummaryWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", c.Weight)
}

func (c *CappedUpliftSummaryWindowDaysOffsetAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	return value + float64(item.WindowDays)*c.Weight
}

type FlaggedCappedUpliftSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedUpliftSummaryStep = (*FlaggedCappedUpliftSummaryAdjuster)(nil)

func (f *FlaggedCappedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedUpliftSummaryAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedUpliftSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedUpliftSummaryStep = (*TieredCappedUpliftSummaryAdjuster)(nil)

func (tcusa *TieredCappedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcusa.Bounds))
}

func (tcusa *TieredCappedUpliftSummaryAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	for index := range len(tcusa.Bounds) {
		if value <= tcusa.Bounds[index] && index < len(tcusa.Rates) {
			return value * tcusa.Rates[index]
		}
	}
	return value
}

type CapCappedUpliftSummaryAdjuster struct {
	Cap float64
}

var _ CappedUpliftSummaryStep = (*CapCappedUpliftSummaryAdjuster)(nil)

func (c *CapCappedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedUpliftSummaryAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCappedUpliftSummaryAdjuster struct {
	Minimum float64
}

var _ CappedUpliftSummaryStep = (*MinimumCappedUpliftSummaryAdjuster)(nil)

func (m *MinimumCappedUpliftSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedUpliftSummaryAdjuster) Adjust(item *CappedUpliftSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedUpliftSummaryEngine runs the capped uplift summary steps in order and keeps a trace of each.
type CappedUpliftSummaryEngine struct {
	Steps   []CappedUpliftSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedUpliftSummaryEngine) Run(item *CappedUpliftSummary) float64 {
	current := item.EffectiveExposure()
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

func (c *CappedUpliftSummaryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedUpliftSummaryEngine) EvaluateAll(items []*CappedUpliftSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedUpliftSummaryEngine(flagsValue *flags.Registry) *CappedUpliftSummaryEngine {
	return &CappedUpliftSummaryEngine{
		Steps: []CappedUpliftSummaryStep{
			&TitleCappedUpliftSummaryAdjuster{Factors: map[string]float64{"south": 1.02, "east": 0.94}},
			&CappedUpliftSummaryWindowDaysOffsetAdjuster{Weight: 0.47},
			&FlaggedCappedUpliftSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-uplift-summary-primary",
				Percent: 6.1,
			},
			&TieredCappedUpliftSummaryAdjuster{
				Bounds: []float64{606.0, 2129.0, 4089.0, 7068.0},
				Rates:  []float64{0.98, 0.92, 0.81, 0.85},
			},
			&CapCappedUpliftSummaryAdjuster{Cap: 47873.0},
			&MinimumCappedUpliftSummaryAdjuster{Minimum: 39.8},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 75520.3,
	}
}

// CappedUpliftSummaryReport totals of capped uplift summaries by title.
type CappedUpliftSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedUpliftSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedUpliftSummaryReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCappedUpliftSummaryReport(title string, items []*CappedUpliftSummary, clockValue clock.Clock) *CappedUpliftSummaryReport {
	groups := collections.GroupBy(items, func(entry *CappedUpliftSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedUpliftSummary) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedUpliftSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedUpliftSummaryDesk moves capped uplift summaries through their life cycle and keeps a journal of what
// it did.
type CappedUpliftSummaryDesk struct {
	Store     CappedUpliftSummaryStore
	Validator *CappedUpliftSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedUpliftSummaryEngine
}

func (c *CappedUpliftSummaryDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedUpliftSummaryDesk) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped uplift summary %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedUpliftSummaryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CappedUpliftSummaryDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped uplift summary %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedUpliftSummaryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CappedUpliftSummaryDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped uplift summary %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedUpliftSummaryDesk) ReviewStale(cutoff int) int {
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

func NewCappedUpliftSummaryDesk(store CappedUpliftSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedUpliftSummaryDesk {
	return &CappedUpliftSummaryDesk{
		Store:     store,
		Validator: DefaultCappedUpliftSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedUpliftSummaryEngine(flagsValue),
	}
}

func MergeCappedUpliftSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeCappedUpliftSummaryCode puts a capped uplift summary code in its canonical CUS- form.
func NormalizeCappedUpliftSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CUS-") {
		return clean
	}
	return fmt.Sprintf("CUS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CappedUpliftSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedUpliftSummary names the band a capped uplift summary score falls in.
func ClassifyCappedUpliftSummary(score float64) string {
	if score < 24.9 {
		return "low"
	}
	if score < 63.3 {
		return "watch"
	}
	return "minimal"
}
