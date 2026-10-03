// Package proposal holds the global endless aisle proposal records of omnichannel's endless aisle work, and
// the rules, stores, and calculations around them.
package proposal

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalEndlessAisleProposalStatus where a global endless aisle proposal is in its life cycle.
type GlobalEndlessAisleProposalStatus string

const (
	GlobalEndlessAisleProposalStatusProposed  GlobalEndlessAisleProposalStatus = "proposed"
	GlobalEndlessAisleProposalStatusApproved  GlobalEndlessAisleProposalStatus = "approved"
	GlobalEndlessAisleProposalStatusRejected  GlobalEndlessAisleProposalStatus = "rejected"
	GlobalEndlessAisleProposalStatusWithdrawn GlobalEndlessAisleProposalStatus = "withdrawn"
)

// GlobalEndlessAisleProposal is the record of a global endless aisle proposal and its current status.
type GlobalEndlessAisleProposal struct {
	Code       string
	Label      string
	Category   string
	WindowDays int
	Region     string
	Locale     string
	Tags       []string
	Rate       float64
	Priority   int
	Status     GlobalEndlessAisleProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalEndlessAisleProposal) IsTerminal() bool {
	switch g.Status {
	case GlobalEndlessAisleProposalStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalEndlessAisleProposal) CanMoveTo(next GlobalEndlessAisleProposalStatus) bool {
	switch g.Status {
	case GlobalEndlessAisleProposalStatusProposed:
		return next == GlobalEndlessAisleProposalStatusApproved || next == GlobalEndlessAisleProposalStatusWithdrawn
	case GlobalEndlessAisleProposalStatusApproved:
		return next == GlobalEndlessAisleProposalStatusRejected || next == GlobalEndlessAisleProposalStatusWithdrawn
	case GlobalEndlessAisleProposalStatusRejected:
		return next == GlobalEndlessAisleProposalStatusWithdrawn
	}
	return false
}

func (g *GlobalEndlessAisleProposal) MoveTo(next GlobalEndlessAisleProposalStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global endless aisle proposal %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalEndlessAisleProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Label)
}

func (g *GlobalEndlessAisleProposal) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalEndlessAisleProposal) ProjectedVolume() float64 {
	return math.Round(g.Rate*float64(g.Priority)*100) / 100
}

func (g *GlobalEndlessAisleProposal) Copy() *GlobalEndlessAisleProposal {
	return &GlobalEndlessAisleProposal{
		Code:       g.Code,
		Label:      g.Label,
		Category:   g.Category,
		WindowDays: g.WindowDays,
		Region:     g.Region,
		Locale:     g.Locale,
		Tags:       g.Tags,
		Rate:       g.Rate,
		Priority:   g.Priority,
		Status:     g.Status,
	}
}

func (g *GlobalEndlessAisleProposal) GroupKey() string {
	return text.Normalize(g.Category)
}

// NewGlobalEndlessAisleProposal starts a global endless aisle proposal in status proposed.
func NewGlobalEndlessAisleProposal(code string, label string) *GlobalEndlessAisleProposal {
	return &GlobalEndlessAisleProposal{
		Code:       code,
		Label:      label,
		Category:   "",
		WindowDays: 0,
		Region:     "",
		Locale:     "",
		Tags:       []string{},
		Rate:       0.0,
		Priority:   0,
		Status:     GlobalEndlessAisleProposalStatusProposed,
	}
}

// GlobalEndlessAisleProposalRule is a rule a global endless aisle proposal must pass. Check returns its
// problems, or none.
type GlobalEndlessAisleProposalRule interface {
	Check(item *GlobalEndlessAisleProposal) []string
}

type GlobalEndlessAisleProposalRequiredCategoryRule struct {
	Message string
}

var _ GlobalEndlessAisleProposalRule = (*GlobalEndlessAisleProposalRequiredCategoryRule)(nil)

func (g *GlobalEndlessAisleProposalRequiredCategoryRule) Check(item *GlobalEndlessAisleProposal) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalEndlessAisleProposalPriorityRangeRule struct {
	Min int
	Max int
}

var _ GlobalEndlessAisleProposalRule = (*GlobalEndlessAisleProposalPriorityRangeRule)(nil)

func (g *GlobalEndlessAisleProposalPriorityRangeRule) Check(item *GlobalEndlessAisleProposal) []string {
	value := item.Priority
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalEndlessAisleProposalRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalEndlessAisleProposalRule = (*GlobalEndlessAisleProposalRateRangeRule)(nil)

func (g *GlobalEndlessAisleProposalRateRangeRule) Check(item *GlobalEndlessAisleProposal) []string {
	value := item.Rate
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalEndlessAisleProposalWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ GlobalEndlessAisleProposalRule = (*GlobalEndlessAisleProposalWindowDaysRangeRule)(nil)

func (g *GlobalEndlessAisleProposalWindowDaysRangeRule) Check(item *GlobalEndlessAisleProposal) []string {
	value := item.WindowDays
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalEndlessAisleProposalRegionLengthRule struct {
	MaxLength int
}

var _ GlobalEndlessAisleProposalRule = (*GlobalEndlessAisleProposalRegionLengthRule)(nil)

func (g *GlobalEndlessAisleProposalRegionLengthRule) Check(item *GlobalEndlessAisleProposal) []string {
	size := len(item.Region)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalEndlessAisleProposalValidator runs every rule of a global endless aisle proposal.
type GlobalEndlessAisleProposalValidator struct {
	Rules []GlobalEndlessAisleProposalRule
}

func (g *GlobalEndlessAisleProposalValidator) Validate(item *GlobalEndlessAisleProposal) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalEndlessAisleProposalValidator) RequireValid(item *GlobalEndlessAisleProposal) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalEndlessAisleProposalValidator) ValidateAll(items []*GlobalEndlessAisleProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalEndlessAisleProposalValidator() *GlobalEndlessAisleProposalValidator {
	return &GlobalEndlessAisleProposalValidator{
		Rules: []GlobalEndlessAisleProposalRule{
			&GlobalEndlessAisleProposalRequiredCategoryRule{
				Message: "global endless aisle proposal needs a value",
			},
			&GlobalEndlessAisleProposalPriorityRangeRule{Min: 16, Max: 3600},
			&GlobalEndlessAisleProposalRateRangeRule{Min: 4.5, Max: 250.7},
			&GlobalEndlessAisleProposalWindowDaysRangeRule{Min: 1000, Max: 3600},
			&GlobalEndlessAisleProposalRegionLengthRule{MaxLength: 120},
		},
	}
}

// GlobalEndlessAisleProposalStore keeps global endless aisle proposals by code.
type GlobalEndlessAisleProposalStore interface {
	Find(code string) (*GlobalEndlessAisleProposal, bool)
	Save(item *GlobalEndlessAisleProposal)
	Remove(code string) bool
	List() []*GlobalEndlessAisleProposal
}

// MemoryGlobalEndlessAisleProposalStore keeps records in memory, in the order they were first saved.
type MemoryGlobalEndlessAisleProposalStore struct {
	Items map[string]*GlobalEndlessAisleProposal
	Order []string
}

var _ GlobalEndlessAisleProposalStore = (*MemoryGlobalEndlessAisleProposalStore)(nil)

func (m *MemoryGlobalEndlessAisleProposalStore) Find(code string) (*GlobalEndlessAisleProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalEndlessAisleProposalStore) Save(item *GlobalEndlessAisleProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalEndlessAisleProposalStore) Remove(code string) bool {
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

func (m *MemoryGlobalEndlessAisleProposalStore) List() []*GlobalEndlessAisleProposal {
	out := []*GlobalEndlessAisleProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalEndlessAisleProposalStore() GlobalEndlessAisleProposalStore {
	return &MemoryGlobalEndlessAisleProposalStore{
		Items: map[string]*GlobalEndlessAisleProposal{},
		Order: []string{},
	}
}

// CachedGlobalEndlessAisleProposalStore serves reads from a short-lived cache in front of another store.
type CachedGlobalEndlessAisleProposalStore struct {
	Inner  GlobalEndlessAisleProposalStore
	Cache  *cache.TTLCache[*GlobalEndlessAisleProposal]
	Hits   int
	Misses int
}

var _ GlobalEndlessAisleProposalStore = (*CachedGlobalEndlessAisleProposalStore)(nil)

func (c *CachedGlobalEndlessAisleProposalStore) Find(code string) (*GlobalEndlessAisleProposal, bool) {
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

func (c *CachedGlobalEndlessAisleProposalStore) Save(item *GlobalEndlessAisleProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalEndlessAisleProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalEndlessAisleProposalStore) List() []*GlobalEndlessAisleProposal {
	return c.Inner.List()
}

func NewCachedGlobalEndlessAisleProposalStore(inner GlobalEndlessAisleProposalStore, ttl int, clockValue clock.Clock) GlobalEndlessAisleProposalStore {
	return &CachedGlobalEndlessAisleProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalEndlessAisleProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalEndlessAisleProposalQuery selects global endless aisle proposals. Empty fields match all.
type GlobalEndlessAisleProposalQuery struct {
	Category      string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (g *GlobalEndlessAisleProposalQuery) Matches(item *GlobalEndlessAisleProposal) bool {
	if g.Category != "" && text.Normalize(item.Category) != text.Normalize(g.Category) {
		return false
	}
	if item.WindowDays < g.MinWindowDays {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalEndlessAisleProposalQuery) Apply(items []*GlobalEndlessAisleProposal) []*GlobalEndlessAisleProposal {
	matched := collections.Filter(items, func(candidate *GlobalEndlessAisleProposal) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalEndlessAisleProposals(store GlobalEndlessAisleProposalStore, query *GlobalEndlessAisleProposalQuery) []*GlobalEndlessAisleProposal {
	return query.Apply(store.List())
}

// GlobalEndlessAisleProposalFactor is one step of the global endless aisle proposal calculation.
type GlobalEndlessAisleProposalFactor interface {
	Describe() string
	Adjust(item *GlobalEndlessAisleProposal, value float64) float64
}

type RoundingGlobalEndlessAisleProposalAdjuster struct {
	Step float64
}

var _ GlobalEndlessAisleProposalFactor = (*RoundingGlobalEndlessAisleProposalAdjuster)(nil)

func (r *RoundingGlobalEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalEndlessAisleProposalAdjuster) Adjust(item *GlobalEndlessAisleProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryGlobalEndlessAisleProposalAdjuster struct {
	Factors map[string]float64
}

var _ GlobalEndlessAisleProposalFactor = (*CategoryGlobalEndlessAisleProposalAdjuster)(nil)

func (c *CategoryGlobalEndlessAisleProposalAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryGlobalEndlessAisleProposalAdjuster) Adjust(item *GlobalEndlessAisleProposal, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentGlobalEndlessAisleProposalAdjuster struct {
	Percent float64
}

var _ GlobalEndlessAisleProposalFactor = (*PercentGlobalEndlessAisleProposalAdjuster)(nil)

func (p *PercentGlobalEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalEndlessAisleProposalAdjuster) Adjust(item *GlobalEndlessAisleProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalEndlessAisleProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalEndlessAisleProposalFactor = (*FlaggedGlobalEndlessAisleProposalAdjuster)(nil)

func (f *FlaggedGlobalEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalEndlessAisleProposalAdjuster) Adjust(item *GlobalEndlessAisleProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapGlobalEndlessAisleProposalAdjuster struct {
	Cap float64
}

var _ GlobalEndlessAisleProposalFactor = (*CapGlobalEndlessAisleProposalAdjuster)(nil)

func (c *CapGlobalEndlessAisleProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalEndlessAisleProposalAdjuster) Adjust(item *GlobalEndlessAisleProposal, value float64) float64 {
	return min(value, c.Cap)
}

// GlobalEndlessAisleProposalEngine runs the global endless aisle proposal steps in order and keeps a trace of
// each.
type GlobalEndlessAisleProposalEngine struct {
	Steps   []GlobalEndlessAisleProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalEndlessAisleProposalEngine) Evaluate(item *GlobalEndlessAisleProposal) float64 {
	current := item.ProjectedVolume()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalEndlessAisleProposalEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalEndlessAisleProposalEngine) EvaluateAll(items []*GlobalEndlessAisleProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalEndlessAisleProposalEngine(flagsValue *flags.Registry) *GlobalEndlessAisleProposalEngine {
	return &GlobalEndlessAisleProposalEngine{
		Steps: []GlobalEndlessAisleProposalFactor{
			&RoundingGlobalEndlessAisleProposalAdjuster{Step: 0.05},
			&CategoryGlobalEndlessAisleProposalAdjuster{Factors: map[string]float64{"north": 1.1, "west": 0.89}},
			&PercentGlobalEndlessAisleProposalAdjuster{Percent: 11.9},
			&FlaggedGlobalEndlessAisleProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "global-endless-aisle-proposal-regional",
				Percent: -0.9,
			},
			&CapGlobalEndlessAisleProposalAdjuster{Cap: 31545.0},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 33559.7,
	}
}

// GlobalEndlessAisleProposalDesk moves global endless aisle proposals through their life cycle and keeps a
// journal of what it did.
type GlobalEndlessAisleProposalDesk struct {
	Store     GlobalEndlessAisleProposalStore
	Validator *GlobalEndlessAisleProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalEndlessAisleProposalEngine
}

func (g *GlobalEndlessAisleProposalDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalEndlessAisleProposalDesk) Start(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global endless aisle proposal %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalEndlessAisleProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (g *GlobalEndlessAisleProposalDesk) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global endless aisle proposal %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalEndlessAisleProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (g *GlobalEndlessAisleProposalDesk) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global endless aisle proposal %v not found", code)
	}
	result := g.Engine.Evaluate(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalEndlessAisleProposalDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalEndlessAisleProposalDesk(store GlobalEndlessAisleProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalEndlessAisleProposalDesk {
	return &GlobalEndlessAisleProposalDesk{
		Store:     store,
		Validator: DefaultGlobalEndlessAisleProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalEndlessAisleProposalEngine(flagsValue),
	}
}

func GlobalEndlessAisleProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func MergeGlobalEndlessAisleProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
