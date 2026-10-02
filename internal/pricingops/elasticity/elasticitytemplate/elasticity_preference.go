package elasticitytemplate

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

// ElasticityPreferenceStatus where a elasticity preference is in its life cycle.
type ElasticityPreferenceStatus string

const (
	ElasticityPreferenceStatusOpen     ElasticityPreferenceStatus = "open"
	ElasticityPreferenceStatusInReview ElasticityPreferenceStatus = "in_review"
	ElasticityPreferenceStatusResolved ElasticityPreferenceStatus = "resolved"
	ElasticityPreferenceStatusReopened ElasticityPreferenceStatus = "reopened"
	ElasticityPreferenceStatusArchived ElasticityPreferenceStatus = "archived"
)

// ElasticityPreference is a elasticity preference. Its code is unique within a tenant.
type ElasticityPreference struct {
	Code            string
	Label           string
	DurationMinutes int
	ShelfCode       string
	Channel         string
	MarginRate      float64
	Status          ElasticityPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityPreference) IsTerminal() bool {
	switch e.Status {
	case ElasticityPreferenceStatusArchived:
		return true
	}
	return false
}

func (e *ElasticityPreference) CanMoveTo(next ElasticityPreferenceStatus) bool {
	switch e.Status {
	case ElasticityPreferenceStatusOpen:
		return next == ElasticityPreferenceStatusResolved || next == ElasticityPreferenceStatusArchived
	case ElasticityPreferenceStatusInReview:
		return next == ElasticityPreferenceStatusReopened || next == ElasticityPreferenceStatusArchived
	case ElasticityPreferenceStatusResolved:
		switch next {
		case ElasticityPreferenceStatusArchived:
			return true
		}
		return false
	case ElasticityPreferenceStatusReopened:
		switch next {
		case ElasticityPreferenceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityPreference) MoveTo(next ElasticityPreferenceStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity preference %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityPreference) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Label)
}

func (e *ElasticityPreference) ProjectedValue() float64 {
	return math.Round((e.MarginRate-float64(e.DurationMinutes))*100) / 100
}

func (e *ElasticityPreference) Copy() *ElasticityPreference {
	return &ElasticityPreference{
		Code:            e.Code,
		Label:           e.Label,
		DurationMinutes: e.DurationMinutes,
		ShelfCode:       e.ShelfCode,
		Channel:         e.Channel,
		MarginRate:      e.MarginRate,
		Status:          e.Status,
	}
}

func (e *ElasticityPreference) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewElasticityPreference starts a elasticity preference in status open.
func NewElasticityPreference(code string, label string) *ElasticityPreference {
	return &ElasticityPreference{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		ShelfCode:       "",
		Channel:         "",
		MarginRate:      0.0,
		Status:          ElasticityPreferenceStatusOpen,
	}
}

// ElasticityPreferenceRule is a rule a elasticity preference must pass. Check returns its problems, or none.
type ElasticityPreferenceRule interface {
	Check(item *ElasticityPreference) []string
}

type ElasticityPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityPreferenceRule = (*ElasticityPreferenceCodeLengthRule)(nil)

func (e *ElasticityPreferenceCodeLengthRule) Check(item *ElasticityPreference) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityPreferenceRequiredShelfCodeRule struct {
	Message string
}

var _ ElasticityPreferenceRule = (*ElasticityPreferenceRequiredShelfCodeRule)(nil)

func (e *ElasticityPreferenceRequiredShelfCodeRule) Check(item *ElasticityPreference) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityPreferenceChannelLengthRule struct {
	MaxLength int
}

var _ ElasticityPreferenceRule = (*ElasticityPreferenceChannelLengthRule)(nil)

func (e *ElasticityPreferenceChannelLengthRule) Check(item *ElasticityPreference) []string {
	size := len(item.Channel)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityPreferenceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ElasticityPreferenceRule = (*ElasticityPreferenceDurationMinutesRangeRule)(nil)

func (e *ElasticityPreferenceDurationMinutesRangeRule) Check(item *ElasticityPreference) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityPreferenceRequiredChannelRule struct {
	Message string
}

var _ ElasticityPreferenceRule = (*ElasticityPreferenceRequiredChannelRule)(nil)

func (e *ElasticityPreferenceRequiredChannelRule) Check(item *ElasticityPreference) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// ElasticityPreferenceValidator runs every rule of a elasticity preference.
type ElasticityPreferenceValidator struct {
	Rules []ElasticityPreferenceRule
}

func (e *ElasticityPreferenceValidator) Validate(item *ElasticityPreference) []string {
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

func (e *ElasticityPreferenceValidator) RequireValid(item *ElasticityPreference) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityPreferenceValidator) ValidateAll(items []*ElasticityPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityPreferenceValidator() *ElasticityPreferenceValidator {
	return &ElasticityPreferenceValidator{
		Rules: []ElasticityPreferenceRule{
			&ElasticityPreferenceCodeLengthRule{MaxLength: 64},
			&ElasticityPreferenceRequiredShelfCodeRule{Message: "elasticity preference needs this field"},
			&ElasticityPreferenceChannelLengthRule{MaxLength: 3600},
			&ElasticityPreferenceDurationMinutesRangeRule{Min: 64, Max: 80},
			&ElasticityPreferenceRequiredChannelRule{Message: "elasticity preference needs an entry"},
		},
	}
}

// ElasticityPreferenceStore keeps elasticity preferences by code.
type ElasticityPreferenceStore interface {
	Find(code string) (*ElasticityPreference, bool)
	Save(item *ElasticityPreference)
	Remove(code string) bool
	List() []*ElasticityPreference
}

// MemoryElasticityPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryElasticityPreferenceStore struct {
	Items map[string]*ElasticityPreference
	Order []string
}

var _ ElasticityPreferenceStore = (*MemoryElasticityPreferenceStore)(nil)

func (m *MemoryElasticityPreferenceStore) Find(code string) (*ElasticityPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityPreferenceStore) Save(item *ElasticityPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityPreferenceStore) Remove(code string) bool {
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

func (m *MemoryElasticityPreferenceStore) List() []*ElasticityPreference {
	out := []*ElasticityPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityPreferenceStore() ElasticityPreferenceStore {
	return &MemoryElasticityPreferenceStore{Items: map[string]*ElasticityPreference{}, Order: []string{}}
}

// CachedElasticityPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedElasticityPreferenceStore struct {
	Inner  ElasticityPreferenceStore
	Cache  *cache.TTLCache[*ElasticityPreference]
	Hits   int
	Misses int
}

var _ ElasticityPreferenceStore = (*CachedElasticityPreferenceStore)(nil)

func (c *CachedElasticityPreferenceStore) Find(code string) (*ElasticityPreference, bool) {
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

func (c *CachedElasticityPreferenceStore) Save(item *ElasticityPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityPreferenceStore) List() []*ElasticityPreference {
	return c.Inner.List()
}

func NewCachedElasticityPreferenceStore(inner ElasticityPreferenceStore, ttl int, clockValue clock.Clock) ElasticityPreferenceStore {
	return &CachedElasticityPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityPreferenceQuery selects elasticity preferences. Empty fields match all.
type ElasticityPreferenceQuery struct {
	Channel            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (e *ElasticityPreferenceQuery) Matches(item *ElasticityPreference) bool {
	if e.Channel != "" && text.Normalize(item.Channel) != text.Normalize(e.Channel) {
		return false
	}
	if item.DurationMinutes < e.MinDurationMinutes {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityPreferenceQuery) Apply(items []*ElasticityPreference) []*ElasticityPreference {
	matched := collections.Filter(items, func(candidate *ElasticityPreference) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityPreferences(store ElasticityPreferenceStore, query *ElasticityPreferenceQuery) []*ElasticityPreference {
	return query.Apply(store.List())
}

// ElasticityPreferenceModifier is one step of the elasticity preference calculation.
type ElasticityPreferenceModifier interface {
	Describe() string
	Adjust(item *ElasticityPreference, value float64) float64
}

type ElasticityPreferenceMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityPreferenceModifier = (*ElasticityPreferenceMarginRateOffsetAdjuster)(nil)

func (e *ElasticityPreferenceMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", e.Weight)
}

func (e *ElasticityPreferenceMarginRateOffsetAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	return value + item.MarginRate*e.Weight
}

type FlaggedElasticityPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityPreferenceModifier = (*FlaggedElasticityPreferenceAdjuster)(nil)

func (f *FlaggedElasticityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityPreferenceAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredElasticityPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityPreferenceModifier = (*TieredElasticityPreferenceAdjuster)(nil)

func (tepa *TieredElasticityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tepa.Bounds))
}

func (tepa *TieredElasticityPreferenceAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	for index := range len(tepa.Bounds) {
		if value <= tepa.Bounds[index] && index < len(tepa.Rates) {
			return value * tepa.Rates[index]
		}
	}
	return value
}

type CapElasticityPreferenceAdjuster struct {
	Cap float64
}

var _ ElasticityPreferenceModifier = (*CapElasticityPreferenceAdjuster)(nil)

func (c *CapElasticityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityPreferenceAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	return min(value, c.Cap)
}

type PercentElasticityPreferenceAdjuster struct {
	Percent float64
}

var _ ElasticityPreferenceModifier = (*PercentElasticityPreferenceAdjuster)(nil)

func (p *PercentElasticityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityPreferenceAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumElasticityPreferenceAdjuster struct {
	Minimum float64
}

var _ ElasticityPreferenceModifier = (*MinimumElasticityPreferenceAdjuster)(nil)

func (m *MinimumElasticityPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityPreferenceAdjuster) Adjust(item *ElasticityPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ElasticityPreferenceEngine runs the elasticity preference steps in order and keeps a trace of each.
type ElasticityPreferenceEngine struct {
	Steps   []ElasticityPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityPreferenceEngine) Price(item *ElasticityPreference) float64 {
	current := item.ProjectedValue()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityPreferenceEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityPreferenceEngine) EvaluateAll(items []*ElasticityPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityPreferenceEngine(flagsValue *flags.Registry) *ElasticityPreferenceEngine {
	return &ElasticityPreferenceEngine{
		Steps: []ElasticityPreferenceModifier{
			&ElasticityPreferenceMarginRateOffsetAdjuster{Weight: 1.86},
			&FlaggedElasticityPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-preference-lenient",
				Percent: 1.5,
			},
			&TieredElasticityPreferenceAdjuster{
				Bounds: []float64{417.0, 4262.0, 8068.0},
				Rates:  []float64{0.87, 1.02, 0.91},
			},
			&CapElasticityPreferenceAdjuster{Cap: 13772.0},
			&PercentElasticityPreferenceAdjuster{Percent: 20.6},
			&MinimumElasticityPreferenceAdjuster{Minimum: 22.1},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 99475.7,
	}
}

// ElasticityPreferenceView how screens and exports show a elasticity preference.
type ElasticityPreferenceView struct {
	Code                string
	Label               string
	DurationMinutesText string
	ShelfCode           string
	Channel             string
	MarginRate          string
	StatusLabel         string
}

func ToElasticityPreferenceView(item *ElasticityPreference) *ElasticityPreferenceView {
	return &ElasticityPreferenceView{
		Code:                item.Code,
		Label:               text.Truncate(item.Label, 120),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		ShelfCode:           text.Truncate(item.ShelfCode, 120),
		Channel:             item.Channel,
		MarginRate:          strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityPreferenceViews(items []*ElasticityPreference) []*ElasticityPreferenceView {
	views := []*ElasticityPreferenceView{}
	for _, item := range items {
		views = append(views, ToElasticityPreferenceView(item))
	}
	return views
}

func SumElasticityPreferenceView(view *ElasticityPreferenceView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedMarginRate, nil
}

// ElasticityPreferenceCoordinator moves elasticity preferences through their life cycle and keeps a journal
// of what it did.
type ElasticityPreferenceCoordinator struct {
	Store     ElasticityPreferenceStore
	Validator *ElasticityPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityPreferenceEngine
}

func (e *ElasticityPreferenceCoordinator) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityPreferenceCoordinator) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity preference %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityPreferenceStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (e *ElasticityPreferenceCoordinator) Complete(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity preference %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityPreferenceStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (e *ElasticityPreferenceCoordinator) Estimate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity preference %v not found", code)
	}
	result := e.Engine.Price(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityPreferenceCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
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

func NewElasticityPreferenceCoordinator(store ElasticityPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *ElasticityPreferenceCoordinator {
	return &ElasticityPreferenceCoordinator{
		Store:     store,
		Validator: DefaultElasticityPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityPreferenceEngine(flagsValue),
	}
}

// NormalizeElasticityPreferenceCode puts a elasticity preference code in its canonical EP- form.
func NormalizeElasticityPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EP-") {
		return clean
	}
	return fmt.Sprintf("EP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeElasticityPreference runs the default retry policy against a probe that succeeds late.
func ProbeElasticityPreference() int {
	policy := retry.DefaultPolicy("elasticity-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
