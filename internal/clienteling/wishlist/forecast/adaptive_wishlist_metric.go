package forecast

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

// AdaptiveWishlistMetricStatus where a adaptive wishlist metric is in its life cycle.
type AdaptiveWishlistMetricStatus string

const (
	AdaptiveWishlistMetricStatusOpen     AdaptiveWishlistMetricStatus = "open"
	AdaptiveWishlistMetricStatusInReview AdaptiveWishlistMetricStatus = "in_review"
	AdaptiveWishlistMetricStatusResolved AdaptiveWishlistMetricStatus = "resolved"
	AdaptiveWishlistMetricStatusReopened AdaptiveWishlistMetricStatus = "reopened"
	AdaptiveWishlistMetricStatusArchived AdaptiveWishlistMetricStatus = "archived"
)

// AdaptiveWishlistMetric is one adaptive wishlist metric, with what the planners need to act on it.
type AdaptiveWishlistMetric struct {
	Code            string
	Title           string
	ExternalRef     string
	Checksum        string
	Limit           int
	Tags            []string
	Retries         int
	DurationMinutes int
	Status          AdaptiveWishlistMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveWishlistMetric) IsTerminal() bool {
	switch a.Status {
	case AdaptiveWishlistMetricStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveWishlistMetric) CanMoveTo(next AdaptiveWishlistMetricStatus) bool {
	switch a.Status {
	case AdaptiveWishlistMetricStatusOpen:
		return next == AdaptiveWishlistMetricStatusArchived
	case AdaptiveWishlistMetricStatusInReview:
		return next == AdaptiveWishlistMetricStatusArchived
	case AdaptiveWishlistMetricStatusResolved:
		switch next {
		case AdaptiveWishlistMetricStatusReopened, AdaptiveWishlistMetricStatusArchived:
			return true
		}
		return false
	case AdaptiveWishlistMetricStatusReopened:
		return next == AdaptiveWishlistMetricStatusArchived
	}
	return false
}

func (a *AdaptiveWishlistMetric) MoveTo(next AdaptiveWishlistMetricStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive wishlist metric %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveWishlistMetric) Label() string {
	return fmt.Sprintf("%v %v", "adaptive wishlist metric", a.Code)
}

func (a *AdaptiveWishlistMetric) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AdaptiveWishlistMetric) AdjustedExposure() float64 {
	return math.Round(float64(a.DurationMinutes)*float64(a.Retries)*100) / 100
}

func (a *AdaptiveWishlistMetric) Copy() *AdaptiveWishlistMetric {
	return &AdaptiveWishlistMetric{
		Code:            a.Code,
		Title:           a.Title,
		ExternalRef:     a.ExternalRef,
		Checksum:        a.Checksum,
		Limit:           a.Limit,
		Tags:            a.Tags,
		Retries:         a.Retries,
		DurationMinutes: a.DurationMinutes,
		Status:          a.Status,
	}
}

func (a *AdaptiveWishlistMetric) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveWishlistMetric starts a adaptive wishlist metric in status open.
func NewAdaptiveWishlistMetric(code string, title string) *AdaptiveWishlistMetric {
	return &AdaptiveWishlistMetric{
		Code:            code,
		Title:           title,
		ExternalRef:     "",
		Checksum:        "",
		Limit:           0,
		Tags:            []string{},
		Retries:         0,
		DurationMinutes: 0,
		Status:          AdaptiveWishlistMetricStatusOpen,
	}
}

// AdaptiveWishlistMetricRule is a rule a adaptive wishlist metric must pass. Check returns its problems, or
// none.
type AdaptiveWishlistMetricRule interface {
	Check(item *AdaptiveWishlistMetric) []string
}

type AdaptiveWishlistMetricRequiredTitleRule struct {
	Message string
}

var _ AdaptiveWishlistMetricRule = (*AdaptiveWishlistMetricRequiredTitleRule)(nil)

func (a *AdaptiveWishlistMetricRequiredTitleRule) Check(item *AdaptiveWishlistMetric) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveWishlistMetricRequiredChecksumRule struct {
	Message string
}

var _ AdaptiveWishlistMetricRule = (*AdaptiveWishlistMetricRequiredChecksumRule)(nil)

func (a *AdaptiveWishlistMetricRequiredChecksumRule) Check(item *AdaptiveWishlistMetric) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveWishlistMetricDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveWishlistMetricRule = (*AdaptiveWishlistMetricDurationMinutesRangeRule)(nil)

func (a *AdaptiveWishlistMetricDurationMinutesRangeRule) Check(item *AdaptiveWishlistMetric) []string {
	value := item.DurationMinutes
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AdaptiveWishlistMetricValidator runs every rule of a adaptive wishlist metric.
type AdaptiveWishlistMetricValidator struct {
	Rules []AdaptiveWishlistMetricRule
}

func (a *AdaptiveWishlistMetricValidator) Validate(item *AdaptiveWishlistMetric) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveWishlistMetricValidator) RequireValid(item *AdaptiveWishlistMetric) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveWishlistMetricValidator) ValidateAll(items []*AdaptiveWishlistMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveWishlistMetricValidator() *AdaptiveWishlistMetricValidator {
	return &AdaptiveWishlistMetricValidator{
		Rules: []AdaptiveWishlistMetricRule{
			&AdaptiveWishlistMetricRequiredTitleRule{Message: "adaptive wishlist metric needs this field"},
			&AdaptiveWishlistMetricRequiredChecksumRule{Message: "adaptive wishlist metric needs an entry"},
			&AdaptiveWishlistMetricDurationMinutesRangeRule{Min: 16, Max: 120},
		},
	}
}

// AdaptiveWishlistMetricStore keeps adaptive wishlist metrics by code.
type AdaptiveWishlistMetricStore interface {
	Find(code string) (*AdaptiveWishlistMetric, bool)
	Save(item *AdaptiveWishlistMetric)
	Remove(code string) bool
	List() []*AdaptiveWishlistMetric
}

// MemoryAdaptiveWishlistMetricStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveWishlistMetricStore struct {
	Items map[string]*AdaptiveWishlistMetric
	Order []string
}

var _ AdaptiveWishlistMetricStore = (*MemoryAdaptiveWishlistMetricStore)(nil)

func (m *MemoryAdaptiveWishlistMetricStore) Find(code string) (*AdaptiveWishlistMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveWishlistMetricStore) Save(item *AdaptiveWishlistMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveWishlistMetricStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveWishlistMetricStore) List() []*AdaptiveWishlistMetric {
	out := []*AdaptiveWishlistMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveWishlistMetricStore() AdaptiveWishlistMetricStore {
	return &MemoryAdaptiveWishlistMetricStore{Items: map[string]*AdaptiveWishlistMetric{}, Order: []string{}}
}

// CachedAdaptiveWishlistMetricStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveWishlistMetricStore struct {
	Inner  AdaptiveWishlistMetricStore
	Cache  *cache.TTLCache[*AdaptiveWishlistMetric]
	Hits   int
	Misses int
}

var _ AdaptiveWishlistMetricStore = (*CachedAdaptiveWishlistMetricStore)(nil)

func (c *CachedAdaptiveWishlistMetricStore) Find(code string) (*AdaptiveWishlistMetric, bool) {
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

func (c *CachedAdaptiveWishlistMetricStore) Save(item *AdaptiveWishlistMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveWishlistMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveWishlistMetricStore) List() []*AdaptiveWishlistMetric {
	return c.Inner.List()
}

func NewCachedAdaptiveWishlistMetricStore(inner AdaptiveWishlistMetricStore, ttl int, clockValue clock.Clock) AdaptiveWishlistMetricStore {
	return &CachedAdaptiveWishlistMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveWishlistMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveWishlistMetricQuery selects adaptive wishlist metrics. Empty fields match all.
type AdaptiveWishlistMetricQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (a *AdaptiveWishlistMetricQuery) Matches(item *AdaptiveWishlistMetric) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Retries < a.MinRetries {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveWishlistMetricQuery) Apply(items []*AdaptiveWishlistMetric) []*AdaptiveWishlistMetric {
	matched := collections.Filter(items, func(candidate *AdaptiveWishlistMetric) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveWishlistMetrics(store AdaptiveWishlistMetricStore, query *AdaptiveWishlistMetricQuery) []*AdaptiveWishlistMetric {
	return query.Apply(store.List())
}

// AdaptiveWishlistMetricModifier is one step of the adaptive wishlist metric calculation.
type AdaptiveWishlistMetricModifier interface {
	Describe() string
	Adjust(item *AdaptiveWishlistMetric, value float64) float64
}

type CapAdaptiveWishlistMetricAdjuster struct {
	Cap float64
}

var _ AdaptiveWishlistMetricModifier = (*CapAdaptiveWishlistMetricAdjuster)(nil)

func (c *CapAdaptiveWishlistMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveWishlistMetricAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAdaptiveWishlistMetricAdjuster struct {
	Minimum float64
}

var _ AdaptiveWishlistMetricModifier = (*MinimumAdaptiveWishlistMetricAdjuster)(nil)

func (m *MinimumAdaptiveWishlistMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveWishlistMetricAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type AdaptiveWishlistMetricDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveWishlistMetricModifier = (*AdaptiveWishlistMetricDurationMinutesOffsetAdjuster)(nil)

func (a *AdaptiveWishlistMetricDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", a.Weight)
}

func (a *AdaptiveWishlistMetricDurationMinutesOffsetAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	return value + float64(item.DurationMinutes)*a.Weight
}

type RoundingAdaptiveWishlistMetricAdjuster struct {
	Step float64
}

var _ AdaptiveWishlistMetricModifier = (*RoundingAdaptiveWishlistMetricAdjuster)(nil)

func (r *RoundingAdaptiveWishlistMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveWishlistMetricAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleAdaptiveWishlistMetricAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveWishlistMetricModifier = (*TitleAdaptiveWishlistMetricAdjuster)(nil)

func (tawma *TitleAdaptiveWishlistMetricAdjuster) Describe() string {
	return "by title"
}

func (tawma *TitleAdaptiveWishlistMetricAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	factor, ok := tawma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAdaptiveWishlistMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveWishlistMetricModifier = (*FlaggedAdaptiveWishlistMetricAdjuster)(nil)

func (f *FlaggedAdaptiveWishlistMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveWishlistMetricAdjuster) Adjust(item *AdaptiveWishlistMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptiveWishlistMetricEngine runs the adaptive wishlist metric steps in order and keeps a trace of each.
type AdaptiveWishlistMetricEngine struct {
	Steps   []AdaptiveWishlistMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveWishlistMetricEngine) Price(item *AdaptiveWishlistMetric) float64 {
	current := item.AdjustedExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveWishlistMetricEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveWishlistMetricEngine) EvaluateAll(items []*AdaptiveWishlistMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveWishlistMetricEngine(flagsValue *flags.Registry) *AdaptiveWishlistMetricEngine {
	return &AdaptiveWishlistMetricEngine{
		Steps: []AdaptiveWishlistMetricModifier{
			&CapAdaptiveWishlistMetricAdjuster{Cap: 46129.0},
			&MinimumAdaptiveWishlistMetricAdjuster{Minimum: 25.2},
			&AdaptiveWishlistMetricDurationMinutesOffsetAdjuster{Weight: 1.56},
			&RoundingAdaptiveWishlistMetricAdjuster{Step: 0.5},
			&TitleAdaptiveWishlistMetricAdjuster{Factors: map[string]float64{"south": 0.8}},
			&FlaggedAdaptiveWishlistMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-wishlist-metric-scheduled",
				Percent: -4.1,
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 94409.7,
	}
}

// AdaptiveWishlistMetricView how screens and exports show a adaptive wishlist metric.
type AdaptiveWishlistMetricView struct {
	Code                string
	Title               string
	ExternalRef         string
	Checksum            string
	Limit               string
	Retries             string
	DurationMinutesText string
	StatusLabel         string
}

func ToAdaptiveWishlistMetricView(item *AdaptiveWishlistMetric) *AdaptiveWishlistMetricView {
	return &AdaptiveWishlistMetricView{
		Code:                item.Code,
		Title:               item.Title,
		ExternalRef:         item.ExternalRef,
		Checksum:            text.Truncate(item.Checksum, 64),
		Limit:               strconv.Itoa(item.Limit),
		Retries:             strconv.Itoa(item.Retries),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveWishlistMetricViews(items []*AdaptiveWishlistMetric) []*AdaptiveWishlistMetricView {
	views := []*AdaptiveWishlistMetricView{}
	for _, item := range items {
		views = append(views, ToAdaptiveWishlistMetricView(item))
	}
	return views
}

func SumAdaptiveWishlistMetricView(view *AdaptiveWishlistMetricView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedLimit) + float64(parsedRetries) + float64(parsedDurationMinutes), nil
}

// AdaptiveWishlistMetricReport totals of adaptive wishlist metrics by title.
type AdaptiveWishlistMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveWishlistMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveWishlistMetricReport) Render() string {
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

func BuildAdaptiveWishlistMetricReport(title string, items []*AdaptiveWishlistMetric, clockValue clock.Clock) *AdaptiveWishlistMetricReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveWishlistMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveWishlistMetric) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveWishlistMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveWishlistMetricDesk moves adaptive wishlist metrics through their life cycle and keeps a journal of
// what it did.
type AdaptiveWishlistMetricDesk struct {
	Store     AdaptiveWishlistMetricStore
	Validator *AdaptiveWishlistMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveWishlistMetricEngine
}

func (a *AdaptiveWishlistMetricDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveWishlistMetricDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive wishlist metric %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveWishlistMetricStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AdaptiveWishlistMetricDesk) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive wishlist metric %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveWishlistMetricStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AdaptiveWishlistMetricDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive wishlist metric %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveWishlistMetricDesk) ReviewStale(cutoff int) int {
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

func NewAdaptiveWishlistMetricDesk(store AdaptiveWishlistMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *AdaptiveWishlistMetricDesk {
	return &AdaptiveWishlistMetricDesk{
		Store:     store,
		Validator: DefaultAdaptiveWishlistMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveWishlistMetricEngine(flagsValue),
	}
}

// NormalizeAdaptiveWishlistMetricCode puts a adaptive wishlist metric code in its canonical AWM- form.
func NormalizeAdaptiveWishlistMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AWM-") {
		return clean
	}
	return fmt.Sprintf("AWM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AdaptiveWishlistMetricBudgetFit counts how many amounts fit in a budget of 76698.0, in order.
func AdaptiveWishlistMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76698.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
