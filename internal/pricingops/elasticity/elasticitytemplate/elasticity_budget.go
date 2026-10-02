package elasticitytemplate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityBudgetStatus where a elasticity budget is in its life cycle.
type ElasticityBudgetStatus string

const (
	ElasticityBudgetStatusPlanned    ElasticityBudgetStatus = "planned"
	ElasticityBudgetStatusScheduled  ElasticityBudgetStatus = "scheduled"
	ElasticityBudgetStatusInProgress ElasticityBudgetStatus = "in_progress"
	ElasticityBudgetStatusCompleted  ElasticityBudgetStatus = "completed"
	ElasticityBudgetStatusCancelled  ElasticityBudgetStatus = "cancelled"
)

// ElasticityBudget is one elasticity budget, with what the planners need to act on it.
type ElasticityBudget struct {
	Code       string
	Label      string
	Locale     string
	ListPrice  float64
	PackSize   int
	Brand      string
	MarginRate float64
	StartsAt   int
	Archived   bool
	Aisle      string
	StoreID    string
	Status     ElasticityBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityBudget) IsTerminal() bool {
	switch e.Status {
	case ElasticityBudgetStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityBudget) CanMoveTo(next ElasticityBudgetStatus) bool {
	switch e.Status {
	case ElasticityBudgetStatusPlanned:
		return next == ElasticityBudgetStatusInProgress || next == ElasticityBudgetStatusCancelled
	case ElasticityBudgetStatusScheduled:
		switch next {
		case ElasticityBudgetStatusCompleted, ElasticityBudgetStatusCancelled:
			return true
		}
		return false
	case ElasticityBudgetStatusInProgress:
		return next == ElasticityBudgetStatusCancelled
	case ElasticityBudgetStatusCompleted:
		switch next {
		case ElasticityBudgetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityBudget) MoveTo(next ElasticityBudgetStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity budget %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.StartsAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityBudget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Label)
}

func (e *ElasticityBudget) ProjectedLoad() float64 {
	return math.Round((float64(e.PackSize)+e.MarginRate)*100) / 100
}

func (e *ElasticityBudget) Copy() *ElasticityBudget {
	return &ElasticityBudget{
		Code:       e.Code,
		Label:      e.Label,
		Locale:     e.Locale,
		ListPrice:  e.ListPrice,
		PackSize:   e.PackSize,
		Brand:      e.Brand,
		MarginRate: e.MarginRate,
		StartsAt:   e.StartsAt,
		Archived:   e.Archived,
		Aisle:      e.Aisle,
		StoreID:    e.StoreID,
		Status:     e.Status,
	}
}

func (e *ElasticityBudget) GroupKey() string {
	return text.Normalize(e.Locale)
}

// NewElasticityBudget starts a elasticity budget in status planned.
func NewElasticityBudget(code string, label string) *ElasticityBudget {
	return &ElasticityBudget{
		Code:       code,
		Label:      label,
		Locale:     "",
		ListPrice:  0.0,
		PackSize:   0,
		Brand:      "",
		MarginRate: 0.0,
		StartsAt:   0,
		Archived:   false,
		Aisle:      "",
		StoreID:    "",
		Status:     ElasticityBudgetStatusPlanned,
	}
}

// ElasticityBudgetRule is a rule a elasticity budget must pass. Check returns its problems, or none.
type ElasticityBudgetRule interface {
	Check(item *ElasticityBudget) []string
}

type ElasticityBudgetRequiredLabelRule struct {
	Message string
}

var _ ElasticityBudgetRule = (*ElasticityBudgetRequiredLabelRule)(nil)

func (e *ElasticityBudgetRequiredLabelRule) Check(item *ElasticityBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityBudgetPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ElasticityBudgetRule = (*ElasticityBudgetPackSizeRangeRule)(nil)

func (e *ElasticityBudgetPackSizeRangeRule) Check(item *ElasticityBudget) []string {
	value := item.PackSize
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityBudgetBrandLengthRule struct {
	MaxLength int
}

var _ ElasticityBudgetRule = (*ElasticityBudgetBrandLengthRule)(nil)

func (e *ElasticityBudgetBrandLengthRule) Check(item *ElasticityBudget) []string {
	size := len(item.Brand)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityBudgetRequiredBrandRule struct {
	Message string
}

var _ ElasticityBudgetRule = (*ElasticityBudgetRequiredBrandRule)(nil)

func (e *ElasticityBudgetRequiredBrandRule) Check(item *ElasticityBudget) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// ElasticityBudgetValidator runs every rule of a elasticity budget.
type ElasticityBudgetValidator struct {
	Rules []ElasticityBudgetRule
}

func (e *ElasticityBudgetValidator) Validate(item *ElasticityBudget) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityBudgetValidator) RequireValid(item *ElasticityBudget) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityBudgetValidator) ValidateAll(items []*ElasticityBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityBudgetValidator() *ElasticityBudgetValidator {
	return &ElasticityBudgetValidator{
		Rules: []ElasticityBudgetRule{
			&ElasticityBudgetRequiredLabelRule{Message: "elasticity budget needs a value"},
			&ElasticityBudgetPackSizeRangeRule{Min: 64, Max: 120},
			&ElasticityBudgetBrandLengthRule{MaxLength: 1000},
			&ElasticityBudgetRequiredBrandRule{Message: "elasticity budget needs this field"},
		},
	}
}

// ElasticityBudgetStore keeps elasticity budgets by code.
type ElasticityBudgetStore interface {
	Find(code string) (*ElasticityBudget, bool)
	Save(item *ElasticityBudget)
	Remove(code string) bool
	List() []*ElasticityBudget
}

// MemoryElasticityBudgetStore keeps records in memory, in the order they were first saved.
type MemoryElasticityBudgetStore struct {
	Items map[string]*ElasticityBudget
	Order []string
}

var _ ElasticityBudgetStore = (*MemoryElasticityBudgetStore)(nil)

func (m *MemoryElasticityBudgetStore) Find(code string) (*ElasticityBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityBudgetStore) Save(item *ElasticityBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityBudgetStore) Remove(code string) bool {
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

func (m *MemoryElasticityBudgetStore) List() []*ElasticityBudget {
	out := []*ElasticityBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityBudgetStore() ElasticityBudgetStore {
	return &MemoryElasticityBudgetStore{Items: map[string]*ElasticityBudget{}, Order: []string{}}
}

// CachedElasticityBudgetStore serves reads from a short-lived cache in front of another store.
type CachedElasticityBudgetStore struct {
	Inner  ElasticityBudgetStore
	Cache  *cache.TTLCache[*ElasticityBudget]
	Hits   int
	Misses int
}

var _ ElasticityBudgetStore = (*CachedElasticityBudgetStore)(nil)

func (c *CachedElasticityBudgetStore) Find(code string) (*ElasticityBudget, bool) {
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

func (c *CachedElasticityBudgetStore) Save(item *ElasticityBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityBudgetStore) List() []*ElasticityBudget {
	return c.Inner.List()
}

func NewCachedElasticityBudgetStore(inner ElasticityBudgetStore, ttl int, clockValue clock.Clock) ElasticityBudgetStore {
	return &CachedElasticityBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityBudgetQuery selects elasticity budgets. Empty fields match all.
type ElasticityBudgetQuery struct {
	Locale        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (e *ElasticityBudgetQuery) Matches(item *ElasticityBudget) bool {
	if e.Locale != "" && text.Normalize(item.Locale) != text.Normalize(e.Locale) {
		return false
	}
	if item.MarginRate < e.MinMarginRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityBudgetQuery) Apply(items []*ElasticityBudget) []*ElasticityBudget {
	matched := collections.Filter(items, func(candidate *ElasticityBudget) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityBudgets(store ElasticityBudgetStore, query *ElasticityBudgetQuery) []*ElasticityBudget {
	return query.Apply(store.List())
}

// ElasticityBudgetAdjuster is one step of the elasticity budget calculation.
type ElasticityBudgetAdjuster interface {
	Describe() string
	Adjust(item *ElasticityBudget, value float64) float64
}

type LocaleElasticityBudgetAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityBudgetAdjuster = (*LocaleElasticityBudgetAdjuster)(nil)

func (l *LocaleElasticityBudgetAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleElasticityBudgetAdjuster) Adjust(item *ElasticityBudget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapElasticityBudgetAdjuster struct {
	Cap float64
}

var _ ElasticityBudgetAdjuster = (*CapElasticityBudgetAdjuster)(nil)

func (c *CapElasticityBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityBudgetAdjuster) Adjust(item *ElasticityBudget, value float64) float64 {
	return min(value, c.Cap)
}

type ElasticityBudgetPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityBudgetAdjuster = (*ElasticityBudgetPackSizeOffsetAdjuster)(nil)

func (e *ElasticityBudgetPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", e.Weight)
}

func (e *ElasticityBudgetPackSizeOffsetAdjuster) Adjust(item *ElasticityBudget, value float64) float64 {
	return value + float64(item.PackSize)*e.Weight
}

type RoundingElasticityBudgetAdjuster struct {
	Step float64
}

var _ ElasticityBudgetAdjuster = (*RoundingElasticityBudgetAdjuster)(nil)

func (r *RoundingElasticityBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityBudgetAdjuster) Adjust(item *ElasticityBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ElasticityBudgetEngine runs the elasticity budget steps in order and keeps a trace of each.
type ElasticityBudgetEngine struct {
	Steps   []ElasticityBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityBudgetEngine) Evaluate(item *ElasticityBudget) float64 {
	current := item.ProjectedLoad()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityBudgetEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityBudgetEngine) EvaluateAll(items []*ElasticityBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultElasticityBudgetEngine() *ElasticityBudgetEngine {
	return &ElasticityBudgetEngine{
		Steps: []ElasticityBudgetAdjuster{
			&LocaleElasticityBudgetAdjuster{Factors: map[string]float64{"retail": 1.25, "east": 1.19}},
			&CapElasticityBudgetAdjuster{Cap: 43283.0},
			&ElasticityBudgetPackSizeOffsetAdjuster{Weight: 0.68},
			&RoundingElasticityBudgetAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 78518.7,
	}
}

// ElasticityBudgetView how screens and exports show a elasticity budget.
type ElasticityBudgetView struct {
	Code        string
	Label       string
	LocaleText  string
	ListPrice   string
	PackSize    string
	BrandText   string
	MarginRate  string
	StartsAt    string
	Archived    string
	Aisle       string
	StoreID     string
	StatusLabel string
}

func ToElasticityBudgetView(item *ElasticityBudget) *ElasticityBudgetView {
	return &ElasticityBudgetView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		LocaleText:  item.Locale,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		BrandText:   text.Truncate(item.Brand, 40),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Aisle:       item.Aisle,
		StoreID:     item.StoreID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityBudgetViews(items []*ElasticityBudget) []*ElasticityBudgetView {
	views := []*ElasticityBudgetView{}
	for _, item := range items {
		views = append(views, ToElasticityBudgetView(item))
	}
	return views
}

func SumElasticityBudgetView(view *ElasticityBudgetView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedListPrice + float64(parsedPackSize) + parsedMarginRate, nil
}

// ElasticityBudgetDesk moves elasticity budgets through their life cycle and keeps a journal of what it did.
type ElasticityBudgetDesk struct {
	Store     ElasticityBudgetStore
	Validator *ElasticityBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityBudgetEngine
}

func (e *ElasticityBudgetDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityBudgetDesk) Submit(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity budget %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityBudgetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (e *ElasticityBudgetDesk) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity budget %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityBudgetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (e *ElasticityBudgetDesk) Quote(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity budget %v not found", code)
	}
	result := e.Engine.Evaluate(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityBudgetDesk) Sweep(cutoff int) int {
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

func NewElasticityBudgetDesk(store ElasticityBudgetStore, clockValue clock.Clock) *ElasticityBudgetDesk {
	return &ElasticityBudgetDesk{
		Store:     store,
		Validator: DefaultElasticityBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityBudgetEngine(),
	}
}

func ElasticityBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeElasticityBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ElasticityBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
