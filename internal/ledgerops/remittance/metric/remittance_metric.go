// Package metric holds the remittance metric records of ledgerops's remittance work, and the rules, stores,
// and calculations around them.
package metric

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

// RemittanceMetricStatus where a remittance metric is in its life cycle.
type RemittanceMetricStatus string

const (
	RemittanceMetricStatusIdle     RemittanceMetricStatus = "idle"
	RemittanceMetricStatusWarming  RemittanceMetricStatus = "warming"
	RemittanceMetricStatusReady    RemittanceMetricStatus = "ready"
	RemittanceMetricStatusDraining RemittanceMetricStatus = "draining"
	RemittanceMetricStatusStopped  RemittanceMetricStatus = "stopped"
)

// RemittanceMetric is a remittance metric as the remittance team keeps it.
type RemittanceMetric struct {
	Code      string
	Name      string
	PromoCode string
	Budget    float64
	Score     float64
	Status    RemittanceMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceMetric) IsTerminal() bool {
	switch r.Status {
	case RemittanceMetricStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceMetric) CanMoveTo(next RemittanceMetricStatus) bool {
	switch r.Status {
	case RemittanceMetricStatusIdle:
		switch next {
		case RemittanceMetricStatusWarming, RemittanceMetricStatusReady:
			return true
		}
		return false
	case RemittanceMetricStatusWarming:
		switch next {
		case RemittanceMetricStatusDraining, RemittanceMetricStatusStopped:
			return true
		}
		return false
	case RemittanceMetricStatusReady:
		return next == RemittanceMetricStatusDraining
	case RemittanceMetricStatusDraining:
		switch next {
		case RemittanceMetricStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceMetric) MoveTo(next RemittanceMetricStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance metric %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceMetric) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RemittanceMetric) ProjectedValue() float64 {
	return math.Round(r.Score*r.Budget*100) / 100
}

func (r *RemittanceMetric) Copy() *RemittanceMetric {
	return &RemittanceMetric{
		Code:      r.Code,
		Name:      r.Name,
		PromoCode: r.PromoCode,
		Budget:    r.Budget,
		Score:     r.Score,
		Status:    r.Status,
	}
}

func (r *RemittanceMetric) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRemittanceMetric starts a remittance metric in status idle.
func NewRemittanceMetric(code string, name string) *RemittanceMetric {
	return &RemittanceMetric{
		Code:      code,
		Name:      name,
		PromoCode: "",
		Budget:    0.0,
		Score:     0.0,
		Status:    RemittanceMetricStatusIdle,
	}
}

// RemittanceMetricRule is a rule a remittance metric must pass. Check returns its problems, or none.
type RemittanceMetricRule interface {
	Check(item *RemittanceMetric) []string
}

type RemittanceMetricScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceMetricRule = (*RemittanceMetricScoreRangeRule)(nil)

func (r *RemittanceMetricScoreRangeRule) Check(item *RemittanceMetric) []string {
	value := item.Score
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceMetricNameLengthRule struct {
	MaxLength int
}

var _ RemittanceMetricRule = (*RemittanceMetricNameLengthRule)(nil)

func (r *RemittanceMetricNameLengthRule) Check(item *RemittanceMetric) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceMetricAllowedPromoCodeRule struct {
	Allowed []string
}

var _ RemittanceMetricRule = (*RemittanceMetricAllowedPromoCodeRule)(nil)

func (r *RemittanceMetricAllowedPromoCodeRule) Check(item *RemittanceMetric) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is duplicated", item.PromoCode)}
	}
	return []string{}
}

// RemittanceMetricValidator runs every rule of a remittance metric.
type RemittanceMetricValidator struct {
	Rules []RemittanceMetricRule
}

func (r *RemittanceMetricValidator) Validate(item *RemittanceMetric) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceMetricValidator) RequireValid(item *RemittanceMetric) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceMetricValidator) ValidateAll(items []*RemittanceMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceMetricValidator() *RemittanceMetricValidator {
	return &RemittanceMetricValidator{
		Rules: []RemittanceMetricRule{
			&RemittanceMetricScoreRangeRule{Min: 2.6, Max: 4207.3},
			&RemittanceMetricNameLengthRule{MaxLength: 16},
			&RemittanceMetricAllowedPromoCodeRule{Allowed: []string{"manual"}},
		},
	}
}

// RemittanceMetricStore keeps remittance metrics by code.
type RemittanceMetricStore interface {
	Find(code string) (*RemittanceMetric, bool)
	Save(item *RemittanceMetric)
	Remove(code string) bool
	List() []*RemittanceMetric
}

// MemoryRemittanceMetricStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceMetricStore struct {
	Items map[string]*RemittanceMetric
	Order []string
}

var _ RemittanceMetricStore = (*MemoryRemittanceMetricStore)(nil)

func (m *MemoryRemittanceMetricStore) Find(code string) (*RemittanceMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceMetricStore) Save(item *RemittanceMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceMetricStore) Remove(code string) bool {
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

func (m *MemoryRemittanceMetricStore) List() []*RemittanceMetric {
	out := []*RemittanceMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceMetricStore() RemittanceMetricStore {
	return &MemoryRemittanceMetricStore{Items: map[string]*RemittanceMetric{}, Order: []string{}}
}

// CachedRemittanceMetricStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceMetricStore struct {
	Inner  RemittanceMetricStore
	Cache  *cache.TTLCache[*RemittanceMetric]
	Hits   int
	Misses int
}

var _ RemittanceMetricStore = (*CachedRemittanceMetricStore)(nil)

func (c *CachedRemittanceMetricStore) Find(code string) (*RemittanceMetric, bool) {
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

func (c *CachedRemittanceMetricStore) Save(item *RemittanceMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceMetricStore) List() []*RemittanceMetric {
	return c.Inner.List()
}

func NewCachedRemittanceMetricStore(inner RemittanceMetricStore, ttl int, clockValue clock.Clock) RemittanceMetricStore {
	return &CachedRemittanceMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceMetricQuery selects remittance metrics. Empty fields match all.
type RemittanceMetricQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RemittanceMetricQuery) Matches(item *RemittanceMetric) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceMetricQuery) Apply(items []*RemittanceMetric) []*RemittanceMetric {
	matched := collections.Filter(items, func(candidate *RemittanceMetric) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceMetrics(store RemittanceMetricStore, query *RemittanceMetricQuery) []*RemittanceMetric {
	return query.Apply(store.List())
}

// RemittanceMetricModifier is one step of the remittance metric calculation.
type RemittanceMetricModifier interface {
	Describe() string
	Adjust(item *RemittanceMetric, value float64) float64
}

type PercentRemittanceMetricAdjuster struct {
	Percent float64
}

var _ RemittanceMetricModifier = (*PercentRemittanceMetricAdjuster)(nil)

func (p *PercentRemittanceMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceMetricAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRemittanceMetricAdjuster struct {
	Cap float64
}

var _ RemittanceMetricModifier = (*CapRemittanceMetricAdjuster)(nil)

func (c *CapRemittanceMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceMetricAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRemittanceMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceMetricModifier = (*FlaggedRemittanceMetricAdjuster)(nil)

func (f *FlaggedRemittanceMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceMetricAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRemittanceMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceMetricModifier = (*TieredRemittanceMetricAdjuster)(nil)

func (trma *TieredRemittanceMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trma.Bounds))
}

func (trma *TieredRemittanceMetricAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	for index := range len(trma.Bounds) {
		if value <= trma.Bounds[index] && index < len(trma.Rates) {
			return value * trma.Rates[index]
		}
	}
	return value
}

type RoundingRemittanceMetricAdjuster struct {
	Step float64
}

var _ RemittanceMetricModifier = (*RoundingRemittanceMetricAdjuster)(nil)

func (r *RoundingRemittanceMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceMetricAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RemittanceMetricScoreOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceMetricModifier = (*RemittanceMetricScoreOffsetAdjuster)(nil)

func (r *RemittanceMetricScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", r.Weight)
}

func (r *RemittanceMetricScoreOffsetAdjuster) Adjust(item *RemittanceMetric, value float64) float64 {
	return value + item.Score*r.Weight
}

// RemittanceMetricEngine runs the remittance metric steps in order and keeps a trace of each.
type RemittanceMetricEngine struct {
	Steps   []RemittanceMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceMetricEngine) Evaluate(item *RemittanceMetric) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceMetricEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceMetricEngine) EvaluateAll(items []*RemittanceMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceMetricEngine(flagsValue *flags.Registry) *RemittanceMetricEngine {
	return &RemittanceMetricEngine{
		Steps: []RemittanceMetricModifier{
			&PercentRemittanceMetricAdjuster{Percent: 6.4},
			&CapRemittanceMetricAdjuster{Cap: 1745.0},
			&FlaggedRemittanceMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "remittance-metric-scheduled",
				Percent: 2.2,
			},
			&TieredRemittanceMetricAdjuster{Bounds: []float64{2625.0, 5047.0}, Rates: []float64{0.97, 0.87}},
			&RoundingRemittanceMetricAdjuster{Step: 0.05},
			&RemittanceMetricScoreOffsetAdjuster{Weight: 0.52},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 56495.8,
	}
}

// RemittanceMetricReport totals of remittance metrics by name.
type RemittanceMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceMetricReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceMetricReport(title string, items []*RemittanceMetric, clockValue clock.Clock) *RemittanceMetricReport {
	groups := collections.GroupBy(items, func(entry *RemittanceMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceMetric) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceMetricService moves remittance metrics through their life cycle and keeps a journal of what it
// did.
type RemittanceMetricService struct {
	Store     RemittanceMetricStore
	Validator *RemittanceMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceMetricEngine
}

func (r *RemittanceMetricService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceMetricService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance metric %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceMetricStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RemittanceMetricService) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance metric %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceMetricStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RemittanceMetricService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance metric %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceMetricService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceMetricService(store RemittanceMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceMetricService {
	return &RemittanceMetricService{
		Store:     store,
		Validator: DefaultRemittanceMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceMetricEngine(flagsValue),
	}
}

func RemittanceMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// RemittanceMetricBudgetFit counts how many amounts fit in a budget of 56650.0, in order.
func RemittanceMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56650.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyRemittanceMetric names the band a remittance metric score falls in.
func ClassifyRemittanceMetric(score float64) string {
	if score < 41.4 {
		return "low"
	}
	if score < 48.9 {
		return "critical"
	}
	if score < 61.8 {
		return "watch"
	}
	if score < 66.2 {
		return "high"
	}
	return "medium"
}

func MergeRemittanceMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
