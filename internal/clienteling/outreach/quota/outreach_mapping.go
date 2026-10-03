package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachMappingStatus where a outreach mapping is in its life cycle.
type OutreachMappingStatus string

const (
	OutreachMappingStatusPlanned    OutreachMappingStatus = "planned"
	OutreachMappingStatusScheduled  OutreachMappingStatus = "scheduled"
	OutreachMappingStatusInProgress OutreachMappingStatus = "in_progress"
	OutreachMappingStatusCompleted  OutreachMappingStatus = "completed"
	OutreachMappingStatusCancelled  OutreachMappingStatus = "cancelled"
)

// OutreachMapping is one outreach mapping, with what the planners need to act on it.
type OutreachMapping struct {
	Code     string
	Title    string
	Phone    string
	Score    float64
	Archived bool
	Cost     float64
	Status   OutreachMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachMapping) IsTerminal() bool {
	switch o.Status {
	case OutreachMappingStatusCancelled:
		return true
	}
	return false
}

func (o *OutreachMapping) CanMoveTo(next OutreachMappingStatus) bool {
	switch o.Status {
	case OutreachMappingStatusPlanned:
		switch next {
		case OutreachMappingStatusCancelled:
			return true
		}
		return false
	case OutreachMappingStatusScheduled:
		switch next {
		case OutreachMappingStatusCompleted:
			return true
		}
		return false
	case OutreachMappingStatusInProgress:
		return next == OutreachMappingStatusCompleted || next == OutreachMappingStatusCancelled
	case OutreachMappingStatusCompleted:
		return next == OutreachMappingStatusCancelled
	}
	return false
}

func (o *OutreachMapping) MoveTo(next OutreachMappingStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach mapping %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachMapping) Label() string {
	return fmt.Sprintf("%v %v", "outreach mapping", o.Code)
}

func (o *OutreachMapping) AdjustedLoad() float64 {
	return math.Round((o.Score-o.Cost)*100) / 100
}

func (o *OutreachMapping) Copy() *OutreachMapping {
	return &OutreachMapping{
		Code:     o.Code,
		Title:    o.Title,
		Phone:    o.Phone,
		Score:    o.Score,
		Archived: o.Archived,
		Cost:     o.Cost,
		Status:   o.Status,
	}
}

func (o *OutreachMapping) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOutreachMapping starts a outreach mapping in status planned.
func NewOutreachMapping(code string, title string) *OutreachMapping {
	return &OutreachMapping{
		Code:     code,
		Title:    title,
		Phone:    "",
		Score:    0.0,
		Archived: false,
		Cost:     0.0,
		Status:   OutreachMappingStatusPlanned,
	}
}

// OutreachMappingRule is a rule a outreach mapping must pass. Check returns its problems, or none.
type OutreachMappingRule interface {
	Check(item *OutreachMapping) []string
}

type OutreachMappingPhoneLengthRule struct {
	MaxLength int
}

var _ OutreachMappingRule = (*OutreachMappingPhoneLengthRule)(nil)

func (o *OutreachMappingPhoneLengthRule) Check(item *OutreachMapping) []string {
	size := len(item.Phone)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachMappingCodeLengthRule struct {
	MaxLength int
}

var _ OutreachMappingRule = (*OutreachMappingCodeLengthRule)(nil)

func (o *OutreachMappingCodeLengthRule) Check(item *OutreachMapping) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachMappingRequiredTitleRule struct {
	Message string
}

var _ OutreachMappingRule = (*OutreachMappingRequiredTitleRule)(nil)

func (o *OutreachMappingRequiredTitleRule) Check(item *OutreachMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachMappingValidator runs every rule of a outreach mapping.
type OutreachMappingValidator struct {
	Rules []OutreachMappingRule
}

func (o *OutreachMappingValidator) Validate(item *OutreachMapping) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachMappingValidator) RequireValid(item *OutreachMapping) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachMappingValidator) ValidateAll(items []*OutreachMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachMappingValidator() *OutreachMappingValidator {
	return &OutreachMappingValidator{
		Rules: []OutreachMappingRule{
			&OutreachMappingPhoneLengthRule{MaxLength: 80},
			&OutreachMappingCodeLengthRule{MaxLength: 120},
			&OutreachMappingRequiredTitleRule{Message: "outreach mapping needs an entry"},
		},
	}
}

// OutreachMappingStore keeps outreach mappings by code.
type OutreachMappingStore interface {
	Find(code string) (*OutreachMapping, bool)
	Save(item *OutreachMapping)
	Remove(code string) bool
	List() []*OutreachMapping
}

// MemoryOutreachMappingStore keeps records in memory, in the order they were first saved.
type MemoryOutreachMappingStore struct {
	Items map[string]*OutreachMapping
	Order []string
}

var _ OutreachMappingStore = (*MemoryOutreachMappingStore)(nil)

func (m *MemoryOutreachMappingStore) Find(code string) (*OutreachMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachMappingStore) Save(item *OutreachMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachMappingStore) Remove(code string) bool {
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

func (m *MemoryOutreachMappingStore) List() []*OutreachMapping {
	out := []*OutreachMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachMappingStore() OutreachMappingStore {
	return &MemoryOutreachMappingStore{Items: map[string]*OutreachMapping{}, Order: []string{}}
}

// CachedOutreachMappingStore serves reads from a short-lived cache in front of another store.
type CachedOutreachMappingStore struct {
	Inner  OutreachMappingStore
	Cache  *cache.TTLCache[*OutreachMapping]
	Hits   int
	Misses int
}

var _ OutreachMappingStore = (*CachedOutreachMappingStore)(nil)

func (c *CachedOutreachMappingStore) Find(code string) (*OutreachMapping, bool) {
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

func (c *CachedOutreachMappingStore) Save(item *OutreachMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachMappingStore) List() []*OutreachMapping {
	return c.Inner.List()
}

func NewCachedOutreachMappingStore(inner OutreachMappingStore, ttl int, clockValue clock.Clock) OutreachMappingStore {
	return &CachedOutreachMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachMappingQuery selects outreach mappings. Empty fields match all.
type OutreachMappingQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (o *OutreachMappingQuery) Matches(item *OutreachMapping) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Score < o.MinScore {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachMappingQuery) Apply(items []*OutreachMapping) []*OutreachMapping {
	matched := collections.Filter(items, func(candidate *OutreachMapping) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachMappings(store OutreachMappingStore, query *OutreachMappingQuery) []*OutreachMapping {
	return query.Apply(store.List())
}

// OutreachMappingWorkflow moves outreach mappings through their life cycle and keeps a journal of what it
// did.
type OutreachMappingWorkflow struct {
	Store     OutreachMappingStore
	Validator *OutreachMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachMappingWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachMappingWorkflow) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach mapping %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachMappingStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OutreachMappingWorkflow) Retire(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach mapping %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachMappingStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OutreachMappingWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachMappingWorkflow(store OutreachMappingStore, clockValue clock.Clock) *OutreachMappingWorkflow {
	return &OutreachMappingWorkflow{
		Store:     store,
		Validator: DefaultOutreachMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyOutreachMapping names the band a outreach mapping score falls in.
func ClassifyOutreachMapping(score float64) string {
	if score < 32.3 {
		return "critical"
	}
	if score < 35.6 {
		return "high"
	}
	if score < 62.5 {
		return "low"
	}
	return "ok"
}

// OutreachMappingBudgetFit counts how many amounts fit in a budget of 70253.0, in order.
func OutreachMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70253.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OutreachMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeOutreachMapping runs the default retry policy against a probe that succeeds late.
func ProbeOutreachMapping() int {
	policy := retry.DefaultPolicy("outreach-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
