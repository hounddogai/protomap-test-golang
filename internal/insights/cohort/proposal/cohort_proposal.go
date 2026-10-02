// Package proposal holds the cohort proposal records of insights's cohort work, and the rules, stores, and
// calculations around them.
package proposal

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortProposalStatus where a cohort proposal is in its life cycle.
type CohortProposalStatus string

const (
	CohortProposalStatusProposed  CohortProposalStatus = "proposed"
	CohortProposalStatusApproved  CohortProposalStatus = "approved"
	CohortProposalStatusRejected  CohortProposalStatus = "rejected"
	CohortProposalStatusWithdrawn CohortProposalStatus = "withdrawn"
)

// CohortProposal is one cohort proposal, with what the planners need to act on it.
type CohortProposal struct {
	Code            string
	Label           string
	CreatedAt       int
	DurationMinutes int
	Limit           int
	EndsAt          int
	BatchSize       int
	DiscountRate    float64
	ShelfCode       string
	Sequence        int
	Revision        int
	Status          CohortProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortProposal) IsTerminal() bool {
	switch c.Status {
	case CohortProposalStatusWithdrawn:
		return true
	}
	return false
}

func (c *CohortProposal) CanMoveTo(next CohortProposalStatus) bool {
	switch c.Status {
	case CohortProposalStatusProposed:
		switch next {
		case CohortProposalStatusRejected, CohortProposalStatusWithdrawn:
			return true
		}
		return false
	case CohortProposalStatusApproved:
		switch next {
		case CohortProposalStatusRejected, CohortProposalStatusWithdrawn:
			return true
		}
		return false
	case CohortProposalStatusRejected:
		switch next {
		case CohortProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CohortProposal) MoveTo(next CohortProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CohortProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CohortProposal) AdjustedVolume() float64 {
	return math.Round(c.DiscountRate*float64(c.Revision)*100) / 100
}

func (c *CohortProposal) Copy() *CohortProposal {
	return &CohortProposal{
		Code:            c.Code,
		Label:           c.Label,
		CreatedAt:       c.CreatedAt,
		DurationMinutes: c.DurationMinutes,
		Limit:           c.Limit,
		EndsAt:          c.EndsAt,
		BatchSize:       c.BatchSize,
		DiscountRate:    c.DiscountRate,
		ShelfCode:       c.ShelfCode,
		Sequence:        c.Sequence,
		Revision:        c.Revision,
		Status:          c.Status,
	}
}

func (c *CohortProposal) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortProposal starts a cohort proposal in status proposed.
func NewCohortProposal(code string, label string) *CohortProposal {
	return &CohortProposal{
		Code:            code,
		Label:           label,
		CreatedAt:       0,
		DurationMinutes: 0,
		Limit:           0,
		EndsAt:          0,
		BatchSize:       0,
		DiscountRate:    0.0,
		ShelfCode:       "",
		Sequence:        0,
		Revision:        0,
		Status:          CohortProposalStatusProposed,
	}
}

// CohortProposalRule is a rule a cohort proposal must pass. Check returns its problems, or none.
type CohortProposalRule interface {
	Check(item *CohortProposal) []string
}

type CohortProposalShelfCodeLengthRule struct {
	MaxLength int
}

var _ CohortProposalRule = (*CohortProposalShelfCodeLengthRule)(nil)

func (c *CohortProposalShelfCodeLengthRule) Check(item *CohortProposal) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortProposalRequiredLabelRule struct {
	Message string
}

var _ CohortProposalRule = (*CohortProposalRequiredLabelRule)(nil)

func (c *CohortProposalRequiredLabelRule) Check(item *CohortProposal) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortProposalLimitRangeRule struct {
	Min int
	Max int
}

var _ CohortProposalRule = (*CohortProposalLimitRangeRule)(nil)

func (c *CohortProposalLimitRangeRule) Check(item *CohortProposal) []string {
	value := item.Limit
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CohortProposalValidator runs every rule of a cohort proposal.
type CohortProposalValidator struct {
	Rules []CohortProposalRule
}

func (c *CohortProposalValidator) Validate(item *CohortProposal) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortProposalValidator) RequireValid(item *CohortProposal) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortProposalValidator) ValidateAll(items []*CohortProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortProposalValidator() *CohortProposalValidator {
	return &CohortProposalValidator{
		Rules: []CohortProposalRule{
			&CohortProposalShelfCodeLengthRule{MaxLength: 1000},
			&CohortProposalRequiredLabelRule{Message: "cohort proposal needs a value"},
			&CohortProposalLimitRangeRule{Min: 80, Max: 120},
		},
	}
}

// CohortProposalStore keeps cohort proposals by code.
type CohortProposalStore interface {
	Find(code string) (*CohortProposal, bool)
	Save(item *CohortProposal)
	Remove(code string) bool
	List() []*CohortProposal
}

// MemoryCohortProposalStore keeps records in memory, in the order they were first saved.
type MemoryCohortProposalStore struct {
	Items map[string]*CohortProposal
	Order []string
}

var _ CohortProposalStore = (*MemoryCohortProposalStore)(nil)

func (m *MemoryCohortProposalStore) Find(code string) (*CohortProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortProposalStore) Save(item *CohortProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortProposalStore) Remove(code string) bool {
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

func (m *MemoryCohortProposalStore) List() []*CohortProposal {
	out := []*CohortProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortProposalStore() CohortProposalStore {
	return &MemoryCohortProposalStore{Items: map[string]*CohortProposal{}, Order: []string{}}
}

// CachedCohortProposalStore serves reads from a short-lived cache in front of another store.
type CachedCohortProposalStore struct {
	Inner  CohortProposalStore
	Cache  *cache.TTLCache[*CohortProposal]
	Hits   int
	Misses int
}

var _ CohortProposalStore = (*CachedCohortProposalStore)(nil)

func (c *CachedCohortProposalStore) Find(code string) (*CohortProposal, bool) {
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

func (c *CachedCohortProposalStore) Save(item *CohortProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortProposalStore) List() []*CohortProposal {
	return c.Inner.List()
}

func NewCachedCohortProposalStore(inner CohortProposalStore, ttl int, clockValue clock.Clock) CohortProposalStore {
	return &CachedCohortProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortProposalQuery selects cohort proposals. Empty fields match all.
type CohortProposalQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *CohortProposalQuery) Matches(item *CohortProposal) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortProposalQuery) Apply(items []*CohortProposal) []*CohortProposal {
	matched := collections.Filter(items, func(candidate *CohortProposal) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortProposals(store CohortProposalStore, query *CohortProposalQuery) []*CohortProposal {
	return query.Apply(store.List())
}

// CohortProposalFactor is one step of the cohort proposal calculation.
type CohortProposalFactor interface {
	Describe() string
	Adjust(item *CohortProposal, value float64) float64
}

type RoundingCohortProposalAdjuster struct {
	Step float64
}

var _ CohortProposalFactor = (*RoundingCohortProposalAdjuster)(nil)

func (r *RoundingCohortProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortProposalAdjuster) Adjust(item *CohortProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CohortProposalEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ CohortProposalFactor = (*CohortProposalEndsAtOffsetAdjuster)(nil)

func (c *CohortProposalEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", c.Weight)
}

func (c *CohortProposalEndsAtOffsetAdjuster) Adjust(item *CohortProposal, value float64) float64 {
	return value + float64(item.EndsAt)*c.Weight
}

type TieredCohortProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortProposalFactor = (*TieredCohortProposalAdjuster)(nil)

func (tcpa *TieredCohortProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredCohortProposalAdjuster) Adjust(item *CohortProposal, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type FlaggedCohortProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortProposalFactor = (*FlaggedCohortProposalAdjuster)(nil)

func (f *FlaggedCohortProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortProposalAdjuster) Adjust(item *CohortProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CohortProposalEngine runs the cohort proposal steps in order and keeps a trace of each.
type CohortProposalEngine struct {
	Steps   []CohortProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortProposalEngine) Compute(item *CohortProposal) float64 {
	current := item.AdjustedVolume()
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

func (c *CohortProposalEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortProposalEngine) EvaluateAll(items []*CohortProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCohortProposalEngine(flagsValue *flags.Registry) *CohortProposalEngine {
	return &CohortProposalEngine{
		Steps: []CohortProposalFactor{
			&RoundingCohortProposalAdjuster{Step: 0.25},
			&CohortProposalEndsAtOffsetAdjuster{Weight: 1.1},
			&TieredCohortProposalAdjuster{Bounds: []float64{115.0, 9244.0}, Rates: []float64{1.18, 1.12}},
			&FlaggedCohortProposalAdjuster{Flags: flagsValue, Flag: "cohort-proposal-legacy", Percent: 8.7},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 79284.4,
	}
}

// CohortProposalCoordinator moves cohort proposals through their life cycle and keeps a journal of what it
// did.
type CohortProposalCoordinator struct {
	Store     CohortProposalStore
	Validator *CohortProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortProposalEngine
}

func (c *CohortProposalCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortProposalCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort proposal %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CohortProposalCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort proposal %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CohortProposalCoordinator) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort proposal %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortProposalCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewCohortProposalCoordinator(store CohortProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortProposalCoordinator {
	return &CohortProposalCoordinator{
		Store:     store,
		Validator: DefaultCohortProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortProposalEngine(flagsValue),
	}
}

// ClassifyCohortProposal names the band a cohort proposal score falls in.
func ClassifyCohortProposal(score float64) string {
	if score < 19.6 {
		return "ok"
	}
	if score < 45.8 {
		return "watch"
	}
	return "minimal"
}

func CohortProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCohortProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CohortProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
