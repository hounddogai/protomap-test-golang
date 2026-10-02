// Package zonecheckpoint holds the manual price zone checkpoint records of pricingops's price zone work, and
// the rules, stores, and calculations around them.
package zonecheckpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualPriceZoneCheckpointStatus where a manual price zone checkpoint is in its life cycle.
type ManualPriceZoneCheckpointStatus string

const (
	ManualPriceZoneCheckpointStatusCreated   ManualPriceZoneCheckpointStatus = "created"
	ManualPriceZoneCheckpointStatusValidated ManualPriceZoneCheckpointStatus = "validated"
	ManualPriceZoneCheckpointStatusPublished ManualPriceZoneCheckpointStatus = "published"
	ManualPriceZoneCheckpointStatusRetired   ManualPriceZoneCheckpointStatus = "retired"
)

// ManualPriceZoneCheckpoint is a manual price zone checkpoint as the price zone team keeps it.
type ManualPriceZoneCheckpoint struct {
	Code       string
	Label      string
	Discount   float64
	Amount     float64
	UnitPrice  float64
	BasketSize int
	Archived   bool
	Margin     float64
	Status     ManualPriceZoneCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPriceZoneCheckpoint) IsTerminal() bool {
	switch m.Status {
	case ManualPriceZoneCheckpointStatusRetired:
		return true
	}
	return false
}

func (m *ManualPriceZoneCheckpoint) CanMoveTo(next ManualPriceZoneCheckpointStatus) bool {
	switch m.Status {
	case ManualPriceZoneCheckpointStatusCreated:
		return next == ManualPriceZoneCheckpointStatusPublished
	case ManualPriceZoneCheckpointStatusValidated:
		switch next {
		case ManualPriceZoneCheckpointStatusPublished, ManualPriceZoneCheckpointStatusRetired:
			return true
		}
		return false
	case ManualPriceZoneCheckpointStatusPublished:
		switch next {
		case ManualPriceZoneCheckpointStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualPriceZoneCheckpoint) MoveTo(next ManualPriceZoneCheckpointStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual price zone checkpoint %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualPriceZoneCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *ManualPriceZoneCheckpoint) ProjectedExposure() float64 {
	return math.Round((float64(m.BasketSize)-m.Amount)*100) / 100
}

func (m *ManualPriceZoneCheckpoint) Copy() *ManualPriceZoneCheckpoint {
	return &ManualPriceZoneCheckpoint{
		Code:       m.Code,
		Label:      m.Label,
		Discount:   m.Discount,
		Amount:     m.Amount,
		UnitPrice:  m.UnitPrice,
		BasketSize: m.BasketSize,
		Archived:   m.Archived,
		Margin:     m.Margin,
		Status:     m.Status,
	}
}

func (m *ManualPriceZoneCheckpoint) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualPriceZoneCheckpoint starts a manual price zone checkpoint in status created.
func NewManualPriceZoneCheckpoint(code string, label string) *ManualPriceZoneCheckpoint {
	return &ManualPriceZoneCheckpoint{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		Amount:     0.0,
		UnitPrice:  0.0,
		BasketSize: 0,
		Archived:   false,
		Margin:     0.0,
		Status:     ManualPriceZoneCheckpointStatusCreated,
	}
}

// ManualPriceZoneCheckpointRule is a rule a manual price zone checkpoint must pass. Check returns its
// problems, or none.
type ManualPriceZoneCheckpointRule interface {
	Check(item *ManualPriceZoneCheckpoint) []string
}

type ManualPriceZoneCheckpointAllowedLabelRule struct {
	Allowed []string
}

var _ ManualPriceZoneCheckpointRule = (*ManualPriceZoneCheckpointAllowedLabelRule)(nil)

func (m *ManualPriceZoneCheckpointAllowedLabelRule) Check(item *ManualPriceZoneCheckpoint) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is not allowed", item.Label)}
	}
	return []string{}
}

type ManualPriceZoneCheckpointRequiredLabelRule struct {
	Message string
}

var _ ManualPriceZoneCheckpointRule = (*ManualPriceZoneCheckpointRequiredLabelRule)(nil)

func (m *ManualPriceZoneCheckpointRequiredLabelRule) Check(item *ManualPriceZoneCheckpoint) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPriceZoneCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ ManualPriceZoneCheckpointRule = (*ManualPriceZoneCheckpointLabelLengthRule)(nil)

func (m *ManualPriceZoneCheckpointLabelLengthRule) Check(item *ManualPriceZoneCheckpoint) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPriceZoneCheckpointArchivedGuardRule struct {
	Limit float64
}

var _ ManualPriceZoneCheckpointRule = (*ManualPriceZoneCheckpointArchivedGuardRule)(nil)

func (m *ManualPriceZoneCheckpointArchivedGuardRule) Check(item *ManualPriceZoneCheckpoint) []string {
	if item.Archived && item.Discount > m.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while archived", item.Discount, m.Limit)}
	}
	return []string{}
}

type ManualPriceZoneCheckpointDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ManualPriceZoneCheckpointRule = (*ManualPriceZoneCheckpointDiscountRangeRule)(nil)

func (m *ManualPriceZoneCheckpointDiscountRangeRule) Check(item *ManualPriceZoneCheckpoint) []string {
	value := item.Discount
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// ManualPriceZoneCheckpointValidator runs every rule of a manual price zone checkpoint.
type ManualPriceZoneCheckpointValidator struct {
	Rules []ManualPriceZoneCheckpointRule
}

func (m *ManualPriceZoneCheckpointValidator) Validate(item *ManualPriceZoneCheckpoint) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualPriceZoneCheckpointValidator) RequireValid(item *ManualPriceZoneCheckpoint) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPriceZoneCheckpointValidator) ValidateAll(items []*ManualPriceZoneCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPriceZoneCheckpointValidator() *ManualPriceZoneCheckpointValidator {
	return &ManualPriceZoneCheckpointValidator{
		Rules: []ManualPriceZoneCheckpointRule{
			&ManualPriceZoneCheckpointAllowedLabelRule{Allowed: []string{}},
			&ManualPriceZoneCheckpointRequiredLabelRule{Message: "manual price zone checkpoint needs an entry"},
			&ManualPriceZoneCheckpointLabelLengthRule{MaxLength: 16},
			&ManualPriceZoneCheckpointArchivedGuardRule{Limit: 4.6},
			&ManualPriceZoneCheckpointDiscountRangeRule{Min: 3.9, Max: 1599.4},
		},
	}
}

// ManualPriceZoneCheckpointStore keeps manual price zone checkpoints by code.
type ManualPriceZoneCheckpointStore interface {
	Find(code string) (*ManualPriceZoneCheckpoint, bool)
	Save(item *ManualPriceZoneCheckpoint)
	Remove(code string) bool
	List() []*ManualPriceZoneCheckpoint
}

// MemoryManualPriceZoneCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryManualPriceZoneCheckpointStore struct {
	Items map[string]*ManualPriceZoneCheckpoint
	Order []string
}

var _ ManualPriceZoneCheckpointStore = (*MemoryManualPriceZoneCheckpointStore)(nil)

func (m *MemoryManualPriceZoneCheckpointStore) Find(code string) (*ManualPriceZoneCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualPriceZoneCheckpointStore) Save(item *ManualPriceZoneCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualPriceZoneCheckpointStore) Remove(code string) bool {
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

func (m *MemoryManualPriceZoneCheckpointStore) List() []*ManualPriceZoneCheckpoint {
	out := []*ManualPriceZoneCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualPriceZoneCheckpointStore() ManualPriceZoneCheckpointStore {
	return &MemoryManualPriceZoneCheckpointStore{
		Items: map[string]*ManualPriceZoneCheckpoint{},
		Order: []string{},
	}
}

// CachedManualPriceZoneCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedManualPriceZoneCheckpointStore struct {
	Inner  ManualPriceZoneCheckpointStore
	Cache  *cache.TTLCache[*ManualPriceZoneCheckpoint]
	Hits   int
	Misses int
}

var _ ManualPriceZoneCheckpointStore = (*CachedManualPriceZoneCheckpointStore)(nil)

func (c *CachedManualPriceZoneCheckpointStore) Find(code string) (*ManualPriceZoneCheckpoint, bool) {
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

func (c *CachedManualPriceZoneCheckpointStore) Save(item *ManualPriceZoneCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualPriceZoneCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualPriceZoneCheckpointStore) List() []*ManualPriceZoneCheckpoint {
	return c.Inner.List()
}

func NewCachedManualPriceZoneCheckpointStore(inner ManualPriceZoneCheckpointStore, ttl int, clockValue clock.Clock) ManualPriceZoneCheckpointStore {
	return &CachedManualPriceZoneCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualPriceZoneCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualPriceZoneCheckpointQuery selects manual price zone checkpoints. Empty fields match all.
type ManualPriceZoneCheckpointQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (m *ManualPriceZoneCheckpointQuery) Matches(item *ManualPriceZoneCheckpoint) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Discount < m.MinDiscount {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualPriceZoneCheckpointQuery) Apply(items []*ManualPriceZoneCheckpoint) []*ManualPriceZoneCheckpoint {
	matched := collections.Filter(items, func(candidate *ManualPriceZoneCheckpoint) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualPriceZoneCheckpoints(store ManualPriceZoneCheckpointStore, query *ManualPriceZoneCheckpointQuery) []*ManualPriceZoneCheckpoint {
	return query.Apply(store.List())
}

// ManualPriceZoneCheckpointStep is one step of the manual price zone checkpoint calculation.
type ManualPriceZoneCheckpointStep interface {
	Describe() string
	Adjust(item *ManualPriceZoneCheckpoint, value float64) float64
}

type ManualPriceZoneCheckpointBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ ManualPriceZoneCheckpointStep = (*ManualPriceZoneCheckpointBasketSizeOffsetAdjuster)(nil)

func (m *ManualPriceZoneCheckpointBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", m.Weight)
}

func (m *ManualPriceZoneCheckpointBasketSizeOffsetAdjuster) Adjust(item *ManualPriceZoneCheckpoint, value float64) float64 {
	return value + float64(item.BasketSize)*m.Weight
}

type PercentManualPriceZoneCheckpointAdjuster struct {
	Percent float64
}

var _ ManualPriceZoneCheckpointStep = (*PercentManualPriceZoneCheckpointAdjuster)(nil)

func (p *PercentManualPriceZoneCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualPriceZoneCheckpointAdjuster) Adjust(item *ManualPriceZoneCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapManualPriceZoneCheckpointAdjuster struct {
	Cap float64
}

var _ ManualPriceZoneCheckpointStep = (*CapManualPriceZoneCheckpointAdjuster)(nil)

func (c *CapManualPriceZoneCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualPriceZoneCheckpointAdjuster) Adjust(item *ManualPriceZoneCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

// ManualPriceZoneCheckpointEngine runs the manual price zone checkpoint steps in order and keeps a trace of
// each.
type ManualPriceZoneCheckpointEngine struct {
	Steps   []ManualPriceZoneCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualPriceZoneCheckpointEngine) Evaluate(item *ManualPriceZoneCheckpoint) float64 {
	current := item.ProjectedExposure()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualPriceZoneCheckpointEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualPriceZoneCheckpointEngine) EvaluateAll(items []*ManualPriceZoneCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualPriceZoneCheckpointEngine() *ManualPriceZoneCheckpointEngine {
	return &ManualPriceZoneCheckpointEngine{
		Steps: []ManualPriceZoneCheckpointStep{
			&ManualPriceZoneCheckpointBasketSizeOffsetAdjuster{Weight: 1.21},
			&PercentManualPriceZoneCheckpointAdjuster{Percent: 24.3},
			&CapManualPriceZoneCheckpointAdjuster{Cap: 20220.0},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 36878.1,
	}
}

// ManualPriceZoneCheckpointService moves manual price zone checkpoints through their life cycle and keeps a
// journal of what it did.
type ManualPriceZoneCheckpointService struct {
	Store     ManualPriceZoneCheckpointStore
	Validator *ManualPriceZoneCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualPriceZoneCheckpointEngine
}

func (m *ManualPriceZoneCheckpointService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualPriceZoneCheckpointService) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual price zone checkpoint %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualPriceZoneCheckpointStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *ManualPriceZoneCheckpointService) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual price zone checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualPriceZoneCheckpointStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *ManualPriceZoneCheckpointService) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual price zone checkpoint %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualPriceZoneCheckpointService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualPriceZoneCheckpointService(store ManualPriceZoneCheckpointStore, clockValue clock.Clock) *ManualPriceZoneCheckpointService {
	return &ManualPriceZoneCheckpointService{
		Store:     store,
		Validator: DefaultManualPriceZoneCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualPriceZoneCheckpointEngine(),
	}
}

// NormalizeManualPriceZoneCheckpointCode puts a manual price zone checkpoint code in its canonical MPZC-
// form.
func NormalizeManualPriceZoneCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MPZC-") {
		return clean
	}
	return fmt.Sprintf("MPZC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualPriceZoneCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeManualPriceZoneCheckpoint() int {
	policy := retry.DefaultPolicy("manual-price-zone-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
