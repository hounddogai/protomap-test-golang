// Package score holds the dispute score records of vendorhub's dispute work, and the rules, stores, and
// calculations around them.
package score

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeScoreStatus where a dispute score is in its life cycle.
type DisputeScoreStatus string

const (
	DisputeScoreStatusProposed  DisputeScoreStatus = "proposed"
	DisputeScoreStatusApproved  DisputeScoreStatus = "approved"
	DisputeScoreStatusRejected  DisputeScoreStatus = "rejected"
	DisputeScoreStatusWithdrawn DisputeScoreStatus = "withdrawn"
)

// DisputeScore is a dispute score as the dispute team keeps it.
type DisputeScore struct {
	Code            string
	Name            string
	Limit           int
	DiscountRate    float64
	Priority        int
	DurationMinutes int
	Minimum         float64
	Checksum        string
	Status          DisputeScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeScore) IsTerminal() bool {
	switch d.Status {
	case DisputeScoreStatusWithdrawn:
		return true
	}
	return false
}

func (d *DisputeScore) CanMoveTo(next DisputeScoreStatus) bool {
	switch d.Status {
	case DisputeScoreStatusProposed:
		switch next {
		case DisputeScoreStatusRejected, DisputeScoreStatusWithdrawn:
			return true
		}
		return false
	case DisputeScoreStatusApproved:
		switch next {
		case DisputeScoreStatusRejected, DisputeScoreStatusWithdrawn:
			return true
		}
		return false
	case DisputeScoreStatusRejected:
		switch next {
		case DisputeScoreStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeScore) MoveTo(next DisputeScoreStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute score %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeScore) Label() string {
	return fmt.Sprintf("%v %v", "dispute score", d.Code)
}

func (d *DisputeScore) EffectiveTotal() float64 {
	return math.Round((float64(d.Limit)-d.Minimum)*100) / 100
}

func (d *DisputeScore) Copy() *DisputeScore {
	return &DisputeScore{
		Code:            d.Code,
		Name:            d.Name,
		Limit:           d.Limit,
		DiscountRate:    d.DiscountRate,
		Priority:        d.Priority,
		DurationMinutes: d.DurationMinutes,
		Minimum:         d.Minimum,
		Checksum:        d.Checksum,
		Status:          d.Status,
	}
}

func (d *DisputeScore) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDisputeScore starts a dispute score in status proposed.
func NewDisputeScore(code string, name string) *DisputeScore {
	return &DisputeScore{
		Code:            code,
		Name:            name,
		Limit:           0,
		DiscountRate:    0.0,
		Priority:        0,
		DurationMinutes: 0,
		Minimum:         0.0,
		Checksum:        "",
		Status:          DisputeScoreStatusProposed,
	}
}

// DisputeScoreRule is a rule a dispute score must pass. Check returns its problems, or none.
type DisputeScoreRule interface {
	Check(item *DisputeScore) []string
}

type DisputeScorePriorityRangeRule struct {
	Min int
	Max int
}

var _ DisputeScoreRule = (*DisputeScorePriorityRangeRule)(nil)

func (d *DisputeScorePriorityRangeRule) Check(item *DisputeScore) []string {
	value := item.Priority
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeScoreRequiredChecksumRule struct {
	Message string
}

var _ DisputeScoreRule = (*DisputeScoreRequiredChecksumRule)(nil)

func (d *DisputeScoreRequiredChecksumRule) Check(item *DisputeScore) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeScoreCodeLengthRule struct {
	MaxLength int
}

var _ DisputeScoreRule = (*DisputeScoreCodeLengthRule)(nil)

func (d *DisputeScoreCodeLengthRule) Check(item *DisputeScore) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeScoreDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeScoreRule = (*DisputeScoreDiscountRateRangeRule)(nil)

func (d *DisputeScoreDiscountRateRangeRule) Check(item *DisputeScore) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, d.Max))
	}
	return problems
}

// DisputeScoreValidator runs every rule of a dispute score.
type DisputeScoreValidator struct {
	Rules []DisputeScoreRule
}

func (d *DisputeScoreValidator) Validate(item *DisputeScore) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DisputeScoreValidator) RequireValid(item *DisputeScore) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeScoreValidator) ValidateAll(items []*DisputeScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeScoreValidator() *DisputeScoreValidator {
	return &DisputeScoreValidator{
		Rules: []DisputeScoreRule{
			&DisputeScorePriorityRangeRule{Min: 32, Max: 64},
			&DisputeScoreRequiredChecksumRule{Message: "dispute score needs a value"},
			&DisputeScoreCodeLengthRule{MaxLength: 64},
			&DisputeScoreDiscountRateRangeRule{Min: 3.4, Max: 2707.3},
		},
	}
}

// DisputeScoreStore keeps dispute scores by code.
type DisputeScoreStore interface {
	Find(code string) (*DisputeScore, bool)
	Save(item *DisputeScore)
	Remove(code string) bool
	List() []*DisputeScore
}

// MemoryDisputeScoreStore keeps records in memory, in the order they were first saved.
type MemoryDisputeScoreStore struct {
	Items map[string]*DisputeScore
	Order []string
}

var _ DisputeScoreStore = (*MemoryDisputeScoreStore)(nil)

func (m *MemoryDisputeScoreStore) Find(code string) (*DisputeScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeScoreStore) Save(item *DisputeScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeScoreStore) Remove(code string) bool {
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

func (m *MemoryDisputeScoreStore) List() []*DisputeScore {
	out := []*DisputeScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeScoreStore() DisputeScoreStore {
	return &MemoryDisputeScoreStore{Items: map[string]*DisputeScore{}, Order: []string{}}
}

// CachedDisputeScoreStore serves reads from a short-lived cache in front of another store.
type CachedDisputeScoreStore struct {
	Inner  DisputeScoreStore
	Cache  *cache.TTLCache[*DisputeScore]
	Hits   int
	Misses int
}

var _ DisputeScoreStore = (*CachedDisputeScoreStore)(nil)

func (c *CachedDisputeScoreStore) Find(code string) (*DisputeScore, bool) {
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

func (c *CachedDisputeScoreStore) Save(item *DisputeScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeScoreStore) List() []*DisputeScore {
	return c.Inner.List()
}

func NewCachedDisputeScoreStore(inner DisputeScoreStore, ttl int, clockValue clock.Clock) DisputeScoreStore {
	return &CachedDisputeScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeScoreQuery selects dispute scores. Empty fields match all.
type DisputeScoreQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (d *DisputeScoreQuery) Matches(item *DisputeScore) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.DiscountRate < d.MinDiscountRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeScoreQuery) Apply(items []*DisputeScore) []*DisputeScore {
	matched := collections.Filter(items, func(candidate *DisputeScore) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeScores(store DisputeScoreStore, query *DisputeScoreQuery) []*DisputeScore {
	return query.Apply(store.List())
}

// DisputeScoreAdjuster is one step of the dispute score calculation.
type DisputeScoreAdjuster interface {
	Describe() string
	Adjust(item *DisputeScore, value float64) float64
}

type RoundingDisputeScoreAdjuster struct {
	Step float64
}

var _ DisputeScoreAdjuster = (*RoundingDisputeScoreAdjuster)(nil)

func (r *RoundingDisputeScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeScoreAdjuster) Adjust(item *DisputeScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDisputeScoreAdjuster struct {
	Percent float64
}

var _ DisputeScoreAdjuster = (*PercentDisputeScoreAdjuster)(nil)

func (p *PercentDisputeScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeScoreAdjuster) Adjust(item *DisputeScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDisputeScoreAdjuster struct {
	Cap float64
}

var _ DisputeScoreAdjuster = (*CapDisputeScoreAdjuster)(nil)

func (c *CapDisputeScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeScoreAdjuster) Adjust(item *DisputeScore, value float64) float64 {
	return min(value, c.Cap)
}

type DisputeScoreDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ DisputeScoreAdjuster = (*DisputeScoreDiscountRateOffsetAdjuster)(nil)

func (d *DisputeScoreDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", d.Weight)
}

func (d *DisputeScoreDiscountRateOffsetAdjuster) Adjust(item *DisputeScore, value float64) float64 {
	return value + item.DiscountRate*d.Weight
}

// DisputeScoreEngine runs the dispute score steps in order and keeps a trace of each.
type DisputeScoreEngine struct {
	Steps   []DisputeScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeScoreEngine) Evaluate(item *DisputeScore) float64 {
	current := item.EffectiveTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeScoreEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeScoreEngine) EvaluateAll(items []*DisputeScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeScoreEngine() *DisputeScoreEngine {
	return &DisputeScoreEngine{
		Steps: []DisputeScoreAdjuster{
			&RoundingDisputeScoreAdjuster{Step: 0.05},
			&PercentDisputeScoreAdjuster{Percent: -15.0},
			&CapDisputeScoreAdjuster{Cap: 39565.0},
			&DisputeScoreDiscountRateOffsetAdjuster{Weight: 0.61},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 45071.6,
	}
}

// DisputeScoreCoordinator moves dispute scores through their life cycle and keeps a journal of what it did.
type DisputeScoreCoordinator struct {
	Store     DisputeScoreStore
	Validator *DisputeScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeScoreEngine
}

func (d *DisputeScoreCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeScoreCoordinator) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute score %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeScoreStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DisputeScoreCoordinator) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute score %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeScoreStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DisputeScoreCoordinator) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute score %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeScoreCoordinator) ReviewStale(cutoff int) int {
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

func NewDisputeScoreCoordinator(store DisputeScoreStore, clockValue clock.Clock) *DisputeScoreCoordinator {
	return &DisputeScoreCoordinator{
		Store:     store,
		Validator: DefaultDisputeScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeScoreEngine(),
	}
}

func MergeDisputeScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DisputeScoreBudgetFit counts how many amounts fit in a budget of 5966.0, in order.
func DisputeScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5966.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDisputeScore names the band a dispute score score falls in.
func ClassifyDisputeScore(scoreValue float64) string {
	if scoreValue < 58.8 {
		return "ok"
	}
	if scoreValue < 74.1 {
		return "watch"
	}
	return "low"
}
