// Package profile holds the clearance profile records of pricingops's clearance work, and the rules, stores,
// and calculations around them.
package profile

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

// ClearanceProfileStatus where a clearance profile is in its life cycle.
type ClearanceProfileStatus string

const (
	ClearanceProfileStatusPlanned    ClearanceProfileStatus = "planned"
	ClearanceProfileStatusScheduled  ClearanceProfileStatus = "scheduled"
	ClearanceProfileStatusInProgress ClearanceProfileStatus = "in_progress"
	ClearanceProfileStatusCompleted  ClearanceProfileStatus = "completed"
	ClearanceProfileStatusCancelled  ClearanceProfileStatus = "cancelled"
)

// ClearanceProfile is a clearance profile as the clearance team keeps it.
type ClearanceProfile struct {
	Code    string
	Title   string
	Visible bool
	Maximum float64
	StoreID string
	Ceiling float64
	Status  ClearanceProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceProfile) IsTerminal() bool {
	switch c.Status {
	case ClearanceProfileStatusCancelled:
		return true
	}
	return false
}

func (c *ClearanceProfile) CanMoveTo(next ClearanceProfileStatus) bool {
	switch c.Status {
	case ClearanceProfileStatusPlanned:
		switch next {
		case ClearanceProfileStatusInProgress:
			return true
		}
		return false
	case ClearanceProfileStatusScheduled:
		return next == ClearanceProfileStatusInProgress || next == ClearanceProfileStatusCancelled
	case ClearanceProfileStatusInProgress:
		return next == ClearanceProfileStatusCompleted
	case ClearanceProfileStatusCompleted:
		switch next {
		case ClearanceProfileStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceProfile) MoveTo(next ClearanceProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceProfile) Label() string {
	return fmt.Sprintf("%v %v", "clearance profile", c.Code)
}

func (c *ClearanceProfile) NetTotal() float64 {
	return math.Round((c.Maximum+c.Ceiling)*100) / 100
}

func (c *ClearanceProfile) Copy() *ClearanceProfile {
	return &ClearanceProfile{
		Code:    c.Code,
		Title:   c.Title,
		Visible: c.Visible,
		Maximum: c.Maximum,
		StoreID: c.StoreID,
		Ceiling: c.Ceiling,
		Status:  c.Status,
	}
}

func (c *ClearanceProfile) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClearanceProfile starts a clearance profile in status planned.
func NewClearanceProfile(code string, title string) *ClearanceProfile {
	return &ClearanceProfile{
		Code:    code,
		Title:   title,
		Visible: false,
		Maximum: 0.0,
		StoreID: "",
		Ceiling: 0.0,
		Status:  ClearanceProfileStatusPlanned,
	}
}

// ClearanceProfileRule is a rule a clearance profile must pass. Check returns its problems, or none.
type ClearanceProfileRule interface {
	Check(item *ClearanceProfile) []string
}

type ClearanceProfileMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceProfileRule = (*ClearanceProfileMaximumRangeRule)(nil)

func (c *ClearanceProfileMaximumRangeRule) Check(item *ClearanceProfile) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceProfileTitleLengthRule struct {
	MaxLength int
}

var _ ClearanceProfileRule = (*ClearanceProfileTitleLengthRule)(nil)

func (c *ClearanceProfileTitleLengthRule) Check(item *ClearanceProfile) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceProfileRequiredTitleRule struct {
	Message string
}

var _ ClearanceProfileRule = (*ClearanceProfileRequiredTitleRule)(nil)

func (c *ClearanceProfileRequiredTitleRule) Check(item *ClearanceProfile) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceProfileAllowedTitleRule struct {
	Allowed []string
}

var _ ClearanceProfileRule = (*ClearanceProfileAllowedTitleRule)(nil)

func (c *ClearanceProfileAllowedTitleRule) Check(item *ClearanceProfile) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is above maximum", item.Title)}
	}
	return []string{}
}

// ClearanceProfileValidator runs every rule of a clearance profile.
type ClearanceProfileValidator struct {
	Rules []ClearanceProfileRule
}

func (c *ClearanceProfileValidator) Validate(item *ClearanceProfile) []string {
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

func (c *ClearanceProfileValidator) RequireValid(item *ClearanceProfile) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceProfileValidator) ValidateAll(items []*ClearanceProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceProfileValidator() *ClearanceProfileValidator {
	return &ClearanceProfileValidator{
		Rules: []ClearanceProfileRule{
			&ClearanceProfileMaximumRangeRule{Min: 5.0, Max: 857.2},
			&ClearanceProfileTitleLengthRule{MaxLength: 32},
			&ClearanceProfileRequiredTitleRule{Message: "clearance profile needs an entry"},
			&ClearanceProfileAllowedTitleRule{Allowed: []string{"seasonal", "batched", "lenient"}},
		},
	}
}

// ClearanceProfileStore keeps clearance profiles by code.
type ClearanceProfileStore interface {
	Find(code string) (*ClearanceProfile, bool)
	Save(item *ClearanceProfile)
	Remove(code string) bool
	List() []*ClearanceProfile
}

// MemoryClearanceProfileStore keeps records in memory, in the order they were first saved.
type MemoryClearanceProfileStore struct {
	Items map[string]*ClearanceProfile
	Order []string
}

var _ ClearanceProfileStore = (*MemoryClearanceProfileStore)(nil)

func (m *MemoryClearanceProfileStore) Find(code string) (*ClearanceProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceProfileStore) Save(item *ClearanceProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceProfileStore) Remove(code string) bool {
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

func (m *MemoryClearanceProfileStore) List() []*ClearanceProfile {
	out := []*ClearanceProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceProfileStore() ClearanceProfileStore {
	return &MemoryClearanceProfileStore{Items: map[string]*ClearanceProfile{}, Order: []string{}}
}

// CachedClearanceProfileStore serves reads from a short-lived cache in front of another store.
type CachedClearanceProfileStore struct {
	Inner  ClearanceProfileStore
	Cache  *cache.TTLCache[*ClearanceProfile]
	Hits   int
	Misses int
}

var _ ClearanceProfileStore = (*CachedClearanceProfileStore)(nil)

func (c *CachedClearanceProfileStore) Find(code string) (*ClearanceProfile, bool) {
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

func (c *CachedClearanceProfileStore) Save(item *ClearanceProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceProfileStore) List() []*ClearanceProfile {
	return c.Inner.List()
}

func NewCachedClearanceProfileStore(inner ClearanceProfileStore, ttl int, clockValue clock.Clock) ClearanceProfileStore {
	return &CachedClearanceProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceProfileQuery selects clearance profiles. Empty fields match all.
type ClearanceProfileQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (c *ClearanceProfileQuery) Matches(item *ClearanceProfile) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Maximum < c.MinMaximum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceProfileQuery) Apply(items []*ClearanceProfile) []*ClearanceProfile {
	matched := collections.Filter(items, func(candidate *ClearanceProfile) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceProfiles(store ClearanceProfileStore, query *ClearanceProfileQuery) []*ClearanceProfile {
	return query.Apply(store.List())
}

// ClearanceProfileAdjuster is one step of the clearance profile calculation.
type ClearanceProfileAdjuster interface {
	Describe() string
	Adjust(item *ClearanceProfile, value float64) float64
}

type ClearanceProfileCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceProfileAdjuster = (*ClearanceProfileCeilingOffsetAdjuster)(nil)

func (c *ClearanceProfileCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", c.Weight)
}

func (c *ClearanceProfileCeilingOffsetAdjuster) Adjust(item *ClearanceProfile, value float64) float64 {
	return value + item.Ceiling*c.Weight
}

type CapClearanceProfileAdjuster struct {
	Cap float64
}

var _ ClearanceProfileAdjuster = (*CapClearanceProfileAdjuster)(nil)

func (c *CapClearanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceProfileAdjuster) Adjust(item *ClearanceProfile, value float64) float64 {
	return min(value, c.Cap)
}

type PercentClearanceProfileAdjuster struct {
	Percent float64
}

var _ ClearanceProfileAdjuster = (*PercentClearanceProfileAdjuster)(nil)

func (p *PercentClearanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceProfileAdjuster) Adjust(item *ClearanceProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredClearanceProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceProfileAdjuster = (*TieredClearanceProfileAdjuster)(nil)

func (tcpa *TieredClearanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredClearanceProfileAdjuster) Adjust(item *ClearanceProfile, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

// ClearanceProfileEngine runs the clearance profile steps in order and keeps a trace of each.
type ClearanceProfileEngine struct {
	Steps   []ClearanceProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceProfileEngine) Run(item *ClearanceProfile) float64 {
	current := item.NetTotal()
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

func (c *ClearanceProfileEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceProfileEngine) EvaluateAll(items []*ClearanceProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceProfileEngine() *ClearanceProfileEngine {
	return &ClearanceProfileEngine{
		Steps: []ClearanceProfileAdjuster{
			&ClearanceProfileCeilingOffsetAdjuster{Weight: 1.67},
			&CapClearanceProfileAdjuster{Cap: 12771.0},
			&PercentClearanceProfileAdjuster{Percent: -23.2},
			&TieredClearanceProfileAdjuster{Bounds: []float64{2284.0, 8696.0}, Rates: []float64{1.13, 1.02}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 53860.6,
	}
}

// ClearanceProfileManager moves clearance profiles through their life cycle and keeps a journal of what it
// did.
type ClearanceProfileManager struct {
	Store     ClearanceProfileStore
	Validator *ClearanceProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClearanceProfileEngine
}

func (c *ClearanceProfileManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceProfileManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance profile %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceProfileStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ClearanceProfileManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance profile %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceProfileStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ClearanceProfileManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("clearance profile %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClearanceProfileManager) ReviewStale(cutoff int) int {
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

func NewClearanceProfileManager(store ClearanceProfileStore, clockValue clock.Clock) *ClearanceProfileManager {
	return &ClearanceProfileManager{
		Store:     store,
		Validator: DefaultClearanceProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClearanceProfileEngine(),
	}
}

func ClearanceProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClearanceProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
