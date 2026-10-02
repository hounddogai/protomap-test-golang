// Package mapping holds the cohort mapping records of insights's cohort work, and the rules, stores, and
// calculations around them.
package mapping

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

// CohortMappingStatus where a cohort mapping is in its life cycle.
type CohortMappingStatus string

const (
	CohortMappingStatusPlanned    CohortMappingStatus = "planned"
	CohortMappingStatusScheduled  CohortMappingStatus = "scheduled"
	CohortMappingStatusInProgress CohortMappingStatus = "in_progress"
	CohortMappingStatusCompleted  CohortMappingStatus = "completed"
	CohortMappingStatusCancelled  CohortMappingStatus = "cancelled"
)

// CohortMapping is a cohort mapping. Its code is unique within a tenant.
type CohortMapping struct {
	Code         string
	Title        string
	Amount       float64
	Archived     bool
	PackSize     int
	Ceiling      float64
	ReorderPoint int
	Status       CohortMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortMapping) IsTerminal() bool {
	switch c.Status {
	case CohortMappingStatusCancelled:
		return true
	}
	return false
}

func (c *CohortMapping) CanMoveTo(next CohortMappingStatus) bool {
	switch c.Status {
	case CohortMappingStatusPlanned:
		return next == CohortMappingStatusInProgress
	case CohortMappingStatusScheduled:
		return next == CohortMappingStatusCompleted
	case CohortMappingStatusInProgress:
		switch next {
		case CohortMappingStatusCompleted, CohortMappingStatusCancelled:
			return true
		}
		return false
	case CohortMappingStatusCompleted:
		return next == CohortMappingStatusCancelled
	}
	return false
}

func (c *CohortMapping) MoveTo(next CohortMappingStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort mapping %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortMapping) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CohortMapping) AdjustedExposure() float64 {
	return math.Round((float64(c.ReorderPoint)-c.Amount)*100) / 100
}

func (c *CohortMapping) Copy() *CohortMapping {
	return &CohortMapping{
		Code:         c.Code,
		Title:        c.Title,
		Amount:       c.Amount,
		Archived:     c.Archived,
		PackSize:     c.PackSize,
		Ceiling:      c.Ceiling,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *CohortMapping) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCohortMapping starts a cohort mapping in status planned.
func NewCohortMapping(code string, title string) *CohortMapping {
	return &CohortMapping{
		Code:         code,
		Title:        title,
		Amount:       0.0,
		Archived:     false,
		PackSize:     0,
		Ceiling:      0.0,
		ReorderPoint: 0,
		Status:       CohortMappingStatusPlanned,
	}
}

// CohortMappingRule is a rule a cohort mapping must pass. Check returns its problems, or none.
type CohortMappingRule interface {
	Check(item *CohortMapping) []string
}

type CohortMappingAllowedCodeRule struct {
	Allowed []string
}

var _ CohortMappingRule = (*CohortMappingAllowedCodeRule)(nil)

func (c *CohortMappingAllowedCodeRule) Check(item *CohortMapping) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type CohortMappingCodeLengthRule struct {
	MaxLength int
}

var _ CohortMappingRule = (*CohortMappingCodeLengthRule)(nil)

func (c *CohortMappingCodeLengthRule) Check(item *CohortMapping) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortMappingCodePrefixRule struct {
	Prefix string
}

var _ CohortMappingRule = (*CohortMappingCodePrefixRule)(nil)

func (c *CohortMappingCodePrefixRule) Check(item *CohortMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortMappingCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ CohortMappingRule = (*CohortMappingCeilingRangeRule)(nil)

func (c *CohortMappingCeilingRangeRule) Check(item *CohortMapping) []string {
	value := item.Ceiling
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, c.Max))
	}
	return problems
}

type CohortMappingPackSizeRangeRule struct {
	Min int
	Max int
}

var _ CohortMappingRule = (*CohortMappingPackSizeRangeRule)(nil)

func (c *CohortMappingPackSizeRangeRule) Check(item *CohortMapping) []string {
	value := item.PackSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, c.Max))
	}
	return problems
}

type CohortMappingArchivedGuardRule struct {
	Limit float64
}

var _ CohortMappingRule = (*CohortMappingArchivedGuardRule)(nil)

func (c *CohortMappingArchivedGuardRule) Check(item *CohortMapping) []string {
	if item.Archived && item.Amount > c.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while archived", item.Amount, c.Limit)}
	}
	return []string{}
}

// CohortMappingValidator runs every rule of a cohort mapping.
type CohortMappingValidator struct {
	Rules []CohortMappingRule
}

func (c *CohortMappingValidator) Validate(item *CohortMapping) []string {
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

func (c *CohortMappingValidator) RequireValid(item *CohortMapping) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortMappingValidator) ValidateAll(items []*CohortMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortMappingValidator() *CohortMappingValidator {
	return &CohortMappingValidator{
		Rules: []CohortMappingRule{
			&CohortMappingAllowedCodeRule{Allowed: []string{"fallback", "batched", "pending"}},
			&CohortMappingCodeLengthRule{MaxLength: 86400},
			&CohortMappingCodePrefixRule{Prefix: "Q"},
			&CohortMappingCeilingRangeRule{Min: 9.7, Max: 4877.1},
			&CohortMappingPackSizeRangeRule{Min: 120, Max: 3600},
			&CohortMappingArchivedGuardRule{Limit: 4.2},
		},
	}
}

// CohortMappingStore keeps cohort mappings by code.
type CohortMappingStore interface {
	Find(code string) (*CohortMapping, bool)
	Save(item *CohortMapping)
	Remove(code string) bool
	List() []*CohortMapping
}

// MemoryCohortMappingStore keeps records in memory, in the order they were first saved.
type MemoryCohortMappingStore struct {
	Items map[string]*CohortMapping
	Order []string
}

var _ CohortMappingStore = (*MemoryCohortMappingStore)(nil)

func (m *MemoryCohortMappingStore) Find(code string) (*CohortMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortMappingStore) Save(item *CohortMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortMappingStore) Remove(code string) bool {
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

func (m *MemoryCohortMappingStore) List() []*CohortMapping {
	out := []*CohortMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortMappingStore() CohortMappingStore {
	return &MemoryCohortMappingStore{Items: map[string]*CohortMapping{}, Order: []string{}}
}

// CachedCohortMappingStore serves reads from a short-lived cache in front of another store.
type CachedCohortMappingStore struct {
	Inner  CohortMappingStore
	Cache  *cache.TTLCache[*CohortMapping]
	Hits   int
	Misses int
}

var _ CohortMappingStore = (*CachedCohortMappingStore)(nil)

func (c *CachedCohortMappingStore) Find(code string) (*CohortMapping, bool) {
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

func (c *CachedCohortMappingStore) Save(item *CohortMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortMappingStore) List() []*CohortMapping {
	return c.Inner.List()
}

func NewCachedCohortMappingStore(inner CohortMappingStore, ttl int, clockValue clock.Clock) CohortMappingStore {
	return &CachedCohortMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortMappingQuery selects cohort mappings. Empty fields match all.
type CohortMappingQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CohortMappingQuery) Matches(item *CohortMapping) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortMappingQuery) Apply(items []*CohortMapping) []*CohortMapping {
	matched := collections.Filter(items, func(candidate *CohortMapping) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortMappings(store CohortMappingStore, query *CohortMappingQuery) []*CohortMapping {
	return query.Apply(store.List())
}

// CohortMappingModifier is one step of the cohort mapping calculation.
type CohortMappingModifier interface {
	Describe() string
	Adjust(item *CohortMapping, value float64) float64
}

type FlaggedCohortMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortMappingModifier = (*FlaggedCohortMappingAdjuster)(nil)

func (f *FlaggedCohortMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortMappingAdjuster) Adjust(item *CohortMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCohortMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortMappingModifier = (*TieredCohortMappingAdjuster)(nil)

func (tcma *TieredCohortMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredCohortMappingAdjuster) Adjust(item *CohortMapping, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type MinimumCohortMappingAdjuster struct {
	Minimum float64
}

var _ CohortMappingModifier = (*MinimumCohortMappingAdjuster)(nil)

func (m *MinimumCohortMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortMappingAdjuster) Adjust(item *CohortMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCohortMappingAdjuster struct {
	Percent float64
}

var _ CohortMappingModifier = (*PercentCohortMappingAdjuster)(nil)

func (p *PercentCohortMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortMappingAdjuster) Adjust(item *CohortMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCohortMappingAdjuster struct {
	Cap float64
}

var _ CohortMappingModifier = (*CapCohortMappingAdjuster)(nil)

func (c *CapCohortMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortMappingAdjuster) Adjust(item *CohortMapping, value float64) float64 {
	return min(value, c.Cap)
}

// CohortMappingEngine runs the cohort mapping steps in order and keeps a trace of each.
type CohortMappingEngine struct {
	Steps   []CohortMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortMappingEngine) Price(item *CohortMapping) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortMappingEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortMappingEngine) EvaluateAll(items []*CohortMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCohortMappingEngine(flagsValue *flags.Registry) *CohortMappingEngine {
	return &CohortMappingEngine{
		Steps: []CohortMappingModifier{
			&FlaggedCohortMappingAdjuster{Flags: flagsValue, Flag: "cohort-mapping-tiered", Percent: 0.4},
			&TieredCohortMappingAdjuster{
				Bounds: []float64{1518.0, 4594.0, 9557.0},
				Rates:  []float64{0.98, 1.05, 1.0},
			},
			&MinimumCohortMappingAdjuster{Minimum: 12.4},
			&PercentCohortMappingAdjuster{Percent: -15.5},
			&CapCohortMappingAdjuster{Cap: 14993.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 38913.1,
	}
}

// CohortMappingView how screens and exports show a cohort mapping.
type CohortMappingView struct {
	Code             string
	Title            string
	Amount           string
	Archived         string
	PackSize         string
	CeilingText      string
	ReorderPointText string
	StatusLabel      string
}

func ToCohortMappingView(item *CohortMapping) *CohortMappingView {
	return &CohortMappingView{
		Code:             item.Code,
		Title:            item.Title,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Archived:         fmt.Sprintf("%v", item.Archived),
		PackSize:         strconv.Itoa(item.PackSize),
		CeilingText:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCohortMappingViews(items []*CohortMapping) []*CohortMappingView {
	views := []*CohortMappingView{}
	for _, item := range items {
		views = append(views, ToCohortMappingView(item))
	}
	return views
}

func SumCohortMappingView(view *CohortMappingView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedAmount + float64(parsedPackSize) + parsedCeiling, nil
}

// CohortMappingCoordinator moves cohort mappings through their life cycle and keeps a journal of what it did.
type CohortMappingCoordinator struct {
	Store     CohortMappingStore
	Validator *CohortMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortMappingEngine
}

func (c *CohortMappingCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortMappingCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort mapping %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortMappingStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CohortMappingCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort mapping %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortMappingStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CohortMappingCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort mapping %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortMappingCoordinator) Scan(cutoff int) int {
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

func NewCohortMappingCoordinator(store CohortMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortMappingCoordinator {
	return &CohortMappingCoordinator{
		Store:     store,
		Validator: DefaultCohortMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortMappingEngine(flagsValue),
	}
}

func CohortMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCohortMapping names the band a cohort mapping score falls in.
func ClassifyCohortMapping(score float64) string {
	if score < 15.1 {
		return "low"
	}
	if score < 77.5 {
		return "high"
	}
	return "critical"
}

func CohortMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeCohortMappingCode puts a cohort mapping code in its canonical CM- form.
func NormalizeCohortMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}
