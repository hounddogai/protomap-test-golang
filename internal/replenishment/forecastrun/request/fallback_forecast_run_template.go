package request

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackForecastRunTemplateStatus where a fallback forecast run template is in its life cycle.
type FallbackForecastRunTemplateStatus string

const (
	FallbackForecastRunTemplateStatusProposed  FallbackForecastRunTemplateStatus = "proposed"
	FallbackForecastRunTemplateStatusApproved  FallbackForecastRunTemplateStatus = "approved"
	FallbackForecastRunTemplateStatusRejected  FallbackForecastRunTemplateStatus = "rejected"
	FallbackForecastRunTemplateStatusWithdrawn FallbackForecastRunTemplateStatus = "withdrawn"
)

// FallbackForecastRunTemplate is a fallback forecast run template. Its code is unique within a tenant.
type FallbackForecastRunTemplate struct {
	Code    string
	Title   string
	Rate    float64
	Score   float64
	Budget  float64
	Segment string
	Brand   string
	Region  string
	Status  FallbackForecastRunTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackForecastRunTemplate) IsTerminal() bool {
	switch f.Status {
	case FallbackForecastRunTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackForecastRunTemplate) CanMoveTo(next FallbackForecastRunTemplateStatus) bool {
	switch f.Status {
	case FallbackForecastRunTemplateStatusProposed:
		switch next {
		case FallbackForecastRunTemplateStatusRejected:
			return true
		}
		return false
	case FallbackForecastRunTemplateStatusApproved:
		return next == FallbackForecastRunTemplateStatusRejected || next == FallbackForecastRunTemplateStatusWithdrawn
	case FallbackForecastRunTemplateStatusRejected:
		switch next {
		case FallbackForecastRunTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackForecastRunTemplate) MoveTo(next FallbackForecastRunTemplateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback forecast run template %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackForecastRunTemplate) Label() string {
	return fmt.Sprintf("%v %v", "fallback forecast run template", f.Code)
}

func (f *FallbackForecastRunTemplate) EffectiveValue() float64 {
	return math.Round(f.Score*f.Rate*100) / 100
}

func (f *FallbackForecastRunTemplate) Copy() *FallbackForecastRunTemplate {
	return &FallbackForecastRunTemplate{
		Code:    f.Code,
		Title:   f.Title,
		Rate:    f.Rate,
		Score:   f.Score,
		Budget:  f.Budget,
		Segment: f.Segment,
		Brand:   f.Brand,
		Region:  f.Region,
		Status:  f.Status,
	}
}

func (f *FallbackForecastRunTemplate) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackForecastRunTemplate starts a fallback forecast run template in status proposed.
func NewFallbackForecastRunTemplate(code string, title string) *FallbackForecastRunTemplate {
	return &FallbackForecastRunTemplate{
		Code:    code,
		Title:   title,
		Rate:    0.0,
		Score:   0.0,
		Budget:  0.0,
		Segment: "",
		Brand:   "",
		Region:  "",
		Status:  FallbackForecastRunTemplateStatusProposed,
	}
}

// FallbackForecastRunTemplateRule is a rule a fallback forecast run template must pass. Check returns its
// problems, or none.
type FallbackForecastRunTemplateRule interface {
	Check(item *FallbackForecastRunTemplate) []string
}

type FallbackForecastRunTemplateCodePrefixRule struct {
	Prefix string
}

var _ FallbackForecastRunTemplateRule = (*FallbackForecastRunTemplateCodePrefixRule)(nil)

func (f *FallbackForecastRunTemplateCodePrefixRule) Check(item *FallbackForecastRunTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackForecastRunTemplateAllowedBrandRule struct {
	Allowed []string
}

var _ FallbackForecastRunTemplateRule = (*FallbackForecastRunTemplateAllowedBrandRule)(nil)

func (f *FallbackForecastRunTemplateAllowedBrandRule) Check(item *FallbackForecastRunTemplate) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is expired", item.Brand)}
	}
	return []string{}
}

type FallbackForecastRunTemplateRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackForecastRunTemplateRule = (*FallbackForecastRunTemplateRateRangeRule)(nil)

func (f *FallbackForecastRunTemplateRateRangeRule) Check(item *FallbackForecastRunTemplate) []string {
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

type FallbackForecastRunTemplateBrandLengthRule struct {
	MaxLength int
}

var _ FallbackForecastRunTemplateRule = (*FallbackForecastRunTemplateBrandLengthRule)(nil)

func (f *FallbackForecastRunTemplateBrandLengthRule) Check(item *FallbackForecastRunTemplate) []string {
	size := len(item.Brand)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackForecastRunTemplateValidator runs every rule of a fallback forecast run template.
type FallbackForecastRunTemplateValidator struct {
	Rules []FallbackForecastRunTemplateRule
}

func (f *FallbackForecastRunTemplateValidator) Validate(item *FallbackForecastRunTemplate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackForecastRunTemplateValidator) RequireValid(item *FallbackForecastRunTemplate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackForecastRunTemplateValidator) ValidateAll(items []*FallbackForecastRunTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackForecastRunTemplateValidator() *FallbackForecastRunTemplateValidator {
	return &FallbackForecastRunTemplateValidator{
		Rules: []FallbackForecastRunTemplateRule{
			&FallbackForecastRunTemplateCodePrefixRule{Prefix: "OPS"},
			&FallbackForecastRunTemplateAllowedBrandRule{Allowed: []string{"rolling"}},
			&FallbackForecastRunTemplateRateRangeRule{Min: 3.5, Max: 4532.3},
			&FallbackForecastRunTemplateBrandLengthRule{MaxLength: 80},
		},
	}
}

// FallbackForecastRunTemplateStore keeps fallback forecast run templates by code.
type FallbackForecastRunTemplateStore interface {
	Find(code string) (*FallbackForecastRunTemplate, bool)
	Save(item *FallbackForecastRunTemplate)
	Remove(code string) bool
	List() []*FallbackForecastRunTemplate
}

// MemoryFallbackForecastRunTemplateStore keeps records in memory, in the order they were first saved.
type MemoryFallbackForecastRunTemplateStore struct {
	Items map[string]*FallbackForecastRunTemplate
	Order []string
}

var _ FallbackForecastRunTemplateStore = (*MemoryFallbackForecastRunTemplateStore)(nil)

func (m *MemoryFallbackForecastRunTemplateStore) Find(code string) (*FallbackForecastRunTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackForecastRunTemplateStore) Save(item *FallbackForecastRunTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackForecastRunTemplateStore) Remove(code string) bool {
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

func (m *MemoryFallbackForecastRunTemplateStore) List() []*FallbackForecastRunTemplate {
	out := []*FallbackForecastRunTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackForecastRunTemplateStore() FallbackForecastRunTemplateStore {
	return &MemoryFallbackForecastRunTemplateStore{
		Items: map[string]*FallbackForecastRunTemplate{},
		Order: []string{},
	}
}

// CachedFallbackForecastRunTemplateStore serves reads from a short-lived cache in front of another store.
type CachedFallbackForecastRunTemplateStore struct {
	Inner  FallbackForecastRunTemplateStore
	Cache  *cache.TTLCache[*FallbackForecastRunTemplate]
	Hits   int
	Misses int
}

var _ FallbackForecastRunTemplateStore = (*CachedFallbackForecastRunTemplateStore)(nil)

func (c *CachedFallbackForecastRunTemplateStore) Find(code string) (*FallbackForecastRunTemplate, bool) {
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

func (c *CachedFallbackForecastRunTemplateStore) Save(item *FallbackForecastRunTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackForecastRunTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackForecastRunTemplateStore) List() []*FallbackForecastRunTemplate {
	return c.Inner.List()
}

func NewCachedFallbackForecastRunTemplateStore(inner FallbackForecastRunTemplateStore, ttl int, clockValue clock.Clock) FallbackForecastRunTemplateStore {
	return &CachedFallbackForecastRunTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackForecastRunTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackForecastRunTemplateQuery selects fallback forecast run templates. Empty fields match all.
type FallbackForecastRunTemplateQuery struct {
	Segment  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (f *FallbackForecastRunTemplateQuery) Matches(item *FallbackForecastRunTemplate) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Rate < f.MinRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackForecastRunTemplateQuery) Apply(items []*FallbackForecastRunTemplate) []*FallbackForecastRunTemplate {
	matched := collections.Filter(items, func(candidate *FallbackForecastRunTemplate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackForecastRunTemplates(store FallbackForecastRunTemplateStore, query *FallbackForecastRunTemplateQuery) []*FallbackForecastRunTemplate {
	return query.Apply(store.List())
}

// FallbackForecastRunTemplateStep is one step of the fallback forecast run template calculation.
type FallbackForecastRunTemplateStep interface {
	Describe() string
	Adjust(item *FallbackForecastRunTemplate, value float64) float64
}

type RoundingFallbackForecastRunTemplateAdjuster struct {
	Step float64
}

var _ FallbackForecastRunTemplateStep = (*RoundingFallbackForecastRunTemplateAdjuster)(nil)

func (r *RoundingFallbackForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackForecastRunTemplateAdjuster) Adjust(item *FallbackForecastRunTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFallbackForecastRunTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackForecastRunTemplateStep = (*FlaggedFallbackForecastRunTemplateAdjuster)(nil)

func (f *FlaggedFallbackForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackForecastRunTemplateAdjuster) Adjust(item *FallbackForecastRunTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FallbackForecastRunTemplateRateOffsetAdjuster struct {
	Weight float64
}

var _ FallbackForecastRunTemplateStep = (*FallbackForecastRunTemplateRateOffsetAdjuster)(nil)

func (f *FallbackForecastRunTemplateRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", f.Weight)
}

func (f *FallbackForecastRunTemplateRateOffsetAdjuster) Adjust(item *FallbackForecastRunTemplate, value float64) float64 {
	return value + item.Rate*f.Weight
}

type PercentFallbackForecastRunTemplateAdjuster struct {
	Percent float64
}

var _ FallbackForecastRunTemplateStep = (*PercentFallbackForecastRunTemplateAdjuster)(nil)

func (p *PercentFallbackForecastRunTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackForecastRunTemplateAdjuster) Adjust(item *FallbackForecastRunTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackForecastRunTemplateEngine runs the fallback forecast run template steps in order and keeps a trace
// of each.
type FallbackForecastRunTemplateEngine struct {
	Steps   []FallbackForecastRunTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackForecastRunTemplateEngine) Price(item *FallbackForecastRunTemplate) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackForecastRunTemplateEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackForecastRunTemplateEngine) EvaluateAll(items []*FallbackForecastRunTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackForecastRunTemplateEngine(flagsValue *flags.Registry) *FallbackForecastRunTemplateEngine {
	return &FallbackForecastRunTemplateEngine{
		Steps: []FallbackForecastRunTemplateStep{
			&RoundingFallbackForecastRunTemplateAdjuster{Step: 0.05},
			&FlaggedFallbackForecastRunTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-forecast-run-template-weighted",
				Percent: 0.2,
			},
			&FallbackForecastRunTemplateRateOffsetAdjuster{Weight: 1.87},
			&PercentFallbackForecastRunTemplateAdjuster{Percent: -17.8},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 24410.4,
	}
}

// FallbackForecastRunTemplateView how screens and exports show a fallback forecast run template.
type FallbackForecastRunTemplateView struct {
	Code        string
	Title       string
	RateText    string
	ScoreText   string
	Budget      string
	Segment     string
	Brand       string
	Region      string
	StatusLabel string
}

func ToFallbackForecastRunTemplateView(item *FallbackForecastRunTemplate) *FallbackForecastRunTemplateView {
	return &FallbackForecastRunTemplateView{
		Code:        item.Code,
		Title:       item.Title,
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Segment:     item.Segment,
		Brand:       item.Brand,
		Region:      item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackForecastRunTemplateViews(items []*FallbackForecastRunTemplate) []*FallbackForecastRunTemplateView {
	views := []*FallbackForecastRunTemplateView{}
	for _, item := range items {
		views = append(views, ToFallbackForecastRunTemplateView(item))
	}
	return views
}

func SumFallbackForecastRunTemplateView(view *FallbackForecastRunTemplateView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedRate + parsedScore + parsedBudget, nil
}

// FallbackForecastRunTemplateCoordinator moves fallback forecast run templates through their life cycle and
// keeps a journal of what it did.
type FallbackForecastRunTemplateCoordinator struct {
	Store     FallbackForecastRunTemplateStore
	Validator *FallbackForecastRunTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackForecastRunTemplateEngine
}

func (f *FallbackForecastRunTemplateCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackForecastRunTemplateCoordinator) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback forecast run template %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackForecastRunTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FallbackForecastRunTemplateCoordinator) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback forecast run template %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackForecastRunTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FallbackForecastRunTemplateCoordinator) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback forecast run template %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackForecastRunTemplateCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFallbackForecastRunTemplateCoordinator(store FallbackForecastRunTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackForecastRunTemplateCoordinator {
	return &FallbackForecastRunTemplateCoordinator{
		Store:     store,
		Validator: DefaultFallbackForecastRunTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackForecastRunTemplateEngine(flagsValue),
	}
}

func MergeFallbackForecastRunTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyFallbackForecastRunTemplate names the band a fallback forecast run template score falls in.
func ClassifyFallbackForecastRunTemplate(score float64) string {
	if score < 63.5 {
		return "critical"
	}
	if score < 74.2 {
		return "watch"
	}
	if score < 95.3 {
		return "medium"
	}
	return "ok"
}
