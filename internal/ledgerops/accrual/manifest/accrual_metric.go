package manifest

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

// AccrualMetricStatus where a accrual metric is in its life cycle.
type AccrualMetricStatus string

const (
	AccrualMetricStatusIdle     AccrualMetricStatus = "idle"
	AccrualMetricStatusWarming  AccrualMetricStatus = "warming"
	AccrualMetricStatusReady    AccrualMetricStatus = "ready"
	AccrualMetricStatusDraining AccrualMetricStatus = "draining"
	AccrualMetricStatusStopped  AccrualMetricStatus = "stopped"
)

// AccrualMetric is one accrual metric, with what the planners need to act on it.
type AccrualMetric struct {
	Code     string
	Name     string
	Minimum  float64
	Weight   float64
	Aisle    string
	Reviewer string
	Status   AccrualMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualMetric) IsTerminal() bool {
	switch a.Status {
	case AccrualMetricStatusStopped:
		return true
	}
	return false
}

func (a *AccrualMetric) CanMoveTo(next AccrualMetricStatus) bool {
	switch a.Status {
	case AccrualMetricStatusIdle:
		return next == AccrualMetricStatusDraining || next == AccrualMetricStatusStopped
	case AccrualMetricStatusWarming:
		return next == AccrualMetricStatusReady || next == AccrualMetricStatusDraining
	case AccrualMetricStatusReady:
		switch next {
		case AccrualMetricStatusDraining, AccrualMetricStatusStopped:
			return true
		}
		return false
	case AccrualMetricStatusDraining:
		switch next {
		case AccrualMetricStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualMetric) MoveTo(next AccrualMetricStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual metric %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualMetric) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AccrualMetric) EffectiveTotal() float64 {
	return math.Round((a.Weight-a.Minimum)*100) / 100
}

func (a *AccrualMetric) Copy() *AccrualMetric {
	return &AccrualMetric{
		Code:     a.Code,
		Name:     a.Name,
		Minimum:  a.Minimum,
		Weight:   a.Weight,
		Aisle:    a.Aisle,
		Reviewer: a.Reviewer,
		Status:   a.Status,
	}
}

func (a *AccrualMetric) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAccrualMetric starts a accrual metric in status idle.
func NewAccrualMetric(code string, name string) *AccrualMetric {
	return &AccrualMetric{
		Code:     code,
		Name:     name,
		Minimum:  0.0,
		Weight:   0.0,
		Aisle:    "",
		Reviewer: "",
		Status:   AccrualMetricStatusIdle,
	}
}

// AccrualMetricRule is a rule a accrual metric must pass. Check returns its problems, or none.
type AccrualMetricRule interface {
	Check(item *AccrualMetric) []string
}

type AccrualMetricRequiredNameRule struct {
	Message string
}

var _ AccrualMetricRule = (*AccrualMetricRequiredNameRule)(nil)

func (a *AccrualMetricRequiredNameRule) Check(item *AccrualMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualMetricCodeLengthRule struct {
	MaxLength int
}

var _ AccrualMetricRule = (*AccrualMetricCodeLengthRule)(nil)

func (a *AccrualMetricCodeLengthRule) Check(item *AccrualMetric) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualMetricCodePrefixRule struct {
	Prefix string
}

var _ AccrualMetricRule = (*AccrualMetricCodePrefixRule)(nil)

func (a *AccrualMetricCodePrefixRule) Check(item *AccrualMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualMetricWeightRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualMetricRule = (*AccrualMetricWeightRangeRule)(nil)

func (a *AccrualMetricWeightRangeRule) Check(item *AccrualMetric) []string {
	value := item.Weight
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, a.Max))
	}
	return problems
}

// AccrualMetricValidator runs every rule of a accrual metric.
type AccrualMetricValidator struct {
	Rules []AccrualMetricRule
}

func (a *AccrualMetricValidator) Validate(item *AccrualMetric) []string {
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

func (a *AccrualMetricValidator) RequireValid(item *AccrualMetric) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualMetricValidator) ValidateAll(items []*AccrualMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualMetricValidator() *AccrualMetricValidator {
	return &AccrualMetricValidator{
		Rules: []AccrualMetricRule{
			&AccrualMetricRequiredNameRule{Message: "accrual metric needs a value"},
			&AccrualMetricCodeLengthRule{MaxLength: 80},
			&AccrualMetricCodePrefixRule{Prefix: "ACM"},
			&AccrualMetricWeightRangeRule{Min: 0.9, Max: 4892.3},
		},
	}
}

// AccrualMetricStore keeps accrual metrics by code.
type AccrualMetricStore interface {
	Find(code string) (*AccrualMetric, bool)
	Save(item *AccrualMetric)
	Remove(code string) bool
	List() []*AccrualMetric
}

// MemoryAccrualMetricStore keeps records in memory, in the order they were first saved.
type MemoryAccrualMetricStore struct {
	Items map[string]*AccrualMetric
	Order []string
}

var _ AccrualMetricStore = (*MemoryAccrualMetricStore)(nil)

func (m *MemoryAccrualMetricStore) Find(code string) (*AccrualMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualMetricStore) Save(item *AccrualMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualMetricStore) Remove(code string) bool {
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

func (m *MemoryAccrualMetricStore) List() []*AccrualMetric {
	out := []*AccrualMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualMetricStore() AccrualMetricStore {
	return &MemoryAccrualMetricStore{Items: map[string]*AccrualMetric{}, Order: []string{}}
}

// CachedAccrualMetricStore serves reads from a short-lived cache in front of another store.
type CachedAccrualMetricStore struct {
	Inner  AccrualMetricStore
	Cache  *cache.TTLCache[*AccrualMetric]
	Hits   int
	Misses int
}

var _ AccrualMetricStore = (*CachedAccrualMetricStore)(nil)

func (c *CachedAccrualMetricStore) Find(code string) (*AccrualMetric, bool) {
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

func (c *CachedAccrualMetricStore) Save(item *AccrualMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualMetricStore) List() []*AccrualMetric {
	return c.Inner.List()
}

func NewCachedAccrualMetricStore(inner AccrualMetricStore, ttl int, clockValue clock.Clock) AccrualMetricStore {
	return &CachedAccrualMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualMetricQuery selects accrual metrics. Empty fields match all.
type AccrualMetricQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (a *AccrualMetricQuery) Matches(item *AccrualMetric) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Weight < a.MinWeight {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualMetricQuery) Apply(items []*AccrualMetric) []*AccrualMetric {
	matched := collections.Filter(items, func(candidate *AccrualMetric) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualMetrics(store AccrualMetricStore, query *AccrualMetricQuery) []*AccrualMetric {
	return query.Apply(store.List())
}

// AccrualMetricFactor is one step of the accrual metric calculation.
type AccrualMetricFactor interface {
	Describe() string
	Adjust(item *AccrualMetric, value float64) float64
}

type CapAccrualMetricAdjuster struct {
	Cap float64
}

var _ AccrualMetricFactor = (*CapAccrualMetricAdjuster)(nil)

func (c *CapAccrualMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	return min(value, c.Cap)
}

type NameAccrualMetricAdjuster struct {
	Factors map[string]float64
}

var _ AccrualMetricFactor = (*NameAccrualMetricAdjuster)(nil)

func (n *NameAccrualMetricAdjuster) Describe() string {
	return "by name"
}

func (n *NameAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAccrualMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualMetricFactor = (*TieredAccrualMetricAdjuster)(nil)

func (tama *TieredAccrualMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tama.Bounds))
}

func (tama *TieredAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	for index := range len(tama.Bounds) {
		if value <= tama.Bounds[index] && index < len(tama.Rates) {
			return value * tama.Rates[index]
		}
	}
	return value
}

type FlaggedAccrualMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualMetricFactor = (*FlaggedAccrualMetricAdjuster)(nil)

func (f *FlaggedAccrualMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentAccrualMetricAdjuster struct {
	Percent float64
}

var _ AccrualMetricFactor = (*PercentAccrualMetricAdjuster)(nil)

func (p *PercentAccrualMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumAccrualMetricAdjuster struct {
	Minimum float64
}

var _ AccrualMetricFactor = (*MinimumAccrualMetricAdjuster)(nil)

func (m *MinimumAccrualMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualMetricAdjuster) Adjust(item *AccrualMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AccrualMetricEngine runs the accrual metric steps in order and keeps a trace of each.
type AccrualMetricEngine struct {
	Steps   []AccrualMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualMetricEngine) Compute(item *AccrualMetric) float64 {
	current := item.EffectiveTotal()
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

func (a *AccrualMetricEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualMetricEngine) EvaluateAll(items []*AccrualMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualMetricEngine(flagsValue *flags.Registry) *AccrualMetricEngine {
	return &AccrualMetricEngine{
		Steps: []AccrualMetricFactor{
			&CapAccrualMetricAdjuster{Cap: 21159.0},
			&NameAccrualMetricAdjuster{Factors: map[string]float64{"east": 0.88, "central": 1.18}},
			&TieredAccrualMetricAdjuster{
				Bounds: []float64{3487.0, 6481.0, 8795.0},
				Rates:  []float64{1.09, 0.91, 1.03},
			},
			&FlaggedAccrualMetricAdjuster{Flags: flagsValue, Flag: "accrual-metric-manual", Percent: -8.0},
			&PercentAccrualMetricAdjuster{Percent: -16.5},
			&MinimumAccrualMetricAdjuster{Minimum: 41.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 4764.5,
	}
}

// AccrualMetricView how screens and exports show a accrual metric.
type AccrualMetricView struct {
	Code        string
	Name        string
	Minimum     string
	Weight      string
	AisleText   string
	Reviewer    string
	StatusLabel string
}

func ToAccrualMetricView(item *AccrualMetric) *AccrualMetricView {
	return &AccrualMetricView{
		Code:        text.Truncate(item.Code, 40),
		Name:        item.Name,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		AisleText:   item.Aisle,
		Reviewer:    text.Truncate(item.Reviewer, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualMetricViews(items []*AccrualMetric) []*AccrualMetricView {
	views := []*AccrualMetricView{}
	for _, item := range items {
		views = append(views, ToAccrualMetricView(item))
	}
	return views
}

func SumAccrualMetricView(view *AccrualMetricView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedMinimum + parsedWeight, nil
}

// AccrualMetricWorkflow moves accrual metrics through their life cycle and keeps a journal of what it did.
type AccrualMetricWorkflow struct {
	Store     AccrualMetricStore
	Validator *AccrualMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualMetricEngine
}

func (a *AccrualMetricWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualMetricWorkflow) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual metric %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualMetricStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AccrualMetricWorkflow) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual metric %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualMetricStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AccrualMetricWorkflow) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual metric %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualMetricWorkflow) Audit(cutoff int) int {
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

func NewAccrualMetricWorkflow(store AccrualMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualMetricWorkflow {
	return &AccrualMetricWorkflow{
		Store:     store,
		Validator: DefaultAccrualMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualMetricEngine(flagsValue),
	}
}

func AccrualMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyAccrualMetric names the band a accrual metric score falls in.
func ClassifyAccrualMetric(score float64) string {
	if score < 72.5 {
		return "ok"
	}
	if score < 88.1 {
		return "elevated"
	}
	if score < 98.4 {
		return "minimal"
	}
	return "high"
}
