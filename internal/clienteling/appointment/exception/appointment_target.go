package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentTargetStatus where a appointment target is in its life cycle.
type AppointmentTargetStatus string

const (
	AppointmentTargetStatusProposed  AppointmentTargetStatus = "proposed"
	AppointmentTargetStatusApproved  AppointmentTargetStatus = "approved"
	AppointmentTargetStatusRejected  AppointmentTargetStatus = "rejected"
	AppointmentTargetStatusWithdrawn AppointmentTargetStatus = "withdrawn"
)

// AppointmentTarget is one appointment target, with what the planners need to act on it.
type AppointmentTarget struct {
	Code      string
	Title     string
	Priority  int
	Segment   string
	ExpiresAt int
	Retries   int
	Status    AppointmentTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentTarget) IsTerminal() bool {
	switch a.Status {
	case AppointmentTargetStatusWithdrawn:
		return true
	}
	return false
}

func (a *AppointmentTarget) CanMoveTo(next AppointmentTargetStatus) bool {
	switch a.Status {
	case AppointmentTargetStatusProposed:
		return next == AppointmentTargetStatusRejected
	case AppointmentTargetStatusApproved:
		return next == AppointmentTargetStatusRejected
	case AppointmentTargetStatusRejected:
		return next == AppointmentTargetStatusWithdrawn
	}
	return false
}

func (a *AppointmentTarget) MoveTo(next AppointmentTargetStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment target %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentTarget) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AppointmentTarget) EffectiveExposure() float64 {
	return math.Round((float64(a.ExpiresAt)-float64(a.Retries))*100) / 100
}

func (a *AppointmentTarget) Copy() *AppointmentTarget {
	return &AppointmentTarget{
		Code:      a.Code,
		Title:     a.Title,
		Priority:  a.Priority,
		Segment:   a.Segment,
		ExpiresAt: a.ExpiresAt,
		Retries:   a.Retries,
		Status:    a.Status,
	}
}

func (a *AppointmentTarget) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAppointmentTarget starts a appointment target in status proposed.
func NewAppointmentTarget(code string, title string) *AppointmentTarget {
	return &AppointmentTarget{
		Code:      code,
		Title:     title,
		Priority:  0,
		Segment:   "",
		ExpiresAt: 0,
		Retries:   0,
		Status:    AppointmentTargetStatusProposed,
	}
}

// AppointmentTargetRule is a rule a appointment target must pass. Check returns its problems, or none.
type AppointmentTargetRule interface {
	Check(item *AppointmentTarget) []string
}

type AppointmentTargetTitleLengthRule struct {
	MaxLength int
}

var _ AppointmentTargetRule = (*AppointmentTargetTitleLengthRule)(nil)

func (a *AppointmentTargetTitleLengthRule) Check(item *AppointmentTarget) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentTargetSegmentLengthRule struct {
	MaxLength int
}

var _ AppointmentTargetRule = (*AppointmentTargetSegmentLengthRule)(nil)

func (a *AppointmentTargetSegmentLengthRule) Check(item *AppointmentTarget) []string {
	size := len(item.Segment)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentTargetPriorityRangeRule struct {
	Min int
	Max int
}

var _ AppointmentTargetRule = (*AppointmentTargetPriorityRangeRule)(nil)

func (a *AppointmentTargetPriorityRangeRule) Check(item *AppointmentTarget) []string {
	value := item.Priority
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AppointmentTargetValidator runs every rule of a appointment target.
type AppointmentTargetValidator struct {
	Rules []AppointmentTargetRule
}

func (a *AppointmentTargetValidator) Validate(item *AppointmentTarget) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentTargetValidator) RequireValid(item *AppointmentTarget) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentTargetValidator) ValidateAll(items []*AppointmentTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentTargetValidator() *AppointmentTargetValidator {
	return &AppointmentTargetValidator{
		Rules: []AppointmentTargetRule{
			&AppointmentTargetTitleLengthRule{MaxLength: 120},
			&AppointmentTargetSegmentLengthRule{MaxLength: 255},
			&AppointmentTargetPriorityRangeRule{Min: 16, Max: 3600},
		},
	}
}

// AppointmentTargetStore keeps appointment targets by code.
type AppointmentTargetStore interface {
	Find(code string) (*AppointmentTarget, bool)
	Save(item *AppointmentTarget)
	Remove(code string) bool
	List() []*AppointmentTarget
}

// MemoryAppointmentTargetStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentTargetStore struct {
	Items map[string]*AppointmentTarget
	Order []string
}

var _ AppointmentTargetStore = (*MemoryAppointmentTargetStore)(nil)

func (m *MemoryAppointmentTargetStore) Find(code string) (*AppointmentTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentTargetStore) Save(item *AppointmentTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentTargetStore) Remove(code string) bool {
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

func (m *MemoryAppointmentTargetStore) List() []*AppointmentTarget {
	out := []*AppointmentTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentTargetStore() AppointmentTargetStore {
	return &MemoryAppointmentTargetStore{Items: map[string]*AppointmentTarget{}, Order: []string{}}
}

// CachedAppointmentTargetStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentTargetStore struct {
	Inner  AppointmentTargetStore
	Cache  *cache.TTLCache[*AppointmentTarget]
	Hits   int
	Misses int
}

var _ AppointmentTargetStore = (*CachedAppointmentTargetStore)(nil)

func (c *CachedAppointmentTargetStore) Find(code string) (*AppointmentTarget, bool) {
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

func (c *CachedAppointmentTargetStore) Save(item *AppointmentTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentTargetStore) List() []*AppointmentTarget {
	return c.Inner.List()
}

func NewCachedAppointmentTargetStore(inner AppointmentTargetStore, ttl int, clockValue clock.Clock) AppointmentTargetStore {
	return &CachedAppointmentTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentTargetQuery selects appointment targets. Empty fields match all.
type AppointmentTargetQuery struct {
	Segment     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (a *AppointmentTargetQuery) Matches(item *AppointmentTarget) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.Priority < a.MinPriority {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentTargetQuery) Apply(items []*AppointmentTarget) []*AppointmentTarget {
	matched := collections.Filter(items, func(candidate *AppointmentTarget) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentTargets(store AppointmentTargetStore, query *AppointmentTargetQuery) []*AppointmentTarget {
	return query.Apply(store.List())
}

// AppointmentTargetAdjuster is one step of the appointment target calculation.
type AppointmentTargetAdjuster interface {
	Describe() string
	Adjust(item *AppointmentTarget, value float64) float64
}

type CapAppointmentTargetAdjuster struct {
	Cap float64
}

var _ AppointmentTargetAdjuster = (*CapAppointmentTargetAdjuster)(nil)

func (c *CapAppointmentTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentTargetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAppointmentTargetAdjuster struct {
	Percent float64
}

var _ AppointmentTargetAdjuster = (*PercentAppointmentTargetAdjuster)(nil)

func (p *PercentAppointmentTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentTargetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumAppointmentTargetAdjuster struct {
	Minimum float64
}

var _ AppointmentTargetAdjuster = (*MinimumAppointmentTargetAdjuster)(nil)

func (m *MinimumAppointmentTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentTargetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAppointmentTargetAdjuster struct {
	Step float64
}

var _ AppointmentTargetAdjuster = (*RoundingAppointmentTargetAdjuster)(nil)

func (r *RoundingAppointmentTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentTargetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type AppointmentTargetExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentTargetAdjuster = (*AppointmentTargetExpiresAtOffsetAdjuster)(nil)

func (a *AppointmentTargetExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", a.Weight)
}

func (a *AppointmentTargetExpiresAtOffsetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	return value + float64(item.ExpiresAt)*a.Weight
}

type TieredAppointmentTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentTargetAdjuster = (*TieredAppointmentTargetAdjuster)(nil)

func (tata *TieredAppointmentTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tata.Bounds))
}

func (tata *TieredAppointmentTargetAdjuster) Adjust(item *AppointmentTarget, value float64) float64 {
	for index := range len(tata.Bounds) {
		if value <= tata.Bounds[index] && index < len(tata.Rates) {
			return value * tata.Rates[index]
		}
	}
	return value
}

// AppointmentTargetEngine runs the appointment target steps in order and keeps a trace of each.
type AppointmentTargetEngine struct {
	Steps   []AppointmentTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentTargetEngine) Evaluate(item *AppointmentTarget) float64 {
	current := item.EffectiveExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentTargetEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentTargetEngine) EvaluateAll(items []*AppointmentTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentTargetEngine() *AppointmentTargetEngine {
	return &AppointmentTargetEngine{
		Steps: []AppointmentTargetAdjuster{
			&CapAppointmentTargetAdjuster{Cap: 18095.0},
			&PercentAppointmentTargetAdjuster{Percent: 4.8},
			&MinimumAppointmentTargetAdjuster{Minimum: 4.3},
			&RoundingAppointmentTargetAdjuster{Step: 0.5},
			&AppointmentTargetExpiresAtOffsetAdjuster{Weight: 1.26},
			&TieredAppointmentTargetAdjuster{Bounds: []float64{134.0, 9281.0}, Rates: []float64{0.98, 0.81}},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 71898.2,
	}
}

// AppointmentTargetReport totals of appointment targets by segment.
type AppointmentTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentTargetReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentTargetReport(title string, items []*AppointmentTarget, clockValue clock.Clock) *AppointmentTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &AppointmentTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AppointmentTargetCoordinator moves appointment targets through their life cycle and keeps a journal of what
// it did.
type AppointmentTargetCoordinator struct {
	Store     AppointmentTargetStore
	Validator *AppointmentTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentTargetEngine
}

func (a *AppointmentTargetCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentTargetCoordinator) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment target %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentTargetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AppointmentTargetCoordinator) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment target %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentTargetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AppointmentTargetCoordinator) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment target %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentTargetCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentTargetCoordinator(store AppointmentTargetStore, clockValue clock.Clock) *AppointmentTargetCoordinator {
	return &AppointmentTargetCoordinator{
		Store:     store,
		Validator: DefaultAppointmentTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentTargetEngine(),
	}
}

// ProbeAppointmentTarget runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentTarget() int {
	policy := retry.DefaultPolicy("appointment-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAppointmentTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// AppointmentTargetBudgetFit counts how many amounts fit in a budget of 16090.0, in order.
func AppointmentTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16090.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AppointmentTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
