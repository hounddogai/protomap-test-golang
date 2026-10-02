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

// ChargebackCheckpointStatus where a chargeback checkpoint is in its life cycle.
type ChargebackCheckpointStatus string

const (
	ChargebackCheckpointStatusProposed  ChargebackCheckpointStatus = "proposed"
	ChargebackCheckpointStatusApproved  ChargebackCheckpointStatus = "approved"
	ChargebackCheckpointStatusRejected  ChargebackCheckpointStatus = "rejected"
	ChargebackCheckpointStatusWithdrawn ChargebackCheckpointStatus = "withdrawn"
)

// ChargebackCheckpoint is the record of a chargeback checkpoint and its current status.
type ChargebackCheckpoint struct {
	Code      string
	Label     string
	Score     float64
	VendorID  string
	Threshold float64
	TaxCode   string
	Category  string
	GraceDays int
	Approved  bool
	Status    ChargebackCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackCheckpoint) IsTerminal() bool {
	switch c.Status {
	case ChargebackCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackCheckpoint) CanMoveTo(next ChargebackCheckpointStatus) bool {
	switch c.Status {
	case ChargebackCheckpointStatusProposed:
		switch next {
		case ChargebackCheckpointStatusWithdrawn:
			return true
		}
		return false
	case ChargebackCheckpointStatusApproved:
		switch next {
		case ChargebackCheckpointStatusRejected:
			return true
		}
		return false
	case ChargebackCheckpointStatusRejected:
		return next == ChargebackCheckpointStatusWithdrawn
	}
	return false
}

func (c *ChargebackCheckpoint) MoveTo(next ChargebackCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *ChargebackCheckpoint) NetValue() float64 {
	return math.Round((c.Score-c.Threshold)*100) / 100
}

func (c *ChargebackCheckpoint) Copy() *ChargebackCheckpoint {
	return &ChargebackCheckpoint{
		Code:      c.Code,
		Label:     c.Label,
		Score:     c.Score,
		VendorID:  c.VendorID,
		Threshold: c.Threshold,
		TaxCode:   c.TaxCode,
		Category:  c.Category,
		GraceDays: c.GraceDays,
		Approved:  c.Approved,
		Status:    c.Status,
	}
}

func (c *ChargebackCheckpoint) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChargebackCheckpoint starts a chargeback checkpoint in status proposed.
func NewChargebackCheckpoint(code string, label string) *ChargebackCheckpoint {
	return &ChargebackCheckpoint{
		Code:      code,
		Label:     label,
		Score:     0.0,
		VendorID:  "",
		Threshold: 0.0,
		TaxCode:   "",
		Category:  "",
		GraceDays: 0,
		Approved:  false,
		Status:    ChargebackCheckpointStatusProposed,
	}
}

// ChargebackCheckpointRule is a rule a chargeback checkpoint must pass. Check returns its problems, or none.
type ChargebackCheckpointRule interface {
	Check(item *ChargebackCheckpoint) []string
}

type ChargebackCheckpointCodePrefixRule struct {
	Prefix string
}

var _ ChargebackCheckpointRule = (*ChargebackCheckpointCodePrefixRule)(nil)

func (c *ChargebackCheckpointCodePrefixRule) Check(item *ChargebackCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackCheckpointRequiredLabelRule struct {
	Message string
}

var _ ChargebackCheckpointRule = (*ChargebackCheckpointRequiredLabelRule)(nil)

func (c *ChargebackCheckpointRequiredLabelRule) Check(item *ChargebackCheckpoint) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackCheckpointVendorIDLengthRule struct {
	MaxLength int
}

var _ ChargebackCheckpointRule = (*ChargebackCheckpointVendorIDLengthRule)(nil)

func (c *ChargebackCheckpointVendorIDLengthRule) Check(item *ChargebackCheckpoint) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackCheckpointThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackCheckpointRule = (*ChargebackCheckpointThresholdRangeRule)(nil)

func (c *ChargebackCheckpointThresholdRangeRule) Check(item *ChargebackCheckpoint) []string {
	value := item.Threshold
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackCheckpointScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackCheckpointRule = (*ChargebackCheckpointScoreRangeRule)(nil)

func (c *ChargebackCheckpointScoreRangeRule) Check(item *ChargebackCheckpoint) []string {
	value := item.Score
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, c.Max))
	}
	return problems
}

// ChargebackCheckpointValidator runs every rule of a chargeback checkpoint.
type ChargebackCheckpointValidator struct {
	Rules []ChargebackCheckpointRule
}

func (c *ChargebackCheckpointValidator) Validate(item *ChargebackCheckpoint) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChargebackCheckpointValidator) RequireValid(item *ChargebackCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackCheckpointValidator) ValidateAll(items []*ChargebackCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackCheckpointValidator() *ChargebackCheckpointValidator {
	return &ChargebackCheckpointValidator{
		Rules: []ChargebackCheckpointRule{
			&ChargebackCheckpointCodePrefixRule{Prefix: "REF"},
			&ChargebackCheckpointRequiredLabelRule{Message: "chargeback checkpoint needs an entry"},
			&ChargebackCheckpointVendorIDLengthRule{MaxLength: 3600},
			&ChargebackCheckpointThresholdRangeRule{Min: 4.0, Max: 1411.5},
			&ChargebackCheckpointScoreRangeRule{Min: 5.6, Max: 216.3},
		},
	}
}

// ChargebackCheckpointStore keeps chargeback checkpoints by code.
type ChargebackCheckpointStore interface {
	Find(code string) (*ChargebackCheckpoint, bool)
	Save(item *ChargebackCheckpoint)
	Remove(code string) bool
	List() []*ChargebackCheckpoint
}

// MemoryChargebackCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryChargebackCheckpointStore struct {
	Items map[string]*ChargebackCheckpoint
	Order []string
}

var _ ChargebackCheckpointStore = (*MemoryChargebackCheckpointStore)(nil)

func (m *MemoryChargebackCheckpointStore) Find(code string) (*ChargebackCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackCheckpointStore) Save(item *ChargebackCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackCheckpointStore) Remove(code string) bool {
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

func (m *MemoryChargebackCheckpointStore) List() []*ChargebackCheckpoint {
	out := []*ChargebackCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackCheckpointStore() ChargebackCheckpointStore {
	return &MemoryChargebackCheckpointStore{Items: map[string]*ChargebackCheckpoint{}, Order: []string{}}
}

// CachedChargebackCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedChargebackCheckpointStore struct {
	Inner  ChargebackCheckpointStore
	Cache  *cache.TTLCache[*ChargebackCheckpoint]
	Hits   int
	Misses int
}

var _ ChargebackCheckpointStore = (*CachedChargebackCheckpointStore)(nil)

func (c *CachedChargebackCheckpointStore) Find(code string) (*ChargebackCheckpoint, bool) {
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

func (c *CachedChargebackCheckpointStore) Save(item *ChargebackCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackCheckpointStore) List() []*ChargebackCheckpoint {
	return c.Inner.List()
}

func NewCachedChargebackCheckpointStore(inner ChargebackCheckpointStore, ttl int, clockValue clock.Clock) ChargebackCheckpointStore {
	return &CachedChargebackCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackCheckpointQuery selects chargeback checkpoints. Empty fields match all.
type ChargebackCheckpointQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *ChargebackCheckpointQuery) Matches(item *ChargebackCheckpoint) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackCheckpointQuery) Apply(items []*ChargebackCheckpoint) []*ChargebackCheckpoint {
	matched := collections.Filter(items, func(candidate *ChargebackCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackCheckpoints(store ChargebackCheckpointStore, query *ChargebackCheckpointQuery) []*ChargebackCheckpoint {
	return query.Apply(store.List())
}

// ChargebackCheckpointFactor is one step of the chargeback checkpoint calculation.
type ChargebackCheckpointFactor interface {
	Describe() string
	Adjust(item *ChargebackCheckpoint, value float64) float64
}

type PercentChargebackCheckpointAdjuster struct {
	Percent float64
}

var _ ChargebackCheckpointFactor = (*PercentChargebackCheckpointAdjuster)(nil)

func (p *PercentChargebackCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackCheckpointAdjuster) Adjust(item *ChargebackCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapChargebackCheckpointAdjuster struct {
	Cap float64
}

var _ ChargebackCheckpointFactor = (*CapChargebackCheckpointAdjuster)(nil)

func (c *CapChargebackCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackCheckpointAdjuster) Adjust(item *ChargebackCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChargebackCheckpointAdjuster struct {
	Step float64
}

var _ ChargebackCheckpointFactor = (*RoundingChargebackCheckpointAdjuster)(nil)

func (r *RoundingChargebackCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackCheckpointAdjuster) Adjust(item *ChargebackCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChargebackCheckpointThresholdOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackCheckpointFactor = (*ChargebackCheckpointThresholdOffsetAdjuster)(nil)

func (c *ChargebackCheckpointThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", c.Weight)
}

func (c *ChargebackCheckpointThresholdOffsetAdjuster) Adjust(item *ChargebackCheckpoint, value float64) float64 {
	return value + item.Threshold*c.Weight
}

// ChargebackCheckpointEngine runs the chargeback checkpoint steps in order and keeps a trace of each.
type ChargebackCheckpointEngine struct {
	Steps   []ChargebackCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackCheckpointEngine) Evaluate(item *ChargebackCheckpoint) float64 {
	current := item.NetValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChargebackCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackCheckpointEngine) EvaluateAll(items []*ChargebackCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChargebackCheckpointEngine() *ChargebackCheckpointEngine {
	return &ChargebackCheckpointEngine{
		Steps: []ChargebackCheckpointFactor{
			&PercentChargebackCheckpointAdjuster{Percent: 11.6},
			&CapChargebackCheckpointAdjuster{Cap: 7842.0},
			&RoundingChargebackCheckpointAdjuster{Step: 0.25},
			&ChargebackCheckpointThresholdOffsetAdjuster{Weight: 1.14},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 2705.7,
	}
}

// ChargebackCheckpointManager moves chargeback checkpoints through their life cycle and keeps a journal of
// what it did.
type ChargebackCheckpointManager struct {
	Store     ChargebackCheckpointStore
	Validator *ChargebackCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackCheckpointEngine
}

func (c *ChargebackCheckpointManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackCheckpointManager) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback checkpoint %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackCheckpointStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *ChargebackCheckpointManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackCheckpointStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *ChargebackCheckpointManager) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback checkpoint %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackCheckpointManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChargebackCheckpointManager(store ChargebackCheckpointStore, clockValue clock.Clock) *ChargebackCheckpointManager {
	return &ChargebackCheckpointManager{
		Store:     store,
		Validator: DefaultChargebackCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackCheckpointEngine(),
	}
}

// ClassifyChargebackCheckpoint names the band a chargeback checkpoint score falls in.
func ClassifyChargebackCheckpoint(score float64) string {
	if score < 32.4 {
		return "watch"
	}
	if score < 55.6 {
		return "critical"
	}
	if score < 73.6 {
		return "minimal"
	}
	return "medium"
}

func ChargebackCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ChargebackCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeChargebackCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
