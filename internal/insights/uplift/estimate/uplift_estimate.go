// Package estimate holds the uplift estimate records of insights's uplift work, and the rules, stores, and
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

// UpliftEstimateStatus where a uplift estimate is in its life cycle.
type UpliftEstimateStatus string

const (
	UpliftEstimateStatusIdle     UpliftEstimateStatus = "idle"
	UpliftEstimateStatusWarming  UpliftEstimateStatus = "warming"
	UpliftEstimateStatusReady    UpliftEstimateStatus = "ready"
	UpliftEstimateStatusDraining UpliftEstimateStatus = "draining"
	UpliftEstimateStatusStopped  UpliftEstimateStatus = "stopped"
)

// UpliftEstimate is a uplift estimate. Its code is unique within a tenant.
type UpliftEstimate struct {
	Code            string
	Label           string
	Segment         string
	Limit           int
	DiscountRate    float64
	Cost            float64
	ExternalRef     string
	Aisle           string
	DurationMinutes int
	Locale          string
	Brand           string
	Status          UpliftEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftEstimate) IsTerminal() bool {
	switch u.Status {
	case UpliftEstimateStatusStopped:
		return true
	}
	return false
}

func (u *UpliftEstimate) CanMoveTo(next UpliftEstimateStatus) bool {
	switch u.Status {
	case UpliftEstimateStatusIdle:
		return next == UpliftEstimateStatusReady
	case UpliftEstimateStatusWarming:
		switch next {
		case UpliftEstimateStatusReady:
			return true
		}
		return false
	case UpliftEstimateStatusReady:
		switch next {
		case UpliftEstimateStatusDraining, UpliftEstimateStatusStopped:
			return true
		}
		return false
	case UpliftEstimateStatusDraining:
		return next == UpliftEstimateStatusStopped
	}
	return false
}

func (u *UpliftEstimate) MoveTo(next UpliftEstimateStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift estimate %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", u.Code, u.Label)
}

func (u *UpliftEstimate) ProjectedValue() float64 {
	return math.Round(u.DiscountRate*float64(u.Limit)*100) / 100
}

func (u *UpliftEstimate) Copy() *UpliftEstimate {
	return &UpliftEstimate{
		Code:            u.Code,
		Label:           u.Label,
		Segment:         u.Segment,
		Limit:           u.Limit,
		DiscountRate:    u.DiscountRate,
		Cost:            u.Cost,
		ExternalRef:     u.ExternalRef,
		Aisle:           u.Aisle,
		DurationMinutes: u.DurationMinutes,
		Locale:          u.Locale,
		Brand:           u.Brand,
		Status:          u.Status,
	}
}

func (u *UpliftEstimate) GroupKey() string {
	return text.Normalize(u.Segment)
}

// NewUpliftEstimate starts a uplift estimate in status idle.
func NewUpliftEstimate(code string, label string) *UpliftEstimate {
	return &UpliftEstimate{
		Code:            code,
		Label:           label,
		Segment:         "",
		Limit:           0,
		DiscountRate:    0.0,
		Cost:            0.0,
		ExternalRef:     "",
		Aisle:           "",
		DurationMinutes: 0,
		Locale:          "",
		Brand:           "",
		Status:          UpliftEstimateStatusIdle,
	}
}

// UpliftEstimateRule is a rule a uplift estimate must pass. Check returns its problems, or none.
type UpliftEstimateRule interface {
	Check(item *UpliftEstimate) []string
}

type UpliftEstimateAllowedSegmentRule struct {
	Allowed []string
}

var _ UpliftEstimateRule = (*UpliftEstimateAllowedSegmentRule)(nil)

func (u *UpliftEstimateAllowedSegmentRule) Check(item *UpliftEstimate) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is expired", item.Segment)}
	}
	return []string{}
}

type UpliftEstimateRequiredSegmentRule struct {
	Message string
}

var _ UpliftEstimateRule = (*UpliftEstimateRequiredSegmentRule)(nil)

func (u *UpliftEstimateRequiredSegmentRule) Check(item *UpliftEstimate) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftEstimateExternalRefLengthRule struct {
	MaxLength int
}

var _ UpliftEstimateRule = (*UpliftEstimateExternalRefLengthRule)(nil)

func (u *UpliftEstimateExternalRefLengthRule) Check(item *UpliftEstimate) []string {
	size := len(item.ExternalRef)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftEstimateLabelLengthRule struct {
	MaxLength int
}

var _ UpliftEstimateRule = (*UpliftEstimateLabelLengthRule)(nil)

func (u *UpliftEstimateLabelLengthRule) Check(item *UpliftEstimate) []string {
	size := len(item.Label)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftEstimateValidator runs every rule of a uplift estimate.
type UpliftEstimateValidator struct {
	Rules []UpliftEstimateRule
}

func (u *UpliftEstimateValidator) Validate(item *UpliftEstimate) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftEstimateValidator) RequireValid(item *UpliftEstimate) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftEstimateValidator) ValidateAll(items []*UpliftEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftEstimateValidator() *UpliftEstimateValidator {
	return &UpliftEstimateValidator{
		Rules: []UpliftEstimateRule{
			&UpliftEstimateAllowedSegmentRule{Allowed: []string{"fallback"}},
			&UpliftEstimateRequiredSegmentRule{Message: "uplift estimate needs an entry"},
			&UpliftEstimateExternalRefLengthRule{MaxLength: 16},
			&UpliftEstimateLabelLengthRule{MaxLength: 16},
		},
	}
}

// UpliftEstimateStore keeps uplift estimates by code.
type UpliftEstimateStore interface {
	Find(code string) (*UpliftEstimate, bool)
	Save(item *UpliftEstimate)
	Remove(code string) bool
	List() []*UpliftEstimate
}

// MemoryUpliftEstimateStore keeps records in memory, in the order they were first saved.
type MemoryUpliftEstimateStore struct {
	Items map[string]*UpliftEstimate
	Order []string
}

var _ UpliftEstimateStore = (*MemoryUpliftEstimateStore)(nil)

func (m *MemoryUpliftEstimateStore) Find(code string) (*UpliftEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftEstimateStore) Save(item *UpliftEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftEstimateStore) Remove(code string) bool {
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

func (m *MemoryUpliftEstimateStore) List() []*UpliftEstimate {
	out := []*UpliftEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftEstimateStore() UpliftEstimateStore {
	return &MemoryUpliftEstimateStore{Items: map[string]*UpliftEstimate{}, Order: []string{}}
}

// CachedUpliftEstimateStore serves reads from a short-lived cache in front of another store.
type CachedUpliftEstimateStore struct {
	Inner  UpliftEstimateStore
	Cache  *cache.TTLCache[*UpliftEstimate]
	Hits   int
	Misses int
}

var _ UpliftEstimateStore = (*CachedUpliftEstimateStore)(nil)

func (c *CachedUpliftEstimateStore) Find(code string) (*UpliftEstimate, bool) {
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

func (c *CachedUpliftEstimateStore) Save(item *UpliftEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftEstimateStore) List() []*UpliftEstimate {
	return c.Inner.List()
}

func NewCachedUpliftEstimateStore(inner UpliftEstimateStore, ttl int, clockValue clock.Clock) UpliftEstimateStore {
	return &CachedUpliftEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftEstimateQuery selects uplift estimates. Empty fields match all.
type UpliftEstimateQuery struct {
	Segment            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (u *UpliftEstimateQuery) Matches(item *UpliftEstimate) bool {
	if u.Segment != "" && text.Normalize(item.Segment) != text.Normalize(u.Segment) {
		return false
	}
	if item.DurationMinutes < u.MinDurationMinutes {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftEstimateQuery) Apply(items []*UpliftEstimate) []*UpliftEstimate {
	matched := collections.Filter(items, func(candidate *UpliftEstimate) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftEstimates(store UpliftEstimateStore, query *UpliftEstimateQuery) []*UpliftEstimate {
	return query.Apply(store.List())
}

// UpliftEstimateStep is one step of the uplift estimate calculation.
type UpliftEstimateStep interface {
	Describe() string
	Adjust(item *UpliftEstimate, value float64) float64
}

type SegmentUpliftEstimateAdjuster struct {
	Factors map[string]float64
}

var _ UpliftEstimateStep = (*SegmentUpliftEstimateAdjuster)(nil)

func (s *SegmentUpliftEstimateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentUpliftEstimateAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type UpliftEstimateCostOffsetAdjuster struct {
	Weight float64
}

var _ UpliftEstimateStep = (*UpliftEstimateCostOffsetAdjuster)(nil)

func (u *UpliftEstimateCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", u.Weight)
}

func (u *UpliftEstimateCostOffsetAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	return value + item.Cost*u.Weight
}

type RoundingUpliftEstimateAdjuster struct {
	Step float64
}

var _ UpliftEstimateStep = (*RoundingUpliftEstimateAdjuster)(nil)

func (r *RoundingUpliftEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftEstimateAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumUpliftEstimateAdjuster struct {
	Minimum float64
}

var _ UpliftEstimateStep = (*MinimumUpliftEstimateAdjuster)(nil)

func (m *MinimumUpliftEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftEstimateAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedUpliftEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftEstimateStep = (*FlaggedUpliftEstimateAdjuster)(nil)

func (f *FlaggedUpliftEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftEstimateAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredUpliftEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftEstimateStep = (*TieredUpliftEstimateAdjuster)(nil)

func (tuea *TieredUpliftEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuea.Bounds))
}

func (tuea *TieredUpliftEstimateAdjuster) Adjust(item *UpliftEstimate, value float64) float64 {
	for index := range len(tuea.Bounds) {
		if value <= tuea.Bounds[index] && index < len(tuea.Rates) {
			return value * tuea.Rates[index]
		}
	}
	return value
}

// UpliftEstimateEngine runs the uplift estimate steps in order and keeps a trace of each.
type UpliftEstimateEngine struct {
	Steps   []UpliftEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftEstimateEngine) Run(item *UpliftEstimate) float64 {
	current := item.ProjectedValue()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftEstimateEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftEstimateEngine) EvaluateAll(items []*UpliftEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftEstimateEngine(flagsValue *flags.Registry) *UpliftEstimateEngine {
	return &UpliftEstimateEngine{
		Steps: []UpliftEstimateStep{
			&SegmentUpliftEstimateAdjuster{Factors: map[string]float64{"retail": 0.98}},
			&UpliftEstimateCostOffsetAdjuster{Weight: 1.33},
			&RoundingUpliftEstimateAdjuster{Step: 0.1},
			&MinimumUpliftEstimateAdjuster{Minimum: 4.3},
			&FlaggedUpliftEstimateAdjuster{Flags: flagsValue, Flag: "uplift-estimate-primary", Percent: -7.3},
			&TieredUpliftEstimateAdjuster{
				Bounds: []float64{592.0, 4336.0, 7171.0, 7897.0},
				Rates:  []float64{0.89, 0.84, 0.94, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 13213.2,
	}
}

// UpliftEstimateView how screens and exports show a uplift estimate.
type UpliftEstimateView struct {
	CodeText            string
	LabelText           string
	SegmentText         string
	Limit               string
	DiscountRate        string
	CostText            string
	ExternalRefText     string
	Aisle               string
	DurationMinutesText string
	Locale              string
	Brand               string
	StatusLabel         string
}

func ToUpliftEstimateView(item *UpliftEstimate) *UpliftEstimateView {
	return &UpliftEstimateView{
		CodeText:            text.Truncate(item.Code, 120),
		LabelText:           text.Truncate(item.Label, 120),
		SegmentText:         item.Segment,
		Limit:               strconv.Itoa(item.Limit),
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		CostText:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ExternalRefText:     item.ExternalRef,
		Aisle:               item.Aisle,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Locale:              item.Locale,
		Brand:               item.Brand,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftEstimateViews(items []*UpliftEstimate) []*UpliftEstimateView {
	views := []*UpliftEstimateView{}
	for _, item := range items {
		views = append(views, ToUpliftEstimateView(item))
	}
	return views
}

func SumUpliftEstimateView(view *UpliftEstimateView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedLimit) + parsedDiscountRate + parsedCost, nil
}

// UpliftEstimateService moves uplift estimates through their life cycle and keeps a journal of what it did.
type UpliftEstimateService struct {
	Store     UpliftEstimateStore
	Validator *UpliftEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftEstimateEngine
}

func (u *UpliftEstimateService) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftEstimateService) Submit(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift estimate %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftEstimateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (u *UpliftEstimateService) Close(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift estimate %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftEstimateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (u *UpliftEstimateService) Evaluate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift estimate %v not found", code)
	}
	result := u.Engine.Run(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftEstimateService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftEstimateService(store UpliftEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftEstimateService {
	return &UpliftEstimateService{
		Store:     store,
		Validator: DefaultUpliftEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftEstimateEngine(flagsValue),
	}
}

func MergeUpliftEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeUpliftEstimate runs the default retry policy against a probe that succeeds late.
func ProbeUpliftEstimate() int {
	policy := retry.DefaultPolicy("uplift-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// UpliftEstimateBudgetFit counts how many amounts fit in a budget of 77364.0, in order.
func UpliftEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77364.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
