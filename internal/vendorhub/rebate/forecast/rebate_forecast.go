// Package forecast holds the rebate forecast records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package forecast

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

// RebateForecastStatus where a rebate forecast is in its life cycle.
type RebateForecastStatus string

const (
	RebateForecastStatusOpen     RebateForecastStatus = "open"
	RebateForecastStatusInReview RebateForecastStatus = "in_review"
	RebateForecastStatusResolved RebateForecastStatus = "resolved"
	RebateForecastStatusReopened RebateForecastStatus = "reopened"
	RebateForecastStatusArchived RebateForecastStatus = "archived"
)

// RebateForecast is a rebate forecast as the rebate team keeps it.
type RebateForecast struct {
	Code        string
	Name        string
	Reviewer    string
	Cost        float64
	ShelfCode   string
	PromoCode   string
	Description string
	SKU         string
	Timezone    string
	TaxCode     string
	Ceiling     float64
	Status      RebateForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateForecast) IsTerminal() bool {
	switch r.Status {
	case RebateForecastStatusArchived:
		return true
	}
	return false
}

func (r *RebateForecast) CanMoveTo(next RebateForecastStatus) bool {
	switch r.Status {
	case RebateForecastStatusOpen:
		switch next {
		case RebateForecastStatusInReview, RebateForecastStatusArchived:
			return true
		}
		return false
	case RebateForecastStatusInReview:
		switch next {
		case RebateForecastStatusResolved, RebateForecastStatusArchived:
			return true
		}
		return false
	case RebateForecastStatusResolved:
		switch next {
		case RebateForecastStatusArchived:
			return true
		}
		return false
	case RebateForecastStatusReopened:
		return next == RebateForecastStatusArchived
	}
	return false
}

func (r *RebateForecast) MoveTo(next RebateForecastStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate forecast %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateForecast) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RebateForecast) NetTotal() float64 {
	return math.Round((r.Cost-r.Ceiling)*100) / 100
}

func (r *RebateForecast) Copy() *RebateForecast {
	return &RebateForecast{
		Code:        r.Code,
		Name:        r.Name,
		Reviewer:    r.Reviewer,
		Cost:        r.Cost,
		ShelfCode:   r.ShelfCode,
		PromoCode:   r.PromoCode,
		Description: r.Description,
		SKU:         r.SKU,
		Timezone:    r.Timezone,
		TaxCode:     r.TaxCode,
		Ceiling:     r.Ceiling,
		Status:      r.Status,
	}
}

func (r *RebateForecast) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateForecast starts a rebate forecast in status open.
func NewRebateForecast(code string, name string) *RebateForecast {
	return &RebateForecast{
		Code:        code,
		Name:        name,
		Reviewer:    "",
		Cost:        0.0,
		ShelfCode:   "",
		PromoCode:   "",
		Description: "",
		SKU:         "",
		Timezone:    "",
		TaxCode:     "",
		Ceiling:     0.0,
		Status:      RebateForecastStatusOpen,
	}
}

// RebateForecastRule is a rule a rebate forecast must pass. Check returns its problems, or none.
type RebateForecastRule interface {
	Check(item *RebateForecast) []string
}

type RebateForecastReviewerLengthRule struct {
	MaxLength int
}

var _ RebateForecastRule = (*RebateForecastReviewerLengthRule)(nil)

func (r *RebateForecastReviewerLengthRule) Check(item *RebateForecast) []string {
	size := len(item.Reviewer)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateForecastRequiredCodeRule struct {
	Message string
}

var _ RebateForecastRule = (*RebateForecastRequiredCodeRule)(nil)

func (r *RebateForecastRequiredCodeRule) Check(item *RebateForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateForecastRequiredShelfCodeRule struct {
	Message string
}

var _ RebateForecastRule = (*RebateForecastRequiredShelfCodeRule)(nil)

func (r *RebateForecastRequiredShelfCodeRule) Check(item *RebateForecast) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateForecastRequiredNameRule struct {
	Message string
}

var _ RebateForecastRule = (*RebateForecastRequiredNameRule)(nil)

func (r *RebateForecastRequiredNameRule) Check(item *RebateForecast) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateForecastRequiredReviewerRule struct {
	Message string
}

var _ RebateForecastRule = (*RebateForecastRequiredReviewerRule)(nil)

func (r *RebateForecastRequiredReviewerRule) Check(item *RebateForecast) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateForecastShelfCodeLengthRule struct {
	MaxLength int
}

var _ RebateForecastRule = (*RebateForecastShelfCodeLengthRule)(nil)

func (r *RebateForecastShelfCodeLengthRule) Check(item *RebateForecast) []string {
	size := len(item.ShelfCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateForecastValidator runs every rule of a rebate forecast.
type RebateForecastValidator struct {
	Rules []RebateForecastRule
}

func (r *RebateForecastValidator) Validate(item *RebateForecast) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateForecastValidator) RequireValid(item *RebateForecast) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateForecastValidator) ValidateAll(items []*RebateForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateForecastValidator() *RebateForecastValidator {
	return &RebateForecastValidator{
		Rules: []RebateForecastRule{
			&RebateForecastReviewerLengthRule{MaxLength: 86400},
			&RebateForecastRequiredCodeRule{Message: "rebate forecast needs a value"},
			&RebateForecastRequiredShelfCodeRule{Message: "rebate forecast needs this field"},
			&RebateForecastRequiredNameRule{Message: "rebate forecast needs this field"},
			&RebateForecastRequiredReviewerRule{Message: "rebate forecast needs this field"},
			&RebateForecastShelfCodeLengthRule{MaxLength: 1000},
		},
	}
}

// RebateForecastStore keeps rebate forecasts by code.
type RebateForecastStore interface {
	Find(code string) (*RebateForecast, bool)
	Save(item *RebateForecast)
	Remove(code string) bool
	List() []*RebateForecast
}

// MemoryRebateForecastStore keeps records in memory, in the order they were first saved.
type MemoryRebateForecastStore struct {
	Items map[string]*RebateForecast
	Order []string
}

var _ RebateForecastStore = (*MemoryRebateForecastStore)(nil)

func (m *MemoryRebateForecastStore) Find(code string) (*RebateForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateForecastStore) Save(item *RebateForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateForecastStore) Remove(code string) bool {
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

func (m *MemoryRebateForecastStore) List() []*RebateForecast {
	out := []*RebateForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateForecastStore() RebateForecastStore {
	return &MemoryRebateForecastStore{Items: map[string]*RebateForecast{}, Order: []string{}}
}

// CachedRebateForecastStore serves reads from a short-lived cache in front of another store.
type CachedRebateForecastStore struct {
	Inner  RebateForecastStore
	Cache  *cache.TTLCache[*RebateForecast]
	Hits   int
	Misses int
}

var _ RebateForecastStore = (*CachedRebateForecastStore)(nil)

func (c *CachedRebateForecastStore) Find(code string) (*RebateForecast, bool) {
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

func (c *CachedRebateForecastStore) Save(item *RebateForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateForecastStore) List() []*RebateForecast {
	return c.Inner.List()
}

func NewCachedRebateForecastStore(inner RebateForecastStore, ttl int, clockValue clock.Clock) RebateForecastStore {
	return &CachedRebateForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateForecastQuery selects rebate forecasts. Empty fields match all.
type RebateForecastQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (r *RebateForecastQuery) Matches(item *RebateForecast) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Ceiling < r.MinCeiling {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateForecastQuery) Apply(items []*RebateForecast) []*RebateForecast {
	matched := collections.Filter(items, func(candidate *RebateForecast) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateForecasts(store RebateForecastStore, query *RebateForecastQuery) []*RebateForecast {
	return query.Apply(store.List())
}

// RebateForecastWorkflow moves rebate forecasts through their life cycle and keeps a journal of what it did.
type RebateForecastWorkflow struct {
	Store     RebateForecastStore
	Validator *RebateForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RebateForecastWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateForecastWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate forecast %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateForecastStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RebateForecastWorkflow) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate forecast %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateForecastStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RebateForecastWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateForecastWorkflow(store RebateForecastStore, clockValue clock.Clock) *RebateForecastWorkflow {
	return &RebateForecastWorkflow{
		Store:     store,
		Validator: DefaultRebateForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RebateForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRebateForecast names the band a rebate forecast score falls in.
func ClassifyRebateForecast(score float64) string {
	if score < 6.0 {
		return "watch"
	}
	if score < 26.0 {
		return "minimal"
	}
	if score < 39.8 {
		return "low"
	}
	return "high"
}
