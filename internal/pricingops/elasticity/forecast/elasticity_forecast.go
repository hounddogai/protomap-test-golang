// Package forecast holds the elasticity forecast records of pricingops's elasticity work, and the rules,
// stores, and calculations around them.
package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityForecastStatus where a elasticity forecast is in its life cycle.
type ElasticityForecastStatus string

const (
	ElasticityForecastStatusCreated   ElasticityForecastStatus = "created"
	ElasticityForecastStatusValidated ElasticityForecastStatus = "validated"
	ElasticityForecastStatusPublished ElasticityForecastStatus = "published"
	ElasticityForecastStatusRetired   ElasticityForecastStatus = "retired"
)

// ElasticityForecast is the record of a elasticity forecast and its current status.
type ElasticityForecast struct {
	Code         string
	Label        string
	FloorValue   float64
	ListPrice    float64
	Notes        string
	ExpiresAt    int
	ExternalRef  string
	ReorderPoint int
	Status       ElasticityForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityForecast) IsTerminal() bool {
	switch e.Status {
	case ElasticityForecastStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityForecast) CanMoveTo(next ElasticityForecastStatus) bool {
	switch e.Status {
	case ElasticityForecastStatusCreated:
		switch next {
		case ElasticityForecastStatusValidated, ElasticityForecastStatusPublished:
			return true
		}
		return false
	case ElasticityForecastStatusValidated:
		switch next {
		case ElasticityForecastStatusPublished, ElasticityForecastStatusRetired:
			return true
		}
		return false
	case ElasticityForecastStatusPublished:
		switch next {
		case ElasticityForecastStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityForecast) MoveTo(next ElasticityForecastStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity forecast %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "elasticity forecast", e.Code)
}

func (e *ElasticityForecast) WeightedValue() float64 {
	return math.Round(e.FloorValue*float64(e.ExpiresAt)*100) / 100
}

func (e *ElasticityForecast) Copy() *ElasticityForecast {
	return &ElasticityForecast{
		Code:         e.Code,
		Label:        e.Label,
		FloorValue:   e.FloorValue,
		ListPrice:    e.ListPrice,
		Notes:        e.Notes,
		ExpiresAt:    e.ExpiresAt,
		ExternalRef:  e.ExternalRef,
		ReorderPoint: e.ReorderPoint,
		Status:       e.Status,
	}
}

func (e *ElasticityForecast) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticityForecast starts a elasticity forecast in status created.
func NewElasticityForecast(code string, label string) *ElasticityForecast {
	return &ElasticityForecast{
		Code:         code,
		Label:        label,
		FloorValue:   0.0,
		ListPrice:    0.0,
		Notes:        "",
		ExpiresAt:    0,
		ExternalRef:  "",
		ReorderPoint: 0,
		Status:       ElasticityForecastStatusCreated,
	}
}

// ElasticityForecastRule is a rule a elasticity forecast must pass. Check returns its problems, or none.
type ElasticityForecastRule interface {
	Check(item *ElasticityForecast) []string
}

type ElasticityForecastFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityForecastRule = (*ElasticityForecastFloorValueRangeRule)(nil)

func (e *ElasticityForecastFloorValueRangeRule) Check(item *ElasticityForecast) []string {
	value := item.FloorValue
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityForecastRequiredNotesRule struct {
	Message string
}

var _ ElasticityForecastRule = (*ElasticityForecastRequiredNotesRule)(nil)

func (e *ElasticityForecastRequiredNotesRule) Check(item *ElasticityForecast) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityForecastCodePrefixRule struct {
	Prefix string
}

var _ ElasticityForecastRule = (*ElasticityForecastCodePrefixRule)(nil)

func (e *ElasticityForecastCodePrefixRule) Check(item *ElasticityForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type ElasticityForecastLabelLengthRule struct {
	MaxLength int
}

var _ ElasticityForecastRule = (*ElasticityForecastLabelLengthRule)(nil)

func (e *ElasticityForecastLabelLengthRule) Check(item *ElasticityForecast) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityForecastValidator runs every rule of a elasticity forecast.
type ElasticityForecastValidator struct {
	Rules []ElasticityForecastRule
}

func (e *ElasticityForecastValidator) Validate(item *ElasticityForecast) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityForecastValidator) RequireValid(item *ElasticityForecast) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityForecastValidator) ValidateAll(items []*ElasticityForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityForecastValidator() *ElasticityForecastValidator {
	return &ElasticityForecastValidator{
		Rules: []ElasticityForecastRule{
			&ElasticityForecastFloorValueRangeRule{Min: 4.4, Max: 4273.1},
			&ElasticityForecastRequiredNotesRule{Message: "elasticity forecast needs a value"},
			&ElasticityForecastCodePrefixRule{Prefix: "X"},
			&ElasticityForecastLabelLengthRule{MaxLength: 120},
		},
	}
}

// ElasticityForecastStore keeps elasticity forecasts by code.
type ElasticityForecastStore interface {
	Find(code string) (*ElasticityForecast, bool)
	Save(item *ElasticityForecast)
	Remove(code string) bool
	List() []*ElasticityForecast
}

// MemoryElasticityForecastStore keeps records in memory, in the order they were first saved.
type MemoryElasticityForecastStore struct {
	Items map[string]*ElasticityForecast
	Order []string
}

var _ ElasticityForecastStore = (*MemoryElasticityForecastStore)(nil)

func (m *MemoryElasticityForecastStore) Find(code string) (*ElasticityForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityForecastStore) Save(item *ElasticityForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityForecastStore) Remove(code string) bool {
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

func (m *MemoryElasticityForecastStore) List() []*ElasticityForecast {
	out := []*ElasticityForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityForecastStore() ElasticityForecastStore {
	return &MemoryElasticityForecastStore{Items: map[string]*ElasticityForecast{}, Order: []string{}}
}

// CachedElasticityForecastStore serves reads from a short-lived cache in front of another store.
type CachedElasticityForecastStore struct {
	Inner  ElasticityForecastStore
	Cache  *cache.TTLCache[*ElasticityForecast]
	Hits   int
	Misses int
}

var _ ElasticityForecastStore = (*CachedElasticityForecastStore)(nil)

func (c *CachedElasticityForecastStore) Find(code string) (*ElasticityForecast, bool) {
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

func (c *CachedElasticityForecastStore) Save(item *ElasticityForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityForecastStore) List() []*ElasticityForecast {
	return c.Inner.List()
}

func NewCachedElasticityForecastStore(inner ElasticityForecastStore, ttl int, clockValue clock.Clock) ElasticityForecastStore {
	return &CachedElasticityForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityForecastQuery selects elasticity forecasts. Empty fields match all.
type ElasticityForecastQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (e *ElasticityForecastQuery) Matches(item *ElasticityForecast) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.FloorValue < e.MinFloorValue {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityForecastQuery) Apply(items []*ElasticityForecast) []*ElasticityForecast {
	matched := collections.Filter(items, func(candidate *ElasticityForecast) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityForecasts(store ElasticityForecastStore, query *ElasticityForecastQuery) []*ElasticityForecast {
	return query.Apply(store.List())
}

// ElasticityForecastModifier is one step of the elasticity forecast calculation.
type ElasticityForecastModifier interface {
	Describe() string
	Adjust(item *ElasticityForecast, value float64) float64
}

type CapElasticityForecastAdjuster struct {
	Cap float64
}

var _ ElasticityForecastModifier = (*CapElasticityForecastAdjuster)(nil)

func (c *CapElasticityForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityForecastAdjuster) Adjust(item *ElasticityForecast, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedElasticityForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityForecastModifier = (*FlaggedElasticityForecastAdjuster)(nil)

func (f *FlaggedElasticityForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityForecastAdjuster) Adjust(item *ElasticityForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingElasticityForecastAdjuster struct {
	Step float64
}

var _ ElasticityForecastModifier = (*RoundingElasticityForecastAdjuster)(nil)

func (r *RoundingElasticityForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityForecastAdjuster) Adjust(item *ElasticityForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ElasticityForecastFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityForecastModifier = (*ElasticityForecastFloorValueOffsetAdjuster)(nil)

func (e *ElasticityForecastFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", e.Weight)
}

func (e *ElasticityForecastFloorValueOffsetAdjuster) Adjust(item *ElasticityForecast, value float64) float64 {
	return value + item.FloorValue*e.Weight
}

// ElasticityForecastEngine runs the elasticity forecast steps in order and keeps a trace of each.
type ElasticityForecastEngine struct {
	Steps   []ElasticityForecastModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityForecastEngine) Compute(item *ElasticityForecast) float64 {
	current := item.WeightedValue()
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

func (e *ElasticityForecastEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityForecastEngine) EvaluateAll(items []*ElasticityForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultElasticityForecastEngine(flagsValue *flags.Registry) *ElasticityForecastEngine {
	return &ElasticityForecastEngine{
		Steps: []ElasticityForecastModifier{
			&CapElasticityForecastAdjuster{Cap: 7668.0},
			&FlaggedElasticityForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-forecast-global",
				Percent: -1.9,
			},
			&RoundingElasticityForecastAdjuster{Step: 0.25},
			&ElasticityForecastFloorValueOffsetAdjuster{Weight: 1.39},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 86579.5,
	}
}

// ElasticityForecastView how screens and exports show a elasticity forecast.
type ElasticityForecastView struct {
	CodeText         string
	Label            string
	FloorValue       string
	ListPriceText    string
	Notes            string
	ExpiresAt        string
	ExternalRef      string
	ReorderPointText string
	StatusLabel      string
}

func ToElasticityForecastView(item *ElasticityForecast) *ElasticityForecastView {
	return &ElasticityForecastView{
		CodeText:         item.Code,
		Label:            text.Truncate(item.Label, 120),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ListPriceText:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Notes:            item.Notes,
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		ExternalRef:      item.ExternalRef,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityForecastViews(items []*ElasticityForecast) []*ElasticityForecastView {
	views := []*ElasticityForecastView{}
	for _, item := range items {
		views = append(views, ToElasticityForecastView(item))
	}
	return views
}

func SumElasticityForecastView(view *ElasticityForecastView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedFloorValue + parsedListPrice + float64(parsedExpiresAt), nil
}

// ElasticityForecastManager moves elasticity forecasts through their life cycle and keeps a journal of what
// it did.
type ElasticityForecastManager struct {
	Store     ElasticityForecastStore
	Validator *ElasticityForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityForecastEngine
}

func (e *ElasticityForecastManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityForecastManager) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity forecast %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityForecastStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticityForecastManager) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity forecast %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityForecastStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticityForecastManager) Score(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity forecast %v not found", code)
	}
	result := e.Engine.Compute(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityForecastManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewElasticityForecastManager(store ElasticityForecastStore, clockValue clock.Clock, flagsValue *flags.Registry) *ElasticityForecastManager {
	return &ElasticityForecastManager{
		Store:     store,
		Validator: DefaultElasticityForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityForecastEngine(flagsValue),
	}
}

func ElasticityForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyElasticityForecast names the band a elasticity forecast score falls in.
func ClassifyElasticityForecast(score float64) string {
	if score < 53.9 {
		return "minimal"
	}
	if score < 83.0 {
		return "ok"
	}
	if score < 85.9 {
		return "critical"
	}
	if score < 93.0 {
		return "medium"
	}
	return "watch"
}

func ElasticityForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func ElasticityForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
