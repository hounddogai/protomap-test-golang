package request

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

// ShrinkDraftStatus where a shrink draft is in its life cycle.
type ShrinkDraftStatus string

const (
	ShrinkDraftStatusDraft     ShrinkDraftStatus = "draft"
	ShrinkDraftStatusPending   ShrinkDraftStatus = "pending"
	ShrinkDraftStatusActive    ShrinkDraftStatus = "active"
	ShrinkDraftStatusSuspended ShrinkDraftStatus = "suspended"
	ShrinkDraftStatusClosed    ShrinkDraftStatus = "closed"
)

// ShrinkDraft is one shrink draft, with what the planners need to act on it.
type ShrinkDraft struct {
	Code       string
	Label      string
	Pinned     bool
	MarginRate float64
	EndsAt     int
	BatchSize  int
	VendorID   string
	Priority   int
	Status     ShrinkDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkDraft) IsTerminal() bool {
	switch s.Status {
	case ShrinkDraftStatusClosed:
		return true
	}
	return false
}

func (s *ShrinkDraft) CanMoveTo(next ShrinkDraftStatus) bool {
	switch s.Status {
	case ShrinkDraftStatusDraft:
		return next == ShrinkDraftStatusSuspended || next == ShrinkDraftStatusClosed
	case ShrinkDraftStatusPending:
		return next == ShrinkDraftStatusSuspended || next == ShrinkDraftStatusClosed
	case ShrinkDraftStatusActive:
		switch next {
		case ShrinkDraftStatusSuspended, ShrinkDraftStatusClosed:
			return true
		}
		return false
	case ShrinkDraftStatusSuspended:
		switch next {
		case ShrinkDraftStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkDraft) MoveTo(next ShrinkDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "shrink draft", s.Code)
}

func (s *ShrinkDraft) ProjectedTotal() float64 {
	return math.Round(float64(s.EndsAt)*float64(s.Priority)*100) / 100
}

func (s *ShrinkDraft) Copy() *ShrinkDraft {
	return &ShrinkDraft{
		Code:       s.Code,
		Label:      s.Label,
		Pinned:     s.Pinned,
		MarginRate: s.MarginRate,
		EndsAt:     s.EndsAt,
		BatchSize:  s.BatchSize,
		VendorID:   s.VendorID,
		Priority:   s.Priority,
		Status:     s.Status,
	}
}

func (s *ShrinkDraft) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkDraft starts a shrink draft in status draft.
func NewShrinkDraft(code string, label string) *ShrinkDraft {
	return &ShrinkDraft{
		Code:       code,
		Label:      label,
		Pinned:     false,
		MarginRate: 0.0,
		EndsAt:     0,
		BatchSize:  0,
		VendorID:   "",
		Priority:   0,
		Status:     ShrinkDraftStatusDraft,
	}
}

// ShrinkDraftRule is a rule a shrink draft must pass. Check returns its problems, or none.
type ShrinkDraftRule interface {
	Check(item *ShrinkDraft) []string
}

type ShrinkDraftMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkDraftRule = (*ShrinkDraftMarginRateRangeRule)(nil)

func (s *ShrinkDraftMarginRateRangeRule) Check(item *ShrinkDraft) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShrinkDraftBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ ShrinkDraftRule = (*ShrinkDraftBatchSizeRangeRule)(nil)

func (s *ShrinkDraftBatchSizeRangeRule) Check(item *ShrinkDraft) []string {
	value := item.BatchSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkDraftVendorIDLengthRule struct {
	MaxLength int
}

var _ ShrinkDraftRule = (*ShrinkDraftVendorIDLengthRule)(nil)

func (s *ShrinkDraftVendorIDLengthRule) Check(item *ShrinkDraft) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkDraftRequiredVendorIDRule struct {
	Message string
}

var _ ShrinkDraftRule = (*ShrinkDraftRequiredVendorIDRule)(nil)

func (s *ShrinkDraftRequiredVendorIDRule) Check(item *ShrinkDraft) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkDraftCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkDraftRule = (*ShrinkDraftCodeLengthRule)(nil)

func (s *ShrinkDraftCodeLengthRule) Check(item *ShrinkDraft) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkDraftValidator runs every rule of a shrink draft.
type ShrinkDraftValidator struct {
	Rules []ShrinkDraftRule
}

func (s *ShrinkDraftValidator) Validate(item *ShrinkDraft) []string {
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

func (s *ShrinkDraftValidator) RequireValid(item *ShrinkDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkDraftValidator) ValidateAll(items []*ShrinkDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkDraftValidator() *ShrinkDraftValidator {
	return &ShrinkDraftValidator{
		Rules: []ShrinkDraftRule{
			&ShrinkDraftMarginRateRangeRule{Min: 2.6, Max: 736.2},
			&ShrinkDraftBatchSizeRangeRule{Min: 64, Max: 1000},
			&ShrinkDraftVendorIDLengthRule{MaxLength: 3600},
			&ShrinkDraftRequiredVendorIDRule{Message: "shrink draft needs a value"},
			&ShrinkDraftCodeLengthRule{MaxLength: 3600},
		},
	}
}

// ShrinkDraftStore keeps shrink drafts by code.
type ShrinkDraftStore interface {
	Find(code string) (*ShrinkDraft, bool)
	Save(item *ShrinkDraft)
	Remove(code string) bool
	List() []*ShrinkDraft
}

// MemoryShrinkDraftStore keeps records in memory, in the order they were first saved.
type MemoryShrinkDraftStore struct {
	Items map[string]*ShrinkDraft
	Order []string
}

var _ ShrinkDraftStore = (*MemoryShrinkDraftStore)(nil)

func (m *MemoryShrinkDraftStore) Find(code string) (*ShrinkDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkDraftStore) Save(item *ShrinkDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkDraftStore) Remove(code string) bool {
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

func (m *MemoryShrinkDraftStore) List() []*ShrinkDraft {
	out := []*ShrinkDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkDraftStore() ShrinkDraftStore {
	return &MemoryShrinkDraftStore{Items: map[string]*ShrinkDraft{}, Order: []string{}}
}

// CachedShrinkDraftStore serves reads from a short-lived cache in front of another store.
type CachedShrinkDraftStore struct {
	Inner  ShrinkDraftStore
	Cache  *cache.TTLCache[*ShrinkDraft]
	Hits   int
	Misses int
}

var _ ShrinkDraftStore = (*CachedShrinkDraftStore)(nil)

func (c *CachedShrinkDraftStore) Find(code string) (*ShrinkDraft, bool) {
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

func (c *CachedShrinkDraftStore) Save(item *ShrinkDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkDraftStore) List() []*ShrinkDraft {
	return c.Inner.List()
}

func NewCachedShrinkDraftStore(inner ShrinkDraftStore, ttl int, clockValue clock.Clock) ShrinkDraftStore {
	return &CachedShrinkDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkDraftQuery selects shrink drafts. Empty fields match all.
type ShrinkDraftQuery struct {
	Label        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *ShrinkDraftQuery) Matches(item *ShrinkDraft) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkDraftQuery) Apply(items []*ShrinkDraft) []*ShrinkDraft {
	matched := collections.Filter(items, func(candidate *ShrinkDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkDrafts(store ShrinkDraftStore, query *ShrinkDraftQuery) []*ShrinkDraft {
	return query.Apply(store.List())
}

// ShrinkDraftStep is one step of the shrink draft calculation.
type ShrinkDraftStep interface {
	Describe() string
	Adjust(item *ShrinkDraft, value float64) float64
}

type LabelShrinkDraftAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkDraftStep = (*LabelShrinkDraftAdjuster)(nil)

func (l *LabelShrinkDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelShrinkDraftAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredShrinkDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkDraftStep = (*TieredShrinkDraftAdjuster)(nil)

func (tsda *TieredShrinkDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsda.Bounds))
}

func (tsda *TieredShrinkDraftAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	for index := range len(tsda.Bounds) {
		if value <= tsda.Bounds[index] && index < len(tsda.Rates) {
			return value * tsda.Rates[index]
		}
	}
	return value
}

type FlaggedShrinkDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkDraftStep = (*FlaggedShrinkDraftAdjuster)(nil)

func (f *FlaggedShrinkDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkDraftAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ShrinkDraftBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkDraftStep = (*ShrinkDraftBatchSizeOffsetAdjuster)(nil)

func (s *ShrinkDraftBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", s.Weight)
}

func (s *ShrinkDraftBatchSizeOffsetAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	return value + float64(item.BatchSize)*s.Weight
}

type RoundingShrinkDraftAdjuster struct {
	Step float64
}

var _ ShrinkDraftStep = (*RoundingShrinkDraftAdjuster)(nil)

func (r *RoundingShrinkDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkDraftAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShrinkDraftAdjuster struct {
	Cap float64
}

var _ ShrinkDraftStep = (*CapShrinkDraftAdjuster)(nil)

func (c *CapShrinkDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkDraftAdjuster) Adjust(item *ShrinkDraft, value float64) float64 {
	return min(value, c.Cap)
}

// ShrinkDraftEngine runs the shrink draft steps in order and keeps a trace of each.
type ShrinkDraftEngine struct {
	Steps   []ShrinkDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkDraftEngine) Price(item *ShrinkDraft) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkDraftEngine) EvaluateAll(items []*ShrinkDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShrinkDraftEngine(flagsValue *flags.Registry) *ShrinkDraftEngine {
	return &ShrinkDraftEngine{
		Steps: []ShrinkDraftStep{
			&LabelShrinkDraftAdjuster{Factors: map[string]float64{"north": 0.97}},
			&TieredShrinkDraftAdjuster{Bounds: []float64{3911.0, 9267.0}, Rates: []float64{0.82, 0.84}},
			&FlaggedShrinkDraftAdjuster{Flags: flagsValue, Flag: "shrink-draft-adaptive", Percent: -6.0},
			&ShrinkDraftBatchSizeOffsetAdjuster{Weight: 1.76},
			&RoundingShrinkDraftAdjuster{Step: 1.0},
			&CapShrinkDraftAdjuster{Cap: 23085.0},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 41031.0,
	}
}

// ShrinkDraftManager moves shrink drafts through their life cycle and keeps a journal of what it did.
type ShrinkDraftManager struct {
	Store     ShrinkDraftStore
	Validator *ShrinkDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkDraftEngine
}

func (s *ShrinkDraftManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkDraftManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShrinkDraftManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShrinkDraftManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink draft %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkDraftManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewShrinkDraftManager(store ShrinkDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShrinkDraftManager {
	return &ShrinkDraftManager{
		Store:     store,
		Validator: DefaultShrinkDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkDraftEngine(flagsValue),
	}
}

func ShrinkDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeShrinkDraftCode puts a shrink draft code in its canonical SD- form.
func NormalizeShrinkDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SD-") {
		return clean
	}
	return fmt.Sprintf("SD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ShrinkDraftBudgetFit counts how many amounts fit in a budget of 37755.0, in order.
func ShrinkDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37755.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
