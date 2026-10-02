// Package claim holds the click reserve claim records of omnichannel's click reserve work, and the rules,
// stores, and calculations around them.
package claim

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

// ClickReserveClaimStatus where a click reserve claim is in its life cycle.
type ClickReserveClaimStatus string

const (
	ClickReserveClaimStatusRequested ClickReserveClaimStatus = "requested"
	ClickReserveClaimStatusGranted   ClickReserveClaimStatus = "granted"
	ClickReserveClaimStatusRevoked   ClickReserveClaimStatus = "revoked"
	ClickReserveClaimStatusExpired   ClickReserveClaimStatus = "expired"
)

// ClickReserveClaim is one click reserve claim, with what the planners need to act on it.
type ClickReserveClaim struct {
	Code       string
	Name       string
	Summary    string
	BatchSize  int
	Limit      int
	Timezone   string
	BasketSize int
	Status     ClickReserveClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveClaim) IsTerminal() bool {
	switch c.Status {
	case ClickReserveClaimStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveClaim) CanMoveTo(next ClickReserveClaimStatus) bool {
	switch c.Status {
	case ClickReserveClaimStatusRequested:
		return next == ClickReserveClaimStatusGranted
	case ClickReserveClaimStatusGranted:
		return next == ClickReserveClaimStatusRevoked || next == ClickReserveClaimStatusExpired
	case ClickReserveClaimStatusRevoked:
		return next == ClickReserveClaimStatusExpired
	}
	return false
}

func (c *ClickReserveClaim) MoveTo(next ClickReserveClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveClaim) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClickReserveClaim) WeightedTotal() float64 {
	return math.Round((float64(c.BasketSize)-float64(c.Limit))*100) / 100
}

func (c *ClickReserveClaim) Copy() *ClickReserveClaim {
	return &ClickReserveClaim{
		Code:       c.Code,
		Name:       c.Name,
		Summary:    c.Summary,
		BatchSize:  c.BatchSize,
		Limit:      c.Limit,
		Timezone:   c.Timezone,
		BasketSize: c.BasketSize,
		Status:     c.Status,
	}
}

func (c *ClickReserveClaim) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveClaim starts a click reserve claim in status requested.
func NewClickReserveClaim(code string, name string) *ClickReserveClaim {
	return &ClickReserveClaim{
		Code:       code,
		Name:       name,
		Summary:    "",
		BatchSize:  0,
		Limit:      0,
		Timezone:   "",
		BasketSize: 0,
		Status:     ClickReserveClaimStatusRequested,
	}
}

// ClickReserveClaimRule is a rule a click reserve claim must pass. Check returns its problems, or none.
type ClickReserveClaimRule interface {
	Check(item *ClickReserveClaim) []string
}

type ClickReserveClaimCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveClaimRule = (*ClickReserveClaimCodePrefixRule)(nil)

func (c *ClickReserveClaimCodePrefixRule) Check(item *ClickReserveClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveClaimAllowedNameRule struct {
	Allowed []string
}

var _ ClickReserveClaimRule = (*ClickReserveClaimAllowedNameRule)(nil)

func (c *ClickReserveClaimAllowedNameRule) Check(item *ClickReserveClaim) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type ClickReserveClaimBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveClaimRule = (*ClickReserveClaimBasketSizeRangeRule)(nil)

func (c *ClickReserveClaimBasketSizeRangeRule) Check(item *ClickReserveClaim) []string {
	value := item.BasketSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ClickReserveClaimValidator runs every rule of a click reserve claim.
type ClickReserveClaimValidator struct {
	Rules []ClickReserveClaimRule
}

func (c *ClickReserveClaimValidator) Validate(item *ClickReserveClaim) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveClaimValidator) RequireValid(item *ClickReserveClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveClaimValidator) ValidateAll(items []*ClickReserveClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveClaimValidator() *ClickReserveClaimValidator {
	return &ClickReserveClaimValidator{
		Rules: []ClickReserveClaimRule{
			&ClickReserveClaimCodePrefixRule{Prefix: "ACM"},
			&ClickReserveClaimAllowedNameRule{Allowed: []string{"primary", "seasonal"}},
			&ClickReserveClaimBasketSizeRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// ClickReserveClaimStore keeps click reserve claims by code.
type ClickReserveClaimStore interface {
	Find(code string) (*ClickReserveClaim, bool)
	Save(item *ClickReserveClaim)
	Remove(code string) bool
	List() []*ClickReserveClaim
}

// MemoryClickReserveClaimStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveClaimStore struct {
	Items map[string]*ClickReserveClaim
	Order []string
}

var _ ClickReserveClaimStore = (*MemoryClickReserveClaimStore)(nil)

func (m *MemoryClickReserveClaimStore) Find(code string) (*ClickReserveClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveClaimStore) Save(item *ClickReserveClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveClaimStore) Remove(code string) bool {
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

func (m *MemoryClickReserveClaimStore) List() []*ClickReserveClaim {
	out := []*ClickReserveClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveClaimStore() ClickReserveClaimStore {
	return &MemoryClickReserveClaimStore{Items: map[string]*ClickReserveClaim{}, Order: []string{}}
}

// CachedClickReserveClaimStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveClaimStore struct {
	Inner  ClickReserveClaimStore
	Cache  *cache.TTLCache[*ClickReserveClaim]
	Hits   int
	Misses int
}

var _ ClickReserveClaimStore = (*CachedClickReserveClaimStore)(nil)

func (c *CachedClickReserveClaimStore) Find(code string) (*ClickReserveClaim, bool) {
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

func (c *CachedClickReserveClaimStore) Save(item *ClickReserveClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveClaimStore) List() []*ClickReserveClaim {
	return c.Inner.List()
}

func NewCachedClickReserveClaimStore(inner ClickReserveClaimStore, ttl int, clockValue clock.Clock) ClickReserveClaimStore {
	return &CachedClickReserveClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveClaimQuery selects click reserve claims. Empty fields match all.
type ClickReserveClaimQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveClaimQuery) Matches(item *ClickReserveClaim) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.BatchSize < c.MinBatchSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveClaimQuery) Apply(items []*ClickReserveClaim) []*ClickReserveClaim {
	matched := collections.Filter(items, func(candidate *ClickReserveClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveClaims(store ClickReserveClaimStore, query *ClickReserveClaimQuery) []*ClickReserveClaim {
	return query.Apply(store.List())
}

// ClickReserveClaimStep is one step of the click reserve claim calculation.
type ClickReserveClaimStep interface {
	Describe() string
	Adjust(item *ClickReserveClaim, value float64) float64
}

type PercentClickReserveClaimAdjuster struct {
	Percent float64
}

var _ ClickReserveClaimStep = (*PercentClickReserveClaimAdjuster)(nil)

func (p *PercentClickReserveClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveClaimAdjuster) Adjust(item *ClickReserveClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingClickReserveClaimAdjuster struct {
	Step float64
}

var _ ClickReserveClaimStep = (*RoundingClickReserveClaimAdjuster)(nil)

func (r *RoundingClickReserveClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveClaimAdjuster) Adjust(item *ClickReserveClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapClickReserveClaimAdjuster struct {
	Cap float64
}

var _ ClickReserveClaimStep = (*CapClickReserveClaimAdjuster)(nil)

func (c *CapClickReserveClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveClaimAdjuster) Adjust(item *ClickReserveClaim, value float64) float64 {
	return min(value, c.Cap)
}

// ClickReserveClaimEngine runs the click reserve claim steps in order and keeps a trace of each.
type ClickReserveClaimEngine struct {
	Steps   []ClickReserveClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveClaimEngine) Compute(item *ClickReserveClaim) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClickReserveClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveClaimEngine) EvaluateAll(items []*ClickReserveClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveClaimEngine() *ClickReserveClaimEngine {
	return &ClickReserveClaimEngine{
		Steps: []ClickReserveClaimStep{
			&PercentClickReserveClaimAdjuster{Percent: -4.2},
			&RoundingClickReserveClaimAdjuster{Step: 0.1},
			&CapClickReserveClaimAdjuster{Cap: 3909.0},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 58156.5,
	}
}

// ClickReserveClaimView how screens and exports show a click reserve claim.
type ClickReserveClaimView struct {
	Code         string
	Name         string
	Summary      string
	BatchSize    string
	Limit        string
	TimezoneText string
	BasketSize   string
	StatusLabel  string
}

func ToClickReserveClaimView(item *ClickReserveClaim) *ClickReserveClaimView {
	return &ClickReserveClaimView{
		Code:         text.Truncate(item.Code, 120),
		Name:         text.Truncate(item.Name, 120),
		Summary:      item.Summary,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Limit:        strconv.Itoa(item.Limit),
		TimezoneText: item.Timezone,
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveClaimViews(items []*ClickReserveClaim) []*ClickReserveClaimView {
	views := []*ClickReserveClaimView{}
	for _, item := range items {
		views = append(views, ToClickReserveClaimView(item))
	}
	return views
}

func SumClickReserveClaimView(view *ClickReserveClaimView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedLimit) + float64(parsedBasketSize), nil
}

// ClickReserveClaimManager moves click reserve claims through their life cycle and keeps a journal of what it
// did.
type ClickReserveClaimManager struct {
	Store     ClickReserveClaimStore
	Validator *ClickReserveClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveClaimEngine
}

func (c *ClickReserveClaimManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveClaimManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve claim %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ClickReserveClaimManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve claim %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ClickReserveClaimManager) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve claim %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveClaimManager) Sweep(cutoff int) int {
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

func NewClickReserveClaimManager(store ClickReserveClaimStore, clockValue clock.Clock) *ClickReserveClaimManager {
	return &ClickReserveClaimManager{
		Store:     store,
		Validator: DefaultClickReserveClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveClaimEngine(),
	}
}

func ClickReserveClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClickReserveClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
