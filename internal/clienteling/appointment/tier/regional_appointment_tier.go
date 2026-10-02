// Package tier holds the regional appointment tier records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package tier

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

// RegionalAppointmentTierStatus where a regional appointment tier is in its life cycle.
type RegionalAppointmentTierStatus string

const (
	RegionalAppointmentTierStatusIdle     RegionalAppointmentTierStatus = "idle"
	RegionalAppointmentTierStatusWarming  RegionalAppointmentTierStatus = "warming"
	RegionalAppointmentTierStatusReady    RegionalAppointmentTierStatus = "ready"
	RegionalAppointmentTierStatusDraining RegionalAppointmentTierStatus = "draining"
	RegionalAppointmentTierStatusStopped  RegionalAppointmentTierStatus = "stopped"
)

// RegionalAppointmentTier is the record of a regional appointment tier and its current status.
type RegionalAppointmentTier struct {
	Code            string
	Label           string
	SKU             string
	Cost            float64
	Version         int
	Visible         bool
	Title           string
	DurationMinutes int
	StartsAt        int
	Threshold       float64
	Status          RegionalAppointmentTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalAppointmentTier) IsTerminal() bool {
	switch r.Status {
	case RegionalAppointmentTierStatusStopped:
		return true
	}
	return false
}

func (r *RegionalAppointmentTier) CanMoveTo(next RegionalAppointmentTierStatus) bool {
	switch r.Status {
	case RegionalAppointmentTierStatusIdle:
		return next == RegionalAppointmentTierStatusWarming || next == RegionalAppointmentTierStatusDraining
	case RegionalAppointmentTierStatusWarming:
		return next == RegionalAppointmentTierStatusDraining
	case RegionalAppointmentTierStatusReady:
		return next == RegionalAppointmentTierStatusStopped
	case RegionalAppointmentTierStatusDraining:
		return next == RegionalAppointmentTierStatusStopped
	}
	return false
}

func (r *RegionalAppointmentTier) MoveTo(next RegionalAppointmentTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional appointment tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *RegionalAppointmentTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional appointment tier", r.Code)
}

func (r *RegionalAppointmentTier) WeightedTotal() float64 {
	return math.Round((float64(r.StartsAt)-r.Threshold)*100) / 100
}

func (r *RegionalAppointmentTier) Copy() *RegionalAppointmentTier {
	return &RegionalAppointmentTier{
		Code:            r.Code,
		Label:           r.Label,
		SKU:             r.SKU,
		Cost:            r.Cost,
		Version:         r.Version,
		Visible:         r.Visible,
		Title:           r.Title,
		DurationMinutes: r.DurationMinutes,
		StartsAt:        r.StartsAt,
		Threshold:       r.Threshold,
		Status:          r.Status,
	}
}

func (r *RegionalAppointmentTier) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalAppointmentTier starts a regional appointment tier in status idle.
func NewRegionalAppointmentTier(code string, label string) *RegionalAppointmentTier {
	return &RegionalAppointmentTier{
		Code:            code,
		Label:           label,
		SKU:             "",
		Cost:            0.0,
		Version:         0,
		Visible:         false,
		Title:           "",
		DurationMinutes: 0,
		StartsAt:        0,
		Threshold:       0.0,
		Status:          RegionalAppointmentTierStatusIdle,
	}
}

// RegionalAppointmentTierRule is a rule a regional appointment tier must pass. Check returns its problems, or
// none.
type RegionalAppointmentTierRule interface {
	Check(item *RegionalAppointmentTier) []string
}

type RegionalAppointmentTierCostRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalAppointmentTierRule = (*RegionalAppointmentTierCostRangeRule)(nil)

func (r *RegionalAppointmentTierCostRangeRule) Check(item *RegionalAppointmentTier) []string {
	value := item.Cost
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalAppointmentTierVersionRangeRule struct {
	Min int
	Max int
}

var _ RegionalAppointmentTierRule = (*RegionalAppointmentTierVersionRangeRule)(nil)

func (r *RegionalAppointmentTierVersionRangeRule) Check(item *RegionalAppointmentTier) []string {
	value := item.Version
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalAppointmentTierSKULengthRule struct {
	MaxLength int
}

var _ RegionalAppointmentTierRule = (*RegionalAppointmentTierSKULengthRule)(nil)

func (r *RegionalAppointmentTierSKULengthRule) Check(item *RegionalAppointmentTier) []string {
	size := len(item.SKU)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalAppointmentTierRequiredCodeRule struct {
	Message string
}

var _ RegionalAppointmentTierRule = (*RegionalAppointmentTierRequiredCodeRule)(nil)

func (r *RegionalAppointmentTierRequiredCodeRule) Check(item *RegionalAppointmentTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalAppointmentTierRequiredLabelRule struct {
	Message string
}

var _ RegionalAppointmentTierRule = (*RegionalAppointmentTierRequiredLabelRule)(nil)

func (r *RegionalAppointmentTierRequiredLabelRule) Check(item *RegionalAppointmentTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalAppointmentTierValidator runs every rule of a regional appointment tier.
type RegionalAppointmentTierValidator struct {
	Rules []RegionalAppointmentTierRule
}

func (r *RegionalAppointmentTierValidator) Validate(item *RegionalAppointmentTier) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalAppointmentTierValidator) RequireValid(item *RegionalAppointmentTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalAppointmentTierValidator) ValidateAll(items []*RegionalAppointmentTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalAppointmentTierValidator() *RegionalAppointmentTierValidator {
	return &RegionalAppointmentTierValidator{
		Rules: []RegionalAppointmentTierRule{
			&RegionalAppointmentTierCostRangeRule{Min: 4.6, Max: 560.5},
			&RegionalAppointmentTierVersionRangeRule{Min: 64, Max: 3600},
			&RegionalAppointmentTierSKULengthRule{MaxLength: 3600},
			&RegionalAppointmentTierRequiredCodeRule{Message: "regional appointment tier needs an entry"},
			&RegionalAppointmentTierRequiredLabelRule{Message: "regional appointment tier needs an entry"},
		},
	}
}

// RegionalAppointmentTierStore keeps regional appointment tiers by code.
type RegionalAppointmentTierStore interface {
	Find(code string) (*RegionalAppointmentTier, bool)
	Save(item *RegionalAppointmentTier)
	Remove(code string) bool
	List() []*RegionalAppointmentTier
}

// MemoryRegionalAppointmentTierStore keeps records in memory, in the order they were first saved.
type MemoryRegionalAppointmentTierStore struct {
	Items map[string]*RegionalAppointmentTier
	Order []string
}

var _ RegionalAppointmentTierStore = (*MemoryRegionalAppointmentTierStore)(nil)

func (m *MemoryRegionalAppointmentTierStore) Find(code string) (*RegionalAppointmentTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalAppointmentTierStore) Save(item *RegionalAppointmentTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalAppointmentTierStore) Remove(code string) bool {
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

func (m *MemoryRegionalAppointmentTierStore) List() []*RegionalAppointmentTier {
	out := []*RegionalAppointmentTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalAppointmentTierStore() RegionalAppointmentTierStore {
	return &MemoryRegionalAppointmentTierStore{Items: map[string]*RegionalAppointmentTier{}, Order: []string{}}
}

// CachedRegionalAppointmentTierStore serves reads from a short-lived cache in front of another store.
type CachedRegionalAppointmentTierStore struct {
	Inner  RegionalAppointmentTierStore
	Cache  *cache.TTLCache[*RegionalAppointmentTier]
	Hits   int
	Misses int
}

var _ RegionalAppointmentTierStore = (*CachedRegionalAppointmentTierStore)(nil)

func (c *CachedRegionalAppointmentTierStore) Find(code string) (*RegionalAppointmentTier, bool) {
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

func (c *CachedRegionalAppointmentTierStore) Save(item *RegionalAppointmentTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalAppointmentTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalAppointmentTierStore) List() []*RegionalAppointmentTier {
	return c.Inner.List()
}

func NewCachedRegionalAppointmentTierStore(inner RegionalAppointmentTierStore, ttl int, clockValue clock.Clock) RegionalAppointmentTierStore {
	return &CachedRegionalAppointmentTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalAppointmentTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalAppointmentTierQuery selects regional appointment tiers. Empty fields match all.
type RegionalAppointmentTierQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RegionalAppointmentTierQuery) Matches(item *RegionalAppointmentTier) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalAppointmentTierQuery) Apply(items []*RegionalAppointmentTier) []*RegionalAppointmentTier {
	matched := collections.Filter(items, func(candidate *RegionalAppointmentTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalAppointmentTiers(store RegionalAppointmentTierStore, query *RegionalAppointmentTierQuery) []*RegionalAppointmentTier {
	return query.Apply(store.List())
}

// RegionalAppointmentTierAdjuster is one step of the regional appointment tier calculation.
type RegionalAppointmentTierAdjuster interface {
	Describe() string
	Adjust(item *RegionalAppointmentTier, value float64) float64
}

type RoundingRegionalAppointmentTierAdjuster struct {
	Step float64
}

var _ RegionalAppointmentTierAdjuster = (*RoundingRegionalAppointmentTierAdjuster)(nil)

func (r *RoundingRegionalAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalAppointmentTierAdjuster) Adjust(item *RegionalAppointmentTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelRegionalAppointmentTierAdjuster struct {
	Factors map[string]float64
}

var _ RegionalAppointmentTierAdjuster = (*LabelRegionalAppointmentTierAdjuster)(nil)

func (l *LabelRegionalAppointmentTierAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRegionalAppointmentTierAdjuster) Adjust(item *RegionalAppointmentTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RegionalAppointmentTierCostOffsetAdjuster struct {
	Weight float64
}

var _ RegionalAppointmentTierAdjuster = (*RegionalAppointmentTierCostOffsetAdjuster)(nil)

func (r *RegionalAppointmentTierCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RegionalAppointmentTierCostOffsetAdjuster) Adjust(item *RegionalAppointmentTier, value float64) float64 {
	return value + item.Cost*r.Weight
}

// RegionalAppointmentTierEngine runs the regional appointment tier steps in order and keeps a trace of each.
type RegionalAppointmentTierEngine struct {
	Steps   []RegionalAppointmentTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalAppointmentTierEngine) Price(item *RegionalAppointmentTier) float64 {
	current := item.WeightedTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalAppointmentTierEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalAppointmentTierEngine) EvaluateAll(items []*RegionalAppointmentTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalAppointmentTierEngine() *RegionalAppointmentTierEngine {
	return &RegionalAppointmentTierEngine{
		Steps: []RegionalAppointmentTierAdjuster{
			&RoundingRegionalAppointmentTierAdjuster{Step: 0.1},
			&LabelRegionalAppointmentTierAdjuster{Factors: map[string]float64{"west": 1.26}},
			&RegionalAppointmentTierCostOffsetAdjuster{Weight: 1.87},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 69649.5,
	}
}

// RegionalAppointmentTierView how screens and exports show a regional appointment tier.
type RegionalAppointmentTierView struct {
	Code            string
	Label           string
	SKUText         string
	CostText        string
	Version         string
	Visible         string
	Title           string
	DurationMinutes string
	StartsAt        string
	Threshold       string
	StatusLabel     string
}

func ToRegionalAppointmentTierView(item *RegionalAppointmentTier) *RegionalAppointmentTierView {
	return &RegionalAppointmentTierView{
		Code:            item.Code,
		Label:           text.Truncate(item.Label, 64),
		SKUText:         item.SKU,
		CostText:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Version:         strconv.Itoa(item.Version),
		Visible:         fmt.Sprintf("%v", item.Visible),
		Title:           item.Title,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StartsAt:        strconv.Itoa(item.StartsAt),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalAppointmentTierViews(items []*RegionalAppointmentTier) []*RegionalAppointmentTierView {
	views := []*RegionalAppointmentTierView{}
	for _, item := range items {
		views = append(views, ToRegionalAppointmentTierView(item))
	}
	return views
}

func SumRegionalAppointmentTierView(view *RegionalAppointmentTierView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedCost + float64(parsedVersion) + float64(parsedDurationMinutes), nil
}

// RegionalAppointmentTierManager moves regional appointment tiers through their life cycle and keeps a
// journal of what it did.
type RegionalAppointmentTierManager struct {
	Store     RegionalAppointmentTierStore
	Validator *RegionalAppointmentTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalAppointmentTierEngine
}

func (r *RegionalAppointmentTierManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalAppointmentTierManager) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional appointment tier %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalAppointmentTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RegionalAppointmentTierManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional appointment tier %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalAppointmentTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RegionalAppointmentTierManager) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional appointment tier %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalAppointmentTierManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalAppointmentTierManager(store RegionalAppointmentTierStore, clockValue clock.Clock) *RegionalAppointmentTierManager {
	return &RegionalAppointmentTierManager{
		Store:     store,
		Validator: DefaultRegionalAppointmentTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalAppointmentTierEngine(),
	}
}

// NormalizeRegionalAppointmentTierCode puts a regional appointment tier code in its canonical RAT- form.
func NormalizeRegionalAppointmentTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RAT-") {
		return clean
	}
	return fmt.Sprintf("RAT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalAppointmentTierBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
