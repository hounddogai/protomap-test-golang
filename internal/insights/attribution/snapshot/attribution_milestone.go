package snapshot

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

// AttributionMilestoneStatus where a attribution milestone is in its life cycle.
type AttributionMilestoneStatus string

const (
	AttributionMilestoneStatusIdle     AttributionMilestoneStatus = "idle"
	AttributionMilestoneStatusWarming  AttributionMilestoneStatus = "warming"
	AttributionMilestoneStatusReady    AttributionMilestoneStatus = "ready"
	AttributionMilestoneStatusDraining AttributionMilestoneStatus = "draining"
	AttributionMilestoneStatusStopped  AttributionMilestoneStatus = "stopped"
)

// AttributionMilestone is a attribution milestone as the attribution team keeps it.
type AttributionMilestone struct {
	Code     string
	Name     string
	Ratio    float64
	Approved bool
	Retries  int
	Timezone string
	Tags     []string
	Capacity int
	Ceiling  float64
	Country  string
	Status   AttributionMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionMilestone) IsTerminal() bool {
	switch a.Status {
	case AttributionMilestoneStatusStopped:
		return true
	}
	return false
}

func (a *AttributionMilestone) CanMoveTo(next AttributionMilestoneStatus) bool {
	switch a.Status {
	case AttributionMilestoneStatusIdle:
		return next == AttributionMilestoneStatusDraining
	case AttributionMilestoneStatusWarming:
		switch next {
		case AttributionMilestoneStatusReady:
			return true
		}
		return false
	case AttributionMilestoneStatusReady:
		return next == AttributionMilestoneStatusDraining
	case AttributionMilestoneStatusDraining:
		switch next {
		case AttributionMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionMilestone) MoveTo(next AttributionMilestoneStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution milestone %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AttributionMilestone) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AttributionMilestone) EffectiveValue() float64 {
	return math.Round(a.Ratio*float64(a.Retries)*100) / 100
}

func (a *AttributionMilestone) Copy() *AttributionMilestone {
	return &AttributionMilestone{
		Code:     a.Code,
		Name:     a.Name,
		Ratio:    a.Ratio,
		Approved: a.Approved,
		Retries:  a.Retries,
		Timezone: a.Timezone,
		Tags:     a.Tags,
		Capacity: a.Capacity,
		Ceiling:  a.Ceiling,
		Country:  a.Country,
		Status:   a.Status,
	}
}

func (a *AttributionMilestone) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAttributionMilestone starts a attribution milestone in status idle.
func NewAttributionMilestone(code string, name string) *AttributionMilestone {
	return &AttributionMilestone{
		Code:     code,
		Name:     name,
		Ratio:    0.0,
		Approved: false,
		Retries:  0,
		Timezone: "",
		Tags:     []string{},
		Capacity: 0,
		Ceiling:  0.0,
		Country:  "",
		Status:   AttributionMilestoneStatusIdle,
	}
}

// AttributionMilestoneRule is a rule a attribution milestone must pass. Check returns its problems, or none.
type AttributionMilestoneRule interface {
	Check(item *AttributionMilestone) []string
}

type AttributionMilestoneApprovedGuardRule struct {
	Limit float64
}

var _ AttributionMilestoneRule = (*AttributionMilestoneApprovedGuardRule)(nil)

func (a *AttributionMilestoneApprovedGuardRule) Check(item *AttributionMilestone) []string {
	if item.Approved && item.Ratio > a.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while approved", item.Ratio, a.Limit)}
	}
	return []string{}
}

type AttributionMilestoneRetriesRangeRule struct {
	Min int
	Max int
}

var _ AttributionMilestoneRule = (*AttributionMilestoneRetriesRangeRule)(nil)

func (a *AttributionMilestoneRetriesRangeRule) Check(item *AttributionMilestone) []string {
	value := item.Retries
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionMilestoneNameLengthRule struct {
	MaxLength int
}

var _ AttributionMilestoneRule = (*AttributionMilestoneNameLengthRule)(nil)

func (a *AttributionMilestoneNameLengthRule) Check(item *AttributionMilestone) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMilestoneRequiredCountryRule struct {
	Message string
}

var _ AttributionMilestoneRule = (*AttributionMilestoneRequiredCountryRule)(nil)

func (a *AttributionMilestoneRequiredCountryRule) Check(item *AttributionMilestone) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionMilestoneCapacityRangeRule struct {
	Min int
	Max int
}

var _ AttributionMilestoneRule = (*AttributionMilestoneCapacityRangeRule)(nil)

func (a *AttributionMilestoneCapacityRangeRule) Check(item *AttributionMilestone) []string {
	value := item.Capacity
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionMilestoneCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionMilestoneRule = (*AttributionMilestoneCeilingRangeRule)(nil)

func (a *AttributionMilestoneCeilingRangeRule) Check(item *AttributionMilestone) []string {
	value := item.Ceiling
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, a.Max))
	}
	return problems
}

// AttributionMilestoneValidator runs every rule of a attribution milestone.
type AttributionMilestoneValidator struct {
	Rules []AttributionMilestoneRule
}

func (a *AttributionMilestoneValidator) Validate(item *AttributionMilestone) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionMilestoneValidator) RequireValid(item *AttributionMilestone) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionMilestoneValidator) ValidateAll(items []*AttributionMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionMilestoneValidator() *AttributionMilestoneValidator {
	return &AttributionMilestoneValidator{
		Rules: []AttributionMilestoneRule{
			&AttributionMilestoneApprovedGuardRule{Limit: 9.7},
			&AttributionMilestoneRetriesRangeRule{Min: 80, Max: 3600},
			&AttributionMilestoneNameLengthRule{MaxLength: 1000},
			&AttributionMilestoneRequiredCountryRule{Message: "attribution milestone needs a value"},
			&AttributionMilestoneCapacityRangeRule{Min: 64, Max: 255},
			&AttributionMilestoneCeilingRangeRule{Min: 1.9, Max: 4483.1},
		},
	}
}

// AttributionMilestoneStore keeps attribution milestones by code.
type AttributionMilestoneStore interface {
	Find(code string) (*AttributionMilestone, bool)
	Save(item *AttributionMilestone)
	Remove(code string) bool
	List() []*AttributionMilestone
}

// MemoryAttributionMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryAttributionMilestoneStore struct {
	Items map[string]*AttributionMilestone
	Order []string
}

var _ AttributionMilestoneStore = (*MemoryAttributionMilestoneStore)(nil)

func (m *MemoryAttributionMilestoneStore) Find(code string) (*AttributionMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionMilestoneStore) Save(item *AttributionMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionMilestoneStore) Remove(code string) bool {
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

func (m *MemoryAttributionMilestoneStore) List() []*AttributionMilestone {
	out := []*AttributionMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionMilestoneStore() AttributionMilestoneStore {
	return &MemoryAttributionMilestoneStore{Items: map[string]*AttributionMilestone{}, Order: []string{}}
}

// CachedAttributionMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedAttributionMilestoneStore struct {
	Inner  AttributionMilestoneStore
	Cache  *cache.TTLCache[*AttributionMilestone]
	Hits   int
	Misses int
}

var _ AttributionMilestoneStore = (*CachedAttributionMilestoneStore)(nil)

func (c *CachedAttributionMilestoneStore) Find(code string) (*AttributionMilestone, bool) {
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

func (c *CachedAttributionMilestoneStore) Save(item *AttributionMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionMilestoneStore) List() []*AttributionMilestone {
	return c.Inner.List()
}

func NewCachedAttributionMilestoneStore(inner AttributionMilestoneStore, ttl int, clockValue clock.Clock) AttributionMilestoneStore {
	return &CachedAttributionMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionMilestoneQuery selects attribution milestones. Empty fields match all.
type AttributionMilestoneQuery struct {
	Country     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (a *AttributionMilestoneQuery) Matches(item *AttributionMilestone) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.Capacity < a.MinCapacity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionMilestoneQuery) Apply(items []*AttributionMilestone) []*AttributionMilestone {
	matched := collections.Filter(items, func(candidate *AttributionMilestone) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionMilestones(store AttributionMilestoneStore, query *AttributionMilestoneQuery) []*AttributionMilestone {
	return query.Apply(store.List())
}

// AttributionMilestoneFactor is one step of the attribution milestone calculation.
type AttributionMilestoneFactor interface {
	Describe() string
	Adjust(item *AttributionMilestone, value float64) float64
}

type TieredAttributionMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionMilestoneFactor = (*TieredAttributionMilestoneAdjuster)(nil)

func (tama *TieredAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tama.Bounds))
}

func (tama *TieredAttributionMilestoneAdjuster) Adjust(item *AttributionMilestone, value float64) float64 {
	for index := range len(tama.Bounds) {
		if value <= tama.Bounds[index] && index < len(tama.Rates) {
			return value * tama.Rates[index]
		}
	}
	return value
}

type MinimumAttributionMilestoneAdjuster struct {
	Minimum float64
}

var _ AttributionMilestoneFactor = (*MinimumAttributionMilestoneAdjuster)(nil)

func (m *MinimumAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionMilestoneAdjuster) Adjust(item *AttributionMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountryAttributionMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ AttributionMilestoneFactor = (*CountryAttributionMilestoneAdjuster)(nil)

func (c *CountryAttributionMilestoneAdjuster) Describe() string {
	return "by country"
}

func (c *CountryAttributionMilestoneAdjuster) Adjust(item *AttributionMilestone, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionMilestoneEngine runs the attribution milestone steps in order and keeps a trace of each.
type AttributionMilestoneEngine struct {
	Steps   []AttributionMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionMilestoneEngine) Evaluate(item *AttributionMilestone) float64 {
	current := item.EffectiveValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionMilestoneEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionMilestoneEngine) EvaluateAll(items []*AttributionMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionMilestoneEngine() *AttributionMilestoneEngine {
	return &AttributionMilestoneEngine{
		Steps: []AttributionMilestoneFactor{
			&TieredAttributionMilestoneAdjuster{
				Bounds: []float64{5643.0, 6085.0, 6607.0},
				Rates:  []float64{0.84, 1.02, 0.85},
			},
			&MinimumAttributionMilestoneAdjuster{Minimum: 25.2},
			&CountryAttributionMilestoneAdjuster{
				Factors: map[string]float64{"central": 1.02, "south": 1.13, "west": 1.33},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 29301.8,
	}
}

// AttributionMilestoneView how screens and exports show a attribution milestone.
type AttributionMilestoneView struct {
	Code         string
	Name         string
	Ratio        string
	ApprovedText string
	RetriesText  string
	TimezoneText string
	Capacity     string
	Ceiling      string
	CountryText  string
	StatusLabel  string
}

func ToAttributionMilestoneView(item *AttributionMilestone) *AttributionMilestoneView {
	return &AttributionMilestoneView{
		Code:         text.Truncate(item.Code, 40),
		Name:         text.Truncate(item.Name, 120),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		RetriesText:  strconv.Itoa(item.Retries),
		TimezoneText: text.Truncate(item.Timezone, 80),
		Capacity:     strconv.Itoa(item.Capacity),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CountryText:  item.Country,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionMilestoneViews(items []*AttributionMilestone) []*AttributionMilestoneView {
	views := []*AttributionMilestoneView{}
	for _, item := range items {
		views = append(views, ToAttributionMilestoneView(item))
	}
	return views
}

func SumAttributionMilestoneView(view *AttributionMilestoneView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRatio + float64(parsedRetries) + float64(parsedCapacity), nil
}

// AttributionMilestoneReport totals of attribution milestones by country.
type AttributionMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionMilestoneReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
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

func BuildAttributionMilestoneReport(title string, items []*AttributionMilestone, clockValue clock.Clock) *AttributionMilestoneReport {
	groups := collections.GroupBy(items, func(entry *AttributionMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AttributionMilestone) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AttributionMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AttributionMilestoneService moves attribution milestones through their life cycle and keeps a journal of
// what it did.
type AttributionMilestoneService struct {
	Store     AttributionMilestoneStore
	Validator *AttributionMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionMilestoneEngine
}

func (a *AttributionMilestoneService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionMilestoneService) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution milestone %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AttributionMilestoneService) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution milestone %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AttributionMilestoneService) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution milestone %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionMilestoneService) Scan(cutoff int) int {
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

func NewAttributionMilestoneService(store AttributionMilestoneStore, clockValue clock.Clock) *AttributionMilestoneService {
	return &AttributionMilestoneService{
		Store:     store,
		Validator: DefaultAttributionMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionMilestoneEngine(),
	}
}

// ClassifyAttributionMilestone names the band a attribution milestone score falls in.
func ClassifyAttributionMilestone(score float64) string {
	if score < 52.3 {
		return "high"
	}
	if score < 97.3 {
		return "medium"
	}
	return "elevated"
}

// ProbeAttributionMilestone runs the default retry policy against a probe that succeeds late.
func ProbeAttributionMilestone() int {
	policy := retry.DefaultPolicy("attribution-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeAttributionMilestoneCode puts a attribution milestone code in its canonical AM- form.
func NormalizeAttributionMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}
