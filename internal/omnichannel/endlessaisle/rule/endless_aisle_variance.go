package rule

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleVarianceStatus where a endless aisle variance is in its life cycle.
type EndlessAisleVarianceStatus string

const (
	EndlessAisleVarianceStatusIdle     EndlessAisleVarianceStatus = "idle"
	EndlessAisleVarianceStatusWarming  EndlessAisleVarianceStatus = "warming"
	EndlessAisleVarianceStatusReady    EndlessAisleVarianceStatus = "ready"
	EndlessAisleVarianceStatusDraining EndlessAisleVarianceStatus = "draining"
	EndlessAisleVarianceStatusStopped  EndlessAisleVarianceStatus = "stopped"
)

// EndlessAisleVariance is one endless aisle variance, with what the planners need to act on it.
type EndlessAisleVariance struct {
	Code         string
	Name         string
	Score        float64
	LeadTimeDays int
	Source       string
	Margin       float64
	Discount     float64
	StartsAt     int
	ContactEmail string
	ListPrice    float64
	Status       EndlessAisleVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleVariance) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleVarianceStatusStopped:
		return true
	}
	return false
}

func (e *EndlessAisleVariance) CanMoveTo(next EndlessAisleVarianceStatus) bool {
	switch e.Status {
	case EndlessAisleVarianceStatusIdle:
		switch next {
		case EndlessAisleVarianceStatusWarming, EndlessAisleVarianceStatusStopped:
			return true
		}
		return false
	case EndlessAisleVarianceStatusWarming:
		switch next {
		case EndlessAisleVarianceStatusDraining:
			return true
		}
		return false
	case EndlessAisleVarianceStatusReady:
		return next == EndlessAisleVarianceStatusDraining || next == EndlessAisleVarianceStatusStopped
	case EndlessAisleVarianceStatusDraining:
		return next == EndlessAisleVarianceStatusStopped
	}
	return false
}

func (e *EndlessAisleVariance) MoveTo(next EndlessAisleVarianceStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle variance %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.StartsAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleVariance) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle variance", e.Code)
}

func (e *EndlessAisleVariance) ProjectedExposure() float64 {
	return math.Round((float64(e.LeadTimeDays)-e.ListPrice)*100) / 100
}

func (e *EndlessAisleVariance) Copy() *EndlessAisleVariance {
	return &EndlessAisleVariance{
		Code:         e.Code,
		Name:         e.Name,
		Score:        e.Score,
		LeadTimeDays: e.LeadTimeDays,
		Source:       e.Source,
		Margin:       e.Margin,
		Discount:     e.Discount,
		StartsAt:     e.StartsAt,
		ContactEmail: e.ContactEmail,
		ListPrice:    e.ListPrice,
		Status:       e.Status,
	}
}

func (e *EndlessAisleVariance) GroupKey() string {
	return text.Normalize(e.Source)
}

// NewEndlessAisleVariance starts a endless aisle variance in status idle.
func NewEndlessAisleVariance(code string, name string) *EndlessAisleVariance {
	return &EndlessAisleVariance{
		Code:         code,
		Name:         name,
		Score:        0.0,
		LeadTimeDays: 0,
		Source:       "",
		Margin:       0.0,
		Discount:     0.0,
		StartsAt:     0,
		ContactEmail: "",
		ListPrice:    0.0,
		Status:       EndlessAisleVarianceStatusIdle,
	}
}

// EndlessAisleVarianceRule is a rule a endless aisle variance must pass. Check returns its problems, or none.
type EndlessAisleVarianceRule interface {
	Check(item *EndlessAisleVariance) []string
}

type EndlessAisleVarianceRequiredContactEmailRule struct {
	Message string
}

var _ EndlessAisleVarianceRule = (*EndlessAisleVarianceRequiredContactEmailRule)(nil)

func (e *EndlessAisleVarianceRequiredContactEmailRule) Check(item *EndlessAisleVariance) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleVarianceRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleVarianceRule = (*EndlessAisleVarianceRequiredCodeRule)(nil)

func (e *EndlessAisleVarianceRequiredCodeRule) Check(item *EndlessAisleVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleVarianceSourceLengthRule struct {
	MaxLength int
}

var _ EndlessAisleVarianceRule = (*EndlessAisleVarianceSourceLengthRule)(nil)

func (e *EndlessAisleVarianceSourceLengthRule) Check(item *EndlessAisleVariance) []string {
	size := len(item.Source)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleVarianceContactEmailLengthRule struct {
	MaxLength int
}

var _ EndlessAisleVarianceRule = (*EndlessAisleVarianceContactEmailLengthRule)(nil)

func (e *EndlessAisleVarianceContactEmailLengthRule) Check(item *EndlessAisleVariance) []string {
	size := len(item.ContactEmail)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleVarianceCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleVarianceRule = (*EndlessAisleVarianceCodePrefixRule)(nil)

func (e *EndlessAisleVarianceCodePrefixRule) Check(item *EndlessAisleVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

// EndlessAisleVarianceValidator runs every rule of a endless aisle variance.
type EndlessAisleVarianceValidator struct {
	Rules []EndlessAisleVarianceRule
}

func (e *EndlessAisleVarianceValidator) Validate(item *EndlessAisleVariance) []string {
	problems := []string{}
	for _, ruleValue := range e.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleVarianceValidator) RequireValid(item *EndlessAisleVariance) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleVarianceValidator) ValidateAll(items []*EndlessAisleVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleVarianceValidator() *EndlessAisleVarianceValidator {
	return &EndlessAisleVarianceValidator{
		Rules: []EndlessAisleVarianceRule{
			&EndlessAisleVarianceRequiredContactEmailRule{Message: "endless aisle variance needs a value"},
			&EndlessAisleVarianceRequiredCodeRule{Message: "endless aisle variance needs this field"},
			&EndlessAisleVarianceSourceLengthRule{MaxLength: 255},
			&EndlessAisleVarianceContactEmailLengthRule{MaxLength: 3600},
			&EndlessAisleVarianceCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// EndlessAisleVarianceStore keeps endless aisle variances by code.
type EndlessAisleVarianceStore interface {
	Find(code string) (*EndlessAisleVariance, bool)
	Save(item *EndlessAisleVariance)
	Remove(code string) bool
	List() []*EndlessAisleVariance
}

// MemoryEndlessAisleVarianceStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleVarianceStore struct {
	Items map[string]*EndlessAisleVariance
	Order []string
}

var _ EndlessAisleVarianceStore = (*MemoryEndlessAisleVarianceStore)(nil)

func (m *MemoryEndlessAisleVarianceStore) Find(code string) (*EndlessAisleVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleVarianceStore) Save(item *EndlessAisleVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleVarianceStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleVarianceStore) List() []*EndlessAisleVariance {
	out := []*EndlessAisleVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleVarianceStore() EndlessAisleVarianceStore {
	return &MemoryEndlessAisleVarianceStore{Items: map[string]*EndlessAisleVariance{}, Order: []string{}}
}

// CachedEndlessAisleVarianceStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleVarianceStore struct {
	Inner  EndlessAisleVarianceStore
	Cache  *cache.TTLCache[*EndlessAisleVariance]
	Hits   int
	Misses int
}

var _ EndlessAisleVarianceStore = (*CachedEndlessAisleVarianceStore)(nil)

func (c *CachedEndlessAisleVarianceStore) Find(code string) (*EndlessAisleVariance, bool) {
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

func (c *CachedEndlessAisleVarianceStore) Save(item *EndlessAisleVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleVarianceStore) List() []*EndlessAisleVariance {
	return c.Inner.List()
}

func NewCachedEndlessAisleVarianceStore(inner EndlessAisleVarianceStore, ttl int, clockValue clock.Clock) EndlessAisleVarianceStore {
	return &CachedEndlessAisleVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleVarianceQuery selects endless aisle variances. Empty fields match all.
type EndlessAisleVarianceQuery struct {
	Source    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleVarianceQuery) Matches(item *EndlessAisleVariance) bool {
	if e.Source != "" && text.Normalize(item.Source) != text.Normalize(e.Source) {
		return false
	}
	if item.Margin < e.MinMargin {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleVarianceQuery) Apply(items []*EndlessAisleVariance) []*EndlessAisleVariance {
	matched := collections.Filter(items, func(candidate *EndlessAisleVariance) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleVariances(store EndlessAisleVarianceStore, query *EndlessAisleVarianceQuery) []*EndlessAisleVariance {
	return query.Apply(store.List())
}

// EndlessAisleVarianceAdjuster is one step of the endless aisle variance calculation.
type EndlessAisleVarianceAdjuster interface {
	Describe() string
	Adjust(item *EndlessAisleVariance, value float64) float64
}

type RoundingEndlessAisleVarianceAdjuster struct {
	Step float64
}

var _ EndlessAisleVarianceAdjuster = (*RoundingEndlessAisleVarianceAdjuster)(nil)

func (r *RoundingEndlessAisleVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleVarianceAdjuster) Adjust(item *EndlessAisleVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type EndlessAisleVarianceListPriceOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleVarianceAdjuster = (*EndlessAisleVarianceListPriceOffsetAdjuster)(nil)

func (e *EndlessAisleVarianceListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", e.Weight)
}

func (e *EndlessAisleVarianceListPriceOffsetAdjuster) Adjust(item *EndlessAisleVariance, value float64) float64 {
	return value + item.ListPrice*e.Weight
}

type TieredEndlessAisleVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleVarianceAdjuster = (*TieredEndlessAisleVarianceAdjuster)(nil)

func (teava *TieredEndlessAisleVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teava.Bounds))
}

func (teava *TieredEndlessAisleVarianceAdjuster) Adjust(item *EndlessAisleVariance, value float64) float64 {
	for index := range len(teava.Bounds) {
		if value <= teava.Bounds[index] && index < len(teava.Rates) {
			return value * teava.Rates[index]
		}
	}
	return value
}

// EndlessAisleVarianceEngine runs the endless aisle variance steps in order and keeps a trace of each.
type EndlessAisleVarianceEngine struct {
	Steps   []EndlessAisleVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleVarianceEngine) Compute(item *EndlessAisleVariance) float64 {
	current := item.ProjectedExposure()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleVarianceEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleVarianceEngine) EvaluateAll(items []*EndlessAisleVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAisleVarianceEngine() *EndlessAisleVarianceEngine {
	return &EndlessAisleVarianceEngine{
		Steps: []EndlessAisleVarianceAdjuster{
			&RoundingEndlessAisleVarianceAdjuster{Step: 0.1},
			&EndlessAisleVarianceListPriceOffsetAdjuster{Weight: 0.15},
			&TieredEndlessAisleVarianceAdjuster{
				Bounds: []float64{5757.0, 7471.0, 8964.0},
				Rates:  []float64{1.17, 0.85, 1.15},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 66510.7,
	}
}

// EndlessAisleVarianceView how screens and exports show a endless aisle variance.
type EndlessAisleVarianceView struct {
	Code             string
	NameText         string
	ScoreText        string
	LeadTimeDaysText string
	Source           string
	Margin           string
	Discount         string
	StartsAt         string
	ContactEmailText string
	ListPriceText    string
	StatusLabel      string
}

func ToEndlessAisleVarianceView(item *EndlessAisleVariance) *EndlessAisleVarianceView {
	return &EndlessAisleVarianceView{
		Code:             item.Code,
		NameText:         item.Name,
		ScoreText:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Source:           text.Truncate(item.Source, 40),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StartsAt:         strconv.Itoa(item.StartsAt),
		ContactEmailText: item.ContactEmail,
		ListPriceText:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleVarianceViews(items []*EndlessAisleVariance) []*EndlessAisleVarianceView {
	views := []*EndlessAisleVarianceView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleVarianceView(item))
	}
	return views
}

func SumEndlessAisleVarianceView(view *EndlessAisleVarianceView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedScore + float64(parsedLeadTimeDays) + parsedMargin, nil
}

// EndlessAisleVarianceWorkflow moves endless aisle variances through their life cycle and keeps a journal of
// what it did.
type EndlessAisleVarianceWorkflow struct {
	Store     EndlessAisleVarianceStore
	Validator *EndlessAisleVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleVarianceEngine
}

func (e *EndlessAisleVarianceWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleVarianceWorkflow) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle variance %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (e *EndlessAisleVarianceWorkflow) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle variance %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (e *EndlessAisleVarianceWorkflow) Evaluate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle variance %v not found", code)
	}
	result := e.Engine.Compute(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleVarianceWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleVarianceWorkflow(store EndlessAisleVarianceStore, clockValue clock.Clock) *EndlessAisleVarianceWorkflow {
	return &EndlessAisleVarianceWorkflow{
		Store:     store,
		Validator: DefaultEndlessAisleVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleVarianceEngine(),
	}
}

// ProbeEndlessAisleVariance runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleVariance() int {
	policy := retry.DefaultPolicy("endless-aisle-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeEndlessAisleVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
