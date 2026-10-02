package schedule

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

// EndlessAisleDigestStatus where a endless aisle digest is in its life cycle.
type EndlessAisleDigestStatus string

const (
	EndlessAisleDigestStatusPlanned    EndlessAisleDigestStatus = "planned"
	EndlessAisleDigestStatusScheduled  EndlessAisleDigestStatus = "scheduled"
	EndlessAisleDigestStatusInProgress EndlessAisleDigestStatus = "in_progress"
	EndlessAisleDigestStatusCompleted  EndlessAisleDigestStatus = "completed"
	EndlessAisleDigestStatusCancelled  EndlessAisleDigestStatus = "cancelled"
)

// EndlessAisleDigest is a endless aisle digest. Its code is unique within a tenant.
type EndlessAisleDigest struct {
	Code         string
	Label        string
	Minimum      float64
	Name         string
	TaxCode      string
	UpdatedAt    int
	ReorderPoint int
	FloorValue   float64
	ExternalRef  string
	ContactEmail string
	Tags         []string
	Status       EndlessAisleDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleDigest) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleDigestStatusCancelled:
		return true
	}
	return false
}

func (e *EndlessAisleDigest) CanMoveTo(next EndlessAisleDigestStatus) bool {
	switch e.Status {
	case EndlessAisleDigestStatusPlanned:
		return next == EndlessAisleDigestStatusCompleted
	case EndlessAisleDigestStatusScheduled:
		switch next {
		case EndlessAisleDigestStatusCancelled:
			return true
		}
		return false
	case EndlessAisleDigestStatusInProgress:
		return next == EndlessAisleDigestStatusCompleted
	case EndlessAisleDigestStatusCompleted:
		return next == EndlessAisleDigestStatusCancelled
	}
	return false
}

func (e *EndlessAisleDigest) MoveTo(next EndlessAisleDigestStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle digest %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Label)
}

func (e *EndlessAisleDigest) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *EndlessAisleDigest) ProjectedValue() float64 {
	return math.Round((e.FloorValue+float64(e.ReorderPoint))*100) / 100
}

func (e *EndlessAisleDigest) Copy() *EndlessAisleDigest {
	return &EndlessAisleDigest{
		Code:         e.Code,
		Label:        e.Label,
		Minimum:      e.Minimum,
		Name:         e.Name,
		TaxCode:      e.TaxCode,
		UpdatedAt:    e.UpdatedAt,
		ReorderPoint: e.ReorderPoint,
		FloorValue:   e.FloorValue,
		ExternalRef:  e.ExternalRef,
		ContactEmail: e.ContactEmail,
		Tags:         e.Tags,
		Status:       e.Status,
	}
}

func (e *EndlessAisleDigest) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAisleDigest starts a endless aisle digest in status planned.
func NewEndlessAisleDigest(code string, label string) *EndlessAisleDigest {
	return &EndlessAisleDigest{
		Code:         code,
		Label:        label,
		Minimum:      0.0,
		Name:         "",
		TaxCode:      "",
		UpdatedAt:    0,
		ReorderPoint: 0,
		FloorValue:   0.0,
		ExternalRef:  "",
		ContactEmail: "",
		Tags:         []string{},
		Status:       EndlessAisleDigestStatusPlanned,
	}
}

// EndlessAisleDigestRule is a rule a endless aisle digest must pass. Check returns its problems, or none.
type EndlessAisleDigestRule interface {
	Check(item *EndlessAisleDigest) []string
}

type EndlessAisleDigestRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestRequiredCodeRule)(nil)

func (e *EndlessAisleDigestRequiredCodeRule) Check(item *EndlessAisleDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleDigestFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestFloorValueRangeRule)(nil)

func (e *EndlessAisleDigestFloorValueRangeRule) Check(item *EndlessAisleDigest) []string {
	value := item.FloorValue
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleDigestAllowedNameRule struct {
	Allowed []string
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestAllowedNameRule)(nil)

func (e *EndlessAisleDigestAllowedNameRule) Check(item *EndlessAisleDigest) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type EndlessAisleDigestUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestUpdatedAtRangeRule)(nil)

func (e *EndlessAisleDigestUpdatedAtRangeRule) Check(item *EndlessAisleDigest) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestTaxCodeLengthRule)(nil)

func (e *EndlessAisleDigestTaxCodeLengthRule) Check(item *EndlessAisleDigest) []string {
	size := len(item.TaxCode)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleDigestCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleDigestRule = (*EndlessAisleDigestCodeLengthRule)(nil)

func (e *EndlessAisleDigestCodeLengthRule) Check(item *EndlessAisleDigest) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleDigestValidator runs every rule of a endless aisle digest.
type EndlessAisleDigestValidator struct {
	Rules []EndlessAisleDigestRule
}

func (e *EndlessAisleDigestValidator) Validate(item *EndlessAisleDigest) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleDigestValidator) RequireValid(item *EndlessAisleDigest) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleDigestValidator) ValidateAll(items []*EndlessAisleDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleDigestValidator() *EndlessAisleDigestValidator {
	return &EndlessAisleDigestValidator{
		Rules: []EndlessAisleDigestRule{
			&EndlessAisleDigestRequiredCodeRule{Message: "endless aisle digest needs a value"},
			&EndlessAisleDigestFloorValueRangeRule{Min: 2.7, Max: 4631.4},
			&EndlessAisleDigestAllowedNameRule{Allowed: []string{"manual"}},
			&EndlessAisleDigestUpdatedAtRangeRule{Min: 64, Max: 3600},
			&EndlessAisleDigestTaxCodeLengthRule{MaxLength: 80},
			&EndlessAisleDigestCodeLengthRule{MaxLength: 3600},
		},
	}
}

// EndlessAisleDigestStore keeps endless aisle digests by code.
type EndlessAisleDigestStore interface {
	Find(code string) (*EndlessAisleDigest, bool)
	Save(item *EndlessAisleDigest)
	Remove(code string) bool
	List() []*EndlessAisleDigest
}

// MemoryEndlessAisleDigestStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleDigestStore struct {
	Items map[string]*EndlessAisleDigest
	Order []string
}

var _ EndlessAisleDigestStore = (*MemoryEndlessAisleDigestStore)(nil)

func (m *MemoryEndlessAisleDigestStore) Find(code string) (*EndlessAisleDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleDigestStore) Save(item *EndlessAisleDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleDigestStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleDigestStore) List() []*EndlessAisleDigest {
	out := []*EndlessAisleDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleDigestStore() EndlessAisleDigestStore {
	return &MemoryEndlessAisleDigestStore{Items: map[string]*EndlessAisleDigest{}, Order: []string{}}
}

// CachedEndlessAisleDigestStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleDigestStore struct {
	Inner  EndlessAisleDigestStore
	Cache  *cache.TTLCache[*EndlessAisleDigest]
	Hits   int
	Misses int
}

var _ EndlessAisleDigestStore = (*CachedEndlessAisleDigestStore)(nil)

func (c *CachedEndlessAisleDigestStore) Find(code string) (*EndlessAisleDigest, bool) {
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

func (c *CachedEndlessAisleDigestStore) Save(item *EndlessAisleDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleDigestStore) List() []*EndlessAisleDigest {
	return c.Inner.List()
}

func NewCachedEndlessAisleDigestStore(inner EndlessAisleDigestStore, ttl int, clockValue clock.Clock) EndlessAisleDigestStore {
	return &CachedEndlessAisleDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleDigestQuery selects endless aisle digests. Empty fields match all.
type EndlessAisleDigestQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (e *EndlessAisleDigestQuery) Matches(item *EndlessAisleDigest) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.ReorderPoint < e.MinReorderPoint {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleDigestQuery) Apply(items []*EndlessAisleDigest) []*EndlessAisleDigest {
	matched := collections.Filter(items, func(candidate *EndlessAisleDigest) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleDigests(store EndlessAisleDigestStore, query *EndlessAisleDigestQuery) []*EndlessAisleDigest {
	return query.Apply(store.List())
}

// EndlessAisleDigestStep is one step of the endless aisle digest calculation.
type EndlessAisleDigestStep interface {
	Describe() string
	Adjust(item *EndlessAisleDigest, value float64) float64
}

type EndlessAisleDigestReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleDigestStep = (*EndlessAisleDigestReorderPointOffsetAdjuster)(nil)

func (e *EndlessAisleDigestReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", e.Weight)
}

func (e *EndlessAisleDigestReorderPointOffsetAdjuster) Adjust(item *EndlessAisleDigest, value float64) float64 {
	return value + float64(item.ReorderPoint)*e.Weight
}

type TieredEndlessAisleDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleDigestStep = (*TieredEndlessAisleDigestAdjuster)(nil)

func (teada *TieredEndlessAisleDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teada.Bounds))
}

func (teada *TieredEndlessAisleDigestAdjuster) Adjust(item *EndlessAisleDigest, value float64) float64 {
	for index := range len(teada.Bounds) {
		if value <= teada.Bounds[index] && index < len(teada.Rates) {
			return value * teada.Rates[index]
		}
	}
	return value
}

type PercentEndlessAisleDigestAdjuster struct {
	Percent float64
}

var _ EndlessAisleDigestStep = (*PercentEndlessAisleDigestAdjuster)(nil)

func (p *PercentEndlessAisleDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleDigestAdjuster) Adjust(item *EndlessAisleDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapEndlessAisleDigestAdjuster struct {
	Cap float64
}

var _ EndlessAisleDigestStep = (*CapEndlessAisleDigestAdjuster)(nil)

func (c *CapEndlessAisleDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleDigestAdjuster) Adjust(item *EndlessAisleDigest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingEndlessAisleDigestAdjuster struct {
	Step float64
}

var _ EndlessAisleDigestStep = (*RoundingEndlessAisleDigestAdjuster)(nil)

func (r *RoundingEndlessAisleDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleDigestAdjuster) Adjust(item *EndlessAisleDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// EndlessAisleDigestEngine runs the endless aisle digest steps in order and keeps a trace of each.
type EndlessAisleDigestEngine struct {
	Steps   []EndlessAisleDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleDigestEngine) Compute(item *EndlessAisleDigest) float64 {
	current := item.ProjectedValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleDigestEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleDigestEngine) EvaluateAll(items []*EndlessAisleDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAisleDigestEngine() *EndlessAisleDigestEngine {
	return &EndlessAisleDigestEngine{
		Steps: []EndlessAisleDigestStep{
			&EndlessAisleDigestReorderPointOffsetAdjuster{Weight: 1.28},
			&TieredEndlessAisleDigestAdjuster{
				Bounds: []float64{5192.0, 7566.0, 9100.0},
				Rates:  []float64{1.03, 1.19, 0.94},
			},
			&PercentEndlessAisleDigestAdjuster{Percent: -8.6},
			&CapEndlessAisleDigestAdjuster{Cap: 15278.0},
			&RoundingEndlessAisleDigestAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 50164.3,
	}
}

// EndlessAisleDigestService moves endless aisle digests through their life cycle and keeps a journal of what
// it did.
type EndlessAisleDigestService struct {
	Store     EndlessAisleDigestStore
	Validator *EndlessAisleDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleDigestEngine
}

func (e *EndlessAisleDigestService) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleDigestService) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle digest %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleDigestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (e *EndlessAisleDigestService) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle digest %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleDigestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (e *EndlessAisleDigestService) Quote(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle digest %v not found", code)
	}
	result := e.Engine.Compute(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleDigestService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleDigestService(store EndlessAisleDigestStore, clockValue clock.Clock) *EndlessAisleDigestService {
	return &EndlessAisleDigestService{
		Store:     store,
		Validator: DefaultEndlessAisleDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleDigestEngine(),
	}
}

func MergeEndlessAisleDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func EndlessAisleDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
