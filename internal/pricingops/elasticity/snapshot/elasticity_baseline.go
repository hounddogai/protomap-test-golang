package snapshot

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

// ElasticityBaselineStatus where a elasticity baseline is in its life cycle.
type ElasticityBaselineStatus string

const (
	ElasticityBaselineStatusPlanned    ElasticityBaselineStatus = "planned"
	ElasticityBaselineStatusScheduled  ElasticityBaselineStatus = "scheduled"
	ElasticityBaselineStatusInProgress ElasticityBaselineStatus = "in_progress"
	ElasticityBaselineStatusCompleted  ElasticityBaselineStatus = "completed"
	ElasticityBaselineStatusCancelled  ElasticityBaselineStatus = "cancelled"
)

// ElasticityBaseline is the record of a elasticity baseline and its current status.
type ElasticityBaseline struct {
	Code      string
	Title     string
	StoreID   string
	Pinned    bool
	UnitPrice float64
	ExpiresAt int
	Status    ElasticityBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityBaseline) IsTerminal() bool {
	switch e.Status {
	case ElasticityBaselineStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityBaseline) CanMoveTo(next ElasticityBaselineStatus) bool {
	switch e.Status {
	case ElasticityBaselineStatusPlanned:
		return next == ElasticityBaselineStatusCancelled
	case ElasticityBaselineStatusScheduled:
		return next == ElasticityBaselineStatusInProgress || next == ElasticityBaselineStatusCompleted
	case ElasticityBaselineStatusInProgress:
		switch next {
		case ElasticityBaselineStatusCompleted, ElasticityBaselineStatusCancelled:
			return true
		}
		return false
	case ElasticityBaselineStatusCompleted:
		return next == ElasticityBaselineStatusCancelled
	}
	return false
}

func (e *ElasticityBaseline) MoveTo(next ElasticityBaselineStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity baseline %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityBaseline) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Title)
}

func (e *ElasticityBaseline) EffectiveVolume() float64 {
	return math.Round((float64(e.ExpiresAt)+e.UnitPrice)*100) / 100
}

func (e *ElasticityBaseline) Copy() *ElasticityBaseline {
	return &ElasticityBaseline{
		Code:      e.Code,
		Title:     e.Title,
		StoreID:   e.StoreID,
		Pinned:    e.Pinned,
		UnitPrice: e.UnitPrice,
		ExpiresAt: e.ExpiresAt,
		Status:    e.Status,
	}
}

func (e *ElasticityBaseline) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewElasticityBaseline starts a elasticity baseline in status planned.
func NewElasticityBaseline(code string, title string) *ElasticityBaseline {
	return &ElasticityBaseline{
		Code:      code,
		Title:     title,
		StoreID:   "",
		Pinned:    false,
		UnitPrice: 0.0,
		ExpiresAt: 0,
		Status:    ElasticityBaselineStatusPlanned,
	}
}

// ElasticityBaselineRule is a rule a elasticity baseline must pass. Check returns its problems, or none.
type ElasticityBaselineRule interface {
	Check(item *ElasticityBaseline) []string
}

type ElasticityBaselineCodePrefixRule struct {
	Prefix string
}

var _ ElasticityBaselineRule = (*ElasticityBaselineCodePrefixRule)(nil)

func (e *ElasticityBaselineCodePrefixRule) Check(item *ElasticityBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type ElasticityBaselineUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityBaselineRule = (*ElasticityBaselineUnitPriceRangeRule)(nil)

func (e *ElasticityBaselineUnitPriceRangeRule) Check(item *ElasticityBaseline) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityBaselineAllowedStoreIDRule struct {
	Allowed []string
}

var _ ElasticityBaselineRule = (*ElasticityBaselineAllowedStoreIDRule)(nil)

func (e *ElasticityBaselineAllowedStoreIDRule) Check(item *ElasticityBaseline) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is missing", item.StoreID)}
	}
	return []string{}
}

type ElasticityBaselinePinnedGuardRule struct {
	Limit float64
}

var _ ElasticityBaselineRule = (*ElasticityBaselinePinnedGuardRule)(nil)

func (e *ElasticityBaselinePinnedGuardRule) Check(item *ElasticityBaseline) []string {
	if item.Pinned && item.UnitPrice > e.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while pinned", item.UnitPrice, e.Limit)}
	}
	return []string{}
}

// ElasticityBaselineValidator runs every rule of a elasticity baseline.
type ElasticityBaselineValidator struct {
	Rules []ElasticityBaselineRule
}

func (e *ElasticityBaselineValidator) Validate(item *ElasticityBaseline) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityBaselineValidator) RequireValid(item *ElasticityBaseline) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityBaselineValidator) ValidateAll(items []*ElasticityBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityBaselineValidator() *ElasticityBaselineValidator {
	return &ElasticityBaselineValidator{
		Rules: []ElasticityBaselineRule{
			&ElasticityBaselineCodePrefixRule{Prefix: "Q"},
			&ElasticityBaselineUnitPriceRangeRule{Min: 5.2, Max: 3729.1},
			&ElasticityBaselineAllowedStoreIDRule{Allowed: []string{"seasonal"}},
			&ElasticityBaselinePinnedGuardRule{Limit: 7.8},
		},
	}
}

// ElasticityBaselineStore keeps elasticity baselines by code.
type ElasticityBaselineStore interface {
	Find(code string) (*ElasticityBaseline, bool)
	Save(item *ElasticityBaseline)
	Remove(code string) bool
	List() []*ElasticityBaseline
}

// MemoryElasticityBaselineStore keeps records in memory, in the order they were first saved.
type MemoryElasticityBaselineStore struct {
	Items map[string]*ElasticityBaseline
	Order []string
}

var _ ElasticityBaselineStore = (*MemoryElasticityBaselineStore)(nil)

func (m *MemoryElasticityBaselineStore) Find(code string) (*ElasticityBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityBaselineStore) Save(item *ElasticityBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityBaselineStore) Remove(code string) bool {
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

func (m *MemoryElasticityBaselineStore) List() []*ElasticityBaseline {
	out := []*ElasticityBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityBaselineStore() ElasticityBaselineStore {
	return &MemoryElasticityBaselineStore{Items: map[string]*ElasticityBaseline{}, Order: []string{}}
}

// CachedElasticityBaselineStore serves reads from a short-lived cache in front of another store.
type CachedElasticityBaselineStore struct {
	Inner  ElasticityBaselineStore
	Cache  *cache.TTLCache[*ElasticityBaseline]
	Hits   int
	Misses int
}

var _ ElasticityBaselineStore = (*CachedElasticityBaselineStore)(nil)

func (c *CachedElasticityBaselineStore) Find(code string) (*ElasticityBaseline, bool) {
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

func (c *CachedElasticityBaselineStore) Save(item *ElasticityBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityBaselineStore) List() []*ElasticityBaseline {
	return c.Inner.List()
}

func NewCachedElasticityBaselineStore(inner ElasticityBaselineStore, ttl int, clockValue clock.Clock) ElasticityBaselineStore {
	return &CachedElasticityBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityBaselineQuery selects elasticity baselines. Empty fields match all.
type ElasticityBaselineQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (e *ElasticityBaselineQuery) Matches(item *ElasticityBaseline) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.UnitPrice < e.MinUnitPrice {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityBaselineQuery) Apply(items []*ElasticityBaseline) []*ElasticityBaseline {
	matched := collections.Filter(items, func(candidate *ElasticityBaseline) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityBaselines(store ElasticityBaselineStore, query *ElasticityBaselineQuery) []*ElasticityBaseline {
	return query.Apply(store.List())
}

// ElasticityBaselineStep is one step of the elasticity baseline calculation.
type ElasticityBaselineStep interface {
	Describe() string
	Adjust(item *ElasticityBaseline, value float64) float64
}

type TitleElasticityBaselineAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityBaselineStep = (*TitleElasticityBaselineAdjuster)(nil)

func (teba *TitleElasticityBaselineAdjuster) Describe() string {
	return "by title"
}

func (teba *TitleElasticityBaselineAdjuster) Adjust(item *ElasticityBaseline, value float64) float64 {
	factor, ok := teba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumElasticityBaselineAdjuster struct {
	Minimum float64
}

var _ ElasticityBaselineStep = (*MinimumElasticityBaselineAdjuster)(nil)

func (m *MinimumElasticityBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityBaselineAdjuster) Adjust(item *ElasticityBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapElasticityBaselineAdjuster struct {
	Cap float64
}

var _ ElasticityBaselineStep = (*CapElasticityBaselineAdjuster)(nil)

func (c *CapElasticityBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityBaselineAdjuster) Adjust(item *ElasticityBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// ElasticityBaselineEngine runs the elasticity baseline steps in order and keeps a trace of each.
type ElasticityBaselineEngine struct {
	Steps   []ElasticityBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityBaselineEngine) Run(item *ElasticityBaseline) float64 {
	current := item.EffectiveVolume()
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

func (e *ElasticityBaselineEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityBaselineEngine) EvaluateAll(items []*ElasticityBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultElasticityBaselineEngine() *ElasticityBaselineEngine {
	return &ElasticityBaselineEngine{
		Steps: []ElasticityBaselineStep{
			&TitleElasticityBaselineAdjuster{
				Factors: map[string]float64{"north": 0.96, "east": 0.85, "south": 1.35},
			},
			&MinimumElasticityBaselineAdjuster{Minimum: 44.2},
			&CapElasticityBaselineAdjuster{Cap: 14614.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 61763.9,
	}
}

// ElasticityBaselineView how screens and exports show a elasticity baseline.
type ElasticityBaselineView struct {
	CodeText    string
	Title       string
	StoreID     string
	PinnedText  string
	UnitPrice   string
	ExpiresAt   string
	StatusLabel string
}

func ToElasticityBaselineView(item *ElasticityBaseline) *ElasticityBaselineView {
	return &ElasticityBaselineView{
		CodeText:    item.Code,
		Title:       item.Title,
		StoreID:     text.Truncate(item.StoreID, 80),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityBaselineViews(items []*ElasticityBaseline) []*ElasticityBaselineView {
	views := []*ElasticityBaselineView{}
	for _, item := range items {
		views = append(views, ToElasticityBaselineView(item))
	}
	return views
}

func SumElasticityBaselineView(view *ElasticityBaselineView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedUnitPrice + float64(parsedExpiresAt), nil
}

// ElasticityBaselineWorkflow moves elasticity baselines through their life cycle and keeps a journal of what
// it did.
type ElasticityBaselineWorkflow struct {
	Store     ElasticityBaselineStore
	Validator *ElasticityBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityBaselineEngine
}

func (e *ElasticityBaselineWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityBaselineWorkflow) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity baseline %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityBaselineStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (e *ElasticityBaselineWorkflow) Complete(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity baseline %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityBaselineStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (e *ElasticityBaselineWorkflow) Score(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity baseline %v not found", code)
	}
	result := e.Engine.Run(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityBaselineWorkflow) Audit(cutoff int) int {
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

func NewElasticityBaselineWorkflow(store ElasticityBaselineStore, clockValue clock.Clock) *ElasticityBaselineWorkflow {
	return &ElasticityBaselineWorkflow{
		Store:     store,
		Validator: DefaultElasticityBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityBaselineEngine(),
	}
}

func ElasticityBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyElasticityBaseline names the band a elasticity baseline score falls in.
func ClassifyElasticityBaseline(score float64) string {
	if score < 25.4 {
		return "medium"
	}
	if score < 72.6 {
		return "high"
	}
	if score < 79.4 {
		return "minimal"
	}
	return "critical"
}

// ProbeElasticityBaseline runs the default retry policy against a probe that succeeds late.
func ProbeElasticityBaseline() int {
	policy := retry.DefaultPolicy("elasticity-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeElasticityBaselineCode puts a elasticity baseline code in its canonical EB- form.
func NormalizeElasticityBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EB-") {
		return clean
	}
	return fmt.Sprintf("EB-%v", strings.ReplaceAll(clean, " ", "-"))
}
