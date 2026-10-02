// Package ledger holds the dispute ledger records of vendorhub's dispute work, and the rules, stores, and
// calculations around them.
package ledger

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

// DisputeLedgerStatus where a dispute ledger is in its life cycle.
type DisputeLedgerStatus string

const (
	DisputeLedgerStatusCreated   DisputeLedgerStatus = "created"
	DisputeLedgerStatusValidated DisputeLedgerStatus = "validated"
	DisputeLedgerStatusPublished DisputeLedgerStatus = "published"
	DisputeLedgerStatusRetired   DisputeLedgerStatus = "retired"
)

// DisputeLedger is one dispute ledger, with what the planners need to act on it.
type DisputeLedger struct {
	Code     string
	Label    string
	Approved bool
	Visible  bool
	Segment  string
	Score    float64
	Status   DisputeLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeLedger) IsTerminal() bool {
	switch d.Status {
	case DisputeLedgerStatusRetired:
		return true
	}
	return false
}

func (d *DisputeLedger) CanMoveTo(next DisputeLedgerStatus) bool {
	switch d.Status {
	case DisputeLedgerStatusCreated:
		switch next {
		case DisputeLedgerStatusValidated:
			return true
		}
		return false
	case DisputeLedgerStatusValidated:
		switch next {
		case DisputeLedgerStatusPublished:
			return true
		}
		return false
	case DisputeLedgerStatusPublished:
		switch next {
		case DisputeLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeLedger) MoveTo(next DisputeLedgerStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute ledger %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeLedger) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DisputeLedger) MeasuredValue() float64 {
	return d.Score
}

func (d *DisputeLedger) Copy() *DisputeLedger {
	return &DisputeLedger{
		Code:     d.Code,
		Label:    d.Label,
		Approved: d.Approved,
		Visible:  d.Visible,
		Segment:  d.Segment,
		Score:    d.Score,
		Status:   d.Status,
	}
}

func (d *DisputeLedger) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeLedger starts a dispute ledger in status created.
func NewDisputeLedger(code string, label string) *DisputeLedger {
	return &DisputeLedger{
		Code:     code,
		Label:    label,
		Approved: false,
		Visible:  false,
		Segment:  "",
		Score:    0.0,
		Status:   DisputeLedgerStatusCreated,
	}
}

// DisputeLedgerRule is a rule a dispute ledger must pass. Check returns its problems, or none.
type DisputeLedgerRule interface {
	Check(item *DisputeLedger) []string
}

type DisputeLedgerRequiredSegmentRule struct {
	Message string
}

var _ DisputeLedgerRule = (*DisputeLedgerRequiredSegmentRule)(nil)

func (d *DisputeLedgerRequiredSegmentRule) Check(item *DisputeLedger) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeLedgerLabelLengthRule struct {
	MaxLength int
}

var _ DisputeLedgerRule = (*DisputeLedgerLabelLengthRule)(nil)

func (d *DisputeLedgerLabelLengthRule) Check(item *DisputeLedger) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeLedgerRequiredCodeRule struct {
	Message string
}

var _ DisputeLedgerRule = (*DisputeLedgerRequiredCodeRule)(nil)

func (d *DisputeLedgerRequiredCodeRule) Check(item *DisputeLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeLedgerValidator runs every rule of a dispute ledger.
type DisputeLedgerValidator struct {
	Rules []DisputeLedgerRule
}

func (d *DisputeLedgerValidator) Validate(item *DisputeLedger) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeLedgerValidator) RequireValid(item *DisputeLedger) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeLedgerValidator) ValidateAll(items []*DisputeLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeLedgerValidator() *DisputeLedgerValidator {
	return &DisputeLedgerValidator{
		Rules: []DisputeLedgerRule{
			&DisputeLedgerRequiredSegmentRule{Message: "dispute ledger needs a value"},
			&DisputeLedgerLabelLengthRule{MaxLength: 32},
			&DisputeLedgerRequiredCodeRule{Message: "dispute ledger needs a value"},
		},
	}
}

// DisputeLedgerStore keeps dispute ledgers by code.
type DisputeLedgerStore interface {
	Find(code string) (*DisputeLedger, bool)
	Save(item *DisputeLedger)
	Remove(code string) bool
	List() []*DisputeLedger
}

// MemoryDisputeLedgerStore keeps records in memory, in the order they were first saved.
type MemoryDisputeLedgerStore struct {
	Items map[string]*DisputeLedger
	Order []string
}

var _ DisputeLedgerStore = (*MemoryDisputeLedgerStore)(nil)

func (m *MemoryDisputeLedgerStore) Find(code string) (*DisputeLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeLedgerStore) Save(item *DisputeLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeLedgerStore) Remove(code string) bool {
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

func (m *MemoryDisputeLedgerStore) List() []*DisputeLedger {
	out := []*DisputeLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeLedgerStore() DisputeLedgerStore {
	return &MemoryDisputeLedgerStore{Items: map[string]*DisputeLedger{}, Order: []string{}}
}

// CachedDisputeLedgerStore serves reads from a short-lived cache in front of another store.
type CachedDisputeLedgerStore struct {
	Inner  DisputeLedgerStore
	Cache  *cache.TTLCache[*DisputeLedger]
	Hits   int
	Misses int
}

var _ DisputeLedgerStore = (*CachedDisputeLedgerStore)(nil)

func (c *CachedDisputeLedgerStore) Find(code string) (*DisputeLedger, bool) {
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

func (c *CachedDisputeLedgerStore) Save(item *DisputeLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeLedgerStore) List() []*DisputeLedger {
	return c.Inner.List()
}

func NewCachedDisputeLedgerStore(inner DisputeLedgerStore, ttl int, clockValue clock.Clock) DisputeLedgerStore {
	return &CachedDisputeLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeLedgerQuery selects dispute ledgers. Empty fields match all.
type DisputeLedgerQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (d *DisputeLedgerQuery) Matches(item *DisputeLedger) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Score < d.MinScore {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeLedgerQuery) Apply(items []*DisputeLedger) []*DisputeLedger {
	matched := collections.Filter(items, func(candidate *DisputeLedger) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeLedgers(store DisputeLedgerStore, query *DisputeLedgerQuery) []*DisputeLedger {
	return query.Apply(store.List())
}

// DisputeLedgerStep is one step of the dispute ledger calculation.
type DisputeLedgerStep interface {
	Describe() string
	Adjust(item *DisputeLedger, value float64) float64
}

type DisputeLedgerScoreOffsetAdjuster struct {
	Weight float64
}

var _ DisputeLedgerStep = (*DisputeLedgerScoreOffsetAdjuster)(nil)

func (d *DisputeLedgerScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", d.Weight)
}

func (d *DisputeLedgerScoreOffsetAdjuster) Adjust(item *DisputeLedger, value float64) float64 {
	return value + item.Score*d.Weight
}

type SegmentDisputeLedgerAdjuster struct {
	Factors map[string]float64
}

var _ DisputeLedgerStep = (*SegmentDisputeLedgerAdjuster)(nil)

func (s *SegmentDisputeLedgerAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDisputeLedgerAdjuster) Adjust(item *DisputeLedger, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDisputeLedgerAdjuster struct {
	Cap float64
}

var _ DisputeLedgerStep = (*CapDisputeLedgerAdjuster)(nil)

func (c *CapDisputeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeLedgerAdjuster) Adjust(item *DisputeLedger, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDisputeLedgerAdjuster struct {
	Step float64
}

var _ DisputeLedgerStep = (*RoundingDisputeLedgerAdjuster)(nil)

func (r *RoundingDisputeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeLedgerAdjuster) Adjust(item *DisputeLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDisputeLedgerAdjuster struct {
	Minimum float64
}

var _ DisputeLedgerStep = (*MinimumDisputeLedgerAdjuster)(nil)

func (m *MinimumDisputeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeLedgerAdjuster) Adjust(item *DisputeLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DisputeLedgerEngine runs the dispute ledger steps in order and keeps a trace of each.
type DisputeLedgerEngine struct {
	Steps   []DisputeLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeLedgerEngine) Evaluate(item *DisputeLedger) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeLedgerEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeLedgerEngine) EvaluateAll(items []*DisputeLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeLedgerEngine() *DisputeLedgerEngine {
	return &DisputeLedgerEngine{
		Steps: []DisputeLedgerStep{
			&DisputeLedgerScoreOffsetAdjuster{Weight: 1.09},
			&SegmentDisputeLedgerAdjuster{Factors: map[string]float64{"online": 0.77, "central": 0.7}},
			&CapDisputeLedgerAdjuster{Cap: 25459.0},
			&RoundingDisputeLedgerAdjuster{Step: 0.1},
			&MinimumDisputeLedgerAdjuster{Minimum: 25.5},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 88735.2,
	}
}

// DisputeLedgerReport totals of dispute ledgers by segment.
type DisputeLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeLedgerReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeLedgerReport(title string, items []*DisputeLedger, clockValue clock.Clock) *DisputeLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DisputeLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeLedgerWorkflow moves dispute ledgers through their life cycle and keeps a journal of what it did.
type DisputeLedgerWorkflow struct {
	Store     DisputeLedgerStore
	Validator *DisputeLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeLedgerEngine
}

func (d *DisputeLedgerWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeLedgerWorkflow) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute ledger %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DisputeLedgerWorkflow) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute ledger %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DisputeLedgerWorkflow) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute ledger %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeLedgerWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeLedgerWorkflow(store DisputeLedgerStore, clockValue clock.Clock) *DisputeLedgerWorkflow {
	return &DisputeLedgerWorkflow{
		Store:     store,
		Validator: DefaultDisputeLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeLedgerEngine(),
	}
}

func DisputeLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyDisputeLedger names the band a dispute ledger score falls in.
func ClassifyDisputeLedger(score float64) string {
	if score < 16.2 {
		return "medium"
	}
	if score < 50.5 {
		return "watch"
	}
	if score < 78.4 {
		return "elevated"
	}
	if score < 99.0 {
		return "low"
	}
	return "minimal"
}

// DisputeLedgerBudgetFit counts how many amounts fit in a budget of 96043.0, in order.
func DisputeLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96043.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
