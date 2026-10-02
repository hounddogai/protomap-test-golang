package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledHandoffWindowStatus where a scheduled handoff window is in its life cycle.
type ScheduledHandoffWindowStatus string

const (
	ScheduledHandoffWindowStatusIdle     ScheduledHandoffWindowStatus = "idle"
	ScheduledHandoffWindowStatusWarming  ScheduledHandoffWindowStatus = "warming"
	ScheduledHandoffWindowStatusReady    ScheduledHandoffWindowStatus = "ready"
	ScheduledHandoffWindowStatusDraining ScheduledHandoffWindowStatus = "draining"
	ScheduledHandoffWindowStatusStopped  ScheduledHandoffWindowStatus = "stopped"
)

// ScheduledHandoffWindow is a scheduled handoff window as the handoff team keeps it.
type ScheduledHandoffWindow struct {
	Code         string
	Name         string
	Region       string
	DiscountRate float64
	Phone        string
	Budget       float64
	Status       ScheduledHandoffWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledHandoffWindow) IsTerminal() bool {
	switch s.Status {
	case ScheduledHandoffWindowStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledHandoffWindow) CanMoveTo(next ScheduledHandoffWindowStatus) bool {
	switch s.Status {
	case ScheduledHandoffWindowStatusIdle:
		switch next {
		case ScheduledHandoffWindowStatusStopped:
			return true
		}
		return false
	case ScheduledHandoffWindowStatusWarming:
		return next == ScheduledHandoffWindowStatusReady || next == ScheduledHandoffWindowStatusDraining
	case ScheduledHandoffWindowStatusReady:
		switch next {
		case ScheduledHandoffWindowStatusDraining, ScheduledHandoffWindowStatusStopped:
			return true
		}
		return false
	case ScheduledHandoffWindowStatusDraining:
		return next == ScheduledHandoffWindowStatusStopped
	}
	return false
}

func (s *ScheduledHandoffWindow) MoveTo(next ScheduledHandoffWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled handoff window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledHandoffWindow) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ScheduledHandoffWindow) NetExposure() float64 {
	return math.Round((s.Budget+s.DiscountRate)*100) / 100
}

func (s *ScheduledHandoffWindow) Copy() *ScheduledHandoffWindow {
	return &ScheduledHandoffWindow{
		Code:         s.Code,
		Name:         s.Name,
		Region:       s.Region,
		DiscountRate: s.DiscountRate,
		Phone:        s.Phone,
		Budget:       s.Budget,
		Status:       s.Status,
	}
}

func (s *ScheduledHandoffWindow) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewScheduledHandoffWindow starts a scheduled handoff window in status idle.
func NewScheduledHandoffWindow(code string, name string) *ScheduledHandoffWindow {
	return &ScheduledHandoffWindow{
		Code:         code,
		Name:         name,
		Region:       "",
		DiscountRate: 0.0,
		Phone:        "",
		Budget:       0.0,
		Status:       ScheduledHandoffWindowStatusIdle,
	}
}

// ScheduledHandoffWindowRule is a rule a scheduled handoff window must pass. Check returns its problems, or
// none.
type ScheduledHandoffWindowRule interface {
	Check(item *ScheduledHandoffWindow) []string
}

type ScheduledHandoffWindowPhoneLengthRule struct {
	MaxLength int
}

var _ ScheduledHandoffWindowRule = (*ScheduledHandoffWindowPhoneLengthRule)(nil)

func (s *ScheduledHandoffWindowPhoneLengthRule) Check(item *ScheduledHandoffWindow) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledHandoffWindowRequiredNameRule struct {
	Message string
}

var _ ScheduledHandoffWindowRule = (*ScheduledHandoffWindowRequiredNameRule)(nil)

func (s *ScheduledHandoffWindowRequiredNameRule) Check(item *ScheduledHandoffWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledHandoffWindowRequiredRegionRule struct {
	Message string
}

var _ ScheduledHandoffWindowRule = (*ScheduledHandoffWindowRequiredRegionRule)(nil)

func (s *ScheduledHandoffWindowRequiredRegionRule) Check(item *ScheduledHandoffWindow) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledHandoffWindowValidator runs every rule of a scheduled handoff window.
type ScheduledHandoffWindowValidator struct {
	Rules []ScheduledHandoffWindowRule
}

func (s *ScheduledHandoffWindowValidator) Validate(item *ScheduledHandoffWindow) []string {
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

func (s *ScheduledHandoffWindowValidator) RequireValid(item *ScheduledHandoffWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledHandoffWindowValidator) ValidateAll(items []*ScheduledHandoffWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledHandoffWindowValidator() *ScheduledHandoffWindowValidator {
	return &ScheduledHandoffWindowValidator{
		Rules: []ScheduledHandoffWindowRule{
			&ScheduledHandoffWindowPhoneLengthRule{MaxLength: 64},
			&ScheduledHandoffWindowRequiredNameRule{Message: "scheduled handoff window needs a value"},
			&ScheduledHandoffWindowRequiredRegionRule{Message: "scheduled handoff window needs an entry"},
		},
	}
}

// ScheduledHandoffWindowStore keeps scheduled handoff windows by code.
type ScheduledHandoffWindowStore interface {
	Find(code string) (*ScheduledHandoffWindow, bool)
	Save(item *ScheduledHandoffWindow)
	Remove(code string) bool
	List() []*ScheduledHandoffWindow
}

// MemoryScheduledHandoffWindowStore keeps records in memory, in the order they were first saved.
type MemoryScheduledHandoffWindowStore struct {
	Items map[string]*ScheduledHandoffWindow
	Order []string
}

var _ ScheduledHandoffWindowStore = (*MemoryScheduledHandoffWindowStore)(nil)

func (m *MemoryScheduledHandoffWindowStore) Find(code string) (*ScheduledHandoffWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledHandoffWindowStore) Save(item *ScheduledHandoffWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledHandoffWindowStore) Remove(code string) bool {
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

func (m *MemoryScheduledHandoffWindowStore) List() []*ScheduledHandoffWindow {
	out := []*ScheduledHandoffWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledHandoffWindowStore() ScheduledHandoffWindowStore {
	return &MemoryScheduledHandoffWindowStore{Items: map[string]*ScheduledHandoffWindow{}, Order: []string{}}
}

// CachedScheduledHandoffWindowStore serves reads from a short-lived cache in front of another store.
type CachedScheduledHandoffWindowStore struct {
	Inner  ScheduledHandoffWindowStore
	Cache  *cache.TTLCache[*ScheduledHandoffWindow]
	Hits   int
	Misses int
}

var _ ScheduledHandoffWindowStore = (*CachedScheduledHandoffWindowStore)(nil)

func (c *CachedScheduledHandoffWindowStore) Find(code string) (*ScheduledHandoffWindow, bool) {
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

func (c *CachedScheduledHandoffWindowStore) Save(item *ScheduledHandoffWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledHandoffWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledHandoffWindowStore) List() []*ScheduledHandoffWindow {
	return c.Inner.List()
}

func NewCachedScheduledHandoffWindowStore(inner ScheduledHandoffWindowStore, ttl int, clockValue clock.Clock) ScheduledHandoffWindowStore {
	return &CachedScheduledHandoffWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledHandoffWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledHandoffWindowQuery selects scheduled handoff windows. Empty fields match all.
type ScheduledHandoffWindowQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (s *ScheduledHandoffWindowQuery) Matches(item *ScheduledHandoffWindow) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.DiscountRate < s.MinDiscountRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledHandoffWindowQuery) Apply(items []*ScheduledHandoffWindow) []*ScheduledHandoffWindow {
	matched := collections.Filter(items, func(candidate *ScheduledHandoffWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledHandoffWindows(store ScheduledHandoffWindowStore, query *ScheduledHandoffWindowQuery) []*ScheduledHandoffWindow {
	return query.Apply(store.List())
}

// ScheduledHandoffWindowView how screens and exports show a scheduled handoff window.
type ScheduledHandoffWindowView struct {
	Code         string
	Name         string
	Region       string
	DiscountRate string
	Phone        string
	BudgetText   string
	StatusLabel  string
}

func ToScheduledHandoffWindowView(item *ScheduledHandoffWindow) *ScheduledHandoffWindowView {
	return &ScheduledHandoffWindowView{
		Code:         item.Code,
		Name:         item.Name,
		Region:       item.Region,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Phone:        item.Phone,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledHandoffWindowViews(items []*ScheduledHandoffWindow) []*ScheduledHandoffWindowView {
	views := []*ScheduledHandoffWindowView{}
	for _, item := range items {
		views = append(views, ToScheduledHandoffWindowView(item))
	}
	return views
}

func SumScheduledHandoffWindowView(view *ScheduledHandoffWindowView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedDiscountRate + parsedBudget, nil
}

// ProbeScheduledHandoffWindow runs the default retry policy against a probe that succeeds late.
func ProbeScheduledHandoffWindow() int {
	policy := retry.DefaultPolicy("scheduled-handoff-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScheduledHandoffWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
