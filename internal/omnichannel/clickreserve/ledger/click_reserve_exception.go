package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveExceptionStatus where a click reserve exception is in its life cycle.
type ClickReserveExceptionStatus string

const (
	ClickReserveExceptionStatusPlanned    ClickReserveExceptionStatus = "planned"
	ClickReserveExceptionStatusScheduled  ClickReserveExceptionStatus = "scheduled"
	ClickReserveExceptionStatusInProgress ClickReserveExceptionStatus = "in_progress"
	ClickReserveExceptionStatusCompleted  ClickReserveExceptionStatus = "completed"
	ClickReserveExceptionStatusCancelled  ClickReserveExceptionStatus = "cancelled"
)

// ClickReserveException is the record of a click reserve exception and its current status.
type ClickReserveException struct {
	Code         string
	Label        string
	CreatedAt    int
	ContactEmail string
	Active       bool
	Archived     bool
	Limit        int
	Quantity     int
	Status       ClickReserveExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveException) IsTerminal() bool {
	switch c.Status {
	case ClickReserveExceptionStatusCancelled:
		return true
	}
	return false
}

func (c *ClickReserveException) CanMoveTo(next ClickReserveExceptionStatus) bool {
	switch c.Status {
	case ClickReserveExceptionStatusPlanned:
		return next == ClickReserveExceptionStatusScheduled
	case ClickReserveExceptionStatusScheduled:
		return next == ClickReserveExceptionStatusInProgress
	case ClickReserveExceptionStatusInProgress:
		return next == ClickReserveExceptionStatusCompleted || next == ClickReserveExceptionStatusCancelled
	case ClickReserveExceptionStatusCompleted:
		return next == ClickReserveExceptionStatusCancelled
	}
	return false
}

func (c *ClickReserveException) MoveTo(next ClickReserveExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ClickReserveException) ProjectedValue() float64 {
	return math.Round((float64(c.Quantity)-float64(c.CreatedAt))*100) / 100
}

func (c *ClickReserveException) Copy() *ClickReserveException {
	return &ClickReserveException{
		Code:         c.Code,
		Label:        c.Label,
		CreatedAt:    c.CreatedAt,
		ContactEmail: c.ContactEmail,
		Active:       c.Active,
		Archived:     c.Archived,
		Limit:        c.Limit,
		Quantity:     c.Quantity,
		Status:       c.Status,
	}
}

func (c *ClickReserveException) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveException starts a click reserve exception in status planned.
func NewClickReserveException(code string, label string) *ClickReserveException {
	return &ClickReserveException{
		Code:         code,
		Label:        label,
		CreatedAt:    0,
		ContactEmail: "",
		Active:       false,
		Archived:     false,
		Limit:        0,
		Quantity:     0,
		Status:       ClickReserveExceptionStatusPlanned,
	}
}

// ClickReserveExceptionRule is a rule a click reserve exception must pass. Check returns its problems, or
// none.
type ClickReserveExceptionRule interface {
	Check(item *ClickReserveException) []string
}

type ClickReserveExceptionContactEmailLengthRule struct {
	MaxLength int
}

var _ ClickReserveExceptionRule = (*ClickReserveExceptionContactEmailLengthRule)(nil)

func (c *ClickReserveExceptionContactEmailLengthRule) Check(item *ClickReserveException) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ ClickReserveExceptionRule = (*ClickReserveExceptionAllowedCodeRule)(nil)

func (c *ClickReserveExceptionAllowedCodeRule) Check(item *ClickReserveException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type ClickReserveExceptionActiveGuardRule struct {
	Limit int
}

var _ ClickReserveExceptionRule = (*ClickReserveExceptionActiveGuardRule)(nil)

func (c *ClickReserveExceptionActiveGuardRule) Check(item *ClickReserveException) []string {
	if item.Active && item.CreatedAt > c.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while active", item.CreatedAt, c.Limit)}
	}
	return []string{}
}

type ClickReserveExceptionLabelLengthRule struct {
	MaxLength int
}

var _ ClickReserveExceptionRule = (*ClickReserveExceptionLabelLengthRule)(nil)

func (c *ClickReserveExceptionLabelLengthRule) Check(item *ClickReserveException) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveExceptionValidator runs every rule of a click reserve exception.
type ClickReserveExceptionValidator struct {
	Rules []ClickReserveExceptionRule
}

func (c *ClickReserveExceptionValidator) Validate(item *ClickReserveException) []string {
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

func (c *ClickReserveExceptionValidator) RequireValid(item *ClickReserveException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveExceptionValidator) ValidateAll(items []*ClickReserveException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveExceptionValidator() *ClickReserveExceptionValidator {
	return &ClickReserveExceptionValidator{
		Rules: []ClickReserveExceptionRule{
			&ClickReserveExceptionContactEmailLengthRule{MaxLength: 120},
			&ClickReserveExceptionAllowedCodeRule{Allowed: []string{"capped"}},
			&ClickReserveExceptionActiveGuardRule{Limit: 255},
			&ClickReserveExceptionLabelLengthRule{MaxLength: 3600},
		},
	}
}

// ClickReserveExceptionStore keeps click reserve exceptions by code.
type ClickReserveExceptionStore interface {
	Find(code string) (*ClickReserveException, bool)
	Save(item *ClickReserveException)
	Remove(code string) bool
	List() []*ClickReserveException
}

// MemoryClickReserveExceptionStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveExceptionStore struct {
	Items map[string]*ClickReserveException
	Order []string
}

var _ ClickReserveExceptionStore = (*MemoryClickReserveExceptionStore)(nil)

func (m *MemoryClickReserveExceptionStore) Find(code string) (*ClickReserveException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveExceptionStore) Save(item *ClickReserveException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveExceptionStore) Remove(code string) bool {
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

func (m *MemoryClickReserveExceptionStore) List() []*ClickReserveException {
	out := []*ClickReserveException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveExceptionStore() ClickReserveExceptionStore {
	return &MemoryClickReserveExceptionStore{Items: map[string]*ClickReserveException{}, Order: []string{}}
}

// CachedClickReserveExceptionStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveExceptionStore struct {
	Inner  ClickReserveExceptionStore
	Cache  *cache.TTLCache[*ClickReserveException]
	Hits   int
	Misses int
}

var _ ClickReserveExceptionStore = (*CachedClickReserveExceptionStore)(nil)

func (c *CachedClickReserveExceptionStore) Find(code string) (*ClickReserveException, bool) {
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

func (c *CachedClickReserveExceptionStore) Save(item *ClickReserveException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveExceptionStore) List() []*ClickReserveException {
	return c.Inner.List()
}

func NewCachedClickReserveExceptionStore(inner ClickReserveExceptionStore, ttl int, clockValue clock.Clock) ClickReserveExceptionStore {
	return &CachedClickReserveExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveExceptionQuery selects click reserve exceptions. Empty fields match all.
type ClickReserveExceptionQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveExceptionQuery) Matches(item *ClickReserveException) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveExceptionQuery) Apply(items []*ClickReserveException) []*ClickReserveException {
	matched := collections.Filter(items, func(candidate *ClickReserveException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveExceptions(store ClickReserveExceptionStore, query *ClickReserveExceptionQuery) []*ClickReserveException {
	return query.Apply(store.List())
}

// ClickReserveExceptionModifier is one step of the click reserve exception calculation.
type ClickReserveExceptionModifier interface {
	Describe() string
	Adjust(item *ClickReserveException, value float64) float64
}

type LabelClickReserveExceptionAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveExceptionModifier = (*LabelClickReserveExceptionAdjuster)(nil)

func (l *LabelClickReserveExceptionAdjuster) Describe() string {
	return "by label"
}

func (l *LabelClickReserveExceptionAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentClickReserveExceptionAdjuster struct {
	Percent float64
}

var _ ClickReserveExceptionModifier = (*PercentClickReserveExceptionAdjuster)(nil)

func (p *PercentClickReserveExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveExceptionAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClickReserveExceptionAdjuster struct {
	Minimum float64
}

var _ ClickReserveExceptionModifier = (*MinimumClickReserveExceptionAdjuster)(nil)

func (m *MinimumClickReserveExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveExceptionAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ClickReserveExceptionLimitOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveExceptionModifier = (*ClickReserveExceptionLimitOffsetAdjuster)(nil)

func (c *ClickReserveExceptionLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", c.Weight)
}

func (c *ClickReserveExceptionLimitOffsetAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	return value + float64(item.Limit)*c.Weight
}

type TieredClickReserveExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveExceptionModifier = (*TieredClickReserveExceptionAdjuster)(nil)

func (tcrea *TieredClickReserveExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrea.Bounds))
}

func (tcrea *TieredClickReserveExceptionAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	for index := range len(tcrea.Bounds) {
		if value <= tcrea.Bounds[index] && index < len(tcrea.Rates) {
			return value * tcrea.Rates[index]
		}
	}
	return value
}

type RoundingClickReserveExceptionAdjuster struct {
	Step float64
}

var _ ClickReserveExceptionModifier = (*RoundingClickReserveExceptionAdjuster)(nil)

func (r *RoundingClickReserveExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveExceptionAdjuster) Adjust(item *ClickReserveException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ClickReserveExceptionEngine runs the click reserve exception steps in order and keeps a trace of each.
type ClickReserveExceptionEngine struct {
	Steps   []ClickReserveExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveExceptionEngine) Compute(item *ClickReserveException) float64 {
	current := item.ProjectedValue()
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

func (c *ClickReserveExceptionEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveExceptionEngine) EvaluateAll(items []*ClickReserveException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveExceptionEngine() *ClickReserveExceptionEngine {
	return &ClickReserveExceptionEngine{
		Steps: []ClickReserveExceptionModifier{
			&LabelClickReserveExceptionAdjuster{
				Factors: map[string]float64{"west": 1.35, "central": 0.97, "north": 0.94},
			},
			&PercentClickReserveExceptionAdjuster{Percent: -9.9},
			&MinimumClickReserveExceptionAdjuster{Minimum: 19.5},
			&ClickReserveExceptionLimitOffsetAdjuster{Weight: 1.92},
			&TieredClickReserveExceptionAdjuster{
				Bounds: []float64{3200.0, 7885.0},
				Rates:  []float64{1.18, 1.18},
			},
			&RoundingClickReserveExceptionAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 97419.2,
	}
}

// ClickReserveExceptionReport totals of click reserve exceptions by label.
type ClickReserveExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveExceptionReport) Render() string {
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

func BuildClickReserveExceptionReport(title string, items []*ClickReserveException, clockValue clock.Clock) *ClickReserveExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ClickReserveExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveExceptionWorkflow moves click reserve exceptions through their life cycle and keeps a journal
// of what it did.
type ClickReserveExceptionWorkflow struct {
	Store     ClickReserveExceptionStore
	Validator *ClickReserveExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveExceptionEngine
}

func (c *ClickReserveExceptionWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveExceptionWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve exception %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveExceptionStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ClickReserveExceptionWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve exception %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveExceptionStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ClickReserveExceptionWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve exception %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveExceptionWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewClickReserveExceptionWorkflow(store ClickReserveExceptionStore, clockValue clock.Clock) *ClickReserveExceptionWorkflow {
	return &ClickReserveExceptionWorkflow{
		Store:     store,
		Validator: DefaultClickReserveExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveExceptionEngine(),
	}
}

// ClickReserveExceptionBudgetFit counts how many amounts fit in a budget of 18408.0, in order.
func ClickReserveExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18408.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeClickReserveExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClickReserveException names the band a click reserve exception score falls in.
func ClassifyClickReserveException(score float64) string {
	if score < 27.9 {
		return "watch"
	}
	if score < 50.9 {
		return "high"
	}
	return "medium"
}
