package segment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalVarianceQuotaStatus where a global variance quota is in its life cycle.
type GlobalVarianceQuotaStatus string

const (
	GlobalVarianceQuotaStatusIdle     GlobalVarianceQuotaStatus = "idle"
	GlobalVarianceQuotaStatusWarming  GlobalVarianceQuotaStatus = "warming"
	GlobalVarianceQuotaStatusReady    GlobalVarianceQuotaStatus = "ready"
	GlobalVarianceQuotaStatusDraining GlobalVarianceQuotaStatus = "draining"
	GlobalVarianceQuotaStatusStopped  GlobalVarianceQuotaStatus = "stopped"
)

// GlobalVarianceQuota is one global variance quota, with what the planners need to act on it.
type GlobalVarianceQuota struct {
	Code            string
	Name            string
	DurationMinutes int
	Cost            float64
	Archived        bool
	Label           string
	Status          GlobalVarianceQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalVarianceQuota) IsTerminal() bool {
	switch g.Status {
	case GlobalVarianceQuotaStatusStopped:
		return true
	}
	return false
}

func (g *GlobalVarianceQuota) CanMoveTo(next GlobalVarianceQuotaStatus) bool {
	switch g.Status {
	case GlobalVarianceQuotaStatusIdle:
		return next == GlobalVarianceQuotaStatusReady || next == GlobalVarianceQuotaStatusDraining
	case GlobalVarianceQuotaStatusWarming:
		return next == GlobalVarianceQuotaStatusStopped
	case GlobalVarianceQuotaStatusReady:
		return next == GlobalVarianceQuotaStatusDraining || next == GlobalVarianceQuotaStatusStopped
	case GlobalVarianceQuotaStatusDraining:
		switch next {
		case GlobalVarianceQuotaStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalVarianceQuota) MoveTo(next GlobalVarianceQuotaStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global variance quota %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalVarianceQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Name)
}

func (g *GlobalVarianceQuota) AdjustedValue() float64 {
	return math.Round(g.Cost*float64(g.DurationMinutes)*100) / 100
}

func (g *GlobalVarianceQuota) Copy() *GlobalVarianceQuota {
	return &GlobalVarianceQuota{
		Code:            g.Code,
		Name:            g.Name,
		DurationMinutes: g.DurationMinutes,
		Cost:            g.Cost,
		Archived:        g.Archived,
		Label:           g.Label,
		Status:          g.Status,
	}
}

func (g *GlobalVarianceQuota) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalVarianceQuota starts a global variance quota in status idle.
func NewGlobalVarianceQuota(code string, name string) *GlobalVarianceQuota {
	return &GlobalVarianceQuota{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Cost:            0.0,
		Archived:        false,
		Label:           "",
		Status:          GlobalVarianceQuotaStatusIdle,
	}
}

// GlobalVarianceQuotaRule is a rule a global variance quota must pass. Check returns its problems, or none.
type GlobalVarianceQuotaRule interface {
	Check(item *GlobalVarianceQuota) []string
}

type GlobalVarianceQuotaRequiredCodeRule struct {
	Message string
}

var _ GlobalVarianceQuotaRule = (*GlobalVarianceQuotaRequiredCodeRule)(nil)

func (g *GlobalVarianceQuotaRequiredCodeRule) Check(item *GlobalVarianceQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalVarianceQuotaRequiredNameRule struct {
	Message string
}

var _ GlobalVarianceQuotaRule = (*GlobalVarianceQuotaRequiredNameRule)(nil)

func (g *GlobalVarianceQuotaRequiredNameRule) Check(item *GlobalVarianceQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalVarianceQuotaCodePrefixRule struct {
	Prefix string
}

var _ GlobalVarianceQuotaRule = (*GlobalVarianceQuotaCodePrefixRule)(nil)

func (g *GlobalVarianceQuotaCodePrefixRule) Check(item *GlobalVarianceQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalVarianceQuotaDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ GlobalVarianceQuotaRule = (*GlobalVarianceQuotaDurationMinutesRangeRule)(nil)

func (g *GlobalVarianceQuotaDurationMinutesRangeRule) Check(item *GlobalVarianceQuota) []string {
	value := item.DurationMinutes
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalVarianceQuotaValidator runs every rule of a global variance quota.
type GlobalVarianceQuotaValidator struct {
	Rules []GlobalVarianceQuotaRule
}

func (g *GlobalVarianceQuotaValidator) Validate(item *GlobalVarianceQuota) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalVarianceQuotaValidator) RequireValid(item *GlobalVarianceQuota) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalVarianceQuotaValidator) ValidateAll(items []*GlobalVarianceQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalVarianceQuotaValidator() *GlobalVarianceQuotaValidator {
	return &GlobalVarianceQuotaValidator{
		Rules: []GlobalVarianceQuotaRule{
			&GlobalVarianceQuotaRequiredCodeRule{Message: "global variance quota needs this field"},
			&GlobalVarianceQuotaRequiredNameRule{Message: "global variance quota needs this field"},
			&GlobalVarianceQuotaCodePrefixRule{Prefix: "Q"},
			&GlobalVarianceQuotaDurationMinutesRangeRule{Min: 80, Max: 80},
		},
	}
}

// GlobalVarianceQuotaStore keeps global variance quotas by code.
type GlobalVarianceQuotaStore interface {
	Find(code string) (*GlobalVarianceQuota, bool)
	Save(item *GlobalVarianceQuota)
	Remove(code string) bool
	List() []*GlobalVarianceQuota
}

// MemoryGlobalVarianceQuotaStore keeps records in memory, in the order they were first saved.
type MemoryGlobalVarianceQuotaStore struct {
	Items map[string]*GlobalVarianceQuota
	Order []string
}

var _ GlobalVarianceQuotaStore = (*MemoryGlobalVarianceQuotaStore)(nil)

func (m *MemoryGlobalVarianceQuotaStore) Find(code string) (*GlobalVarianceQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalVarianceQuotaStore) Save(item *GlobalVarianceQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalVarianceQuotaStore) Remove(code string) bool {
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

func (m *MemoryGlobalVarianceQuotaStore) List() []*GlobalVarianceQuota {
	out := []*GlobalVarianceQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalVarianceQuotaStore() GlobalVarianceQuotaStore {
	return &MemoryGlobalVarianceQuotaStore{Items: map[string]*GlobalVarianceQuota{}, Order: []string{}}
}

// CachedGlobalVarianceQuotaStore serves reads from a short-lived cache in front of another store.
type CachedGlobalVarianceQuotaStore struct {
	Inner  GlobalVarianceQuotaStore
	Cache  *cache.TTLCache[*GlobalVarianceQuota]
	Hits   int
	Misses int
}

var _ GlobalVarianceQuotaStore = (*CachedGlobalVarianceQuotaStore)(nil)

func (c *CachedGlobalVarianceQuotaStore) Find(code string) (*GlobalVarianceQuota, bool) {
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

func (c *CachedGlobalVarianceQuotaStore) Save(item *GlobalVarianceQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalVarianceQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalVarianceQuotaStore) List() []*GlobalVarianceQuota {
	return c.Inner.List()
}

func NewCachedGlobalVarianceQuotaStore(inner GlobalVarianceQuotaStore, ttl int, clockValue clock.Clock) GlobalVarianceQuotaStore {
	return &CachedGlobalVarianceQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalVarianceQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalVarianceQuotaQuery selects global variance quotas. Empty fields match all.
type GlobalVarianceQuotaQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (g *GlobalVarianceQuotaQuery) Matches(item *GlobalVarianceQuota) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.DurationMinutes < g.MinDurationMinutes {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalVarianceQuotaQuery) Apply(items []*GlobalVarianceQuota) []*GlobalVarianceQuota {
	matched := collections.Filter(items, func(candidate *GlobalVarianceQuota) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalVarianceQuotas(store GlobalVarianceQuotaStore, query *GlobalVarianceQuotaQuery) []*GlobalVarianceQuota {
	return query.Apply(store.List())
}

// GlobalVarianceQuotaFactor is one step of the global variance quota calculation.
type GlobalVarianceQuotaFactor interface {
	Describe() string
	Adjust(item *GlobalVarianceQuota, value float64) float64
}

type MinimumGlobalVarianceQuotaAdjuster struct {
	Minimum float64
}

var _ GlobalVarianceQuotaFactor = (*MinimumGlobalVarianceQuotaAdjuster)(nil)

func (m *MinimumGlobalVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalVarianceQuotaAdjuster) Adjust(item *GlobalVarianceQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentGlobalVarianceQuotaAdjuster struct {
	Percent float64
}

var _ GlobalVarianceQuotaFactor = (*PercentGlobalVarianceQuotaAdjuster)(nil)

func (p *PercentGlobalVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalVarianceQuotaAdjuster) Adjust(item *GlobalVarianceQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredGlobalVarianceQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalVarianceQuotaFactor = (*TieredGlobalVarianceQuotaAdjuster)(nil)

func (tgvqa *TieredGlobalVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgvqa.Bounds))
}

func (tgvqa *TieredGlobalVarianceQuotaAdjuster) Adjust(item *GlobalVarianceQuota, value float64) float64 {
	for index := range len(tgvqa.Bounds) {
		if value <= tgvqa.Bounds[index] && index < len(tgvqa.Rates) {
			return value * tgvqa.Rates[index]
		}
	}
	return value
}

type RoundingGlobalVarianceQuotaAdjuster struct {
	Step float64
}

var _ GlobalVarianceQuotaFactor = (*RoundingGlobalVarianceQuotaAdjuster)(nil)

func (r *RoundingGlobalVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalVarianceQuotaAdjuster) Adjust(item *GlobalVarianceQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type GlobalVarianceQuotaDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ GlobalVarianceQuotaFactor = (*GlobalVarianceQuotaDurationMinutesOffsetAdjuster)(nil)

func (g *GlobalVarianceQuotaDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", g.Weight)
}

func (g *GlobalVarianceQuotaDurationMinutesOffsetAdjuster) Adjust(item *GlobalVarianceQuota, value float64) float64 {
	return value + float64(item.DurationMinutes)*g.Weight
}

// GlobalVarianceQuotaEngine runs the global variance quota steps in order and keeps a trace of each.
type GlobalVarianceQuotaEngine struct {
	Steps   []GlobalVarianceQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalVarianceQuotaEngine) Evaluate(item *GlobalVarianceQuota) float64 {
	current := item.AdjustedValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalVarianceQuotaEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalVarianceQuotaEngine) EvaluateAll(items []*GlobalVarianceQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalVarianceQuotaEngine() *GlobalVarianceQuotaEngine {
	return &GlobalVarianceQuotaEngine{
		Steps: []GlobalVarianceQuotaFactor{
			&MinimumGlobalVarianceQuotaAdjuster{Minimum: 3.7},
			&PercentGlobalVarianceQuotaAdjuster{Percent: 3.3},
			&TieredGlobalVarianceQuotaAdjuster{
				Bounds: []float64{1140.0, 3619.0, 6870.0, 7096.0},
				Rates:  []float64{1.07, 0.91, 1.12, 0.97},
			},
			&RoundingGlobalVarianceQuotaAdjuster{Step: 5.0},
			&GlobalVarianceQuotaDurationMinutesOffsetAdjuster{Weight: 1.72},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 69167.3,
	}
}

// GlobalVarianceQuotaView how screens and exports show a global variance quota.
type GlobalVarianceQuotaView struct {
	CodeText        string
	Name            string
	DurationMinutes string
	Cost            string
	Archived        string
	Label           string
	StatusLabel     string
}

func ToGlobalVarianceQuotaView(item *GlobalVarianceQuota) *GlobalVarianceQuotaView {
	return &GlobalVarianceQuotaView{
		CodeText:        item.Code,
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Archived:        fmt.Sprintf("%v", item.Archived),
		Label:           item.Label,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalVarianceQuotaViews(items []*GlobalVarianceQuota) []*GlobalVarianceQuotaView {
	views := []*GlobalVarianceQuotaView{}
	for _, item := range items {
		views = append(views, ToGlobalVarianceQuotaView(item))
	}
	return views
}

func SumGlobalVarianceQuotaView(view *GlobalVarianceQuotaView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedCost, nil
}

// GlobalVarianceQuotaCoordinator moves global variance quotas through their life cycle and keeps a journal of
// what it did.
type GlobalVarianceQuotaCoordinator struct {
	Store     GlobalVarianceQuotaStore
	Validator *GlobalVarianceQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalVarianceQuotaEngine
}

func (g *GlobalVarianceQuotaCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalVarianceQuotaCoordinator) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global variance quota %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalVarianceQuotaStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (g *GlobalVarianceQuotaCoordinator) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global variance quota %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalVarianceQuotaStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (g *GlobalVarianceQuotaCoordinator) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global variance quota %v not found", code)
	}
	result := g.Engine.Evaluate(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalVarianceQuotaCoordinator) Scan(cutoff int) int {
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

func NewGlobalVarianceQuotaCoordinator(store GlobalVarianceQuotaStore, clockValue clock.Clock) *GlobalVarianceQuotaCoordinator {
	return &GlobalVarianceQuotaCoordinator{
		Store:     store,
		Validator: DefaultGlobalVarianceQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalVarianceQuotaEngine(),
	}
}

func GlobalVarianceQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeGlobalVarianceQuota runs the default retry policy against a probe that succeeds late.
func ProbeGlobalVarianceQuota() int {
	policy := retry.DefaultPolicy("global-variance-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyGlobalVarianceQuota names the band a global variance quota score falls in.
func ClassifyGlobalVarianceQuota(score float64) string {
	if score < 26.9 {
		return "medium"
	}
	if score < 32.6 {
		return "watch"
	}
	if score < 38.5 {
		return "minimal"
	}
	if score < 45.4 {
		return "ok"
	}
	return "high"
}

// GlobalVarianceQuotaBudgetFit counts how many amounts fit in a budget of 99104.0, in order.
func GlobalVarianceQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99104.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
