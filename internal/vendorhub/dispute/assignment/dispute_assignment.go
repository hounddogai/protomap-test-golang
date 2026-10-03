// Package assignment holds the dispute assignment records of vendorhub's dispute work, and the rules, stores,
// and calculations around them.
package assignment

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

// DisputeAssignmentStatus where a dispute assignment is in its life cycle.
type DisputeAssignmentStatus string

const (
	DisputeAssignmentStatusDraft     DisputeAssignmentStatus = "draft"
	DisputeAssignmentStatusPending   DisputeAssignmentStatus = "pending"
	DisputeAssignmentStatusActive    DisputeAssignmentStatus = "active"
	DisputeAssignmentStatusSuspended DisputeAssignmentStatus = "suspended"
	DisputeAssignmentStatusClosed    DisputeAssignmentStatus = "closed"
)

// DisputeAssignment is one dispute assignment, with what the planners need to act on it.
type DisputeAssignment struct {
	Code      string
	Title     string
	VendorID  string
	Summary   string
	ListPrice float64
	Revision  int
	ShelfCode string
	Status    DisputeAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeAssignment) IsTerminal() bool {
	switch d.Status {
	case DisputeAssignmentStatusClosed:
		return true
	}
	return false
}

func (d *DisputeAssignment) CanMoveTo(next DisputeAssignmentStatus) bool {
	switch d.Status {
	case DisputeAssignmentStatusDraft:
		switch next {
		case DisputeAssignmentStatusActive:
			return true
		}
		return false
	case DisputeAssignmentStatusPending:
		switch next {
		case DisputeAssignmentStatusActive, DisputeAssignmentStatusSuspended:
			return true
		}
		return false
	case DisputeAssignmentStatusActive:
		return next == DisputeAssignmentStatusClosed
	case DisputeAssignmentStatusSuspended:
		switch next {
		case DisputeAssignmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeAssignment) MoveTo(next DisputeAssignmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute assignment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DisputeAssignment) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DisputeAssignment) AdjustedLoad() float64 {
	return math.Round((d.ListPrice+float64(d.Revision))*100) / 100
}

func (d *DisputeAssignment) Copy() *DisputeAssignment {
	return &DisputeAssignment{
		Code:      d.Code,
		Title:     d.Title,
		VendorID:  d.VendorID,
		Summary:   d.Summary,
		ListPrice: d.ListPrice,
		Revision:  d.Revision,
		ShelfCode: d.ShelfCode,
		Status:    d.Status,
	}
}

func (d *DisputeAssignment) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeAssignment starts a dispute assignment in status draft.
func NewDisputeAssignment(code string, title string) *DisputeAssignment {
	return &DisputeAssignment{
		Code:      code,
		Title:     title,
		VendorID:  "",
		Summary:   "",
		ListPrice: 0.0,
		Revision:  0,
		ShelfCode: "",
		Status:    DisputeAssignmentStatusDraft,
	}
}

// DisputeAssignmentRule is a rule a dispute assignment must pass. Check returns its problems, or none.
type DisputeAssignmentRule interface {
	Check(item *DisputeAssignment) []string
}

type DisputeAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ DisputeAssignmentRule = (*DisputeAssignmentCodeLengthRule)(nil)

func (d *DisputeAssignmentCodeLengthRule) Check(item *DisputeAssignment) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeAssignmentCodePrefixRule struct {
	Prefix string
}

var _ DisputeAssignmentRule = (*DisputeAssignmentCodePrefixRule)(nil)

func (d *DisputeAssignmentCodePrefixRule) Check(item *DisputeAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DisputeAssignmentVendorIDLengthRule struct {
	MaxLength int
}

var _ DisputeAssignmentRule = (*DisputeAssignmentVendorIDLengthRule)(nil)

func (d *DisputeAssignmentVendorIDLengthRule) Check(item *DisputeAssignment) []string {
	size := len(item.VendorID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeAssignmentValidator runs every rule of a dispute assignment.
type DisputeAssignmentValidator struct {
	Rules []DisputeAssignmentRule
}

func (d *DisputeAssignmentValidator) Validate(item *DisputeAssignment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeAssignmentValidator) RequireValid(item *DisputeAssignment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeAssignmentValidator) ValidateAll(items []*DisputeAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeAssignmentValidator() *DisputeAssignmentValidator {
	return &DisputeAssignmentValidator{
		Rules: []DisputeAssignmentRule{
			&DisputeAssignmentCodeLengthRule{MaxLength: 16},
			&DisputeAssignmentCodePrefixRule{Prefix: "REF"},
			&DisputeAssignmentVendorIDLengthRule{MaxLength: 120},
		},
	}
}

// DisputeAssignmentStore keeps dispute assignments by code.
type DisputeAssignmentStore interface {
	Find(code string) (*DisputeAssignment, bool)
	Save(item *DisputeAssignment)
	Remove(code string) bool
	List() []*DisputeAssignment
}

// MemoryDisputeAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryDisputeAssignmentStore struct {
	Items map[string]*DisputeAssignment
	Order []string
}

var _ DisputeAssignmentStore = (*MemoryDisputeAssignmentStore)(nil)

func (m *MemoryDisputeAssignmentStore) Find(code string) (*DisputeAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeAssignmentStore) Save(item *DisputeAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeAssignmentStore) Remove(code string) bool {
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

func (m *MemoryDisputeAssignmentStore) List() []*DisputeAssignment {
	out := []*DisputeAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeAssignmentStore() DisputeAssignmentStore {
	return &MemoryDisputeAssignmentStore{Items: map[string]*DisputeAssignment{}, Order: []string{}}
}

// CachedDisputeAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedDisputeAssignmentStore struct {
	Inner  DisputeAssignmentStore
	Cache  *cache.TTLCache[*DisputeAssignment]
	Hits   int
	Misses int
}

var _ DisputeAssignmentStore = (*CachedDisputeAssignmentStore)(nil)

func (c *CachedDisputeAssignmentStore) Find(code string) (*DisputeAssignment, bool) {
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

func (c *CachedDisputeAssignmentStore) Save(item *DisputeAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeAssignmentStore) List() []*DisputeAssignment {
	return c.Inner.List()
}

func NewCachedDisputeAssignmentStore(inner DisputeAssignmentStore, ttl int, clockValue clock.Clock) DisputeAssignmentStore {
	return &CachedDisputeAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeAssignmentQuery selects dispute assignments. Empty fields match all.
type DisputeAssignmentQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (d *DisputeAssignmentQuery) Matches(item *DisputeAssignment) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Revision < d.MinRevision {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeAssignmentQuery) Apply(items []*DisputeAssignment) []*DisputeAssignment {
	matched := collections.Filter(items, func(candidate *DisputeAssignment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeAssignments(store DisputeAssignmentStore, query *DisputeAssignmentQuery) []*DisputeAssignment {
	return query.Apply(store.List())
}

// DisputeAssignmentStep is one step of the dispute assignment calculation.
type DisputeAssignmentStep interface {
	Describe() string
	Adjust(item *DisputeAssignment, value float64) float64
}

type TieredDisputeAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeAssignmentStep = (*TieredDisputeAssignmentAdjuster)(nil)

func (tdaa *TieredDisputeAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDisputeAssignmentAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type MinimumDisputeAssignmentAdjuster struct {
	Minimum float64
}

var _ DisputeAssignmentStep = (*MinimumDisputeAssignmentAdjuster)(nil)

func (m *MinimumDisputeAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeAssignmentAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDisputeAssignmentAdjuster struct {
	Percent float64
}

var _ DisputeAssignmentStep = (*PercentDisputeAssignmentAdjuster)(nil)

func (p *PercentDisputeAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeAssignmentAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDisputeAssignmentAdjuster struct {
	Cap float64
}

var _ DisputeAssignmentStep = (*CapDisputeAssignmentAdjuster)(nil)

func (c *CapDisputeAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeAssignmentAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDisputeAssignmentAdjuster struct {
	Step float64
}

var _ DisputeAssignmentStep = (*RoundingDisputeAssignmentAdjuster)(nil)

func (r *RoundingDisputeAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeAssignmentAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DisputeAssignmentListPriceOffsetAdjuster struct {
	Weight float64
}

var _ DisputeAssignmentStep = (*DisputeAssignmentListPriceOffsetAdjuster)(nil)

func (d *DisputeAssignmentListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", d.Weight)
}

func (d *DisputeAssignmentListPriceOffsetAdjuster) Adjust(item *DisputeAssignment, value float64) float64 {
	return value + item.ListPrice*d.Weight
}

// DisputeAssignmentEngine runs the dispute assignment steps in order and keeps a trace of each.
type DisputeAssignmentEngine struct {
	Steps   []DisputeAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeAssignmentEngine) Evaluate(item *DisputeAssignment) float64 {
	current := item.AdjustedLoad()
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

func (d *DisputeAssignmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeAssignmentEngine) EvaluateAll(items []*DisputeAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeAssignmentEngine() *DisputeAssignmentEngine {
	return &DisputeAssignmentEngine{
		Steps: []DisputeAssignmentStep{
			&TieredDisputeAssignmentAdjuster{
				Bounds: []float64{1544.0, 4584.0, 6307.0, 9790.0},
				Rates:  []float64{1.0, 0.89, 0.96, 1.03},
			},
			&MinimumDisputeAssignmentAdjuster{Minimum: 49.2},
			&PercentDisputeAssignmentAdjuster{Percent: 1.5},
			&CapDisputeAssignmentAdjuster{Cap: 3760.0},
			&RoundingDisputeAssignmentAdjuster{Step: 0.1},
			&DisputeAssignmentListPriceOffsetAdjuster{Weight: 0.24},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 60976.0,
	}
}

// DisputeAssignmentCoordinator moves dispute assignments through their life cycle and keeps a journal of what
// it did.
type DisputeAssignmentCoordinator struct {
	Store     DisputeAssignmentStore
	Validator *DisputeAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeAssignmentEngine
}

func (d *DisputeAssignmentCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeAssignmentCoordinator) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute assignment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeAssignmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DisputeAssignmentCoordinator) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute assignment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeAssignmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DisputeAssignmentCoordinator) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute assignment %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeAssignmentCoordinator) Scan(cutoff int) int {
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

func NewDisputeAssignmentCoordinator(store DisputeAssignmentStore, clockValue clock.Clock) *DisputeAssignmentCoordinator {
	return &DisputeAssignmentCoordinator{
		Store:     store,
		Validator: DefaultDisputeAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeAssignmentEngine(),
	}
}

func DisputeAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyDisputeAssignment names the band a dispute assignment score falls in.
func ClassifyDisputeAssignment(score float64) string {
	if score < 10.2 {
		return "ok"
	}
	if score < 27.8 {
		return "medium"
	}
	if score < 85.6 {
		return "elevated"
	}
	if score < 87.0 {
		return "minimal"
	}
	return "low"
}
