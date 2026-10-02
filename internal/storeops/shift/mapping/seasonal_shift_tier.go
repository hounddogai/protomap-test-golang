package mapping

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalShiftTierStatus where a seasonal shift tier is in its life cycle.
type SeasonalShiftTierStatus string

const (
	SeasonalShiftTierStatusIdle     SeasonalShiftTierStatus = "idle"
	SeasonalShiftTierStatusWarming  SeasonalShiftTierStatus = "warming"
	SeasonalShiftTierStatusReady    SeasonalShiftTierStatus = "ready"
	SeasonalShiftTierStatusDraining SeasonalShiftTierStatus = "draining"
	SeasonalShiftTierStatusStopped  SeasonalShiftTierStatus = "stopped"
)

// SeasonalShiftTier is the record of a seasonal shift tier and its current status.
type SeasonalShiftTier struct {
	Code         string
	Label        string
	WindowDays   int
	Locale       string
	Unit         string
	ReorderPoint int
	Status       SeasonalShiftTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalShiftTier) IsTerminal() bool {
	switch s.Status {
	case SeasonalShiftTierStatusStopped:
		return true
	}
	return false
}

func (s *SeasonalShiftTier) CanMoveTo(next SeasonalShiftTierStatus) bool {
	switch s.Status {
	case SeasonalShiftTierStatusIdle:
		return next == SeasonalShiftTierStatusWarming || next == SeasonalShiftTierStatusDraining
	case SeasonalShiftTierStatusWarming:
		return next == SeasonalShiftTierStatusDraining || next == SeasonalShiftTierStatusStopped
	case SeasonalShiftTierStatusReady:
		return next == SeasonalShiftTierStatusStopped
	case SeasonalShiftTierStatusDraining:
		switch next {
		case SeasonalShiftTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalShiftTier) MoveTo(next SeasonalShiftTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal shift tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalShiftTier) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *SeasonalShiftTier) ProjectedLoad() float64 {
	return math.Round(float64(s.WindowDays)*float64(s.ReorderPoint)*100) / 100
}

func (s *SeasonalShiftTier) Copy() *SeasonalShiftTier {
	return &SeasonalShiftTier{
		Code:         s.Code,
		Label:        s.Label,
		WindowDays:   s.WindowDays,
		Locale:       s.Locale,
		Unit:         s.Unit,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *SeasonalShiftTier) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSeasonalShiftTier starts a seasonal shift tier in status idle.
func NewSeasonalShiftTier(code string, label string) *SeasonalShiftTier {
	return &SeasonalShiftTier{
		Code:         code,
		Label:        label,
		WindowDays:   0,
		Locale:       "",
		Unit:         "",
		ReorderPoint: 0,
		Status:       SeasonalShiftTierStatusIdle,
	}
}

// SeasonalShiftTierRule is a rule a seasonal shift tier must pass. Check returns its problems, or none.
type SeasonalShiftTierRule interface {
	Check(item *SeasonalShiftTier) []string
}

type SeasonalShiftTierUnitLengthRule struct {
	MaxLength int
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierUnitLengthRule)(nil)

func (s *SeasonalShiftTierUnitLengthRule) Check(item *SeasonalShiftTier) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalShiftTierAllowedLocaleRule struct {
	Allowed []string
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierAllowedLocaleRule)(nil)

func (s *SeasonalShiftTierAllowedLocaleRule) Check(item *SeasonalShiftTier) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is not allowed", item.Locale)}
	}
	return []string{}
}

type SeasonalShiftTierLocaleLengthRule struct {
	MaxLength int
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierLocaleLengthRule)(nil)

func (s *SeasonalShiftTierLocaleLengthRule) Check(item *SeasonalShiftTier) []string {
	size := len(item.Locale)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalShiftTierRequiredCodeRule struct {
	Message string
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierRequiredCodeRule)(nil)

func (s *SeasonalShiftTierRequiredCodeRule) Check(item *SeasonalShiftTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalShiftTierLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierLabelLengthRule)(nil)

func (s *SeasonalShiftTierLabelLengthRule) Check(item *SeasonalShiftTier) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalShiftTierRequiredLabelRule struct {
	Message string
}

var _ SeasonalShiftTierRule = (*SeasonalShiftTierRequiredLabelRule)(nil)

func (s *SeasonalShiftTierRequiredLabelRule) Check(item *SeasonalShiftTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalShiftTierValidator runs every rule of a seasonal shift tier.
type SeasonalShiftTierValidator struct {
	Rules []SeasonalShiftTierRule
}

func (s *SeasonalShiftTierValidator) Validate(item *SeasonalShiftTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalShiftTierValidator) RequireValid(item *SeasonalShiftTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalShiftTierValidator) ValidateAll(items []*SeasonalShiftTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalShiftTierValidator() *SeasonalShiftTierValidator {
	return &SeasonalShiftTierValidator{
		Rules: []SeasonalShiftTierRule{
			&SeasonalShiftTierUnitLengthRule{MaxLength: 1000},
			&SeasonalShiftTierAllowedLocaleRule{Allowed: []string{"capped", "batched"}},
			&SeasonalShiftTierLocaleLengthRule{MaxLength: 86400},
			&SeasonalShiftTierRequiredCodeRule{Message: "seasonal shift tier needs an entry"},
			&SeasonalShiftTierLabelLengthRule{MaxLength: 3600},
			&SeasonalShiftTierRequiredLabelRule{Message: "seasonal shift tier needs this field"},
		},
	}
}

// SeasonalShiftTierStore keeps seasonal shift tiers by code.
type SeasonalShiftTierStore interface {
	Find(code string) (*SeasonalShiftTier, bool)
	Save(item *SeasonalShiftTier)
	Remove(code string) bool
	List() []*SeasonalShiftTier
}

// MemorySeasonalShiftTierStore keeps records in memory, in the order they were first saved.
type MemorySeasonalShiftTierStore struct {
	Items map[string]*SeasonalShiftTier
	Order []string
}

var _ SeasonalShiftTierStore = (*MemorySeasonalShiftTierStore)(nil)

func (m *MemorySeasonalShiftTierStore) Find(code string) (*SeasonalShiftTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalShiftTierStore) Save(item *SeasonalShiftTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalShiftTierStore) Remove(code string) bool {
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

func (m *MemorySeasonalShiftTierStore) List() []*SeasonalShiftTier {
	out := []*SeasonalShiftTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalShiftTierStore() SeasonalShiftTierStore {
	return &MemorySeasonalShiftTierStore{Items: map[string]*SeasonalShiftTier{}, Order: []string{}}
}

// CachedSeasonalShiftTierStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalShiftTierStore struct {
	Inner  SeasonalShiftTierStore
	Cache  *cache.TTLCache[*SeasonalShiftTier]
	Hits   int
	Misses int
}

var _ SeasonalShiftTierStore = (*CachedSeasonalShiftTierStore)(nil)

func (c *CachedSeasonalShiftTierStore) Find(code string) (*SeasonalShiftTier, bool) {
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

func (c *CachedSeasonalShiftTierStore) Save(item *SeasonalShiftTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalShiftTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalShiftTierStore) List() []*SeasonalShiftTier {
	return c.Inner.List()
}

func NewCachedSeasonalShiftTierStore(inner SeasonalShiftTierStore, ttl int, clockValue clock.Clock) SeasonalShiftTierStore {
	return &CachedSeasonalShiftTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalShiftTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalShiftTierQuery selects seasonal shift tiers. Empty fields match all.
type SeasonalShiftTierQuery struct {
	Locale        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *SeasonalShiftTierQuery) Matches(item *SeasonalShiftTier) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.WindowDays < s.MinWindowDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalShiftTierQuery) Apply(items []*SeasonalShiftTier) []*SeasonalShiftTier {
	matched := collections.Filter(items, func(candidate *SeasonalShiftTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalShiftTiers(store SeasonalShiftTierStore, query *SeasonalShiftTierQuery) []*SeasonalShiftTier {
	return query.Apply(store.List())
}

// SeasonalShiftTierFactor is one step of the seasonal shift tier calculation.
type SeasonalShiftTierFactor interface {
	Describe() string
	Adjust(item *SeasonalShiftTier, value float64) float64
}

type SeasonalShiftTierWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalShiftTierFactor = (*SeasonalShiftTierWindowDaysOffsetAdjuster)(nil)

func (s *SeasonalShiftTierWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", s.Weight)
}

func (s *SeasonalShiftTierWindowDaysOffsetAdjuster) Adjust(item *SeasonalShiftTier, value float64) float64 {
	return value + float64(item.WindowDays)*s.Weight
}

type MinimumSeasonalShiftTierAdjuster struct {
	Minimum float64
}

var _ SeasonalShiftTierFactor = (*MinimumSeasonalShiftTierAdjuster)(nil)

func (m *MinimumSeasonalShiftTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalShiftTierAdjuster) Adjust(item *SeasonalShiftTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedSeasonalShiftTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalShiftTierFactor = (*FlaggedSeasonalShiftTierAdjuster)(nil)

func (f *FlaggedSeasonalShiftTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalShiftTierAdjuster) Adjust(item *SeasonalShiftTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SeasonalShiftTierEngine runs the seasonal shift tier steps in order and keeps a trace of each.
type SeasonalShiftTierEngine struct {
	Steps   []SeasonalShiftTierFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalShiftTierEngine) Compute(item *SeasonalShiftTier) float64 {
	current := item.ProjectedLoad()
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

func (s *SeasonalShiftTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalShiftTierEngine) EvaluateAll(items []*SeasonalShiftTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalShiftTierEngine(flagsValue *flags.Registry) *SeasonalShiftTierEngine {
	return &SeasonalShiftTierEngine{
		Steps: []SeasonalShiftTierFactor{
			&SeasonalShiftTierWindowDaysOffsetAdjuster{Weight: 0.98},
			&MinimumSeasonalShiftTierAdjuster{Minimum: 24.3},
			&FlaggedSeasonalShiftTierAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-shift-tier-pending",
				Percent: -8.6,
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 64631.2,
	}
}

// SeasonalShiftTierView how screens and exports show a seasonal shift tier.
type SeasonalShiftTierView struct {
	Code           string
	Label          string
	WindowDaysText string
	Locale         string
	UnitText       string
	ReorderPoint   string
	StatusLabel    string
}

func ToSeasonalShiftTierView(item *SeasonalShiftTier) *SeasonalShiftTierView {
	return &SeasonalShiftTierView{
		Code:           item.Code,
		Label:          item.Label,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Locale:         item.Locale,
		UnitText:       item.Unit,
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalShiftTierViews(items []*SeasonalShiftTier) []*SeasonalShiftTierView {
	views := []*SeasonalShiftTierView{}
	for _, item := range items {
		views = append(views, ToSeasonalShiftTierView(item))
	}
	return views
}

func SumSeasonalShiftTierView(view *SeasonalShiftTierView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedReorderPoint), nil
}

// SeasonalShiftTierCoordinator moves seasonal shift tiers through their life cycle and keeps a journal of
// what it did.
type SeasonalShiftTierCoordinator struct {
	Store     SeasonalShiftTierStore
	Validator *SeasonalShiftTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalShiftTierEngine
}

func (s *SeasonalShiftTierCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalShiftTierCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal shift tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalShiftTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *SeasonalShiftTierCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal shift tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalShiftTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *SeasonalShiftTierCoordinator) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal shift tier %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalShiftTierCoordinator) Sweep(cutoff int) int {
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

func NewSeasonalShiftTierCoordinator(store SeasonalShiftTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalShiftTierCoordinator {
	return &SeasonalShiftTierCoordinator{
		Store:     store,
		Validator: DefaultSeasonalShiftTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalShiftTierEngine(flagsValue),
	}
}

// NormalizeSeasonalShiftTierCode puts a seasonal shift tier code in its canonical SST- form.
func NormalizeSeasonalShiftTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SST-") {
		return clean
	}
	return fmt.Sprintf("SST-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SeasonalShiftTierBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeSeasonalShiftTier runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalShiftTier() int {
	policy := retry.DefaultPolicy("seasonal-shift-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
