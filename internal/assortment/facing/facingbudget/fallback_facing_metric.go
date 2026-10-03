package facingbudget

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

// FallbackFacingMetricStatus where a fallback facing metric is in its life cycle.
type FallbackFacingMetricStatus string

const (
	FallbackFacingMetricStatusCreated   FallbackFacingMetricStatus = "created"
	FallbackFacingMetricStatusValidated FallbackFacingMetricStatus = "validated"
	FallbackFacingMetricStatusPublished FallbackFacingMetricStatus = "published"
	FallbackFacingMetricStatusRetired   FallbackFacingMetricStatus = "retired"
)

// FallbackFacingMetric is one fallback facing metric, with what the planners need to act on it.
type FallbackFacingMetric struct {
	Code       string
	Label      string
	Rate       float64
	SKU        string
	StartsAt   int
	Attempts   int
	FloorValue float64
	Sequence   int
	Version    int
	Status     FallbackFacingMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackFacingMetric) IsTerminal() bool {
	switch f.Status {
	case FallbackFacingMetricStatusRetired:
		return true
	}
	return false
}

func (f *FallbackFacingMetric) CanMoveTo(next FallbackFacingMetricStatus) bool {
	switch f.Status {
	case FallbackFacingMetricStatusCreated:
		switch next {
		case FallbackFacingMetricStatusPublished, FallbackFacingMetricStatusRetired:
			return true
		}
		return false
	case FallbackFacingMetricStatusValidated:
		return next == FallbackFacingMetricStatusPublished
	case FallbackFacingMetricStatusPublished:
		return next == FallbackFacingMetricStatusRetired
	}
	return false
}

func (f *FallbackFacingMetric) MoveTo(next FallbackFacingMetricStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback facing metric %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	f.Version += 1
	return nil
}

func (f *FallbackFacingMetric) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FallbackFacingMetric) NetValue() float64 {
	return math.Round((float64(f.Attempts)+f.Rate)*100) / 100
}

func (f *FallbackFacingMetric) Copy() *FallbackFacingMetric {
	return &FallbackFacingMetric{
		Code:       f.Code,
		Label:      f.Label,
		Rate:       f.Rate,
		SKU:        f.SKU,
		StartsAt:   f.StartsAt,
		Attempts:   f.Attempts,
		FloorValue: f.FloorValue,
		Sequence:   f.Sequence,
		Version:    f.Version,
		Status:     f.Status,
	}
}

func (f *FallbackFacingMetric) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackFacingMetric starts a fallback facing metric in status created.
func NewFallbackFacingMetric(code string, label string) *FallbackFacingMetric {
	return &FallbackFacingMetric{
		Code:       code,
		Label:      label,
		Rate:       0.0,
		SKU:        "",
		StartsAt:   0,
		Attempts:   0,
		FloorValue: 0.0,
		Sequence:   0,
		Version:    0,
		Status:     FallbackFacingMetricStatusCreated,
	}
}

// FallbackFacingMetricRule is a rule a fallback facing metric must pass. Check returns its problems, or none.
type FallbackFacingMetricRule interface {
	Check(item *FallbackFacingMetric) []string
}

type FallbackFacingMetricLabelLengthRule struct {
	MaxLength int
}

var _ FallbackFacingMetricRule = (*FallbackFacingMetricLabelLengthRule)(nil)

func (f *FallbackFacingMetricLabelLengthRule) Check(item *FallbackFacingMetric) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackFacingMetricRequiredSKURule struct {
	Message string
}

var _ FallbackFacingMetricRule = (*FallbackFacingMetricRequiredSKURule)(nil)

func (f *FallbackFacingMetricRequiredSKURule) Check(item *FallbackFacingMetric) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackFacingMetricRequiredLabelRule struct {
	Message string
}

var _ FallbackFacingMetricRule = (*FallbackFacingMetricRequiredLabelRule)(nil)

func (f *FallbackFacingMetricRequiredLabelRule) Check(item *FallbackFacingMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackFacingMetricAllowedSKURule struct {
	Allowed []string
}

var _ FallbackFacingMetricRule = (*FallbackFacingMetricAllowedSKURule)(nil)

func (f *FallbackFacingMetricAllowedSKURule) Check(item *FallbackFacingMetric) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is missing", item.SKU)}
	}
	return []string{}
}

type FallbackFacingMetricRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackFacingMetricRule = (*FallbackFacingMetricRateRangeRule)(nil)

func (f *FallbackFacingMetricRateRangeRule) Check(item *FallbackFacingMetric) []string {
	value := item.Rate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackFacingMetricValidator runs every rule of a fallback facing metric.
type FallbackFacingMetricValidator struct {
	Rules []FallbackFacingMetricRule
}

func (f *FallbackFacingMetricValidator) Validate(item *FallbackFacingMetric) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackFacingMetricValidator) RequireValid(item *FallbackFacingMetric) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackFacingMetricValidator) ValidateAll(items []*FallbackFacingMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackFacingMetricValidator() *FallbackFacingMetricValidator {
	return &FallbackFacingMetricValidator{
		Rules: []FallbackFacingMetricRule{
			&FallbackFacingMetricLabelLengthRule{MaxLength: 64},
			&FallbackFacingMetricRequiredSKURule{Message: "fallback facing metric needs this field"},
			&FallbackFacingMetricRequiredLabelRule{Message: "fallback facing metric needs an entry"},
			&FallbackFacingMetricAllowedSKURule{Allowed: []string{"manual"}},
			&FallbackFacingMetricRateRangeRule{Min: 0.5, Max: 663.9},
		},
	}
}

// FallbackFacingMetricStore keeps fallback facing metrics by code.
type FallbackFacingMetricStore interface {
	Find(code string) (*FallbackFacingMetric, bool)
	Save(item *FallbackFacingMetric)
	Remove(code string) bool
	List() []*FallbackFacingMetric
}

// MemoryFallbackFacingMetricStore keeps records in memory, in the order they were first saved.
type MemoryFallbackFacingMetricStore struct {
	Items map[string]*FallbackFacingMetric
	Order []string
}

var _ FallbackFacingMetricStore = (*MemoryFallbackFacingMetricStore)(nil)

func (m *MemoryFallbackFacingMetricStore) Find(code string) (*FallbackFacingMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackFacingMetricStore) Save(item *FallbackFacingMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackFacingMetricStore) Remove(code string) bool {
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

func (m *MemoryFallbackFacingMetricStore) List() []*FallbackFacingMetric {
	out := []*FallbackFacingMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackFacingMetricStore() FallbackFacingMetricStore {
	return &MemoryFallbackFacingMetricStore{Items: map[string]*FallbackFacingMetric{}, Order: []string{}}
}

// CachedFallbackFacingMetricStore serves reads from a short-lived cache in front of another store.
type CachedFallbackFacingMetricStore struct {
	Inner  FallbackFacingMetricStore
	Cache  *cache.TTLCache[*FallbackFacingMetric]
	Hits   int
	Misses int
}

var _ FallbackFacingMetricStore = (*CachedFallbackFacingMetricStore)(nil)

func (c *CachedFallbackFacingMetricStore) Find(code string) (*FallbackFacingMetric, bool) {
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

func (c *CachedFallbackFacingMetricStore) Save(item *FallbackFacingMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackFacingMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackFacingMetricStore) List() []*FallbackFacingMetric {
	return c.Inner.List()
}

func NewCachedFallbackFacingMetricStore(inner FallbackFacingMetricStore, ttl int, clockValue clock.Clock) FallbackFacingMetricStore {
	return &CachedFallbackFacingMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackFacingMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackFacingMetricQuery selects fallback facing metrics. Empty fields match all.
type FallbackFacingMetricQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (f *FallbackFacingMetricQuery) Matches(item *FallbackFacingMetric) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Attempts < f.MinAttempts {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackFacingMetricQuery) Apply(items []*FallbackFacingMetric) []*FallbackFacingMetric {
	matched := collections.Filter(items, func(candidate *FallbackFacingMetric) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackFacingMetrics(store FallbackFacingMetricStore, query *FallbackFacingMetricQuery) []*FallbackFacingMetric {
	return query.Apply(store.List())
}

// FallbackFacingMetricFactor is one step of the fallback facing metric calculation.
type FallbackFacingMetricFactor interface {
	Describe() string
	Adjust(item *FallbackFacingMetric, value float64) float64
}

type MinimumFallbackFacingMetricAdjuster struct {
	Minimum float64
}

var _ FallbackFacingMetricFactor = (*MinimumFallbackFacingMetricAdjuster)(nil)

func (m *MinimumFallbackFacingMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackFacingMetricAdjuster) Adjust(item *FallbackFacingMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentFallbackFacingMetricAdjuster struct {
	Percent float64
}

var _ FallbackFacingMetricFactor = (*PercentFallbackFacingMetricAdjuster)(nil)

func (p *PercentFallbackFacingMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackFacingMetricAdjuster) Adjust(item *FallbackFacingMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapFallbackFacingMetricAdjuster struct {
	Cap float64
}

var _ FallbackFacingMetricFactor = (*CapFallbackFacingMetricAdjuster)(nil)

func (c *CapFallbackFacingMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackFacingMetricAdjuster) Adjust(item *FallbackFacingMetric, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFallbackFacingMetricAdjuster struct {
	Step float64
}

var _ FallbackFacingMetricFactor = (*RoundingFallbackFacingMetricAdjuster)(nil)

func (r *RoundingFallbackFacingMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackFacingMetricAdjuster) Adjust(item *FallbackFacingMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FallbackFacingMetricStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ FallbackFacingMetricFactor = (*FallbackFacingMetricStartsAtOffsetAdjuster)(nil)

func (f *FallbackFacingMetricStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", f.Weight)
}

func (f *FallbackFacingMetricStartsAtOffsetAdjuster) Adjust(item *FallbackFacingMetric, value float64) float64 {
	return value + float64(item.StartsAt)*f.Weight
}

// FallbackFacingMetricEngine runs the fallback facing metric steps in order and keeps a trace of each.
type FallbackFacingMetricEngine struct {
	Steps   []FallbackFacingMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackFacingMetricEngine) Price(item *FallbackFacingMetric) float64 {
	current := item.NetValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackFacingMetricEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackFacingMetricEngine) EvaluateAll(items []*FallbackFacingMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackFacingMetricEngine() *FallbackFacingMetricEngine {
	return &FallbackFacingMetricEngine{
		Steps: []FallbackFacingMetricFactor{
			&MinimumFallbackFacingMetricAdjuster{Minimum: 14.1},
			&PercentFallbackFacingMetricAdjuster{Percent: -16.7},
			&CapFallbackFacingMetricAdjuster{Cap: 21489.0},
			&RoundingFallbackFacingMetricAdjuster{Step: 0.1},
			&FallbackFacingMetricStartsAtOffsetAdjuster{Weight: 0.95},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 70492.6,
	}
}

// FallbackFacingMetricView how screens and exports show a fallback facing metric.
type FallbackFacingMetricView struct {
	Code         string
	Label        string
	RateText     string
	SKU          string
	StartsAtText string
	AttemptsText string
	FloorValue   string
	SequenceText string
	Version      string
	StatusLabel  string
}

func ToFallbackFacingMetricView(item *FallbackFacingMetric) *FallbackFacingMetricView {
	return &FallbackFacingMetricView{
		Code:         item.Code,
		Label:        item.Label,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		SKU:          text.Truncate(item.SKU, 80),
		StartsAtText: strconv.Itoa(item.StartsAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		SequenceText: strconv.Itoa(item.Sequence),
		Version:      strconv.Itoa(item.Version),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackFacingMetricViews(items []*FallbackFacingMetric) []*FallbackFacingMetricView {
	views := []*FallbackFacingMetricView{}
	for _, item := range items {
		views = append(views, ToFallbackFacingMetricView(item))
	}
	return views
}

func SumFallbackFacingMetricView(view *FallbackFacingMetricView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedRate + float64(parsedStartsAt) + float64(parsedAttempts), nil
}

// FallbackFacingMetricReport totals of fallback facing metrics by label.
type FallbackFacingMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackFacingMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackFacingMetricReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackFacingMetricReport(title string, items []*FallbackFacingMetric, clockValue clock.Clock) *FallbackFacingMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &FallbackFacingMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackFacingMetricDesk moves fallback facing metrics through their life cycle and keeps a journal of what
// it did.
type FallbackFacingMetricDesk struct {
	Store     FallbackFacingMetricStore
	Validator *FallbackFacingMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackFacingMetricEngine
}

func (f *FallbackFacingMetricDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackFacingMetricDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback facing metric %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackFacingMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FallbackFacingMetricDesk) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback facing metric %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackFacingMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FallbackFacingMetricDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback facing metric %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackFacingMetricDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackFacingMetricDesk(store FallbackFacingMetricStore, clockValue clock.Clock) *FallbackFacingMetricDesk {
	return &FallbackFacingMetricDesk{
		Store:     store,
		Validator: DefaultFallbackFacingMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackFacingMetricEngine(),
	}
}

// ProbeFallbackFacingMetric runs the default retry policy against a probe that succeeds late.
func ProbeFallbackFacingMetric() int {
	policy := retry.DefaultPolicy("fallback-facing-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackFacingMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func FallbackFacingMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FallbackFacingMetricBudgetFit counts how many amounts fit in a budget of 78355.0, in order.
func FallbackFacingMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78355.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
