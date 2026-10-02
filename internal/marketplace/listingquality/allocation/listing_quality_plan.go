package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityPlanStatus where a listing quality plan is in its life cycle.
type ListingQualityPlanStatus string

const (
	ListingQualityPlanStatusPlanned    ListingQualityPlanStatus = "planned"
	ListingQualityPlanStatusScheduled  ListingQualityPlanStatus = "scheduled"
	ListingQualityPlanStatusInProgress ListingQualityPlanStatus = "in_progress"
	ListingQualityPlanStatusCompleted  ListingQualityPlanStatus = "completed"
	ListingQualityPlanStatusCancelled  ListingQualityPlanStatus = "cancelled"
)

// ListingQualityPlan is one listing quality plan, with what the planners need to act on it.
type ListingQualityPlan struct {
	Code        string
	Title       string
	Unit        string
	Locale      string
	Channel     string
	ExternalRef string
	Score       float64
	Status      ListingQualityPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityPlan) IsTerminal() bool {
	switch l.Status {
	case ListingQualityPlanStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityPlan) CanMoveTo(next ListingQualityPlanStatus) bool {
	switch l.Status {
	case ListingQualityPlanStatusPlanned:
		switch next {
		case ListingQualityPlanStatusInProgress, ListingQualityPlanStatusCancelled:
			return true
		}
		return false
	case ListingQualityPlanStatusScheduled:
		return next == ListingQualityPlanStatusInProgress
	case ListingQualityPlanStatusInProgress:
		return next == ListingQualityPlanStatusCompleted || next == ListingQualityPlanStatusCancelled
	case ListingQualityPlanStatusCompleted:
		switch next {
		case ListingQualityPlanStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityPlan) MoveTo(next ListingQualityPlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityPlan) Label() string {
	return fmt.Sprintf("%v %v", "listing quality plan", l.Code)
}

func (l *ListingQualityPlan) MeasuredValue() float64 {
	return l.Score
}

func (l *ListingQualityPlan) Copy() *ListingQualityPlan {
	return &ListingQualityPlan{
		Code:        l.Code,
		Title:       l.Title,
		Unit:        l.Unit,
		Locale:      l.Locale,
		Channel:     l.Channel,
		ExternalRef: l.ExternalRef,
		Score:       l.Score,
		Status:      l.Status,
	}
}

func (l *ListingQualityPlan) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewListingQualityPlan starts a listing quality plan in status planned.
func NewListingQualityPlan(code string, title string) *ListingQualityPlan {
	return &ListingQualityPlan{
		Code:        code,
		Title:       title,
		Unit:        "",
		Locale:      "",
		Channel:     "",
		ExternalRef: "",
		Score:       0.0,
		Status:      ListingQualityPlanStatusPlanned,
	}
}

// ListingQualityPlanRule is a rule a listing quality plan must pass. Check returns its problems, or none.
type ListingQualityPlanRule interface {
	Check(item *ListingQualityPlan) []string
}

type ListingQualityPlanTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualityPlanRule = (*ListingQualityPlanTitleLengthRule)(nil)

func (l *ListingQualityPlanTitleLengthRule) Check(item *ListingQualityPlan) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityPlanRequiredUnitRule struct {
	Message string
}

var _ ListingQualityPlanRule = (*ListingQualityPlanRequiredUnitRule)(nil)

func (l *ListingQualityPlanRequiredUnitRule) Check(item *ListingQualityPlan) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityPlanUnitLengthRule struct {
	MaxLength int
}

var _ ListingQualityPlanRule = (*ListingQualityPlanUnitLengthRule)(nil)

func (l *ListingQualityPlanUnitLengthRule) Check(item *ListingQualityPlan) []string {
	size := len(item.Unit)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityPlanRequiredCodeRule struct {
	Message string
}

var _ ListingQualityPlanRule = (*ListingQualityPlanRequiredCodeRule)(nil)

func (l *ListingQualityPlanRequiredCodeRule) Check(item *ListingQualityPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityPlanValidator runs every rule of a listing quality plan.
type ListingQualityPlanValidator struct {
	Rules []ListingQualityPlanRule
}

func (l *ListingQualityPlanValidator) Validate(item *ListingQualityPlan) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityPlanValidator) RequireValid(item *ListingQualityPlan) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityPlanValidator) ValidateAll(items []*ListingQualityPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityPlanValidator() *ListingQualityPlanValidator {
	return &ListingQualityPlanValidator{
		Rules: []ListingQualityPlanRule{
			&ListingQualityPlanTitleLengthRule{MaxLength: 16},
			&ListingQualityPlanRequiredUnitRule{Message: "listing quality plan needs a value"},
			&ListingQualityPlanUnitLengthRule{MaxLength: 120},
			&ListingQualityPlanRequiredCodeRule{Message: "listing quality plan needs this field"},
		},
	}
}

// ListingQualityPlanStore keeps listing quality plans by code.
type ListingQualityPlanStore interface {
	Find(code string) (*ListingQualityPlan, bool)
	Save(item *ListingQualityPlan)
	Remove(code string) bool
	List() []*ListingQualityPlan
}

// MemoryListingQualityPlanStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityPlanStore struct {
	Items map[string]*ListingQualityPlan
	Order []string
}

var _ ListingQualityPlanStore = (*MemoryListingQualityPlanStore)(nil)

func (m *MemoryListingQualityPlanStore) Find(code string) (*ListingQualityPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityPlanStore) Save(item *ListingQualityPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityPlanStore) Remove(code string) bool {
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

func (m *MemoryListingQualityPlanStore) List() []*ListingQualityPlan {
	out := []*ListingQualityPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityPlanStore() ListingQualityPlanStore {
	return &MemoryListingQualityPlanStore{Items: map[string]*ListingQualityPlan{}, Order: []string{}}
}

// CachedListingQualityPlanStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityPlanStore struct {
	Inner  ListingQualityPlanStore
	Cache  *cache.TTLCache[*ListingQualityPlan]
	Hits   int
	Misses int
}

var _ ListingQualityPlanStore = (*CachedListingQualityPlanStore)(nil)

func (c *CachedListingQualityPlanStore) Find(code string) (*ListingQualityPlan, bool) {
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

func (c *CachedListingQualityPlanStore) Save(item *ListingQualityPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityPlanStore) List() []*ListingQualityPlan {
	return c.Inner.List()
}

func NewCachedListingQualityPlanStore(inner ListingQualityPlanStore, ttl int, clockValue clock.Clock) ListingQualityPlanStore {
	return &CachedListingQualityPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityPlanQuery selects listing quality plans. Empty fields match all.
type ListingQualityPlanQuery struct {
	Unit     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *ListingQualityPlanQuery) Matches(item *ListingQualityPlan) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityPlanQuery) Apply(items []*ListingQualityPlan) []*ListingQualityPlan {
	matched := collections.Filter(items, func(candidate *ListingQualityPlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityPlans(store ListingQualityPlanStore, query *ListingQualityPlanQuery) []*ListingQualityPlan {
	return query.Apply(store.List())
}

// ListingQualityPlanAdjuster is one step of the listing quality plan calculation.
type ListingQualityPlanAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityPlan, value float64) float64
}

type CapListingQualityPlanAdjuster struct {
	Cap float64
}

var _ ListingQualityPlanAdjuster = (*CapListingQualityPlanAdjuster)(nil)

func (c *CapListingQualityPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityPlanAdjuster) Adjust(item *ListingQualityPlan, value float64) float64 {
	return min(value, c.Cap)
}

type UnitListingQualityPlanAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityPlanAdjuster = (*UnitListingQualityPlanAdjuster)(nil)

func (u *UnitListingQualityPlanAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitListingQualityPlanAdjuster) Adjust(item *ListingQualityPlan, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ListingQualityPlanScoreOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityPlanAdjuster = (*ListingQualityPlanScoreOffsetAdjuster)(nil)

func (l *ListingQualityPlanScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", l.Weight)
}

func (l *ListingQualityPlanScoreOffsetAdjuster) Adjust(item *ListingQualityPlan, value float64) float64 {
	return value + item.Score*l.Weight
}

type FlaggedListingQualityPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityPlanAdjuster = (*FlaggedListingQualityPlanAdjuster)(nil)

func (f *FlaggedListingQualityPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityPlanAdjuster) Adjust(item *ListingQualityPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingQualityPlanEngine runs the listing quality plan steps in order and keeps a trace of each.
type ListingQualityPlanEngine struct {
	Steps   []ListingQualityPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityPlanEngine) Run(item *ListingQualityPlan) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityPlanEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityPlanEngine) EvaluateAll(items []*ListingQualityPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityPlanEngine(flagsValue *flags.Registry) *ListingQualityPlanEngine {
	return &ListingQualityPlanEngine{
		Steps: []ListingQualityPlanAdjuster{
			&CapListingQualityPlanAdjuster{Cap: 29811.0},
			&UnitListingQualityPlanAdjuster{
				Factors: map[string]float64{"east": 0.98, "retail": 1.06, "south": 0.7},
			},
			&ListingQualityPlanScoreOffsetAdjuster{Weight: 0.14},
			&FlaggedListingQualityPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-plan-pending",
				Percent: -9.6,
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 75387.6,
	}
}

// ListingQualityPlanWorkflow moves listing quality plans through their life cycle and keeps a journal of what
// it did.
type ListingQualityPlanWorkflow struct {
	Store     ListingQualityPlanStore
	Validator *ListingQualityPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityPlanEngine
}

func (l *ListingQualityPlanWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityPlanWorkflow) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality plan %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityPlanStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityPlanWorkflow) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality plan %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityPlanStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityPlanWorkflow) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality plan %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityPlanWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingQualityPlanWorkflow(store ListingQualityPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingQualityPlanWorkflow {
	return &ListingQualityPlanWorkflow{
		Store:     store,
		Validator: DefaultListingQualityPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityPlanEngine(flagsValue),
	}
}

// NormalizeListingQualityPlanCode puts a listing quality plan code in its canonical LQP- form.
func NormalizeListingQualityPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQP-") {
		return clean
	}
	return fmt.Sprintf("LQP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ListingQualityPlanBudgetFit counts how many amounts fit in a budget of 72371.0, in order.
func ListingQualityPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72371.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyListingQualityPlan names the band a listing quality plan score falls in.
func ClassifyListingQualityPlan(score float64) string {
	if score < 35.8 {
		return "critical"
	}
	if score < 60.8 {
		return "low"
	}
	if score < 86.7 {
		return "minimal"
	}
	if score < 92.6 {
		return "watch"
	}
	return "high"
}

func ListingQualityPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
