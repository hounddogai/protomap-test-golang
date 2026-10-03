package adjustment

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

// ElasticityRollupStatus where a elasticity rollup is in its life cycle.
type ElasticityRollupStatus string

const (
	ElasticityRollupStatusCreated   ElasticityRollupStatus = "created"
	ElasticityRollupStatusValidated ElasticityRollupStatus = "validated"
	ElasticityRollupStatusPublished ElasticityRollupStatus = "published"
	ElasticityRollupStatusRetired   ElasticityRollupStatus = "retired"
)

// ElasticityRollup is one elasticity rollup, with what the planners need to act on it.
type ElasticityRollup struct {
	Code         string
	Title        string
	Attempts     int
	UnitPrice    float64
	ExternalRef  string
	PromoCode    string
	FloorValue   float64
	OwnerID      string
	LeadTimeDays int
	Maximum      float64
	Ceiling      float64
	Status       ElasticityRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityRollup) IsTerminal() bool {
	switch e.Status {
	case ElasticityRollupStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityRollup) CanMoveTo(next ElasticityRollupStatus) bool {
	switch e.Status {
	case ElasticityRollupStatusCreated:
		return next == ElasticityRollupStatusPublished
	case ElasticityRollupStatusValidated:
		switch next {
		case ElasticityRollupStatusPublished, ElasticityRollupStatusRetired:
			return true
		}
		return false
	case ElasticityRollupStatusPublished:
		switch next {
		case ElasticityRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityRollup) MoveTo(next ElasticityRollupStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity rollup %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityRollup) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Title)
}

func (e *ElasticityRollup) EffectiveVolume() float64 {
	return math.Round(float64(e.Attempts)*e.FloorValue*100) / 100
}

func (e *ElasticityRollup) Copy() *ElasticityRollup {
	return &ElasticityRollup{
		Code:         e.Code,
		Title:        e.Title,
		Attempts:     e.Attempts,
		UnitPrice:    e.UnitPrice,
		ExternalRef:  e.ExternalRef,
		PromoCode:    e.PromoCode,
		FloorValue:   e.FloorValue,
		OwnerID:      e.OwnerID,
		LeadTimeDays: e.LeadTimeDays,
		Maximum:      e.Maximum,
		Ceiling:      e.Ceiling,
		Status:       e.Status,
	}
}

func (e *ElasticityRollup) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewElasticityRollup starts a elasticity rollup in status created.
func NewElasticityRollup(code string, title string) *ElasticityRollup {
	return &ElasticityRollup{
		Code:         code,
		Title:        title,
		Attempts:     0,
		UnitPrice:    0.0,
		ExternalRef:  "",
		PromoCode:    "",
		FloorValue:   0.0,
		OwnerID:      "",
		LeadTimeDays: 0,
		Maximum:      0.0,
		Ceiling:      0.0,
		Status:       ElasticityRollupStatusCreated,
	}
}

// ElasticityRollupRule is a rule a elasticity rollup must pass. Check returns its problems, or none.
type ElasticityRollupRule interface {
	Check(item *ElasticityRollup) []string
}

type ElasticityRollupRequiredExternalRefRule struct {
	Message string
}

var _ ElasticityRollupRule = (*ElasticityRollupRequiredExternalRefRule)(nil)

func (e *ElasticityRollupRequiredExternalRefRule) Check(item *ElasticityRollup) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityRollupLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ElasticityRollupRule = (*ElasticityRollupLeadTimeDaysRangeRule)(nil)

func (e *ElasticityRollupLeadTimeDaysRangeRule) Check(item *ElasticityRollup) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityRollupTitleLengthRule struct {
	MaxLength int
}

var _ ElasticityRollupRule = (*ElasticityRollupTitleLengthRule)(nil)

func (e *ElasticityRollupTitleLengthRule) Check(item *ElasticityRollup) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityRollupRequiredPromoCodeRule struct {
	Message string
}

var _ ElasticityRollupRule = (*ElasticityRollupRequiredPromoCodeRule)(nil)

func (e *ElasticityRollupRequiredPromoCodeRule) Check(item *ElasticityRollup) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// ElasticityRollupValidator runs every rule of a elasticity rollup.
type ElasticityRollupValidator struct {
	Rules []ElasticityRollupRule
}

func (e *ElasticityRollupValidator) Validate(item *ElasticityRollup) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityRollupValidator) RequireValid(item *ElasticityRollup) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityRollupValidator) ValidateAll(items []*ElasticityRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityRollupValidator() *ElasticityRollupValidator {
	return &ElasticityRollupValidator{
		Rules: []ElasticityRollupRule{
			&ElasticityRollupRequiredExternalRefRule{Message: "elasticity rollup needs a value"},
			&ElasticityRollupLeadTimeDaysRangeRule{Min: 80, Max: 120},
			&ElasticityRollupTitleLengthRule{MaxLength: 80},
			&ElasticityRollupRequiredPromoCodeRule{Message: "elasticity rollup needs this field"},
		},
	}
}

// ElasticityRollupStore keeps elasticity rollups by code.
type ElasticityRollupStore interface {
	Find(code string) (*ElasticityRollup, bool)
	Save(item *ElasticityRollup)
	Remove(code string) bool
	List() []*ElasticityRollup
}

// MemoryElasticityRollupStore keeps records in memory, in the order they were first saved.
type MemoryElasticityRollupStore struct {
	Items map[string]*ElasticityRollup
	Order []string
}

var _ ElasticityRollupStore = (*MemoryElasticityRollupStore)(nil)

func (m *MemoryElasticityRollupStore) Find(code string) (*ElasticityRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityRollupStore) Save(item *ElasticityRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityRollupStore) Remove(code string) bool {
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

func (m *MemoryElasticityRollupStore) List() []*ElasticityRollup {
	out := []*ElasticityRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityRollupStore() ElasticityRollupStore {
	return &MemoryElasticityRollupStore{Items: map[string]*ElasticityRollup{}, Order: []string{}}
}

// CachedElasticityRollupStore serves reads from a short-lived cache in front of another store.
type CachedElasticityRollupStore struct {
	Inner  ElasticityRollupStore
	Cache  *cache.TTLCache[*ElasticityRollup]
	Hits   int
	Misses int
}

var _ ElasticityRollupStore = (*CachedElasticityRollupStore)(nil)

func (c *CachedElasticityRollupStore) Find(code string) (*ElasticityRollup, bool) {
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

func (c *CachedElasticityRollupStore) Save(item *ElasticityRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityRollupStore) List() []*ElasticityRollup {
	return c.Inner.List()
}

func NewCachedElasticityRollupStore(inner ElasticityRollupStore, ttl int, clockValue clock.Clock) ElasticityRollupStore {
	return &CachedElasticityRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityRollupQuery selects elasticity rollups. Empty fields match all.
type ElasticityRollupQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (e *ElasticityRollupQuery) Matches(item *ElasticityRollup) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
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

func (e *ElasticityRollupQuery) Apply(items []*ElasticityRollup) []*ElasticityRollup {
	matched := collections.Filter(items, func(candidate *ElasticityRollup) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityRollups(store ElasticityRollupStore, query *ElasticityRollupQuery) []*ElasticityRollup {
	return query.Apply(store.List())
}

// ElasticityRollupModifier is one step of the elasticity rollup calculation.
type ElasticityRollupModifier interface {
	Describe() string
	Adjust(item *ElasticityRollup, value float64) float64
}

type ElasticityRollupCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityRollupModifier = (*ElasticityRollupCeilingOffsetAdjuster)(nil)

func (e *ElasticityRollupCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", e.Weight)
}

func (e *ElasticityRollupCeilingOffsetAdjuster) Adjust(item *ElasticityRollup, value float64) float64 {
	return value + item.Ceiling*e.Weight
}

type FlaggedElasticityRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityRollupModifier = (*FlaggedElasticityRollupAdjuster)(nil)

func (f *FlaggedElasticityRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityRollupAdjuster) Adjust(item *ElasticityRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleElasticityRollupAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityRollupModifier = (*TitleElasticityRollupAdjuster)(nil)

func (tera *TitleElasticityRollupAdjuster) Describe() string {
	return "by title"
}

func (tera *TitleElasticityRollupAdjuster) Adjust(item *ElasticityRollup, value float64) float64 {
	factor, ok := tera.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingElasticityRollupAdjuster struct {
	Step float64
}

var _ ElasticityRollupModifier = (*RoundingElasticityRollupAdjuster)(nil)

func (r *RoundingElasticityRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityRollupAdjuster) Adjust(item *ElasticityRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumElasticityRollupAdjuster struct {
	Minimum float64
}

var _ ElasticityRollupModifier = (*MinimumElasticityRollupAdjuster)(nil)

func (m *MinimumElasticityRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityRollupAdjuster) Adjust(item *ElasticityRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ElasticityRollupEngine runs the elasticity rollup steps in order and keeps a trace of each.
type ElasticityRollupEngine struct {
	Steps   []ElasticityRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityRollupEngine) Run(item *ElasticityRollup) float64 {
	current := item.EffectiveVolume()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityRollupEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityRollupEngine) EvaluateAll(items []*ElasticityRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultElasticityRollupEngine(flagsValue *flags.Registry) *ElasticityRollupEngine {
	return &ElasticityRollupEngine{
		Steps: []ElasticityRollupModifier{
			&ElasticityRollupCeilingOffsetAdjuster{Weight: 1.28},
			&FlaggedElasticityRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-rollup-rolling",
				Percent: -8.7,
			},
			&TitleElasticityRollupAdjuster{Factors: map[string]float64{"east": 0.85}},
			&RoundingElasticityRollupAdjuster{Step: 1.0},
			&MinimumElasticityRollupAdjuster{Minimum: 30.7},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 73356.2,
	}
}

// ElasticityRollupView how screens and exports show a elasticity rollup.
type ElasticityRollupView struct {
	Code             string
	Title            string
	Attempts         string
	UnitPriceText    string
	ExternalRef      string
	PromoCodeText    string
	FloorValue       string
	OwnerID          string
	LeadTimeDaysText string
	Maximum          string
	Ceiling          string
	StatusLabel      string
}

func ToElasticityRollupView(item *ElasticityRollup) *ElasticityRollupView {
	return &ElasticityRollupView{
		Code:             text.Truncate(item.Code, 40),
		Title:            text.Truncate(item.Title, 120),
		Attempts:         strconv.Itoa(item.Attempts),
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExternalRef:      item.ExternalRef,
		PromoCodeText:    item.PromoCode,
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		OwnerID:          item.OwnerID,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityRollupViews(items []*ElasticityRollup) []*ElasticityRollupView {
	views := []*ElasticityRollupView{}
	for _, item := range items {
		views = append(views, ToElasticityRollupView(item))
	}
	return views
}

func SumElasticityRollupView(view *ElasticityRollupView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedAttempts) + parsedUnitPrice + parsedFloorValue, nil
}

// ElasticityRollupCoordinator moves elasticity rollups through their life cycle and keeps a journal of what
// it did.
type ElasticityRollupCoordinator struct {
	Store     ElasticityRollupStore
	Validator *ElasticityRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityRollupEngine
}

func (e *ElasticityRollupCoordinator) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityRollupCoordinator) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity rollup %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityRollupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticityRollupCoordinator) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity rollup %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityRollupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticityRollupCoordinator) Score(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity rollup %v not found", code)
	}
	result := e.Engine.Run(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityRollupCoordinator) ReviewStale(cutoff int) int {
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

func NewElasticityRollupCoordinator(store ElasticityRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ElasticityRollupCoordinator {
	return &ElasticityRollupCoordinator{
		Store:     store,
		Validator: DefaultElasticityRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityRollupEngine(flagsValue),
	}
}

// NormalizeElasticityRollupCode puts a elasticity rollup code in its canonical ER- form.
func NormalizeElasticityRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ER-") {
		return clean
	}
	return fmt.Sprintf("ER-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ElasticityRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyElasticityRollup names the band a elasticity rollup score falls in.
func ClassifyElasticityRollup(score float64) string {
	if score < 11.9 {
		return "watch"
	}
	if score < 38.0 {
		return "medium"
	}
	return "high"
}
