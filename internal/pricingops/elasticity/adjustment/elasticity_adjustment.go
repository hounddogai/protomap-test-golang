// Package adjustment holds the elasticity adjustment records of pricingops's elasticity work, and the rules,
// stores, and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityAdjustmentStatus where a elasticity adjustment is in its life cycle.
type ElasticityAdjustmentStatus string

const (
	ElasticityAdjustmentStatusOpen     ElasticityAdjustmentStatus = "open"
	ElasticityAdjustmentStatusInReview ElasticityAdjustmentStatus = "in_review"
	ElasticityAdjustmentStatusResolved ElasticityAdjustmentStatus = "resolved"
	ElasticityAdjustmentStatusReopened ElasticityAdjustmentStatus = "reopened"
	ElasticityAdjustmentStatusArchived ElasticityAdjustmentStatus = "archived"
)

// ElasticityAdjustment is one elasticity adjustment, with what the planners need to act on it.
type ElasticityAdjustment struct {
	Code            string
	Name            string
	WindowDays      int
	DurationMinutes int
	VendorID        string
	Notes           string
	PackSize        int
	Threshold       float64
	Status          ElasticityAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityAdjustment) IsTerminal() bool {
	switch e.Status {
	case ElasticityAdjustmentStatusArchived:
		return true
	}
	return false
}

func (e *ElasticityAdjustment) CanMoveTo(next ElasticityAdjustmentStatus) bool {
	switch e.Status {
	case ElasticityAdjustmentStatusOpen:
		switch next {
		case ElasticityAdjustmentStatusResolved:
			return true
		}
		return false
	case ElasticityAdjustmentStatusInReview:
		return next == ElasticityAdjustmentStatusResolved || next == ElasticityAdjustmentStatusReopened
	case ElasticityAdjustmentStatusResolved:
		return next == ElasticityAdjustmentStatusReopened || next == ElasticityAdjustmentStatusArchived
	case ElasticityAdjustmentStatusReopened:
		switch next {
		case ElasticityAdjustmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityAdjustment) MoveTo(next ElasticityAdjustmentStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity adjustment %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "elasticity adjustment", e.Code)
}

func (e *ElasticityAdjustment) ProjectedValue() float64 {
	return math.Round(float64(e.DurationMinutes)*e.Threshold*100) / 100
}

func (e *ElasticityAdjustment) Copy() *ElasticityAdjustment {
	return &ElasticityAdjustment{
		Code:            e.Code,
		Name:            e.Name,
		WindowDays:      e.WindowDays,
		DurationMinutes: e.DurationMinutes,
		VendorID:        e.VendorID,
		Notes:           e.Notes,
		PackSize:        e.PackSize,
		Threshold:       e.Threshold,
		Status:          e.Status,
	}
}

func (e *ElasticityAdjustment) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewElasticityAdjustment starts a elasticity adjustment in status open.
func NewElasticityAdjustment(code string, name string) *ElasticityAdjustment {
	return &ElasticityAdjustment{
		Code:            code,
		Name:            name,
		WindowDays:      0,
		DurationMinutes: 0,
		VendorID:        "",
		Notes:           "",
		PackSize:        0,
		Threshold:       0.0,
		Status:          ElasticityAdjustmentStatusOpen,
	}
}

// ElasticityAdjustmentRule is a rule a elasticity adjustment must pass. Check returns its problems, or none.
type ElasticityAdjustmentRule interface {
	Check(item *ElasticityAdjustment) []string
}

type ElasticityAdjustmentRequiredVendorIDRule struct {
	Message string
}

var _ ElasticityAdjustmentRule = (*ElasticityAdjustmentRequiredVendorIDRule)(nil)

func (e *ElasticityAdjustmentRequiredVendorIDRule) Check(item *ElasticityAdjustment) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityAdjustmentPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ElasticityAdjustmentRule = (*ElasticityAdjustmentPackSizeRangeRule)(nil)

func (e *ElasticityAdjustmentPackSizeRangeRule) Check(item *ElasticityAdjustment) []string {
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

type ElasticityAdjustmentWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ElasticityAdjustmentRule = (*ElasticityAdjustmentWindowDaysRangeRule)(nil)

func (e *ElasticityAdjustmentWindowDaysRangeRule) Check(item *ElasticityAdjustment) []string {
	value := item.WindowDays
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

// ElasticityAdjustmentValidator runs every rule of a elasticity adjustment.
type ElasticityAdjustmentValidator struct {
	Rules []ElasticityAdjustmentRule
}

func (e *ElasticityAdjustmentValidator) Validate(item *ElasticityAdjustment) []string {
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

func (e *ElasticityAdjustmentValidator) RequireValid(item *ElasticityAdjustment) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityAdjustmentValidator) ValidateAll(items []*ElasticityAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityAdjustmentValidator() *ElasticityAdjustmentValidator {
	return &ElasticityAdjustmentValidator{
		Rules: []ElasticityAdjustmentRule{
			&ElasticityAdjustmentRequiredVendorIDRule{Message: "elasticity adjustment needs this field"},
			&ElasticityAdjustmentPackSizeRangeRule{Min: 120, Max: 255},
			&ElasticityAdjustmentWindowDaysRangeRule{Min: 16, Max: 86400},
		},
	}
}

// ElasticityAdjustmentStore keeps elasticity adjustments by code.
type ElasticityAdjustmentStore interface {
	Find(code string) (*ElasticityAdjustment, bool)
	Save(item *ElasticityAdjustment)
	Remove(code string) bool
	List() []*ElasticityAdjustment
}

// MemoryElasticityAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryElasticityAdjustmentStore struct {
	Items map[string]*ElasticityAdjustment
	Order []string
}

var _ ElasticityAdjustmentStore = (*MemoryElasticityAdjustmentStore)(nil)

func (m *MemoryElasticityAdjustmentStore) Find(code string) (*ElasticityAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityAdjustmentStore) Save(item *ElasticityAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryElasticityAdjustmentStore) List() []*ElasticityAdjustment {
	out := []*ElasticityAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityAdjustmentStore() ElasticityAdjustmentStore {
	return &MemoryElasticityAdjustmentStore{Items: map[string]*ElasticityAdjustment{}, Order: []string{}}
}

// CachedElasticityAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedElasticityAdjustmentStore struct {
	Inner  ElasticityAdjustmentStore
	Cache  *cache.TTLCache[*ElasticityAdjustment]
	Hits   int
	Misses int
}

var _ ElasticityAdjustmentStore = (*CachedElasticityAdjustmentStore)(nil)

func (c *CachedElasticityAdjustmentStore) Find(code string) (*ElasticityAdjustment, bool) {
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

func (c *CachedElasticityAdjustmentStore) Save(item *ElasticityAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityAdjustmentStore) List() []*ElasticityAdjustment {
	return c.Inner.List()
}

func NewCachedElasticityAdjustmentStore(inner ElasticityAdjustmentStore, ttl int, clockValue clock.Clock) ElasticityAdjustmentStore {
	return &CachedElasticityAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityAdjustmentQuery selects elasticity adjustments. Empty fields match all.
type ElasticityAdjustmentQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (e *ElasticityAdjustmentQuery) Matches(item *ElasticityAdjustment) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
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

func (e *ElasticityAdjustmentQuery) Apply(items []*ElasticityAdjustment) []*ElasticityAdjustment {
	matched := collections.Filter(items, func(candidate *ElasticityAdjustment) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityAdjustments(store ElasticityAdjustmentStore, query *ElasticityAdjustmentQuery) []*ElasticityAdjustment {
	return query.Apply(store.List())
}

// ElasticityAdjustmentDesk moves elasticity adjustments through their life cycle and keeps a journal of what
// it did.
type ElasticityAdjustmentDesk struct {
	Store     ElasticityAdjustmentStore
	Validator *ElasticityAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticityAdjustmentDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityAdjustmentDesk) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity adjustment %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (e *ElasticityAdjustmentDesk) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity adjustment %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (e *ElasticityAdjustmentDesk) Scan(cutoff int) int {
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

func NewElasticityAdjustmentDesk(store ElasticityAdjustmentStore, clockValue clock.Clock) *ElasticityAdjustmentDesk {
	return &ElasticityAdjustmentDesk{
		Store:     store,
		Validator: DefaultElasticityAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ElasticityAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyElasticityAdjustment names the band a elasticity adjustment score falls in.
func ClassifyElasticityAdjustment(score float64) string {
	if score < 38.7 {
		return "critical"
	}
	if score < 48.1 {
		return "low"
	}
	return "watch"
}

// ElasticityAdjustmentBudgetFit counts how many amounts fit in a budget of 54709.0, in order.
func ElasticityAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54709.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ElasticityAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
