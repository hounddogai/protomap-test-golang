package profile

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

// DemandAssignmentStatus where a demand assignment is in its life cycle.
type DemandAssignmentStatus string

const (
	DemandAssignmentStatusDraft     DemandAssignmentStatus = "draft"
	DemandAssignmentStatusPending   DemandAssignmentStatus = "pending"
	DemandAssignmentStatusActive    DemandAssignmentStatus = "active"
	DemandAssignmentStatusSuspended DemandAssignmentStatus = "suspended"
	DemandAssignmentStatusClosed    DemandAssignmentStatus = "closed"
)

// DemandAssignment is the record of a demand assignment and its current status.
type DemandAssignment struct {
	Code       string
	Label      string
	BasketSize int
	Retries    int
	Version    int
	Rate       float64
	Checksum   string
	Quantity   int
	Active     bool
	Status     DemandAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandAssignment) IsTerminal() bool {
	switch d.Status {
	case DemandAssignmentStatusClosed:
		return true
	}
	return false
}

func (d *DemandAssignment) CanMoveTo(next DemandAssignmentStatus) bool {
	switch d.Status {
	case DemandAssignmentStatusDraft:
		switch next {
		case DemandAssignmentStatusPending, DemandAssignmentStatusClosed:
			return true
		}
		return false
	case DemandAssignmentStatusPending:
		switch next {
		case DemandAssignmentStatusActive:
			return true
		}
		return false
	case DemandAssignmentStatusActive:
		return next == DemandAssignmentStatusSuspended
	case DemandAssignmentStatusSuspended:
		switch next {
		case DemandAssignmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DemandAssignment) MoveTo(next DemandAssignmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand assignment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DemandAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DemandAssignment) EffectiveLoad() float64 {
	return math.Round((float64(d.BasketSize)-float64(d.Quantity))*100) / 100
}

func (d *DemandAssignment) Copy() *DemandAssignment {
	return &DemandAssignment{
		Code:       d.Code,
		Label:      d.Label,
		BasketSize: d.BasketSize,
		Retries:    d.Retries,
		Version:    d.Version,
		Rate:       d.Rate,
		Checksum:   d.Checksum,
		Quantity:   d.Quantity,
		Active:     d.Active,
		Status:     d.Status,
	}
}

func (d *DemandAssignment) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandAssignment starts a demand assignment in status draft.
func NewDemandAssignment(code string, label string) *DemandAssignment {
	return &DemandAssignment{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Retries:    0,
		Version:    0,
		Rate:       0.0,
		Checksum:   "",
		Quantity:   0,
		Active:     false,
		Status:     DemandAssignmentStatusDraft,
	}
}

// DemandAssignmentRule is a rule a demand assignment must pass. Check returns its problems, or none.
type DemandAssignmentRule interface {
	Check(item *DemandAssignment) []string
}

type DemandAssignmentVersionRangeRule struct {
	Min int
	Max int
}

var _ DemandAssignmentRule = (*DemandAssignmentVersionRangeRule)(nil)

func (d *DemandAssignmentVersionRangeRule) Check(item *DemandAssignment) []string {
	value := item.Version
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandAssignmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ DemandAssignmentRule = (*DemandAssignmentRetriesRangeRule)(nil)

func (d *DemandAssignmentRetriesRangeRule) Check(item *DemandAssignment) []string {
	value := item.Retries
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, d.Max))
	}
	return problems
}

type DemandAssignmentCodePrefixRule struct {
	Prefix string
}

var _ DemandAssignmentRule = (*DemandAssignmentCodePrefixRule)(nil)

func (d *DemandAssignmentCodePrefixRule) Check(item *DemandAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DemandAssignmentValidator runs every rule of a demand assignment.
type DemandAssignmentValidator struct {
	Rules []DemandAssignmentRule
}

func (d *DemandAssignmentValidator) Validate(item *DemandAssignment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandAssignmentValidator) RequireValid(item *DemandAssignment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandAssignmentValidator) ValidateAll(items []*DemandAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandAssignmentValidator() *DemandAssignmentValidator {
	return &DemandAssignmentValidator{
		Rules: []DemandAssignmentRule{
			&DemandAssignmentVersionRangeRule{Min: 80, Max: 120},
			&DemandAssignmentRetriesRangeRule{Min: 64, Max: 86400},
			&DemandAssignmentCodePrefixRule{Prefix: "X"},
		},
	}
}

// DemandAssignmentStore keeps demand assignments by code.
type DemandAssignmentStore interface {
	Find(code string) (*DemandAssignment, bool)
	Save(item *DemandAssignment)
	Remove(code string) bool
	List() []*DemandAssignment
}

// MemoryDemandAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryDemandAssignmentStore struct {
	Items map[string]*DemandAssignment
	Order []string
}

var _ DemandAssignmentStore = (*MemoryDemandAssignmentStore)(nil)

func (m *MemoryDemandAssignmentStore) Find(code string) (*DemandAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandAssignmentStore) Save(item *DemandAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandAssignmentStore) Remove(code string) bool {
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

func (m *MemoryDemandAssignmentStore) List() []*DemandAssignment {
	out := []*DemandAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandAssignmentStore() DemandAssignmentStore {
	return &MemoryDemandAssignmentStore{Items: map[string]*DemandAssignment{}, Order: []string{}}
}

// CachedDemandAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedDemandAssignmentStore struct {
	Inner  DemandAssignmentStore
	Cache  *cache.TTLCache[*DemandAssignment]
	Hits   int
	Misses int
}

var _ DemandAssignmentStore = (*CachedDemandAssignmentStore)(nil)

func (c *CachedDemandAssignmentStore) Find(code string) (*DemandAssignment, bool) {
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

func (c *CachedDemandAssignmentStore) Save(item *DemandAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandAssignmentStore) List() []*DemandAssignment {
	return c.Inner.List()
}

func NewCachedDemandAssignmentStore(inner DemandAssignmentStore, ttl int, clockValue clock.Clock) DemandAssignmentStore {
	return &CachedDemandAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandAssignment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandAssignmentQuery selects demand assignments. Empty fields match all.
type DemandAssignmentQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (d *DemandAssignmentQuery) Matches(item *DemandAssignment) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.BasketSize < d.MinBasketSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandAssignmentQuery) Apply(items []*DemandAssignment) []*DemandAssignment {
	matched := collections.Filter(items, func(candidate *DemandAssignment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandAssignments(store DemandAssignmentStore, query *DemandAssignmentQuery) []*DemandAssignment {
	return query.Apply(store.List())
}

// DemandAssignmentFactor is one step of the demand assignment calculation.
type DemandAssignmentFactor interface {
	Describe() string
	Adjust(item *DemandAssignment, value float64) float64
}

type LabelDemandAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ DemandAssignmentFactor = (*LabelDemandAssignmentAdjuster)(nil)

func (l *LabelDemandAssignmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDemandAssignmentAdjuster) Adjust(item *DemandAssignment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDemandAssignmentAdjuster struct {
	Cap float64
}

var _ DemandAssignmentFactor = (*CapDemandAssignmentAdjuster)(nil)

func (c *CapDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandAssignmentAdjuster) Adjust(item *DemandAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredDemandAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandAssignmentFactor = (*TieredDemandAssignmentAdjuster)(nil)

func (tdaa *TieredDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDemandAssignmentAdjuster) Adjust(item *DemandAssignment, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type RoundingDemandAssignmentAdjuster struct {
	Step float64
}

var _ DemandAssignmentFactor = (*RoundingDemandAssignmentAdjuster)(nil)

func (r *RoundingDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandAssignmentAdjuster) Adjust(item *DemandAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DemandAssignmentBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ DemandAssignmentFactor = (*DemandAssignmentBasketSizeOffsetAdjuster)(nil)

func (d *DemandAssignmentBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", d.Weight)
}

func (d *DemandAssignmentBasketSizeOffsetAdjuster) Adjust(item *DemandAssignment, value float64) float64 {
	return value + float64(item.BasketSize)*d.Weight
}

// DemandAssignmentEngine runs the demand assignment steps in order and keeps a trace of each.
type DemandAssignmentEngine struct {
	Steps   []DemandAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandAssignmentEngine) Compute(item *DemandAssignment) float64 {
	current := item.EffectiveLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandAssignmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandAssignmentEngine) EvaluateAll(items []*DemandAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDemandAssignmentEngine() *DemandAssignmentEngine {
	return &DemandAssignmentEngine{
		Steps: []DemandAssignmentFactor{
			&LabelDemandAssignmentAdjuster{Factors: map[string]float64{"west": 0.95, "east": 1.1}},
			&CapDemandAssignmentAdjuster{Cap: 46013.0},
			&TieredDemandAssignmentAdjuster{Bounds: []float64{7321.0, 9041.0}, Rates: []float64{0.9, 0.84}},
			&RoundingDemandAssignmentAdjuster{Step: 0.25},
			&DemandAssignmentBasketSizeOffsetAdjuster{Weight: 0.32},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 31999.2,
	}
}

// DemandAssignmentCoordinator moves demand assignments through their life cycle and keeps a journal of what
// it did.
type DemandAssignmentCoordinator struct {
	Store     DemandAssignmentStore
	Validator *DemandAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandAssignmentEngine
}

func (d *DemandAssignmentCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandAssignmentCoordinator) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand assignment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandAssignmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DemandAssignmentCoordinator) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand assignment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandAssignmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DemandAssignmentCoordinator) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand assignment %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandAssignmentCoordinator) Scan(cutoff int) int {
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

func NewDemandAssignmentCoordinator(store DemandAssignmentStore, clockValue clock.Clock) *DemandAssignmentCoordinator {
	return &DemandAssignmentCoordinator{
		Store:     store,
		Validator: DefaultDemandAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandAssignmentEngine(),
	}
}

func DemandAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeDemandAssignmentCode puts a demand assignment code in its canonical DA- form.
func NormalizeDemandAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DA-") {
		return clean
	}
	return fmt.Sprintf("DA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DemandAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
