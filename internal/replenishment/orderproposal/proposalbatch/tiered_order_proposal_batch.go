// Package proposalbatch holds the tiered order proposal batch records of replenishment's order proposal work,
// and the rules, stores, and calculations around them.
package proposalbatch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredOrderProposalBatchStatus where a tiered order proposal batch is in its life cycle.
type TieredOrderProposalBatchStatus string

const (
	TieredOrderProposalBatchStatusCreated   TieredOrderProposalBatchStatus = "created"
	TieredOrderProposalBatchStatusValidated TieredOrderProposalBatchStatus = "validated"
	TieredOrderProposalBatchStatusPublished TieredOrderProposalBatchStatus = "published"
	TieredOrderProposalBatchStatusRetired   TieredOrderProposalBatchStatus = "retired"
)

// TieredOrderProposalBatch is the record of a tiered order proposal batch and its current status.
type TieredOrderProposalBatch struct {
	Code       string
	Name       string
	Cost       float64
	WindowDays int
	Aisle      string
	Unit       string
	BatchSize  int
	StartsAt   int
	Margin     float64
	Approved   bool
	Status     TieredOrderProposalBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (topb *TieredOrderProposalBatch) IsTerminal() bool {
	switch topb.Status {
	case TieredOrderProposalBatchStatusRetired:
		return true
	}
	return false
}

func (topb *TieredOrderProposalBatch) CanMoveTo(next TieredOrderProposalBatchStatus) bool {
	switch topb.Status {
	case TieredOrderProposalBatchStatusCreated:
		return next == TieredOrderProposalBatchStatusValidated
	case TieredOrderProposalBatchStatusValidated:
		switch next {
		case TieredOrderProposalBatchStatusPublished, TieredOrderProposalBatchStatusRetired:
			return true
		}
		return false
	case TieredOrderProposalBatchStatusPublished:
		return next == TieredOrderProposalBatchStatusRetired
	}
	return false
}

func (topb *TieredOrderProposalBatch) MoveTo(next TieredOrderProposalBatchStatus) error {
	if !topb.CanMoveTo(next) {
		return fmt.Errorf("tiered order proposal batch %v cannot move from %v to %v", topb.Code, topb.Status, next)
	}
	topb.Status = next
	topb.StartsAt = int(time.Now().Unix())
	return nil
}

func (topb *TieredOrderProposalBatch) Label() string {
	return fmt.Sprintf("%v / %v", topb.Code, topb.Name)
}

func (topb *TieredOrderProposalBatch) NetLoad() float64 {
	return math.Round((float64(topb.WindowDays)-topb.Cost)*100) / 100
}

func (topb *TieredOrderProposalBatch) Copy() *TieredOrderProposalBatch {
	return &TieredOrderProposalBatch{
		Code:       topb.Code,
		Name:       topb.Name,
		Cost:       topb.Cost,
		WindowDays: topb.WindowDays,
		Aisle:      topb.Aisle,
		Unit:       topb.Unit,
		BatchSize:  topb.BatchSize,
		StartsAt:   topb.StartsAt,
		Margin:     topb.Margin,
		Approved:   topb.Approved,
		Status:     topb.Status,
	}
}

func (topb *TieredOrderProposalBatch) GroupKey() string {
	return text.Normalize(topb.Unit)
}

// NewTieredOrderProposalBatch starts a tiered order proposal batch in status created.
func NewTieredOrderProposalBatch(code string, name string) *TieredOrderProposalBatch {
	return &TieredOrderProposalBatch{
		Code:       code,
		Name:       name,
		Cost:       0.0,
		WindowDays: 0,
		Aisle:      "",
		Unit:       "",
		BatchSize:  0,
		StartsAt:   0,
		Margin:     0.0,
		Approved:   false,
		Status:     TieredOrderProposalBatchStatusCreated,
	}
}

// TieredOrderProposalBatchRule is a rule a tiered order proposal batch must pass. Check returns its problems,
// or none.
type TieredOrderProposalBatchRule interface {
	Check(item *TieredOrderProposalBatch) []string
}

type TieredOrderProposalBatchAisleLengthRule struct {
	MaxLength int
}

var _ TieredOrderProposalBatchRule = (*TieredOrderProposalBatchAisleLengthRule)(nil)

func (topbalr *TieredOrderProposalBatchAisleLengthRule) Check(item *TieredOrderProposalBatch) []string {
	size := len(item.Aisle)
	if size > topbalr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, topbalr.MaxLength)}
	}
	return []string{}
}

type TieredOrderProposalBatchWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredOrderProposalBatchRule = (*TieredOrderProposalBatchWindowDaysRangeRule)(nil)

func (topbwdrr *TieredOrderProposalBatchWindowDaysRangeRule) Check(item *TieredOrderProposalBatch) []string {
	value := item.WindowDays
	problems := []string{}
	if value < topbwdrr.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, topbwdrr.Min))
	}
	if value > topbwdrr.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, topbwdrr.Max))
	}
	return problems
}

type TieredOrderProposalBatchBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ TieredOrderProposalBatchRule = (*TieredOrderProposalBatchBatchSizeRangeRule)(nil)

func (topbbsrr *TieredOrderProposalBatchBatchSizeRangeRule) Check(item *TieredOrderProposalBatch) []string {
	value := item.BatchSize
	problems := []string{}
	if value < topbbsrr.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, topbbsrr.Min))
	}
	if value > topbbsrr.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, topbbsrr.Max))
	}
	return problems
}

// TieredOrderProposalBatchValidator runs every rule of a tiered order proposal batch.
type TieredOrderProposalBatchValidator struct {
	Rules []TieredOrderProposalBatchRule
}

func (topbv *TieredOrderProposalBatchValidator) Validate(item *TieredOrderProposalBatch) []string {
	problems := []string{}
	for _, rule := range topbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (topbv *TieredOrderProposalBatchValidator) RequireValid(item *TieredOrderProposalBatch) error {
	problems := topbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (topbv *TieredOrderProposalBatchValidator) ValidateAll(items []*TieredOrderProposalBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := topbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredOrderProposalBatchValidator() *TieredOrderProposalBatchValidator {
	return &TieredOrderProposalBatchValidator{
		Rules: []TieredOrderProposalBatchRule{
			&TieredOrderProposalBatchAisleLengthRule{MaxLength: 86400},
			&TieredOrderProposalBatchWindowDaysRangeRule{Min: 255, Max: 255},
			&TieredOrderProposalBatchBatchSizeRangeRule{Min: 16, Max: 32},
		},
	}
}

// TieredOrderProposalBatchStore keeps tiered order proposal batches by code.
type TieredOrderProposalBatchStore interface {
	Find(code string) (*TieredOrderProposalBatch, bool)
	Save(item *TieredOrderProposalBatch)
	Remove(code string) bool
	List() []*TieredOrderProposalBatch
}

// MemoryTieredOrderProposalBatchStore keeps records in memory, in the order they were first saved.
type MemoryTieredOrderProposalBatchStore struct {
	Items map[string]*TieredOrderProposalBatch
	Order []string
}

var _ TieredOrderProposalBatchStore = (*MemoryTieredOrderProposalBatchStore)(nil)

func (m *MemoryTieredOrderProposalBatchStore) Find(code string) (*TieredOrderProposalBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredOrderProposalBatchStore) Save(item *TieredOrderProposalBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredOrderProposalBatchStore) Remove(code string) bool {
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

func (m *MemoryTieredOrderProposalBatchStore) List() []*TieredOrderProposalBatch {
	out := []*TieredOrderProposalBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredOrderProposalBatchStore() TieredOrderProposalBatchStore {
	return &MemoryTieredOrderProposalBatchStore{
		Items: map[string]*TieredOrderProposalBatch{},
		Order: []string{},
	}
}

// CachedTieredOrderProposalBatchStore serves reads from a short-lived cache in front of another store.
type CachedTieredOrderProposalBatchStore struct {
	Inner  TieredOrderProposalBatchStore
	Cache  *cache.TTLCache[*TieredOrderProposalBatch]
	Hits   int
	Misses int
}

var _ TieredOrderProposalBatchStore = (*CachedTieredOrderProposalBatchStore)(nil)

func (c *CachedTieredOrderProposalBatchStore) Find(code string) (*TieredOrderProposalBatch, bool) {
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

func (c *CachedTieredOrderProposalBatchStore) Save(item *TieredOrderProposalBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredOrderProposalBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredOrderProposalBatchStore) List() []*TieredOrderProposalBatch {
	return c.Inner.List()
}

func NewCachedTieredOrderProposalBatchStore(inner TieredOrderProposalBatchStore, ttl int, clockValue clock.Clock) TieredOrderProposalBatchStore {
	return &CachedTieredOrderProposalBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredOrderProposalBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredOrderProposalBatchQuery selects tiered order proposal batches. Empty fields match all.
type TieredOrderProposalBatchQuery struct {
	Unit        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (topbq *TieredOrderProposalBatchQuery) Matches(item *TieredOrderProposalBatch) bool {
	if topbq.Unit != "" && text.Normalize(item.Unit) != text.Normalize(topbq.Unit) {
		return false
	}
	if item.StartsAt < topbq.MinStartsAt {
		return false
	}
	if len(topbq.Statuses) > 0 && !slices.Contains(topbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (topbq *TieredOrderProposalBatchQuery) Apply(items []*TieredOrderProposalBatch) []*TieredOrderProposalBatch {
	matched := collections.Filter(items, func(candidate *TieredOrderProposalBatch) bool { return topbq.Matches(candidate) })
	if topbq.Limit > 0 && len(matched) > topbq.Limit {
		return collections.Take(matched, topbq.Limit)
	}
	return matched
}

func FindTieredOrderProposalBatches(store TieredOrderProposalBatchStore, query *TieredOrderProposalBatchQuery) []*TieredOrderProposalBatch {
	return query.Apply(store.List())
}

// TieredOrderProposalBatchFactor is one step of the tiered order proposal batch calculation.
type TieredOrderProposalBatchFactor interface {
	Describe() string
	Adjust(item *TieredOrderProposalBatch, value float64) float64
}

type CapTieredOrderProposalBatchAdjuster struct {
	Cap float64
}

var _ TieredOrderProposalBatchFactor = (*CapTieredOrderProposalBatchAdjuster)(nil)

func (c *CapTieredOrderProposalBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredOrderProposalBatchAdjuster) Adjust(item *TieredOrderProposalBatch, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumTieredOrderProposalBatchAdjuster struct {
	Minimum float64
}

var _ TieredOrderProposalBatchFactor = (*MinimumTieredOrderProposalBatchAdjuster)(nil)

func (m *MinimumTieredOrderProposalBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredOrderProposalBatchAdjuster) Adjust(item *TieredOrderProposalBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitTieredOrderProposalBatchAdjuster struct {
	Factors map[string]float64
}

var _ TieredOrderProposalBatchFactor = (*UnitTieredOrderProposalBatchAdjuster)(nil)

func (u *UnitTieredOrderProposalBatchAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitTieredOrderProposalBatchAdjuster) Adjust(item *TieredOrderProposalBatch, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredOrderProposalBatchEngine runs the tiered order proposal batch steps in order and keeps a trace of
// each.
type TieredOrderProposalBatchEngine struct {
	Steps   []TieredOrderProposalBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (topbe *TieredOrderProposalBatchEngine) Run(item *TieredOrderProposalBatch) float64 {
	current := item.NetLoad()
	topbe.Trace = []string{}
	for _, step := range topbe.Steps {
		next := step.Adjust(item, current)
		topbe.Trace = append(topbe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, topbe.Floor, topbe.Ceiling)
}

func (topbe *TieredOrderProposalBatchEngine) Explain() string {
	return strings.Join(topbe.Trace, "\n")
}

func (topbe *TieredOrderProposalBatchEngine) EvaluateAll(items []*TieredOrderProposalBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = topbe.Run(item)
	}
	return results
}

func DefaultTieredOrderProposalBatchEngine() *TieredOrderProposalBatchEngine {
	return &TieredOrderProposalBatchEngine{
		Steps: []TieredOrderProposalBatchFactor{
			&CapTieredOrderProposalBatchAdjuster{Cap: 13830.0},
			&MinimumTieredOrderProposalBatchAdjuster{Minimum: 8.9},
			&UnitTieredOrderProposalBatchAdjuster{Factors: map[string]float64{"south": 0.8}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 52665.5,
	}
}

// TieredOrderProposalBatchService moves tiered order proposal batches through their life cycle and keeps a
// journal of what it did.
type TieredOrderProposalBatchService struct {
	Store     TieredOrderProposalBatchStore
	Validator *TieredOrderProposalBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredOrderProposalBatchEngine
}

func (topbs *TieredOrderProposalBatchService) note(message string) {
	topbs.Journal = append(topbs.Journal, fmt.Sprintf("%v %v", topbs.Clock.Now(), message))
}

func (topbs *TieredOrderProposalBatchService) Submit(code string) error {
	item, ok := topbs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered order proposal batch %v not found", code)
	}
	if err := topbs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredOrderProposalBatchStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	topbs.Store.Save(item)
	topbs.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (topbs *TieredOrderProposalBatchService) Complete(code string, reason string) error {
	item, ok := topbs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered order proposal batch %v not found", code)
	}
	if item.IsTerminal() {
		topbs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredOrderProposalBatchStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	topbs.Store.Save(item)
	topbs.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (topbs *TieredOrderProposalBatchService) Estimate(code string) (float64, error) {
	item, ok := topbs.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered order proposal batch %v not found", code)
	}
	result := topbs.Engine.Run(item)
	topbs.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (topbs *TieredOrderProposalBatchService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range topbs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := topbs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		topbs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredOrderProposalBatchService(store TieredOrderProposalBatchStore, clockValue clock.Clock) *TieredOrderProposalBatchService {
	return &TieredOrderProposalBatchService{
		Store:     store,
		Validator: DefaultTieredOrderProposalBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredOrderProposalBatchEngine(),
	}
}

// ClassifyTieredOrderProposalBatch names the band a tiered order proposal batch score falls in.
func ClassifyTieredOrderProposalBatch(score float64) string {
	if score < 6.4 {
		return "medium"
	}
	if score < 13.0 {
		return "minimal"
	}
	if score < 36.2 {
		return "elevated"
	}
	return "watch"
}

// ProbeTieredOrderProposalBatch runs the default retry policy against a probe that succeeds late.
func ProbeTieredOrderProposalBatch() int {
	policy := retry.DefaultPolicy("tiered-order-proposal-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeTieredOrderProposalBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
