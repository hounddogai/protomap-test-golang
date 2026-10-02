package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnThresholdStatus where a churn threshold is in its life cycle.
type ChurnThresholdStatus string

const (
	ChurnThresholdStatusNew     ChurnThresholdStatus = "new"
	ChurnThresholdStatusQueued  ChurnThresholdStatus = "queued"
	ChurnThresholdStatusRunning ChurnThresholdStatus = "running"
	ChurnThresholdStatusDone    ChurnThresholdStatus = "done"
	ChurnThresholdStatusFailed  ChurnThresholdStatus = "failed"
)

// ChurnThreshold is a churn threshold as the churn team keeps it.
type ChurnThreshold struct {
	Code     string
	Title    string
	Aisle    string
	Approved bool
	Pinned   bool
	Segment  string
	SKU      string
	StoreID  string
	Ceiling  float64
	Status   ChurnThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnThreshold) IsTerminal() bool {
	switch c.Status {
	case ChurnThresholdStatusFailed:
		return true
	}
	return false
}

func (c *ChurnThreshold) CanMoveTo(next ChurnThresholdStatus) bool {
	switch c.Status {
	case ChurnThresholdStatusNew:
		return next == ChurnThresholdStatusRunning || next == ChurnThresholdStatusFailed
	case ChurnThresholdStatusQueued:
		switch next {
		case ChurnThresholdStatusDone:
			return true
		}
		return false
	case ChurnThresholdStatusRunning:
		switch next {
		case ChurnThresholdStatusFailed:
			return true
		}
		return false
	case ChurnThresholdStatusDone:
		return next == ChurnThresholdStatusFailed
	}
	return false
}

func (c *ChurnThreshold) MoveTo(next ChurnThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ChurnThreshold) MeasuredValue() float64 {
	return c.Ceiling
}

func (c *ChurnThreshold) Copy() *ChurnThreshold {
	return &ChurnThreshold{
		Code:     c.Code,
		Title:    c.Title,
		Aisle:    c.Aisle,
		Approved: c.Approved,
		Pinned:   c.Pinned,
		Segment:  c.Segment,
		SKU:      c.SKU,
		StoreID:  c.StoreID,
		Ceiling:  c.Ceiling,
		Status:   c.Status,
	}
}

func (c *ChurnThreshold) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewChurnThreshold starts a churn threshold in status new.
func NewChurnThreshold(code string, title string) *ChurnThreshold {
	return &ChurnThreshold{
		Code:     code,
		Title:    title,
		Aisle:    "",
		Approved: false,
		Pinned:   false,
		Segment:  "",
		SKU:      "",
		StoreID:  "",
		Ceiling:  0.0,
		Status:   ChurnThresholdStatusNew,
	}
}

// ChurnThresholdRule is a rule a churn threshold must pass. Check returns its problems, or none.
type ChurnThresholdRule interface {
	Check(item *ChurnThreshold) []string
}

type ChurnThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ ChurnThresholdRule = (*ChurnThresholdAllowedCodeRule)(nil)

func (c *ChurnThresholdAllowedCodeRule) Check(item *ChurnThreshold) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type ChurnThresholdApprovedGuardRule struct {
	Limit float64
}

var _ ChurnThresholdRule = (*ChurnThresholdApprovedGuardRule)(nil)

func (c *ChurnThresholdApprovedGuardRule) Check(item *ChurnThreshold) []string {
	if item.Approved && item.Ceiling > c.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while approved", item.Ceiling, c.Limit)}
	}
	return []string{}
}

type ChurnThresholdRequiredAisleRule struct {
	Message string
}

var _ ChurnThresholdRule = (*ChurnThresholdRequiredAisleRule)(nil)

func (c *ChurnThresholdRequiredAisleRule) Check(item *ChurnThreshold) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnThresholdValidator runs every rule of a churn threshold.
type ChurnThresholdValidator struct {
	Rules []ChurnThresholdRule
}

func (c *ChurnThresholdValidator) Validate(item *ChurnThreshold) []string {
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

func (c *ChurnThresholdValidator) RequireValid(item *ChurnThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnThresholdValidator) ValidateAll(items []*ChurnThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnThresholdValidator() *ChurnThresholdValidator {
	return &ChurnThresholdValidator{
		Rules: []ChurnThresholdRule{
			&ChurnThresholdAllowedCodeRule{Allowed: []string{}},
			&ChurnThresholdApprovedGuardRule{Limit: 9.2},
			&ChurnThresholdRequiredAisleRule{Message: "churn threshold needs this field"},
		},
	}
}

// ChurnThresholdStore keeps churn thresholds by code.
type ChurnThresholdStore interface {
	Find(code string) (*ChurnThreshold, bool)
	Save(item *ChurnThreshold)
	Remove(code string) bool
	List() []*ChurnThreshold
}

// MemoryChurnThresholdStore keeps records in memory, in the order they were first saved.
type MemoryChurnThresholdStore struct {
	Items map[string]*ChurnThreshold
	Order []string
}

var _ ChurnThresholdStore = (*MemoryChurnThresholdStore)(nil)

func (m *MemoryChurnThresholdStore) Find(code string) (*ChurnThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnThresholdStore) Save(item *ChurnThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnThresholdStore) Remove(code string) bool {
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

func (m *MemoryChurnThresholdStore) List() []*ChurnThreshold {
	out := []*ChurnThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnThresholdStore() ChurnThresholdStore {
	return &MemoryChurnThresholdStore{Items: map[string]*ChurnThreshold{}, Order: []string{}}
}

// CachedChurnThresholdStore serves reads from a short-lived cache in front of another store.
type CachedChurnThresholdStore struct {
	Inner  ChurnThresholdStore
	Cache  *cache.TTLCache[*ChurnThreshold]
	Hits   int
	Misses int
}

var _ ChurnThresholdStore = (*CachedChurnThresholdStore)(nil)

func (c *CachedChurnThresholdStore) Find(code string) (*ChurnThreshold, bool) {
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

func (c *CachedChurnThresholdStore) Save(item *ChurnThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnThresholdStore) List() []*ChurnThreshold {
	return c.Inner.List()
}

func NewCachedChurnThresholdStore(inner ChurnThresholdStore, ttl int, clockValue clock.Clock) ChurnThresholdStore {
	return &CachedChurnThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnThresholdQuery selects churn thresholds. Empty fields match all.
type ChurnThresholdQuery struct {
	Segment    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (c *ChurnThresholdQuery) Matches(item *ChurnThreshold) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Ceiling < c.MinCeiling {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnThresholdQuery) Apply(items []*ChurnThreshold) []*ChurnThreshold {
	matched := collections.Filter(items, func(candidate *ChurnThreshold) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnThresholds(store ChurnThresholdStore, query *ChurnThresholdQuery) []*ChurnThreshold {
	return query.Apply(store.List())
}

// ChurnThresholdFactor is one step of the churn threshold calculation.
type ChurnThresholdFactor interface {
	Describe() string
	Adjust(item *ChurnThreshold, value float64) float64
}

type MinimumChurnThresholdAdjuster struct {
	Minimum float64
}

var _ ChurnThresholdFactor = (*MinimumChurnThresholdAdjuster)(nil)

func (m *MinimumChurnThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnThresholdAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChurnThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnThresholdFactor = (*FlaggedChurnThresholdAdjuster)(nil)

func (f *FlaggedChurnThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnThresholdAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChurnThresholdCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ChurnThresholdFactor = (*ChurnThresholdCeilingOffsetAdjuster)(nil)

func (c *ChurnThresholdCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", c.Weight)
}

func (c *ChurnThresholdCeilingOffsetAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	return value + item.Ceiling*c.Weight
}

type CapChurnThresholdAdjuster struct {
	Cap float64
}

var _ ChurnThresholdFactor = (*CapChurnThresholdAdjuster)(nil)

func (c *CapChurnThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnThresholdAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChurnThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnThresholdFactor = (*TieredChurnThresholdAdjuster)(nil)

func (tcta *TieredChurnThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredChurnThresholdAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type PercentChurnThresholdAdjuster struct {
	Percent float64
}

var _ ChurnThresholdFactor = (*PercentChurnThresholdAdjuster)(nil)

func (p *PercentChurnThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnThresholdAdjuster) Adjust(item *ChurnThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChurnThresholdEngine runs the churn threshold steps in order and keeps a trace of each.
type ChurnThresholdEngine struct {
	Steps   []ChurnThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnThresholdEngine) Run(item *ChurnThreshold) float64 {
	current := item.MeasuredValue()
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

func (c *ChurnThresholdEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnThresholdEngine) EvaluateAll(items []*ChurnThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnThresholdEngine(flagsValue *flags.Registry) *ChurnThresholdEngine {
	return &ChurnThresholdEngine{
		Steps: []ChurnThresholdFactor{
			&MinimumChurnThresholdAdjuster{Minimum: 22.3},
			&FlaggedChurnThresholdAdjuster{Flags: flagsValue, Flag: "churn-threshold-capped", Percent: -0.6},
			&ChurnThresholdCeilingOffsetAdjuster{Weight: 0.74},
			&CapChurnThresholdAdjuster{Cap: 2412.0},
			&TieredChurnThresholdAdjuster{
				Bounds: []float64{7759.0, 8111.0, 9952.0},
				Rates:  []float64{0.89, 0.96, 1.19},
			},
			&PercentChurnThresholdAdjuster{Percent: -4.2},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 33369.4,
	}
}

// ChurnThresholdView how screens and exports show a churn threshold.
type ChurnThresholdView struct {
	CodeText    string
	Title       string
	Aisle       string
	Approved    string
	Pinned      string
	SegmentText string
	SKU         string
	StoreID     string
	Ceiling     string
	StatusLabel string
}

func ToChurnThresholdView(item *ChurnThreshold) *ChurnThresholdView {
	return &ChurnThresholdView{
		CodeText:    item.Code,
		Title:       item.Title,
		Aisle:       item.Aisle,
		Approved:    fmt.Sprintf("%v", item.Approved),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		SegmentText: item.Segment,
		SKU:         text.Truncate(item.SKU, 40),
		StoreID:     item.StoreID,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChurnThresholdViews(items []*ChurnThreshold) []*ChurnThresholdView {
	views := []*ChurnThresholdView{}
	for _, item := range items {
		views = append(views, ToChurnThresholdView(item))
	}
	return views
}

func SumChurnThresholdView(view *ChurnThresholdView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

// ChurnThresholdWorkflow moves churn thresholds through their life cycle and keeps a journal of what it did.
type ChurnThresholdWorkflow struct {
	Store     ChurnThresholdStore
	Validator *ChurnThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnThresholdEngine
}

func (c *ChurnThresholdWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnThresholdWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn threshold %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChurnThresholdWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn threshold %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChurnThresholdWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn threshold %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnThresholdWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewChurnThresholdWorkflow(store ChurnThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnThresholdWorkflow {
	return &ChurnThresholdWorkflow{
		Store:     store,
		Validator: DefaultChurnThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnThresholdEngine(flagsValue),
	}
}

// ClassifyChurnThreshold names the band a churn threshold score falls in.
func ClassifyChurnThreshold(score float64) string {
	if score < 8.9 {
		return "watch"
	}
	if score < 27.4 {
		return "high"
	}
	if score < 37.9 {
		return "low"
	}
	if score < 88.7 {
		return "ok"
	}
	return "elevated"
}

func ChurnThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeChurnThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeChurnThresholdCode puts a churn threshold code in its canonical CT- form.
func NormalizeChurnThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CT-") {
		return clean
	}
	return fmt.Sprintf("CT-%v", strings.ReplaceAll(clean, " ", "-"))
}
