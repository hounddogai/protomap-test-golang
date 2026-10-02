package estimate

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

// DelistingCycleStatus where a delisting cycle is in its life cycle.
type DelistingCycleStatus string

const (
	DelistingCycleStatusPlanned    DelistingCycleStatus = "planned"
	DelistingCycleStatusScheduled  DelistingCycleStatus = "scheduled"
	DelistingCycleStatusInProgress DelistingCycleStatus = "in_progress"
	DelistingCycleStatusCompleted  DelistingCycleStatus = "completed"
	DelistingCycleStatusCancelled  DelistingCycleStatus = "cancelled"
)

// DelistingCycle is a delisting cycle. Its code is unique within a tenant.
type DelistingCycle struct {
	Code      string
	Label     string
	StoreID   string
	Aisle     string
	Country   string
	Notes     string
	Weight    float64
	Rate      float64
	Phone     string
	CreatedAt int
	Version   int
	Status    DelistingCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingCycle) IsTerminal() bool {
	switch d.Status {
	case DelistingCycleStatusCancelled:
		return true
	}
	return false
}

func (d *DelistingCycle) CanMoveTo(next DelistingCycleStatus) bool {
	switch d.Status {
	case DelistingCycleStatusPlanned:
		return next == DelistingCycleStatusInProgress || next == DelistingCycleStatusCancelled
	case DelistingCycleStatusScheduled:
		switch next {
		case DelistingCycleStatusCompleted, DelistingCycleStatusCancelled:
			return true
		}
		return false
	case DelistingCycleStatusInProgress:
		return next == DelistingCycleStatusCompleted || next == DelistingCycleStatusCancelled
	case DelistingCycleStatusCompleted:
		switch next {
		case DelistingCycleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingCycle) MoveTo(next DelistingCycleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting cycle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	d.Version += 1
	return nil
}

func (d *DelistingCycle) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DelistingCycle) NetExposure() float64 {
	return math.Round((float64(d.CreatedAt)-d.Weight)*100) / 100
}

func (d *DelistingCycle) Copy() *DelistingCycle {
	return &DelistingCycle{
		Code:      d.Code,
		Label:     d.Label,
		StoreID:   d.StoreID,
		Aisle:     d.Aisle,
		Country:   d.Country,
		Notes:     d.Notes,
		Weight:    d.Weight,
		Rate:      d.Rate,
		Phone:     d.Phone,
		CreatedAt: d.CreatedAt,
		Version:   d.Version,
		Status:    d.Status,
	}
}

func (d *DelistingCycle) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDelistingCycle starts a delisting cycle in status planned.
func NewDelistingCycle(code string, label string) *DelistingCycle {
	return &DelistingCycle{
		Code:      code,
		Label:     label,
		StoreID:   "",
		Aisle:     "",
		Country:   "",
		Notes:     "",
		Weight:    0.0,
		Rate:      0.0,
		Phone:     "",
		CreatedAt: 0,
		Version:   0,
		Status:    DelistingCycleStatusPlanned,
	}
}

// DelistingCycleRule is a rule a delisting cycle must pass. Check returns its problems, or none.
type DelistingCycleRule interface {
	Check(item *DelistingCycle) []string
}

type DelistingCycleRequiredAisleRule struct {
	Message string
}

var _ DelistingCycleRule = (*DelistingCycleRequiredAisleRule)(nil)

func (d *DelistingCycleRequiredAisleRule) Check(item *DelistingCycle) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingCycleCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ DelistingCycleRule = (*DelistingCycleCreatedAtRangeRule)(nil)

func (d *DelistingCycleCreatedAtRangeRule) Check(item *DelistingCycle) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingCycleRequiredCodeRule struct {
	Message string
}

var _ DelistingCycleRule = (*DelistingCycleRequiredCodeRule)(nil)

func (d *DelistingCycleRequiredCodeRule) Check(item *DelistingCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingCycleCodePrefixRule struct {
	Prefix string
}

var _ DelistingCycleRule = (*DelistingCycleCodePrefixRule)(nil)

func (d *DelistingCycleCodePrefixRule) Check(item *DelistingCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DelistingCycleValidator runs every rule of a delisting cycle.
type DelistingCycleValidator struct {
	Rules []DelistingCycleRule
}

func (d *DelistingCycleValidator) Validate(item *DelistingCycle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingCycleValidator) RequireValid(item *DelistingCycle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingCycleValidator) ValidateAll(items []*DelistingCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingCycleValidator() *DelistingCycleValidator {
	return &DelistingCycleValidator{
		Rules: []DelistingCycleRule{
			&DelistingCycleRequiredAisleRule{Message: "delisting cycle needs an entry"},
			&DelistingCycleCreatedAtRangeRule{Min: 32, Max: 64},
			&DelistingCycleRequiredCodeRule{Message: "delisting cycle needs an entry"},
			&DelistingCycleCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DelistingCycleStore keeps delisting cycles by code.
type DelistingCycleStore interface {
	Find(code string) (*DelistingCycle, bool)
	Save(item *DelistingCycle)
	Remove(code string) bool
	List() []*DelistingCycle
}

// MemoryDelistingCycleStore keeps records in memory, in the order they were first saved.
type MemoryDelistingCycleStore struct {
	Items map[string]*DelistingCycle
	Order []string
}

var _ DelistingCycleStore = (*MemoryDelistingCycleStore)(nil)

func (m *MemoryDelistingCycleStore) Find(code string) (*DelistingCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingCycleStore) Save(item *DelistingCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingCycleStore) Remove(code string) bool {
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

func (m *MemoryDelistingCycleStore) List() []*DelistingCycle {
	out := []*DelistingCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingCycleStore() DelistingCycleStore {
	return &MemoryDelistingCycleStore{Items: map[string]*DelistingCycle{}, Order: []string{}}
}

// CachedDelistingCycleStore serves reads from a short-lived cache in front of another store.
type CachedDelistingCycleStore struct {
	Inner  DelistingCycleStore
	Cache  *cache.TTLCache[*DelistingCycle]
	Hits   int
	Misses int
}

var _ DelistingCycleStore = (*CachedDelistingCycleStore)(nil)

func (c *CachedDelistingCycleStore) Find(code string) (*DelistingCycle, bool) {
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

func (c *CachedDelistingCycleStore) Save(item *DelistingCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingCycleStore) List() []*DelistingCycle {
	return c.Inner.List()
}

func NewCachedDelistingCycleStore(inner DelistingCycleStore, ttl int, clockValue clock.Clock) DelistingCycleStore {
	return &CachedDelistingCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingCycleQuery selects delisting cycles. Empty fields match all.
type DelistingCycleQuery struct {
	Country   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (d *DelistingCycleQuery) Matches(item *DelistingCycle) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Weight < d.MinWeight {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingCycleQuery) Apply(items []*DelistingCycle) []*DelistingCycle {
	matched := collections.Filter(items, func(candidate *DelistingCycle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingCycles(store DelistingCycleStore, query *DelistingCycleQuery) []*DelistingCycle {
	return query.Apply(store.List())
}

// DelistingCycleAdjuster is one step of the delisting cycle calculation.
type DelistingCycleAdjuster interface {
	Describe() string
	Adjust(item *DelistingCycle, value float64) float64
}

type RoundingDelistingCycleAdjuster struct {
	Step float64
}

var _ DelistingCycleAdjuster = (*RoundingDelistingCycleAdjuster)(nil)

func (r *RoundingDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingCycleAdjuster) Adjust(item *DelistingCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDelistingCycleAdjuster struct {
	Cap float64
}

var _ DelistingCycleAdjuster = (*CapDelistingCycleAdjuster)(nil)

func (c *CapDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingCycleAdjuster) Adjust(item *DelistingCycle, value float64) float64 {
	return min(value, c.Cap)
}

type DelistingCycleWeightOffsetAdjuster struct {
	Weight float64
}

var _ DelistingCycleAdjuster = (*DelistingCycleWeightOffsetAdjuster)(nil)

func (d *DelistingCycleWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", d.Weight)
}

func (d *DelistingCycleWeightOffsetAdjuster) Adjust(item *DelistingCycle, value float64) float64 {
	return value + item.Weight*d.Weight
}

// DelistingCycleEngine runs the delisting cycle steps in order and keeps a trace of each.
type DelistingCycleEngine struct {
	Steps   []DelistingCycleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingCycleEngine) Compute(item *DelistingCycle) float64 {
	current := item.NetExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingCycleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingCycleEngine) EvaluateAll(items []*DelistingCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingCycleEngine() *DelistingCycleEngine {
	return &DelistingCycleEngine{
		Steps: []DelistingCycleAdjuster{
			&RoundingDelistingCycleAdjuster{Step: 1.0},
			&CapDelistingCycleAdjuster{Cap: 15240.0},
			&DelistingCycleWeightOffsetAdjuster{Weight: 1.42},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 70039.0,
	}
}

// DelistingCycleWorkflow moves delisting cycles through their life cycle and keeps a journal of what it did.
type DelistingCycleWorkflow struct {
	Store     DelistingCycleStore
	Validator *DelistingCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingCycleEngine
}

func (d *DelistingCycleWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingCycleWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting cycle %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingCycleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DelistingCycleWorkflow) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting cycle %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingCycleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DelistingCycleWorkflow) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting cycle %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingCycleWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewDelistingCycleWorkflow(store DelistingCycleStore, clockValue clock.Clock) *DelistingCycleWorkflow {
	return &DelistingCycleWorkflow{
		Store:     store,
		Validator: DefaultDelistingCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingCycleEngine(),
	}
}

// DelistingCycleBudgetFit counts how many amounts fit in a budget of 45715.0, in order.
func DelistingCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45715.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDelistingCycle names the band a delisting cycle score falls in.
func ClassifyDelistingCycle(score float64) string {
	if score < 48.2 {
		return "watch"
	}
	if score < 54.8 {
		return "low"
	}
	if score < 64.6 {
		return "medium"
	}
	if score < 95.9 {
		return "ok"
	}
	return "critical"
}

// NormalizeDelistingCycleCode puts a delisting cycle code in its canonical DC- form.
func NormalizeDelistingCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DC-") {
		return clean
	}
	return fmt.Sprintf("DC-%v", strings.ReplaceAll(clean, " ", "-"))
}
