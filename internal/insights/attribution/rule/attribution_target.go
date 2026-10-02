package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionTargetStatus where a attribution target is in its life cycle.
type AttributionTargetStatus string

const (
	AttributionTargetStatusRequested AttributionTargetStatus = "requested"
	AttributionTargetStatusGranted   AttributionTargetStatus = "granted"
	AttributionTargetStatusRevoked   AttributionTargetStatus = "revoked"
	AttributionTargetStatusExpired   AttributionTargetStatus = "expired"
)

// AttributionTarget is a attribution target. Its code is unique within a tenant.
type AttributionTarget struct {
	Code       string
	Name       string
	Aisle      string
	Attributes map[string]string
	Locale     string
	Country    string
	Score      float64
	Status     AttributionTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionTarget) IsTerminal() bool {
	switch a.Status {
	case AttributionTargetStatusExpired:
		return true
	}
	return false
}

func (a *AttributionTarget) CanMoveTo(next AttributionTargetStatus) bool {
	switch a.Status {
	case AttributionTargetStatusRequested:
		switch next {
		case AttributionTargetStatusRevoked:
			return true
		}
		return false
	case AttributionTargetStatusGranted:
		return next == AttributionTargetStatusRevoked || next == AttributionTargetStatusExpired
	case AttributionTargetStatusRevoked:
		switch next {
		case AttributionTargetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionTarget) MoveTo(next AttributionTargetStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution target %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionTarget) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AttributionTarget) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AttributionTarget) MeasuredValue() float64 {
	return a.Score
}

func (a *AttributionTarget) Copy() *AttributionTarget {
	return &AttributionTarget{
		Code:       a.Code,
		Name:       a.Name,
		Aisle:      a.Aisle,
		Attributes: a.Attributes,
		Locale:     a.Locale,
		Country:    a.Country,
		Score:      a.Score,
		Status:     a.Status,
	}
}

func (a *AttributionTarget) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAttributionTarget starts a attribution target in status requested.
func NewAttributionTarget(code string, name string) *AttributionTarget {
	return &AttributionTarget{
		Code:       code,
		Name:       name,
		Aisle:      "",
		Attributes: map[string]string{},
		Locale:     "",
		Country:    "",
		Score:      0.0,
		Status:     AttributionTargetStatusRequested,
	}
}

// AttributionTargetRule is a rule a attribution target must pass. Check returns its problems, or none.
type AttributionTargetRule interface {
	Check(item *AttributionTarget) []string
}

type AttributionTargetLocaleLengthRule struct {
	MaxLength int
}

var _ AttributionTargetRule = (*AttributionTargetLocaleLengthRule)(nil)

func (a *AttributionTargetLocaleLengthRule) Check(item *AttributionTarget) []string {
	size := len(item.Locale)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionTargetAisleLengthRule struct {
	MaxLength int
}

var _ AttributionTargetRule = (*AttributionTargetAisleLengthRule)(nil)

func (a *AttributionTargetAisleLengthRule) Check(item *AttributionTarget) []string {
	size := len(item.Aisle)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionTargetNameLengthRule struct {
	MaxLength int
}

var _ AttributionTargetRule = (*AttributionTargetNameLengthRule)(nil)

func (a *AttributionTargetNameLengthRule) Check(item *AttributionTarget) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AttributionTargetValidator runs every rule of a attribution target.
type AttributionTargetValidator struct {
	Rules []AttributionTargetRule
}

func (a *AttributionTargetValidator) Validate(item *AttributionTarget) []string {
	problems := []string{}
	for _, ruleValue := range a.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AttributionTargetValidator) RequireValid(item *AttributionTarget) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionTargetValidator) ValidateAll(items []*AttributionTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionTargetValidator() *AttributionTargetValidator {
	return &AttributionTargetValidator{
		Rules: []AttributionTargetRule{
			&AttributionTargetLocaleLengthRule{MaxLength: 120},
			&AttributionTargetAisleLengthRule{MaxLength: 64},
			&AttributionTargetNameLengthRule{MaxLength: 120},
		},
	}
}

// AttributionTargetStore keeps attribution targets by code.
type AttributionTargetStore interface {
	Find(code string) (*AttributionTarget, bool)
	Save(item *AttributionTarget)
	Remove(code string) bool
	List() []*AttributionTarget
}

// MemoryAttributionTargetStore keeps records in memory, in the order they were first saved.
type MemoryAttributionTargetStore struct {
	Items map[string]*AttributionTarget
	Order []string
}

var _ AttributionTargetStore = (*MemoryAttributionTargetStore)(nil)

func (m *MemoryAttributionTargetStore) Find(code string) (*AttributionTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionTargetStore) Save(item *AttributionTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionTargetStore) Remove(code string) bool {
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

func (m *MemoryAttributionTargetStore) List() []*AttributionTarget {
	out := []*AttributionTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionTargetStore() AttributionTargetStore {
	return &MemoryAttributionTargetStore{Items: map[string]*AttributionTarget{}, Order: []string{}}
}

// CachedAttributionTargetStore serves reads from a short-lived cache in front of another store.
type CachedAttributionTargetStore struct {
	Inner  AttributionTargetStore
	Cache  *cache.TTLCache[*AttributionTarget]
	Hits   int
	Misses int
}

var _ AttributionTargetStore = (*CachedAttributionTargetStore)(nil)

func (c *CachedAttributionTargetStore) Find(code string) (*AttributionTarget, bool) {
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

func (c *CachedAttributionTargetStore) Save(item *AttributionTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionTargetStore) List() []*AttributionTarget {
	return c.Inner.List()
}

func NewCachedAttributionTargetStore(inner AttributionTargetStore, ttl int, clockValue clock.Clock) AttributionTargetStore {
	return &CachedAttributionTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionTargetQuery selects attribution targets. Empty fields match all.
type AttributionTargetQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (a *AttributionTargetQuery) Matches(item *AttributionTarget) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.Score < a.MinScore {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionTargetQuery) Apply(items []*AttributionTarget) []*AttributionTarget {
	matched := collections.Filter(items, func(candidate *AttributionTarget) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionTargets(store AttributionTargetStore, query *AttributionTargetQuery) []*AttributionTarget {
	return query.Apply(store.List())
}

// AttributionTargetAdjuster is one step of the attribution target calculation.
type AttributionTargetAdjuster interface {
	Describe() string
	Adjust(item *AttributionTarget, value float64) float64
}

type RoundingAttributionTargetAdjuster struct {
	Step float64
}

var _ AttributionTargetAdjuster = (*RoundingAttributionTargetAdjuster)(nil)

func (r *RoundingAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionTargetAdjuster) Adjust(item *AttributionTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAttributionTargetAdjuster struct {
	Minimum float64
}

var _ AttributionTargetAdjuster = (*MinimumAttributionTargetAdjuster)(nil)

func (m *MinimumAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionTargetAdjuster) Adjust(item *AttributionTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAttributionTargetAdjuster struct {
	Cap float64
}

var _ AttributionTargetAdjuster = (*CapAttributionTargetAdjuster)(nil)

func (c *CapAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionTargetAdjuster) Adjust(item *AttributionTarget, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAttributionTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionTargetAdjuster = (*TieredAttributionTargetAdjuster)(nil)

func (tata *TieredAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tata.Bounds))
}

func (tata *TieredAttributionTargetAdjuster) Adjust(item *AttributionTarget, value float64) float64 {
	for index := range len(tata.Bounds) {
		if value <= tata.Bounds[index] && index < len(tata.Rates) {
			return value * tata.Rates[index]
		}
	}
	return value
}

type PercentAttributionTargetAdjuster struct {
	Percent float64
}

var _ AttributionTargetAdjuster = (*PercentAttributionTargetAdjuster)(nil)

func (p *PercentAttributionTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionTargetAdjuster) Adjust(item *AttributionTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AttributionTargetEngine runs the attribution target steps in order and keeps a trace of each.
type AttributionTargetEngine struct {
	Steps   []AttributionTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionTargetEngine) Run(item *AttributionTarget) float64 {
	current := item.MeasuredValue()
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

func (a *AttributionTargetEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionTargetEngine) EvaluateAll(items []*AttributionTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAttributionTargetEngine() *AttributionTargetEngine {
	return &AttributionTargetEngine{
		Steps: []AttributionTargetAdjuster{
			&RoundingAttributionTargetAdjuster{Step: 5.0},
			&MinimumAttributionTargetAdjuster{Minimum: 23.9},
			&CapAttributionTargetAdjuster{Cap: 37695.0},
			&TieredAttributionTargetAdjuster{
				Bounds: []float64{2259.0, 3129.0, 7186.0, 8635.0},
				Rates:  []float64{0.99, 0.81, 0.95, 1.04},
			},
			&PercentAttributionTargetAdjuster{Percent: -6.2},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 83145.8,
	}
}

// AttributionTargetReport totals of attribution targets by locale.
type AttributionTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionTargetReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAttributionTargetReport(title string, items []*AttributionTarget, clockValue clock.Clock) *AttributionTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AttributionTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AttributionTargetWorkflow moves attribution targets through their life cycle and keeps a journal of what it
// did.
type AttributionTargetWorkflow struct {
	Store     AttributionTargetStore
	Validator *AttributionTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionTargetEngine
}

func (a *AttributionTargetWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionTargetWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution target %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionTargetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AttributionTargetWorkflow) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution target %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionTargetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AttributionTargetWorkflow) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution target %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionTargetWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAttributionTargetWorkflow(store AttributionTargetStore, clockValue clock.Clock) *AttributionTargetWorkflow {
	return &AttributionTargetWorkflow{
		Store:     store,
		Validator: DefaultAttributionTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionTargetEngine(),
	}
}

func AttributionTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func AttributionTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyAttributionTarget names the band a attribution target score falls in.
func ClassifyAttributionTarget(score float64) string {
	if score < 54.6 {
		return "low"
	}
	if score < 60.6 {
		return "high"
	}
	return "watch"
}

// ProbeAttributionTarget runs the default retry policy against a probe that succeeds late.
func ProbeAttributionTarget() int {
	policy := retry.DefaultPolicy("attribution-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
