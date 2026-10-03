package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnReservationStatus where a churn reservation is in its life cycle.
type ChurnReservationStatus string

const (
	ChurnReservationStatusOpen     ChurnReservationStatus = "open"
	ChurnReservationStatusInReview ChurnReservationStatus = "in_review"
	ChurnReservationStatusResolved ChurnReservationStatus = "resolved"
	ChurnReservationStatusReopened ChurnReservationStatus = "reopened"
	ChurnReservationStatusArchived ChurnReservationStatus = "archived"
)

// ChurnReservation is one churn reservation, with what the planners need to act on it.
type ChurnReservation struct {
	Code       string
	Name       string
	Quantity   int
	EndsAt     int
	Region     string
	Source     string
	Segment    string
	FloorValue float64
	Maximum    float64
	StoreID    string
	WindowDays int
	Status     ChurnReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnReservation) IsTerminal() bool {
	switch c.Status {
	case ChurnReservationStatusArchived:
		return true
	}
	return false
}

func (c *ChurnReservation) CanMoveTo(next ChurnReservationStatus) bool {
	switch c.Status {
	case ChurnReservationStatusOpen:
		return next == ChurnReservationStatusResolved
	case ChurnReservationStatusInReview:
		switch next {
		case ChurnReservationStatusArchived:
			return true
		}
		return false
	case ChurnReservationStatusResolved:
		switch next {
		case ChurnReservationStatusReopened:
			return true
		}
		return false
	case ChurnReservationStatusReopened:
		return next == ChurnReservationStatusArchived
	}
	return false
}

func (c *ChurnReservation) MoveTo(next ChurnReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnReservation) Label() string {
	return fmt.Sprintf("%v %v", "churn reservation", c.Code)
}

func (c *ChurnReservation) AdjustedTotal() float64 {
	return math.Round((c.FloorValue-float64(c.WindowDays))*100) / 100
}

func (c *ChurnReservation) Copy() *ChurnReservation {
	return &ChurnReservation{
		Code:       c.Code,
		Name:       c.Name,
		Quantity:   c.Quantity,
		EndsAt:     c.EndsAt,
		Region:     c.Region,
		Source:     c.Source,
		Segment:    c.Segment,
		FloorValue: c.FloorValue,
		Maximum:    c.Maximum,
		StoreID:    c.StoreID,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *ChurnReservation) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewChurnReservation starts a churn reservation in status open.
func NewChurnReservation(code string, name string) *ChurnReservation {
	return &ChurnReservation{
		Code:       code,
		Name:       name,
		Quantity:   0,
		EndsAt:     0,
		Region:     "",
		Source:     "",
		Segment:    "",
		FloorValue: 0.0,
		Maximum:    0.0,
		StoreID:    "",
		WindowDays: 0,
		Status:     ChurnReservationStatusOpen,
	}
}

// ChurnReservationRule is a rule a churn reservation must pass. Check returns its problems, or none.
type ChurnReservationRule interface {
	Check(item *ChurnReservation) []string
}

type ChurnReservationCodeLengthRule struct {
	MaxLength int
}

var _ ChurnReservationRule = (*ChurnReservationCodeLengthRule)(nil)

func (c *ChurnReservationCodeLengthRule) Check(item *ChurnReservation) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnReservationCodePrefixRule struct {
	Prefix string
}

var _ ChurnReservationRule = (*ChurnReservationCodePrefixRule)(nil)

func (c *ChurnReservationCodePrefixRule) Check(item *ChurnReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChurnReservationRequiredSourceRule struct {
	Message string
}

var _ ChurnReservationRule = (*ChurnReservationRequiredSourceRule)(nil)

func (c *ChurnReservationRequiredSourceRule) Check(item *ChurnReservation) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnReservationAllowedSegmentRule struct {
	Allowed []string
}

var _ ChurnReservationRule = (*ChurnReservationAllowedSegmentRule)(nil)

func (c *ChurnReservationAllowedSegmentRule) Check(item *ChurnReservation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is duplicated", item.Segment)}
	}
	return []string{}
}

type ChurnReservationRequiredCodeRule struct {
	Message string
}

var _ ChurnReservationRule = (*ChurnReservationRequiredCodeRule)(nil)

func (c *ChurnReservationRequiredCodeRule) Check(item *ChurnReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnReservationValidator runs every rule of a churn reservation.
type ChurnReservationValidator struct {
	Rules []ChurnReservationRule
}

func (c *ChurnReservationValidator) Validate(item *ChurnReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnReservationValidator) RequireValid(item *ChurnReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnReservationValidator) ValidateAll(items []*ChurnReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnReservationValidator() *ChurnReservationValidator {
	return &ChurnReservationValidator{
		Rules: []ChurnReservationRule{
			&ChurnReservationCodeLengthRule{MaxLength: 80},
			&ChurnReservationCodePrefixRule{Prefix: "X"},
			&ChurnReservationRequiredSourceRule{Message: "churn reservation needs an entry"},
			&ChurnReservationAllowedSegmentRule{Allowed: []string{"global", "lenient", "rolling"}},
			&ChurnReservationRequiredCodeRule{Message: "churn reservation needs an entry"},
		},
	}
}

// ChurnReservationStore keeps churn reservations by code.
type ChurnReservationStore interface {
	Find(code string) (*ChurnReservation, bool)
	Save(item *ChurnReservation)
	Remove(code string) bool
	List() []*ChurnReservation
}

// MemoryChurnReservationStore keeps records in memory, in the order they were first saved.
type MemoryChurnReservationStore struct {
	Items map[string]*ChurnReservation
	Order []string
}

var _ ChurnReservationStore = (*MemoryChurnReservationStore)(nil)

func (m *MemoryChurnReservationStore) Find(code string) (*ChurnReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnReservationStore) Save(item *ChurnReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnReservationStore) Remove(code string) bool {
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

func (m *MemoryChurnReservationStore) List() []*ChurnReservation {
	out := []*ChurnReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnReservationStore() ChurnReservationStore {
	return &MemoryChurnReservationStore{Items: map[string]*ChurnReservation{}, Order: []string{}}
}

// CachedChurnReservationStore serves reads from a short-lived cache in front of another store.
type CachedChurnReservationStore struct {
	Inner  ChurnReservationStore
	Cache  *cache.TTLCache[*ChurnReservation]
	Hits   int
	Misses int
}

var _ ChurnReservationStore = (*CachedChurnReservationStore)(nil)

func (c *CachedChurnReservationStore) Find(code string) (*ChurnReservation, bool) {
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

func (c *CachedChurnReservationStore) Save(item *ChurnReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnReservationStore) List() []*ChurnReservation {
	return c.Inner.List()
}

func NewCachedChurnReservationStore(inner ChurnReservationStore, ttl int, clockValue clock.Clock) ChurnReservationStore {
	return &CachedChurnReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnReservationQuery selects churn reservations. Empty fields match all.
type ChurnReservationQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *ChurnReservationQuery) Matches(item *ChurnReservation) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnReservationQuery) Apply(items []*ChurnReservation) []*ChurnReservation {
	matched := collections.Filter(items, func(candidate *ChurnReservation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnReservations(store ChurnReservationStore, query *ChurnReservationQuery) []*ChurnReservation {
	return query.Apply(store.List())
}

// ChurnReservationStep is one step of the churn reservation calculation.
type ChurnReservationStep interface {
	Describe() string
	Adjust(item *ChurnReservation, value float64) float64
}

type TieredChurnReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnReservationStep = (*TieredChurnReservationAdjuster)(nil)

func (tcra *TieredChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type RoundingChurnReservationAdjuster struct {
	Step float64
}

var _ ChurnReservationStep = (*RoundingChurnReservationAdjuster)(nil)

func (r *RoundingChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChurnReservationAdjuster struct {
	Minimum float64
}

var _ ChurnReservationStep = (*MinimumChurnReservationAdjuster)(nil)

func (m *MinimumChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentChurnReservationAdjuster struct {
	Percent float64
}

var _ ChurnReservationStep = (*PercentChurnReservationAdjuster)(nil)

func (p *PercentChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedChurnReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnReservationStep = (*FlaggedChurnReservationAdjuster)(nil)

func (f *FlaggedChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapChurnReservationAdjuster struct {
	Cap float64
}

var _ ChurnReservationStep = (*CapChurnReservationAdjuster)(nil)

func (c *CapChurnReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnReservationAdjuster) Adjust(item *ChurnReservation, value float64) float64 {
	return min(value, c.Cap)
}

// ChurnReservationEngine runs the churn reservation steps in order and keeps a trace of each.
type ChurnReservationEngine struct {
	Steps   []ChurnReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnReservationEngine) Price(item *ChurnReservation) float64 {
	current := item.AdjustedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnReservationEngine) EvaluateAll(items []*ChurnReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnReservationEngine(flagsValue *flags.Registry) *ChurnReservationEngine {
	return &ChurnReservationEngine{
		Steps: []ChurnReservationStep{
			&TieredChurnReservationAdjuster{Bounds: []float64{1680.0, 4036.0}, Rates: []float64{1.12, 1.02}},
			&RoundingChurnReservationAdjuster{Step: 0.05},
			&MinimumChurnReservationAdjuster{Minimum: 33.7},
			&PercentChurnReservationAdjuster{Percent: 3.3},
			&FlaggedChurnReservationAdjuster{Flags: flagsValue, Flag: "churn-reservation-tiered", Percent: 4.7},
			&CapChurnReservationAdjuster{Cap: 12669.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 94688.0,
	}
}

// ChurnReservationReport totals of churn reservations by region.
type ChurnReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnReservationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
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

func BuildChurnReservationReport(title string, items []*ChurnReservation, clockValue clock.Clock) *ChurnReservationReport {
	groups := collections.GroupBy(items, func(entry *ChurnReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnReservation) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnReservationReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnReservationWorkflow moves churn reservations through their life cycle and keeps a journal of what it
// did.
type ChurnReservationWorkflow struct {
	Store     ChurnReservationStore
	Validator *ChurnReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnReservationEngine
}

func (c *ChurnReservationWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnReservationWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn reservation %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnReservationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ChurnReservationWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn reservation %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnReservationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ChurnReservationWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn reservation %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnReservationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewChurnReservationWorkflow(store ChurnReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnReservationWorkflow {
	return &ChurnReservationWorkflow{
		Store:     store,
		Validator: DefaultChurnReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnReservationEngine(flagsValue),
	}
}

func ChurnReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeChurnReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChurnReservationBudgetFit counts how many amounts fit in a budget of 81896.0, in order.
func ChurnReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81896.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
