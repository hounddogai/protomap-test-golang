package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierSlotStatus where a seller tier slot is in its life cycle.
type SellerTierSlotStatus string

const (
	SellerTierSlotStatusDraft     SellerTierSlotStatus = "draft"
	SellerTierSlotStatusPending   SellerTierSlotStatus = "pending"
	SellerTierSlotStatusActive    SellerTierSlotStatus = "active"
	SellerTierSlotStatusSuspended SellerTierSlotStatus = "suspended"
	SellerTierSlotStatusClosed    SellerTierSlotStatus = "closed"
)

// SellerTierSlot is a seller tier slot as the seller tier team keeps it.
type SellerTierSlot struct {
	Code         string
	Label        string
	Maximum      float64
	Aisle        string
	Ceiling      float64
	ExpiresAt    int
	ReorderPoint int
	Status       SellerTierSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierSlot) IsTerminal() bool {
	switch s.Status {
	case SellerTierSlotStatusClosed:
		return true
	}
	return false
}

func (s *SellerTierSlot) CanMoveTo(next SellerTierSlotStatus) bool {
	switch s.Status {
	case SellerTierSlotStatusDraft:
		switch next {
		case SellerTierSlotStatusPending:
			return true
		}
		return false
	case SellerTierSlotStatusPending:
		return next == SellerTierSlotStatusActive || next == SellerTierSlotStatusSuspended
	case SellerTierSlotStatusActive:
		return next == SellerTierSlotStatusSuspended || next == SellerTierSlotStatusClosed
	case SellerTierSlotStatusSuspended:
		switch next {
		case SellerTierSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierSlot) MoveTo(next SellerTierSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierSlot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SellerTierSlot) NetVolume() float64 {
	return math.Round((s.Ceiling-s.Maximum)*100) / 100
}

func (s *SellerTierSlot) Copy() *SellerTierSlot {
	return &SellerTierSlot{
		Code:         s.Code,
		Label:        s.Label,
		Maximum:      s.Maximum,
		Aisle:        s.Aisle,
		Ceiling:      s.Ceiling,
		ExpiresAt:    s.ExpiresAt,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *SellerTierSlot) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierSlot starts a seller tier slot in status draft.
func NewSellerTierSlot(code string, label string) *SellerTierSlot {
	return &SellerTierSlot{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		Aisle:        "",
		Ceiling:      0.0,
		ExpiresAt:    0,
		ReorderPoint: 0,
		Status:       SellerTierSlotStatusDraft,
	}
}

// SellerTierSlotRule is a rule a seller tier slot must pass. Check returns its problems, or none.
type SellerTierSlotRule interface {
	Check(item *SellerTierSlot) []string
}

type SellerTierSlotRequiredCodeRule struct {
	Message string
}

var _ SellerTierSlotRule = (*SellerTierSlotRequiredCodeRule)(nil)

func (s *SellerTierSlotRequiredCodeRule) Check(item *SellerTierSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierSlotExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierSlotRule = (*SellerTierSlotExpiresAtRangeRule)(nil)

func (s *SellerTierSlotExpiresAtRangeRule) Check(item *SellerTierSlot) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierSlotLabelLengthRule struct {
	MaxLength int
}

var _ SellerTierSlotRule = (*SellerTierSlotLabelLengthRule)(nil)

func (s *SellerTierSlotLabelLengthRule) Check(item *SellerTierSlot) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierSlotReorderPointRangeRule struct {
	Min int
	Max int
}

var _ SellerTierSlotRule = (*SellerTierSlotReorderPointRangeRule)(nil)

func (s *SellerTierSlotReorderPointRangeRule) Check(item *SellerTierSlot) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierSlotAllowedAisleRule struct {
	Allowed []string
}

var _ SellerTierSlotRule = (*SellerTierSlotAllowedAisleRule)(nil)

func (s *SellerTierSlotAllowedAisleRule) Check(item *SellerTierSlot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is unknown", item.Aisle)}
	}
	return []string{}
}

// SellerTierSlotValidator runs every rule of a seller tier slot.
type SellerTierSlotValidator struct {
	Rules []SellerTierSlotRule
}

func (s *SellerTierSlotValidator) Validate(item *SellerTierSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierSlotValidator) RequireValid(item *SellerTierSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierSlotValidator) ValidateAll(items []*SellerTierSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierSlotValidator() *SellerTierSlotValidator {
	return &SellerTierSlotValidator{
		Rules: []SellerTierSlotRule{
			&SellerTierSlotRequiredCodeRule{Message: "seller tier slot needs an entry"},
			&SellerTierSlotExpiresAtRangeRule{Min: 3600, Max: 86400},
			&SellerTierSlotLabelLengthRule{MaxLength: 3600},
			&SellerTierSlotReorderPointRangeRule{Min: 16, Max: 120},
			&SellerTierSlotAllowedAisleRule{Allowed: []string{"fallback"}},
		},
	}
}

// SellerTierSlotStore keeps seller tier slots by code.
type SellerTierSlotStore interface {
	Find(code string) (*SellerTierSlot, bool)
	Save(item *SellerTierSlot)
	Remove(code string) bool
	List() []*SellerTierSlot
}

// MemorySellerTierSlotStore keeps records in memory, in the order they were first saved.
type MemorySellerTierSlotStore struct {
	Items map[string]*SellerTierSlot
	Order []string
}

var _ SellerTierSlotStore = (*MemorySellerTierSlotStore)(nil)

func (m *MemorySellerTierSlotStore) Find(code string) (*SellerTierSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierSlotStore) Save(item *SellerTierSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierSlotStore) Remove(code string) bool {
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

func (m *MemorySellerTierSlotStore) List() []*SellerTierSlot {
	out := []*SellerTierSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierSlotStore() SellerTierSlotStore {
	return &MemorySellerTierSlotStore{Items: map[string]*SellerTierSlot{}, Order: []string{}}
}

// CachedSellerTierSlotStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierSlotStore struct {
	Inner  SellerTierSlotStore
	Cache  *cache.TTLCache[*SellerTierSlot]
	Hits   int
	Misses int
}

var _ SellerTierSlotStore = (*CachedSellerTierSlotStore)(nil)

func (c *CachedSellerTierSlotStore) Find(code string) (*SellerTierSlot, bool) {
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

func (c *CachedSellerTierSlotStore) Save(item *SellerTierSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierSlotStore) List() []*SellerTierSlot {
	return c.Inner.List()
}

func NewCachedSellerTierSlotStore(inner SellerTierSlotStore, ttl int, clockValue clock.Clock) SellerTierSlotStore {
	return &CachedSellerTierSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierSlotQuery selects seller tier slots. Empty fields match all.
type SellerTierSlotQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *SellerTierSlotQuery) Matches(item *SellerTierSlot) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierSlotQuery) Apply(items []*SellerTierSlot) []*SellerTierSlot {
	matched := collections.Filter(items, func(candidate *SellerTierSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierSlots(store SellerTierSlotStore, query *SellerTierSlotQuery) []*SellerTierSlot {
	return query.Apply(store.List())
}

// SellerTierSlotModifier is one step of the seller tier slot calculation.
type SellerTierSlotModifier interface {
	Describe() string
	Adjust(item *SellerTierSlot, value float64) float64
}

type SellerTierSlotMaximumOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierSlotModifier = (*SellerTierSlotMaximumOffsetAdjuster)(nil)

func (s *SellerTierSlotMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", s.Weight)
}

func (s *SellerTierSlotMaximumOffsetAdjuster) Adjust(item *SellerTierSlot, value float64) float64 {
	return value + item.Maximum*s.Weight
}

type CapSellerTierSlotAdjuster struct {
	Cap float64
}

var _ SellerTierSlotModifier = (*CapSellerTierSlotAdjuster)(nil)

func (c *CapSellerTierSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierSlotAdjuster) Adjust(item *SellerTierSlot, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSellerTierSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierSlotModifier = (*FlaggedSellerTierSlotAdjuster)(nil)

func (f *FlaggedSellerTierSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierSlotAdjuster) Adjust(item *SellerTierSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SellerTierSlotEngine runs the seller tier slot steps in order and keeps a trace of each.
type SellerTierSlotEngine struct {
	Steps   []SellerTierSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierSlotEngine) Compute(item *SellerTierSlot) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierSlotEngine) EvaluateAll(items []*SellerTierSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierSlotEngine(flagsValue *flags.Registry) *SellerTierSlotEngine {
	return &SellerTierSlotEngine{
		Steps: []SellerTierSlotModifier{
			&SellerTierSlotMaximumOffsetAdjuster{Weight: 0.76},
			&CapSellerTierSlotAdjuster{Cap: 39452.0},
			&FlaggedSellerTierSlotAdjuster{Flags: flagsValue, Flag: "seller-tier-slot-regional", Percent: -4.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 94002.5,
	}
}

// SellerTierSlotCoordinator moves seller tier slots through their life cycle and keeps a journal of what it
// did.
type SellerTierSlotCoordinator struct {
	Store     SellerTierSlotStore
	Validator *SellerTierSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierSlotEngine
}

func (s *SellerTierSlotCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierSlotCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier slot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierSlotStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SellerTierSlotCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier slot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierSlotStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SellerTierSlotCoordinator) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier slot %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierSlotCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSellerTierSlotCoordinator(store SellerTierSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierSlotCoordinator {
	return &SellerTierSlotCoordinator{
		Store:     store,
		Validator: DefaultSellerTierSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierSlotEngine(flagsValue),
	}
}

func SellerTierSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func SellerTierSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// SellerTierSlotBudgetFit counts how many amounts fit in a budget of 57716.0, in order.
func SellerTierSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57716.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeSellerTierSlotCode puts a seller tier slot code in its canonical STS- form.
func NormalizeSellerTierSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STS-") {
		return clean
	}
	return fmt.Sprintf("STS-%v", strings.ReplaceAll(clean, " ", "-"))
}
