package slot

import (
	"fmt"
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

// AllocationMetricStatus where a allocation metric is in its life cycle.
type AllocationMetricStatus string

const (
	AllocationMetricStatusCreated   AllocationMetricStatus = "created"
	AllocationMetricStatusValidated AllocationMetricStatus = "validated"
	AllocationMetricStatusPublished AllocationMetricStatus = "published"
	AllocationMetricStatusRetired   AllocationMetricStatus = "retired"
)

// AllocationMetric is a allocation metric as the allocation team keeps it.
type AllocationMetric struct {
	Code         string
	Label        string
	SKU          string
	Segment      string
	Approved     bool
	ReorderPoint int
	Status       AllocationMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationMetric) IsTerminal() bool {
	switch a.Status {
	case AllocationMetricStatusRetired:
		return true
	}
	return false
}

func (a *AllocationMetric) CanMoveTo(next AllocationMetricStatus) bool {
	switch a.Status {
	case AllocationMetricStatusCreated:
		return next == AllocationMetricStatusValidated || next == AllocationMetricStatusRetired
	case AllocationMetricStatusValidated:
		switch next {
		case AllocationMetricStatusPublished, AllocationMetricStatusRetired:
			return true
		}
		return false
	case AllocationMetricStatusPublished:
		switch next {
		case AllocationMetricStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationMetric) MoveTo(next AllocationMetricStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation metric %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationMetric) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "allocation metric", a.Code)
}

func (a *AllocationMetric) MeasuredValue() float64 {
	return float64(a.ReorderPoint)
}

func (a *AllocationMetric) Copy() *AllocationMetric {
	return &AllocationMetric{
		Code:         a.Code,
		Label:        a.Label,
		SKU:          a.SKU,
		Segment:      a.Segment,
		Approved:     a.Approved,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AllocationMetric) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAllocationMetric starts a allocation metric in status created.
func NewAllocationMetric(code string, label string) *AllocationMetric {
	return &AllocationMetric{
		Code:         code,
		Label:        label,
		SKU:          "",
		Segment:      "",
		Approved:     false,
		ReorderPoint: 0,
		Status:       AllocationMetricStatusCreated,
	}
}

// AllocationMetricRule is a rule a allocation metric must pass. Check returns its problems, or none.
type AllocationMetricRule interface {
	Check(item *AllocationMetric) []string
}

type AllocationMetricRequiredCodeRule struct {
	Message string
}

var _ AllocationMetricRule = (*AllocationMetricRequiredCodeRule)(nil)

func (a *AllocationMetricRequiredCodeRule) Check(item *AllocationMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationMetricAllowedSKURule struct {
	Allowed []string
}

var _ AllocationMetricRule = (*AllocationMetricAllowedSKURule)(nil)

func (a *AllocationMetricAllowedSKURule) Check(item *AllocationMetric) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is not allowed", item.SKU)}
	}
	return []string{}
}

type AllocationMetricRequiredLabelRule struct {
	Message string
}

var _ AllocationMetricRule = (*AllocationMetricRequiredLabelRule)(nil)

func (a *AllocationMetricRequiredLabelRule) Check(item *AllocationMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationMetricReorderPointRangeRule struct {
	Min int
	Max int
}

var _ AllocationMetricRule = (*AllocationMetricReorderPointRangeRule)(nil)

func (a *AllocationMetricReorderPointRangeRule) Check(item *AllocationMetric) []string {
	value := item.ReorderPoint
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationMetricRequiredSegmentRule struct {
	Message string
}

var _ AllocationMetricRule = (*AllocationMetricRequiredSegmentRule)(nil)

func (a *AllocationMetricRequiredSegmentRule) Check(item *AllocationMetric) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationMetricValidator runs every rule of a allocation metric.
type AllocationMetricValidator struct {
	Rules []AllocationMetricRule
}

func (a *AllocationMetricValidator) Validate(item *AllocationMetric) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationMetricValidator) RequireValid(item *AllocationMetric) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationMetricValidator) ValidateAll(items []*AllocationMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationMetricValidator() *AllocationMetricValidator {
	return &AllocationMetricValidator{
		Rules: []AllocationMetricRule{
			&AllocationMetricRequiredCodeRule{Message: "allocation metric needs an entry"},
			&AllocationMetricAllowedSKURule{Allowed: []string{"global", "adaptive"}},
			&AllocationMetricRequiredLabelRule{Message: "allocation metric needs this field"},
			&AllocationMetricReorderPointRangeRule{Min: 16, Max: 80},
			&AllocationMetricRequiredSegmentRule{Message: "allocation metric needs an entry"},
		},
	}
}

// AllocationMetricStore keeps allocation metrics by code.
type AllocationMetricStore interface {
	Find(code string) (*AllocationMetric, bool)
	Save(item *AllocationMetric)
	Remove(code string) bool
	List() []*AllocationMetric
}

// MemoryAllocationMetricStore keeps records in memory, in the order they were first saved.
type MemoryAllocationMetricStore struct {
	Items map[string]*AllocationMetric
	Order []string
}

var _ AllocationMetricStore = (*MemoryAllocationMetricStore)(nil)

func (m *MemoryAllocationMetricStore) Find(code string) (*AllocationMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationMetricStore) Save(item *AllocationMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationMetricStore) Remove(code string) bool {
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

func (m *MemoryAllocationMetricStore) List() []*AllocationMetric {
	out := []*AllocationMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationMetricStore() AllocationMetricStore {
	return &MemoryAllocationMetricStore{Items: map[string]*AllocationMetric{}, Order: []string{}}
}

// CachedAllocationMetricStore serves reads from a short-lived cache in front of another store.
type CachedAllocationMetricStore struct {
	Inner  AllocationMetricStore
	Cache  *cache.TTLCache[*AllocationMetric]
	Hits   int
	Misses int
}

var _ AllocationMetricStore = (*CachedAllocationMetricStore)(nil)

func (c *CachedAllocationMetricStore) Find(code string) (*AllocationMetric, bool) {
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

func (c *CachedAllocationMetricStore) Save(item *AllocationMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationMetricStore) List() []*AllocationMetric {
	return c.Inner.List()
}

func NewCachedAllocationMetricStore(inner AllocationMetricStore, ttl int, clockValue clock.Clock) AllocationMetricStore {
	return &CachedAllocationMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationMetricQuery selects allocation metrics. Empty fields match all.
type AllocationMetricQuery struct {
	Segment         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (a *AllocationMetricQuery) Matches(item *AllocationMetric) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.ReorderPoint < a.MinReorderPoint {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationMetricQuery) Apply(items []*AllocationMetric) []*AllocationMetric {
	matched := collections.Filter(items, func(candidate *AllocationMetric) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationMetrics(store AllocationMetricStore, query *AllocationMetricQuery) []*AllocationMetric {
	return query.Apply(store.List())
}

// AllocationMetricModifier is one step of the allocation metric calculation.
type AllocationMetricModifier interface {
	Describe() string
	Adjust(item *AllocationMetric, value float64) float64
}

type FlaggedAllocationMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationMetricModifier = (*FlaggedAllocationMetricAdjuster)(nil)

func (f *FlaggedAllocationMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationMetricAdjuster) Adjust(item *AllocationMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapAllocationMetricAdjuster struct {
	Cap float64
}

var _ AllocationMetricModifier = (*CapAllocationMetricAdjuster)(nil)

func (c *CapAllocationMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationMetricAdjuster) Adjust(item *AllocationMetric, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAllocationMetricAdjuster struct {
	Minimum float64
}

var _ AllocationMetricModifier = (*MinimumAllocationMetricAdjuster)(nil)

func (m *MinimumAllocationMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationMetricAdjuster) Adjust(item *AllocationMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAllocationMetricAdjuster struct {
	Percent float64
}

var _ AllocationMetricModifier = (*PercentAllocationMetricAdjuster)(nil)

func (p *PercentAllocationMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationMetricAdjuster) Adjust(item *AllocationMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentAllocationMetricAdjuster struct {
	Factors map[string]float64
}

var _ AllocationMetricModifier = (*SegmentAllocationMetricAdjuster)(nil)

func (s *SegmentAllocationMetricAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAllocationMetricAdjuster) Adjust(item *AllocationMetric, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationMetricEngine runs the allocation metric steps in order and keeps a trace of each.
type AllocationMetricEngine struct {
	Steps   []AllocationMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationMetricEngine) Run(item *AllocationMetric) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationMetricEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationMetricEngine) EvaluateAll(items []*AllocationMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAllocationMetricEngine(flagsValue *flags.Registry) *AllocationMetricEngine {
	return &AllocationMetricEngine{
		Steps: []AllocationMetricModifier{
			&FlaggedAllocationMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-metric-rolling",
				Percent: -9.6,
			},
			&CapAllocationMetricAdjuster{Cap: 4416.0},
			&MinimumAllocationMetricAdjuster{Minimum: 33.0},
			&PercentAllocationMetricAdjuster{Percent: 21.6},
			&SegmentAllocationMetricAdjuster{Factors: map[string]float64{"west": 0.84, "retail": 1.03}},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 23882.0,
	}
}

// AllocationMetricView how screens and exports show a allocation metric.
type AllocationMetricView struct {
	CodeText         string
	LabelText        string
	SKU              string
	SegmentText      string
	Approved         string
	ReorderPointText string
	StatusLabel      string
}

func ToAllocationMetricView(item *AllocationMetric) *AllocationMetricView {
	return &AllocationMetricView{
		CodeText:         item.Code,
		LabelText:        item.Label,
		SKU:              item.SKU,
		SegmentText:      item.Segment,
		Approved:         fmt.Sprintf("%v", item.Approved),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationMetricViews(items []*AllocationMetric) []*AllocationMetricView {
	views := []*AllocationMetricView{}
	for _, item := range items {
		views = append(views, ToAllocationMetricView(item))
	}
	return views
}

func SumAllocationMetricView(view *AllocationMetricView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedReorderPoint), nil
}

// AllocationMetricDesk moves allocation metrics through their life cycle and keeps a journal of what it did.
type AllocationMetricDesk struct {
	Store     AllocationMetricStore
	Validator *AllocationMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationMetricEngine
}

func (a *AllocationMetricDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationMetricDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation metric %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (a *AllocationMetricDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation metric %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (a *AllocationMetricDesk) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation metric %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationMetricDesk) Scan(cutoff int) int {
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

func NewAllocationMetricDesk(store AllocationMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *AllocationMetricDesk {
	return &AllocationMetricDesk{
		Store:     store,
		Validator: DefaultAllocationMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationMetricEngine(flagsValue),
	}
}

// ProbeAllocationMetric runs the default retry policy against a probe that succeeds late.
func ProbeAllocationMetric() int {
	policy := retry.DefaultPolicy("allocation-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAllocationMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyAllocationMetric names the band a allocation metric score falls in.
func ClassifyAllocationMetric(score float64) string {
	if score < 57.6 {
		return "ok"
	}
	if score < 84.0 {
		return "watch"
	}
	return "critical"
}
