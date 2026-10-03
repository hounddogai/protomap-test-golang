package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationOverrideStatus where a allocation override is in its life cycle.
type AllocationOverrideStatus string

const (
	AllocationOverrideStatusPlanned    AllocationOverrideStatus = "planned"
	AllocationOverrideStatusScheduled  AllocationOverrideStatus = "scheduled"
	AllocationOverrideStatusInProgress AllocationOverrideStatus = "in_progress"
	AllocationOverrideStatusCompleted  AllocationOverrideStatus = "completed"
	AllocationOverrideStatusCancelled  AllocationOverrideStatus = "cancelled"
)

// AllocationOverride is a allocation override. Its code is unique within a tenant.
type AllocationOverride struct {
	Code     string
	Title    string
	Notes    string
	Discount float64
	Pinned   bool
	Status   AllocationOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationOverride) IsTerminal() bool {
	switch a.Status {
	case AllocationOverrideStatusCancelled:
		return true
	}
	return false
}

func (a *AllocationOverride) CanMoveTo(next AllocationOverrideStatus) bool {
	switch a.Status {
	case AllocationOverrideStatusPlanned:
		return next == AllocationOverrideStatusCancelled
	case AllocationOverrideStatusScheduled:
		return next == AllocationOverrideStatusInProgress
	case AllocationOverrideStatusInProgress:
		switch next {
		case AllocationOverrideStatusCompleted, AllocationOverrideStatusCancelled:
			return true
		}
		return false
	case AllocationOverrideStatusCompleted:
		return next == AllocationOverrideStatusCancelled
	}
	return false
}

func (a *AllocationOverride) MoveTo(next AllocationOverrideStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation override %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationOverride) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AllocationOverride) MeasuredValue() float64 {
	return a.Discount
}

func (a *AllocationOverride) Copy() *AllocationOverride {
	return &AllocationOverride{
		Code:     a.Code,
		Title:    a.Title,
		Notes:    a.Notes,
		Discount: a.Discount,
		Pinned:   a.Pinned,
		Status:   a.Status,
	}
}

func (a *AllocationOverride) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAllocationOverride starts a allocation override in status planned.
func NewAllocationOverride(code string, title string) *AllocationOverride {
	return &AllocationOverride{
		Code:     code,
		Title:    title,
		Notes:    "",
		Discount: 0.0,
		Pinned:   false,
		Status:   AllocationOverrideStatusPlanned,
	}
}

// AllocationOverrideRule is a rule a allocation override must pass. Check returns its problems, or none.
type AllocationOverrideRule interface {
	Check(item *AllocationOverride) []string
}

type AllocationOverrideAllowedTitleRule struct {
	Allowed []string
}

var _ AllocationOverrideRule = (*AllocationOverrideAllowedTitleRule)(nil)

func (a *AllocationOverrideAllowedTitleRule) Check(item *AllocationOverride) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

type AllocationOverridePinnedGuardRule struct {
	Limit float64
}

var _ AllocationOverrideRule = (*AllocationOverridePinnedGuardRule)(nil)

func (a *AllocationOverridePinnedGuardRule) Check(item *AllocationOverride) []string {
	if item.Pinned && item.Discount > a.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while pinned", item.Discount, a.Limit)}
	}
	return []string{}
}

type AllocationOverrideRequiredCodeRule struct {
	Message string
}

var _ AllocationOverrideRule = (*AllocationOverrideRequiredCodeRule)(nil)

func (a *AllocationOverrideRequiredCodeRule) Check(item *AllocationOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationOverrideValidator runs every rule of a allocation override.
type AllocationOverrideValidator struct {
	Rules []AllocationOverrideRule
}

func (a *AllocationOverrideValidator) Validate(item *AllocationOverride) []string {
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

func (a *AllocationOverrideValidator) RequireValid(item *AllocationOverride) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationOverrideValidator) ValidateAll(items []*AllocationOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationOverrideValidator() *AllocationOverrideValidator {
	return &AllocationOverrideValidator{
		Rules: []AllocationOverrideRule{
			&AllocationOverrideAllowedTitleRule{Allowed: []string{}},
			&AllocationOverridePinnedGuardRule{Limit: 9.6},
			&AllocationOverrideRequiredCodeRule{Message: "allocation override needs a value"},
		},
	}
}

// AllocationOverrideStore keeps allocation overrides by code.
type AllocationOverrideStore interface {
	Find(code string) (*AllocationOverride, bool)
	Save(item *AllocationOverride)
	Remove(code string) bool
	List() []*AllocationOverride
}

// MemoryAllocationOverrideStore keeps records in memory, in the order they were first saved.
type MemoryAllocationOverrideStore struct {
	Items map[string]*AllocationOverride
	Order []string
}

var _ AllocationOverrideStore = (*MemoryAllocationOverrideStore)(nil)

func (m *MemoryAllocationOverrideStore) Find(code string) (*AllocationOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationOverrideStore) Save(item *AllocationOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationOverrideStore) Remove(code string) bool {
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

func (m *MemoryAllocationOverrideStore) List() []*AllocationOverride {
	out := []*AllocationOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationOverrideStore() AllocationOverrideStore {
	return &MemoryAllocationOverrideStore{Items: map[string]*AllocationOverride{}, Order: []string{}}
}

// CachedAllocationOverrideStore serves reads from a short-lived cache in front of another store.
type CachedAllocationOverrideStore struct {
	Inner  AllocationOverrideStore
	Cache  *cache.TTLCache[*AllocationOverride]
	Hits   int
	Misses int
}

var _ AllocationOverrideStore = (*CachedAllocationOverrideStore)(nil)

func (c *CachedAllocationOverrideStore) Find(code string) (*AllocationOverride, bool) {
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

func (c *CachedAllocationOverrideStore) Save(item *AllocationOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationOverrideStore) List() []*AllocationOverride {
	return c.Inner.List()
}

func NewCachedAllocationOverrideStore(inner AllocationOverrideStore, ttl int, clockValue clock.Clock) AllocationOverrideStore {
	return &CachedAllocationOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationOverride](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationOverrideQuery selects allocation overrides. Empty fields match all.
type AllocationOverrideQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (a *AllocationOverrideQuery) Matches(item *AllocationOverride) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Discount < a.MinDiscount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationOverrideQuery) Apply(items []*AllocationOverride) []*AllocationOverride {
	matched := collections.Filter(items, func(candidate *AllocationOverride) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationOverrides(store AllocationOverrideStore, query *AllocationOverrideQuery) []*AllocationOverride {
	return query.Apply(store.List())
}

// AllocationOverrideFactor is one step of the allocation override calculation.
type AllocationOverrideFactor interface {
	Describe() string
	Adjust(item *AllocationOverride, value float64) float64
}

type AllocationOverrideDiscountOffsetAdjuster struct {
	Weight float64
}

var _ AllocationOverrideFactor = (*AllocationOverrideDiscountOffsetAdjuster)(nil)

func (a *AllocationOverrideDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", a.Weight)
}

func (a *AllocationOverrideDiscountOffsetAdjuster) Adjust(item *AllocationOverride, value float64) float64 {
	return value + item.Discount*a.Weight
}

type RoundingAllocationOverrideAdjuster struct {
	Step float64
}

var _ AllocationOverrideFactor = (*RoundingAllocationOverrideAdjuster)(nil)

func (r *RoundingAllocationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationOverrideAdjuster) Adjust(item *AllocationOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleAllocationOverrideAdjuster struct {
	Factors map[string]float64
}

var _ AllocationOverrideFactor = (*TitleAllocationOverrideAdjuster)(nil)

func (taoa *TitleAllocationOverrideAdjuster) Describe() string {
	return "by title"
}

func (taoa *TitleAllocationOverrideAdjuster) Adjust(item *AllocationOverride, value float64) float64 {
	factor, ok := taoa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationOverrideEngine runs the allocation override steps in order and keeps a trace of each.
type AllocationOverrideEngine struct {
	Steps   []AllocationOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationOverrideEngine) Compute(item *AllocationOverride) float64 {
	current := item.MeasuredValue()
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

func (a *AllocationOverrideEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationOverrideEngine) EvaluateAll(items []*AllocationOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAllocationOverrideEngine() *AllocationOverrideEngine {
	return &AllocationOverrideEngine{
		Steps: []AllocationOverrideFactor{
			&AllocationOverrideDiscountOffsetAdjuster{Weight: 1.54},
			&RoundingAllocationOverrideAdjuster{Step: 0.05},
			&TitleAllocationOverrideAdjuster{Factors: map[string]float64{"east": 1.03, "retail": 0.92}},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 12585.5,
	}
}

// AllocationOverrideView how screens and exports show a allocation override.
type AllocationOverrideView struct {
	Code         string
	Title        string
	NotesText    string
	DiscountText string
	PinnedText   string
	StatusLabel  string
}

func ToAllocationOverrideView(item *AllocationOverride) *AllocationOverrideView {
	return &AllocationOverrideView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 64),
		NotesText:    item.Notes,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationOverrideViews(items []*AllocationOverride) []*AllocationOverrideView {
	views := []*AllocationOverrideView{}
	for _, item := range items {
		views = append(views, ToAllocationOverrideView(item))
	}
	return views
}

func SumAllocationOverrideView(view *AllocationOverrideView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// AllocationOverrideService moves allocation overrides through their life cycle and keeps a journal of what
// it did.
type AllocationOverrideService struct {
	Store     AllocationOverrideStore
	Validator *AllocationOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationOverrideEngine
}

func (a *AllocationOverrideService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationOverrideService) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation override %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationOverrideStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AllocationOverrideService) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation override %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationOverrideStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AllocationOverrideService) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation override %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationOverrideService) ReviewStale(cutoff int) int {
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

func NewAllocationOverrideService(store AllocationOverrideStore, clockValue clock.Clock) *AllocationOverrideService {
	return &AllocationOverrideService{
		Store:     store,
		Validator: DefaultAllocationOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationOverrideEngine(),
	}
}

// AllocationOverrideBudgetFit counts how many amounts fit in a budget of 11481.0, in order.
func AllocationOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11481.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AllocationOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func AllocationOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAllocationOverrideCode puts a allocation override code in its canonical AO- form.
func NormalizeAllocationOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AO-") {
		return clean
	}
	return fmt.Sprintf("AO-%v", strings.ReplaceAll(clean, " ", "-"))
}
