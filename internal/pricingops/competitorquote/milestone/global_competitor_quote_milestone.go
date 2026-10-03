// Package milestone holds the global competitor quote milestone records of pricingops's competitor quote
// work, and the rules, stores, and calculations around them.
package milestone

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

// GlobalCompetitorQuoteMilestoneStatus where a global competitor quote milestone is in its life cycle.
type GlobalCompetitorQuoteMilestoneStatus string

const (
	GlobalCompetitorQuoteMilestoneStatusIdle     GlobalCompetitorQuoteMilestoneStatus = "idle"
	GlobalCompetitorQuoteMilestoneStatusWarming  GlobalCompetitorQuoteMilestoneStatus = "warming"
	GlobalCompetitorQuoteMilestoneStatusReady    GlobalCompetitorQuoteMilestoneStatus = "ready"
	GlobalCompetitorQuoteMilestoneStatusDraining GlobalCompetitorQuoteMilestoneStatus = "draining"
	GlobalCompetitorQuoteMilestoneStatusStopped  GlobalCompetitorQuoteMilestoneStatus = "stopped"
)

// GlobalCompetitorQuoteMilestone is one global competitor quote milestone, with what the planners need to act
// on it.
type GlobalCompetitorQuoteMilestone struct {
	Code         string
	Title        string
	Attempts     int
	Phone        string
	DiscountRate float64
	ReorderPoint int
	Retries      int
	BatchSize    int
	Revision     int
	Status       GlobalCompetitorQuoteMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCompetitorQuoteMilestone) IsTerminal() bool {
	switch g.Status {
	case GlobalCompetitorQuoteMilestoneStatusStopped:
		return true
	}
	return false
}

func (g *GlobalCompetitorQuoteMilestone) CanMoveTo(next GlobalCompetitorQuoteMilestoneStatus) bool {
	switch g.Status {
	case GlobalCompetitorQuoteMilestoneStatusIdle:
		switch next {
		case GlobalCompetitorQuoteMilestoneStatusReady, GlobalCompetitorQuoteMilestoneStatusStopped:
			return true
		}
		return false
	case GlobalCompetitorQuoteMilestoneStatusWarming:
		return next == GlobalCompetitorQuoteMilestoneStatusReady || next == GlobalCompetitorQuoteMilestoneStatusDraining
	case GlobalCompetitorQuoteMilestoneStatusReady:
		switch next {
		case GlobalCompetitorQuoteMilestoneStatusDraining, GlobalCompetitorQuoteMilestoneStatusStopped:
			return true
		}
		return false
	case GlobalCompetitorQuoteMilestoneStatusDraining:
		switch next {
		case GlobalCompetitorQuoteMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalCompetitorQuoteMilestone) MoveTo(next GlobalCompetitorQuoteMilestoneStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global competitor quote milestone %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Revision += 1
	return nil
}

func (g *GlobalCompetitorQuoteMilestone) Label() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Title)
}

func (g *GlobalCompetitorQuoteMilestone) WeightedVolume() float64 {
	return math.Round(float64(g.BatchSize)*float64(g.Revision)*100) / 100
}

func (g *GlobalCompetitorQuoteMilestone) Copy() *GlobalCompetitorQuoteMilestone {
	return &GlobalCompetitorQuoteMilestone{
		Code:         g.Code,
		Title:        g.Title,
		Attempts:     g.Attempts,
		Phone:        g.Phone,
		DiscountRate: g.DiscountRate,
		ReorderPoint: g.ReorderPoint,
		Retries:      g.Retries,
		BatchSize:    g.BatchSize,
		Revision:     g.Revision,
		Status:       g.Status,
	}
}

func (g *GlobalCompetitorQuoteMilestone) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalCompetitorQuoteMilestone starts a global competitor quote milestone in status idle.
func NewGlobalCompetitorQuoteMilestone(code string, title string) *GlobalCompetitorQuoteMilestone {
	return &GlobalCompetitorQuoteMilestone{
		Code:         code,
		Title:        title,
		Attempts:     0,
		Phone:        "",
		DiscountRate: 0.0,
		ReorderPoint: 0,
		Retries:      0,
		BatchSize:    0,
		Revision:     0,
		Status:       GlobalCompetitorQuoteMilestoneStatusIdle,
	}
}

// GlobalCompetitorQuoteMilestoneRule is a rule a global competitor quote milestone must pass. Check returns
// its problems, or none.
type GlobalCompetitorQuoteMilestoneRule interface {
	Check(item *GlobalCompetitorQuoteMilestone) []string
}

type GlobalCompetitorQuoteMilestoneAttemptsRangeRule struct {
	Min int
	Max int
}

var _ GlobalCompetitorQuoteMilestoneRule = (*GlobalCompetitorQuoteMilestoneAttemptsRangeRule)(nil)

func (g *GlobalCompetitorQuoteMilestoneAttemptsRangeRule) Check(item *GlobalCompetitorQuoteMilestone) []string {
	value := item.Attempts
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCompetitorQuoteMilestoneRule = (*GlobalCompetitorQuoteMilestoneCodeLengthRule)(nil)

func (g *GlobalCompetitorQuoteMilestoneCodeLengthRule) Check(item *GlobalCompetitorQuoteMilestone) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMilestoneRequiredTitleRule struct {
	Message string
}

var _ GlobalCompetitorQuoteMilestoneRule = (*GlobalCompetitorQuoteMilestoneRequiredTitleRule)(nil)

func (g *GlobalCompetitorQuoteMilestoneRequiredTitleRule) Check(item *GlobalCompetitorQuoteMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCompetitorQuoteMilestoneCodePrefixRule struct {
	Prefix string
}

var _ GlobalCompetitorQuoteMilestoneRule = (*GlobalCompetitorQuoteMilestoneCodePrefixRule)(nil)

func (g *GlobalCompetitorQuoteMilestoneCodePrefixRule) Check(item *GlobalCompetitorQuoteMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalCompetitorQuoteMilestoneValidator runs every rule of a global competitor quote milestone.
type GlobalCompetitorQuoteMilestoneValidator struct {
	Rules []GlobalCompetitorQuoteMilestoneRule
}

func (g *GlobalCompetitorQuoteMilestoneValidator) Validate(item *GlobalCompetitorQuoteMilestone) []string {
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

func (g *GlobalCompetitorQuoteMilestoneValidator) RequireValid(item *GlobalCompetitorQuoteMilestone) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCompetitorQuoteMilestoneValidator) ValidateAll(items []*GlobalCompetitorQuoteMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCompetitorQuoteMilestoneValidator() *GlobalCompetitorQuoteMilestoneValidator {
	return &GlobalCompetitorQuoteMilestoneValidator{
		Rules: []GlobalCompetitorQuoteMilestoneRule{
			&GlobalCompetitorQuoteMilestoneAttemptsRangeRule{Min: 255, Max: 1000},
			&GlobalCompetitorQuoteMilestoneCodeLengthRule{MaxLength: 80},
			&GlobalCompetitorQuoteMilestoneRequiredTitleRule{
				Message: "global competitor quote milestone needs this field",
			},
			&GlobalCompetitorQuoteMilestoneCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// GlobalCompetitorQuoteMilestoneStore keeps global competitor quote milestones by code.
type GlobalCompetitorQuoteMilestoneStore interface {
	Find(code string) (*GlobalCompetitorQuoteMilestone, bool)
	Save(item *GlobalCompetitorQuoteMilestone)
	Remove(code string) bool
	List() []*GlobalCompetitorQuoteMilestone
}

// MemoryGlobalCompetitorQuoteMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCompetitorQuoteMilestoneStore struct {
	Items map[string]*GlobalCompetitorQuoteMilestone
	Order []string
}

var _ GlobalCompetitorQuoteMilestoneStore = (*MemoryGlobalCompetitorQuoteMilestoneStore)(nil)

func (m *MemoryGlobalCompetitorQuoteMilestoneStore) Find(code string) (*GlobalCompetitorQuoteMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCompetitorQuoteMilestoneStore) Save(item *GlobalCompetitorQuoteMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCompetitorQuoteMilestoneStore) Remove(code string) bool {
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

func (m *MemoryGlobalCompetitorQuoteMilestoneStore) List() []*GlobalCompetitorQuoteMilestone {
	out := []*GlobalCompetitorQuoteMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCompetitorQuoteMilestoneStore() GlobalCompetitorQuoteMilestoneStore {
	return &MemoryGlobalCompetitorQuoteMilestoneStore{
		Items: map[string]*GlobalCompetitorQuoteMilestone{},
		Order: []string{},
	}
}

// CachedGlobalCompetitorQuoteMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCompetitorQuoteMilestoneStore struct {
	Inner  GlobalCompetitorQuoteMilestoneStore
	Cache  *cache.TTLCache[*GlobalCompetitorQuoteMilestone]
	Hits   int
	Misses int
}

var _ GlobalCompetitorQuoteMilestoneStore = (*CachedGlobalCompetitorQuoteMilestoneStore)(nil)

func (c *CachedGlobalCompetitorQuoteMilestoneStore) Find(code string) (*GlobalCompetitorQuoteMilestone, bool) {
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

func (c *CachedGlobalCompetitorQuoteMilestoneStore) Save(item *GlobalCompetitorQuoteMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCompetitorQuoteMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCompetitorQuoteMilestoneStore) List() []*GlobalCompetitorQuoteMilestone {
	return c.Inner.List()
}

func NewCachedGlobalCompetitorQuoteMilestoneStore(inner GlobalCompetitorQuoteMilestoneStore, ttl int, clockValue clock.Clock) GlobalCompetitorQuoteMilestoneStore {
	return &CachedGlobalCompetitorQuoteMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCompetitorQuoteMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCompetitorQuoteMilestoneQuery selects global competitor quote milestones. Empty fields match all.
type GlobalCompetitorQuoteMilestoneQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (g *GlobalCompetitorQuoteMilestoneQuery) Matches(item *GlobalCompetitorQuoteMilestone) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.Revision < g.MinRevision {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCompetitorQuoteMilestoneQuery) Apply(items []*GlobalCompetitorQuoteMilestone) []*GlobalCompetitorQuoteMilestone {
	matched := collections.Filter(items, func(candidate *GlobalCompetitorQuoteMilestone) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCompetitorQuoteMilestones(store GlobalCompetitorQuoteMilestoneStore, query *GlobalCompetitorQuoteMilestoneQuery) []*GlobalCompetitorQuoteMilestone {
	return query.Apply(store.List())
}

// GlobalCompetitorQuoteMilestoneFactor is one step of the global competitor quote milestone calculation.
type GlobalCompetitorQuoteMilestoneFactor interface {
	Describe() string
	Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64
}

type FlaggedGlobalCompetitorQuoteMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCompetitorQuoteMilestoneFactor = (*FlaggedGlobalCompetitorQuoteMilestoneAdjuster)(nil)

func (f *FlaggedGlobalCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCompetitorQuoteMilestoneAdjuster) Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredGlobalCompetitorQuoteMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalCompetitorQuoteMilestoneFactor = (*TieredGlobalCompetitorQuoteMilestoneAdjuster)(nil)

func (tgcqma *TieredGlobalCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgcqma.Bounds))
}

func (tgcqma *TieredGlobalCompetitorQuoteMilestoneAdjuster) Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64 {
	for index := range len(tgcqma.Bounds) {
		if value <= tgcqma.Bounds[index] && index < len(tgcqma.Rates) {
			return value * tgcqma.Rates[index]
		}
	}
	return value
}

type TitleGlobalCompetitorQuoteMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ GlobalCompetitorQuoteMilestoneFactor = (*TitleGlobalCompetitorQuoteMilestoneAdjuster)(nil)

func (tgcqma *TitleGlobalCompetitorQuoteMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tgcqma *TitleGlobalCompetitorQuoteMilestoneAdjuster) Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64 {
	factor, ok := tgcqma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingGlobalCompetitorQuoteMilestoneAdjuster struct {
	Step float64
}

var _ GlobalCompetitorQuoteMilestoneFactor = (*RoundingGlobalCompetitorQuoteMilestoneAdjuster)(nil)

func (r *RoundingGlobalCompetitorQuoteMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalCompetitorQuoteMilestoneAdjuster) Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type GlobalCompetitorQuoteMilestoneDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ GlobalCompetitorQuoteMilestoneFactor = (*GlobalCompetitorQuoteMilestoneDiscountRateOffsetAdjuster)(nil)

func (g *GlobalCompetitorQuoteMilestoneDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", g.Weight)
}

func (g *GlobalCompetitorQuoteMilestoneDiscountRateOffsetAdjuster) Adjust(item *GlobalCompetitorQuoteMilestone, value float64) float64 {
	return value + item.DiscountRate*g.Weight
}

// GlobalCompetitorQuoteMilestoneEngine runs the global competitor quote milestone steps in order and keeps a
// trace of each.
type GlobalCompetitorQuoteMilestoneEngine struct {
	Steps   []GlobalCompetitorQuoteMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCompetitorQuoteMilestoneEngine) Compute(item *GlobalCompetitorQuoteMilestone) float64 {
	current := item.WeightedVolume()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCompetitorQuoteMilestoneEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCompetitorQuoteMilestoneEngine) EvaluateAll(items []*GlobalCompetitorQuoteMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalCompetitorQuoteMilestoneEngine(flagsValue *flags.Registry) *GlobalCompetitorQuoteMilestoneEngine {
	return &GlobalCompetitorQuoteMilestoneEngine{
		Steps: []GlobalCompetitorQuoteMilestoneFactor{
			&FlaggedGlobalCompetitorQuoteMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "global-competitor-quote-milestone-strict",
				Percent: -2.7,
			},
			&TieredGlobalCompetitorQuoteMilestoneAdjuster{
				Bounds: []float64{3004.0, 6548.0, 6981.0, 8407.0},
				Rates:  []float64{0.89, 0.87, 0.9, 1.05},
			},
			&TitleGlobalCompetitorQuoteMilestoneAdjuster{Factors: map[string]float64{"central": 1.22}},
			&RoundingGlobalCompetitorQuoteMilestoneAdjuster{Step: 0.1},
			&GlobalCompetitorQuoteMilestoneDiscountRateOffsetAdjuster{Weight: 0.21},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 20317.5,
	}
}

// GlobalCompetitorQuoteMilestoneView how screens and exports show a global competitor quote milestone.
type GlobalCompetitorQuoteMilestoneView struct {
	CodeText     string
	Title        string
	Attempts     string
	PhoneText    string
	DiscountRate string
	ReorderPoint string
	Retries      string
	BatchSize    string
	Revision     string
	StatusLabel  string
}

func ToGlobalCompetitorQuoteMilestoneView(item *GlobalCompetitorQuoteMilestone) *GlobalCompetitorQuoteMilestoneView {
	return &GlobalCompetitorQuoteMilestoneView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 120),
		Attempts:     strconv.Itoa(item.Attempts),
		PhoneText:    text.Truncate(item.Phone, 40),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Retries:      strconv.Itoa(item.Retries),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCompetitorQuoteMilestoneViews(items []*GlobalCompetitorQuoteMilestone) []*GlobalCompetitorQuoteMilestoneView {
	views := []*GlobalCompetitorQuoteMilestoneView{}
	for _, item := range items {
		views = append(views, ToGlobalCompetitorQuoteMilestoneView(item))
	}
	return views
}

func SumGlobalCompetitorQuoteMilestoneView(view *GlobalCompetitorQuoteMilestoneView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedAttempts) + parsedDiscountRate + float64(parsedReorderPoint), nil
}

// GlobalCompetitorQuoteMilestoneManager moves global competitor quote milestones through their life cycle and
// keeps a journal of what it did.
type GlobalCompetitorQuoteMilestoneManager struct {
	Store     GlobalCompetitorQuoteMilestoneStore
	Validator *GlobalCompetitorQuoteMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalCompetitorQuoteMilestoneEngine
}

func (g *GlobalCompetitorQuoteMilestoneManager) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCompetitorQuoteMilestoneManager) Start(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote milestone %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCompetitorQuoteMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (g *GlobalCompetitorQuoteMilestoneManager) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote milestone %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCompetitorQuoteMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (g *GlobalCompetitorQuoteMilestoneManager) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global competitor quote milestone %v not found", code)
	}
	result := g.Engine.Compute(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalCompetitorQuoteMilestoneManager) ReviewStale(cutoff int) int {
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

func NewGlobalCompetitorQuoteMilestoneManager(store GlobalCompetitorQuoteMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalCompetitorQuoteMilestoneManager {
	return &GlobalCompetitorQuoteMilestoneManager{
		Store:     store,
		Validator: DefaultGlobalCompetitorQuoteMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalCompetitorQuoteMilestoneEngine(flagsValue),
	}
}

// GlobalCompetitorQuoteMilestoneBudgetFit counts how many amounts fit in a budget of 19749.0, in order.
func GlobalCompetitorQuoteMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19749.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalCompetitorQuoteMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
