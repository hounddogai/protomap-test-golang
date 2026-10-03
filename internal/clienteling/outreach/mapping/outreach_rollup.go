package mapping

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachRollupStatus where a outreach rollup is in its life cycle.
type OutreachRollupStatus string

const (
	OutreachRollupStatusCreated   OutreachRollupStatus = "created"
	OutreachRollupStatusValidated OutreachRollupStatus = "validated"
	OutreachRollupStatusPublished OutreachRollupStatus = "published"
	OutreachRollupStatusRetired   OutreachRollupStatus = "retired"
)

// OutreachRollup is one outreach rollup, with what the planners need to act on it.
type OutreachRollup struct {
	Code         string
	Name         string
	Amount       float64
	ReorderPoint int
	UpdatedAt    int
	Archived     bool
	Maximum      float64
	Status       OutreachRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachRollup) IsTerminal() bool {
	switch o.Status {
	case OutreachRollupStatusRetired:
		return true
	}
	return false
}

func (o *OutreachRollup) CanMoveTo(next OutreachRollupStatus) bool {
	switch o.Status {
	case OutreachRollupStatusCreated:
		switch next {
		case OutreachRollupStatusPublished:
			return true
		}
		return false
	case OutreachRollupStatusValidated:
		switch next {
		case OutreachRollupStatusPublished, OutreachRollupStatusRetired:
			return true
		}
		return false
	case OutreachRollupStatusPublished:
		return next == OutreachRollupStatusRetired
	}
	return false
}

func (o *OutreachRollup) MoveTo(next OutreachRollupStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach rollup %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachRollup) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Name)
}

func (o *OutreachRollup) AdjustedValue() float64 {
	return math.Round((o.Amount+float64(o.UpdatedAt))*100) / 100
}

func (o *OutreachRollup) Copy() *OutreachRollup {
	return &OutreachRollup{
		Code:         o.Code,
		Name:         o.Name,
		Amount:       o.Amount,
		ReorderPoint: o.ReorderPoint,
		UpdatedAt:    o.UpdatedAt,
		Archived:     o.Archived,
		Maximum:      o.Maximum,
		Status:       o.Status,
	}
}

func (o *OutreachRollup) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOutreachRollup starts a outreach rollup in status created.
func NewOutreachRollup(code string, name string) *OutreachRollup {
	return &OutreachRollup{
		Code:         code,
		Name:         name,
		Amount:       0.0,
		ReorderPoint: 0,
		UpdatedAt:    0,
		Archived:     false,
		Maximum:      0.0,
		Status:       OutreachRollupStatusCreated,
	}
}

// OutreachRollupRule is a rule a outreach rollup must pass. Check returns its problems, or none.
type OutreachRollupRule interface {
	Check(item *OutreachRollup) []string
}

type OutreachRollupAllowedNameRule struct {
	Allowed []string
}

var _ OutreachRollupRule = (*OutreachRollupAllowedNameRule)(nil)

func (o *OutreachRollupAllowedNameRule) Check(item *OutreachRollup) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type OutreachRollupRequiredNameRule struct {
	Message string
}

var _ OutreachRollupRule = (*OutreachRollupRequiredNameRule)(nil)

func (o *OutreachRollupRequiredNameRule) Check(item *OutreachRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachRollupCodePrefixRule struct {
	Prefix string
}

var _ OutreachRollupRule = (*OutreachRollupCodePrefixRule)(nil)

func (o *OutreachRollupCodePrefixRule) Check(item *OutreachRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachRollupArchivedGuardRule struct {
	Limit float64
}

var _ OutreachRollupRule = (*OutreachRollupArchivedGuardRule)(nil)

func (o *OutreachRollupArchivedGuardRule) Check(item *OutreachRollup) []string {
	if item.Archived && item.Amount > o.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while archived", item.Amount, o.Limit)}
	}
	return []string{}
}

// OutreachRollupValidator runs every rule of a outreach rollup.
type OutreachRollupValidator struct {
	Rules []OutreachRollupRule
}

func (o *OutreachRollupValidator) Validate(item *OutreachRollup) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachRollupValidator) RequireValid(item *OutreachRollup) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachRollupValidator) ValidateAll(items []*OutreachRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachRollupValidator() *OutreachRollupValidator {
	return &OutreachRollupValidator{
		Rules: []OutreachRollupRule{
			&OutreachRollupAllowedNameRule{Allowed: []string{"scheduled"}},
			&OutreachRollupRequiredNameRule{Message: "outreach rollup needs an entry"},
			&OutreachRollupCodePrefixRule{Prefix: "ACM"},
			&OutreachRollupArchivedGuardRule{Limit: 6.7},
		},
	}
}

// OutreachRollupStore keeps outreach rollups by code.
type OutreachRollupStore interface {
	Find(code string) (*OutreachRollup, bool)
	Save(item *OutreachRollup)
	Remove(code string) bool
	List() []*OutreachRollup
}

// MemoryOutreachRollupStore keeps records in memory, in the order they were first saved.
type MemoryOutreachRollupStore struct {
	Items map[string]*OutreachRollup
	Order []string
}

var _ OutreachRollupStore = (*MemoryOutreachRollupStore)(nil)

func (m *MemoryOutreachRollupStore) Find(code string) (*OutreachRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachRollupStore) Save(item *OutreachRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachRollupStore) Remove(code string) bool {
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

func (m *MemoryOutreachRollupStore) List() []*OutreachRollup {
	out := []*OutreachRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachRollupStore() OutreachRollupStore {
	return &MemoryOutreachRollupStore{Items: map[string]*OutreachRollup{}, Order: []string{}}
}

// CachedOutreachRollupStore serves reads from a short-lived cache in front of another store.
type CachedOutreachRollupStore struct {
	Inner  OutreachRollupStore
	Cache  *cache.TTLCache[*OutreachRollup]
	Hits   int
	Misses int
}

var _ OutreachRollupStore = (*CachedOutreachRollupStore)(nil)

func (c *CachedOutreachRollupStore) Find(code string) (*OutreachRollup, bool) {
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

func (c *CachedOutreachRollupStore) Save(item *OutreachRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachRollupStore) List() []*OutreachRollup {
	return c.Inner.List()
}

func NewCachedOutreachRollupStore(inner OutreachRollupStore, ttl int, clockValue clock.Clock) OutreachRollupStore {
	return &CachedOutreachRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachRollupQuery selects outreach rollups. Empty fields match all.
type OutreachRollupQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (o *OutreachRollupQuery) Matches(item *OutreachRollup) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.UpdatedAt < o.MinUpdatedAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachRollupQuery) Apply(items []*OutreachRollup) []*OutreachRollup {
	matched := collections.Filter(items, func(candidate *OutreachRollup) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachRollups(store OutreachRollupStore, query *OutreachRollupQuery) []*OutreachRollup {
	return query.Apply(store.List())
}

// OutreachRollupWorkflow moves outreach rollups through their life cycle and keeps a journal of what it did.
type OutreachRollupWorkflow struct {
	Store     OutreachRollupStore
	Validator *OutreachRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachRollupWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachRollupWorkflow) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach rollup %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachRollupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OutreachRollupWorkflow) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach rollup %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachRollupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OutreachRollupWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewOutreachRollupWorkflow(store OutreachRollupStore, clockValue clock.Clock) *OutreachRollupWorkflow {
	return &OutreachRollupWorkflow{
		Store:     store,
		Validator: DefaultOutreachRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OutreachRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// OutreachRollupBudgetFit counts how many amounts fit in a budget of 15516.0, in order.
func OutreachRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15516.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
