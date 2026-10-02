// Package milestone holds the scheduled ship from store milestone records of omnichannel's ship from store
// work, and the rules, stores, and calculations around them.
package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledShipFromStoreMilestoneStatus where a scheduled ship from store milestone is in its life cycle.
type ScheduledShipFromStoreMilestoneStatus string

const (
	ScheduledShipFromStoreMilestoneStatusDraft     ScheduledShipFromStoreMilestoneStatus = "draft"
	ScheduledShipFromStoreMilestoneStatusPending   ScheduledShipFromStoreMilestoneStatus = "pending"
	ScheduledShipFromStoreMilestoneStatusActive    ScheduledShipFromStoreMilestoneStatus = "active"
	ScheduledShipFromStoreMilestoneStatusSuspended ScheduledShipFromStoreMilestoneStatus = "suspended"
	ScheduledShipFromStoreMilestoneStatusClosed    ScheduledShipFromStoreMilestoneStatus = "closed"
)

// ScheduledShipFromStoreMilestone is a scheduled ship from store milestone. Its code is unique within a
// tenant.
type ScheduledShipFromStoreMilestone struct {
	Code         string
	Title        string
	UnitPrice    float64
	Revision     int
	Unit         string
	Score        float64
	VendorID     string
	LeadTimeDays int
	Source       string
	Active       bool
	Phone        string
	Status       ScheduledShipFromStoreMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledShipFromStoreMilestone) IsTerminal() bool {
	switch s.Status {
	case ScheduledShipFromStoreMilestoneStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledShipFromStoreMilestone) CanMoveTo(next ScheduledShipFromStoreMilestoneStatus) bool {
	switch s.Status {
	case ScheduledShipFromStoreMilestoneStatusDraft:
		return next == ScheduledShipFromStoreMilestoneStatusSuspended || next == ScheduledShipFromStoreMilestoneStatusClosed
	case ScheduledShipFromStoreMilestoneStatusPending:
		switch next {
		case ScheduledShipFromStoreMilestoneStatusSuspended:
			return true
		}
		return false
	case ScheduledShipFromStoreMilestoneStatusActive:
		return next == ScheduledShipFromStoreMilestoneStatusSuspended || next == ScheduledShipFromStoreMilestoneStatusClosed
	case ScheduledShipFromStoreMilestoneStatusSuspended:
		switch next {
		case ScheduledShipFromStoreMilestoneStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledShipFromStoreMilestone) MoveTo(next ScheduledShipFromStoreMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled ship from store milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ScheduledShipFromStoreMilestone) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScheduledShipFromStoreMilestone) WeightedTotal() float64 {
	return math.Round((s.UnitPrice+s.Score)*100) / 100
}

func (s *ScheduledShipFromStoreMilestone) Copy() *ScheduledShipFromStoreMilestone {
	return &ScheduledShipFromStoreMilestone{
		Code:         s.Code,
		Title:        s.Title,
		UnitPrice:    s.UnitPrice,
		Revision:     s.Revision,
		Unit:         s.Unit,
		Score:        s.Score,
		VendorID:     s.VendorID,
		LeadTimeDays: s.LeadTimeDays,
		Source:       s.Source,
		Active:       s.Active,
		Phone:        s.Phone,
		Status:       s.Status,
	}
}

func (s *ScheduledShipFromStoreMilestone) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScheduledShipFromStoreMilestone starts a scheduled ship from store milestone in status draft.
func NewScheduledShipFromStoreMilestone(code string, title string) *ScheduledShipFromStoreMilestone {
	return &ScheduledShipFromStoreMilestone{
		Code:         code,
		Title:        title,
		UnitPrice:    0.0,
		Revision:     0,
		Unit:         "",
		Score:        0.0,
		VendorID:     "",
		LeadTimeDays: 0,
		Source:       "",
		Active:       false,
		Phone:        "",
		Status:       ScheduledShipFromStoreMilestoneStatusDraft,
	}
}

// ScheduledShipFromStoreMilestoneRule is a rule a scheduled ship from store milestone must pass. Check
// returns its problems, or none.
type ScheduledShipFromStoreMilestoneRule interface {
	Check(item *ScheduledShipFromStoreMilestone) []string
}

type ScheduledShipFromStoreMilestoneVendorIDLengthRule struct {
	MaxLength int
}

var _ ScheduledShipFromStoreMilestoneRule = (*ScheduledShipFromStoreMilestoneVendorIDLengthRule)(nil)

func (s *ScheduledShipFromStoreMilestoneVendorIDLengthRule) Check(item *ScheduledShipFromStoreMilestone) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledShipFromStoreMilestoneRequiredTitleRule struct {
	Message string
}

var _ ScheduledShipFromStoreMilestoneRule = (*ScheduledShipFromStoreMilestoneRequiredTitleRule)(nil)

func (s *ScheduledShipFromStoreMilestoneRequiredTitleRule) Check(item *ScheduledShipFromStoreMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledShipFromStoreMilestoneRequiredVendorIDRule struct {
	Message string
}

var _ ScheduledShipFromStoreMilestoneRule = (*ScheduledShipFromStoreMilestoneRequiredVendorIDRule)(nil)

func (s *ScheduledShipFromStoreMilestoneRequiredVendorIDRule) Check(item *ScheduledShipFromStoreMilestone) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledShipFromStoreMilestoneValidator runs every rule of a scheduled ship from store milestone.
type ScheduledShipFromStoreMilestoneValidator struct {
	Rules []ScheduledShipFromStoreMilestoneRule
}

func (s *ScheduledShipFromStoreMilestoneValidator) Validate(item *ScheduledShipFromStoreMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledShipFromStoreMilestoneValidator) RequireValid(item *ScheduledShipFromStoreMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledShipFromStoreMilestoneValidator) ValidateAll(items []*ScheduledShipFromStoreMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledShipFromStoreMilestoneValidator() *ScheduledShipFromStoreMilestoneValidator {
	return &ScheduledShipFromStoreMilestoneValidator{
		Rules: []ScheduledShipFromStoreMilestoneRule{
			&ScheduledShipFromStoreMilestoneVendorIDLengthRule{MaxLength: 16},
			&ScheduledShipFromStoreMilestoneRequiredTitleRule{
				Message: "scheduled ship from store milestone needs a value",
			},
			&ScheduledShipFromStoreMilestoneRequiredVendorIDRule{
				Message: "scheduled ship from store milestone needs an entry",
			},
		},
	}
}

// ScheduledShipFromStoreMilestoneStore keeps scheduled ship from store milestones by code.
type ScheduledShipFromStoreMilestoneStore interface {
	Find(code string) (*ScheduledShipFromStoreMilestone, bool)
	Save(item *ScheduledShipFromStoreMilestone)
	Remove(code string) bool
	List() []*ScheduledShipFromStoreMilestone
}

// MemoryScheduledShipFromStoreMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryScheduledShipFromStoreMilestoneStore struct {
	Items map[string]*ScheduledShipFromStoreMilestone
	Order []string
}

var _ ScheduledShipFromStoreMilestoneStore = (*MemoryScheduledShipFromStoreMilestoneStore)(nil)

func (m *MemoryScheduledShipFromStoreMilestoneStore) Find(code string) (*ScheduledShipFromStoreMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledShipFromStoreMilestoneStore) Save(item *ScheduledShipFromStoreMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledShipFromStoreMilestoneStore) Remove(code string) bool {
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

func (m *MemoryScheduledShipFromStoreMilestoneStore) List() []*ScheduledShipFromStoreMilestone {
	out := []*ScheduledShipFromStoreMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledShipFromStoreMilestoneStore() ScheduledShipFromStoreMilestoneStore {
	return &MemoryScheduledShipFromStoreMilestoneStore{
		Items: map[string]*ScheduledShipFromStoreMilestone{},
		Order: []string{},
	}
}

// CachedScheduledShipFromStoreMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedScheduledShipFromStoreMilestoneStore struct {
	Inner  ScheduledShipFromStoreMilestoneStore
	Cache  *cache.TTLCache[*ScheduledShipFromStoreMilestone]
	Hits   int
	Misses int
}

var _ ScheduledShipFromStoreMilestoneStore = (*CachedScheduledShipFromStoreMilestoneStore)(nil)

func (c *CachedScheduledShipFromStoreMilestoneStore) Find(code string) (*ScheduledShipFromStoreMilestone, bool) {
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

func (c *CachedScheduledShipFromStoreMilestoneStore) Save(item *ScheduledShipFromStoreMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledShipFromStoreMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledShipFromStoreMilestoneStore) List() []*ScheduledShipFromStoreMilestone {
	return c.Inner.List()
}

func NewCachedScheduledShipFromStoreMilestoneStore(inner ScheduledShipFromStoreMilestoneStore, ttl int, clockValue clock.Clock) ScheduledShipFromStoreMilestoneStore {
	return &CachedScheduledShipFromStoreMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledShipFromStoreMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledShipFromStoreMilestoneQuery selects scheduled ship from store milestones. Empty fields match all.
type ScheduledShipFromStoreMilestoneQuery struct {
	Unit            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ScheduledShipFromStoreMilestoneQuery) Matches(item *ScheduledShipFromStoreMilestone) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledShipFromStoreMilestoneQuery) Apply(items []*ScheduledShipFromStoreMilestone) []*ScheduledShipFromStoreMilestone {
	matched := collections.Filter(items, func(candidate *ScheduledShipFromStoreMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledShipFromStoreMilestones(store ScheduledShipFromStoreMilestoneStore, query *ScheduledShipFromStoreMilestoneQuery) []*ScheduledShipFromStoreMilestone {
	return query.Apply(store.List())
}

// ScheduledShipFromStoreMilestoneStep is one step of the scheduled ship from store milestone calculation.
type ScheduledShipFromStoreMilestoneStep interface {
	Describe() string
	Adjust(item *ScheduledShipFromStoreMilestone, value float64) float64
}

type TieredScheduledShipFromStoreMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledShipFromStoreMilestoneStep = (*TieredScheduledShipFromStoreMilestoneAdjuster)(nil)

func (tssfsma *TieredScheduledShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssfsma.Bounds))
}

func (tssfsma *TieredScheduledShipFromStoreMilestoneAdjuster) Adjust(item *ScheduledShipFromStoreMilestone, value float64) float64 {
	for index := range len(tssfsma.Bounds) {
		if value <= tssfsma.Bounds[index] && index < len(tssfsma.Rates) {
			return value * tssfsma.Rates[index]
		}
	}
	return value
}

type MinimumScheduledShipFromStoreMilestoneAdjuster struct {
	Minimum float64
}

var _ ScheduledShipFromStoreMilestoneStep = (*MinimumScheduledShipFromStoreMilestoneAdjuster)(nil)

func (m *MinimumScheduledShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledShipFromStoreMilestoneAdjuster) Adjust(item *ScheduledShipFromStoreMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ScheduledShipFromStoreMilestoneScoreOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledShipFromStoreMilestoneStep = (*ScheduledShipFromStoreMilestoneScoreOffsetAdjuster)(nil)

func (s *ScheduledShipFromStoreMilestoneScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *ScheduledShipFromStoreMilestoneScoreOffsetAdjuster) Adjust(item *ScheduledShipFromStoreMilestone, value float64) float64 {
	return value + item.Score*s.Weight
}

// ScheduledShipFromStoreMilestoneEngine runs the scheduled ship from store milestone steps in order and keeps
// a trace of each.
type ScheduledShipFromStoreMilestoneEngine struct {
	Steps   []ScheduledShipFromStoreMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledShipFromStoreMilestoneEngine) Compute(item *ScheduledShipFromStoreMilestone) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledShipFromStoreMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledShipFromStoreMilestoneEngine) EvaluateAll(items []*ScheduledShipFromStoreMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledShipFromStoreMilestoneEngine() *ScheduledShipFromStoreMilestoneEngine {
	return &ScheduledShipFromStoreMilestoneEngine{
		Steps: []ScheduledShipFromStoreMilestoneStep{
			&TieredScheduledShipFromStoreMilestoneAdjuster{
				Bounds: []float64{4782.0, 5536.0, 5728.0, 8865.0},
				Rates:  []float64{1.03, 1.16, 0.83, 0.9},
			},
			&MinimumScheduledShipFromStoreMilestoneAdjuster{Minimum: 23.1},
			&ScheduledShipFromStoreMilestoneScoreOffsetAdjuster{Weight: 0.6},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 72945.3,
	}
}

// ScheduledShipFromStoreMilestoneView how screens and exports show a scheduled ship from store milestone.
type ScheduledShipFromStoreMilestoneView struct {
	Code         string
	Title        string
	UnitPrice    string
	RevisionText string
	Unit         string
	Score        string
	VendorID     string
	LeadTimeDays string
	Source       string
	ActiveText   string
	Phone        string
	StatusLabel  string
}

func ToScheduledShipFromStoreMilestoneView(item *ScheduledShipFromStoreMilestone) *ScheduledShipFromStoreMilestoneView {
	return &ScheduledShipFromStoreMilestoneView{
		Code:         text.Truncate(item.Code, 40),
		Title:        item.Title,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		RevisionText: strconv.Itoa(item.Revision),
		Unit:         item.Unit,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		VendorID:     item.VendorID,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Source:       item.Source,
		ActiveText:   fmt.Sprintf("%v", item.Active),
		Phone:        text.Truncate(item.Phone, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledShipFromStoreMilestoneViews(items []*ScheduledShipFromStoreMilestone) []*ScheduledShipFromStoreMilestoneView {
	views := []*ScheduledShipFromStoreMilestoneView{}
	for _, item := range items {
		views = append(views, ToScheduledShipFromStoreMilestoneView(item))
	}
	return views
}

func SumScheduledShipFromStoreMilestoneView(view *ScheduledShipFromStoreMilestoneView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedUnitPrice + float64(parsedRevision) + parsedScore, nil
}

// ScheduledShipFromStoreMilestoneDesk moves scheduled ship from store milestones through their life cycle and
// keeps a journal of what it did.
type ScheduledShipFromStoreMilestoneDesk struct {
	Store     ScheduledShipFromStoreMilestoneStore
	Validator *ScheduledShipFromStoreMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledShipFromStoreMilestoneEngine
}

func (s *ScheduledShipFromStoreMilestoneDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledShipFromStoreMilestoneDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled ship from store milestone %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledShipFromStoreMilestoneStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledShipFromStoreMilestoneDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled ship from store milestone %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledShipFromStoreMilestoneStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledShipFromStoreMilestoneDesk) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled ship from store milestone %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledShipFromStoreMilestoneDesk) Scan(cutoff int) int {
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

func NewScheduledShipFromStoreMilestoneDesk(store ScheduledShipFromStoreMilestoneStore, clockValue clock.Clock) *ScheduledShipFromStoreMilestoneDesk {
	return &ScheduledShipFromStoreMilestoneDesk{
		Store:     store,
		Validator: DefaultScheduledShipFromStoreMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledShipFromStoreMilestoneEngine(),
	}
}

func ScheduledShipFromStoreMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ScheduledShipFromStoreMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyScheduledShipFromStoreMilestone names the band a scheduled ship from store milestone score falls
// in.
func ClassifyScheduledShipFromStoreMilestone(score float64) string {
	if score < 15.7 {
		return "critical"
	}
	if score < 17.5 {
		return "minimal"
	}
	if score < 80.5 {
		return "high"
	}
	if score < 94.8 {
		return "elevated"
	}
	return "ok"
}
