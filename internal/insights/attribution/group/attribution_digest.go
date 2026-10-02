package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionDigestStatus where a attribution digest is in its life cycle.
type AttributionDigestStatus string

const (
	AttributionDigestStatusNew     AttributionDigestStatus = "new"
	AttributionDigestStatusQueued  AttributionDigestStatus = "queued"
	AttributionDigestStatusRunning AttributionDigestStatus = "running"
	AttributionDigestStatusDone    AttributionDigestStatus = "done"
	AttributionDigestStatusFailed  AttributionDigestStatus = "failed"
)

// AttributionDigest is a attribution digest as the attribution team keeps it.
type AttributionDigest struct {
	Code     string
	Title    string
	Name     string
	Timezone string
	Weight   float64
	Status   AttributionDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionDigest) IsTerminal() bool {
	switch a.Status {
	case AttributionDigestStatusFailed:
		return true
	}
	return false
}

func (a *AttributionDigest) CanMoveTo(next AttributionDigestStatus) bool {
	switch a.Status {
	case AttributionDigestStatusNew:
		switch next {
		case AttributionDigestStatusFailed:
			return true
		}
		return false
	case AttributionDigestStatusQueued:
		switch next {
		case AttributionDigestStatusRunning:
			return true
		}
		return false
	case AttributionDigestStatusRunning:
		switch next {
		case AttributionDigestStatusDone, AttributionDigestStatusFailed:
			return true
		}
		return false
	case AttributionDigestStatusDone:
		switch next {
		case AttributionDigestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionDigest) MoveTo(next AttributionDigestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution digest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionDigest) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionDigest) MeasuredValue() float64 {
	return a.Weight
}

func (a *AttributionDigest) Copy() *AttributionDigest {
	return &AttributionDigest{
		Code:     a.Code,
		Title:    a.Title,
		Name:     a.Name,
		Timezone: a.Timezone,
		Weight:   a.Weight,
		Status:   a.Status,
	}
}

func (a *AttributionDigest) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionDigest starts a attribution digest in status new.
func NewAttributionDigest(code string, title string) *AttributionDigest {
	return &AttributionDigest{
		Code:     code,
		Title:    title,
		Name:     "",
		Timezone: "",
		Weight:   0.0,
		Status:   AttributionDigestStatusNew,
	}
}

// AttributionDigestRule is a rule a attribution digest must pass. Check returns its problems, or none.
type AttributionDigestRule interface {
	Check(item *AttributionDigest) []string
}

type AttributionDigestRequiredTitleRule struct {
	Message string
}

var _ AttributionDigestRule = (*AttributionDigestRequiredTitleRule)(nil)

func (a *AttributionDigestRequiredTitleRule) Check(item *AttributionDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionDigestRequiredCodeRule struct {
	Message string
}

var _ AttributionDigestRule = (*AttributionDigestRequiredCodeRule)(nil)

func (a *AttributionDigestRequiredCodeRule) Check(item *AttributionDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionDigestWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionDigestRule = (*AttributionDigestWeightRangeRule)(nil)

func (a *AttributionDigestWeightRangeRule) Check(item *AttributionDigest) []string {
	value := item.Weight
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionDigestAllowedNameRule struct {
	Allowed []string
}

var _ AttributionDigestRule = (*AttributionDigestAllowedNameRule)(nil)

func (a *AttributionDigestAllowedNameRule) Check(item *AttributionDigest) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

type AttributionDigestTitleLengthRule struct {
	MaxLength int
}

var _ AttributionDigestRule = (*AttributionDigestTitleLengthRule)(nil)

func (a *AttributionDigestTitleLengthRule) Check(item *AttributionDigest) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AttributionDigestValidator runs every rule of a attribution digest.
type AttributionDigestValidator struct {
	Rules []AttributionDigestRule
}

func (a *AttributionDigestValidator) Validate(item *AttributionDigest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionDigestValidator) RequireValid(item *AttributionDigest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionDigestValidator) ValidateAll(items []*AttributionDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionDigestValidator() *AttributionDigestValidator {
	return &AttributionDigestValidator{
		Rules: []AttributionDigestRule{
			&AttributionDigestRequiredTitleRule{Message: "attribution digest needs an entry"},
			&AttributionDigestRequiredCodeRule{Message: "attribution digest needs an entry"},
			&AttributionDigestWeightRangeRule{Min: 6.2, Max: 4699.9},
			&AttributionDigestAllowedNameRule{Allowed: []string{"regional", "tiered", "rolling"}},
			&AttributionDigestTitleLengthRule{MaxLength: 255},
		},
	}
}

// AttributionDigestStore keeps attribution digests by code.
type AttributionDigestStore interface {
	Find(code string) (*AttributionDigest, bool)
	Save(item *AttributionDigest)
	Remove(code string) bool
	List() []*AttributionDigest
}

// MemoryAttributionDigestStore keeps records in memory, in the order they were first saved.
type MemoryAttributionDigestStore struct {
	Items map[string]*AttributionDigest
	Order []string
}

var _ AttributionDigestStore = (*MemoryAttributionDigestStore)(nil)

func (m *MemoryAttributionDigestStore) Find(code string) (*AttributionDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionDigestStore) Save(item *AttributionDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionDigestStore) Remove(code string) bool {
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

func (m *MemoryAttributionDigestStore) List() []*AttributionDigest {
	out := []*AttributionDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionDigestStore() AttributionDigestStore {
	return &MemoryAttributionDigestStore{Items: map[string]*AttributionDigest{}, Order: []string{}}
}

// CachedAttributionDigestStore serves reads from a short-lived cache in front of another store.
type CachedAttributionDigestStore struct {
	Inner  AttributionDigestStore
	Cache  *cache.TTLCache[*AttributionDigest]
	Hits   int
	Misses int
}

var _ AttributionDigestStore = (*CachedAttributionDigestStore)(nil)

func (c *CachedAttributionDigestStore) Find(code string) (*AttributionDigest, bool) {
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

func (c *CachedAttributionDigestStore) Save(item *AttributionDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionDigestStore) List() []*AttributionDigest {
	return c.Inner.List()
}

func NewCachedAttributionDigestStore(inner AttributionDigestStore, ttl int, clockValue clock.Clock) AttributionDigestStore {
	return &CachedAttributionDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionDigestQuery selects attribution digests. Empty fields match all.
type AttributionDigestQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (a *AttributionDigestQuery) Matches(item *AttributionDigest) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Weight < a.MinWeight {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionDigestQuery) Apply(items []*AttributionDigest) []*AttributionDigest {
	matched := collections.Filter(items, func(candidate *AttributionDigest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionDigests(store AttributionDigestStore, query *AttributionDigestQuery) []*AttributionDigest {
	return query.Apply(store.List())
}

// AttributionDigestAdjuster is one step of the attribution digest calculation.
type AttributionDigestAdjuster interface {
	Describe() string
	Adjust(item *AttributionDigest, value float64) float64
}

type TieredAttributionDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionDigestAdjuster = (*TieredAttributionDigestAdjuster)(nil)

func (tada *TieredAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tada.Bounds))
}

func (tada *TieredAttributionDigestAdjuster) Adjust(item *AttributionDigest, value float64) float64 {
	for index := range len(tada.Bounds) {
		if value <= tada.Bounds[index] && index < len(tada.Rates) {
			return value * tada.Rates[index]
		}
	}
	return value
}

type AttributionDigestWeightOffsetAdjuster struct {
	Weight float64
}

var _ AttributionDigestAdjuster = (*AttributionDigestWeightOffsetAdjuster)(nil)

func (a *AttributionDigestWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", a.Weight)
}

func (a *AttributionDigestWeightOffsetAdjuster) Adjust(item *AttributionDigest, value float64) float64 {
	return value + item.Weight*a.Weight
}

type MinimumAttributionDigestAdjuster struct {
	Minimum float64
}

var _ AttributionDigestAdjuster = (*MinimumAttributionDigestAdjuster)(nil)

func (m *MinimumAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionDigestAdjuster) Adjust(item *AttributionDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleAttributionDigestAdjuster struct {
	Factors map[string]float64
}

var _ AttributionDigestAdjuster = (*TitleAttributionDigestAdjuster)(nil)

func (tada *TitleAttributionDigestAdjuster) Describe() string {
	return "by title"
}

func (tada *TitleAttributionDigestAdjuster) Adjust(item *AttributionDigest, value float64) float64 {
	factor, ok := tada.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAttributionDigestAdjuster struct {
	Percent float64
}

var _ AttributionDigestAdjuster = (*PercentAttributionDigestAdjuster)(nil)

func (p *PercentAttributionDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionDigestAdjuster) Adjust(item *AttributionDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AttributionDigestEngine runs the attribution digest steps in order and keeps a trace of each.
type AttributionDigestEngine struct {
	Steps   []AttributionDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionDigestEngine) Evaluate(item *AttributionDigest) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionDigestEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionDigestEngine) EvaluateAll(items []*AttributionDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionDigestEngine() *AttributionDigestEngine {
	return &AttributionDigestEngine{
		Steps: []AttributionDigestAdjuster{
			&TieredAttributionDigestAdjuster{
				Bounds: []float64{2995.0, 5693.0, 7841.0, 8188.0},
				Rates:  []float64{0.89, 0.93, 1.03, 1.01},
			},
			&AttributionDigestWeightOffsetAdjuster{Weight: 1.32},
			&MinimumAttributionDigestAdjuster{Minimum: 0.6},
			&TitleAttributionDigestAdjuster{Factors: map[string]float64{"online": 0.9, "west": 0.88}},
			&PercentAttributionDigestAdjuster{Percent: -14.6},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 88139.7,
	}
}

// AttributionDigestReport totals of attribution digests by title.
type AttributionDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionDigestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAttributionDigestReport(title string, items []*AttributionDigest, clockValue clock.Clock) *AttributionDigestReport {
	groups := collections.GroupBy(items, func(entry *AttributionDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AttributionDigest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AttributionDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AttributionDigestDesk moves attribution digests through their life cycle and keeps a journal of what it
// did.
type AttributionDigestDesk struct {
	Store     AttributionDigestStore
	Validator *AttributionDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionDigestEngine
}

func (a *AttributionDigestDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionDigestDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution digest %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionDigestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AttributionDigestDesk) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution digest %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionDigestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AttributionDigestDesk) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution digest %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionDigestDesk) Sweep(cutoff int) int {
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

func NewAttributionDigestDesk(store AttributionDigestStore, clockValue clock.Clock) *AttributionDigestDesk {
	return &AttributionDigestDesk{
		Store:     store,
		Validator: DefaultAttributionDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionDigestEngine(),
	}
}

// NormalizeAttributionDigestCode puts a attribution digest code in its canonical AD- form.
func NormalizeAttributionDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AD-") {
		return clean
	}
	return fmt.Sprintf("AD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AttributionDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
