package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteThresholdStatus where a competitor quote threshold is in its life cycle.
type CompetitorQuoteThresholdStatus string

const (
	CompetitorQuoteThresholdStatusDraft     CompetitorQuoteThresholdStatus = "draft"
	CompetitorQuoteThresholdStatusPending   CompetitorQuoteThresholdStatus = "pending"
	CompetitorQuoteThresholdStatusActive    CompetitorQuoteThresholdStatus = "active"
	CompetitorQuoteThresholdStatusSuspended CompetitorQuoteThresholdStatus = "suspended"
	CompetitorQuoteThresholdStatusClosed    CompetitorQuoteThresholdStatus = "closed"
)

// CompetitorQuoteThreshold is a competitor quote threshold as the competitor quote team keeps it.
type CompetitorQuoteThreshold struct {
	Code         string
	Name         string
	StartsAt     int
	Label        string
	Reviewer     string
	Capacity     int
	Limit        int
	DiscountRate float64
	Active       bool
	Timezone     string
	Status       CompetitorQuoteThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteThreshold) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteThresholdStatusClosed:
		return true
	}
	return false
}

func (c *CompetitorQuoteThreshold) CanMoveTo(next CompetitorQuoteThresholdStatus) bool {
	switch c.Status {
	case CompetitorQuoteThresholdStatusDraft:
		switch next {
		case CompetitorQuoteThresholdStatusSuspended, CompetitorQuoteThresholdStatusClosed:
			return true
		}
		return false
	case CompetitorQuoteThresholdStatusPending:
		switch next {
		case CompetitorQuoteThresholdStatusActive, CompetitorQuoteThresholdStatusClosed:
			return true
		}
		return false
	case CompetitorQuoteThresholdStatusActive:
		switch next {
		case CompetitorQuoteThresholdStatusSuspended, CompetitorQuoteThresholdStatusClosed:
			return true
		}
		return false
	case CompetitorQuoteThresholdStatusSuspended:
		return next == CompetitorQuoteThresholdStatusClosed
	}
	return false
}

func (c *CompetitorQuoteThreshold) MoveTo(next CompetitorQuoteThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CompetitorQuoteThreshold) EffectiveVolume() float64 {
	return math.Round((float64(c.Limit)+c.DiscountRate)*100) / 100
}

func (c *CompetitorQuoteThreshold) Copy() *CompetitorQuoteThreshold {
	return &CompetitorQuoteThreshold{
		Code:         c.Code,
		Name:         c.Name,
		StartsAt:     c.StartsAt,
		Label:        c.Label,
		Reviewer:     c.Reviewer,
		Capacity:     c.Capacity,
		Limit:        c.Limit,
		DiscountRate: c.DiscountRate,
		Active:       c.Active,
		Timezone:     c.Timezone,
		Status:       c.Status,
	}
}

func (c *CompetitorQuoteThreshold) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCompetitorQuoteThreshold starts a competitor quote threshold in status draft.
func NewCompetitorQuoteThreshold(code string, name string) *CompetitorQuoteThreshold {
	return &CompetitorQuoteThreshold{
		Code:         code,
		Name:         name,
		StartsAt:     0,
		Label:        "",
		Reviewer:     "",
		Capacity:     0,
		Limit:        0,
		DiscountRate: 0.0,
		Active:       false,
		Timezone:     "",
		Status:       CompetitorQuoteThresholdStatusDraft,
	}
}

// CompetitorQuoteThresholdRule is a rule a competitor quote threshold must pass. Check returns its problems,
// or none.
type CompetitorQuoteThresholdRule interface {
	Check(item *CompetitorQuoteThreshold) []string
}

type CompetitorQuoteThresholdRequiredReviewerRule struct {
	Message string
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdRequiredReviewerRule)(nil)

func (c *CompetitorQuoteThresholdRequiredReviewerRule) Check(item *CompetitorQuoteThreshold) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteThresholdActiveGuardRule struct {
	Limit int
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdActiveGuardRule)(nil)

func (c *CompetitorQuoteThresholdActiveGuardRule) Check(item *CompetitorQuoteThreshold) []string {
	if item.Active && item.StartsAt > c.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while active", item.StartsAt, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteThresholdReviewerLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdReviewerLengthRule)(nil)

func (c *CompetitorQuoteThresholdReviewerLengthRule) Check(item *CompetitorQuoteThreshold) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteThresholdCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdCodeLengthRule)(nil)

func (c *CompetitorQuoteThresholdCodeLengthRule) Check(item *CompetitorQuoteThreshold) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteThresholdRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdRequiredCodeRule)(nil)

func (c *CompetitorQuoteThresholdRequiredCodeRule) Check(item *CompetitorQuoteThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteThresholdCapacityRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteThresholdRule = (*CompetitorQuoteThresholdCapacityRangeRule)(nil)

func (c *CompetitorQuoteThresholdCapacityRangeRule) Check(item *CompetitorQuoteThreshold) []string {
	value := item.Capacity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CompetitorQuoteThresholdValidator runs every rule of a competitor quote threshold.
type CompetitorQuoteThresholdValidator struct {
	Rules []CompetitorQuoteThresholdRule
}

func (c *CompetitorQuoteThresholdValidator) Validate(item *CompetitorQuoteThreshold) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteThresholdValidator) RequireValid(item *CompetitorQuoteThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteThresholdValidator) ValidateAll(items []*CompetitorQuoteThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteThresholdValidator() *CompetitorQuoteThresholdValidator {
	return &CompetitorQuoteThresholdValidator{
		Rules: []CompetitorQuoteThresholdRule{
			&CompetitorQuoteThresholdRequiredReviewerRule{Message: "competitor quote threshold needs an entry"},
			&CompetitorQuoteThresholdActiveGuardRule{Limit: 64},
			&CompetitorQuoteThresholdReviewerLengthRule{MaxLength: 3600},
			&CompetitorQuoteThresholdCodeLengthRule{MaxLength: 32},
			&CompetitorQuoteThresholdRequiredCodeRule{Message: "competitor quote threshold needs an entry"},
			&CompetitorQuoteThresholdCapacityRangeRule{Min: 16, Max: 1000},
		},
	}
}

// CompetitorQuoteThresholdStore keeps competitor quote thresholds by code.
type CompetitorQuoteThresholdStore interface {
	Find(code string) (*CompetitorQuoteThreshold, bool)
	Save(item *CompetitorQuoteThreshold)
	Remove(code string) bool
	List() []*CompetitorQuoteThreshold
}

// MemoryCompetitorQuoteThresholdStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteThresholdStore struct {
	Items map[string]*CompetitorQuoteThreshold
	Order []string
}

var _ CompetitorQuoteThresholdStore = (*MemoryCompetitorQuoteThresholdStore)(nil)

func (m *MemoryCompetitorQuoteThresholdStore) Find(code string) (*CompetitorQuoteThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteThresholdStore) Save(item *CompetitorQuoteThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteThresholdStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteThresholdStore) List() []*CompetitorQuoteThreshold {
	out := []*CompetitorQuoteThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteThresholdStore() CompetitorQuoteThresholdStore {
	return &MemoryCompetitorQuoteThresholdStore{
		Items: map[string]*CompetitorQuoteThreshold{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteThresholdStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteThresholdStore struct {
	Inner  CompetitorQuoteThresholdStore
	Cache  *cache.TTLCache[*CompetitorQuoteThreshold]
	Hits   int
	Misses int
}

var _ CompetitorQuoteThresholdStore = (*CachedCompetitorQuoteThresholdStore)(nil)

func (c *CachedCompetitorQuoteThresholdStore) Find(code string) (*CompetitorQuoteThreshold, bool) {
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

func (c *CachedCompetitorQuoteThresholdStore) Save(item *CompetitorQuoteThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteThresholdStore) List() []*CompetitorQuoteThreshold {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteThresholdStore(inner CompetitorQuoteThresholdStore, ttl int, clockValue clock.Clock) CompetitorQuoteThresholdStore {
	return &CachedCompetitorQuoteThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteThresholdQuery selects competitor quote thresholds. Empty fields match all.
type CompetitorQuoteThresholdQuery struct {
	Name        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CompetitorQuoteThresholdQuery) Matches(item *CompetitorQuoteThreshold) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteThresholdQuery) Apply(items []*CompetitorQuoteThreshold) []*CompetitorQuoteThreshold {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteThreshold) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteThresholds(store CompetitorQuoteThresholdStore, query *CompetitorQuoteThresholdQuery) []*CompetitorQuoteThreshold {
	return query.Apply(store.List())
}

// CompetitorQuoteThresholdStep is one step of the competitor quote threshold calculation.
type CompetitorQuoteThresholdStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteThreshold, value float64) float64
}

type RoundingCompetitorQuoteThresholdAdjuster struct {
	Step float64
}

var _ CompetitorQuoteThresholdStep = (*RoundingCompetitorQuoteThresholdAdjuster)(nil)

func (r *RoundingCompetitorQuoteThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteThresholdAdjuster) Adjust(item *CompetitorQuoteThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CompetitorQuoteThresholdLimitOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteThresholdStep = (*CompetitorQuoteThresholdLimitOffsetAdjuster)(nil)

func (c *CompetitorQuoteThresholdLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", c.Weight)
}

func (c *CompetitorQuoteThresholdLimitOffsetAdjuster) Adjust(item *CompetitorQuoteThreshold, value float64) float64 {
	return value + float64(item.Limit)*c.Weight
}

type PercentCompetitorQuoteThresholdAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteThresholdStep = (*PercentCompetitorQuoteThresholdAdjuster)(nil)

func (p *PercentCompetitorQuoteThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteThresholdAdjuster) Adjust(item *CompetitorQuoteThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCompetitorQuoteThresholdAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteThresholdStep = (*MinimumCompetitorQuoteThresholdAdjuster)(nil)

func (m *MinimumCompetitorQuoteThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteThresholdAdjuster) Adjust(item *CompetitorQuoteThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CompetitorQuoteThresholdEngine runs the competitor quote threshold steps in order and keeps a trace of
// each.
type CompetitorQuoteThresholdEngine struct {
	Steps   []CompetitorQuoteThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteThresholdEngine) Price(item *CompetitorQuoteThreshold) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteThresholdEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteThresholdEngine) EvaluateAll(items []*CompetitorQuoteThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCompetitorQuoteThresholdEngine() *CompetitorQuoteThresholdEngine {
	return &CompetitorQuoteThresholdEngine{
		Steps: []CompetitorQuoteThresholdStep{
			&RoundingCompetitorQuoteThresholdAdjuster{Step: 5.0},
			&CompetitorQuoteThresholdLimitOffsetAdjuster{Weight: 1.29},
			&PercentCompetitorQuoteThresholdAdjuster{Percent: -17.5},
			&MinimumCompetitorQuoteThresholdAdjuster{Minimum: 21.5},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 2491.3,
	}
}

// CompetitorQuoteThresholdView how screens and exports show a competitor quote threshold.
type CompetitorQuoteThresholdView struct {
	Code         string
	Name         string
	StartsAt     string
	Label        string
	Reviewer     string
	Capacity     string
	Limit        string
	DiscountRate string
	Active       string
	Timezone     string
	StatusLabel  string
}

func ToCompetitorQuoteThresholdView(item *CompetitorQuoteThreshold) *CompetitorQuoteThresholdView {
	return &CompetitorQuoteThresholdView{
		Code:         item.Code,
		Name:         item.Name,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Label:        item.Label,
		Reviewer:     item.Reviewer,
		Capacity:     strconv.Itoa(item.Capacity),
		Limit:        strconv.Itoa(item.Limit),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteThresholdViews(items []*CompetitorQuoteThreshold) []*CompetitorQuoteThresholdView {
	views := []*CompetitorQuoteThresholdView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteThresholdView(item))
	}
	return views
}

func SumCompetitorQuoteThresholdView(view *CompetitorQuoteThresholdView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedCapacity) + float64(parsedLimit), nil
}

// CompetitorQuoteThresholdReport totals of competitor quote thresholds by name.
type CompetitorQuoteThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteThresholdReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuoteThresholdReport(title string, items []*CompetitorQuoteThreshold, clockValue clock.Clock) *CompetitorQuoteThresholdReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteThreshold) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteThresholdWorkflow moves competitor quote thresholds through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteThresholdWorkflow struct {
	Store     CompetitorQuoteThresholdStore
	Validator *CompetitorQuoteThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteThresholdEngine
}

func (c *CompetitorQuoteThresholdWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteThresholdWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote threshold %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteThresholdStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CompetitorQuoteThresholdWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote threshold %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteThresholdStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteThresholdWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote threshold %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteThresholdWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCompetitorQuoteThresholdWorkflow(store CompetitorQuoteThresholdStore, clockValue clock.Clock) *CompetitorQuoteThresholdWorkflow {
	return &CompetitorQuoteThresholdWorkflow{
		Store:     store,
		Validator: DefaultCompetitorQuoteThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteThresholdEngine(),
	}
}

func CompetitorQuoteThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyCompetitorQuoteThreshold names the band a competitor quote threshold score falls in.
func ClassifyCompetitorQuoteThreshold(score float64) string {
	if score < 57.6 {
		return "medium"
	}
	if score < 63.6 {
		return "low"
	}
	if score < 94.0 {
		return "ok"
	}
	if score < 98.2 {
		return "high"
	}
	return "critical"
}

func CompetitorQuoteThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
