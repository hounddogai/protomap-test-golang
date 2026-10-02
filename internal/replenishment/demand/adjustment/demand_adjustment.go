// Package adjustment holds the demand adjustment records of replenishment's demand work, and the rules,
// stores, and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandAdjustmentStatus where a demand adjustment is in its life cycle.
type DemandAdjustmentStatus string

const (
	DemandAdjustmentStatusOpen     DemandAdjustmentStatus = "open"
	DemandAdjustmentStatusInReview DemandAdjustmentStatus = "in_review"
	DemandAdjustmentStatusResolved DemandAdjustmentStatus = "resolved"
	DemandAdjustmentStatusReopened DemandAdjustmentStatus = "reopened"
	DemandAdjustmentStatusArchived DemandAdjustmentStatus = "archived"
)

// DemandAdjustment is the record of a demand adjustment and its current status.
type DemandAdjustment struct {
	Code      string
	Name      string
	ShelfCode string
	PackSize  int
	Threshold float64
	Approved  bool
	ExpiresAt int
	Status    DemandAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandAdjustment) IsTerminal() bool {
	switch d.Status {
	case DemandAdjustmentStatusArchived:
		return true
	}
	return false
}

func (d *DemandAdjustment) CanMoveTo(next DemandAdjustmentStatus) bool {
	switch d.Status {
	case DemandAdjustmentStatusOpen:
		return next == DemandAdjustmentStatusReopened
	case DemandAdjustmentStatusInReview:
		return next == DemandAdjustmentStatusReopened
	case DemandAdjustmentStatusResolved:
		switch next {
		case DemandAdjustmentStatusReopened:
			return true
		}
		return false
	case DemandAdjustmentStatusReopened:
		return next == DemandAdjustmentStatusArchived
	}
	return false
}

func (d *DemandAdjustment) MoveTo(next DemandAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DemandAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DemandAdjustment) AdjustedExposure() float64 {
	return math.Round((float64(d.PackSize)-float64(d.ExpiresAt))*100) / 100
}

func (d *DemandAdjustment) Copy() *DemandAdjustment {
	return &DemandAdjustment{
		Code:      d.Code,
		Name:      d.Name,
		ShelfCode: d.ShelfCode,
		PackSize:  d.PackSize,
		Threshold: d.Threshold,
		Approved:  d.Approved,
		ExpiresAt: d.ExpiresAt,
		Status:    d.Status,
	}
}

func (d *DemandAdjustment) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDemandAdjustment starts a demand adjustment in status open.
func NewDemandAdjustment(code string, name string) *DemandAdjustment {
	return &DemandAdjustment{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		PackSize:  0,
		Threshold: 0.0,
		Approved:  false,
		ExpiresAt: 0,
		Status:    DemandAdjustmentStatusOpen,
	}
}

// DemandAdjustmentRule is a rule a demand adjustment must pass. Check returns its problems, or none.
type DemandAdjustmentRule interface {
	Check(item *DemandAdjustment) []string
}

type DemandAdjustmentRequiredNameRule struct {
	Message string
}

var _ DemandAdjustmentRule = (*DemandAdjustmentRequiredNameRule)(nil)

func (d *DemandAdjustmentRequiredNameRule) Check(item *DemandAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ DemandAdjustmentRule = (*DemandAdjustmentCodeLengthRule)(nil)

func (d *DemandAdjustmentCodeLengthRule) Check(item *DemandAdjustment) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandAdjustmentShelfCodeLengthRule struct {
	MaxLength int
}

var _ DemandAdjustmentRule = (*DemandAdjustmentShelfCodeLengthRule)(nil)

func (d *DemandAdjustmentShelfCodeLengthRule) Check(item *DemandAdjustment) []string {
	size := len(item.ShelfCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ DemandAdjustmentRule = (*DemandAdjustmentNameLengthRule)(nil)

func (d *DemandAdjustmentNameLengthRule) Check(item *DemandAdjustment) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DemandAdjustmentValidator runs every rule of a demand adjustment.
type DemandAdjustmentValidator struct {
	Rules []DemandAdjustmentRule
}

func (d *DemandAdjustmentValidator) Validate(item *DemandAdjustment) []string {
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

func (d *DemandAdjustmentValidator) RequireValid(item *DemandAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandAdjustmentValidator) ValidateAll(items []*DemandAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandAdjustmentValidator() *DemandAdjustmentValidator {
	return &DemandAdjustmentValidator{
		Rules: []DemandAdjustmentRule{
			&DemandAdjustmentRequiredNameRule{Message: "demand adjustment needs an entry"},
			&DemandAdjustmentCodeLengthRule{MaxLength: 1000},
			&DemandAdjustmentShelfCodeLengthRule{MaxLength: 86400},
			&DemandAdjustmentNameLengthRule{MaxLength: 64},
		},
	}
}

// DemandAdjustmentStore keeps demand adjustments by code.
type DemandAdjustmentStore interface {
	Find(code string) (*DemandAdjustment, bool)
	Save(item *DemandAdjustment)
	Remove(code string) bool
	List() []*DemandAdjustment
}

// MemoryDemandAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryDemandAdjustmentStore struct {
	Items map[string]*DemandAdjustment
	Order []string
}

var _ DemandAdjustmentStore = (*MemoryDemandAdjustmentStore)(nil)

func (m *MemoryDemandAdjustmentStore) Find(code string) (*DemandAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandAdjustmentStore) Save(item *DemandAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryDemandAdjustmentStore) List() []*DemandAdjustment {
	out := []*DemandAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandAdjustmentStore() DemandAdjustmentStore {
	return &MemoryDemandAdjustmentStore{Items: map[string]*DemandAdjustment{}, Order: []string{}}
}

// CachedDemandAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedDemandAdjustmentStore struct {
	Inner  DemandAdjustmentStore
	Cache  *cache.TTLCache[*DemandAdjustment]
	Hits   int
	Misses int
}

var _ DemandAdjustmentStore = (*CachedDemandAdjustmentStore)(nil)

func (c *CachedDemandAdjustmentStore) Find(code string) (*DemandAdjustment, bool) {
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

func (c *CachedDemandAdjustmentStore) Save(item *DemandAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandAdjustmentStore) List() []*DemandAdjustment {
	return c.Inner.List()
}

func NewCachedDemandAdjustmentStore(inner DemandAdjustmentStore, ttl int, clockValue clock.Clock) DemandAdjustmentStore {
	return &CachedDemandAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandAdjustmentQuery selects demand adjustments. Empty fields match all.
type DemandAdjustmentQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (d *DemandAdjustmentQuery) Matches(item *DemandAdjustment) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.ExpiresAt < d.MinExpiresAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandAdjustmentQuery) Apply(items []*DemandAdjustment) []*DemandAdjustment {
	matched := collections.Filter(items, func(candidate *DemandAdjustment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandAdjustments(store DemandAdjustmentStore, query *DemandAdjustmentQuery) []*DemandAdjustment {
	return query.Apply(store.List())
}

// DemandAdjustmentFactor is one step of the demand adjustment calculation.
type DemandAdjustmentFactor interface {
	Describe() string
	Adjust(item *DemandAdjustment, value float64) float64
}

type NameDemandAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ DemandAdjustmentFactor = (*NameDemandAdjustmentAdjuster)(nil)

func (n *NameDemandAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameDemandAdjustmentAdjuster) Adjust(item *DemandAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDemandAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandAdjustmentFactor = (*TieredDemandAdjustmentAdjuster)(nil)

func (tdaa *TieredDemandAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDemandAdjustmentAdjuster) Adjust(item *DemandAdjustment, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type MinimumDemandAdjustmentAdjuster struct {
	Minimum float64
}

var _ DemandAdjustmentFactor = (*MinimumDemandAdjustmentAdjuster)(nil)

func (m *MinimumDemandAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandAdjustmentAdjuster) Adjust(item *DemandAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDemandAdjustmentAdjuster struct {
	Cap float64
}

var _ DemandAdjustmentFactor = (*CapDemandAdjustmentAdjuster)(nil)

func (c *CapDemandAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandAdjustmentAdjuster) Adjust(item *DemandAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// DemandAdjustmentEngine runs the demand adjustment steps in order and keeps a trace of each.
type DemandAdjustmentEngine struct {
	Steps   []DemandAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandAdjustmentEngine) Compute(item *DemandAdjustment) float64 {
	current := item.AdjustedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandAdjustmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandAdjustmentEngine) EvaluateAll(items []*DemandAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDemandAdjustmentEngine() *DemandAdjustmentEngine {
	return &DemandAdjustmentEngine{
		Steps: []DemandAdjustmentFactor{
			&NameDemandAdjustmentAdjuster{
				Factors: map[string]float64{"south": 0.8, "east": 1.29, "online": 1.37},
			},
			&TieredDemandAdjustmentAdjuster{
				Bounds: []float64{2673.0, 4218.0, 6340.0},
				Rates:  []float64{0.89, 1.12, 0.87},
			},
			&MinimumDemandAdjustmentAdjuster{Minimum: 17.6},
			&CapDemandAdjustmentAdjuster{Cap: 34258.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 45647.0,
	}
}

// DemandAdjustmentCoordinator moves demand adjustments through their life cycle and keeps a journal of what
// it did.
type DemandAdjustmentCoordinator struct {
	Store     DemandAdjustmentStore
	Validator *DemandAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandAdjustmentEngine
}

func (d *DemandAdjustmentCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandAdjustmentCoordinator) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand adjustment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DemandAdjustmentCoordinator) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand adjustment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DemandAdjustmentCoordinator) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand adjustment %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandAdjustmentCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewDemandAdjustmentCoordinator(store DemandAdjustmentStore, clockValue clock.Clock) *DemandAdjustmentCoordinator {
	return &DemandAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultDemandAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandAdjustmentEngine(),
	}
}

func DemandAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeDemandAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
