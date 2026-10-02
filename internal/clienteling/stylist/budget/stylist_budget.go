// Package budget holds the stylist budget records of clienteling's stylist work, and the rules, stores, and
// calculations around them.
package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistBudgetStatus where a stylist budget is in its life cycle.
type StylistBudgetStatus string

const (
	StylistBudgetStatusPlanned    StylistBudgetStatus = "planned"
	StylistBudgetStatusScheduled  StylistBudgetStatus = "scheduled"
	StylistBudgetStatusInProgress StylistBudgetStatus = "in_progress"
	StylistBudgetStatusCompleted  StylistBudgetStatus = "completed"
	StylistBudgetStatusCancelled  StylistBudgetStatus = "cancelled"
)

// StylistBudget is a stylist budget as the stylist team keeps it.
type StylistBudget struct {
	Code      string
	Title     string
	Category  string
	Capacity  int
	ExpiresAt int
	Timezone  string
	Status    StylistBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistBudget) IsTerminal() bool {
	switch s.Status {
	case StylistBudgetStatusCancelled:
		return true
	}
	return false
}

func (s *StylistBudget) CanMoveTo(next StylistBudgetStatus) bool {
	switch s.Status {
	case StylistBudgetStatusPlanned:
		return next == StylistBudgetStatusCancelled
	case StylistBudgetStatusScheduled:
		switch next {
		case StylistBudgetStatusInProgress, StylistBudgetStatusCompleted:
			return true
		}
		return false
	case StylistBudgetStatusInProgress:
		switch next {
		case StylistBudgetStatusCompleted, StylistBudgetStatusCancelled:
			return true
		}
		return false
	case StylistBudgetStatusCompleted:
		return next == StylistBudgetStatusCancelled
	}
	return false
}

func (s *StylistBudget) MoveTo(next StylistBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *StylistBudget) Label() string {
	return fmt.Sprintf("%v %v", "stylist budget", s.Code)
}

func (s *StylistBudget) ProjectedTotal() float64 {
	return math.Round((float64(s.Capacity)+float64(s.ExpiresAt))*100) / 100
}

func (s *StylistBudget) Copy() *StylistBudget {
	return &StylistBudget{
		Code:      s.Code,
		Title:     s.Title,
		Category:  s.Category,
		Capacity:  s.Capacity,
		ExpiresAt: s.ExpiresAt,
		Timezone:  s.Timezone,
		Status:    s.Status,
	}
}

func (s *StylistBudget) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStylistBudget starts a stylist budget in status planned.
func NewStylistBudget(code string, title string) *StylistBudget {
	return &StylistBudget{
		Code:      code,
		Title:     title,
		Category:  "",
		Capacity:  0,
		ExpiresAt: 0,
		Timezone:  "",
		Status:    StylistBudgetStatusPlanned,
	}
}

// StylistBudgetRule is a rule a stylist budget must pass. Check returns its problems, or none.
type StylistBudgetRule interface {
	Check(item *StylistBudget) []string
}

type StylistBudgetCodePrefixRule struct {
	Prefix string
}

var _ StylistBudgetRule = (*StylistBudgetCodePrefixRule)(nil)

func (s *StylistBudgetCodePrefixRule) Check(item *StylistBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistBudgetRequiredTimezoneRule struct {
	Message string
}

var _ StylistBudgetRule = (*StylistBudgetRequiredTimezoneRule)(nil)

func (s *StylistBudgetRequiredTimezoneRule) Check(item *StylistBudget) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistBudgetRequiredCategoryRule struct {
	Message string
}

var _ StylistBudgetRule = (*StylistBudgetRequiredCategoryRule)(nil)

func (s *StylistBudgetRequiredCategoryRule) Check(item *StylistBudget) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistBudgetCapacityRangeRule struct {
	Min int
	Max int
}

var _ StylistBudgetRule = (*StylistBudgetCapacityRangeRule)(nil)

func (s *StylistBudgetCapacityRangeRule) Check(item *StylistBudget) []string {
	value := item.Capacity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, s.Max))
	}
	return problems
}

type StylistBudgetTimezoneLengthRule struct {
	MaxLength int
}

var _ StylistBudgetRule = (*StylistBudgetTimezoneLengthRule)(nil)

func (s *StylistBudgetTimezoneLengthRule) Check(item *StylistBudget) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistBudgetValidator runs every rule of a stylist budget.
type StylistBudgetValidator struct {
	Rules []StylistBudgetRule
}

func (s *StylistBudgetValidator) Validate(item *StylistBudget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistBudgetValidator) RequireValid(item *StylistBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistBudgetValidator) ValidateAll(items []*StylistBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistBudgetValidator() *StylistBudgetValidator {
	return &StylistBudgetValidator{
		Rules: []StylistBudgetRule{
			&StylistBudgetCodePrefixRule{Prefix: "Q"},
			&StylistBudgetRequiredTimezoneRule{Message: "stylist budget needs this field"},
			&StylistBudgetRequiredCategoryRule{Message: "stylist budget needs an entry"},
			&StylistBudgetCapacityRangeRule{Min: 80, Max: 86400},
			&StylistBudgetTimezoneLengthRule{MaxLength: 16},
		},
	}
}

// StylistBudgetStore keeps stylist budgets by code.
type StylistBudgetStore interface {
	Find(code string) (*StylistBudget, bool)
	Save(item *StylistBudget)
	Remove(code string) bool
	List() []*StylistBudget
}

// MemoryStylistBudgetStore keeps records in memory, in the order they were first saved.
type MemoryStylistBudgetStore struct {
	Items map[string]*StylistBudget
	Order []string
}

var _ StylistBudgetStore = (*MemoryStylistBudgetStore)(nil)

func (m *MemoryStylistBudgetStore) Find(code string) (*StylistBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistBudgetStore) Save(item *StylistBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistBudgetStore) Remove(code string) bool {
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

func (m *MemoryStylistBudgetStore) List() []*StylistBudget {
	out := []*StylistBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistBudgetStore() StylistBudgetStore {
	return &MemoryStylistBudgetStore{Items: map[string]*StylistBudget{}, Order: []string{}}
}

// CachedStylistBudgetStore serves reads from a short-lived cache in front of another store.
type CachedStylistBudgetStore struct {
	Inner  StylistBudgetStore
	Cache  *cache.TTLCache[*StylistBudget]
	Hits   int
	Misses int
}

var _ StylistBudgetStore = (*CachedStylistBudgetStore)(nil)

func (c *CachedStylistBudgetStore) Find(code string) (*StylistBudget, bool) {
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

func (c *CachedStylistBudgetStore) Save(item *StylistBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistBudgetStore) List() []*StylistBudget {
	return c.Inner.List()
}

func NewCachedStylistBudgetStore(inner StylistBudgetStore, ttl int, clockValue clock.Clock) StylistBudgetStore {
	return &CachedStylistBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistBudgetQuery selects stylist budgets. Empty fields match all.
type StylistBudgetQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *StylistBudgetQuery) Matches(item *StylistBudget) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistBudgetQuery) Apply(items []*StylistBudget) []*StylistBudget {
	matched := collections.Filter(items, func(candidate *StylistBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistBudgets(store StylistBudgetStore, query *StylistBudgetQuery) []*StylistBudget {
	return query.Apply(store.List())
}

// StylistBudgetAdjuster is one step of the stylist budget calculation.
type StylistBudgetAdjuster interface {
	Describe() string
	Adjust(item *StylistBudget, value float64) float64
}

type CapStylistBudgetAdjuster struct {
	Cap float64
}

var _ StylistBudgetAdjuster = (*CapStylistBudgetAdjuster)(nil)

func (c *CapStylistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistBudgetAdjuster) Adjust(item *StylistBudget, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingStylistBudgetAdjuster struct {
	Step float64
}

var _ StylistBudgetAdjuster = (*RoundingStylistBudgetAdjuster)(nil)

func (r *RoundingStylistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistBudgetAdjuster) Adjust(item *StylistBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredStylistBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistBudgetAdjuster = (*TieredStylistBudgetAdjuster)(nil)

func (tsba *TieredStylistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsba.Bounds))
}

func (tsba *TieredStylistBudgetAdjuster) Adjust(item *StylistBudget, value float64) float64 {
	for index := range len(tsba.Bounds) {
		if value <= tsba.Bounds[index] && index < len(tsba.Rates) {
			return value * tsba.Rates[index]
		}
	}
	return value
}

type FlaggedStylistBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistBudgetAdjuster = (*FlaggedStylistBudgetAdjuster)(nil)

func (f *FlaggedStylistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistBudgetAdjuster) Adjust(item *StylistBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StylistBudgetEngine runs the stylist budget steps in order and keeps a trace of each.
type StylistBudgetEngine struct {
	Steps   []StylistBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistBudgetEngine) Run(item *StylistBudget) float64 {
	current := item.ProjectedTotal()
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

func (s *StylistBudgetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistBudgetEngine) EvaluateAll(items []*StylistBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStylistBudgetEngine(flagsValue *flags.Registry) *StylistBudgetEngine {
	return &StylistBudgetEngine{
		Steps: []StylistBudgetAdjuster{
			&CapStylistBudgetAdjuster{Cap: 13839.0},
			&RoundingStylistBudgetAdjuster{Step: 0.25},
			&TieredStylistBudgetAdjuster{
				Bounds: []float64{800.0, 5868.0, 7991.0},
				Rates:  []float64{1.0, 1.05, 0.96},
			},
			&FlaggedStylistBudgetAdjuster{Flags: flagsValue, Flag: "stylist-budget-lenient", Percent: 7.9},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 50554.4,
	}
}

// StylistBudgetView how screens and exports show a stylist budget.
type StylistBudgetView struct {
	Code        string
	Title       string
	Category    string
	Capacity    string
	ExpiresAt   string
	Timezone    string
	StatusLabel string
}

func ToStylistBudgetView(item *StylistBudget) *StylistBudgetView {
	return &StylistBudgetView{
		Code:        item.Code,
		Title:       item.Title,
		Category:    item.Category,
		Capacity:    strconv.Itoa(item.Capacity),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Timezone:    item.Timezone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStylistBudgetViews(items []*StylistBudget) []*StylistBudgetView {
	views := []*StylistBudgetView{}
	for _, item := range items {
		views = append(views, ToStylistBudgetView(item))
	}
	return views
}

func SumStylistBudgetView(view *StylistBudgetView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedExpiresAt), nil
}

// StylistBudgetManager moves stylist budgets through their life cycle and keeps a journal of what it did.
type StylistBudgetManager struct {
	Store     StylistBudgetStore
	Validator *StylistBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistBudgetEngine
}

func (s *StylistBudgetManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistBudgetManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist budget %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistBudgetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StylistBudgetManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist budget %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistBudgetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StylistBudgetManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist budget %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistBudgetManager) Sweep(cutoff int) int {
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

func NewStylistBudgetManager(store StylistBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *StylistBudgetManager {
	return &StylistBudgetManager{
		Store:     store,
		Validator: DefaultStylistBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistBudgetEngine(flagsValue),
	}
}

func MergeStylistBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeStylistBudgetCode puts a stylist budget code in its canonical SB- form.
func NormalizeStylistBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyStylistBudget names the band a stylist budget score falls in.
func ClassifyStylistBudget(score float64) string {
	if score < 14.6 {
		return "minimal"
	}
	if score < 20.5 {
		return "critical"
	}
	if score < 67.4 {
		return "medium"
	}
	if score < 86.9 {
		return "watch"
	}
	return "elevated"
}
