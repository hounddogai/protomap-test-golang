// Package threshold holds the settlement threshold records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package threshold

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementThresholdStatus where a settlement threshold is in its life cycle.
type SettlementThresholdStatus string

const (
	SettlementThresholdStatusProposed  SettlementThresholdStatus = "proposed"
	SettlementThresholdStatusApproved  SettlementThresholdStatus = "approved"
	SettlementThresholdStatusRejected  SettlementThresholdStatus = "rejected"
	SettlementThresholdStatusWithdrawn SettlementThresholdStatus = "withdrawn"
)

// SettlementThreshold is one settlement threshold, with what the planners need to act on it.
type SettlementThreshold struct {
	Code         string
	Name         string
	Threshold    float64
	Score        float64
	Version      int
	Phone        string
	Rate         float64
	DiscountRate float64
	Weight       float64
	Status       SettlementThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementThreshold) IsTerminal() bool {
	switch s.Status {
	case SettlementThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (s *SettlementThreshold) CanMoveTo(next SettlementThresholdStatus) bool {
	switch s.Status {
	case SettlementThresholdStatusProposed:
		switch next {
		case SettlementThresholdStatusWithdrawn:
			return true
		}
		return false
	case SettlementThresholdStatusApproved:
		switch next {
		case SettlementThresholdStatusWithdrawn:
			return true
		}
		return false
	case SettlementThresholdStatusRejected:
		switch next {
		case SettlementThresholdStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementThreshold) MoveTo(next SettlementThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *SettlementThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SettlementThreshold) ProjectedExposure() float64 {
	return math.Round((s.Weight-s.DiscountRate)*100) / 100
}

func (s *SettlementThreshold) Copy() *SettlementThreshold {
	return &SettlementThreshold{
		Code:         s.Code,
		Name:         s.Name,
		Threshold:    s.Threshold,
		Score:        s.Score,
		Version:      s.Version,
		Phone:        s.Phone,
		Rate:         s.Rate,
		DiscountRate: s.DiscountRate,
		Weight:       s.Weight,
		Status:       s.Status,
	}
}

func (s *SettlementThreshold) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementThreshold starts a settlement threshold in status proposed.
func NewSettlementThreshold(code string, name string) *SettlementThreshold {
	return &SettlementThreshold{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		Score:        0.0,
		Version:      0,
		Phone:        "",
		Rate:         0.0,
		DiscountRate: 0.0,
		Weight:       0.0,
		Status:       SettlementThresholdStatusProposed,
	}
}

// SettlementThresholdRule is a rule a settlement threshold must pass. Check returns its problems, or none.
type SettlementThresholdRule interface {
	Check(item *SettlementThreshold) []string
}

type SettlementThresholdPhoneLengthRule struct {
	MaxLength int
}

var _ SettlementThresholdRule = (*SettlementThresholdPhoneLengthRule)(nil)

func (s *SettlementThresholdPhoneLengthRule) Check(item *SettlementThreshold) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementThresholdThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementThresholdRule = (*SettlementThresholdThresholdRangeRule)(nil)

func (s *SettlementThresholdThresholdRangeRule) Check(item *SettlementThreshold) []string {
	value := item.Threshold
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ SettlementThresholdRule = (*SettlementThresholdAllowedCodeRule)(nil)

func (s *SettlementThresholdAllowedCodeRule) Check(item *SettlementThreshold) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// SettlementThresholdValidator runs every rule of a settlement threshold.
type SettlementThresholdValidator struct {
	Rules []SettlementThresholdRule
}

func (s *SettlementThresholdValidator) Validate(item *SettlementThreshold) []string {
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

func (s *SettlementThresholdValidator) RequireValid(item *SettlementThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementThresholdValidator) ValidateAll(items []*SettlementThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementThresholdValidator() *SettlementThresholdValidator {
	return &SettlementThresholdValidator{
		Rules: []SettlementThresholdRule{
			&SettlementThresholdPhoneLengthRule{MaxLength: 1000},
			&SettlementThresholdThresholdRangeRule{Min: 8.2, Max: 617.6},
			&SettlementThresholdAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// SettlementThresholdStore keeps settlement thresholds by code.
type SettlementThresholdStore interface {
	Find(code string) (*SettlementThreshold, bool)
	Save(item *SettlementThreshold)
	Remove(code string) bool
	List() []*SettlementThreshold
}

// MemorySettlementThresholdStore keeps records in memory, in the order they were first saved.
type MemorySettlementThresholdStore struct {
	Items map[string]*SettlementThreshold
	Order []string
}

var _ SettlementThresholdStore = (*MemorySettlementThresholdStore)(nil)

func (m *MemorySettlementThresholdStore) Find(code string) (*SettlementThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementThresholdStore) Save(item *SettlementThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementThresholdStore) Remove(code string) bool {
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

func (m *MemorySettlementThresholdStore) List() []*SettlementThreshold {
	out := []*SettlementThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementThresholdStore() SettlementThresholdStore {
	return &MemorySettlementThresholdStore{Items: map[string]*SettlementThreshold{}, Order: []string{}}
}

// CachedSettlementThresholdStore serves reads from a short-lived cache in front of another store.
type CachedSettlementThresholdStore struct {
	Inner  SettlementThresholdStore
	Cache  *cache.TTLCache[*SettlementThreshold]
	Hits   int
	Misses int
}

var _ SettlementThresholdStore = (*CachedSettlementThresholdStore)(nil)

func (c *CachedSettlementThresholdStore) Find(code string) (*SettlementThreshold, bool) {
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

func (c *CachedSettlementThresholdStore) Save(item *SettlementThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementThresholdStore) List() []*SettlementThreshold {
	return c.Inner.List()
}

func NewCachedSettlementThresholdStore(inner SettlementThresholdStore, ttl int, clockValue clock.Clock) SettlementThresholdStore {
	return &CachedSettlementThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementThresholdQuery selects settlement thresholds. Empty fields match all.
type SettlementThresholdQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (s *SettlementThresholdQuery) Matches(item *SettlementThreshold) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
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

func (s *SettlementThresholdQuery) Apply(items []*SettlementThreshold) []*SettlementThreshold {
	matched := collections.Filter(items, func(candidate *SettlementThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementThresholds(store SettlementThresholdStore, query *SettlementThresholdQuery) []*SettlementThreshold {
	return query.Apply(store.List())
}

// SettlementThresholdFactor is one step of the settlement threshold calculation.
type SettlementThresholdFactor interface {
	Describe() string
	Adjust(item *SettlementThreshold, value float64) float64
}

type CapSettlementThresholdAdjuster struct {
	Cap float64
}

var _ SettlementThresholdFactor = (*CapSettlementThresholdAdjuster)(nil)

func (c *CapSettlementThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementThresholdAdjuster) Adjust(item *SettlementThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSettlementThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementThresholdFactor = (*TieredSettlementThresholdAdjuster)(nil)

func (tsta *TieredSettlementThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsta.Bounds))
}

func (tsta *TieredSettlementThresholdAdjuster) Adjust(item *SettlementThreshold, value float64) float64 {
	for index := range len(tsta.Bounds) {
		if value <= tsta.Bounds[index] && index < len(tsta.Rates) {
			return value * tsta.Rates[index]
		}
	}
	return value
}

type SettlementThresholdVersionOffsetAdjuster struct {
	Weight float64
}

var _ SettlementThresholdFactor = (*SettlementThresholdVersionOffsetAdjuster)(nil)

func (s *SettlementThresholdVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", s.Weight)
}

func (s *SettlementThresholdVersionOffsetAdjuster) Adjust(item *SettlementThreshold, value float64) float64 {
	return value + float64(item.Version)*s.Weight
}

// SettlementThresholdEngine runs the settlement threshold steps in order and keeps a trace of each.
type SettlementThresholdEngine struct {
	Steps   []SettlementThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementThresholdEngine) Run(item *SettlementThreshold) float64 {
	current := item.ProjectedExposure()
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

func (s *SettlementThresholdEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementThresholdEngine) EvaluateAll(items []*SettlementThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSettlementThresholdEngine() *SettlementThresholdEngine {
	return &SettlementThresholdEngine{
		Steps: []SettlementThresholdFactor{
			&CapSettlementThresholdAdjuster{Cap: 19969.0},
			&TieredSettlementThresholdAdjuster{Bounds: []float64{4967.0, 9877.0}, Rates: []float64{1.0, 1.11}},
			&SettlementThresholdVersionOffsetAdjuster{Weight: 0.38},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 32083.3,
	}
}

// SettlementThresholdView how screens and exports show a settlement threshold.
type SettlementThresholdView struct {
	Code             string
	Name             string
	ThresholdText    string
	Score            string
	Version          string
	Phone            string
	RateText         string
	DiscountRateText string
	Weight           string
	StatusLabel      string
}

func ToSettlementThresholdView(item *SettlementThreshold) *SettlementThresholdView {
	return &SettlementThresholdView{
		Code:             item.Code,
		Name:             item.Name,
		ThresholdText:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		Version:          strconv.Itoa(item.Version),
		Phone:            item.Phone,
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Weight:           strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementThresholdViews(items []*SettlementThreshold) []*SettlementThresholdView {
	views := []*SettlementThresholdView{}
	for _, item := range items {
		views = append(views, ToSettlementThresholdView(item))
	}
	return views
}

func SumSettlementThresholdView(view *SettlementThresholdView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedThreshold + parsedScore + float64(parsedVersion), nil
}

// SettlementThresholdReport totals of settlement thresholds by name.
type SettlementThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementThresholdReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSettlementThresholdReport(title string, items []*SettlementThreshold, clockValue clock.Clock) *SettlementThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &SettlementThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SettlementThresholdService moves settlement thresholds through their life cycle and keeps a journal of what
// it did.
type SettlementThresholdService struct {
	Store     SettlementThresholdStore
	Validator *SettlementThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementThresholdEngine
}

func (s *SettlementThresholdService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementThresholdService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement threshold %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *SettlementThresholdService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement threshold %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *SettlementThresholdService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement threshold %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementThresholdService) Scan(cutoff int) int {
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

func NewSettlementThresholdService(store SettlementThresholdStore, clockValue clock.Clock) *SettlementThresholdService {
	return &SettlementThresholdService{
		Store:     store,
		Validator: DefaultSettlementThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementThresholdEngine(),
	}
}

func SettlementThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func SettlementThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func SettlementThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSettlementThresholdCode puts a settlement threshold code in its canonical ST- form.
func NormalizeSettlementThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}
