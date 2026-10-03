// Package chargebackpreference holds the scheduled chargeback preference records of vendorhub's chargeback
// work, and the rules, stores, and calculations around them.
package chargebackpreference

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

// ScheduledChargebackPreferenceStatus where a scheduled chargeback preference is in its life cycle.
type ScheduledChargebackPreferenceStatus string

const (
	ScheduledChargebackPreferenceStatusDraft     ScheduledChargebackPreferenceStatus = "draft"
	ScheduledChargebackPreferenceStatusPending   ScheduledChargebackPreferenceStatus = "pending"
	ScheduledChargebackPreferenceStatusActive    ScheduledChargebackPreferenceStatus = "active"
	ScheduledChargebackPreferenceStatusSuspended ScheduledChargebackPreferenceStatus = "suspended"
	ScheduledChargebackPreferenceStatusClosed    ScheduledChargebackPreferenceStatus = "closed"
)

// ScheduledChargebackPreference is a scheduled chargeback preference. Its code is unique within a tenant.
type ScheduledChargebackPreference struct {
	Code       string
	Label      string
	Region     string
	Budget     float64
	Segment    string
	VendorID   string
	PackSize   int
	WindowDays int
	Name       string
	Notes      string
	Status     ScheduledChargebackPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledChargebackPreference) IsTerminal() bool {
	switch s.Status {
	case ScheduledChargebackPreferenceStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledChargebackPreference) CanMoveTo(next ScheduledChargebackPreferenceStatus) bool {
	switch s.Status {
	case ScheduledChargebackPreferenceStatusDraft:
		switch next {
		case ScheduledChargebackPreferenceStatusPending, ScheduledChargebackPreferenceStatusClosed:
			return true
		}
		return false
	case ScheduledChargebackPreferenceStatusPending:
		return next == ScheduledChargebackPreferenceStatusActive || next == ScheduledChargebackPreferenceStatusClosed
	case ScheduledChargebackPreferenceStatusActive:
		return next == ScheduledChargebackPreferenceStatusSuspended || next == ScheduledChargebackPreferenceStatusClosed
	case ScheduledChargebackPreferenceStatusSuspended:
		switch next {
		case ScheduledChargebackPreferenceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledChargebackPreference) MoveTo(next ScheduledChargebackPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled chargeback preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledChargebackPreference) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScheduledChargebackPreference) ProjectedValue() float64 {
	return math.Round(s.Budget*float64(s.WindowDays)*100) / 100
}

func (s *ScheduledChargebackPreference) Copy() *ScheduledChargebackPreference {
	return &ScheduledChargebackPreference{
		Code:       s.Code,
		Label:      s.Label,
		Region:     s.Region,
		Budget:     s.Budget,
		Segment:    s.Segment,
		VendorID:   s.VendorID,
		PackSize:   s.PackSize,
		WindowDays: s.WindowDays,
		Name:       s.Name,
		Notes:      s.Notes,
		Status:     s.Status,
	}
}

func (s *ScheduledChargebackPreference) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewScheduledChargebackPreference starts a scheduled chargeback preference in status draft.
func NewScheduledChargebackPreference(code string, label string) *ScheduledChargebackPreference {
	return &ScheduledChargebackPreference{
		Code:       code,
		Label:      label,
		Region:     "",
		Budget:     0.0,
		Segment:    "",
		VendorID:   "",
		PackSize:   0,
		WindowDays: 0,
		Name:       "",
		Notes:      "",
		Status:     ScheduledChargebackPreferenceStatusDraft,
	}
}

// ScheduledChargebackPreferenceRule is a rule a scheduled chargeback preference must pass. Check returns its
// problems, or none.
type ScheduledChargebackPreferenceRule interface {
	Check(item *ScheduledChargebackPreference) []string
}

type ScheduledChargebackPreferenceBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledChargebackPreferenceRule = (*ScheduledChargebackPreferenceBudgetRangeRule)(nil)

func (s *ScheduledChargebackPreferenceBudgetRangeRule) Check(item *ScheduledChargebackPreference) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledChargebackPreferencePackSizeRangeRule struct {
	Min int
	Max int
}

var _ ScheduledChargebackPreferenceRule = (*ScheduledChargebackPreferencePackSizeRangeRule)(nil)

func (s *ScheduledChargebackPreferencePackSizeRangeRule) Check(item *ScheduledChargebackPreference) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledChargebackPreferenceRequiredLabelRule struct {
	Message string
}

var _ ScheduledChargebackPreferenceRule = (*ScheduledChargebackPreferenceRequiredLabelRule)(nil)

func (s *ScheduledChargebackPreferenceRequiredLabelRule) Check(item *ScheduledChargebackPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledChargebackPreferenceValidator runs every rule of a scheduled chargeback preference.
type ScheduledChargebackPreferenceValidator struct {
	Rules []ScheduledChargebackPreferenceRule
}

func (s *ScheduledChargebackPreferenceValidator) Validate(item *ScheduledChargebackPreference) []string {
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

func (s *ScheduledChargebackPreferenceValidator) RequireValid(item *ScheduledChargebackPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledChargebackPreferenceValidator) ValidateAll(items []*ScheduledChargebackPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledChargebackPreferenceValidator() *ScheduledChargebackPreferenceValidator {
	return &ScheduledChargebackPreferenceValidator{
		Rules: []ScheduledChargebackPreferenceRule{
			&ScheduledChargebackPreferenceBudgetRangeRule{Min: 6.5, Max: 3481.8},
			&ScheduledChargebackPreferencePackSizeRangeRule{Min: 16, Max: 120},
			&ScheduledChargebackPreferenceRequiredLabelRule{
				Message: "scheduled chargeback preference needs this field",
			},
		},
	}
}

// ScheduledChargebackPreferenceStore keeps scheduled chargeback preferences by code.
type ScheduledChargebackPreferenceStore interface {
	Find(code string) (*ScheduledChargebackPreference, bool)
	Save(item *ScheduledChargebackPreference)
	Remove(code string) bool
	List() []*ScheduledChargebackPreference
}

// MemoryScheduledChargebackPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryScheduledChargebackPreferenceStore struct {
	Items map[string]*ScheduledChargebackPreference
	Order []string
}

var _ ScheduledChargebackPreferenceStore = (*MemoryScheduledChargebackPreferenceStore)(nil)

func (m *MemoryScheduledChargebackPreferenceStore) Find(code string) (*ScheduledChargebackPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledChargebackPreferenceStore) Save(item *ScheduledChargebackPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledChargebackPreferenceStore) Remove(code string) bool {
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

func (m *MemoryScheduledChargebackPreferenceStore) List() []*ScheduledChargebackPreference {
	out := []*ScheduledChargebackPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledChargebackPreferenceStore() ScheduledChargebackPreferenceStore {
	return &MemoryScheduledChargebackPreferenceStore{
		Items: map[string]*ScheduledChargebackPreference{},
		Order: []string{},
	}
}

// CachedScheduledChargebackPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedScheduledChargebackPreferenceStore struct {
	Inner  ScheduledChargebackPreferenceStore
	Cache  *cache.TTLCache[*ScheduledChargebackPreference]
	Hits   int
	Misses int
}

var _ ScheduledChargebackPreferenceStore = (*CachedScheduledChargebackPreferenceStore)(nil)

func (c *CachedScheduledChargebackPreferenceStore) Find(code string) (*ScheduledChargebackPreference, bool) {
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

func (c *CachedScheduledChargebackPreferenceStore) Save(item *ScheduledChargebackPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledChargebackPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledChargebackPreferenceStore) List() []*ScheduledChargebackPreference {
	return c.Inner.List()
}

func NewCachedScheduledChargebackPreferenceStore(inner ScheduledChargebackPreferenceStore, ttl int, clockValue clock.Clock) ScheduledChargebackPreferenceStore {
	return &CachedScheduledChargebackPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledChargebackPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledChargebackPreferenceQuery selects scheduled chargeback preferences. Empty fields match all.
type ScheduledChargebackPreferenceQuery struct {
	Region        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *ScheduledChargebackPreferenceQuery) Matches(item *ScheduledChargebackPreference) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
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

func (s *ScheduledChargebackPreferenceQuery) Apply(items []*ScheduledChargebackPreference) []*ScheduledChargebackPreference {
	matched := collections.Filter(items, func(candidate *ScheduledChargebackPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledChargebackPreferences(store ScheduledChargebackPreferenceStore, query *ScheduledChargebackPreferenceQuery) []*ScheduledChargebackPreference {
	return query.Apply(store.List())
}

// ScheduledChargebackPreferenceFactor is one step of the scheduled chargeback preference calculation.
type ScheduledChargebackPreferenceFactor interface {
	Describe() string
	Adjust(item *ScheduledChargebackPreference, value float64) float64
}

type PercentScheduledChargebackPreferenceAdjuster struct {
	Percent float64
}

var _ ScheduledChargebackPreferenceFactor = (*PercentScheduledChargebackPreferenceAdjuster)(nil)

func (p *PercentScheduledChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledChargebackPreferenceAdjuster) Adjust(item *ScheduledChargebackPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScheduledChargebackPreferenceAdjuster struct {
	Minimum float64
}

var _ ScheduledChargebackPreferenceFactor = (*MinimumScheduledChargebackPreferenceAdjuster)(nil)

func (m *MinimumScheduledChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledChargebackPreferenceAdjuster) Adjust(item *ScheduledChargebackPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ScheduledChargebackPreferencePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledChargebackPreferenceFactor = (*ScheduledChargebackPreferencePackSizeOffsetAdjuster)(nil)

func (s *ScheduledChargebackPreferencePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", s.Weight)
}

func (s *ScheduledChargebackPreferencePackSizeOffsetAdjuster) Adjust(item *ScheduledChargebackPreference, value float64) float64 {
	return value + float64(item.PackSize)*s.Weight
}

type RegionScheduledChargebackPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledChargebackPreferenceFactor = (*RegionScheduledChargebackPreferenceAdjuster)(nil)

func (r *RegionScheduledChargebackPreferenceAdjuster) Describe() string {
	return "by region"
}

func (r *RegionScheduledChargebackPreferenceAdjuster) Adjust(item *ScheduledChargebackPreference, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingScheduledChargebackPreferenceAdjuster struct {
	Step float64
}

var _ ScheduledChargebackPreferenceFactor = (*RoundingScheduledChargebackPreferenceAdjuster)(nil)

func (r *RoundingScheduledChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledChargebackPreferenceAdjuster) Adjust(item *ScheduledChargebackPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledChargebackPreferenceEngine runs the scheduled chargeback preference steps in order and keeps a
// trace of each.
type ScheduledChargebackPreferenceEngine struct {
	Steps   []ScheduledChargebackPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledChargebackPreferenceEngine) Evaluate(item *ScheduledChargebackPreference) float64 {
	current := item.ProjectedValue()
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

func (s *ScheduledChargebackPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledChargebackPreferenceEngine) EvaluateAll(items []*ScheduledChargebackPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledChargebackPreferenceEngine() *ScheduledChargebackPreferenceEngine {
	return &ScheduledChargebackPreferenceEngine{
		Steps: []ScheduledChargebackPreferenceFactor{
			&PercentScheduledChargebackPreferenceAdjuster{Percent: -6.7},
			&MinimumScheduledChargebackPreferenceAdjuster{Minimum: 28.7},
			&ScheduledChargebackPreferencePackSizeOffsetAdjuster{Weight: 0.25},
			&RegionScheduledChargebackPreferenceAdjuster{
				Factors: map[string]float64{"online": 0.99, "central": 0.82, "north": 1.01},
			},
			&RoundingScheduledChargebackPreferenceAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 13188.2,
	}
}

// ScheduledChargebackPreferenceView how screens and exports show a scheduled chargeback preference.
type ScheduledChargebackPreferenceView struct {
	Code         string
	Label        string
	RegionText   string
	BudgetText   string
	Segment      string
	VendorID     string
	PackSizeText string
	WindowDays   string
	Name         string
	Notes        string
	StatusLabel  string
}

func ToScheduledChargebackPreferenceView(item *ScheduledChargebackPreference) *ScheduledChargebackPreferenceView {
	return &ScheduledChargebackPreferenceView{
		Code:         text.Truncate(item.Code, 120),
		Label:        item.Label,
		RegionText:   text.Truncate(item.Region, 80),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Segment:      item.Segment,
		VendorID:     item.VendorID,
		PackSizeText: strconv.Itoa(item.PackSize),
		WindowDays:   strconv.Itoa(item.WindowDays),
		Name:         text.Truncate(item.Name, 40),
		Notes:        item.Notes,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledChargebackPreferenceViews(items []*ScheduledChargebackPreference) []*ScheduledChargebackPreferenceView {
	views := []*ScheduledChargebackPreferenceView{}
	for _, item := range items {
		views = append(views, ToScheduledChargebackPreferenceView(item))
	}
	return views
}

func SumScheduledChargebackPreferenceView(view *ScheduledChargebackPreferenceView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedBudget + float64(parsedPackSize) + float64(parsedWindowDays), nil
}

// ScheduledChargebackPreferenceManager moves scheduled chargeback preferences through their life cycle and
// keeps a journal of what it did.
type ScheduledChargebackPreferenceManager struct {
	Store     ScheduledChargebackPreferenceStore
	Validator *ScheduledChargebackPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledChargebackPreferenceEngine
}

func (s *ScheduledChargebackPreferenceManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledChargebackPreferenceManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled chargeback preference %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledChargebackPreferenceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledChargebackPreferenceManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled chargeback preference %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledChargebackPreferenceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledChargebackPreferenceManager) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled chargeback preference %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledChargebackPreferenceManager) Sweep(cutoff int) int {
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

func NewScheduledChargebackPreferenceManager(store ScheduledChargebackPreferenceStore, clockValue clock.Clock) *ScheduledChargebackPreferenceManager {
	return &ScheduledChargebackPreferenceManager{
		Store:     store,
		Validator: DefaultScheduledChargebackPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledChargebackPreferenceEngine(),
	}
}

// ClassifyScheduledChargebackPreference names the band a scheduled chargeback preference score falls in.
func ClassifyScheduledChargebackPreference(score float64) string {
	if score < 27.0 {
		return "minimal"
	}
	if score < 33.7 {
		return "ok"
	}
	if score < 37.8 {
		return "elevated"
	}
	if score < 76.1 {
		return "watch"
	}
	return "low"
}

// ScheduledChargebackPreferenceBudgetFit counts how many amounts fit in a budget of 94046.0, in order.
func ScheduledChargebackPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94046.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScheduledChargebackPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func ScheduledChargebackPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
