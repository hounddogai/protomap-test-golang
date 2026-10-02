// Package elasticitywindow holds the scheduled elasticity window records of pricingops's elasticity work, and
// the rules, stores, and calculations around them.
package elasticitywindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledElasticityWindowStatus where a scheduled elasticity window is in its life cycle.
type ScheduledElasticityWindowStatus string

const (
	ScheduledElasticityWindowStatusDraft     ScheduledElasticityWindowStatus = "draft"
	ScheduledElasticityWindowStatusPending   ScheduledElasticityWindowStatus = "pending"
	ScheduledElasticityWindowStatusActive    ScheduledElasticityWindowStatus = "active"
	ScheduledElasticityWindowStatusSuspended ScheduledElasticityWindowStatus = "suspended"
	ScheduledElasticityWindowStatusClosed    ScheduledElasticityWindowStatus = "closed"
)

// ScheduledElasticityWindow is a scheduled elasticity window as the elasticity team keeps it.
type ScheduledElasticityWindow struct {
	Code       string
	Name       string
	StartsAt   int
	MarginRate float64
	Summary    string
	BatchSize  int
	Status     ScheduledElasticityWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledElasticityWindow) IsTerminal() bool {
	switch s.Status {
	case ScheduledElasticityWindowStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledElasticityWindow) CanMoveTo(next ScheduledElasticityWindowStatus) bool {
	switch s.Status {
	case ScheduledElasticityWindowStatusDraft:
		switch next {
		case ScheduledElasticityWindowStatusActive:
			return true
		}
		return false
	case ScheduledElasticityWindowStatusPending:
		return next == ScheduledElasticityWindowStatusActive
	case ScheduledElasticityWindowStatusActive:
		return next == ScheduledElasticityWindowStatusSuspended || next == ScheduledElasticityWindowStatusClosed
	case ScheduledElasticityWindowStatusSuspended:
		switch next {
		case ScheduledElasticityWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledElasticityWindow) MoveTo(next ScheduledElasticityWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled elasticity window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledElasticityWindow) Label() string {
	return fmt.Sprintf("%v %v", "scheduled elasticity window", s.Code)
}

func (s *ScheduledElasticityWindow) ProjectedVolume() float64 {
	return math.Round((float64(s.BatchSize)-s.MarginRate)*100) / 100
}

func (s *ScheduledElasticityWindow) Copy() *ScheduledElasticityWindow {
	return &ScheduledElasticityWindow{
		Code:       s.Code,
		Name:       s.Name,
		StartsAt:   s.StartsAt,
		MarginRate: s.MarginRate,
		Summary:    s.Summary,
		BatchSize:  s.BatchSize,
		Status:     s.Status,
	}
}

func (s *ScheduledElasticityWindow) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledElasticityWindow starts a scheduled elasticity window in status draft.
func NewScheduledElasticityWindow(code string, name string) *ScheduledElasticityWindow {
	return &ScheduledElasticityWindow{
		Code:       code,
		Name:       name,
		StartsAt:   0,
		MarginRate: 0.0,
		Summary:    "",
		BatchSize:  0,
		Status:     ScheduledElasticityWindowStatusDraft,
	}
}

// ScheduledElasticityWindowRule is a rule a scheduled elasticity window must pass. Check returns its
// problems, or none.
type ScheduledElasticityWindowRule interface {
	Check(item *ScheduledElasticityWindow) []string
}

type ScheduledElasticityWindowRequiredNameRule struct {
	Message string
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowRequiredNameRule)(nil)

func (s *ScheduledElasticityWindowRequiredNameRule) Check(item *ScheduledElasticityWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledElasticityWindowBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowBatchSizeRangeRule)(nil)

func (s *ScheduledElasticityWindowBatchSizeRangeRule) Check(item *ScheduledElasticityWindow) []string {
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

type ScheduledElasticityWindowRequiredCodeRule struct {
	Message string
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowRequiredCodeRule)(nil)

func (s *ScheduledElasticityWindowRequiredCodeRule) Check(item *ScheduledElasticityWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledElasticityWindowStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowStartsAtRangeRule)(nil)

func (s *ScheduledElasticityWindowStartsAtRangeRule) Check(item *ScheduledElasticityWindow) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledElasticityWindowRequiredSummaryRule struct {
	Message string
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowRequiredSummaryRule)(nil)

func (s *ScheduledElasticityWindowRequiredSummaryRule) Check(item *ScheduledElasticityWindow) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledElasticityWindowAllowedSummaryRule struct {
	Allowed []string
}

var _ ScheduledElasticityWindowRule = (*ScheduledElasticityWindowAllowedSummaryRule)(nil)

func (s *ScheduledElasticityWindowAllowedSummaryRule) Check(item *ScheduledElasticityWindow) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is too long", item.Summary)}
	}
	return []string{}
}

// ScheduledElasticityWindowValidator runs every rule of a scheduled elasticity window.
type ScheduledElasticityWindowValidator struct {
	Rules []ScheduledElasticityWindowRule
}

func (s *ScheduledElasticityWindowValidator) Validate(item *ScheduledElasticityWindow) []string {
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

func (s *ScheduledElasticityWindowValidator) RequireValid(item *ScheduledElasticityWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledElasticityWindowValidator) ValidateAll(items []*ScheduledElasticityWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledElasticityWindowValidator() *ScheduledElasticityWindowValidator {
	return &ScheduledElasticityWindowValidator{
		Rules: []ScheduledElasticityWindowRule{
			&ScheduledElasticityWindowRequiredNameRule{Message: "scheduled elasticity window needs an entry"},
			&ScheduledElasticityWindowBatchSizeRangeRule{Min: 255, Max: 3600},
			&ScheduledElasticityWindowRequiredCodeRule{Message: "scheduled elasticity window needs a value"},
			&ScheduledElasticityWindowStartsAtRangeRule{Min: 120, Max: 1000},
			&ScheduledElasticityWindowRequiredSummaryRule{Message: "scheduled elasticity window needs an entry"},
			&ScheduledElasticityWindowAllowedSummaryRule{Allowed: []string{"regional", "primary", "lenient"}},
		},
	}
}

// ScheduledElasticityWindowStore keeps scheduled elasticity windows by code.
type ScheduledElasticityWindowStore interface {
	Find(code string) (*ScheduledElasticityWindow, bool)
	Save(item *ScheduledElasticityWindow)
	Remove(code string) bool
	List() []*ScheduledElasticityWindow
}

// MemoryScheduledElasticityWindowStore keeps records in memory, in the order they were first saved.
type MemoryScheduledElasticityWindowStore struct {
	Items map[string]*ScheduledElasticityWindow
	Order []string
}

var _ ScheduledElasticityWindowStore = (*MemoryScheduledElasticityWindowStore)(nil)

func (m *MemoryScheduledElasticityWindowStore) Find(code string) (*ScheduledElasticityWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledElasticityWindowStore) Save(item *ScheduledElasticityWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledElasticityWindowStore) Remove(code string) bool {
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

func (m *MemoryScheduledElasticityWindowStore) List() []*ScheduledElasticityWindow {
	out := []*ScheduledElasticityWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledElasticityWindowStore() ScheduledElasticityWindowStore {
	return &MemoryScheduledElasticityWindowStore{
		Items: map[string]*ScheduledElasticityWindow{},
		Order: []string{},
	}
}

// CachedScheduledElasticityWindowStore serves reads from a short-lived cache in front of another store.
type CachedScheduledElasticityWindowStore struct {
	Inner  ScheduledElasticityWindowStore
	Cache  *cache.TTLCache[*ScheduledElasticityWindow]
	Hits   int
	Misses int
}

var _ ScheduledElasticityWindowStore = (*CachedScheduledElasticityWindowStore)(nil)

func (c *CachedScheduledElasticityWindowStore) Find(code string) (*ScheduledElasticityWindow, bool) {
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

func (c *CachedScheduledElasticityWindowStore) Save(item *ScheduledElasticityWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledElasticityWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledElasticityWindowStore) List() []*ScheduledElasticityWindow {
	return c.Inner.List()
}

func NewCachedScheduledElasticityWindowStore(inner ScheduledElasticityWindowStore, ttl int, clockValue clock.Clock) ScheduledElasticityWindowStore {
	return &CachedScheduledElasticityWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledElasticityWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledElasticityWindowQuery selects scheduled elasticity windows. Empty fields match all.
type ScheduledElasticityWindowQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *ScheduledElasticityWindowQuery) Matches(item *ScheduledElasticityWindow) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *ScheduledElasticityWindowQuery) Apply(items []*ScheduledElasticityWindow) []*ScheduledElasticityWindow {
	matched := collections.Filter(items, func(candidate *ScheduledElasticityWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledElasticityWindows(store ScheduledElasticityWindowStore, query *ScheduledElasticityWindowQuery) []*ScheduledElasticityWindow {
	return query.Apply(store.List())
}

// ScheduledElasticityWindowView how screens and exports show a scheduled elasticity window.
type ScheduledElasticityWindowView struct {
	Code          string
	Name          string
	StartsAtText  string
	MarginRate    string
	Summary       string
	BatchSizeText string
	StatusLabel   string
}

func ToScheduledElasticityWindowView(item *ScheduledElasticityWindow) *ScheduledElasticityWindowView {
	return &ScheduledElasticityWindowView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 120),
		StartsAtText:  strconv.Itoa(item.StartsAt),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Summary:       item.Summary,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledElasticityWindowViews(items []*ScheduledElasticityWindow) []*ScheduledElasticityWindowView {
	views := []*ScheduledElasticityWindowView{}
	for _, item := range items {
		views = append(views, ToScheduledElasticityWindowView(item))
	}
	return views
}

func SumScheduledElasticityWindowView(view *ScheduledElasticityWindowView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedStartsAt) + parsedMarginRate + float64(parsedBatchSize), nil
}

// ScheduledElasticityWindowService moves scheduled elasticity windows through their life cycle and keeps a
// journal of what it did.
type ScheduledElasticityWindowService struct {
	Store     ScheduledElasticityWindowStore
	Validator *ScheduledElasticityWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledElasticityWindowService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledElasticityWindowService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled elasticity window %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledElasticityWindowStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledElasticityWindowService) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled elasticity window %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledElasticityWindowStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledElasticityWindowService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewScheduledElasticityWindowService(store ScheduledElasticityWindowStore, clockValue clock.Clock) *ScheduledElasticityWindowService {
	return &ScheduledElasticityWindowService{
		Store:     store,
		Validator: DefaultScheduledElasticityWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyScheduledElasticityWindow names the band a scheduled elasticity window score falls in.
func ClassifyScheduledElasticityWindow(score float64) string {
	if score < 37.7 {
		return "low"
	}
	if score < 50.2 {
		return "high"
	}
	if score < 53.9 {
		return "elevated"
	}
	return "minimal"
}

func ScheduledElasticityWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ScheduledElasticityWindowBudgetFit counts how many amounts fit in a budget of 19288.0, in order.
func ScheduledElasticityWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19288.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
