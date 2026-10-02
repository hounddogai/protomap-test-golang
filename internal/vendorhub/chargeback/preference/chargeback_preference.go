// Package preference holds the chargeback preference records of vendorhub's chargeback work, and the rules,
// stores, and calculations around them.
package preference

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackPreferenceStatus where a chargeback preference is in its life cycle.
type ChargebackPreferenceStatus string

const (
	ChargebackPreferenceStatusProposed  ChargebackPreferenceStatus = "proposed"
	ChargebackPreferenceStatusApproved  ChargebackPreferenceStatus = "approved"
	ChargebackPreferenceStatusRejected  ChargebackPreferenceStatus = "rejected"
	ChargebackPreferenceStatusWithdrawn ChargebackPreferenceStatus = "withdrawn"
)

// ChargebackPreference is a chargeback preference as the chargeback team keeps it.
type ChargebackPreference struct {
	Code        string
	Label       string
	Description string
	Ratio       float64
	StartsAt    int
	EndsAt      int
	ExpiresAt   int
	SKU         string
	Name        string
	Margin      float64
	Status      ChargebackPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackPreference) IsTerminal() bool {
	switch c.Status {
	case ChargebackPreferenceStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackPreference) CanMoveTo(next ChargebackPreferenceStatus) bool {
	switch c.Status {
	case ChargebackPreferenceStatusProposed:
		return next == ChargebackPreferenceStatusApproved || next == ChargebackPreferenceStatusWithdrawn
	case ChargebackPreferenceStatusApproved:
		switch next {
		case ChargebackPreferenceStatusRejected:
			return true
		}
		return false
	case ChargebackPreferenceStatusRejected:
		switch next {
		case ChargebackPreferenceStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackPreference) MoveTo(next ChargebackPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackPreference) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChargebackPreference) EffectiveTotal() float64 {
	return math.Round(c.Margin*float64(c.StartsAt)*100) / 100
}

func (c *ChargebackPreference) Copy() *ChargebackPreference {
	return &ChargebackPreference{
		Code:        c.Code,
		Label:       c.Label,
		Description: c.Description,
		Ratio:       c.Ratio,
		StartsAt:    c.StartsAt,
		EndsAt:      c.EndsAt,
		ExpiresAt:   c.ExpiresAt,
		SKU:         c.SKU,
		Name:        c.Name,
		Margin:      c.Margin,
		Status:      c.Status,
	}
}

func (c *ChargebackPreference) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackPreference starts a chargeback preference in status proposed.
func NewChargebackPreference(code string, label string) *ChargebackPreference {
	return &ChargebackPreference{
		Code:        code,
		Label:       label,
		Description: "",
		Ratio:       0.0,
		StartsAt:    0,
		EndsAt:      0,
		ExpiresAt:   0,
		SKU:         "",
		Name:        "",
		Margin:      0.0,
		Status:      ChargebackPreferenceStatusProposed,
	}
}

// ChargebackPreferenceRule is a rule a chargeback preference must pass. Check returns its problems, or none.
type ChargebackPreferenceRule interface {
	Check(item *ChargebackPreference) []string
}

type ChargebackPreferenceEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ChargebackPreferenceRule = (*ChargebackPreferenceEndsAtRangeRule)(nil)

func (c *ChargebackPreferenceEndsAtRangeRule) Check(item *ChargebackPreference) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackPreferenceDescriptionLengthRule struct {
	MaxLength int
}

var _ ChargebackPreferenceRule = (*ChargebackPreferenceDescriptionLengthRule)(nil)

func (c *ChargebackPreferenceDescriptionLengthRule) Check(item *ChargebackPreference) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackPreferenceRequiredDescriptionRule struct {
	Message string
}

var _ ChargebackPreferenceRule = (*ChargebackPreferenceRequiredDescriptionRule)(nil)

func (c *ChargebackPreferenceRequiredDescriptionRule) Check(item *ChargebackPreference) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackPreferenceValidator runs every rule of a chargeback preference.
type ChargebackPreferenceValidator struct {
	Rules []ChargebackPreferenceRule
}

func (c *ChargebackPreferenceValidator) Validate(item *ChargebackPreference) []string {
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

func (c *ChargebackPreferenceValidator) RequireValid(item *ChargebackPreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackPreferenceValidator) ValidateAll(items []*ChargebackPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackPreferenceValidator() *ChargebackPreferenceValidator {
	return &ChargebackPreferenceValidator{
		Rules: []ChargebackPreferenceRule{
			&ChargebackPreferenceEndsAtRangeRule{Min: 80, Max: 86400},
			&ChargebackPreferenceDescriptionLengthRule{MaxLength: 64},
			&ChargebackPreferenceRequiredDescriptionRule{Message: "chargeback preference needs a value"},
		},
	}
}

// ChargebackPreferenceStore keeps chargeback preferences by code.
type ChargebackPreferenceStore interface {
	Find(code string) (*ChargebackPreference, bool)
	Save(item *ChargebackPreference)
	Remove(code string) bool
	List() []*ChargebackPreference
}

// MemoryChargebackPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryChargebackPreferenceStore struct {
	Items map[string]*ChargebackPreference
	Order []string
}

var _ ChargebackPreferenceStore = (*MemoryChargebackPreferenceStore)(nil)

func (m *MemoryChargebackPreferenceStore) Find(code string) (*ChargebackPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackPreferenceStore) Save(item *ChargebackPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackPreferenceStore) Remove(code string) bool {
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

func (m *MemoryChargebackPreferenceStore) List() []*ChargebackPreference {
	out := []*ChargebackPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackPreferenceStore() ChargebackPreferenceStore {
	return &MemoryChargebackPreferenceStore{Items: map[string]*ChargebackPreference{}, Order: []string{}}
}

// CachedChargebackPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedChargebackPreferenceStore struct {
	Inner  ChargebackPreferenceStore
	Cache  *cache.TTLCache[*ChargebackPreference]
	Hits   int
	Misses int
}

var _ ChargebackPreferenceStore = (*CachedChargebackPreferenceStore)(nil)

func (c *CachedChargebackPreferenceStore) Find(code string) (*ChargebackPreference, bool) {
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

func (c *CachedChargebackPreferenceStore) Save(item *ChargebackPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackPreferenceStore) List() []*ChargebackPreference {
	return c.Inner.List()
}

func NewCachedChargebackPreferenceStore(inner ChargebackPreferenceStore, ttl int, clockValue clock.Clock) ChargebackPreferenceStore {
	return &CachedChargebackPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackPreferenceQuery selects chargeback preferences. Empty fields match all.
type ChargebackPreferenceQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *ChargebackPreferenceQuery) Matches(item *ChargebackPreference) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackPreferenceQuery) Apply(items []*ChargebackPreference) []*ChargebackPreference {
	matched := collections.Filter(items, func(candidate *ChargebackPreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackPreferences(store ChargebackPreferenceStore, query *ChargebackPreferenceQuery) []*ChargebackPreference {
	return query.Apply(store.List())
}

// ChargebackPreferenceModifier is one step of the chargeback preference calculation.
type ChargebackPreferenceModifier interface {
	Describe() string
	Adjust(item *ChargebackPreference, value float64) float64
}

type RoundingChargebackPreferenceAdjuster struct {
	Step float64
}

var _ ChargebackPreferenceModifier = (*RoundingChargebackPreferenceAdjuster)(nil)

func (r *RoundingChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackPreferenceAdjuster) Adjust(item *ChargebackPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelChargebackPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackPreferenceModifier = (*LabelChargebackPreferenceAdjuster)(nil)

func (l *LabelChargebackPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelChargebackPreferenceAdjuster) Adjust(item *ChargebackPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapChargebackPreferenceAdjuster struct {
	Cap float64
}

var _ ChargebackPreferenceModifier = (*CapChargebackPreferenceAdjuster)(nil)

func (c *CapChargebackPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackPreferenceAdjuster) Adjust(item *ChargebackPreference, value float64) float64 {
	return min(value, c.Cap)
}

// ChargebackPreferenceEngine runs the chargeback preference steps in order and keeps a trace of each.
type ChargebackPreferenceEngine struct {
	Steps   []ChargebackPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackPreferenceEngine) Compute(item *ChargebackPreference) float64 {
	current := item.EffectiveTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackPreferenceEngine) EvaluateAll(items []*ChargebackPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackPreferenceEngine() *ChargebackPreferenceEngine {
	return &ChargebackPreferenceEngine{
		Steps: []ChargebackPreferenceModifier{
			&RoundingChargebackPreferenceAdjuster{Step: 0.25},
			&LabelChargebackPreferenceAdjuster{Factors: map[string]float64{"south": 1.33, "east": 0.92}},
			&CapChargebackPreferenceAdjuster{Cap: 10363.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 36732.1,
	}
}

// ChargebackPreferenceReport totals of chargeback preferences by label.
type ChargebackPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackPreferenceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackPreferenceReport(title string, items []*ChargebackPreference, clockValue clock.Clock) *ChargebackPreferenceReport {
	groups := collections.GroupBy(items, func(entry *ChargebackPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackPreference) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackPreferenceService moves chargeback preferences through their life cycle and keeps a journal of
// what it did.
type ChargebackPreferenceService struct {
	Store     ChargebackPreferenceStore
	Validator *ChargebackPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackPreferenceEngine
}

func (c *ChargebackPreferenceService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackPreferenceService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback preference %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackPreferenceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *ChargebackPreferenceService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback preference %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackPreferenceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *ChargebackPreferenceService) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback preference %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackPreferenceService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewChargebackPreferenceService(store ChargebackPreferenceStore, clockValue clock.Clock) *ChargebackPreferenceService {
	return &ChargebackPreferenceService{
		Store:     store,
		Validator: DefaultChargebackPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackPreferenceEngine(),
	}
}

// ProbeChargebackPreference runs the default retry policy against a probe that succeeds late.
func ProbeChargebackPreference() int {
	policy := retry.DefaultPolicy("chargeback-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ChargebackPreferenceBudgetFit counts how many amounts fit in a budget of 89599.0, in order.
func ChargebackPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89599.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyChargebackPreference names the band a chargeback preference score falls in.
func ClassifyChargebackPreference(score float64) string {
	if score < 40.7 {
		return "low"
	}
	if score < 51.2 {
		return "elevated"
	}
	return "ok"
}
