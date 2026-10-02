// Package cohortwindow holds the scheduled cohort window records of insights's cohort work, and the rules,
// stores, and calculations around them.
package cohortwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledCohortWindowStatus where a scheduled cohort window is in its life cycle.
type ScheduledCohortWindowStatus string

const (
	ScheduledCohortWindowStatusOpen     ScheduledCohortWindowStatus = "open"
	ScheduledCohortWindowStatusInReview ScheduledCohortWindowStatus = "in_review"
	ScheduledCohortWindowStatusResolved ScheduledCohortWindowStatus = "resolved"
	ScheduledCohortWindowStatusReopened ScheduledCohortWindowStatus = "reopened"
	ScheduledCohortWindowStatusArchived ScheduledCohortWindowStatus = "archived"
)

// ScheduledCohortWindow is one scheduled cohort window, with what the planners need to act on it.
type ScheduledCohortWindow struct {
	Code        string
	Name        string
	Checksum    string
	Capacity    int
	Unit        string
	Country     string
	Priority    int
	ExternalRef string
	Summary     string
	Status      ScheduledCohortWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCohortWindow) IsTerminal() bool {
	switch s.Status {
	case ScheduledCohortWindowStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledCohortWindow) CanMoveTo(next ScheduledCohortWindowStatus) bool {
	switch s.Status {
	case ScheduledCohortWindowStatusOpen:
		return next == ScheduledCohortWindowStatusResolved
	case ScheduledCohortWindowStatusInReview:
		switch next {
		case ScheduledCohortWindowStatusResolved:
			return true
		}
		return false
	case ScheduledCohortWindowStatusResolved:
		return next == ScheduledCohortWindowStatusReopened || next == ScheduledCohortWindowStatusArchived
	case ScheduledCohortWindowStatusReopened:
		switch next {
		case ScheduledCohortWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledCohortWindow) MoveTo(next ScheduledCohortWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled cohort window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCohortWindow) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ScheduledCohortWindow) EffectiveValue() float64 {
	return math.Round(float64(s.Priority)*float64(s.Capacity)*100) / 100
}

func (s *ScheduledCohortWindow) Copy() *ScheduledCohortWindow {
	return &ScheduledCohortWindow{
		Code:        s.Code,
		Name:        s.Name,
		Checksum:    s.Checksum,
		Capacity:    s.Capacity,
		Unit:        s.Unit,
		Country:     s.Country,
		Priority:    s.Priority,
		ExternalRef: s.ExternalRef,
		Summary:     s.Summary,
		Status:      s.Status,
	}
}

func (s *ScheduledCohortWindow) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScheduledCohortWindow starts a scheduled cohort window in status open.
func NewScheduledCohortWindow(code string, name string) *ScheduledCohortWindow {
	return &ScheduledCohortWindow{
		Code:        code,
		Name:        name,
		Checksum:    "",
		Capacity:    0,
		Unit:        "",
		Country:     "",
		Priority:    0,
		ExternalRef: "",
		Summary:     "",
		Status:      ScheduledCohortWindowStatusOpen,
	}
}

// ScheduledCohortWindowRule is a rule a scheduled cohort window must pass. Check returns its problems, or
// none.
type ScheduledCohortWindowRule interface {
	Check(item *ScheduledCohortWindow) []string
}

type ScheduledCohortWindowRequiredChecksumRule struct {
	Message string
}

var _ ScheduledCohortWindowRule = (*ScheduledCohortWindowRequiredChecksumRule)(nil)

func (s *ScheduledCohortWindowRequiredChecksumRule) Check(item *ScheduledCohortWindow) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCohortWindowChecksumLengthRule struct {
	MaxLength int
}

var _ ScheduledCohortWindowRule = (*ScheduledCohortWindowChecksumLengthRule)(nil)

func (s *ScheduledCohortWindowChecksumLengthRule) Check(item *ScheduledCohortWindow) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCohortWindowCapacityRangeRule struct {
	Min int
	Max int
}

var _ ScheduledCohortWindowRule = (*ScheduledCohortWindowCapacityRangeRule)(nil)

func (s *ScheduledCohortWindowCapacityRangeRule) Check(item *ScheduledCohortWindow) []string {
	value := item.Capacity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledCohortWindowAllowedSummaryRule struct {
	Allowed []string
}

var _ ScheduledCohortWindowRule = (*ScheduledCohortWindowAllowedSummaryRule)(nil)

func (s *ScheduledCohortWindowAllowedSummaryRule) Check(item *ScheduledCohortWindow) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is duplicated", item.Summary)}
	}
	return []string{}
}

// ScheduledCohortWindowValidator runs every rule of a scheduled cohort window.
type ScheduledCohortWindowValidator struct {
	Rules []ScheduledCohortWindowRule
}

func (s *ScheduledCohortWindowValidator) Validate(item *ScheduledCohortWindow) []string {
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

func (s *ScheduledCohortWindowValidator) RequireValid(item *ScheduledCohortWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCohortWindowValidator) ValidateAll(items []*ScheduledCohortWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCohortWindowValidator() *ScheduledCohortWindowValidator {
	return &ScheduledCohortWindowValidator{
		Rules: []ScheduledCohortWindowRule{
			&ScheduledCohortWindowRequiredChecksumRule{Message: "scheduled cohort window needs a value"},
			&ScheduledCohortWindowChecksumLengthRule{MaxLength: 80},
			&ScheduledCohortWindowCapacityRangeRule{Min: 32, Max: 1000},
			&ScheduledCohortWindowAllowedSummaryRule{Allowed: []string{"capped", "fallback"}},
		},
	}
}

// ScheduledCohortWindowStore keeps scheduled cohort windows by code.
type ScheduledCohortWindowStore interface {
	Find(code string) (*ScheduledCohortWindow, bool)
	Save(item *ScheduledCohortWindow)
	Remove(code string) bool
	List() []*ScheduledCohortWindow
}

// MemoryScheduledCohortWindowStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCohortWindowStore struct {
	Items map[string]*ScheduledCohortWindow
	Order []string
}

var _ ScheduledCohortWindowStore = (*MemoryScheduledCohortWindowStore)(nil)

func (m *MemoryScheduledCohortWindowStore) Find(code string) (*ScheduledCohortWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCohortWindowStore) Save(item *ScheduledCohortWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCohortWindowStore) Remove(code string) bool {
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

func (m *MemoryScheduledCohortWindowStore) List() []*ScheduledCohortWindow {
	out := []*ScheduledCohortWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCohortWindowStore() ScheduledCohortWindowStore {
	return &MemoryScheduledCohortWindowStore{Items: map[string]*ScheduledCohortWindow{}, Order: []string{}}
}

// CachedScheduledCohortWindowStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCohortWindowStore struct {
	Inner  ScheduledCohortWindowStore
	Cache  *cache.TTLCache[*ScheduledCohortWindow]
	Hits   int
	Misses int
}

var _ ScheduledCohortWindowStore = (*CachedScheduledCohortWindowStore)(nil)

func (c *CachedScheduledCohortWindowStore) Find(code string) (*ScheduledCohortWindow, bool) {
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

func (c *CachedScheduledCohortWindowStore) Save(item *ScheduledCohortWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCohortWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCohortWindowStore) List() []*ScheduledCohortWindow {
	return c.Inner.List()
}

func NewCachedScheduledCohortWindowStore(inner ScheduledCohortWindowStore, ttl int, clockValue clock.Clock) ScheduledCohortWindowStore {
	return &CachedScheduledCohortWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCohortWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCohortWindowQuery selects scheduled cohort windows. Empty fields match all.
type ScheduledCohortWindowQuery struct {
	Unit        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *ScheduledCohortWindowQuery) Matches(item *ScheduledCohortWindow) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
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

func (s *ScheduledCohortWindowQuery) Apply(items []*ScheduledCohortWindow) []*ScheduledCohortWindow {
	matched := collections.Filter(items, func(candidate *ScheduledCohortWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCohortWindows(store ScheduledCohortWindowStore, query *ScheduledCohortWindowQuery) []*ScheduledCohortWindow {
	return query.Apply(store.List())
}

// ScheduledCohortWindowFactor is one step of the scheduled cohort window calculation.
type ScheduledCohortWindowFactor interface {
	Describe() string
	Adjust(item *ScheduledCohortWindow, value float64) float64
}

type CapScheduledCohortWindowAdjuster struct {
	Cap float64
}

var _ ScheduledCohortWindowFactor = (*CapScheduledCohortWindowAdjuster)(nil)

func (c *CapScheduledCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledCohortWindowAdjuster) Adjust(item *ScheduledCohortWindow, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumScheduledCohortWindowAdjuster struct {
	Minimum float64
}

var _ ScheduledCohortWindowFactor = (*MinimumScheduledCohortWindowAdjuster)(nil)

func (m *MinimumScheduledCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledCohortWindowAdjuster) Adjust(item *ScheduledCohortWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredScheduledCohortWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledCohortWindowFactor = (*TieredScheduledCohortWindowAdjuster)(nil)

func (tscwa *TieredScheduledCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscwa.Bounds))
}

func (tscwa *TieredScheduledCohortWindowAdjuster) Adjust(item *ScheduledCohortWindow, value float64) float64 {
	for index := range len(tscwa.Bounds) {
		if value <= tscwa.Bounds[index] && index < len(tscwa.Rates) {
			return value * tscwa.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledCohortWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCohortWindowFactor = (*FlaggedScheduledCohortWindowAdjuster)(nil)

func (f *FlaggedScheduledCohortWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCohortWindowAdjuster) Adjust(item *ScheduledCohortWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledCohortWindowEngine runs the scheduled cohort window steps in order and keeps a trace of each.
type ScheduledCohortWindowEngine struct {
	Steps   []ScheduledCohortWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCohortWindowEngine) Run(item *ScheduledCohortWindow) float64 {
	current := item.EffectiveValue()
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

func (s *ScheduledCohortWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCohortWindowEngine) EvaluateAll(items []*ScheduledCohortWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledCohortWindowEngine(flagsValue *flags.Registry) *ScheduledCohortWindowEngine {
	return &ScheduledCohortWindowEngine{
		Steps: []ScheduledCohortWindowFactor{
			&CapScheduledCohortWindowAdjuster{Cap: 35704.0},
			&MinimumScheduledCohortWindowAdjuster{Minimum: 21.6},
			&TieredScheduledCohortWindowAdjuster{
				Bounds: []float64{3827.0, 4412.0, 6657.0, 8680.0},
				Rates:  []float64{0.94, 0.96, 0.86, 0.98},
			},
			&FlaggedScheduledCohortWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-cohort-window-adaptive",
				Percent: 1.5,
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 68931.9,
	}
}

// ScheduledCohortWindowView how screens and exports show a scheduled cohort window.
type ScheduledCohortWindowView struct {
	Code         string
	Name         string
	Checksum     string
	CapacityText string
	Unit         string
	Country      string
	PriorityText string
	ExternalRef  string
	SummaryText  string
	StatusLabel  string
}

func ToScheduledCohortWindowView(item *ScheduledCohortWindow) *ScheduledCohortWindowView {
	return &ScheduledCohortWindowView{
		Code:         item.Code,
		Name:         item.Name,
		Checksum:     text.Truncate(item.Checksum, 120),
		CapacityText: strconv.Itoa(item.Capacity),
		Unit:         text.Truncate(item.Unit, 120),
		Country:      item.Country,
		PriorityText: strconv.Itoa(item.Priority),
		ExternalRef:  item.ExternalRef,
		SummaryText:  text.Truncate(item.Summary, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledCohortWindowViews(items []*ScheduledCohortWindow) []*ScheduledCohortWindowView {
	views := []*ScheduledCohortWindowView{}
	for _, item := range items {
		views = append(views, ToScheduledCohortWindowView(item))
	}
	return views
}

func SumScheduledCohortWindowView(view *ScheduledCohortWindowView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedPriority), nil
}

func ScheduledCohortWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeScheduledCohortWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeScheduledCohortWindowCode puts a scheduled cohort window code in its canonical SCW- form.
func NormalizeScheduledCohortWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCW-") {
		return clean
	}
	return fmt.Sprintf("SCW-%v", strings.ReplaceAll(clean, " ", "-"))
}
