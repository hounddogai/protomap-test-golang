// Package estimate holds the click reserve estimate records of omnichannel's click reserve work, and the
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

// ClickReserveEstimateStatus where a click reserve estimate is in its life cycle.
type ClickReserveEstimateStatus string

const (
	ClickReserveEstimateStatusProposed  ClickReserveEstimateStatus = "proposed"
	ClickReserveEstimateStatusApproved  ClickReserveEstimateStatus = "approved"
	ClickReserveEstimateStatusRejected  ClickReserveEstimateStatus = "rejected"
	ClickReserveEstimateStatusWithdrawn ClickReserveEstimateStatus = "withdrawn"
)

// ClickReserveEstimate is a click reserve estimate. Its code is unique within a tenant.
type ClickReserveEstimate struct {
	Code         string
	Label        string
	Pinned       bool
	UnitPrice    float64
	ReorderPoint int
	Phone        string
	Threshold    float64
	Limit        int
	StartsAt     int
	Status       ClickReserveEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveEstimate) IsTerminal() bool {
	switch c.Status {
	case ClickReserveEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClickReserveEstimate) CanMoveTo(next ClickReserveEstimateStatus) bool {
	switch c.Status {
	case ClickReserveEstimateStatusProposed:
		switch next {
		case ClickReserveEstimateStatusApproved, ClickReserveEstimateStatusRejected:
			return true
		}
		return false
	case ClickReserveEstimateStatusApproved:
		switch next {
		case ClickReserveEstimateStatusWithdrawn:
			return true
		}
		return false
	case ClickReserveEstimateStatusRejected:
		switch next {
		case ClickReserveEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveEstimate) MoveTo(next ClickReserveEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "click reserve estimate", c.Code)
}

func (c *ClickReserveEstimate) EffectiveExposure() float64 {
	return math.Round((float64(c.ReorderPoint)-float64(c.StartsAt))*100) / 100
}

func (c *ClickReserveEstimate) Copy() *ClickReserveEstimate {
	return &ClickReserveEstimate{
		Code:         c.Code,
		Label:        c.Label,
		Pinned:       c.Pinned,
		UnitPrice:    c.UnitPrice,
		ReorderPoint: c.ReorderPoint,
		Phone:        c.Phone,
		Threshold:    c.Threshold,
		Limit:        c.Limit,
		StartsAt:     c.StartsAt,
		Status:       c.Status,
	}
}

func (c *ClickReserveEstimate) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveEstimate starts a click reserve estimate in status proposed.
func NewClickReserveEstimate(code string, label string) *ClickReserveEstimate {
	return &ClickReserveEstimate{
		Code:         code,
		Label:        label,
		Pinned:       false,
		UnitPrice:    0.0,
		ReorderPoint: 0,
		Phone:        "",
		Threshold:    0.0,
		Limit:        0,
		StartsAt:     0,
		Status:       ClickReserveEstimateStatusProposed,
	}
}

// ClickReserveEstimateRule is a rule a click reserve estimate must pass. Check returns its problems, or none.
type ClickReserveEstimateRule interface {
	Check(item *ClickReserveEstimate) []string
}

type ClickReserveEstimateReorderPointRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimateReorderPointRangeRule)(nil)

func (c *ClickReserveEstimateReorderPointRangeRule) Check(item *ClickReserveEstimate) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveEstimateLabelLengthRule struct {
	MaxLength int
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimateLabelLengthRule)(nil)

func (c *ClickReserveEstimateLabelLengthRule) Check(item *ClickReserveEstimate) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveEstimateThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimateThresholdRangeRule)(nil)

func (c *ClickReserveEstimateThresholdRangeRule) Check(item *ClickReserveEstimate) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveEstimateRequiredCodeRule struct {
	Message string
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimateRequiredCodeRule)(nil)

func (c *ClickReserveEstimateRequiredCodeRule) Check(item *ClickReserveEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveEstimateLimitRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimateLimitRangeRule)(nil)

func (c *ClickReserveEstimateLimitRangeRule) Check(item *ClickReserveEstimate) []string {
	value := item.Limit
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveEstimatePhoneLengthRule struct {
	MaxLength int
}

var _ ClickReserveEstimateRule = (*ClickReserveEstimatePhoneLengthRule)(nil)

func (c *ClickReserveEstimatePhoneLengthRule) Check(item *ClickReserveEstimate) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveEstimateValidator runs every rule of a click reserve estimate.
type ClickReserveEstimateValidator struct {
	Rules []ClickReserveEstimateRule
}

func (c *ClickReserveEstimateValidator) Validate(item *ClickReserveEstimate) []string {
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

func (c *ClickReserveEstimateValidator) RequireValid(item *ClickReserveEstimate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveEstimateValidator) ValidateAll(items []*ClickReserveEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveEstimateValidator() *ClickReserveEstimateValidator {
	return &ClickReserveEstimateValidator{
		Rules: []ClickReserveEstimateRule{
			&ClickReserveEstimateReorderPointRangeRule{Min: 16, Max: 255},
			&ClickReserveEstimateLabelLengthRule{MaxLength: 64},
			&ClickReserveEstimateThresholdRangeRule{Min: 1.7, Max: 1620.4},
			&ClickReserveEstimateRequiredCodeRule{Message: "click reserve estimate needs an entry"},
			&ClickReserveEstimateLimitRangeRule{Min: 120, Max: 255},
			&ClickReserveEstimatePhoneLengthRule{MaxLength: 255},
		},
	}
}

// ClickReserveEstimateStore keeps click reserve estimates by code.
type ClickReserveEstimateStore interface {
	Find(code string) (*ClickReserveEstimate, bool)
	Save(item *ClickReserveEstimate)
	Remove(code string) bool
	List() []*ClickReserveEstimate
}

// MemoryClickReserveEstimateStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveEstimateStore struct {
	Items map[string]*ClickReserveEstimate
	Order []string
}

var _ ClickReserveEstimateStore = (*MemoryClickReserveEstimateStore)(nil)

func (m *MemoryClickReserveEstimateStore) Find(code string) (*ClickReserveEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveEstimateStore) Save(item *ClickReserveEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveEstimateStore) Remove(code string) bool {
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

func (m *MemoryClickReserveEstimateStore) List() []*ClickReserveEstimate {
	out := []*ClickReserveEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveEstimateStore() ClickReserveEstimateStore {
	return &MemoryClickReserveEstimateStore{Items: map[string]*ClickReserveEstimate{}, Order: []string{}}
}

// CachedClickReserveEstimateStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveEstimateStore struct {
	Inner  ClickReserveEstimateStore
	Cache  *cache.TTLCache[*ClickReserveEstimate]
	Hits   int
	Misses int
}

var _ ClickReserveEstimateStore = (*CachedClickReserveEstimateStore)(nil)

func (c *CachedClickReserveEstimateStore) Find(code string) (*ClickReserveEstimate, bool) {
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

func (c *CachedClickReserveEstimateStore) Save(item *ClickReserveEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveEstimateStore) List() []*ClickReserveEstimate {
	return c.Inner.List()
}

func NewCachedClickReserveEstimateStore(inner ClickReserveEstimateStore, ttl int, clockValue clock.Clock) ClickReserveEstimateStore {
	return &CachedClickReserveEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveEstimateQuery selects click reserve estimates. Empty fields match all.
type ClickReserveEstimateQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (c *ClickReserveEstimateQuery) Matches(item *ClickReserveEstimate) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Limit < c.MinLimit {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveEstimateQuery) Apply(items []*ClickReserveEstimate) []*ClickReserveEstimate {
	matched := collections.Filter(items, func(candidate *ClickReserveEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveEstimates(store ClickReserveEstimateStore, query *ClickReserveEstimateQuery) []*ClickReserveEstimate {
	return query.Apply(store.List())
}

// ClickReserveEstimateFactor is one step of the click reserve estimate calculation.
type ClickReserveEstimateFactor interface {
	Describe() string
	Adjust(item *ClickReserveEstimate, value float64) float64
}

type CapClickReserveEstimateAdjuster struct {
	Cap float64
}

var _ ClickReserveEstimateFactor = (*CapClickReserveEstimateAdjuster)(nil)

func (c *CapClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveEstimateAdjuster) Adjust(item *ClickReserveEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClickReserveEstimateAdjuster struct {
	Step float64
}

var _ ClickReserveEstimateFactor = (*RoundingClickReserveEstimateAdjuster)(nil)

func (r *RoundingClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveEstimateAdjuster) Adjust(item *ClickReserveEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClickReserveEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveEstimateFactor = (*FlaggedClickReserveEstimateAdjuster)(nil)

func (f *FlaggedClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveEstimateAdjuster) Adjust(item *ClickReserveEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentClickReserveEstimateAdjuster struct {
	Percent float64
}

var _ ClickReserveEstimateFactor = (*PercentClickReserveEstimateAdjuster)(nil)

func (p *PercentClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveEstimateAdjuster) Adjust(item *ClickReserveEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClickReserveEstimateAdjuster struct {
	Minimum float64
}

var _ ClickReserveEstimateFactor = (*MinimumClickReserveEstimateAdjuster)(nil)

func (m *MinimumClickReserveEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveEstimateAdjuster) Adjust(item *ClickReserveEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ClickReserveEstimateEngine runs the click reserve estimate steps in order and keeps a trace of each.
type ClickReserveEstimateEngine struct {
	Steps   []ClickReserveEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveEstimateEngine) Evaluate(item *ClickReserveEstimate) float64 {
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

func (c *ClickReserveEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveEstimateEngine) EvaluateAll(items []*ClickReserveEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClickReserveEstimateEngine(flagsValue *flags.Registry) *ClickReserveEstimateEngine {
	return &ClickReserveEstimateEngine{
		Steps: []ClickReserveEstimateFactor{
			&CapClickReserveEstimateAdjuster{Cap: 43051.0},
			&RoundingClickReserveEstimateAdjuster{Step: 0.25},
			&FlaggedClickReserveEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-estimate-lenient",
				Percent: 2.4,
			},
			&PercentClickReserveEstimateAdjuster{Percent: 8.3},
			&MinimumClickReserveEstimateAdjuster{Minimum: 12.8},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 9556.9,
	}
}

// ClickReserveEstimateReport totals of click reserve estimates by label.
type ClickReserveEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveEstimateReport) Render() string {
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

func BuildClickReserveEstimateReport(title string, items []*ClickReserveEstimate, clockValue clock.Clock) *ClickReserveEstimateReport {
	groups := collections.GroupBy(items, func(entry *ClickReserveEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClickReserveEstimate) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ClickReserveEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveEstimateWorkflow moves click reserve estimates through their life cycle and keeps a journal of
// what it did.
type ClickReserveEstimateWorkflow struct {
	Store     ClickReserveEstimateStore
	Validator *ClickReserveEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveEstimateEngine
}

func (c *ClickReserveEstimateWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveEstimateWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve estimate %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *ClickReserveEstimateWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve estimate %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *ClickReserveEstimateWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve estimate %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveEstimateWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewClickReserveEstimateWorkflow(store ClickReserveEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClickReserveEstimateWorkflow {
	return &ClickReserveEstimateWorkflow{
		Store:     store,
		Validator: DefaultClickReserveEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveEstimateEngine(flagsValue),
	}
}

// ClassifyClickReserveEstimate names the band a click reserve estimate score falls in.
func ClassifyClickReserveEstimate(score float64) string {
	if score < 62.8 {
		return "watch"
	}
	if score < 72.1 {
		return "low"
	}
	return "medium"
}

// ClickReserveEstimateBudgetFit counts how many amounts fit in a budget of 93177.0, in order.
func ClickReserveEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93177.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
