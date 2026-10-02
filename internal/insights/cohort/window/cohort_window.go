// Package window holds the cohort window records of insights's cohort work, and the rules, stores, and
// calculations around them.
package window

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

// CohortWindowStatus where a cohort window is in its life cycle.
type CohortWindowStatus string

const (
	CohortWindowStatusRequested CohortWindowStatus = "requested"
	CohortWindowStatusGranted   CohortWindowStatus = "granted"
	CohortWindowStatusRevoked   CohortWindowStatus = "revoked"
	CohortWindowStatusExpired   CohortWindowStatus = "expired"
)

// CohortWindow is a cohort window. Its code is unique within a tenant.
type CohortWindow struct {
	Code       string
	Name       string
	Attributes map[string]string
	PackSize   int
	Attempts   int
	Approved   bool
	Aisle      string
	Limit      int
	Status     CohortWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortWindow) IsTerminal() bool {
	switch c.Status {
	case CohortWindowStatusExpired:
		return true
	}
	return false
}

func (c *CohortWindow) CanMoveTo(next CohortWindowStatus) bool {
	switch c.Status {
	case CohortWindowStatusRequested:
		return next == CohortWindowStatusGranted || next == CohortWindowStatusExpired
	case CohortWindowStatusGranted:
		return next == CohortWindowStatusRevoked
	case CohortWindowStatusRevoked:
		switch next {
		case CohortWindowStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortWindow) MoveTo(next CohortWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortWindow) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CohortWindow) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CohortWindow) EffectiveVolume() float64 {
	return math.Round(float64(c.Attempts)*float64(c.PackSize)*100) / 100
}

func (c *CohortWindow) Copy() *CohortWindow {
	return &CohortWindow{
		Code:       c.Code,
		Name:       c.Name,
		Attributes: c.Attributes,
		PackSize:   c.PackSize,
		Attempts:   c.Attempts,
		Approved:   c.Approved,
		Aisle:      c.Aisle,
		Limit:      c.Limit,
		Status:     c.Status,
	}
}

func (c *CohortWindow) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCohortWindow starts a cohort window in status requested.
func NewCohortWindow(code string, name string) *CohortWindow {
	return &CohortWindow{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		PackSize:   0,
		Attempts:   0,
		Approved:   false,
		Aisle:      "",
		Limit:      0,
		Status:     CohortWindowStatusRequested,
	}
}

// CohortWindowRule is a rule a cohort window must pass. Check returns its problems, or none.
type CohortWindowRule interface {
	Check(item *CohortWindow) []string
}

type CohortWindowRequiredNameRule struct {
	Message string
}

var _ CohortWindowRule = (*CohortWindowRequiredNameRule)(nil)

func (c *CohortWindowRequiredNameRule) Check(item *CohortWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortWindowNameLengthRule struct {
	MaxLength int
}

var _ CohortWindowRule = (*CohortWindowNameLengthRule)(nil)

func (c *CohortWindowNameLengthRule) Check(item *CohortWindow) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortWindowRequiredAisleRule struct {
	Message string
}

var _ CohortWindowRule = (*CohortWindowRequiredAisleRule)(nil)

func (c *CohortWindowRequiredAisleRule) Check(item *CohortWindow) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortWindowValidator runs every rule of a cohort window.
type CohortWindowValidator struct {
	Rules []CohortWindowRule
}

func (c *CohortWindowValidator) Validate(item *CohortWindow) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortWindowValidator) RequireValid(item *CohortWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortWindowValidator) ValidateAll(items []*CohortWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortWindowValidator() *CohortWindowValidator {
	return &CohortWindowValidator{
		Rules: []CohortWindowRule{
			&CohortWindowRequiredNameRule{Message: "cohort window needs a value"},
			&CohortWindowNameLengthRule{MaxLength: 80},
			&CohortWindowRequiredAisleRule{Message: "cohort window needs an entry"},
		},
	}
}

// CohortWindowStore keeps cohort windows by code.
type CohortWindowStore interface {
	Find(code string) (*CohortWindow, bool)
	Save(item *CohortWindow)
	Remove(code string) bool
	List() []*CohortWindow
}

// MemoryCohortWindowStore keeps records in memory, in the order they were first saved.
type MemoryCohortWindowStore struct {
	Items map[string]*CohortWindow
	Order []string
}

var _ CohortWindowStore = (*MemoryCohortWindowStore)(nil)

func (m *MemoryCohortWindowStore) Find(code string) (*CohortWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortWindowStore) Save(item *CohortWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortWindowStore) Remove(code string) bool {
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

func (m *MemoryCohortWindowStore) List() []*CohortWindow {
	out := []*CohortWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortWindowStore() CohortWindowStore {
	return &MemoryCohortWindowStore{Items: map[string]*CohortWindow{}, Order: []string{}}
}

// CachedCohortWindowStore serves reads from a short-lived cache in front of another store.
type CachedCohortWindowStore struct {
	Inner  CohortWindowStore
	Cache  *cache.TTLCache[*CohortWindow]
	Hits   int
	Misses int
}

var _ CohortWindowStore = (*CachedCohortWindowStore)(nil)

func (c *CachedCohortWindowStore) Find(code string) (*CohortWindow, bool) {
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

func (c *CachedCohortWindowStore) Save(item *CohortWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortWindowStore) List() []*CohortWindow {
	return c.Inner.List()
}

func NewCachedCohortWindowStore(inner CohortWindowStore, ttl int, clockValue clock.Clock) CohortWindowStore {
	return &CachedCohortWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortWindowQuery selects cohort windows. Empty fields match all.
type CohortWindowQuery struct {
	Name     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (c *CohortWindowQuery) Matches(item *CohortWindow) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Limit < c.MinLimit {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortWindowQuery) Apply(items []*CohortWindow) []*CohortWindow {
	matched := collections.Filter(items, func(candidate *CohortWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortWindows(store CohortWindowStore, query *CohortWindowQuery) []*CohortWindow {
	return query.Apply(store.List())
}

// CohortWindowStep is one step of the cohort window calculation.
type CohortWindowStep interface {
	Describe() string
	Adjust(item *CohortWindow, value float64) float64
}

type CapCohortWindowAdjuster struct {
	Cap float64
}

var _ CohortWindowStep = (*CapCohortWindowAdjuster)(nil)

func (c *CapCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortWindowAdjuster) Adjust(item *CohortWindow, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCohortWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortWindowStep = (*TieredCohortWindowAdjuster)(nil)

func (tcwa *TieredCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcwa.Bounds))
}

func (tcwa *TieredCohortWindowAdjuster) Adjust(item *CohortWindow, value float64) float64 {
	for index := range len(tcwa.Bounds) {
		if value <= tcwa.Bounds[index] && index < len(tcwa.Rates) {
			return value * tcwa.Rates[index]
		}
	}
	return value
}

type FlaggedCohortWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortWindowStep = (*FlaggedCohortWindowAdjuster)(nil)

func (f *FlaggedCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortWindowAdjuster) Adjust(item *CohortWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CohortWindowAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ CohortWindowStep = (*CohortWindowAttemptsOffsetAdjuster)(nil)

func (c *CohortWindowAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", c.Weight)
}

func (c *CohortWindowAttemptsOffsetAdjuster) Adjust(item *CohortWindow, value float64) float64 {
	return value + float64(item.Attempts)*c.Weight
}

// CohortWindowEngine runs the cohort window steps in order and keeps a trace of each.
type CohortWindowEngine struct {
	Steps   []CohortWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortWindowEngine) Price(item *CohortWindow) float64 {
	current := item.EffectiveVolume()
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

func (c *CohortWindowEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortWindowEngine) EvaluateAll(items []*CohortWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCohortWindowEngine(flagsValue *flags.Registry) *CohortWindowEngine {
	return &CohortWindowEngine{
		Steps: []CohortWindowStep{
			&CapCohortWindowAdjuster{Cap: 10891.0},
			&TieredCohortWindowAdjuster{Bounds: []float64{6062.0, 9170.0}, Rates: []float64{1.08, 1.19}},
			&FlaggedCohortWindowAdjuster{Flags: flagsValue, Flag: "cohort-window-strict", Percent: -1.2},
			&CohortWindowAttemptsOffsetAdjuster{Weight: 0.96},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 27360.2,
	}
}

// CohortWindowManager moves cohort windows through their life cycle and keeps a journal of what it did.
type CohortWindowManager struct {
	Store     CohortWindowStore
	Validator *CohortWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortWindowEngine
}

func (c *CohortWindowManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortWindowManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort window %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortWindowStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CohortWindowManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort window %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortWindowStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CohortWindowManager) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort window %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortWindowManager) ReviewStale(cutoff int) int {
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

func NewCohortWindowManager(store CohortWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortWindowManager {
	return &CohortWindowManager{
		Store:     store,
		Validator: DefaultCohortWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortWindowEngine(flagsValue),
	}
}

func CohortWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func CohortWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
