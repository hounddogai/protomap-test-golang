package digest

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

// GlobalPickupSlotCycleStatus where a global pickup slot cycle is in its life cycle.
type GlobalPickupSlotCycleStatus string

const (
	GlobalPickupSlotCycleStatusOpen     GlobalPickupSlotCycleStatus = "open"
	GlobalPickupSlotCycleStatusInReview GlobalPickupSlotCycleStatus = "in_review"
	GlobalPickupSlotCycleStatusResolved GlobalPickupSlotCycleStatus = "resolved"
	GlobalPickupSlotCycleStatusReopened GlobalPickupSlotCycleStatus = "reopened"
	GlobalPickupSlotCycleStatusArchived GlobalPickupSlotCycleStatus = "archived"
)

// GlobalPickupSlotCycle is the record of a global pickup slot cycle and its current status.
type GlobalPickupSlotCycle struct {
	Code         string
	Title        string
	Discount     float64
	Active       bool
	UpdatedAt    int
	LeadTimeDays int
	Tags         []string
	Sequence     int
	BatchSize    int
	Status       GlobalPickupSlotCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPickupSlotCycle) IsTerminal() bool {
	switch g.Status {
	case GlobalPickupSlotCycleStatusArchived:
		return true
	}
	return false
}

func (g *GlobalPickupSlotCycle) CanMoveTo(next GlobalPickupSlotCycleStatus) bool {
	switch g.Status {
	case GlobalPickupSlotCycleStatusOpen:
		return next == GlobalPickupSlotCycleStatusResolved
	case GlobalPickupSlotCycleStatusInReview:
		return next == GlobalPickupSlotCycleStatusResolved || next == GlobalPickupSlotCycleStatusReopened
	case GlobalPickupSlotCycleStatusResolved:
		switch next {
		case GlobalPickupSlotCycleStatusReopened:
			return true
		}
		return false
	case GlobalPickupSlotCycleStatusReopened:
		switch next {
		case GlobalPickupSlotCycleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalPickupSlotCycle) MoveTo(next GlobalPickupSlotCycleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global pickup slot cycle %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalPickupSlotCycle) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Title)
}

func (g *GlobalPickupSlotCycle) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalPickupSlotCycle) WeightedValue() float64 {
	return math.Round(float64(g.BatchSize)*float64(g.Sequence)*100) / 100
}

func (g *GlobalPickupSlotCycle) Copy() *GlobalPickupSlotCycle {
	return &GlobalPickupSlotCycle{
		Code:         g.Code,
		Title:        g.Title,
		Discount:     g.Discount,
		Active:       g.Active,
		UpdatedAt:    g.UpdatedAt,
		LeadTimeDays: g.LeadTimeDays,
		Tags:         g.Tags,
		Sequence:     g.Sequence,
		BatchSize:    g.BatchSize,
		Status:       g.Status,
	}
}

func (g *GlobalPickupSlotCycle) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalPickupSlotCycle starts a global pickup slot cycle in status open.
func NewGlobalPickupSlotCycle(code string, title string) *GlobalPickupSlotCycle {
	return &GlobalPickupSlotCycle{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		Active:       false,
		UpdatedAt:    0,
		LeadTimeDays: 0,
		Tags:         []string{},
		Sequence:     0,
		BatchSize:    0,
		Status:       GlobalPickupSlotCycleStatusOpen,
	}
}

// GlobalPickupSlotCycleRule is a rule a global pickup slot cycle must pass. Check returns its problems, or
// none.
type GlobalPickupSlotCycleRule interface {
	Check(item *GlobalPickupSlotCycle) []string
}

type GlobalPickupSlotCycleRequiredCodeRule struct {
	Message string
}

var _ GlobalPickupSlotCycleRule = (*GlobalPickupSlotCycleRequiredCodeRule)(nil)

func (g *GlobalPickupSlotCycleRequiredCodeRule) Check(item *GlobalPickupSlotCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPickupSlotCycleCodeLengthRule struct {
	MaxLength int
}

var _ GlobalPickupSlotCycleRule = (*GlobalPickupSlotCycleCodeLengthRule)(nil)

func (g *GlobalPickupSlotCycleCodeLengthRule) Check(item *GlobalPickupSlotCycle) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalPickupSlotCycleActiveGuardRule struct {
	Limit float64
}

var _ GlobalPickupSlotCycleRule = (*GlobalPickupSlotCycleActiveGuardRule)(nil)

func (g *GlobalPickupSlotCycleActiveGuardRule) Check(item *GlobalPickupSlotCycle) []string {
	if item.Active && item.Discount > g.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while active", item.Discount, g.Limit)}
	}
	return []string{}
}

type GlobalPickupSlotCycleRequiredTitleRule struct {
	Message string
}

var _ GlobalPickupSlotCycleRule = (*GlobalPickupSlotCycleRequiredTitleRule)(nil)

func (g *GlobalPickupSlotCycleRequiredTitleRule) Check(item *GlobalPickupSlotCycle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPickupSlotCycleCodePrefixRule struct {
	Prefix string
}

var _ GlobalPickupSlotCycleRule = (*GlobalPickupSlotCycleCodePrefixRule)(nil)

func (g *GlobalPickupSlotCycleCodePrefixRule) Check(item *GlobalPickupSlotCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalPickupSlotCycleValidator runs every rule of a global pickup slot cycle.
type GlobalPickupSlotCycleValidator struct {
	Rules []GlobalPickupSlotCycleRule
}

func (g *GlobalPickupSlotCycleValidator) Validate(item *GlobalPickupSlotCycle) []string {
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

func (g *GlobalPickupSlotCycleValidator) RequireValid(item *GlobalPickupSlotCycle) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalPickupSlotCycleValidator) ValidateAll(items []*GlobalPickupSlotCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalPickupSlotCycleValidator() *GlobalPickupSlotCycleValidator {
	return &GlobalPickupSlotCycleValidator{
		Rules: []GlobalPickupSlotCycleRule{
			&GlobalPickupSlotCycleRequiredCodeRule{Message: "global pickup slot cycle needs an entry"},
			&GlobalPickupSlotCycleCodeLengthRule{MaxLength: 32},
			&GlobalPickupSlotCycleActiveGuardRule{Limit: 4.9},
			&GlobalPickupSlotCycleRequiredTitleRule{Message: "global pickup slot cycle needs a value"},
			&GlobalPickupSlotCycleCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// GlobalPickupSlotCycleStore keeps global pickup slot cycles by code.
type GlobalPickupSlotCycleStore interface {
	Find(code string) (*GlobalPickupSlotCycle, bool)
	Save(item *GlobalPickupSlotCycle)
	Remove(code string) bool
	List() []*GlobalPickupSlotCycle
}

// MemoryGlobalPickupSlotCycleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPickupSlotCycleStore struct {
	Items map[string]*GlobalPickupSlotCycle
	Order []string
}

var _ GlobalPickupSlotCycleStore = (*MemoryGlobalPickupSlotCycleStore)(nil)

func (m *MemoryGlobalPickupSlotCycleStore) Find(code string) (*GlobalPickupSlotCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPickupSlotCycleStore) Save(item *GlobalPickupSlotCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPickupSlotCycleStore) Remove(code string) bool {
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

func (m *MemoryGlobalPickupSlotCycleStore) List() []*GlobalPickupSlotCycle {
	out := []*GlobalPickupSlotCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPickupSlotCycleStore() GlobalPickupSlotCycleStore {
	return &MemoryGlobalPickupSlotCycleStore{Items: map[string]*GlobalPickupSlotCycle{}, Order: []string{}}
}

// CachedGlobalPickupSlotCycleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPickupSlotCycleStore struct {
	Inner  GlobalPickupSlotCycleStore
	Cache  *cache.TTLCache[*GlobalPickupSlotCycle]
	Hits   int
	Misses int
}

var _ GlobalPickupSlotCycleStore = (*CachedGlobalPickupSlotCycleStore)(nil)

func (c *CachedGlobalPickupSlotCycleStore) Find(code string) (*GlobalPickupSlotCycle, bool) {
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

func (c *CachedGlobalPickupSlotCycleStore) Save(item *GlobalPickupSlotCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPickupSlotCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPickupSlotCycleStore) List() []*GlobalPickupSlotCycle {
	return c.Inner.List()
}

func NewCachedGlobalPickupSlotCycleStore(inner GlobalPickupSlotCycleStore, ttl int, clockValue clock.Clock) GlobalPickupSlotCycleStore {
	return &CachedGlobalPickupSlotCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPickupSlotCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPickupSlotCycleQuery selects global pickup slot cycles. Empty fields match all.
type GlobalPickupSlotCycleQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (g *GlobalPickupSlotCycleQuery) Matches(item *GlobalPickupSlotCycle) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.BatchSize < g.MinBatchSize {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPickupSlotCycleQuery) Apply(items []*GlobalPickupSlotCycle) []*GlobalPickupSlotCycle {
	matched := collections.Filter(items, func(candidate *GlobalPickupSlotCycle) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPickupSlotCycles(store GlobalPickupSlotCycleStore, query *GlobalPickupSlotCycleQuery) []*GlobalPickupSlotCycle {
	return query.Apply(store.List())
}

// GlobalPickupSlotCycleStep is one step of the global pickup slot cycle calculation.
type GlobalPickupSlotCycleStep interface {
	Describe() string
	Adjust(item *GlobalPickupSlotCycle, value float64) float64
}

type TitleGlobalPickupSlotCycleAdjuster struct {
	Factors map[string]float64
}

var _ GlobalPickupSlotCycleStep = (*TitleGlobalPickupSlotCycleAdjuster)(nil)

func (tgpsca *TitleGlobalPickupSlotCycleAdjuster) Describe() string {
	return "by title"
}

func (tgpsca *TitleGlobalPickupSlotCycleAdjuster) Adjust(item *GlobalPickupSlotCycle, value float64) float64 {
	factor, ok := tgpsca.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentGlobalPickupSlotCycleAdjuster struct {
	Percent float64
}

var _ GlobalPickupSlotCycleStep = (*PercentGlobalPickupSlotCycleAdjuster)(nil)

func (p *PercentGlobalPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalPickupSlotCycleAdjuster) Adjust(item *GlobalPickupSlotCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalPickupSlotCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalPickupSlotCycleStep = (*FlaggedGlobalPickupSlotCycleAdjuster)(nil)

func (f *FlaggedGlobalPickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalPickupSlotCycleAdjuster) Adjust(item *GlobalPickupSlotCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalPickupSlotCycleEngine runs the global pickup slot cycle steps in order and keeps a trace of each.
type GlobalPickupSlotCycleEngine struct {
	Steps   []GlobalPickupSlotCycleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalPickupSlotCycleEngine) Run(item *GlobalPickupSlotCycle) float64 {
	current := item.WeightedValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalPickupSlotCycleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalPickupSlotCycleEngine) EvaluateAll(items []*GlobalPickupSlotCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalPickupSlotCycleEngine(flagsValue *flags.Registry) *GlobalPickupSlotCycleEngine {
	return &GlobalPickupSlotCycleEngine{
		Steps: []GlobalPickupSlotCycleStep{
			&TitleGlobalPickupSlotCycleAdjuster{Factors: map[string]float64{"south": 0.85, "online": 1.01}},
			&PercentGlobalPickupSlotCycleAdjuster{Percent: 22.2},
			&FlaggedGlobalPickupSlotCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "global-pickup-slot-cycle-weighted",
				Percent: -4.6,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 43363.2,
	}
}

// GlobalPickupSlotCycleDesk moves global pickup slot cycles through their life cycle and keeps a journal of
// what it did.
type GlobalPickupSlotCycleDesk struct {
	Store     GlobalPickupSlotCycleStore
	Validator *GlobalPickupSlotCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalPickupSlotCycleEngine
}

func (g *GlobalPickupSlotCycleDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalPickupSlotCycleDesk) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global pickup slot cycle %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalPickupSlotCycleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (g *GlobalPickupSlotCycleDesk) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global pickup slot cycle %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalPickupSlotCycleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (g *GlobalPickupSlotCycleDesk) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global pickup slot cycle %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalPickupSlotCycleDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewGlobalPickupSlotCycleDesk(store GlobalPickupSlotCycleStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalPickupSlotCycleDesk {
	return &GlobalPickupSlotCycleDesk{
		Store:     store,
		Validator: DefaultGlobalPickupSlotCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalPickupSlotCycleEngine(flagsValue),
	}
}

func MergeGlobalPickupSlotCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyGlobalPickupSlotCycle names the band a global pickup slot cycle score falls in.
func ClassifyGlobalPickupSlotCycle(score float64) string {
	if score < 38.8 {
		return "medium"
	}
	if score < 67.4 {
		return "high"
	}
	return "low"
}

func GlobalPickupSlotCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
