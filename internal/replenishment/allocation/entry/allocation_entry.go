// Package entry holds the allocation entry records of replenishment's allocation work, and the rules, stores,
// and calculations around them.
package entry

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

// AllocationEntryStatus where a allocation entry is in its life cycle.
type AllocationEntryStatus string

const (
	AllocationEntryStatusRequested AllocationEntryStatus = "requested"
	AllocationEntryStatusGranted   AllocationEntryStatus = "granted"
	AllocationEntryStatusRevoked   AllocationEntryStatus = "revoked"
	AllocationEntryStatusExpired   AllocationEntryStatus = "expired"
)

// AllocationEntry is one allocation entry, with what the planners need to act on it.
type AllocationEntry struct {
	Code         string
	Title        string
	Active       bool
	Ceiling      float64
	Attempts     int
	Visible      bool
	CreatedAt    int
	Ratio        float64
	Locale       string
	DiscountRate float64
	Status       AllocationEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationEntry) IsTerminal() bool {
	switch a.Status {
	case AllocationEntryStatusExpired:
		return true
	}
	return false
}

func (a *AllocationEntry) CanMoveTo(next AllocationEntryStatus) bool {
	switch a.Status {
	case AllocationEntryStatusRequested:
		return next == AllocationEntryStatusGranted || next == AllocationEntryStatusExpired
	case AllocationEntryStatusGranted:
		return next == AllocationEntryStatusRevoked || next == AllocationEntryStatusExpired
	case AllocationEntryStatusRevoked:
		return next == AllocationEntryStatusExpired
	}
	return false
}

func (a *AllocationEntry) MoveTo(next AllocationEntryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation entry %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationEntry) Label() string {
	return fmt.Sprintf("%v %v", "allocation entry", a.Code)
}

func (a *AllocationEntry) EffectiveVolume() float64 {
	return math.Round((float64(a.Attempts)-a.DiscountRate)*100) / 100
}

func (a *AllocationEntry) Copy() *AllocationEntry {
	return &AllocationEntry{
		Code:         a.Code,
		Title:        a.Title,
		Active:       a.Active,
		Ceiling:      a.Ceiling,
		Attempts:     a.Attempts,
		Visible:      a.Visible,
		CreatedAt:    a.CreatedAt,
		Ratio:        a.Ratio,
		Locale:       a.Locale,
		DiscountRate: a.DiscountRate,
		Status:       a.Status,
	}
}

func (a *AllocationEntry) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAllocationEntry starts a allocation entry in status requested.
func NewAllocationEntry(code string, title string) *AllocationEntry {
	return &AllocationEntry{
		Code:         code,
		Title:        title,
		Active:       false,
		Ceiling:      0.0,
		Attempts:     0,
		Visible:      false,
		CreatedAt:    0,
		Ratio:        0.0,
		Locale:       "",
		DiscountRate: 0.0,
		Status:       AllocationEntryStatusRequested,
	}
}

// AllocationEntryRule is a rule a allocation entry must pass. Check returns its problems, or none.
type AllocationEntryRule interface {
	Check(item *AllocationEntry) []string
}

type AllocationEntryCodePrefixRule struct {
	Prefix string
}

var _ AllocationEntryRule = (*AllocationEntryCodePrefixRule)(nil)

func (a *AllocationEntryCodePrefixRule) Check(item *AllocationEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationEntryCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationEntryRule = (*AllocationEntryCeilingRangeRule)(nil)

func (a *AllocationEntryCeilingRangeRule) Check(item *AllocationEntry) []string {
	value := item.Ceiling
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationEntryLocaleLengthRule struct {
	MaxLength int
}

var _ AllocationEntryRule = (*AllocationEntryLocaleLengthRule)(nil)

func (a *AllocationEntryLocaleLengthRule) Check(item *AllocationEntry) []string {
	size := len(item.Locale)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationEntryAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AllocationEntryRule = (*AllocationEntryAttemptsRangeRule)(nil)

func (a *AllocationEntryAttemptsRangeRule) Check(item *AllocationEntry) []string {
	value := item.Attempts
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationEntryRequiredCodeRule struct {
	Message string
}

var _ AllocationEntryRule = (*AllocationEntryRequiredCodeRule)(nil)

func (a *AllocationEntryRequiredCodeRule) Check(item *AllocationEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationEntryTitleLengthRule struct {
	MaxLength int
}

var _ AllocationEntryRule = (*AllocationEntryTitleLengthRule)(nil)

func (a *AllocationEntryTitleLengthRule) Check(item *AllocationEntry) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationEntryValidator runs every rule of a allocation entry.
type AllocationEntryValidator struct {
	Rules []AllocationEntryRule
}

func (a *AllocationEntryValidator) Validate(item *AllocationEntry) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationEntryValidator) RequireValid(item *AllocationEntry) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationEntryValidator) ValidateAll(items []*AllocationEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationEntryValidator() *AllocationEntryValidator {
	return &AllocationEntryValidator{
		Rules: []AllocationEntryRule{
			&AllocationEntryCodePrefixRule{Prefix: "X"},
			&AllocationEntryCeilingRangeRule{Min: 2.4, Max: 3928.5},
			&AllocationEntryLocaleLengthRule{MaxLength: 120},
			&AllocationEntryAttemptsRangeRule{Min: 80, Max: 80},
			&AllocationEntryRequiredCodeRule{Message: "allocation entry needs a value"},
			&AllocationEntryTitleLengthRule{MaxLength: 32},
		},
	}
}

// AllocationEntryStore keeps allocation entries by code.
type AllocationEntryStore interface {
	Find(code string) (*AllocationEntry, bool)
	Save(item *AllocationEntry)
	Remove(code string) bool
	List() []*AllocationEntry
}

// MemoryAllocationEntryStore keeps records in memory, in the order they were first saved.
type MemoryAllocationEntryStore struct {
	Items map[string]*AllocationEntry
	Order []string
}

var _ AllocationEntryStore = (*MemoryAllocationEntryStore)(nil)

func (m *MemoryAllocationEntryStore) Find(code string) (*AllocationEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationEntryStore) Save(item *AllocationEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationEntryStore) Remove(code string) bool {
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

func (m *MemoryAllocationEntryStore) List() []*AllocationEntry {
	out := []*AllocationEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationEntryStore() AllocationEntryStore {
	return &MemoryAllocationEntryStore{Items: map[string]*AllocationEntry{}, Order: []string{}}
}

// CachedAllocationEntryStore serves reads from a short-lived cache in front of another store.
type CachedAllocationEntryStore struct {
	Inner  AllocationEntryStore
	Cache  *cache.TTLCache[*AllocationEntry]
	Hits   int
	Misses int
}

var _ AllocationEntryStore = (*CachedAllocationEntryStore)(nil)

func (c *CachedAllocationEntryStore) Find(code string) (*AllocationEntry, bool) {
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

func (c *CachedAllocationEntryStore) Save(item *AllocationEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationEntryStore) List() []*AllocationEntry {
	return c.Inner.List()
}

func NewCachedAllocationEntryStore(inner AllocationEntryStore, ttl int, clockValue clock.Clock) AllocationEntryStore {
	return &CachedAllocationEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationEntryQuery selects allocation entries. Empty fields match all.
type AllocationEntryQuery struct {
	Locale      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (a *AllocationEntryQuery) Matches(item *AllocationEntry) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.Attempts < a.MinAttempts {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationEntryQuery) Apply(items []*AllocationEntry) []*AllocationEntry {
	matched := collections.Filter(items, func(candidate *AllocationEntry) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationEntries(store AllocationEntryStore, query *AllocationEntryQuery) []*AllocationEntry {
	return query.Apply(store.List())
}

// AllocationEntryFactor is one step of the allocation entry calculation.
type AllocationEntryFactor interface {
	Describe() string
	Adjust(item *AllocationEntry, value float64) float64
}

type AllocationEntryRatioOffsetAdjuster struct {
	Weight float64
}

var _ AllocationEntryFactor = (*AllocationEntryRatioOffsetAdjuster)(nil)

func (a *AllocationEntryRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", a.Weight)
}

func (a *AllocationEntryRatioOffsetAdjuster) Adjust(item *AllocationEntry, value float64) float64 {
	return value + item.Ratio*a.Weight
}

type RoundingAllocationEntryAdjuster struct {
	Step float64
}

var _ AllocationEntryFactor = (*RoundingAllocationEntryAdjuster)(nil)

func (r *RoundingAllocationEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationEntryAdjuster) Adjust(item *AllocationEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapAllocationEntryAdjuster struct {
	Cap float64
}

var _ AllocationEntryFactor = (*CapAllocationEntryAdjuster)(nil)

func (c *CapAllocationEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationEntryAdjuster) Adjust(item *AllocationEntry, value float64) float64 {
	return min(value, c.Cap)
}

// AllocationEntryEngine runs the allocation entry steps in order and keeps a trace of each.
type AllocationEntryEngine struct {
	Steps   []AllocationEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationEntryEngine) Run(item *AllocationEntry) float64 {
	current := item.EffectiveVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationEntryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationEntryEngine) EvaluateAll(items []*AllocationEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAllocationEntryEngine() *AllocationEntryEngine {
	return &AllocationEntryEngine{
		Steps: []AllocationEntryFactor{
			&AllocationEntryRatioOffsetAdjuster{Weight: 1.68},
			&RoundingAllocationEntryAdjuster{Step: 0.5},
			&CapAllocationEntryAdjuster{Cap: 11618.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 52107.3,
	}
}

// AllocationEntryService moves allocation entries through their life cycle and keeps a journal of what it
// did.
type AllocationEntryService struct {
	Store     AllocationEntryStore
	Validator *AllocationEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationEntryEngine
}

func (a *AllocationEntryService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationEntryService) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation entry %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationEntryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AllocationEntryService) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation entry %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationEntryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AllocationEntryService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation entry %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationEntryService) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationEntryService(store AllocationEntryStore, clockValue clock.Clock) *AllocationEntryService {
	return &AllocationEntryService{
		Store:     store,
		Validator: DefaultAllocationEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationEntryEngine(),
	}
}

func AllocationEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAllocationEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAllocationEntry names the band a allocation entry score falls in.
func ClassifyAllocationEntry(score float64) string {
	if score < 51.1 {
		return "critical"
	}
	if score < 55.8 {
		return "minimal"
	}
	if score < 64.4 {
		return "medium"
	}
	return "ok"
}
