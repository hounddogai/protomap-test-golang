// Package preference holds the catalog feed preference records of vendorhub's catalog feed work, and the
// rules, stores, and calculations around them.
package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedPreferenceStatus where a catalog feed preference is in its life cycle.
type CatalogFeedPreferenceStatus string

const (
	CatalogFeedPreferenceStatusDraft     CatalogFeedPreferenceStatus = "draft"
	CatalogFeedPreferenceStatusPending   CatalogFeedPreferenceStatus = "pending"
	CatalogFeedPreferenceStatusActive    CatalogFeedPreferenceStatus = "active"
	CatalogFeedPreferenceStatusSuspended CatalogFeedPreferenceStatus = "suspended"
	CatalogFeedPreferenceStatusClosed    CatalogFeedPreferenceStatus = "closed"
)

// CatalogFeedPreference is the record of a catalog feed preference and its current status.
type CatalogFeedPreference struct {
	Code         string
	Title        string
	Revision     int
	Timezone     string
	Reviewer     string
	ReorderPoint int
	Margin       float64
	LeadTimeDays int
	Weight       float64
	Visible      bool
	DiscountRate float64
	Status       CatalogFeedPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedPreference) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedPreferenceStatusClosed:
		return true
	}
	return false
}

func (c *CatalogFeedPreference) CanMoveTo(next CatalogFeedPreferenceStatus) bool {
	switch c.Status {
	case CatalogFeedPreferenceStatusDraft:
		return next == CatalogFeedPreferenceStatusActive || next == CatalogFeedPreferenceStatusSuspended
	case CatalogFeedPreferenceStatusPending:
		switch next {
		case CatalogFeedPreferenceStatusSuspended, CatalogFeedPreferenceStatusClosed:
			return true
		}
		return false
	case CatalogFeedPreferenceStatusActive:
		return next == CatalogFeedPreferenceStatusSuspended || next == CatalogFeedPreferenceStatusClosed
	case CatalogFeedPreferenceStatusSuspended:
		return next == CatalogFeedPreferenceStatusClosed
	}
	return false
}

func (c *CatalogFeedPreference) MoveTo(next CatalogFeedPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CatalogFeedPreference) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CatalogFeedPreference) EffectiveLoad() float64 {
	return math.Round((c.DiscountRate-float64(c.ReorderPoint))*100) / 100
}

func (c *CatalogFeedPreference) Copy() *CatalogFeedPreference {
	return &CatalogFeedPreference{
		Code:         c.Code,
		Title:        c.Title,
		Revision:     c.Revision,
		Timezone:     c.Timezone,
		Reviewer:     c.Reviewer,
		ReorderPoint: c.ReorderPoint,
		Margin:       c.Margin,
		LeadTimeDays: c.LeadTimeDays,
		Weight:       c.Weight,
		Visible:      c.Visible,
		DiscountRate: c.DiscountRate,
		Status:       c.Status,
	}
}

func (c *CatalogFeedPreference) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedPreference starts a catalog feed preference in status draft.
func NewCatalogFeedPreference(code string, title string) *CatalogFeedPreference {
	return &CatalogFeedPreference{
		Code:         code,
		Title:        title,
		Revision:     0,
		Timezone:     "",
		Reviewer:     "",
		ReorderPoint: 0,
		Margin:       0.0,
		LeadTimeDays: 0,
		Weight:       0.0,
		Visible:      false,
		DiscountRate: 0.0,
		Status:       CatalogFeedPreferenceStatusDraft,
	}
}

// CatalogFeedPreferenceRule is a rule a catalog feed preference must pass. Check returns its problems, or
// none.
type CatalogFeedPreferenceRule interface {
	Check(item *CatalogFeedPreference) []string
}

type CatalogFeedPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedPreferenceRule = (*CatalogFeedPreferenceCodeLengthRule)(nil)

func (c *CatalogFeedPreferenceCodeLengthRule) Check(item *CatalogFeedPreference) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedPreferenceCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedPreferenceRule = (*CatalogFeedPreferenceCodePrefixRule)(nil)

func (c *CatalogFeedPreferenceCodePrefixRule) Check(item *CatalogFeedPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ CatalogFeedPreferenceRule = (*CatalogFeedPreferenceTitleLengthRule)(nil)

func (c *CatalogFeedPreferenceTitleLengthRule) Check(item *CatalogFeedPreference) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedPreferenceReorderPointRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedPreferenceRule = (*CatalogFeedPreferenceReorderPointRangeRule)(nil)

func (c *CatalogFeedPreferenceReorderPointRangeRule) Check(item *CatalogFeedPreference) []string {
	value := item.ReorderPoint
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CatalogFeedPreferenceValidator runs every rule of a catalog feed preference.
type CatalogFeedPreferenceValidator struct {
	Rules []CatalogFeedPreferenceRule
}

func (c *CatalogFeedPreferenceValidator) Validate(item *CatalogFeedPreference) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CatalogFeedPreferenceValidator) RequireValid(item *CatalogFeedPreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedPreferenceValidator) ValidateAll(items []*CatalogFeedPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedPreferenceValidator() *CatalogFeedPreferenceValidator {
	return &CatalogFeedPreferenceValidator{
		Rules: []CatalogFeedPreferenceRule{
			&CatalogFeedPreferenceCodeLengthRule{MaxLength: 80},
			&CatalogFeedPreferenceCodePrefixRule{Prefix: "Q"},
			&CatalogFeedPreferenceTitleLengthRule{MaxLength: 16},
			&CatalogFeedPreferenceReorderPointRangeRule{Min: 64, Max: 1000},
		},
	}
}

// CatalogFeedPreferenceStore keeps catalog feed preferences by code.
type CatalogFeedPreferenceStore interface {
	Find(code string) (*CatalogFeedPreference, bool)
	Save(item *CatalogFeedPreference)
	Remove(code string) bool
	List() []*CatalogFeedPreference
}

// MemoryCatalogFeedPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedPreferenceStore struct {
	Items map[string]*CatalogFeedPreference
	Order []string
}

var _ CatalogFeedPreferenceStore = (*MemoryCatalogFeedPreferenceStore)(nil)

func (m *MemoryCatalogFeedPreferenceStore) Find(code string) (*CatalogFeedPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedPreferenceStore) Save(item *CatalogFeedPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedPreferenceStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedPreferenceStore) List() []*CatalogFeedPreference {
	out := []*CatalogFeedPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedPreferenceStore() CatalogFeedPreferenceStore {
	return &MemoryCatalogFeedPreferenceStore{Items: map[string]*CatalogFeedPreference{}, Order: []string{}}
}

// CachedCatalogFeedPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedPreferenceStore struct {
	Inner  CatalogFeedPreferenceStore
	Cache  *cache.TTLCache[*CatalogFeedPreference]
	Hits   int
	Misses int
}

var _ CatalogFeedPreferenceStore = (*CachedCatalogFeedPreferenceStore)(nil)

func (c *CachedCatalogFeedPreferenceStore) Find(code string) (*CatalogFeedPreference, bool) {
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

func (c *CachedCatalogFeedPreferenceStore) Save(item *CatalogFeedPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedPreferenceStore) List() []*CatalogFeedPreference {
	return c.Inner.List()
}

func NewCachedCatalogFeedPreferenceStore(inner CatalogFeedPreferenceStore, ttl int, clockValue clock.Clock) CatalogFeedPreferenceStore {
	return &CachedCatalogFeedPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedPreferenceQuery selects catalog feed preferences. Empty fields match all.
type CatalogFeedPreferenceQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CatalogFeedPreferenceQuery) Matches(item *CatalogFeedPreference) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedPreferenceQuery) Apply(items []*CatalogFeedPreference) []*CatalogFeedPreference {
	matched := collections.Filter(items, func(candidate *CatalogFeedPreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedPreferences(store CatalogFeedPreferenceStore, query *CatalogFeedPreferenceQuery) []*CatalogFeedPreference {
	return query.Apply(store.List())
}

// CatalogFeedPreferenceModifier is one step of the catalog feed preference calculation.
type CatalogFeedPreferenceModifier interface {
	Describe() string
	Adjust(item *CatalogFeedPreference, value float64) float64
}

type CatalogFeedPreferenceMarginOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedPreferenceModifier = (*CatalogFeedPreferenceMarginOffsetAdjuster)(nil)

func (c *CatalogFeedPreferenceMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", c.Weight)
}

func (c *CatalogFeedPreferenceMarginOffsetAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	return value + item.Margin*c.Weight
}

type FlaggedCatalogFeedPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedPreferenceModifier = (*FlaggedCatalogFeedPreferenceAdjuster)(nil)

func (f *FlaggedCatalogFeedPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedPreferenceAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCatalogFeedPreferenceAdjuster struct {
	Minimum float64
}

var _ CatalogFeedPreferenceModifier = (*MinimumCatalogFeedPreferenceAdjuster)(nil)

func (m *MinimumCatalogFeedPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedPreferenceAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleCatalogFeedPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedPreferenceModifier = (*TitleCatalogFeedPreferenceAdjuster)(nil)

func (tcfpa *TitleCatalogFeedPreferenceAdjuster) Describe() string {
	return "by title"
}

func (tcfpa *TitleCatalogFeedPreferenceAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	factor, ok := tcfpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCatalogFeedPreferenceAdjuster struct {
	Cap float64
}

var _ CatalogFeedPreferenceModifier = (*CapCatalogFeedPreferenceAdjuster)(nil)

func (c *CapCatalogFeedPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedPreferenceAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCatalogFeedPreferenceAdjuster struct {
	Step float64
}

var _ CatalogFeedPreferenceModifier = (*RoundingCatalogFeedPreferenceAdjuster)(nil)

func (r *RoundingCatalogFeedPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedPreferenceAdjuster) Adjust(item *CatalogFeedPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CatalogFeedPreferenceEngine runs the catalog feed preference steps in order and keeps a trace of each.
type CatalogFeedPreferenceEngine struct {
	Steps   []CatalogFeedPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedPreferenceEngine) Price(item *CatalogFeedPreference) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedPreferenceEngine) EvaluateAll(items []*CatalogFeedPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedPreferenceEngine(flagsValue *flags.Registry) *CatalogFeedPreferenceEngine {
	return &CatalogFeedPreferenceEngine{
		Steps: []CatalogFeedPreferenceModifier{
			&CatalogFeedPreferenceMarginOffsetAdjuster{Weight: 0.85},
			&FlaggedCatalogFeedPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-preference-manual",
				Percent: -4.7,
			},
			&MinimumCatalogFeedPreferenceAdjuster{Minimum: 42.2},
			&TitleCatalogFeedPreferenceAdjuster{
				Factors: map[string]float64{"east": 0.72, "central": 1.2, "online": 1.29},
			},
			&CapCatalogFeedPreferenceAdjuster{Cap: 25258.0},
			&RoundingCatalogFeedPreferenceAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 30761.2,
	}
}

// CatalogFeedPreferenceManager moves catalog feed preferences through their life cycle and keeps a journal of
// what it did.
type CatalogFeedPreferenceManager struct {
	Store     CatalogFeedPreferenceStore
	Validator *CatalogFeedPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedPreferenceEngine
}

func (c *CatalogFeedPreferenceManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedPreferenceManager) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed preference %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedPreferenceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CatalogFeedPreferenceManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed preference %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedPreferenceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CatalogFeedPreferenceManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed preference %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedPreferenceManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedPreferenceManager(store CatalogFeedPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *CatalogFeedPreferenceManager {
	return &CatalogFeedPreferenceManager{
		Store:     store,
		Validator: DefaultCatalogFeedPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedPreferenceEngine(flagsValue),
	}
}

func MergeCatalogFeedPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CatalogFeedPreferenceBudgetFit counts how many amounts fit in a budget of 31942.0, in order.
func CatalogFeedPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31942.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CatalogFeedPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
