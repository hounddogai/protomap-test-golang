package runthreshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunTemplateStatus where a forecast run template is in its life cycle.
type ForecastRunTemplateStatus string

const (
	ForecastRunTemplateStatusIdle     ForecastRunTemplateStatus = "idle"
	ForecastRunTemplateStatusWarming  ForecastRunTemplateStatus = "warming"
	ForecastRunTemplateStatusReady    ForecastRunTemplateStatus = "ready"
	ForecastRunTemplateStatusDraining ForecastRunTemplateStatus = "draining"
	ForecastRunTemplateStatusStopped  ForecastRunTemplateStatus = "stopped"
)

// ForecastRunTemplate is a forecast run template as the forecast run team keeps it.
type ForecastRunTemplate struct {
	Code      string
	Name      string
	Ceiling   float64
	Title     string
	Score     float64
	Retries   int
	ShelfCode string
	Ratio     float64
	Timezone  string
	StartsAt  int
	Status    ForecastRunTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunTemplate) IsTerminal() bool {
	switch f.Status {
	case ForecastRunTemplateStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunTemplate) CanMoveTo(next ForecastRunTemplateStatus) bool {
	switch f.Status {
	case ForecastRunTemplateStatusIdle:
		switch next {
		case ForecastRunTemplateStatusWarming, ForecastRunTemplateStatusReady:
			return true
		}
		return false
	case ForecastRunTemplateStatusWarming:
		return next == ForecastRunTemplateStatusReady || next == ForecastRunTemplateStatusStopped
	case ForecastRunTemplateStatusReady:
		switch next {
		case ForecastRunTemplateStatusDraining:
			return true
		}
		return false
	case ForecastRunTemplateStatusDraining:
		return next == ForecastRunTemplateStatusStopped
	}
	return false
}

func (f *ForecastRunTemplate) MoveTo(next ForecastRunTemplateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run template %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *ForecastRunTemplate) AdjustedValue() float64 {
	return math.Round((f.Ceiling-f.Ratio)*100) / 100
}

func (f *ForecastRunTemplate) Copy() *ForecastRunTemplate {
	return &ForecastRunTemplate{
		Code:      f.Code,
		Name:      f.Name,
		Ceiling:   f.Ceiling,
		Title:     f.Title,
		Score:     f.Score,
		Retries:   f.Retries,
		ShelfCode: f.ShelfCode,
		Ratio:     f.Ratio,
		Timezone:  f.Timezone,
		StartsAt:  f.StartsAt,
		Status:    f.Status,
	}
}

func (f *ForecastRunTemplate) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunTemplate starts a forecast run template in status idle.
func NewForecastRunTemplate(code string, name string) *ForecastRunTemplate {
	return &ForecastRunTemplate{
		Code:      code,
		Name:      name,
		Ceiling:   0.0,
		Title:     "",
		Score:     0.0,
		Retries:   0,
		ShelfCode: "",
		Ratio:     0.0,
		Timezone:  "",
		StartsAt:  0,
		Status:    ForecastRunTemplateStatusIdle,
	}
}

// ForecastRunTemplateRule is a rule a forecast run template must pass. Check returns its problems, or none.
type ForecastRunTemplateRule interface {
	Check(item *ForecastRunTemplate) []string
}

type ForecastRunTemplateRequiredShelfCodeRule struct {
	Message string
}

var _ ForecastRunTemplateRule = (*ForecastRunTemplateRequiredShelfCodeRule)(nil)

func (f *ForecastRunTemplateRequiredShelfCodeRule) Check(item *ForecastRunTemplate) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunTemplateRequiredTitleRule struct {
	Message string
}

var _ ForecastRunTemplateRule = (*ForecastRunTemplateRequiredTitleRule)(nil)

func (f *ForecastRunTemplateRequiredTitleRule) Check(item *ForecastRunTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunTemplateRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunTemplateRule = (*ForecastRunTemplateRatioRangeRule)(nil)

func (f *ForecastRunTemplateRatioRangeRule) Check(item *ForecastRunTemplate) []string {
	value := item.Ratio
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, f.Max))
	}
	return problems
}

// ForecastRunTemplateValidator runs every rule of a forecast run template.
type ForecastRunTemplateValidator struct {
	Rules []ForecastRunTemplateRule
}

func (f *ForecastRunTemplateValidator) Validate(item *ForecastRunTemplate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunTemplateValidator) RequireValid(item *ForecastRunTemplate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunTemplateValidator) ValidateAll(items []*ForecastRunTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunTemplateValidator() *ForecastRunTemplateValidator {
	return &ForecastRunTemplateValidator{
		Rules: []ForecastRunTemplateRule{
			&ForecastRunTemplateRequiredShelfCodeRule{Message: "forecast run template needs a value"},
			&ForecastRunTemplateRequiredTitleRule{Message: "forecast run template needs a value"},
			&ForecastRunTemplateRatioRangeRule{Min: 2.2, Max: 86.5},
		},
	}
}

// ForecastRunTemplateStore keeps forecast run templates by code.
type ForecastRunTemplateStore interface {
	Find(code string) (*ForecastRunTemplate, bool)
	Save(item *ForecastRunTemplate)
	Remove(code string) bool
	List() []*ForecastRunTemplate
}

// MemoryForecastRunTemplateStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunTemplateStore struct {
	Items map[string]*ForecastRunTemplate
	Order []string
}

var _ ForecastRunTemplateStore = (*MemoryForecastRunTemplateStore)(nil)

func (m *MemoryForecastRunTemplateStore) Find(code string) (*ForecastRunTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunTemplateStore) Save(item *ForecastRunTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunTemplateStore) Remove(code string) bool {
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

func (m *MemoryForecastRunTemplateStore) List() []*ForecastRunTemplate {
	out := []*ForecastRunTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunTemplateStore() ForecastRunTemplateStore {
	return &MemoryForecastRunTemplateStore{Items: map[string]*ForecastRunTemplate{}, Order: []string{}}
}

// CachedForecastRunTemplateStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunTemplateStore struct {
	Inner  ForecastRunTemplateStore
	Cache  *cache.TTLCache[*ForecastRunTemplate]
	Hits   int
	Misses int
}

var _ ForecastRunTemplateStore = (*CachedForecastRunTemplateStore)(nil)

func (c *CachedForecastRunTemplateStore) Find(code string) (*ForecastRunTemplate, bool) {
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

func (c *CachedForecastRunTemplateStore) Save(item *ForecastRunTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunTemplateStore) List() []*ForecastRunTemplate {
	return c.Inner.List()
}

func NewCachedForecastRunTemplateStore(inner ForecastRunTemplateStore, ttl int, clockValue clock.Clock) ForecastRunTemplateStore {
	return &CachedForecastRunTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunTemplateQuery selects forecast run templates. Empty fields match all.
type ForecastRunTemplateQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunTemplateQuery) Matches(item *ForecastRunTemplate) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.StartsAt < f.MinStartsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunTemplateQuery) Apply(items []*ForecastRunTemplate) []*ForecastRunTemplate {
	matched := collections.Filter(items, func(candidate *ForecastRunTemplate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunTemplates(store ForecastRunTemplateStore, query *ForecastRunTemplateQuery) []*ForecastRunTemplate {
	return query.Apply(store.List())
}

// ForecastRunTemplateStep is one step of the forecast run template calculation.
type ForecastRunTemplateStep interface {
	Describe() string
	Adjust(item *ForecastRunTemplate, value float64) float64
}

type FlaggedForecastRunTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunTemplateStep = (*FlaggedForecastRunTemplateAdjuster)(nil)

func (f *FlaggedForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunTemplateAdjuster) Adjust(item *ForecastRunTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentForecastRunTemplateAdjuster struct {
	Percent float64
}

var _ ForecastRunTemplateStep = (*PercentForecastRunTemplateAdjuster)(nil)

func (p *PercentForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunTemplateAdjuster) Adjust(item *ForecastRunTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameForecastRunTemplateAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunTemplateStep = (*NameForecastRunTemplateAdjuster)(nil)

func (n *NameForecastRunTemplateAdjuster) Describe() string {
	return "by name"
}

func (n *NameForecastRunTemplateAdjuster) Adjust(item *ForecastRunTemplate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredForecastRunTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunTemplateStep = (*TieredForecastRunTemplateAdjuster)(nil)

func (tfrta *TieredForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrta.Bounds))
}

func (tfrta *TieredForecastRunTemplateAdjuster) Adjust(item *ForecastRunTemplate, value float64) float64 {
	for index := range len(tfrta.Bounds) {
		if value <= tfrta.Bounds[index] && index < len(tfrta.Rates) {
			return value * tfrta.Rates[index]
		}
	}
	return value
}

// ForecastRunTemplateEngine runs the forecast run template steps in order and keeps a trace of each.
type ForecastRunTemplateEngine struct {
	Steps   []ForecastRunTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunTemplateEngine) Compute(item *ForecastRunTemplate) float64 {
	current := item.AdjustedValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *ForecastRunTemplateEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunTemplateEngine) EvaluateAll(items []*ForecastRunTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultForecastRunTemplateEngine(flagsValue *flags.Registry) *ForecastRunTemplateEngine {
	return &ForecastRunTemplateEngine{
		Steps: []ForecastRunTemplateStep{
			&FlaggedForecastRunTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-template-weighted",
				Percent: -2.6,
			},
			&PercentForecastRunTemplateAdjuster{Percent: -19.0},
			&NameForecastRunTemplateAdjuster{
				Factors: map[string]float64{"central": 1.31, "south": 1.34, "north": 0.89},
			},
			&TieredForecastRunTemplateAdjuster{
				Bounds: []float64{4902.0, 6180.0, 8389.0, 8622.0},
				Rates:  []float64{0.89, 0.85, 1.2, 0.81},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 57264.5,
	}
}

// ForecastRunTemplateView how screens and exports show a forecast run template.
type ForecastRunTemplateView struct {
	Code          string
	Name          string
	Ceiling       string
	TitleText     string
	Score         string
	RetriesText   string
	ShelfCodeText string
	Ratio         string
	Timezone      string
	StartsAt      string
	StatusLabel   string
}

func ToForecastRunTemplateView(item *ForecastRunTemplate) *ForecastRunTemplateView {
	return &ForecastRunTemplateView{
		Code:          text.Truncate(item.Code, 40),
		Name:          item.Name,
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		TitleText:     item.Title,
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		RetriesText:   strconv.Itoa(item.Retries),
		ShelfCodeText: item.ShelfCode,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Timezone:      text.Truncate(item.Timezone, 64),
		StartsAt:      strconv.Itoa(item.StartsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunTemplateViews(items []*ForecastRunTemplate) []*ForecastRunTemplateView {
	views := []*ForecastRunTemplateView{}
	for _, item := range items {
		views = append(views, ToForecastRunTemplateView(item))
	}
	return views
}

func SumForecastRunTemplateView(view *ForecastRunTemplateView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedCeiling + parsedScore + float64(parsedRetries), nil
}

// ForecastRunTemplateReport totals of forecast run templates by name.
type ForecastRunTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunTemplateReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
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

func BuildForecastRunTemplateReport(title string, items []*ForecastRunTemplate, clockValue clock.Clock) *ForecastRunTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ForecastRunTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunTemplateService moves forecast run templates through their life cycle and keeps a journal of
// what it did.
type ForecastRunTemplateService struct {
	Store     ForecastRunTemplateStore
	Validator *ForecastRunTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunTemplateEngine
}

func (f *ForecastRunTemplateService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunTemplateService) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run template %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunTemplateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *ForecastRunTemplateService) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run template %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunTemplateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *ForecastRunTemplateService) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run template %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunTemplateService) Sweep(cutoff int) int {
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

func NewForecastRunTemplateService(store ForecastRunTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ForecastRunTemplateService {
	return &ForecastRunTemplateService{
		Store:     store,
		Validator: DefaultForecastRunTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunTemplateEngine(flagsValue),
	}
}

func MergeForecastRunTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeForecastRunTemplate runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunTemplate() int {
	policy := retry.DefaultPolicy("forecast-run-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
