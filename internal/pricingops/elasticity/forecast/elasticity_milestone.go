package forecast

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityMilestoneStatus where a elasticity milestone is in its life cycle.
type ElasticityMilestoneStatus string

const (
	ElasticityMilestoneStatusIdle     ElasticityMilestoneStatus = "idle"
	ElasticityMilestoneStatusWarming  ElasticityMilestoneStatus = "warming"
	ElasticityMilestoneStatusReady    ElasticityMilestoneStatus = "ready"
	ElasticityMilestoneStatusDraining ElasticityMilestoneStatus = "draining"
	ElasticityMilestoneStatusStopped  ElasticityMilestoneStatus = "stopped"
)

// ElasticityMilestone is the record of a elasticity milestone and its current status.
type ElasticityMilestone struct {
	Code      string
	Title     string
	Capacity  int
	Summary   string
	GraceDays int
	CreatedAt int
	Status    ElasticityMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityMilestone) IsTerminal() bool {
	switch e.Status {
	case ElasticityMilestoneStatusStopped:
		return true
	}
	return false
}

func (e *ElasticityMilestone) CanMoveTo(next ElasticityMilestoneStatus) bool {
	switch e.Status {
	case ElasticityMilestoneStatusIdle:
		switch next {
		case ElasticityMilestoneStatusReady, ElasticityMilestoneStatusStopped:
			return true
		}
		return false
	case ElasticityMilestoneStatusWarming:
		return next == ElasticityMilestoneStatusReady
	case ElasticityMilestoneStatusReady:
		return next == ElasticityMilestoneStatusStopped
	case ElasticityMilestoneStatusDraining:
		return next == ElasticityMilestoneStatusStopped
	}
	return false
}

func (e *ElasticityMilestone) MoveTo(next ElasticityMilestoneStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity milestone %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Title)
}

func (e *ElasticityMilestone) EffectiveLoad() float64 {
	return math.Round(float64(e.CreatedAt)*float64(e.Capacity)*100) / 100
}

func (e *ElasticityMilestone) Copy() *ElasticityMilestone {
	return &ElasticityMilestone{
		Code:      e.Code,
		Title:     e.Title,
		Capacity:  e.Capacity,
		Summary:   e.Summary,
		GraceDays: e.GraceDays,
		CreatedAt: e.CreatedAt,
		Status:    e.Status,
	}
}

func (e *ElasticityMilestone) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewElasticityMilestone starts a elasticity milestone in status idle.
func NewElasticityMilestone(code string, title string) *ElasticityMilestone {
	return &ElasticityMilestone{
		Code:      code,
		Title:     title,
		Capacity:  0,
		Summary:   "",
		GraceDays: 0,
		CreatedAt: 0,
		Status:    ElasticityMilestoneStatusIdle,
	}
}

// ElasticityMilestoneRule is a rule a elasticity milestone must pass. Check returns its problems, or none.
type ElasticityMilestoneRule interface {
	Check(item *ElasticityMilestone) []string
}

type ElasticityMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ElasticityMilestoneRule = (*ElasticityMilestoneGraceDaysRangeRule)(nil)

func (e *ElasticityMilestoneGraceDaysRangeRule) Check(item *ElasticityMilestone) []string {
	value := item.GraceDays
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityMilestoneRequiredSummaryRule struct {
	Message string
}

var _ ElasticityMilestoneRule = (*ElasticityMilestoneRequiredSummaryRule)(nil)

func (e *ElasticityMilestoneRequiredSummaryRule) Check(item *ElasticityMilestone) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityMilestoneRequiredCodeRule struct {
	Message string
}

var _ ElasticityMilestoneRule = (*ElasticityMilestoneRequiredCodeRule)(nil)

func (e *ElasticityMilestoneRequiredCodeRule) Check(item *ElasticityMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ ElasticityMilestoneRule = (*ElasticityMilestoneTitleLengthRule)(nil)

func (e *ElasticityMilestoneTitleLengthRule) Check(item *ElasticityMilestone) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityMilestoneValidator runs every rule of a elasticity milestone.
type ElasticityMilestoneValidator struct {
	Rules []ElasticityMilestoneRule
}

func (e *ElasticityMilestoneValidator) Validate(item *ElasticityMilestone) []string {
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

func (e *ElasticityMilestoneValidator) RequireValid(item *ElasticityMilestone) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityMilestoneValidator) ValidateAll(items []*ElasticityMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityMilestoneValidator() *ElasticityMilestoneValidator {
	return &ElasticityMilestoneValidator{
		Rules: []ElasticityMilestoneRule{
			&ElasticityMilestoneGraceDaysRangeRule{Min: 64, Max: 255},
			&ElasticityMilestoneRequiredSummaryRule{Message: "elasticity milestone needs this field"},
			&ElasticityMilestoneRequiredCodeRule{Message: "elasticity milestone needs an entry"},
			&ElasticityMilestoneTitleLengthRule{MaxLength: 64},
		},
	}
}

// ElasticityMilestoneStore keeps elasticity milestones by code.
type ElasticityMilestoneStore interface {
	Find(code string) (*ElasticityMilestone, bool)
	Save(item *ElasticityMilestone)
	Remove(code string) bool
	List() []*ElasticityMilestone
}

// MemoryElasticityMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryElasticityMilestoneStore struct {
	Items map[string]*ElasticityMilestone
	Order []string
}

var _ ElasticityMilestoneStore = (*MemoryElasticityMilestoneStore)(nil)

func (m *MemoryElasticityMilestoneStore) Find(code string) (*ElasticityMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityMilestoneStore) Save(item *ElasticityMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityMilestoneStore) Remove(code string) bool {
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

func (m *MemoryElasticityMilestoneStore) List() []*ElasticityMilestone {
	out := []*ElasticityMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityMilestoneStore() ElasticityMilestoneStore {
	return &MemoryElasticityMilestoneStore{Items: map[string]*ElasticityMilestone{}, Order: []string{}}
}

// CachedElasticityMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedElasticityMilestoneStore struct {
	Inner  ElasticityMilestoneStore
	Cache  *cache.TTLCache[*ElasticityMilestone]
	Hits   int
	Misses int
}

var _ ElasticityMilestoneStore = (*CachedElasticityMilestoneStore)(nil)

func (c *CachedElasticityMilestoneStore) Find(code string) (*ElasticityMilestone, bool) {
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

func (c *CachedElasticityMilestoneStore) Save(item *ElasticityMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityMilestoneStore) List() []*ElasticityMilestone {
	return c.Inner.List()
}

func NewCachedElasticityMilestoneStore(inner ElasticityMilestoneStore, ttl int, clockValue clock.Clock) ElasticityMilestoneStore {
	return &CachedElasticityMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityMilestoneQuery selects elasticity milestones. Empty fields match all.
type ElasticityMilestoneQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (e *ElasticityMilestoneQuery) Matches(item *ElasticityMilestone) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.GraceDays < e.MinGraceDays {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityMilestoneQuery) Apply(items []*ElasticityMilestone) []*ElasticityMilestone {
	matched := collections.Filter(items, func(candidate *ElasticityMilestone) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityMilestones(store ElasticityMilestoneStore, query *ElasticityMilestoneQuery) []*ElasticityMilestone {
	return query.Apply(store.List())
}

// ElasticityMilestoneManager moves elasticity milestones through their life cycle and keeps a journal of what
// it did.
type ElasticityMilestoneManager struct {
	Store     ElasticityMilestoneStore
	Validator *ElasticityMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticityMilestoneManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityMilestoneManager) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity milestone %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (e *ElasticityMilestoneManager) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity milestone %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (e *ElasticityMilestoneManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewElasticityMilestoneManager(store ElasticityMilestoneStore, clockValue clock.Clock) *ElasticityMilestoneManager {
	return &ElasticityMilestoneManager{
		Store:     store,
		Validator: DefaultElasticityMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeElasticityMilestone runs the default retry policy against a probe that succeeds late.
func ProbeElasticityMilestone() int {
	policy := retry.DefaultPolicy("elasticity-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyElasticityMilestone names the band a elasticity milestone score falls in.
func ClassifyElasticityMilestone(score float64) string {
	if score < 2.1 {
		return "low"
	}
	if score < 7.9 {
		return "elevated"
	}
	if score < 74.5 {
		return "medium"
	}
	return "critical"
}

// ElasticityMilestoneBudgetFit counts how many amounts fit in a budget of 47871.0, in order.
func ElasticityMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47871.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ElasticityMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
