package overrideitem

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

// WeightedStylistForecastStatus where a weighted stylist forecast is in its life cycle.
type WeightedStylistForecastStatus string

const (
	WeightedStylistForecastStatusProposed  WeightedStylistForecastStatus = "proposed"
	WeightedStylistForecastStatusApproved  WeightedStylistForecastStatus = "approved"
	WeightedStylistForecastStatusRejected  WeightedStylistForecastStatus = "rejected"
	WeightedStylistForecastStatusWithdrawn WeightedStylistForecastStatus = "withdrawn"
)

// WeightedStylistForecast is the record of a weighted stylist forecast and its current status.
type WeightedStylistForecast struct {
	Code     string
	Label    string
	Retries  int
	Source   string
	Archived bool
	Status   WeightedStylistForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedStylistForecast) IsTerminal() bool {
	switch w.Status {
	case WeightedStylistForecastStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedStylistForecast) CanMoveTo(next WeightedStylistForecastStatus) bool {
	switch w.Status {
	case WeightedStylistForecastStatusProposed:
		switch next {
		case WeightedStylistForecastStatusApproved, WeightedStylistForecastStatusRejected:
			return true
		}
		return false
	case WeightedStylistForecastStatusApproved:
		switch next {
		case WeightedStylistForecastStatusWithdrawn:
			return true
		}
		return false
	case WeightedStylistForecastStatusRejected:
		return next == WeightedStylistForecastStatusWithdrawn
	}
	return false
}

func (w *WeightedStylistForecast) MoveTo(next WeightedStylistForecastStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted stylist forecast %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedStylistForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted stylist forecast", w.Code)
}

func (w *WeightedStylistForecast) MeasuredValue() float64 {
	return float64(w.Retries)
}

func (w *WeightedStylistForecast) Copy() *WeightedStylistForecast {
	return &WeightedStylistForecast{
		Code:     w.Code,
		Label:    w.Label,
		Retries:  w.Retries,
		Source:   w.Source,
		Archived: w.Archived,
		Status:   w.Status,
	}
}

func (w *WeightedStylistForecast) GroupKey() string {
	return text.Normalize(w.Source)
}

// NewWeightedStylistForecast starts a weighted stylist forecast in status proposed.
func NewWeightedStylistForecast(code string, label string) *WeightedStylistForecast {
	return &WeightedStylistForecast{
		Code:     code,
		Label:    label,
		Retries:  0,
		Source:   "",
		Archived: false,
		Status:   WeightedStylistForecastStatusProposed,
	}
}

// WeightedStylistForecastRule is a rule a weighted stylist forecast must pass. Check returns its problems, or
// none.
type WeightedStylistForecastRule interface {
	Check(item *WeightedStylistForecast) []string
}

type WeightedStylistForecastRequiredLabelRule struct {
	Message string
}

var _ WeightedStylistForecastRule = (*WeightedStylistForecastRequiredLabelRule)(nil)

func (w *WeightedStylistForecastRequiredLabelRule) Check(item *WeightedStylistForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedStylistForecastAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedStylistForecastRule = (*WeightedStylistForecastAllowedCodeRule)(nil)

func (w *WeightedStylistForecastAllowedCodeRule) Check(item *WeightedStylistForecast) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type WeightedStylistForecastRequiredSourceRule struct {
	Message string
}

var _ WeightedStylistForecastRule = (*WeightedStylistForecastRequiredSourceRule)(nil)

func (w *WeightedStylistForecastRequiredSourceRule) Check(item *WeightedStylistForecast) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedStylistForecastRetriesRangeRule struct {
	Min int
	Max int
}

var _ WeightedStylistForecastRule = (*WeightedStylistForecastRetriesRangeRule)(nil)

func (w *WeightedStylistForecastRetriesRangeRule) Check(item *WeightedStylistForecast) []string {
	value := item.Retries
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedStylistForecastValidator runs every rule of a weighted stylist forecast.
type WeightedStylistForecastValidator struct {
	Rules []WeightedStylistForecastRule
}

func (w *WeightedStylistForecastValidator) Validate(item *WeightedStylistForecast) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedStylistForecastValidator) RequireValid(item *WeightedStylistForecast) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedStylistForecastValidator) ValidateAll(items []*WeightedStylistForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedStylistForecastValidator() *WeightedStylistForecastValidator {
	return &WeightedStylistForecastValidator{
		Rules: []WeightedStylistForecastRule{
			&WeightedStylistForecastRequiredLabelRule{Message: "weighted stylist forecast needs this field"},
			&WeightedStylistForecastAllowedCodeRule{Allowed: []string{}},
			&WeightedStylistForecastRequiredSourceRule{Message: "weighted stylist forecast needs an entry"},
			&WeightedStylistForecastRetriesRangeRule{Min: 1000, Max: 3600},
		},
	}
}

// WeightedStylistForecastStore keeps weighted stylist forecasts by code.
type WeightedStylistForecastStore interface {
	Find(code string) (*WeightedStylistForecast, bool)
	Save(item *WeightedStylistForecast)
	Remove(code string) bool
	List() []*WeightedStylistForecast
}

// MemoryWeightedStylistForecastStore keeps records in memory, in the order they were first saved.
type MemoryWeightedStylistForecastStore struct {
	Items map[string]*WeightedStylistForecast
	Order []string
}

var _ WeightedStylistForecastStore = (*MemoryWeightedStylistForecastStore)(nil)

func (m *MemoryWeightedStylistForecastStore) Find(code string) (*WeightedStylistForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedStylistForecastStore) Save(item *WeightedStylistForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedStylistForecastStore) Remove(code string) bool {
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

func (m *MemoryWeightedStylistForecastStore) List() []*WeightedStylistForecast {
	out := []*WeightedStylistForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedStylistForecastStore() WeightedStylistForecastStore {
	return &MemoryWeightedStylistForecastStore{Items: map[string]*WeightedStylistForecast{}, Order: []string{}}
}

// CachedWeightedStylistForecastStore serves reads from a short-lived cache in front of another store.
type CachedWeightedStylistForecastStore struct {
	Inner  WeightedStylistForecastStore
	Cache  *cache.TTLCache[*WeightedStylistForecast]
	Hits   int
	Misses int
}

var _ WeightedStylistForecastStore = (*CachedWeightedStylistForecastStore)(nil)

func (c *CachedWeightedStylistForecastStore) Find(code string) (*WeightedStylistForecast, bool) {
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

func (c *CachedWeightedStylistForecastStore) Save(item *WeightedStylistForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedStylistForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedStylistForecastStore) List() []*WeightedStylistForecast {
	return c.Inner.List()
}

func NewCachedWeightedStylistForecastStore(inner WeightedStylistForecastStore, ttl int, clockValue clock.Clock) WeightedStylistForecastStore {
	return &CachedWeightedStylistForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedStylistForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedStylistForecastQuery selects weighted stylist forecasts. Empty fields match all.
type WeightedStylistForecastQuery struct {
	Source     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (w *WeightedStylistForecastQuery) Matches(item *WeightedStylistForecast) bool {
	if w.Source != "" && text.Normalize(item.Source) != text.Normalize(w.Source) {
		return false
	}
	if item.Retries < w.MinRetries {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedStylistForecastQuery) Apply(items []*WeightedStylistForecast) []*WeightedStylistForecast {
	matched := collections.Filter(items, func(candidate *WeightedStylistForecast) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedStylistForecasts(store WeightedStylistForecastStore, query *WeightedStylistForecastQuery) []*WeightedStylistForecast {
	return query.Apply(store.List())
}

// WeightedStylistForecastFactor is one step of the weighted stylist forecast calculation.
type WeightedStylistForecastFactor interface {
	Describe() string
	Adjust(item *WeightedStylistForecast, value float64) float64
}

type RoundingWeightedStylistForecastAdjuster struct {
	Step float64
}

var _ WeightedStylistForecastFactor = (*RoundingWeightedStylistForecastAdjuster)(nil)

func (r *RoundingWeightedStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedStylistForecastAdjuster) Adjust(item *WeightedStylistForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedStylistForecastRetriesOffsetAdjuster struct {
	Weight float64
}

var _ WeightedStylistForecastFactor = (*WeightedStylistForecastRetriesOffsetAdjuster)(nil)

func (w *WeightedStylistForecastRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", w.Weight)
}

func (w *WeightedStylistForecastRetriesOffsetAdjuster) Adjust(item *WeightedStylistForecast, value float64) float64 {
	return value + float64(item.Retries)*w.Weight
}

type PercentWeightedStylistForecastAdjuster struct {
	Percent float64
}

var _ WeightedStylistForecastFactor = (*PercentWeightedStylistForecastAdjuster)(nil)

func (p *PercentWeightedStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedStylistForecastAdjuster) Adjust(item *WeightedStylistForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapWeightedStylistForecastAdjuster struct {
	Cap float64
}

var _ WeightedStylistForecastFactor = (*CapWeightedStylistForecastAdjuster)(nil)

func (c *CapWeightedStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedStylistForecastAdjuster) Adjust(item *WeightedStylistForecast, value float64) float64 {
	return min(value, c.Cap)
}

type SourceWeightedStylistForecastAdjuster struct {
	Factors map[string]float64
}

var _ WeightedStylistForecastFactor = (*SourceWeightedStylistForecastAdjuster)(nil)

func (s *SourceWeightedStylistForecastAdjuster) Describe() string {
	return "by source"
}

func (s *SourceWeightedStylistForecastAdjuster) Adjust(item *WeightedStylistForecast, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedStylistForecastEngine runs the weighted stylist forecast steps in order and keeps a trace of each.
type WeightedStylistForecastEngine struct {
	Steps   []WeightedStylistForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedStylistForecastEngine) Evaluate(item *WeightedStylistForecast) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedStylistForecastEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedStylistForecastEngine) EvaluateAll(items []*WeightedStylistForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedStylistForecastEngine() *WeightedStylistForecastEngine {
	return &WeightedStylistForecastEngine{
		Steps: []WeightedStylistForecastFactor{
			&RoundingWeightedStylistForecastAdjuster{Step: 0.1},
			&WeightedStylistForecastRetriesOffsetAdjuster{Weight: 1.84},
			&PercentWeightedStylistForecastAdjuster{Percent: 23.3},
			&CapWeightedStylistForecastAdjuster{Cap: 45955.0},
			&SourceWeightedStylistForecastAdjuster{Factors: map[string]float64{"east": 0.98}},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 27875.1,
	}
}

// WeightedStylistForecastReport totals of weighted stylist forecasts by source.
type WeightedStylistForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedStylistForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedStylistForecastReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedStylistForecastReport(title string, items []*WeightedStylistForecast, clockValue clock.Clock) *WeightedStylistForecastReport {
	groups := collections.GroupBy(items, func(entry *WeightedStylistForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedStylistForecast) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedStylistForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedStylistForecastWorkflow moves weighted stylist forecasts through their life cycle and keeps a
// journal of what it did.
type WeightedStylistForecastWorkflow struct {
	Store     WeightedStylistForecastStore
	Validator *WeightedStylistForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedStylistForecastEngine
}

func (w *WeightedStylistForecastWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedStylistForecastWorkflow) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted stylist forecast %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedStylistForecastStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedStylistForecastWorkflow) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted stylist forecast %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedStylistForecastStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedStylistForecastWorkflow) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted stylist forecast %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedStylistForecastWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedStylistForecastWorkflow(store WeightedStylistForecastStore, clockValue clock.Clock) *WeightedStylistForecastWorkflow {
	return &WeightedStylistForecastWorkflow{
		Store:     store,
		Validator: DefaultWeightedStylistForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedStylistForecastEngine(),
	}
}

// NormalizeWeightedStylistForecastCode puts a weighted stylist forecast code in its canonical WSF- form.
func NormalizeWeightedStylistForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WSF-") {
		return clean
	}
	return fmt.Sprintf("WSF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedStylistForecast runs the default retry policy against a probe that succeeds late.
func ProbeWeightedStylistForecast() int {
	policy := retry.DefaultPolicy("weighted-stylist-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
