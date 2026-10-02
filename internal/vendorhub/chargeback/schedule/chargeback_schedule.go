// Package schedule holds the chargeback schedule records of vendorhub's chargeback work, and the rules,
// stores, and calculations around them.
package schedule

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

// ChargebackScheduleStatus where a chargeback schedule is in its life cycle.
type ChargebackScheduleStatus string

const (
	ChargebackScheduleStatusNew     ChargebackScheduleStatus = "new"
	ChargebackScheduleStatusQueued  ChargebackScheduleStatus = "queued"
	ChargebackScheduleStatusRunning ChargebackScheduleStatus = "running"
	ChargebackScheduleStatusDone    ChargebackScheduleStatus = "done"
	ChargebackScheduleStatusFailed  ChargebackScheduleStatus = "failed"
)

// ChargebackSchedule is a chargeback schedule. Its code is unique within a tenant.
type ChargebackSchedule struct {
	Code     string
	Label    string
	EndsAt   int
	Capacity int
	Rate     float64
	StartsAt int
	Limit    int
	Pinned   bool
	Status   ChargebackScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackSchedule) IsTerminal() bool {
	switch c.Status {
	case ChargebackScheduleStatusFailed:
		return true
	}
	return false
}

func (c *ChargebackSchedule) CanMoveTo(next ChargebackScheduleStatus) bool {
	switch c.Status {
	case ChargebackScheduleStatusNew:
		return next == ChargebackScheduleStatusRunning || next == ChargebackScheduleStatusFailed
	case ChargebackScheduleStatusQueued:
		return next == ChargebackScheduleStatusRunning || next == ChargebackScheduleStatusFailed
	case ChargebackScheduleStatusRunning:
		switch next {
		case ChargebackScheduleStatusDone, ChargebackScheduleStatusFailed:
			return true
		}
		return false
	case ChargebackScheduleStatusDone:
		switch next {
		case ChargebackScheduleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackSchedule) MoveTo(next ChargebackScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *ChargebackSchedule) EffectiveVolume() float64 {
	return math.Round((c.Rate+float64(c.Capacity))*100) / 100
}

func (c *ChargebackSchedule) Copy() *ChargebackSchedule {
	return &ChargebackSchedule{
		Code:     c.Code,
		Label:    c.Label,
		EndsAt:   c.EndsAt,
		Capacity: c.Capacity,
		Rate:     c.Rate,
		StartsAt: c.StartsAt,
		Limit:    c.Limit,
		Pinned:   c.Pinned,
		Status:   c.Status,
	}
}

func (c *ChargebackSchedule) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackSchedule starts a chargeback schedule in status new.
func NewChargebackSchedule(code string, label string) *ChargebackSchedule {
	return &ChargebackSchedule{
		Code:     code,
		Label:    label,
		EndsAt:   0,
		Capacity: 0,
		Rate:     0.0,
		StartsAt: 0,
		Limit:    0,
		Pinned:   false,
		Status:   ChargebackScheduleStatusNew,
	}
}

// ChargebackScheduleRule is a rule a chargeback schedule must pass. Check returns its problems, or none.
type ChargebackScheduleRule interface {
	Check(item *ChargebackSchedule) []string
}

type ChargebackScheduleWindowRule struct {
	MaxSpan int
}

var _ ChargebackScheduleRule = (*ChargebackScheduleWindowRule)(nil)

func (c *ChargebackScheduleWindowRule) Check(item *ChargebackSchedule) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if c.MaxSpan > 0 && item.EndsAt-item.StartsAt > c.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", c.MaxSpan)}
	}
	return []string{}
}

type ChargebackScheduleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ChargebackScheduleRule = (*ChargebackScheduleEndsAtRangeRule)(nil)

func (c *ChargebackScheduleEndsAtRangeRule) Check(item *ChargebackSchedule) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackScheduleAllowedCodeRule struct {
	Allowed []string
}

var _ ChargebackScheduleRule = (*ChargebackScheduleAllowedCodeRule)(nil)

func (c *ChargebackScheduleAllowedCodeRule) Check(item *ChargebackSchedule) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

// ChargebackScheduleValidator runs every rule of a chargeback schedule.
type ChargebackScheduleValidator struct {
	Rules []ChargebackScheduleRule
}

func (c *ChargebackScheduleValidator) Validate(item *ChargebackSchedule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackScheduleValidator) RequireValid(item *ChargebackSchedule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackScheduleValidator) ValidateAll(items []*ChargebackSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackScheduleValidator() *ChargebackScheduleValidator {
	return &ChargebackScheduleValidator{
		Rules: []ChargebackScheduleRule{
			&ChargebackScheduleWindowRule{MaxSpan: 86400},
			&ChargebackScheduleEndsAtRangeRule{Min: 255, Max: 1000},
			&ChargebackScheduleAllowedCodeRule{Allowed: []string{"capped", "tiered"}},
		},
	}
}

// ChargebackScheduleStore keeps chargeback schedules by code.
type ChargebackScheduleStore interface {
	Find(code string) (*ChargebackSchedule, bool)
	Save(item *ChargebackSchedule)
	Remove(code string) bool
	List() []*ChargebackSchedule
}

// MemoryChargebackScheduleStore keeps records in memory, in the order they were first saved.
type MemoryChargebackScheduleStore struct {
	Items map[string]*ChargebackSchedule
	Order []string
}

var _ ChargebackScheduleStore = (*MemoryChargebackScheduleStore)(nil)

func (m *MemoryChargebackScheduleStore) Find(code string) (*ChargebackSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackScheduleStore) Save(item *ChargebackSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackScheduleStore) Remove(code string) bool {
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

func (m *MemoryChargebackScheduleStore) List() []*ChargebackSchedule {
	out := []*ChargebackSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackScheduleStore() ChargebackScheduleStore {
	return &MemoryChargebackScheduleStore{Items: map[string]*ChargebackSchedule{}, Order: []string{}}
}

// CachedChargebackScheduleStore serves reads from a short-lived cache in front of another store.
type CachedChargebackScheduleStore struct {
	Inner  ChargebackScheduleStore
	Cache  *cache.TTLCache[*ChargebackSchedule]
	Hits   int
	Misses int
}

var _ ChargebackScheduleStore = (*CachedChargebackScheduleStore)(nil)

func (c *CachedChargebackScheduleStore) Find(code string) (*ChargebackSchedule, bool) {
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

func (c *CachedChargebackScheduleStore) Save(item *ChargebackSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackScheduleStore) List() []*ChargebackSchedule {
	return c.Inner.List()
}

func NewCachedChargebackScheduleStore(inner ChargebackScheduleStore, ttl int, clockValue clock.Clock) ChargebackScheduleStore {
	return &CachedChargebackScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackScheduleQuery selects chargeback schedules. Empty fields match all.
type ChargebackScheduleQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (c *ChargebackScheduleQuery) Matches(item *ChargebackSchedule) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.StartsAt < c.MinStartsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackScheduleQuery) Apply(items []*ChargebackSchedule) []*ChargebackSchedule {
	matched := collections.Filter(items, func(candidate *ChargebackSchedule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackSchedules(store ChargebackScheduleStore, query *ChargebackScheduleQuery) []*ChargebackSchedule {
	return query.Apply(store.List())
}

// ChargebackScheduleAdjuster is one step of the chargeback schedule calculation.
type ChargebackScheduleAdjuster interface {
	Describe() string
	Adjust(item *ChargebackSchedule, value float64) float64
}

type PercentChargebackScheduleAdjuster struct {
	Percent float64
}

var _ ChargebackScheduleAdjuster = (*PercentChargebackScheduleAdjuster)(nil)

func (p *PercentChargebackScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapChargebackScheduleAdjuster struct {
	Cap float64
}

var _ ChargebackScheduleAdjuster = (*CapChargebackScheduleAdjuster)(nil)

func (c *CapChargebackScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type LabelChargebackScheduleAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackScheduleAdjuster = (*LabelChargebackScheduleAdjuster)(nil)

func (l *LabelChargebackScheduleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredChargebackScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackScheduleAdjuster = (*TieredChargebackScheduleAdjuster)(nil)

func (tcsa *TieredChargebackScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type FlaggedChargebackScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackScheduleAdjuster = (*FlaggedChargebackScheduleAdjuster)(nil)

func (f *FlaggedChargebackScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChargebackScheduleAdjuster struct {
	Step float64
}

var _ ChargebackScheduleAdjuster = (*RoundingChargebackScheduleAdjuster)(nil)

func (r *RoundingChargebackScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackScheduleAdjuster) Adjust(item *ChargebackSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ChargebackScheduleEngine runs the chargeback schedule steps in order and keeps a trace of each.
type ChargebackScheduleEngine struct {
	Steps   []ChargebackScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackScheduleEngine) Compute(item *ChargebackSchedule) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackScheduleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackScheduleEngine) EvaluateAll(items []*ChargebackSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackScheduleEngine(flagsValue *flags.Registry) *ChargebackScheduleEngine {
	return &ChargebackScheduleEngine{
		Steps: []ChargebackScheduleAdjuster{
			&PercentChargebackScheduleAdjuster{Percent: 22.6},
			&CapChargebackScheduleAdjuster{Cap: 4358.0},
			&LabelChargebackScheduleAdjuster{
				Factors: map[string]float64{"central": 1.23, "east": 1.3, "west": 0.86},
			},
			&TieredChargebackScheduleAdjuster{Bounds: []float64{37.0, 1580.0}, Rates: []float64{0.92, 0.98}},
			&FlaggedChargebackScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-schedule-global",
				Percent: -5.0,
			},
			&RoundingChargebackScheduleAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 59498.2,
	}
}

// ChargebackScheduleView how screens and exports show a chargeback schedule.
type ChargebackScheduleView struct {
	Code        string
	Label       string
	EndsAt      string
	Capacity    string
	RateText    string
	StartsAt    string
	Limit       string
	Pinned      string
	StatusLabel string
}

func ToChargebackScheduleView(item *ChargebackSchedule) *ChargebackScheduleView {
	return &ChargebackScheduleView{
		Code:        item.Code,
		Label:       item.Label,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Capacity:    strconv.Itoa(item.Capacity),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Limit:       strconv.Itoa(item.Limit),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackScheduleViews(items []*ChargebackSchedule) []*ChargebackScheduleView {
	views := []*ChargebackScheduleView{}
	for _, item := range items {
		views = append(views, ToChargebackScheduleView(item))
	}
	return views
}

func SumChargebackScheduleView(view *ChargebackScheduleView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedCapacity) + parsedRate, nil
}

// ChargebackScheduleReport totals of chargeback schedules by label.
type ChargebackScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackScheduleReport) Render() string {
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

func BuildChargebackScheduleReport(title string, items []*ChargebackSchedule, clockValue clock.Clock) *ChargebackScheduleReport {
	groups := collections.GroupBy(items, func(entry *ChargebackSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackSchedule) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackScheduleManager moves chargeback schedules through their life cycle and keeps a journal of what
// it did.
type ChargebackScheduleManager struct {
	Store     ChargebackScheduleStore
	Validator *ChargebackScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackScheduleEngine
}

func (c *ChargebackScheduleManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackScheduleManager) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback schedule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackScheduleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChargebackScheduleManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback schedule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackScheduleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChargebackScheduleManager) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback schedule %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackScheduleManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewChargebackScheduleManager(store ChargebackScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackScheduleManager {
	return &ChargebackScheduleManager{
		Store:     store,
		Validator: DefaultChargebackScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackScheduleEngine(flagsValue),
	}
}

// NormalizeChargebackScheduleCode puts a chargeback schedule code in its canonical CS- form.
func NormalizeChargebackScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ChargebackScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeChargebackScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChargebackScheduleBudgetFit counts how many amounts fit in a budget of 61102.0, in order.
func ChargebackScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61102.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
