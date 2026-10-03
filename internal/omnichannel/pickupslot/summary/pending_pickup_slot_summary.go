// Package summary holds the pending pickup slot summary records of omnichannel's pickup slot work, and the
// rules, stores, and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingPickupSlotSummaryStatus where a pending pickup slot summary is in its life cycle.
type PendingPickupSlotSummaryStatus string

const (
	PendingPickupSlotSummaryStatusProposed  PendingPickupSlotSummaryStatus = "proposed"
	PendingPickupSlotSummaryStatusApproved  PendingPickupSlotSummaryStatus = "approved"
	PendingPickupSlotSummaryStatusRejected  PendingPickupSlotSummaryStatus = "rejected"
	PendingPickupSlotSummaryStatusWithdrawn PendingPickupSlotSummaryStatus = "withdrawn"
)

// PendingPickupSlotSummary is a pending pickup slot summary as the pickup slot team keeps it.
type PendingPickupSlotSummary struct {
	Code      string
	Name      string
	Limit     int
	Threshold float64
	Pinned    bool
	Summary   string
	Status    PendingPickupSlotSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPickupSlotSummary) IsTerminal() bool {
	switch p.Status {
	case PendingPickupSlotSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (p *PendingPickupSlotSummary) CanMoveTo(next PendingPickupSlotSummaryStatus) bool {
	switch p.Status {
	case PendingPickupSlotSummaryStatusProposed:
		switch next {
		case PendingPickupSlotSummaryStatusRejected:
			return true
		}
		return false
	case PendingPickupSlotSummaryStatusApproved:
		switch next {
		case PendingPickupSlotSummaryStatusRejected, PendingPickupSlotSummaryStatusWithdrawn:
			return true
		}
		return false
	case PendingPickupSlotSummaryStatusRejected:
		switch next {
		case PendingPickupSlotSummaryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PendingPickupSlotSummary) MoveTo(next PendingPickupSlotSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending pickup slot summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPickupSlotSummary) Label() string {
	return fmt.Sprintf("%v %v", "pending pickup slot summary", p.Code)
}

func (p *PendingPickupSlotSummary) WeightedExposure() float64 {
	return math.Round((float64(p.Limit)-p.Threshold)*100) / 100
}

func (p *PendingPickupSlotSummary) Copy() *PendingPickupSlotSummary {
	return &PendingPickupSlotSummary{
		Code:      p.Code,
		Name:      p.Name,
		Limit:     p.Limit,
		Threshold: p.Threshold,
		Pinned:    p.Pinned,
		Summary:   p.Summary,
		Status:    p.Status,
	}
}

func (p *PendingPickupSlotSummary) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingPickupSlotSummary starts a pending pickup slot summary in status proposed.
func NewPendingPickupSlotSummary(code string, name string) *PendingPickupSlotSummary {
	return &PendingPickupSlotSummary{
		Code:      code,
		Name:      name,
		Limit:     0,
		Threshold: 0.0,
		Pinned:    false,
		Summary:   "",
		Status:    PendingPickupSlotSummaryStatusProposed,
	}
}

// PendingPickupSlotSummaryRule is a rule a pending pickup slot summary must pass. Check returns its problems,
// or none.
type PendingPickupSlotSummaryRule interface {
	Check(item *PendingPickupSlotSummary) []string
}

type PendingPickupSlotSummaryCodeLengthRule struct {
	MaxLength int
}

var _ PendingPickupSlotSummaryRule = (*PendingPickupSlotSummaryCodeLengthRule)(nil)

func (p *PendingPickupSlotSummaryCodeLengthRule) Check(item *PendingPickupSlotSummary) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPickupSlotSummaryNameLengthRule struct {
	MaxLength int
}

var _ PendingPickupSlotSummaryRule = (*PendingPickupSlotSummaryNameLengthRule)(nil)

func (p *PendingPickupSlotSummaryNameLengthRule) Check(item *PendingPickupSlotSummary) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPickupSlotSummaryPinnedGuardRule struct {
	Limit int
}

var _ PendingPickupSlotSummaryRule = (*PendingPickupSlotSummaryPinnedGuardRule)(nil)

func (p *PendingPickupSlotSummaryPinnedGuardRule) Check(item *PendingPickupSlotSummary) []string {
	if item.Pinned && item.Limit > p.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while pinned", item.Limit, p.Limit)}
	}
	return []string{}
}

type PendingPickupSlotSummaryCodePrefixRule struct {
	Prefix string
}

var _ PendingPickupSlotSummaryRule = (*PendingPickupSlotSummaryCodePrefixRule)(nil)

func (p *PendingPickupSlotSummaryCodePrefixRule) Check(item *PendingPickupSlotSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PendingPickupSlotSummaryValidator runs every rule of a pending pickup slot summary.
type PendingPickupSlotSummaryValidator struct {
	Rules []PendingPickupSlotSummaryRule
}

func (p *PendingPickupSlotSummaryValidator) Validate(item *PendingPickupSlotSummary) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingPickupSlotSummaryValidator) RequireValid(item *PendingPickupSlotSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPickupSlotSummaryValidator) ValidateAll(items []*PendingPickupSlotSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPickupSlotSummaryValidator() *PendingPickupSlotSummaryValidator {
	return &PendingPickupSlotSummaryValidator{
		Rules: []PendingPickupSlotSummaryRule{
			&PendingPickupSlotSummaryCodeLengthRule{MaxLength: 16},
			&PendingPickupSlotSummaryNameLengthRule{MaxLength: 255},
			&PendingPickupSlotSummaryPinnedGuardRule{Limit: 120},
			&PendingPickupSlotSummaryCodePrefixRule{Prefix: "REF"},
		},
	}
}

// PendingPickupSlotSummaryStore keeps pending pickup slot summaries by code.
type PendingPickupSlotSummaryStore interface {
	Find(code string) (*PendingPickupSlotSummary, bool)
	Save(item *PendingPickupSlotSummary)
	Remove(code string) bool
	List() []*PendingPickupSlotSummary
}

// MemoryPendingPickupSlotSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPendingPickupSlotSummaryStore struct {
	Items map[string]*PendingPickupSlotSummary
	Order []string
}

var _ PendingPickupSlotSummaryStore = (*MemoryPendingPickupSlotSummaryStore)(nil)

func (m *MemoryPendingPickupSlotSummaryStore) Find(code string) (*PendingPickupSlotSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPickupSlotSummaryStore) Save(item *PendingPickupSlotSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPickupSlotSummaryStore) Remove(code string) bool {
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

func (m *MemoryPendingPickupSlotSummaryStore) List() []*PendingPickupSlotSummary {
	out := []*PendingPickupSlotSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPickupSlotSummaryStore() PendingPickupSlotSummaryStore {
	return &MemoryPendingPickupSlotSummaryStore{
		Items: map[string]*PendingPickupSlotSummary{},
		Order: []string{},
	}
}

// CachedPendingPickupSlotSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPendingPickupSlotSummaryStore struct {
	Inner  PendingPickupSlotSummaryStore
	Cache  *cache.TTLCache[*PendingPickupSlotSummary]
	Hits   int
	Misses int
}

var _ PendingPickupSlotSummaryStore = (*CachedPendingPickupSlotSummaryStore)(nil)

func (c *CachedPendingPickupSlotSummaryStore) Find(code string) (*PendingPickupSlotSummary, bool) {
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

func (c *CachedPendingPickupSlotSummaryStore) Save(item *PendingPickupSlotSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPickupSlotSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPickupSlotSummaryStore) List() []*PendingPickupSlotSummary {
	return c.Inner.List()
}

func NewCachedPendingPickupSlotSummaryStore(inner PendingPickupSlotSummaryStore, ttl int, clockValue clock.Clock) PendingPickupSlotSummaryStore {
	return &CachedPendingPickupSlotSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPickupSlotSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPickupSlotSummaryQuery selects pending pickup slot summaries. Empty fields match all.
type PendingPickupSlotSummaryQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (p *PendingPickupSlotSummaryQuery) Matches(item *PendingPickupSlotSummary) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Threshold < p.MinThreshold {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPickupSlotSummaryQuery) Apply(items []*PendingPickupSlotSummary) []*PendingPickupSlotSummary {
	matched := collections.Filter(items, func(candidate *PendingPickupSlotSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPickupSlotSummaries(store PendingPickupSlotSummaryStore, query *PendingPickupSlotSummaryQuery) []*PendingPickupSlotSummary {
	return query.Apply(store.List())
}

// PendingPickupSlotSummaryFactor is one step of the pending pickup slot summary calculation.
type PendingPickupSlotSummaryFactor interface {
	Describe() string
	Adjust(item *PendingPickupSlotSummary, value float64) float64
}

type FlaggedPendingPickupSlotSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingPickupSlotSummaryFactor = (*FlaggedPendingPickupSlotSummaryAdjuster)(nil)

func (f *FlaggedPendingPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingPickupSlotSummaryAdjuster) Adjust(item *PendingPickupSlotSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPendingPickupSlotSummaryAdjuster struct {
	Step float64
}

var _ PendingPickupSlotSummaryFactor = (*RoundingPendingPickupSlotSummaryAdjuster)(nil)

func (r *RoundingPendingPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingPickupSlotSummaryAdjuster) Adjust(item *PendingPickupSlotSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPendingPickupSlotSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingPickupSlotSummaryFactor = (*TieredPendingPickupSlotSummaryAdjuster)(nil)

func (tppssa *TieredPendingPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppssa.Bounds))
}

func (tppssa *TieredPendingPickupSlotSummaryAdjuster) Adjust(item *PendingPickupSlotSummary, value float64) float64 {
	for index := range len(tppssa.Bounds) {
		if value <= tppssa.Bounds[index] && index < len(tppssa.Rates) {
			return value * tppssa.Rates[index]
		}
	}
	return value
}

type PercentPendingPickupSlotSummaryAdjuster struct {
	Percent float64
}

var _ PendingPickupSlotSummaryFactor = (*PercentPendingPickupSlotSummaryAdjuster)(nil)

func (p *PercentPendingPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingPickupSlotSummaryAdjuster) Adjust(item *PendingPickupSlotSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PendingPickupSlotSummaryEngine runs the pending pickup slot summary steps in order and keeps a trace of
// each.
type PendingPickupSlotSummaryEngine struct {
	Steps   []PendingPickupSlotSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPickupSlotSummaryEngine) Price(item *PendingPickupSlotSummary) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingPickupSlotSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPickupSlotSummaryEngine) EvaluateAll(items []*PendingPickupSlotSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPendingPickupSlotSummaryEngine(flagsValue *flags.Registry) *PendingPickupSlotSummaryEngine {
	return &PendingPickupSlotSummaryEngine{
		Steps: []PendingPickupSlotSummaryFactor{
			&FlaggedPendingPickupSlotSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-pickup-slot-summary-weighted",
				Percent: -3.1,
			},
			&RoundingPendingPickupSlotSummaryAdjuster{Step: 0.5},
			&TieredPendingPickupSlotSummaryAdjuster{
				Bounds: []float64{4405.0, 9975.0},
				Rates:  []float64{0.9, 0.9},
			},
			&PercentPendingPickupSlotSummaryAdjuster{Percent: 15.4},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 45308.5,
	}
}

// PendingPickupSlotSummaryView how screens and exports show a pending pickup slot summary.
type PendingPickupSlotSummaryView struct {
	Code          string
	Name          string
	LimitText     string
	ThresholdText string
	PinnedText    string
	Summary       string
	StatusLabel   string
}

func ToPendingPickupSlotSummaryView(item *PendingPickupSlotSummary) *PendingPickupSlotSummaryView {
	return &PendingPickupSlotSummaryView{
		Code:          item.Code,
		Name:          item.Name,
		LimitText:     strconv.Itoa(item.Limit),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		Summary:       item.Summary,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPendingPickupSlotSummaryViews(items []*PendingPickupSlotSummary) []*PendingPickupSlotSummaryView {
	views := []*PendingPickupSlotSummaryView{}
	for _, item := range items {
		views = append(views, ToPendingPickupSlotSummaryView(item))
	}
	return views
}

func SumPendingPickupSlotSummaryView(view *PendingPickupSlotSummaryView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedLimit) + parsedThreshold, nil
}

// PendingPickupSlotSummaryCoordinator moves pending pickup slot summaries through their life cycle and keeps
// a journal of what it did.
type PendingPickupSlotSummaryCoordinator struct {
	Store     PendingPickupSlotSummaryStore
	Validator *PendingPickupSlotSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingPickupSlotSummaryEngine
}

func (p *PendingPickupSlotSummaryCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingPickupSlotSummaryCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending pickup slot summary %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingPickupSlotSummaryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PendingPickupSlotSummaryCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending pickup slot summary %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingPickupSlotSummaryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PendingPickupSlotSummaryCoordinator) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending pickup slot summary %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingPickupSlotSummaryCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingPickupSlotSummaryCoordinator(store PendingPickupSlotSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingPickupSlotSummaryCoordinator {
	return &PendingPickupSlotSummaryCoordinator{
		Store:     store,
		Validator: DefaultPendingPickupSlotSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingPickupSlotSummaryEngine(flagsValue),
	}
}

func PendingPickupSlotSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func PendingPickupSlotSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PendingPickupSlotSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
