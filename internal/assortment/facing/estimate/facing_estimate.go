// Package estimate holds the facing estimate records of assortment's facing work, and the rules, stores, and
// calculations around them.
package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingEstimateStatus where a facing estimate is in its life cycle.
type FacingEstimateStatus string

const (
	FacingEstimateStatusDraft     FacingEstimateStatus = "draft"
	FacingEstimateStatusPending   FacingEstimateStatus = "pending"
	FacingEstimateStatusActive    FacingEstimateStatus = "active"
	FacingEstimateStatusSuspended FacingEstimateStatus = "suspended"
	FacingEstimateStatusClosed    FacingEstimateStatus = "closed"
)

// FacingEstimate is one facing estimate, with what the planners need to act on it.
type FacingEstimate struct {
	Code       string
	Label      string
	Reviewer   string
	Tags       []string
	UnitPrice  float64
	Attributes map[string]string
	Status     FacingEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingEstimate) IsTerminal() bool {
	switch f.Status {
	case FacingEstimateStatusClosed:
		return true
	}
	return false
}

func (f *FacingEstimate) CanMoveTo(next FacingEstimateStatus) bool {
	switch f.Status {
	case FacingEstimateStatusDraft:
		return next == FacingEstimateStatusSuspended
	case FacingEstimateStatusPending:
		switch next {
		case FacingEstimateStatusActive, FacingEstimateStatusSuspended:
			return true
		}
		return false
	case FacingEstimateStatusActive:
		return next == FacingEstimateStatusSuspended || next == FacingEstimateStatusClosed
	case FacingEstimateStatusSuspended:
		return next == FacingEstimateStatusClosed
	}
	return false
}

func (f *FacingEstimate) MoveTo(next FacingEstimateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing estimate %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FacingEstimate) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FacingEstimate) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FacingEstimate) MeasuredValue() float64 {
	return f.UnitPrice
}

func (f *FacingEstimate) Copy() *FacingEstimate {
	return &FacingEstimate{
		Code:       f.Code,
		Label:      f.Label,
		Reviewer:   f.Reviewer,
		Tags:       f.Tags,
		UnitPrice:  f.UnitPrice,
		Attributes: f.Attributes,
		Status:     f.Status,
	}
}

func (f *FacingEstimate) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingEstimate starts a facing estimate in status draft.
func NewFacingEstimate(code string, label string) *FacingEstimate {
	return &FacingEstimate{
		Code:       code,
		Label:      label,
		Reviewer:   "",
		Tags:       []string{},
		UnitPrice:  0.0,
		Attributes: map[string]string{},
		Status:     FacingEstimateStatusDraft,
	}
}

// FacingEstimateRule is a rule a facing estimate must pass. Check returns its problems, or none.
type FacingEstimateRule interface {
	Check(item *FacingEstimate) []string
}

type FacingEstimateUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FacingEstimateRule = (*FacingEstimateUnitPriceRangeRule)(nil)

func (f *FacingEstimateUnitPriceRangeRule) Check(item *FacingEstimate) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, f.Max))
	}
	return problems
}

type FacingEstimateTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ FacingEstimateRule = (*FacingEstimateTagsLimitRule)(nil)

func (f *FacingEstimateTagsLimitRule) Check(item *FacingEstimate) []string {
	problems := []string{}
	if len(item.Tags) > f.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), f.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(f.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type FacingEstimateCodeLengthRule struct {
	MaxLength int
}

var _ FacingEstimateRule = (*FacingEstimateCodeLengthRule)(nil)

func (f *FacingEstimateCodeLengthRule) Check(item *FacingEstimate) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingEstimateRequiredReviewerRule struct {
	Message string
}

var _ FacingEstimateRule = (*FacingEstimateRequiredReviewerRule)(nil)

func (f *FacingEstimateRequiredReviewerRule) Check(item *FacingEstimate) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingEstimateValidator runs every rule of a facing estimate.
type FacingEstimateValidator struct {
	Rules []FacingEstimateRule
}

func (f *FacingEstimateValidator) Validate(item *FacingEstimate) []string {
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

func (f *FacingEstimateValidator) RequireValid(item *FacingEstimate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingEstimateValidator) ValidateAll(items []*FacingEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingEstimateValidator() *FacingEstimateValidator {
	return &FacingEstimateValidator{
		Rules: []FacingEstimateRule{
			&FacingEstimateUnitPriceRangeRule{Min: 5.1, Max: 387.2},
			&FacingEstimateTagsLimitRule{MaxCount: 120, Banned: []string{}},
			&FacingEstimateCodeLengthRule{MaxLength: 32},
			&FacingEstimateRequiredReviewerRule{Message: "facing estimate needs this field"},
		},
	}
}

// FacingEstimateStore keeps facing estimates by code.
type FacingEstimateStore interface {
	Find(code string) (*FacingEstimate, bool)
	Save(item *FacingEstimate)
	Remove(code string) bool
	List() []*FacingEstimate
}

// MemoryFacingEstimateStore keeps records in memory, in the order they were first saved.
type MemoryFacingEstimateStore struct {
	Items map[string]*FacingEstimate
	Order []string
}

var _ FacingEstimateStore = (*MemoryFacingEstimateStore)(nil)

func (m *MemoryFacingEstimateStore) Find(code string) (*FacingEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingEstimateStore) Save(item *FacingEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingEstimateStore) Remove(code string) bool {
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

func (m *MemoryFacingEstimateStore) List() []*FacingEstimate {
	out := []*FacingEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingEstimateStore() FacingEstimateStore {
	return &MemoryFacingEstimateStore{Items: map[string]*FacingEstimate{}, Order: []string{}}
}

// CachedFacingEstimateStore serves reads from a short-lived cache in front of another store.
type CachedFacingEstimateStore struct {
	Inner  FacingEstimateStore
	Cache  *cache.TTLCache[*FacingEstimate]
	Hits   int
	Misses int
}

var _ FacingEstimateStore = (*CachedFacingEstimateStore)(nil)

func (c *CachedFacingEstimateStore) Find(code string) (*FacingEstimate, bool) {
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

func (c *CachedFacingEstimateStore) Save(item *FacingEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingEstimateStore) List() []*FacingEstimate {
	return c.Inner.List()
}

func NewCachedFacingEstimateStore(inner FacingEstimateStore, ttl int, clockValue clock.Clock) FacingEstimateStore {
	return &CachedFacingEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingEstimateQuery selects facing estimates. Empty fields match all.
type FacingEstimateQuery struct {
	Label        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *FacingEstimateQuery) Matches(item *FacingEstimate) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.UnitPrice < f.MinUnitPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingEstimateQuery) Apply(items []*FacingEstimate) []*FacingEstimate {
	matched := collections.Filter(items, func(candidate *FacingEstimate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingEstimates(store FacingEstimateStore, query *FacingEstimateQuery) []*FacingEstimate {
	return query.Apply(store.List())
}

// FacingEstimateAdjuster is one step of the facing estimate calculation.
type FacingEstimateAdjuster interface {
	Describe() string
	Adjust(item *FacingEstimate, value float64) float64
}

type LabelFacingEstimateAdjuster struct {
	Factors map[string]float64
}

var _ FacingEstimateAdjuster = (*LabelFacingEstimateAdjuster)(nil)

func (l *LabelFacingEstimateAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFacingEstimateAdjuster) Adjust(item *FacingEstimate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentFacingEstimateAdjuster struct {
	Percent float64
}

var _ FacingEstimateAdjuster = (*PercentFacingEstimateAdjuster)(nil)

func (p *PercentFacingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingEstimateAdjuster) Adjust(item *FacingEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFacingEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingEstimateAdjuster = (*FlaggedFacingEstimateAdjuster)(nil)

func (f *FlaggedFacingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingEstimateAdjuster) Adjust(item *FacingEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFacingEstimateAdjuster struct {
	Step float64
}

var _ FacingEstimateAdjuster = (*RoundingFacingEstimateAdjuster)(nil)

func (r *RoundingFacingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingEstimateAdjuster) Adjust(item *FacingEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FacingEstimateUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ FacingEstimateAdjuster = (*FacingEstimateUnitPriceOffsetAdjuster)(nil)

func (f *FacingEstimateUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", f.Weight)
}

func (f *FacingEstimateUnitPriceOffsetAdjuster) Adjust(item *FacingEstimate, value float64) float64 {
	return value + item.UnitPrice*f.Weight
}

// FacingEstimateEngine runs the facing estimate steps in order and keeps a trace of each.
type FacingEstimateEngine struct {
	Steps   []FacingEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingEstimateEngine) Run(item *FacingEstimate) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingEstimateEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingEstimateEngine) EvaluateAll(items []*FacingEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFacingEstimateEngine(flagsValue *flags.Registry) *FacingEstimateEngine {
	return &FacingEstimateEngine{
		Steps: []FacingEstimateAdjuster{
			&LabelFacingEstimateAdjuster{Factors: map[string]float64{"west": 1.0, "online": 0.88}},
			&PercentFacingEstimateAdjuster{Percent: -7.2},
			&FlaggedFacingEstimateAdjuster{Flags: flagsValue, Flag: "facing-estimate-batched", Percent: -5.0},
			&RoundingFacingEstimateAdjuster{Step: 0.1},
			&FacingEstimateUnitPriceOffsetAdjuster{Weight: 0.42},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 56242.8,
	}
}

// FacingEstimateView how screens and exports show a facing estimate.
type FacingEstimateView struct {
	CodeText     string
	Label        string
	ReviewerText string
	UnitPrice    string
	StatusLabel  string
}

func ToFacingEstimateView(item *FacingEstimate) *FacingEstimateView {
	return &FacingEstimateView{
		CodeText:     item.Code,
		Label:        item.Label,
		ReviewerText: item.Reviewer,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingEstimateViews(items []*FacingEstimate) []*FacingEstimateView {
	views := []*FacingEstimateView{}
	for _, item := range items {
		views = append(views, ToFacingEstimateView(item))
	}
	return views
}

func SumFacingEstimateView(view *FacingEstimateView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// FacingEstimateService moves facing estimates through their life cycle and keeps a journal of what it did.
type FacingEstimateService struct {
	Store     FacingEstimateStore
	Validator *FacingEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingEstimateEngine
}

func (f *FacingEstimateService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingEstimateService) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing estimate %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingEstimateStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *FacingEstimateService) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing estimate %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingEstimateStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *FacingEstimateService) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing estimate %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingEstimateService) ReviewStale(cutoff int) int {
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

func NewFacingEstimateService(store FacingEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingEstimateService {
	return &FacingEstimateService{
		Store:     store,
		Validator: DefaultFacingEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingEstimateEngine(flagsValue),
	}
}

func FacingEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func FacingEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.02
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFacingEstimate runs the default retry policy against a probe that succeeds late.
func ProbeFacingEstimate() int {
	policy := retry.DefaultPolicy("facing-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
