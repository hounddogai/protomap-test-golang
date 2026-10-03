package checkpoint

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

// SettlementExceptionStatus where a settlement exception is in its life cycle.
type SettlementExceptionStatus string

const (
	SettlementExceptionStatusDraft     SettlementExceptionStatus = "draft"
	SettlementExceptionStatusPending   SettlementExceptionStatus = "pending"
	SettlementExceptionStatusActive    SettlementExceptionStatus = "active"
	SettlementExceptionStatusSuspended SettlementExceptionStatus = "suspended"
	SettlementExceptionStatusClosed    SettlementExceptionStatus = "closed"
)

// SettlementException is one settlement exception, with what the planners need to act on it.
type SettlementException struct {
	Code    string
	Label   string
	Ceiling float64
	Limit   int
	Name    string
	Maximum float64
	Status  SettlementExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementException) IsTerminal() bool {
	switch s.Status {
	case SettlementExceptionStatusClosed:
		return true
	}
	return false
}

func (s *SettlementException) CanMoveTo(next SettlementExceptionStatus) bool {
	switch s.Status {
	case SettlementExceptionStatusDraft:
		return next == SettlementExceptionStatusActive
	case SettlementExceptionStatusPending:
		return next == SettlementExceptionStatusActive
	case SettlementExceptionStatusActive:
		switch next {
		case SettlementExceptionStatusSuspended, SettlementExceptionStatusClosed:
			return true
		}
		return false
	case SettlementExceptionStatusSuspended:
		switch next {
		case SettlementExceptionStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementException) MoveTo(next SettlementExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementException) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SettlementException) EffectiveLoad() float64 {
	return math.Round(float64(s.Limit)*s.Ceiling*100) / 100
}

func (s *SettlementException) Copy() *SettlementException {
	return &SettlementException{
		Code:    s.Code,
		Label:   s.Label,
		Ceiling: s.Ceiling,
		Limit:   s.Limit,
		Name:    s.Name,
		Maximum: s.Maximum,
		Status:  s.Status,
	}
}

func (s *SettlementException) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementException starts a settlement exception in status draft.
func NewSettlementException(code string, label string) *SettlementException {
	return &SettlementException{
		Code:    code,
		Label:   label,
		Ceiling: 0.0,
		Limit:   0,
		Name:    "",
		Maximum: 0.0,
		Status:  SettlementExceptionStatusDraft,
	}
}

// SettlementExceptionRule is a rule a settlement exception must pass. Check returns its problems, or none.
type SettlementExceptionRule interface {
	Check(item *SettlementException) []string
}

type SettlementExceptionCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementExceptionRule = (*SettlementExceptionCeilingRangeRule)(nil)

func (s *SettlementExceptionCeilingRangeRule) Check(item *SettlementException) []string {
	value := item.Ceiling
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementExceptionLimitRangeRule struct {
	Min int
	Max int
}

var _ SettlementExceptionRule = (*SettlementExceptionLimitRangeRule)(nil)

func (s *SettlementExceptionLimitRangeRule) Check(item *SettlementException) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementExceptionAllowedLabelRule struct {
	Allowed []string
}

var _ SettlementExceptionRule = (*SettlementExceptionAllowedLabelRule)(nil)

func (s *SettlementExceptionAllowedLabelRule) Check(item *SettlementException) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type SettlementExceptionCodeLengthRule struct {
	MaxLength int
}

var _ SettlementExceptionRule = (*SettlementExceptionCodeLengthRule)(nil)

func (s *SettlementExceptionCodeLengthRule) Check(item *SettlementException) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementExceptionCodePrefixRule struct {
	Prefix string
}

var _ SettlementExceptionRule = (*SettlementExceptionCodePrefixRule)(nil)

func (s *SettlementExceptionCodePrefixRule) Check(item *SettlementException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// SettlementExceptionValidator runs every rule of a settlement exception.
type SettlementExceptionValidator struct {
	Rules []SettlementExceptionRule
}

func (s *SettlementExceptionValidator) Validate(item *SettlementException) []string {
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

func (s *SettlementExceptionValidator) RequireValid(item *SettlementException) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementExceptionValidator) ValidateAll(items []*SettlementException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementExceptionValidator() *SettlementExceptionValidator {
	return &SettlementExceptionValidator{
		Rules: []SettlementExceptionRule{
			&SettlementExceptionCeilingRangeRule{Min: 7.5, Max: 1556.5},
			&SettlementExceptionLimitRangeRule{Min: 255, Max: 1000},
			&SettlementExceptionAllowedLabelRule{Allowed: []string{"legacy", "batched"}},
			&SettlementExceptionCodeLengthRule{MaxLength: 16},
			&SettlementExceptionCodePrefixRule{Prefix: "X"},
		},
	}
}

// SettlementExceptionStore keeps settlement exceptions by code.
type SettlementExceptionStore interface {
	Find(code string) (*SettlementException, bool)
	Save(item *SettlementException)
	Remove(code string) bool
	List() []*SettlementException
}

// MemorySettlementExceptionStore keeps records in memory, in the order they were first saved.
type MemorySettlementExceptionStore struct {
	Items map[string]*SettlementException
	Order []string
}

var _ SettlementExceptionStore = (*MemorySettlementExceptionStore)(nil)

func (m *MemorySettlementExceptionStore) Find(code string) (*SettlementException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementExceptionStore) Save(item *SettlementException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementExceptionStore) Remove(code string) bool {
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

func (m *MemorySettlementExceptionStore) List() []*SettlementException {
	out := []*SettlementException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementExceptionStore() SettlementExceptionStore {
	return &MemorySettlementExceptionStore{Items: map[string]*SettlementException{}, Order: []string{}}
}

// CachedSettlementExceptionStore serves reads from a short-lived cache in front of another store.
type CachedSettlementExceptionStore struct {
	Inner  SettlementExceptionStore
	Cache  *cache.TTLCache[*SettlementException]
	Hits   int
	Misses int
}

var _ SettlementExceptionStore = (*CachedSettlementExceptionStore)(nil)

func (c *CachedSettlementExceptionStore) Find(code string) (*SettlementException, bool) {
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

func (c *CachedSettlementExceptionStore) Save(item *SettlementException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementExceptionStore) List() []*SettlementException {
	return c.Inner.List()
}

func NewCachedSettlementExceptionStore(inner SettlementExceptionStore, ttl int, clockValue clock.Clock) SettlementExceptionStore {
	return &CachedSettlementExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementExceptionQuery selects settlement exceptions. Empty fields match all.
type SettlementExceptionQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *SettlementExceptionQuery) Matches(item *SettlementException) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementExceptionQuery) Apply(items []*SettlementException) []*SettlementException {
	matched := collections.Filter(items, func(candidate *SettlementException) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementExceptions(store SettlementExceptionStore, query *SettlementExceptionQuery) []*SettlementException {
	return query.Apply(store.List())
}

// SettlementExceptionAdjuster is one step of the settlement exception calculation.
type SettlementExceptionAdjuster interface {
	Describe() string
	Adjust(item *SettlementException, value float64) float64
}

type FlaggedSettlementExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementExceptionAdjuster = (*FlaggedSettlementExceptionAdjuster)(nil)

func (f *FlaggedSettlementExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementExceptionAdjuster) Adjust(item *SettlementException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredSettlementExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementExceptionAdjuster = (*TieredSettlementExceptionAdjuster)(nil)

func (tsea *TieredSettlementExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsea.Bounds))
}

func (tsea *TieredSettlementExceptionAdjuster) Adjust(item *SettlementException, value float64) float64 {
	for index := range len(tsea.Bounds) {
		if value <= tsea.Bounds[index] && index < len(tsea.Rates) {
			return value * tsea.Rates[index]
		}
	}
	return value
}

type PercentSettlementExceptionAdjuster struct {
	Percent float64
}

var _ SettlementExceptionAdjuster = (*PercentSettlementExceptionAdjuster)(nil)

func (p *PercentSettlementExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementExceptionAdjuster) Adjust(item *SettlementException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumSettlementExceptionAdjuster struct {
	Minimum float64
}

var _ SettlementExceptionAdjuster = (*MinimumSettlementExceptionAdjuster)(nil)

func (m *MinimumSettlementExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementExceptionAdjuster) Adjust(item *SettlementException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapSettlementExceptionAdjuster struct {
	Cap float64
}

var _ SettlementExceptionAdjuster = (*CapSettlementExceptionAdjuster)(nil)

func (c *CapSettlementExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementExceptionAdjuster) Adjust(item *SettlementException, value float64) float64 {
	return min(value, c.Cap)
}

// SettlementExceptionEngine runs the settlement exception steps in order and keeps a trace of each.
type SettlementExceptionEngine struct {
	Steps   []SettlementExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementExceptionEngine) Price(item *SettlementException) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SettlementExceptionEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementExceptionEngine) EvaluateAll(items []*SettlementException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementExceptionEngine(flagsValue *flags.Registry) *SettlementExceptionEngine {
	return &SettlementExceptionEngine{
		Steps: []SettlementExceptionAdjuster{
			&FlaggedSettlementExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-exception-lenient",
				Percent: 0.3,
			},
			&TieredSettlementExceptionAdjuster{
				Bounds: []float64{20.0, 4934.0, 6338.0},
				Rates:  []float64{1.08, 0.94, 0.97},
			},
			&PercentSettlementExceptionAdjuster{Percent: 3.8},
			&MinimumSettlementExceptionAdjuster{Minimum: 3.0},
			&CapSettlementExceptionAdjuster{Cap: 30541.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 55324.7,
	}
}

// SettlementExceptionCoordinator moves settlement exceptions through their life cycle and keeps a journal of
// what it did.
type SettlementExceptionCoordinator struct {
	Store     SettlementExceptionStore
	Validator *SettlementExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementExceptionEngine
}

func (s *SettlementExceptionCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementExceptionCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement exception %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementExceptionStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SettlementExceptionCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement exception %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementExceptionStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SettlementExceptionCoordinator) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement exception %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementExceptionCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewSettlementExceptionCoordinator(store SettlementExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementExceptionCoordinator {
	return &SettlementExceptionCoordinator{
		Store:     store,
		Validator: DefaultSettlementExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementExceptionEngine(flagsValue),
	}
}

func SettlementExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeSettlementExceptionCode puts a settlement exception code in its canonical SE- form.
func NormalizeSettlementExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SE-") {
		return clean
	}
	return fmt.Sprintf("SE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySettlementException names the band a settlement exception score falls in.
func ClassifySettlementException(score float64) string {
	if score < 30.1 {
		return "ok"
	}
	if score < 85.7 {
		return "high"
	}
	return "elevated"
}

func SettlementExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
