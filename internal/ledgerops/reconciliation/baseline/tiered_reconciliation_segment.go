package baseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredReconciliationSegmentStatus where a tiered reconciliation segment is in its life cycle.
type TieredReconciliationSegmentStatus string

const (
	TieredReconciliationSegmentStatusRequested TieredReconciliationSegmentStatus = "requested"
	TieredReconciliationSegmentStatusGranted   TieredReconciliationSegmentStatus = "granted"
	TieredReconciliationSegmentStatusRevoked   TieredReconciliationSegmentStatus = "revoked"
	TieredReconciliationSegmentStatusExpired   TieredReconciliationSegmentStatus = "expired"
)

// TieredReconciliationSegment is one tiered reconciliation segment, with what the planners need to act on it.
type TieredReconciliationSegment struct {
	Code     string
	Label    string
	Attempts int
	TaxCode  string
	Segment  string
	Phone    string
	Status   TieredReconciliationSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (trs *TieredReconciliationSegment) IsTerminal() bool {
	switch trs.Status {
	case TieredReconciliationSegmentStatusExpired:
		return true
	}
	return false
}

func (trs *TieredReconciliationSegment) CanMoveTo(next TieredReconciliationSegmentStatus) bool {
	switch trs.Status {
	case TieredReconciliationSegmentStatusRequested:
		switch next {
		case TieredReconciliationSegmentStatusRevoked, TieredReconciliationSegmentStatusExpired:
			return true
		}
		return false
	case TieredReconciliationSegmentStatusGranted:
		switch next {
		case TieredReconciliationSegmentStatusExpired:
			return true
		}
		return false
	case TieredReconciliationSegmentStatusRevoked:
		return next == TieredReconciliationSegmentStatusExpired
	}
	return false
}

func (trs *TieredReconciliationSegment) MoveTo(next TieredReconciliationSegmentStatus) error {
	if !trs.CanMoveTo(next) {
		return fmt.Errorf("tiered reconciliation segment %v cannot move from %v to %v", trs.Code, trs.Status, next)
	}
	trs.Status = next
	return nil
}

func (trs *TieredReconciliationSegment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", trs.Code, trs.Label)
}

func (trs *TieredReconciliationSegment) MeasuredValue() float64 {
	return float64(trs.Attempts)
}

func (trs *TieredReconciliationSegment) Copy() *TieredReconciliationSegment {
	return &TieredReconciliationSegment{
		Code:     trs.Code,
		Label:    trs.Label,
		Attempts: trs.Attempts,
		TaxCode:  trs.TaxCode,
		Segment:  trs.Segment,
		Phone:    trs.Phone,
		Status:   trs.Status,
	}
}

func (trs *TieredReconciliationSegment) GroupKey() string {
	return text.Normalize(trs.Segment)
}

// NewTieredReconciliationSegment starts a tiered reconciliation segment in status requested.
func NewTieredReconciliationSegment(code string, label string) *TieredReconciliationSegment {
	return &TieredReconciliationSegment{
		Code:     code,
		Label:    label,
		Attempts: 0,
		TaxCode:  "",
		Segment:  "",
		Phone:    "",
		Status:   TieredReconciliationSegmentStatusRequested,
	}
}

// TieredReconciliationSegmentRule is a rule a tiered reconciliation segment must pass. Check returns its
// problems, or none.
type TieredReconciliationSegmentRule interface {
	Check(item *TieredReconciliationSegment) []string
}

type TieredReconciliationSegmentSegmentLengthRule struct {
	MaxLength int
}

var _ TieredReconciliationSegmentRule = (*TieredReconciliationSegmentSegmentLengthRule)(nil)

func (trsslr *TieredReconciliationSegmentSegmentLengthRule) Check(item *TieredReconciliationSegment) []string {
	size := len(item.Segment)
	if size > trsslr.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, trsslr.MaxLength)}
	}
	return []string{}
}

type TieredReconciliationSegmentTaxCodeLengthRule struct {
	MaxLength int
}

var _ TieredReconciliationSegmentRule = (*TieredReconciliationSegmentTaxCodeLengthRule)(nil)

func (trstclr *TieredReconciliationSegmentTaxCodeLengthRule) Check(item *TieredReconciliationSegment) []string {
	size := len(item.TaxCode)
	if size > trstclr.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, trstclr.MaxLength)}
	}
	return []string{}
}

type TieredReconciliationSegmentCodeLengthRule struct {
	MaxLength int
}

var _ TieredReconciliationSegmentRule = (*TieredReconciliationSegmentCodeLengthRule)(nil)

func (trsclr *TieredReconciliationSegmentCodeLengthRule) Check(item *TieredReconciliationSegment) []string {
	size := len(item.Code)
	if size > trsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trsclr.MaxLength)}
	}
	return []string{}
}

// TieredReconciliationSegmentValidator runs every rule of a tiered reconciliation segment.
type TieredReconciliationSegmentValidator struct {
	Rules []TieredReconciliationSegmentRule
}

func (trsv *TieredReconciliationSegmentValidator) Validate(item *TieredReconciliationSegment) []string {
	problems := []string{}
	for _, rule := range trsv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (trsv *TieredReconciliationSegmentValidator) RequireValid(item *TieredReconciliationSegment) error {
	problems := trsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (trsv *TieredReconciliationSegmentValidator) ValidateAll(items []*TieredReconciliationSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredReconciliationSegmentValidator() *TieredReconciliationSegmentValidator {
	return &TieredReconciliationSegmentValidator{
		Rules: []TieredReconciliationSegmentRule{
			&TieredReconciliationSegmentSegmentLengthRule{MaxLength: 255},
			&TieredReconciliationSegmentTaxCodeLengthRule{MaxLength: 86400},
			&TieredReconciliationSegmentCodeLengthRule{MaxLength: 1000},
		},
	}
}

// TieredReconciliationSegmentStore keeps tiered reconciliation segments by code.
type TieredReconciliationSegmentStore interface {
	Find(code string) (*TieredReconciliationSegment, bool)
	Save(item *TieredReconciliationSegment)
	Remove(code string) bool
	List() []*TieredReconciliationSegment
}

// MemoryTieredReconciliationSegmentStore keeps records in memory, in the order they were first saved.
type MemoryTieredReconciliationSegmentStore struct {
	Items map[string]*TieredReconciliationSegment
	Order []string
}

var _ TieredReconciliationSegmentStore = (*MemoryTieredReconciliationSegmentStore)(nil)

func (m *MemoryTieredReconciliationSegmentStore) Find(code string) (*TieredReconciliationSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredReconciliationSegmentStore) Save(item *TieredReconciliationSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredReconciliationSegmentStore) Remove(code string) bool {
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

func (m *MemoryTieredReconciliationSegmentStore) List() []*TieredReconciliationSegment {
	out := []*TieredReconciliationSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredReconciliationSegmentStore() TieredReconciliationSegmentStore {
	return &MemoryTieredReconciliationSegmentStore{
		Items: map[string]*TieredReconciliationSegment{},
		Order: []string{},
	}
}

// CachedTieredReconciliationSegmentStore serves reads from a short-lived cache in front of another store.
type CachedTieredReconciliationSegmentStore struct {
	Inner  TieredReconciliationSegmentStore
	Cache  *cache.TTLCache[*TieredReconciliationSegment]
	Hits   int
	Misses int
}

var _ TieredReconciliationSegmentStore = (*CachedTieredReconciliationSegmentStore)(nil)

func (c *CachedTieredReconciliationSegmentStore) Find(code string) (*TieredReconciliationSegment, bool) {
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

func (c *CachedTieredReconciliationSegmentStore) Save(item *TieredReconciliationSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredReconciliationSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredReconciliationSegmentStore) List() []*TieredReconciliationSegment {
	return c.Inner.List()
}

func NewCachedTieredReconciliationSegmentStore(inner TieredReconciliationSegmentStore, ttl int, clockValue clock.Clock) TieredReconciliationSegmentStore {
	return &CachedTieredReconciliationSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredReconciliationSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredReconciliationSegmentQuery selects tiered reconciliation segments. Empty fields match all.
type TieredReconciliationSegmentQuery struct {
	Segment     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (trsq *TieredReconciliationSegmentQuery) Matches(item *TieredReconciliationSegment) bool {
	if trsq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(trsq.Segment) {
		return false
	}
	if item.Attempts < trsq.MinAttempts {
		return false
	}
	if len(trsq.Statuses) > 0 && !slices.Contains(trsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (trsq *TieredReconciliationSegmentQuery) Apply(items []*TieredReconciliationSegment) []*TieredReconciliationSegment {
	matched := collections.Filter(items, func(candidate *TieredReconciliationSegment) bool { return trsq.Matches(candidate) })
	if trsq.Limit > 0 && len(matched) > trsq.Limit {
		return collections.Take(matched, trsq.Limit)
	}
	return matched
}

func FindTieredReconciliationSegments(store TieredReconciliationSegmentStore, query *TieredReconciliationSegmentQuery) []*TieredReconciliationSegment {
	return query.Apply(store.List())
}

// TieredReconciliationSegmentFactor is one step of the tiered reconciliation segment calculation.
type TieredReconciliationSegmentFactor interface {
	Describe() string
	Adjust(item *TieredReconciliationSegment, value float64) float64
}

type SegmentTieredReconciliationSegmentAdjuster struct {
	Factors map[string]float64
}

var _ TieredReconciliationSegmentFactor = (*SegmentTieredReconciliationSegmentAdjuster)(nil)

func (s *SegmentTieredReconciliationSegmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentTieredReconciliationSegmentAdjuster) Adjust(item *TieredReconciliationSegment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumTieredReconciliationSegmentAdjuster struct {
	Minimum float64
}

var _ TieredReconciliationSegmentFactor = (*MinimumTieredReconciliationSegmentAdjuster)(nil)

func (m *MinimumTieredReconciliationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredReconciliationSegmentAdjuster) Adjust(item *TieredReconciliationSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredReconciliationSegmentAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ TieredReconciliationSegmentFactor = (*TieredReconciliationSegmentAttemptsOffsetAdjuster)(nil)

func (trsaoa *TieredReconciliationSegmentAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", trsaoa.Weight)
}

func (trsaoa *TieredReconciliationSegmentAttemptsOffsetAdjuster) Adjust(item *TieredReconciliationSegment, value float64) float64 {
	return value + float64(item.Attempts)*trsaoa.Weight
}

type TieredTieredReconciliationSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredReconciliationSegmentFactor = (*TieredTieredReconciliationSegmentAdjuster)(nil)

func (ttrsa *TieredTieredReconciliationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttrsa.Bounds))
}

func (ttrsa *TieredTieredReconciliationSegmentAdjuster) Adjust(item *TieredReconciliationSegment, value float64) float64 {
	for index := range len(ttrsa.Bounds) {
		if value <= ttrsa.Bounds[index] && index < len(ttrsa.Rates) {
			return value * ttrsa.Rates[index]
		}
	}
	return value
}

// TieredReconciliationSegmentEngine runs the tiered reconciliation segment steps in order and keeps a trace
// of each.
type TieredReconciliationSegmentEngine struct {
	Steps   []TieredReconciliationSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (trse *TieredReconciliationSegmentEngine) Price(item *TieredReconciliationSegment) float64 {
	current := item.MeasuredValue()
	trse.Trace = []string{}
	for _, step := range trse.Steps {
		next := step.Adjust(item, current)
		trse.Trace = append(trse.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, trse.Floor, trse.Ceiling)
}

func (trse *TieredReconciliationSegmentEngine) Explain() string {
	return strings.Join(trse.Trace, "\n")
}

func (trse *TieredReconciliationSegmentEngine) EvaluateAll(items []*TieredReconciliationSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = trse.Price(item)
	}
	return results
}

func DefaultTieredReconciliationSegmentEngine() *TieredReconciliationSegmentEngine {
	return &TieredReconciliationSegmentEngine{
		Steps: []TieredReconciliationSegmentFactor{
			&SegmentTieredReconciliationSegmentAdjuster{Factors: map[string]float64{"retail": 0.74}},
			&MinimumTieredReconciliationSegmentAdjuster{Minimum: 48.9},
			&TieredReconciliationSegmentAttemptsOffsetAdjuster{Weight: 1.97},
			&TieredTieredReconciliationSegmentAdjuster{
				Bounds: []float64{553.0, 6931.0, 9258.0},
				Rates:  []float64{0.98, 0.82, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 75261.8,
	}
}

// TieredReconciliationSegmentCoordinator moves tiered reconciliation segments through their life cycle and
// keeps a journal of what it did.
type TieredReconciliationSegmentCoordinator struct {
	Store     TieredReconciliationSegmentStore
	Validator *TieredReconciliationSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredReconciliationSegmentEngine
}

func (trsc *TieredReconciliationSegmentCoordinator) note(message string) {
	trsc.Journal = append(trsc.Journal, fmt.Sprintf("%v %v", trsc.Clock.Now(), message))
}

func (trsc *TieredReconciliationSegmentCoordinator) Advance(code string) error {
	item, ok := trsc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered reconciliation segment %v not found", code)
	}
	if err := trsc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredReconciliationSegmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	trsc.Store.Save(item)
	trsc.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (trsc *TieredReconciliationSegmentCoordinator) Retire(code string, reason string) error {
	item, ok := trsc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered reconciliation segment %v not found", code)
	}
	if item.IsTerminal() {
		trsc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredReconciliationSegmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	trsc.Store.Save(item)
	trsc.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (trsc *TieredReconciliationSegmentCoordinator) Quote(code string) (float64, error) {
	item, ok := trsc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered reconciliation segment %v not found", code)
	}
	result := trsc.Engine.Price(item)
	trsc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (trsc *TieredReconciliationSegmentCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range trsc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := trsc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		trsc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredReconciliationSegmentCoordinator(store TieredReconciliationSegmentStore, clockValue clock.Clock) *TieredReconciliationSegmentCoordinator {
	return &TieredReconciliationSegmentCoordinator{
		Store:     store,
		Validator: DefaultTieredReconciliationSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredReconciliationSegmentEngine(),
	}
}

func TieredReconciliationSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTieredReconciliationSegment runs the default retry policy against a probe that succeeds late.
func ProbeTieredReconciliationSegment() int {
	policy := retry.DefaultPolicy("tiered-reconciliation-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyTieredReconciliationSegment names the band a tiered reconciliation segment score falls in.
func ClassifyTieredReconciliationSegment(score float64) string {
	if score < 39.4 {
		return "low"
	}
	if score < 93.8 {
		return "minimal"
	}
	return "high"
}
