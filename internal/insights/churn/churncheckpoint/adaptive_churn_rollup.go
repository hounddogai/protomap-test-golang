package churncheckpoint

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

// AdaptiveChurnRollupStatus where a adaptive churn rollup is in its life cycle.
type AdaptiveChurnRollupStatus string

const (
	AdaptiveChurnRollupStatusOpen     AdaptiveChurnRollupStatus = "open"
	AdaptiveChurnRollupStatusInReview AdaptiveChurnRollupStatus = "in_review"
	AdaptiveChurnRollupStatusResolved AdaptiveChurnRollupStatus = "resolved"
	AdaptiveChurnRollupStatusReopened AdaptiveChurnRollupStatus = "reopened"
	AdaptiveChurnRollupStatusArchived AdaptiveChurnRollupStatus = "archived"
)

// AdaptiveChurnRollup is the record of a adaptive churn rollup and its current status.
type AdaptiveChurnRollup struct {
	Code      string
	Name      string
	PromoCode string
	Ceiling   float64
	ShelfCode string
	Label     string
	Approved  bool
	Channel   string
	Retries   int
	Weight    float64
	Status    AdaptiveChurnRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveChurnRollup) IsTerminal() bool {
	switch a.Status {
	case AdaptiveChurnRollupStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveChurnRollup) CanMoveTo(next AdaptiveChurnRollupStatus) bool {
	switch a.Status {
	case AdaptiveChurnRollupStatusOpen:
		return next == AdaptiveChurnRollupStatusResolved || next == AdaptiveChurnRollupStatusArchived
	case AdaptiveChurnRollupStatusInReview:
		switch next {
		case AdaptiveChurnRollupStatusReopened:
			return true
		}
		return false
	case AdaptiveChurnRollupStatusResolved:
		return next == AdaptiveChurnRollupStatusArchived
	case AdaptiveChurnRollupStatusReopened:
		switch next {
		case AdaptiveChurnRollupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveChurnRollup) MoveTo(next AdaptiveChurnRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive churn rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveChurnRollup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AdaptiveChurnRollup) ProjectedTotal() float64 {
	return math.Round((a.Ceiling-a.Weight)*100) / 100
}

func (a *AdaptiveChurnRollup) Copy() *AdaptiveChurnRollup {
	return &AdaptiveChurnRollup{
		Code:      a.Code,
		Name:      a.Name,
		PromoCode: a.PromoCode,
		Ceiling:   a.Ceiling,
		ShelfCode: a.ShelfCode,
		Label:     a.Label,
		Approved:  a.Approved,
		Channel:   a.Channel,
		Retries:   a.Retries,
		Weight:    a.Weight,
		Status:    a.Status,
	}
}

func (a *AdaptiveChurnRollup) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAdaptiveChurnRollup starts a adaptive churn rollup in status open.
func NewAdaptiveChurnRollup(code string, name string) *AdaptiveChurnRollup {
	return &AdaptiveChurnRollup{
		Code:      code,
		Name:      name,
		PromoCode: "",
		Ceiling:   0.0,
		ShelfCode: "",
		Label:     "",
		Approved:  false,
		Channel:   "",
		Retries:   0,
		Weight:    0.0,
		Status:    AdaptiveChurnRollupStatusOpen,
	}
}

// AdaptiveChurnRollupRule is a rule a adaptive churn rollup must pass. Check returns its problems, or none.
type AdaptiveChurnRollupRule interface {
	Check(item *AdaptiveChurnRollup) []string
}

type AdaptiveChurnRollupCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveChurnRollupRule = (*AdaptiveChurnRollupCeilingRangeRule)(nil)

func (a *AdaptiveChurnRollupCeilingRangeRule) Check(item *AdaptiveChurnRollup) []string {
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

type AdaptiveChurnRollupAllowedLabelRule struct {
	Allowed []string
}

var _ AdaptiveChurnRollupRule = (*AdaptiveChurnRollupAllowedLabelRule)(nil)

func (a *AdaptiveChurnRollupAllowedLabelRule) Check(item *AdaptiveChurnRollup) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type AdaptiveChurnRollupWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveChurnRollupRule = (*AdaptiveChurnRollupWeightRangeRule)(nil)

func (a *AdaptiveChurnRollupWeightRangeRule) Check(item *AdaptiveChurnRollup) []string {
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

// AdaptiveChurnRollupValidator runs every rule of a adaptive churn rollup.
type AdaptiveChurnRollupValidator struct {
	Rules []AdaptiveChurnRollupRule
}

func (a *AdaptiveChurnRollupValidator) Validate(item *AdaptiveChurnRollup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveChurnRollupValidator) RequireValid(item *AdaptiveChurnRollup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveChurnRollupValidator) ValidateAll(items []*AdaptiveChurnRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveChurnRollupValidator() *AdaptiveChurnRollupValidator {
	return &AdaptiveChurnRollupValidator{
		Rules: []AdaptiveChurnRollupRule{
			&AdaptiveChurnRollupCeilingRangeRule{Min: 6.7, Max: 3402.6},
			&AdaptiveChurnRollupAllowedLabelRule{Allowed: []string{"default", "regional"}},
			&AdaptiveChurnRollupWeightRangeRule{Min: 2.3, Max: 3174.3},
		},
	}
}

// AdaptiveChurnRollupStore keeps adaptive churn rollups by code.
type AdaptiveChurnRollupStore interface {
	Find(code string) (*AdaptiveChurnRollup, bool)
	Save(item *AdaptiveChurnRollup)
	Remove(code string) bool
	List() []*AdaptiveChurnRollup
}

// MemoryAdaptiveChurnRollupStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveChurnRollupStore struct {
	Items map[string]*AdaptiveChurnRollup
	Order []string
}

var _ AdaptiveChurnRollupStore = (*MemoryAdaptiveChurnRollupStore)(nil)

func (m *MemoryAdaptiveChurnRollupStore) Find(code string) (*AdaptiveChurnRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveChurnRollupStore) Save(item *AdaptiveChurnRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveChurnRollupStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveChurnRollupStore) List() []*AdaptiveChurnRollup {
	out := []*AdaptiveChurnRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveChurnRollupStore() AdaptiveChurnRollupStore {
	return &MemoryAdaptiveChurnRollupStore{Items: map[string]*AdaptiveChurnRollup{}, Order: []string{}}
}

// CachedAdaptiveChurnRollupStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveChurnRollupStore struct {
	Inner  AdaptiveChurnRollupStore
	Cache  *cache.TTLCache[*AdaptiveChurnRollup]
	Hits   int
	Misses int
}

var _ AdaptiveChurnRollupStore = (*CachedAdaptiveChurnRollupStore)(nil)

func (c *CachedAdaptiveChurnRollupStore) Find(code string) (*AdaptiveChurnRollup, bool) {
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

func (c *CachedAdaptiveChurnRollupStore) Save(item *AdaptiveChurnRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveChurnRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveChurnRollupStore) List() []*AdaptiveChurnRollup {
	return c.Inner.List()
}

func NewCachedAdaptiveChurnRollupStore(inner AdaptiveChurnRollupStore, ttl int, clockValue clock.Clock) AdaptiveChurnRollupStore {
	return &CachedAdaptiveChurnRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveChurnRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveChurnRollupQuery selects adaptive churn rollups. Empty fields match all.
type AdaptiveChurnRollupQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (a *AdaptiveChurnRollupQuery) Matches(item *AdaptiveChurnRollup) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.Ceiling < a.MinCeiling {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveChurnRollupQuery) Apply(items []*AdaptiveChurnRollup) []*AdaptiveChurnRollup {
	matched := collections.Filter(items, func(candidate *AdaptiveChurnRollup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveChurnRollups(store AdaptiveChurnRollupStore, query *AdaptiveChurnRollupQuery) []*AdaptiveChurnRollup {
	return query.Apply(store.List())
}

// AdaptiveChurnRollupFactor is one step of the adaptive churn rollup calculation.
type AdaptiveChurnRollupFactor interface {
	Describe() string
	Adjust(item *AdaptiveChurnRollup, value float64) float64
}

type AdaptiveChurnRollupCeilingOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveChurnRollupFactor = (*AdaptiveChurnRollupCeilingOffsetAdjuster)(nil)

func (a *AdaptiveChurnRollupCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", a.Weight)
}

func (a *AdaptiveChurnRollupCeilingOffsetAdjuster) Adjust(item *AdaptiveChurnRollup, value float64) float64 {
	return value + item.Ceiling*a.Weight
}

type PercentAdaptiveChurnRollupAdjuster struct {
	Percent float64
}

var _ AdaptiveChurnRollupFactor = (*PercentAdaptiveChurnRollupAdjuster)(nil)

func (p *PercentAdaptiveChurnRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveChurnRollupAdjuster) Adjust(item *AdaptiveChurnRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAdaptiveChurnRollupAdjuster struct {
	Cap float64
}

var _ AdaptiveChurnRollupFactor = (*CapAdaptiveChurnRollupAdjuster)(nil)

func (c *CapAdaptiveChurnRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveChurnRollupAdjuster) Adjust(item *AdaptiveChurnRollup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAdaptiveChurnRollupAdjuster struct {
	Step float64
}

var _ AdaptiveChurnRollupFactor = (*RoundingAdaptiveChurnRollupAdjuster)(nil)

func (r *RoundingAdaptiveChurnRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveChurnRollupAdjuster) Adjust(item *AdaptiveChurnRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptiveChurnRollupAdjuster struct {
	Minimum float64
}

var _ AdaptiveChurnRollupFactor = (*MinimumAdaptiveChurnRollupAdjuster)(nil)

func (m *MinimumAdaptiveChurnRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveChurnRollupAdjuster) Adjust(item *AdaptiveChurnRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AdaptiveChurnRollupEngine runs the adaptive churn rollup steps in order and keeps a trace of each.
type AdaptiveChurnRollupEngine struct {
	Steps   []AdaptiveChurnRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveChurnRollupEngine) Price(item *AdaptiveChurnRollup) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveChurnRollupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveChurnRollupEngine) EvaluateAll(items []*AdaptiveChurnRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveChurnRollupEngine() *AdaptiveChurnRollupEngine {
	return &AdaptiveChurnRollupEngine{
		Steps: []AdaptiveChurnRollupFactor{
			&AdaptiveChurnRollupCeilingOffsetAdjuster{Weight: 1.59},
			&PercentAdaptiveChurnRollupAdjuster{Percent: -8.7},
			&CapAdaptiveChurnRollupAdjuster{Cap: 14595.0},
			&RoundingAdaptiveChurnRollupAdjuster{Step: 0.5},
			&MinimumAdaptiveChurnRollupAdjuster{Minimum: 33.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 5442.8,
	}
}

// AdaptiveChurnRollupView how screens and exports show a adaptive churn rollup.
type AdaptiveChurnRollupView struct {
	Code        string
	NameText    string
	PromoCode   string
	Ceiling     string
	ShelfCode   string
	Label       string
	Approved    string
	Channel     string
	Retries     string
	Weight      string
	StatusLabel string
}

func ToAdaptiveChurnRollupView(item *AdaptiveChurnRollup) *AdaptiveChurnRollupView {
	return &AdaptiveChurnRollupView{
		Code:        item.Code,
		NameText:    text.Truncate(item.Name, 120),
		PromoCode:   text.Truncate(item.PromoCode, 80),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		Label:       item.Label,
		Approved:    fmt.Sprintf("%v", item.Approved),
		Channel:     item.Channel,
		Retries:     strconv.Itoa(item.Retries),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveChurnRollupViews(items []*AdaptiveChurnRollup) []*AdaptiveChurnRollupView {
	views := []*AdaptiveChurnRollupView{}
	for _, item := range items {
		views = append(views, ToAdaptiveChurnRollupView(item))
	}
	return views
}

func SumAdaptiveChurnRollupView(view *AdaptiveChurnRollupView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedCeiling + float64(parsedRetries) + parsedWeight, nil
}

// AdaptiveChurnRollupReport totals of adaptive churn rollups by channel.
type AdaptiveChurnRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveChurnRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveChurnRollupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"channel", "count", "total", "share"})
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

func BuildAdaptiveChurnRollupReport(title string, items []*AdaptiveChurnRollup, clockValue clock.Clock) *AdaptiveChurnRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &AdaptiveChurnRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveChurnRollupService moves adaptive churn rollups through their life cycle and keeps a journal of
// what it did.
type AdaptiveChurnRollupService struct {
	Store     AdaptiveChurnRollupStore
	Validator *AdaptiveChurnRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveChurnRollupEngine
}

func (a *AdaptiveChurnRollupService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveChurnRollupService) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive churn rollup %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveChurnRollupStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AdaptiveChurnRollupService) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive churn rollup %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveChurnRollupStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AdaptiveChurnRollupService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive churn rollup %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveChurnRollupService) Sweep(cutoff int) int {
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

func NewAdaptiveChurnRollupService(store AdaptiveChurnRollupStore, clockValue clock.Clock) *AdaptiveChurnRollupService {
	return &AdaptiveChurnRollupService{
		Store:     store,
		Validator: DefaultAdaptiveChurnRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveChurnRollupEngine(),
	}
}

// AdaptiveChurnRollupBudgetFit counts how many amounts fit in a budget of 55634.0, in order.
func AdaptiveChurnRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55634.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptiveChurnRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeAdaptiveChurnRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
