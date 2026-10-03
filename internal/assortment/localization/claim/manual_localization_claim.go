// Package claim holds the manual localization claim records of assortment's localization work, and the rules,
// stores, and calculations around them.
package claim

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

// ManualLocalizationClaimStatus where a manual localization claim is in its life cycle.
type ManualLocalizationClaimStatus string

const (
	ManualLocalizationClaimStatusRequested ManualLocalizationClaimStatus = "requested"
	ManualLocalizationClaimStatusGranted   ManualLocalizationClaimStatus = "granted"
	ManualLocalizationClaimStatusRevoked   ManualLocalizationClaimStatus = "revoked"
	ManualLocalizationClaimStatusExpired   ManualLocalizationClaimStatus = "expired"
)

// ManualLocalizationClaim is a manual localization claim. Its code is unique within a tenant.
type ManualLocalizationClaim struct {
	Code        string
	Label       string
	WindowDays  int
	ExternalRef string
	Minimum     float64
	Tags        []string
	Unit        string
	Sequence    int
	Country     string
	TaxCode     string
	VendorID    string
	Status      ManualLocalizationClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualLocalizationClaim) IsTerminal() bool {
	switch m.Status {
	case ManualLocalizationClaimStatusExpired:
		return true
	}
	return false
}

func (m *ManualLocalizationClaim) CanMoveTo(next ManualLocalizationClaimStatus) bool {
	switch m.Status {
	case ManualLocalizationClaimStatusRequested:
		return next == ManualLocalizationClaimStatusGranted || next == ManualLocalizationClaimStatusExpired
	case ManualLocalizationClaimStatusGranted:
		return next == ManualLocalizationClaimStatusRevoked
	case ManualLocalizationClaimStatusRevoked:
		return next == ManualLocalizationClaimStatusExpired
	}
	return false
}

func (m *ManualLocalizationClaim) MoveTo(next ManualLocalizationClaimStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual localization claim %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualLocalizationClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual localization claim", m.Code)
}

func (m *ManualLocalizationClaim) HasTag(tag string) bool {
	for _, candidate := range m.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (m *ManualLocalizationClaim) WeightedTotal() float64 {
	return math.Round(float64(m.Sequence)*m.Minimum*100) / 100
}

func (m *ManualLocalizationClaim) Copy() *ManualLocalizationClaim {
	return &ManualLocalizationClaim{
		Code:        m.Code,
		Label:       m.Label,
		WindowDays:  m.WindowDays,
		ExternalRef: m.ExternalRef,
		Minimum:     m.Minimum,
		Tags:        m.Tags,
		Unit:        m.Unit,
		Sequence:    m.Sequence,
		Country:     m.Country,
		TaxCode:     m.TaxCode,
		VendorID:    m.VendorID,
		Status:      m.Status,
	}
}

func (m *ManualLocalizationClaim) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewManualLocalizationClaim starts a manual localization claim in status requested.
func NewManualLocalizationClaim(code string, label string) *ManualLocalizationClaim {
	return &ManualLocalizationClaim{
		Code:        code,
		Label:       label,
		WindowDays:  0,
		ExternalRef: "",
		Minimum:     0.0,
		Tags:        []string{},
		Unit:        "",
		Sequence:    0,
		Country:     "",
		TaxCode:     "",
		VendorID:    "",
		Status:      ManualLocalizationClaimStatusRequested,
	}
}

// ManualLocalizationClaimRule is a rule a manual localization claim must pass. Check returns its problems, or
// none.
type ManualLocalizationClaimRule interface {
	Check(item *ManualLocalizationClaim) []string
}

type ManualLocalizationClaimRequiredExternalRefRule struct {
	Message string
}

var _ ManualLocalizationClaimRule = (*ManualLocalizationClaimRequiredExternalRefRule)(nil)

func (m *ManualLocalizationClaimRequiredExternalRefRule) Check(item *ManualLocalizationClaim) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualLocalizationClaimAllowedCountryRule struct {
	Allowed []string
}

var _ ManualLocalizationClaimRule = (*ManualLocalizationClaimAllowedCountryRule)(nil)

func (m *ManualLocalizationClaimAllowedCountryRule) Check(item *ManualLocalizationClaim) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is out of range", item.Country)}
	}
	return []string{}
}

type ManualLocalizationClaimRequiredLabelRule struct {
	Message string
}

var _ ManualLocalizationClaimRule = (*ManualLocalizationClaimRequiredLabelRule)(nil)

func (m *ManualLocalizationClaimRequiredLabelRule) Check(item *ManualLocalizationClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualLocalizationClaimValidator runs every rule of a manual localization claim.
type ManualLocalizationClaimValidator struct {
	Rules []ManualLocalizationClaimRule
}

func (m *ManualLocalizationClaimValidator) Validate(item *ManualLocalizationClaim) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualLocalizationClaimValidator) RequireValid(item *ManualLocalizationClaim) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualLocalizationClaimValidator) ValidateAll(items []*ManualLocalizationClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualLocalizationClaimValidator() *ManualLocalizationClaimValidator {
	return &ManualLocalizationClaimValidator{
		Rules: []ManualLocalizationClaimRule{
			&ManualLocalizationClaimRequiredExternalRefRule{Message: "manual localization claim needs a value"},
			&ManualLocalizationClaimAllowedCountryRule{Allowed: []string{"pending", "tiered"}},
			&ManualLocalizationClaimRequiredLabelRule{Message: "manual localization claim needs this field"},
		},
	}
}

// ManualLocalizationClaimStore keeps manual localization claims by code.
type ManualLocalizationClaimStore interface {
	Find(code string) (*ManualLocalizationClaim, bool)
	Save(item *ManualLocalizationClaim)
	Remove(code string) bool
	List() []*ManualLocalizationClaim
}

// MemoryManualLocalizationClaimStore keeps records in memory, in the order they were first saved.
type MemoryManualLocalizationClaimStore struct {
	Items map[string]*ManualLocalizationClaim
	Order []string
}

var _ ManualLocalizationClaimStore = (*MemoryManualLocalizationClaimStore)(nil)

func (m *MemoryManualLocalizationClaimStore) Find(code string) (*ManualLocalizationClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualLocalizationClaimStore) Save(item *ManualLocalizationClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualLocalizationClaimStore) Remove(code string) bool {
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

func (m *MemoryManualLocalizationClaimStore) List() []*ManualLocalizationClaim {
	out := []*ManualLocalizationClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualLocalizationClaimStore() ManualLocalizationClaimStore {
	return &MemoryManualLocalizationClaimStore{Items: map[string]*ManualLocalizationClaim{}, Order: []string{}}
}

// CachedManualLocalizationClaimStore serves reads from a short-lived cache in front of another store.
type CachedManualLocalizationClaimStore struct {
	Inner  ManualLocalizationClaimStore
	Cache  *cache.TTLCache[*ManualLocalizationClaim]
	Hits   int
	Misses int
}

var _ ManualLocalizationClaimStore = (*CachedManualLocalizationClaimStore)(nil)

func (c *CachedManualLocalizationClaimStore) Find(code string) (*ManualLocalizationClaim, bool) {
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

func (c *CachedManualLocalizationClaimStore) Save(item *ManualLocalizationClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualLocalizationClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualLocalizationClaimStore) List() []*ManualLocalizationClaim {
	return c.Inner.List()
}

func NewCachedManualLocalizationClaimStore(inner ManualLocalizationClaimStore, ttl int, clockValue clock.Clock) ManualLocalizationClaimStore {
	return &CachedManualLocalizationClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualLocalizationClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualLocalizationClaimQuery selects manual localization claims. Empty fields match all.
type ManualLocalizationClaimQuery struct {
	Unit        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (m *ManualLocalizationClaimQuery) Matches(item *ManualLocalizationClaim) bool {
	if m.Unit != "" && text.Normalize(item.Unit) != text.Normalize(m.Unit) {
		return false
	}
	if item.Sequence < m.MinSequence {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualLocalizationClaimQuery) Apply(items []*ManualLocalizationClaim) []*ManualLocalizationClaim {
	matched := collections.Filter(items, func(candidate *ManualLocalizationClaim) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualLocalizationClaims(store ManualLocalizationClaimStore, query *ManualLocalizationClaimQuery) []*ManualLocalizationClaim {
	return query.Apply(store.List())
}

// ManualLocalizationClaimStep is one step of the manual localization claim calculation.
type ManualLocalizationClaimStep interface {
	Describe() string
	Adjust(item *ManualLocalizationClaim, value float64) float64
}

type PercentManualLocalizationClaimAdjuster struct {
	Percent float64
}

var _ ManualLocalizationClaimStep = (*PercentManualLocalizationClaimAdjuster)(nil)

func (p *PercentManualLocalizationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualLocalizationClaimAdjuster) Adjust(item *ManualLocalizationClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumManualLocalizationClaimAdjuster struct {
	Minimum float64
}

var _ ManualLocalizationClaimStep = (*MinimumManualLocalizationClaimAdjuster)(nil)

func (m *MinimumManualLocalizationClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualLocalizationClaimAdjuster) Adjust(item *ManualLocalizationClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ManualLocalizationClaimWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ ManualLocalizationClaimStep = (*ManualLocalizationClaimWindowDaysOffsetAdjuster)(nil)

func (m *ManualLocalizationClaimWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", m.Weight)
}

func (m *ManualLocalizationClaimWindowDaysOffsetAdjuster) Adjust(item *ManualLocalizationClaim, value float64) float64 {
	return value + float64(item.WindowDays)*m.Weight
}

type TieredManualLocalizationClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualLocalizationClaimStep = (*TieredManualLocalizationClaimAdjuster)(nil)

func (tmlca *TieredManualLocalizationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmlca.Bounds))
}

func (tmlca *TieredManualLocalizationClaimAdjuster) Adjust(item *ManualLocalizationClaim, value float64) float64 {
	for index := range len(tmlca.Bounds) {
		if value <= tmlca.Bounds[index] && index < len(tmlca.Rates) {
			return value * tmlca.Rates[index]
		}
	}
	return value
}

// ManualLocalizationClaimEngine runs the manual localization claim steps in order and keeps a trace of each.
type ManualLocalizationClaimEngine struct {
	Steps   []ManualLocalizationClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualLocalizationClaimEngine) Compute(item *ManualLocalizationClaim) float64 {
	current := item.WeightedTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualLocalizationClaimEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualLocalizationClaimEngine) EvaluateAll(items []*ManualLocalizationClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualLocalizationClaimEngine() *ManualLocalizationClaimEngine {
	return &ManualLocalizationClaimEngine{
		Steps: []ManualLocalizationClaimStep{
			&PercentManualLocalizationClaimAdjuster{Percent: -14.9},
			&MinimumManualLocalizationClaimAdjuster{Minimum: 5.9},
			&ManualLocalizationClaimWindowDaysOffsetAdjuster{Weight: 0.85},
			&TieredManualLocalizationClaimAdjuster{
				Bounds: []float64{1430.0, 2329.0},
				Rates:  []float64{0.86, 1.01},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 86901.3,
	}
}

// ManualLocalizationClaimReport totals of manual localization claims by unit.
type ManualLocalizationClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualLocalizationClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualLocalizationClaimReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualLocalizationClaimReport(title string, items []*ManualLocalizationClaim, clockValue clock.Clock) *ManualLocalizationClaimReport {
	groups := collections.GroupBy(items, func(entry *ManualLocalizationClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualLocalizationClaim) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualLocalizationClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualLocalizationClaimWorkflow moves manual localization claims through their life cycle and keeps a
// journal of what it did.
type ManualLocalizationClaimWorkflow struct {
	Store     ManualLocalizationClaimStore
	Validator *ManualLocalizationClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualLocalizationClaimEngine
}

func (m *ManualLocalizationClaimWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualLocalizationClaimWorkflow) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual localization claim %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualLocalizationClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (m *ManualLocalizationClaimWorkflow) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual localization claim %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualLocalizationClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (m *ManualLocalizationClaimWorkflow) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual localization claim %v not found", code)
	}
	result := m.Engine.Compute(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualLocalizationClaimWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualLocalizationClaimWorkflow(store ManualLocalizationClaimStore, clockValue clock.Clock) *ManualLocalizationClaimWorkflow {
	return &ManualLocalizationClaimWorkflow{
		Store:     store,
		Validator: DefaultManualLocalizationClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualLocalizationClaimEngine(),
	}
}

func ManualLocalizationClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ManualLocalizationClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
