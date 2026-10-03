package quota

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

// ScheduledSafetyStockAssignmentStatus where a scheduled safety stock assignment is in its life cycle.
type ScheduledSafetyStockAssignmentStatus string

const (
	ScheduledSafetyStockAssignmentStatusNew     ScheduledSafetyStockAssignmentStatus = "new"
	ScheduledSafetyStockAssignmentStatusQueued  ScheduledSafetyStockAssignmentStatus = "queued"
	ScheduledSafetyStockAssignmentStatusRunning ScheduledSafetyStockAssignmentStatus = "running"
	ScheduledSafetyStockAssignmentStatusDone    ScheduledSafetyStockAssignmentStatus = "done"
	ScheduledSafetyStockAssignmentStatusFailed  ScheduledSafetyStockAssignmentStatus = "failed"
)

// ScheduledSafetyStockAssignment is a scheduled safety stock assignment as the safety stock team keeps it.
type ScheduledSafetyStockAssignment struct {
	Code            string
	Name            string
	Attempts        int
	DurationMinutes int
	PackSize        int
	Pinned          bool
	Limit           int
	TaxCode         string
	GraceDays       int
	Status          ScheduledSafetyStockAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledSafetyStockAssignment) IsTerminal() bool {
	switch s.Status {
	case ScheduledSafetyStockAssignmentStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledSafetyStockAssignment) CanMoveTo(next ScheduledSafetyStockAssignmentStatus) bool {
	switch s.Status {
	case ScheduledSafetyStockAssignmentStatusNew:
		switch next {
		case ScheduledSafetyStockAssignmentStatusFailed:
			return true
		}
		return false
	case ScheduledSafetyStockAssignmentStatusQueued:
		switch next {
		case ScheduledSafetyStockAssignmentStatusRunning:
			return true
		}
		return false
	case ScheduledSafetyStockAssignmentStatusRunning:
		return next == ScheduledSafetyStockAssignmentStatusFailed
	case ScheduledSafetyStockAssignmentStatusDone:
		return next == ScheduledSafetyStockAssignmentStatusFailed
	}
	return false
}

func (s *ScheduledSafetyStockAssignment) MoveTo(next ScheduledSafetyStockAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled safety stock assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledSafetyStockAssignment) Label() string {
	return fmt.Sprintf("%v %v", "scheduled safety stock assignment", s.Code)
}

func (s *ScheduledSafetyStockAssignment) EffectiveTotal() float64 {
	return math.Round((float64(s.PackSize)-float64(s.Limit))*100) / 100
}

func (s *ScheduledSafetyStockAssignment) Copy() *ScheduledSafetyStockAssignment {
	return &ScheduledSafetyStockAssignment{
		Code:            s.Code,
		Name:            s.Name,
		Attempts:        s.Attempts,
		DurationMinutes: s.DurationMinutes,
		PackSize:        s.PackSize,
		Pinned:          s.Pinned,
		Limit:           s.Limit,
		TaxCode:         s.TaxCode,
		GraceDays:       s.GraceDays,
		Status:          s.Status,
	}
}

func (s *ScheduledSafetyStockAssignment) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledSafetyStockAssignment starts a scheduled safety stock assignment in status new.
func NewScheduledSafetyStockAssignment(code string, name string) *ScheduledSafetyStockAssignment {
	return &ScheduledSafetyStockAssignment{
		Code:            code,
		Name:            name,
		Attempts:        0,
		DurationMinutes: 0,
		PackSize:        0,
		Pinned:          false,
		Limit:           0,
		TaxCode:         "",
		GraceDays:       0,
		Status:          ScheduledSafetyStockAssignmentStatusNew,
	}
}

// ScheduledSafetyStockAssignmentRule is a rule a scheduled safety stock assignment must pass. Check returns
// its problems, or none.
type ScheduledSafetyStockAssignmentRule interface {
	Check(item *ScheduledSafetyStockAssignment) []string
}

type ScheduledSafetyStockAssignmentRequiredCodeRule struct {
	Message string
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentRequiredCodeRule)(nil)

func (s *ScheduledSafetyStockAssignmentRequiredCodeRule) Check(item *ScheduledSafetyStockAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledSafetyStockAssignmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentAttemptsRangeRule)(nil)

func (s *ScheduledSafetyStockAssignmentAttemptsRangeRule) Check(item *ScheduledSafetyStockAssignment) []string {
	value := item.Attempts
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledSafetyStockAssignmentTaxCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentTaxCodeLengthRule)(nil)

func (s *ScheduledSafetyStockAssignmentTaxCodeLengthRule) Check(item *ScheduledSafetyStockAssignment) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledSafetyStockAssignmentRequiredTaxCodeRule struct {
	Message string
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentRequiredTaxCodeRule)(nil)

func (s *ScheduledSafetyStockAssignmentRequiredTaxCodeRule) Check(item *ScheduledSafetyStockAssignment) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledSafetyStockAssignmentPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentPackSizeRangeRule)(nil)

func (s *ScheduledSafetyStockAssignmentPackSizeRangeRule) Check(item *ScheduledSafetyStockAssignment) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledSafetyStockAssignmentPinnedGuardRule struct {
	Limit int
}

var _ ScheduledSafetyStockAssignmentRule = (*ScheduledSafetyStockAssignmentPinnedGuardRule)(nil)

func (s *ScheduledSafetyStockAssignmentPinnedGuardRule) Check(item *ScheduledSafetyStockAssignment) []string {
	if item.Pinned && item.Attempts > s.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while pinned", item.Attempts, s.Limit)}
	}
	return []string{}
}

// ScheduledSafetyStockAssignmentValidator runs every rule of a scheduled safety stock assignment.
type ScheduledSafetyStockAssignmentValidator struct {
	Rules []ScheduledSafetyStockAssignmentRule
}

func (s *ScheduledSafetyStockAssignmentValidator) Validate(item *ScheduledSafetyStockAssignment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledSafetyStockAssignmentValidator) RequireValid(item *ScheduledSafetyStockAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledSafetyStockAssignmentValidator) ValidateAll(items []*ScheduledSafetyStockAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledSafetyStockAssignmentValidator() *ScheduledSafetyStockAssignmentValidator {
	return &ScheduledSafetyStockAssignmentValidator{
		Rules: []ScheduledSafetyStockAssignmentRule{
			&ScheduledSafetyStockAssignmentRequiredCodeRule{
				Message: "scheduled safety stock assignment needs a value",
			},
			&ScheduledSafetyStockAssignmentAttemptsRangeRule{Min: 120, Max: 3600},
			&ScheduledSafetyStockAssignmentTaxCodeLengthRule{MaxLength: 1000},
			&ScheduledSafetyStockAssignmentRequiredTaxCodeRule{
				Message: "scheduled safety stock assignment needs an entry",
			},
			&ScheduledSafetyStockAssignmentPackSizeRangeRule{Min: 16, Max: 120},
			&ScheduledSafetyStockAssignmentPinnedGuardRule{Limit: 80},
		},
	}
}

// ScheduledSafetyStockAssignmentStore keeps scheduled safety stock assignments by code.
type ScheduledSafetyStockAssignmentStore interface {
	Find(code string) (*ScheduledSafetyStockAssignment, bool)
	Save(item *ScheduledSafetyStockAssignment)
	Remove(code string) bool
	List() []*ScheduledSafetyStockAssignment
}

// MemoryScheduledSafetyStockAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryScheduledSafetyStockAssignmentStore struct {
	Items map[string]*ScheduledSafetyStockAssignment
	Order []string
}

var _ ScheduledSafetyStockAssignmentStore = (*MemoryScheduledSafetyStockAssignmentStore)(nil)

func (m *MemoryScheduledSafetyStockAssignmentStore) Find(code string) (*ScheduledSafetyStockAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledSafetyStockAssignmentStore) Save(item *ScheduledSafetyStockAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledSafetyStockAssignmentStore) Remove(code string) bool {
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

func (m *MemoryScheduledSafetyStockAssignmentStore) List() []*ScheduledSafetyStockAssignment {
	out := []*ScheduledSafetyStockAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledSafetyStockAssignmentStore() ScheduledSafetyStockAssignmentStore {
	return &MemoryScheduledSafetyStockAssignmentStore{
		Items: map[string]*ScheduledSafetyStockAssignment{},
		Order: []string{},
	}
}

// CachedScheduledSafetyStockAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedScheduledSafetyStockAssignmentStore struct {
	Inner  ScheduledSafetyStockAssignmentStore
	Cache  *cache.TTLCache[*ScheduledSafetyStockAssignment]
	Hits   int
	Misses int
}

var _ ScheduledSafetyStockAssignmentStore = (*CachedScheduledSafetyStockAssignmentStore)(nil)

func (c *CachedScheduledSafetyStockAssignmentStore) Find(code string) (*ScheduledSafetyStockAssignment, bool) {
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

func (c *CachedScheduledSafetyStockAssignmentStore) Save(item *ScheduledSafetyStockAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledSafetyStockAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledSafetyStockAssignmentStore) List() []*ScheduledSafetyStockAssignment {
	return c.Inner.List()
}

func NewCachedScheduledSafetyStockAssignmentStore(inner ScheduledSafetyStockAssignmentStore, ttl int, clockValue clock.Clock) ScheduledSafetyStockAssignmentStore {
	return &CachedScheduledSafetyStockAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledSafetyStockAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledSafetyStockAssignmentQuery selects scheduled safety stock assignments. Empty fields match all.
type ScheduledSafetyStockAssignmentQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (s *ScheduledSafetyStockAssignmentQuery) Matches(item *ScheduledSafetyStockAssignment) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.GraceDays < s.MinGraceDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledSafetyStockAssignmentQuery) Apply(items []*ScheduledSafetyStockAssignment) []*ScheduledSafetyStockAssignment {
	matched := collections.Filter(items, func(candidate *ScheduledSafetyStockAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledSafetyStockAssignments(store ScheduledSafetyStockAssignmentStore, query *ScheduledSafetyStockAssignmentQuery) []*ScheduledSafetyStockAssignment {
	return query.Apply(store.List())
}

// ScheduledSafetyStockAssignmentView how screens and exports show a scheduled safety stock assignment.
type ScheduledSafetyStockAssignmentView struct {
	Code                string
	NameText            string
	Attempts            string
	DurationMinutesText string
	PackSizeText        string
	Pinned              string
	Limit               string
	TaxCodeText         string
	GraceDaysText       string
	StatusLabel         string
}

func ToScheduledSafetyStockAssignmentView(item *ScheduledSafetyStockAssignment) *ScheduledSafetyStockAssignmentView {
	return &ScheduledSafetyStockAssignmentView{
		Code:                text.Truncate(item.Code, 64),
		NameText:            item.Name,
		Attempts:            strconv.Itoa(item.Attempts),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		PackSizeText:        strconv.Itoa(item.PackSize),
		Pinned:              fmt.Sprintf("%v", item.Pinned),
		Limit:               strconv.Itoa(item.Limit),
		TaxCodeText:         item.TaxCode,
		GraceDaysText:       strconv.Itoa(item.GraceDays),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledSafetyStockAssignmentViews(items []*ScheduledSafetyStockAssignment) []*ScheduledSafetyStockAssignmentView {
	views := []*ScheduledSafetyStockAssignmentView{}
	for _, item := range items {
		views = append(views, ToScheduledSafetyStockAssignmentView(item))
	}
	return views
}

func SumScheduledSafetyStockAssignmentView(view *ScheduledSafetyStockAssignmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedDurationMinutes) + float64(parsedPackSize), nil
}

// ScheduledSafetyStockAssignmentManager moves scheduled safety stock assignments through their life cycle and
// keeps a journal of what it did.
type ScheduledSafetyStockAssignmentManager struct {
	Store     ScheduledSafetyStockAssignmentStore
	Validator *ScheduledSafetyStockAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledSafetyStockAssignmentManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledSafetyStockAssignmentManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled safety stock assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledSafetyStockAssignmentStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScheduledSafetyStockAssignmentManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled safety stock assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledSafetyStockAssignmentStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScheduledSafetyStockAssignmentManager) Audit(cutoff int) int {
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

func NewScheduledSafetyStockAssignmentManager(store ScheduledSafetyStockAssignmentStore, clockValue clock.Clock) *ScheduledSafetyStockAssignmentManager {
	return &ScheduledSafetyStockAssignmentManager{
		Store:     store,
		Validator: DefaultScheduledSafetyStockAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ScheduledSafetyStockAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeScheduledSafetyStockAssignment runs the default retry policy against a probe that succeeds late.
func ProbeScheduledSafetyStockAssignment() int {
	policy := retry.DefaultPolicy("scheduled-safety-stock-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScheduledSafetyStockAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
