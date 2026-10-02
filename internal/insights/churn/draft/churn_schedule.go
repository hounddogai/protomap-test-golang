package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnScheduleStatus where a churn schedule is in its life cycle.
type ChurnScheduleStatus string

const (
	ChurnScheduleStatusNew     ChurnScheduleStatus = "new"
	ChurnScheduleStatusQueued  ChurnScheduleStatus = "queued"
	ChurnScheduleStatusRunning ChurnScheduleStatus = "running"
	ChurnScheduleStatusDone    ChurnScheduleStatus = "done"
	ChurnScheduleStatusFailed  ChurnScheduleStatus = "failed"
)

// ChurnSchedule is the record of a churn schedule and its current status.
type ChurnSchedule struct {
	Code         string
	Title        string
	Channel      string
	ContactEmail string
	Score        float64
	ListPrice    float64
	Active       bool
	Visible      bool
	Archived     bool
	Version      int
	Status       ChurnScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnSchedule) IsTerminal() bool {
	switch c.Status {
	case ChurnScheduleStatusFailed:
		return true
	}
	return false
}

func (c *ChurnSchedule) CanMoveTo(next ChurnScheduleStatus) bool {
	switch c.Status {
	case ChurnScheduleStatusNew:
		return next == ChurnScheduleStatusRunning || next == ChurnScheduleStatusFailed
	case ChurnScheduleStatusQueued:
		switch next {
		case ChurnScheduleStatusRunning, ChurnScheduleStatusFailed:
			return true
		}
		return false
	case ChurnScheduleStatusRunning:
		return next == ChurnScheduleStatusDone || next == ChurnScheduleStatusFailed
	case ChurnScheduleStatusDone:
		switch next {
		case ChurnScheduleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnSchedule) MoveTo(next ChurnScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *ChurnSchedule) Label() string {
	return fmt.Sprintf("%v %v", "churn schedule", c.Code)
}

func (c *ChurnSchedule) AdjustedVolume() float64 {
	return math.Round((float64(c.Version)-c.ListPrice)*100) / 100
}

func (c *ChurnSchedule) Copy() *ChurnSchedule {
	return &ChurnSchedule{
		Code:         c.Code,
		Title:        c.Title,
		Channel:      c.Channel,
		ContactEmail: c.ContactEmail,
		Score:        c.Score,
		ListPrice:    c.ListPrice,
		Active:       c.Active,
		Visible:      c.Visible,
		Archived:     c.Archived,
		Version:      c.Version,
		Status:       c.Status,
	}
}

func (c *ChurnSchedule) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewChurnSchedule starts a churn schedule in status new.
func NewChurnSchedule(code string, title string) *ChurnSchedule {
	return &ChurnSchedule{
		Code:         code,
		Title:        title,
		Channel:      "",
		ContactEmail: "",
		Score:        0.0,
		ListPrice:    0.0,
		Active:       false,
		Visible:      false,
		Archived:     false,
		Version:      0,
		Status:       ChurnScheduleStatusNew,
	}
}

// ChurnScheduleRule is a rule a churn schedule must pass. Check returns its problems, or none.
type ChurnScheduleRule interface {
	Check(item *ChurnSchedule) []string
}

type ChurnScheduleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnScheduleRule = (*ChurnScheduleScoreRangeRule)(nil)

func (c *ChurnScheduleScoreRangeRule) Check(item *ChurnSchedule) []string {
	value := item.Score
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnScheduleRequiredChannelRule struct {
	Message string
}

var _ ChurnScheduleRule = (*ChurnScheduleRequiredChannelRule)(nil)

func (c *ChurnScheduleRequiredChannelRule) Check(item *ChurnSchedule) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnScheduleVersionRangeRule struct {
	Min int
	Max int
}

var _ ChurnScheduleRule = (*ChurnScheduleVersionRangeRule)(nil)

func (c *ChurnScheduleVersionRangeRule) Check(item *ChurnSchedule) []string {
	value := item.Version
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ChurnScheduleValidator runs every rule of a churn schedule.
type ChurnScheduleValidator struct {
	Rules []ChurnScheduleRule
}

func (c *ChurnScheduleValidator) Validate(item *ChurnSchedule) []string {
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

func (c *ChurnScheduleValidator) RequireValid(item *ChurnSchedule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnScheduleValidator) ValidateAll(items []*ChurnSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnScheduleValidator() *ChurnScheduleValidator {
	return &ChurnScheduleValidator{
		Rules: []ChurnScheduleRule{
			&ChurnScheduleScoreRangeRule{Min: 3.5, Max: 4133.6},
			&ChurnScheduleRequiredChannelRule{Message: "churn schedule needs this field"},
			&ChurnScheduleVersionRangeRule{Min: 120, Max: 86400},
		},
	}
}

// ChurnScheduleStore keeps churn schedules by code.
type ChurnScheduleStore interface {
	Find(code string) (*ChurnSchedule, bool)
	Save(item *ChurnSchedule)
	Remove(code string) bool
	List() []*ChurnSchedule
}

// MemoryChurnScheduleStore keeps records in memory, in the order they were first saved.
type MemoryChurnScheduleStore struct {
	Items map[string]*ChurnSchedule
	Order []string
}

var _ ChurnScheduleStore = (*MemoryChurnScheduleStore)(nil)

func (m *MemoryChurnScheduleStore) Find(code string) (*ChurnSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnScheduleStore) Save(item *ChurnSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnScheduleStore) Remove(code string) bool {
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

func (m *MemoryChurnScheduleStore) List() []*ChurnSchedule {
	out := []*ChurnSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnScheduleStore() ChurnScheduleStore {
	return &MemoryChurnScheduleStore{Items: map[string]*ChurnSchedule{}, Order: []string{}}
}

// CachedChurnScheduleStore serves reads from a short-lived cache in front of another store.
type CachedChurnScheduleStore struct {
	Inner  ChurnScheduleStore
	Cache  *cache.TTLCache[*ChurnSchedule]
	Hits   int
	Misses int
}

var _ ChurnScheduleStore = (*CachedChurnScheduleStore)(nil)

func (c *CachedChurnScheduleStore) Find(code string) (*ChurnSchedule, bool) {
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

func (c *CachedChurnScheduleStore) Save(item *ChurnSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnScheduleStore) List() []*ChurnSchedule {
	return c.Inner.List()
}

func NewCachedChurnScheduleStore(inner ChurnScheduleStore, ttl int, clockValue clock.Clock) ChurnScheduleStore {
	return &CachedChurnScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnScheduleQuery selects churn schedules. Empty fields match all.
type ChurnScheduleQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ChurnScheduleQuery) Matches(item *ChurnSchedule) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnScheduleQuery) Apply(items []*ChurnSchedule) []*ChurnSchedule {
	matched := collections.Filter(items, func(candidate *ChurnSchedule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnSchedules(store ChurnScheduleStore, query *ChurnScheduleQuery) []*ChurnSchedule {
	return query.Apply(store.List())
}

// ChurnScheduleManager moves churn schedules through their life cycle and keeps a journal of what it did.
type ChurnScheduleManager struct {
	Store     ChurnScheduleStore
	Validator *ChurnScheduleValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChurnScheduleManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnScheduleManager) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn schedule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnScheduleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChurnScheduleManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn schedule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnScheduleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChurnScheduleManager) Scan(cutoff int) int {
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

func NewChurnScheduleManager(store ChurnScheduleStore, clockValue clock.Clock) *ChurnScheduleManager {
	return &ChurnScheduleManager{
		Store:     store,
		Validator: DefaultChurnScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeChurnScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChurnScheduleBudgetFit counts how many amounts fit in a budget of 73900.0, in order.
func ChurnScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73900.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
