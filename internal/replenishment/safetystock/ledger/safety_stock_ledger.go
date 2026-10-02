// Package ledger holds the safety stock ledger records of replenishment's safety stock work, and the rules,
// stores, and calculations around them.
package ledger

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

// SafetyStockLedgerStatus where a safety stock ledger is in its life cycle.
type SafetyStockLedgerStatus string

const (
	SafetyStockLedgerStatusRequested SafetyStockLedgerStatus = "requested"
	SafetyStockLedgerStatusGranted   SafetyStockLedgerStatus = "granted"
	SafetyStockLedgerStatusRevoked   SafetyStockLedgerStatus = "revoked"
	SafetyStockLedgerStatusExpired   SafetyStockLedgerStatus = "expired"
)

// SafetyStockLedger is a safety stock ledger as the safety stock team keeps it.
type SafetyStockLedger struct {
	Code            string
	Title           string
	DurationMinutes int
	Attempts        int
	StoreID         string
	Category        string
	Quantity        int
	Name            string
	MarginRate      float64
	Status          SafetyStockLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockLedger) IsTerminal() bool {
	switch s.Status {
	case SafetyStockLedgerStatusExpired:
		return true
	}
	return false
}

func (s *SafetyStockLedger) CanMoveTo(next SafetyStockLedgerStatus) bool {
	switch s.Status {
	case SafetyStockLedgerStatusRequested:
		return next == SafetyStockLedgerStatusRevoked || next == SafetyStockLedgerStatusExpired
	case SafetyStockLedgerStatusGranted:
		switch next {
		case SafetyStockLedgerStatusRevoked, SafetyStockLedgerStatusExpired:
			return true
		}
		return false
	case SafetyStockLedgerStatusRevoked:
		return next == SafetyStockLedgerStatusExpired
	}
	return false
}

func (s *SafetyStockLedger) MoveTo(next SafetyStockLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockLedger) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SafetyStockLedger) ProjectedExposure() float64 {
	return math.Round((float64(s.DurationMinutes)-float64(s.Quantity))*100) / 100
}

func (s *SafetyStockLedger) Copy() *SafetyStockLedger {
	return &SafetyStockLedger{
		Code:            s.Code,
		Title:           s.Title,
		DurationMinutes: s.DurationMinutes,
		Attempts:        s.Attempts,
		StoreID:         s.StoreID,
		Category:        s.Category,
		Quantity:        s.Quantity,
		Name:            s.Name,
		MarginRate:      s.MarginRate,
		Status:          s.Status,
	}
}

func (s *SafetyStockLedger) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewSafetyStockLedger starts a safety stock ledger in status requested.
func NewSafetyStockLedger(code string, title string) *SafetyStockLedger {
	return &SafetyStockLedger{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Attempts:        0,
		StoreID:         "",
		Category:        "",
		Quantity:        0,
		Name:            "",
		MarginRate:      0.0,
		Status:          SafetyStockLedgerStatusRequested,
	}
}

// SafetyStockLedgerRule is a rule a safety stock ledger must pass. Check returns its problems, or none.
type SafetyStockLedgerRule interface {
	Check(item *SafetyStockLedger) []string
}

type SafetyStockLedgerCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockLedgerRule = (*SafetyStockLedgerCodeLengthRule)(nil)

func (s *SafetyStockLedgerCodeLengthRule) Check(item *SafetyStockLedger) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockLedgerRequiredCategoryRule struct {
	Message string
}

var _ SafetyStockLedgerRule = (*SafetyStockLedgerRequiredCategoryRule)(nil)

func (s *SafetyStockLedgerRequiredCategoryRule) Check(item *SafetyStockLedger) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockLedgerRequiredTitleRule struct {
	Message string
}

var _ SafetyStockLedgerRule = (*SafetyStockLedgerRequiredTitleRule)(nil)

func (s *SafetyStockLedgerRequiredTitleRule) Check(item *SafetyStockLedger) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockLedgerDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockLedgerRule = (*SafetyStockLedgerDurationMinutesRangeRule)(nil)

func (s *SafetyStockLedgerDurationMinutesRangeRule) Check(item *SafetyStockLedger) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

// SafetyStockLedgerValidator runs every rule of a safety stock ledger.
type SafetyStockLedgerValidator struct {
	Rules []SafetyStockLedgerRule
}

func (s *SafetyStockLedgerValidator) Validate(item *SafetyStockLedger) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockLedgerValidator) RequireValid(item *SafetyStockLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockLedgerValidator) ValidateAll(items []*SafetyStockLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockLedgerValidator() *SafetyStockLedgerValidator {
	return &SafetyStockLedgerValidator{
		Rules: []SafetyStockLedgerRule{
			&SafetyStockLedgerCodeLengthRule{MaxLength: 32},
			&SafetyStockLedgerRequiredCategoryRule{Message: "safety stock ledger needs an entry"},
			&SafetyStockLedgerRequiredTitleRule{Message: "safety stock ledger needs an entry"},
			&SafetyStockLedgerDurationMinutesRangeRule{Min: 16, Max: 3600},
		},
	}
}

// SafetyStockLedgerStore keeps safety stock ledgers by code.
type SafetyStockLedgerStore interface {
	Find(code string) (*SafetyStockLedger, bool)
	Save(item *SafetyStockLedger)
	Remove(code string) bool
	List() []*SafetyStockLedger
}

// MemorySafetyStockLedgerStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockLedgerStore struct {
	Items map[string]*SafetyStockLedger
	Order []string
}

var _ SafetyStockLedgerStore = (*MemorySafetyStockLedgerStore)(nil)

func (m *MemorySafetyStockLedgerStore) Find(code string) (*SafetyStockLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockLedgerStore) Save(item *SafetyStockLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockLedgerStore) Remove(code string) bool {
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

func (m *MemorySafetyStockLedgerStore) List() []*SafetyStockLedger {
	out := []*SafetyStockLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockLedgerStore() SafetyStockLedgerStore {
	return &MemorySafetyStockLedgerStore{Items: map[string]*SafetyStockLedger{}, Order: []string{}}
}

// CachedSafetyStockLedgerStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockLedgerStore struct {
	Inner  SafetyStockLedgerStore
	Cache  *cache.TTLCache[*SafetyStockLedger]
	Hits   int
	Misses int
}

var _ SafetyStockLedgerStore = (*CachedSafetyStockLedgerStore)(nil)

func (c *CachedSafetyStockLedgerStore) Find(code string) (*SafetyStockLedger, bool) {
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

func (c *CachedSafetyStockLedgerStore) Save(item *SafetyStockLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockLedgerStore) List() []*SafetyStockLedger {
	return c.Inner.List()
}

func NewCachedSafetyStockLedgerStore(inner SafetyStockLedgerStore, ttl int, clockValue clock.Clock) SafetyStockLedgerStore {
	return &CachedSafetyStockLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockLedgerQuery selects safety stock ledgers. Empty fields match all.
type SafetyStockLedgerQuery struct {
	Category      string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *SafetyStockLedgerQuery) Matches(item *SafetyStockLedger) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockLedgerQuery) Apply(items []*SafetyStockLedger) []*SafetyStockLedger {
	matched := collections.Filter(items, func(candidate *SafetyStockLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockLedgers(store SafetyStockLedgerStore, query *SafetyStockLedgerQuery) []*SafetyStockLedger {
	return query.Apply(store.List())
}

// SafetyStockLedgerFactor is one step of the safety stock ledger calculation.
type SafetyStockLedgerFactor interface {
	Describe() string
	Adjust(item *SafetyStockLedger, value float64) float64
}

type MinimumSafetyStockLedgerAdjuster struct {
	Minimum float64
}

var _ SafetyStockLedgerFactor = (*MinimumSafetyStockLedgerAdjuster)(nil)

func (m *MinimumSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockLedgerAdjuster) Adjust(item *SafetyStockLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSafetyStockLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockLedgerFactor = (*TieredSafetyStockLedgerAdjuster)(nil)

func (tssla *TieredSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssla.Bounds))
}

func (tssla *TieredSafetyStockLedgerAdjuster) Adjust(item *SafetyStockLedger, value float64) float64 {
	for index := range len(tssla.Bounds) {
		if value <= tssla.Bounds[index] && index < len(tssla.Rates) {
			return value * tssla.Rates[index]
		}
	}
	return value
}

type FlaggedSafetyStockLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockLedgerFactor = (*FlaggedSafetyStockLedgerAdjuster)(nil)

func (f *FlaggedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockLedgerAdjuster) Adjust(item *SafetyStockLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SafetyStockLedgerEngine runs the safety stock ledger steps in order and keeps a trace of each.
type SafetyStockLedgerEngine struct {
	Steps   []SafetyStockLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockLedgerEngine) Price(item *SafetyStockLedger) float64 {
	current := item.ProjectedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockLedgerEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockLedgerEngine) EvaluateAll(items []*SafetyStockLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSafetyStockLedgerEngine(flagsValue *flags.Registry) *SafetyStockLedgerEngine {
	return &SafetyStockLedgerEngine{
		Steps: []SafetyStockLedgerFactor{
			&MinimumSafetyStockLedgerAdjuster{Minimum: 22.9},
			&TieredSafetyStockLedgerAdjuster{
				Bounds: []float64{117.0, 1087.0, 6238.0},
				Rates:  []float64{1.17, 1.09, 1.12},
			},
			&FlaggedSafetyStockLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-ledger-regional",
				Percent: -1.4,
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 33827.9,
	}
}

// SafetyStockLedgerView how screens and exports show a safety stock ledger.
type SafetyStockLedgerView struct {
	Code                string
	Title               string
	DurationMinutesText string
	Attempts            string
	StoreIDText         string
	CategoryText        string
	Quantity            string
	Name                string
	MarginRate          string
	StatusLabel         string
}

func ToSafetyStockLedgerView(item *SafetyStockLedger) *SafetyStockLedgerView {
	return &SafetyStockLedgerView{
		Code:                item.Code,
		Title:               item.Title,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Attempts:            strconv.Itoa(item.Attempts),
		StoreIDText:         text.Truncate(item.StoreID, 64),
		CategoryText:        item.Category,
		Quantity:            strconv.Itoa(item.Quantity),
		Name:                text.Truncate(item.Name, 40),
		MarginRate:          strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockLedgerViews(items []*SafetyStockLedger) []*SafetyStockLedgerView {
	views := []*SafetyStockLedgerView{}
	for _, item := range items {
		views = append(views, ToSafetyStockLedgerView(item))
	}
	return views
}

func SumSafetyStockLedgerView(view *SafetyStockLedgerView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedAttempts) + float64(parsedQuantity), nil
}

// SafetyStockLedgerCoordinator moves safety stock ledgers through their life cycle and keeps a journal of
// what it did.
type SafetyStockLedgerCoordinator struct {
	Store     SafetyStockLedgerStore
	Validator *SafetyStockLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockLedgerEngine
}

func (s *SafetyStockLedgerCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockLedgerCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockLedgerStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SafetyStockLedgerCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockLedgerStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SafetyStockLedgerCoordinator) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock ledger %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockLedgerCoordinator) Sweep(cutoff int) int {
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

func NewSafetyStockLedgerCoordinator(store SafetyStockLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *SafetyStockLedgerCoordinator {
	return &SafetyStockLedgerCoordinator{
		Store:     store,
		Validator: DefaultSafetyStockLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockLedgerEngine(flagsValue),
	}
}

// ProbeSafetyStockLedger runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockLedger() int {
	policy := retry.DefaultPolicy("safety-stock-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SafetyStockLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
