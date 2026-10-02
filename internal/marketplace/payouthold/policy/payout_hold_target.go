package policy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldTargetStatus where a payout hold target is in its life cycle.
type PayoutHoldTargetStatus string

const (
	PayoutHoldTargetStatusDraft     PayoutHoldTargetStatus = "draft"
	PayoutHoldTargetStatusPending   PayoutHoldTargetStatus = "pending"
	PayoutHoldTargetStatusActive    PayoutHoldTargetStatus = "active"
	PayoutHoldTargetStatusSuspended PayoutHoldTargetStatus = "suspended"
	PayoutHoldTargetStatusClosed    PayoutHoldTargetStatus = "closed"
)

// PayoutHoldTarget is the record of a payout hold target and its current status.
type PayoutHoldTarget struct {
	Code         string
	Label        string
	BasketSize   int
	FloorValue   float64
	Tags         []string
	Ratio        float64
	Revision     int
	ReorderPoint int
	ExpiresAt    int
	Score        float64
	Status       PayoutHoldTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldTarget) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldTargetStatusClosed:
		return true
	}
	return false
}

func (p *PayoutHoldTarget) CanMoveTo(next PayoutHoldTargetStatus) bool {
	switch p.Status {
	case PayoutHoldTargetStatusDraft:
		switch next {
		case PayoutHoldTargetStatusActive, PayoutHoldTargetStatusClosed:
			return true
		}
		return false
	case PayoutHoldTargetStatusPending:
		return next == PayoutHoldTargetStatusActive
	case PayoutHoldTargetStatusActive:
		return next == PayoutHoldTargetStatusSuspended
	case PayoutHoldTargetStatusSuspended:
		return next == PayoutHoldTargetStatusClosed
	}
	return false
}

func (p *PayoutHoldTarget) MoveTo(next PayoutHoldTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PayoutHoldTarget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PayoutHoldTarget) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldTarget) EffectiveExposure() float64 {
	return math.Round((float64(p.ExpiresAt)-float64(p.BasketSize))*100) / 100
}

func (p *PayoutHoldTarget) Copy() *PayoutHoldTarget {
	return &PayoutHoldTarget{
		Code:         p.Code,
		Label:        p.Label,
		BasketSize:   p.BasketSize,
		FloorValue:   p.FloorValue,
		Tags:         p.Tags,
		Ratio:        p.Ratio,
		Revision:     p.Revision,
		ReorderPoint: p.ReorderPoint,
		ExpiresAt:    p.ExpiresAt,
		Score:        p.Score,
		Status:       p.Status,
	}
}

func (p *PayoutHoldTarget) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldTarget starts a payout hold target in status draft.
func NewPayoutHoldTarget(code string, label string) *PayoutHoldTarget {
	return &PayoutHoldTarget{
		Code:         code,
		Label:        label,
		BasketSize:   0,
		FloorValue:   0.0,
		Tags:         []string{},
		Ratio:        0.0,
		Revision:     0,
		ReorderPoint: 0,
		ExpiresAt:    0,
		Score:        0.0,
		Status:       PayoutHoldTargetStatusDraft,
	}
}

// PayoutHoldTargetRule is a rule a payout hold target must pass. Check returns its problems, or none.
type PayoutHoldTargetRule interface {
	Check(item *PayoutHoldTarget) []string
}

type PayoutHoldTargetBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetBasketSizeRangeRule)(nil)

func (p *PayoutHoldTargetBasketSizeRangeRule) Check(item *PayoutHoldTarget) []string {
	value := item.BasketSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldTargetCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetCodeLengthRule)(nil)

func (p *PayoutHoldTargetCodeLengthRule) Check(item *PayoutHoldTarget) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldTargetLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetLabelLengthRule)(nil)

func (p *PayoutHoldTargetLabelLengthRule) Check(item *PayoutHoldTarget) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldTargetTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetTagsLimitRule)(nil)

func (p *PayoutHoldTargetTagsLimitRule) Check(item *PayoutHoldTarget) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PayoutHoldTargetRevisionRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetRevisionRangeRule)(nil)

func (p *PayoutHoldTargetRevisionRangeRule) Check(item *PayoutHoldTarget) []string {
	value := item.Revision
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldTargetFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldTargetRule = (*PayoutHoldTargetFloorValueRangeRule)(nil)

func (p *PayoutHoldTargetFloorValueRangeRule) Check(item *PayoutHoldTarget) []string {
	value := item.FloorValue
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, p.Max))
	}
	return problems
}

// PayoutHoldTargetValidator runs every rule of a payout hold target.
type PayoutHoldTargetValidator struct {
	Rules []PayoutHoldTargetRule
}

func (p *PayoutHoldTargetValidator) Validate(item *PayoutHoldTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PayoutHoldTargetValidator) RequireValid(item *PayoutHoldTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldTargetValidator) ValidateAll(items []*PayoutHoldTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldTargetValidator() *PayoutHoldTargetValidator {
	return &PayoutHoldTargetValidator{
		Rules: []PayoutHoldTargetRule{
			&PayoutHoldTargetBasketSizeRangeRule{Min: 80, Max: 3600},
			&PayoutHoldTargetCodeLengthRule{MaxLength: 86400},
			&PayoutHoldTargetLabelLengthRule{MaxLength: 120},
			&PayoutHoldTargetTagsLimitRule{MaxCount: 16, Banned: []string{"manual", "default", "tiered"}},
			&PayoutHoldTargetRevisionRangeRule{Min: 32, Max: 120},
			&PayoutHoldTargetFloorValueRangeRule{Min: 7.6, Max: 3032.2},
		},
	}
}

// PayoutHoldTargetStore keeps payout hold targets by code.
type PayoutHoldTargetStore interface {
	Find(code string) (*PayoutHoldTarget, bool)
	Save(item *PayoutHoldTarget)
	Remove(code string) bool
	List() []*PayoutHoldTarget
}

// MemoryPayoutHoldTargetStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldTargetStore struct {
	Items map[string]*PayoutHoldTarget
	Order []string
}

var _ PayoutHoldTargetStore = (*MemoryPayoutHoldTargetStore)(nil)

func (m *MemoryPayoutHoldTargetStore) Find(code string) (*PayoutHoldTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldTargetStore) Save(item *PayoutHoldTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldTargetStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldTargetStore) List() []*PayoutHoldTarget {
	out := []*PayoutHoldTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldTargetStore() PayoutHoldTargetStore {
	return &MemoryPayoutHoldTargetStore{Items: map[string]*PayoutHoldTarget{}, Order: []string{}}
}

// CachedPayoutHoldTargetStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldTargetStore struct {
	Inner  PayoutHoldTargetStore
	Cache  *cache.TTLCache[*PayoutHoldTarget]
	Hits   int
	Misses int
}

var _ PayoutHoldTargetStore = (*CachedPayoutHoldTargetStore)(nil)

func (c *CachedPayoutHoldTargetStore) Find(code string) (*PayoutHoldTarget, bool) {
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

func (c *CachedPayoutHoldTargetStore) Save(item *PayoutHoldTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldTargetStore) List() []*PayoutHoldTarget {
	return c.Inner.List()
}

func NewCachedPayoutHoldTargetStore(inner PayoutHoldTargetStore, ttl int, clockValue clock.Clock) PayoutHoldTargetStore {
	return &CachedPayoutHoldTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldTargetQuery selects payout hold targets. Empty fields match all.
type PayoutHoldTargetQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldTargetQuery) Matches(item *PayoutHoldTarget) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldTargetQuery) Apply(items []*PayoutHoldTarget) []*PayoutHoldTarget {
	matched := collections.Filter(items, func(candidate *PayoutHoldTarget) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldTargets(store PayoutHoldTargetStore, query *PayoutHoldTargetQuery) []*PayoutHoldTarget {
	return query.Apply(store.List())
}

// PayoutHoldTargetAdjuster is one step of the payout hold target calculation.
type PayoutHoldTargetAdjuster interface {
	Describe() string
	Adjust(item *PayoutHoldTarget, value float64) float64
}

type RoundingPayoutHoldTargetAdjuster struct {
	Step float64
}

var _ PayoutHoldTargetAdjuster = (*RoundingPayoutHoldTargetAdjuster)(nil)

func (r *RoundingPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPayoutHoldTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldTargetAdjuster = (*FlaggedPayoutHoldTargetAdjuster)(nil)

func (f *FlaggedPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPayoutHoldTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldTargetAdjuster = (*TieredPayoutHoldTargetAdjuster)(nil)

func (tphta *TieredPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphta.Bounds))
}

func (tphta *TieredPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	for index := range len(tphta.Bounds) {
		if value <= tphta.Bounds[index] && index < len(tphta.Rates) {
			return value * tphta.Rates[index]
		}
	}
	return value
}

type LabelPayoutHoldTargetAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldTargetAdjuster = (*LabelPayoutHoldTargetAdjuster)(nil)

func (l *LabelPayoutHoldTargetAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPayoutHoldTargetAdjuster struct {
	Percent float64
}

var _ PayoutHoldTargetAdjuster = (*PercentPayoutHoldTargetAdjuster)(nil)

func (p *PercentPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPayoutHoldTargetAdjuster struct {
	Minimum float64
}

var _ PayoutHoldTargetAdjuster = (*MinimumPayoutHoldTargetAdjuster)(nil)

func (m *MinimumPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldTargetAdjuster) Adjust(item *PayoutHoldTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PayoutHoldTargetEngine runs the payout hold target steps in order and keeps a trace of each.
type PayoutHoldTargetEngine struct {
	Steps   []PayoutHoldTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldTargetEngine) Price(item *PayoutHoldTarget) float64 {
	current := item.EffectiveExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldTargetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldTargetEngine) EvaluateAll(items []*PayoutHoldTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPayoutHoldTargetEngine(flagsValue *flags.Registry) *PayoutHoldTargetEngine {
	return &PayoutHoldTargetEngine{
		Steps: []PayoutHoldTargetAdjuster{
			&RoundingPayoutHoldTargetAdjuster{Step: 5.0},
			&FlaggedPayoutHoldTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-target-tiered",
				Percent: -3.3,
			},
			&TieredPayoutHoldTargetAdjuster{Bounds: []float64{653.0, 8251.0}, Rates: []float64{1.19, 0.94}},
			&LabelPayoutHoldTargetAdjuster{Factors: map[string]float64{"west": 0.87, "retail": 0.94}},
			&PercentPayoutHoldTargetAdjuster{Percent: 18.8},
			&MinimumPayoutHoldTargetAdjuster{Minimum: 24.9},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 20751.0,
	}
}

// PayoutHoldTargetReport totals of payout hold targets by label.
type PayoutHoldTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldTargetReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldTargetReport(title string, items []*PayoutHoldTarget, clockValue clock.Clock) *PayoutHoldTargetReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldTarget) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PayoutHoldTargetManager moves payout hold targets through their life cycle and keeps a journal of what it
// did.
type PayoutHoldTargetManager struct {
	Store     PayoutHoldTargetStore
	Validator *PayoutHoldTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PayoutHoldTargetEngine
}

func (p *PayoutHoldTargetManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldTargetManager) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold target %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldTargetStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PayoutHoldTargetManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold target %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldTargetStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PayoutHoldTargetManager) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("payout hold target %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PayoutHoldTargetManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewPayoutHoldTargetManager(store PayoutHoldTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *PayoutHoldTargetManager {
	return &PayoutHoldTargetManager{
		Store:     store,
		Validator: DefaultPayoutHoldTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPayoutHoldTargetEngine(flagsValue),
	}
}

func PayoutHoldTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizePayoutHoldTargetCode puts a payout hold target code in its canonical PHT- form.
func NormalizePayoutHoldTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHT-") {
		return clean
	}
	return fmt.Sprintf("PHT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePayoutHoldTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PayoutHoldTargetBudgetFit counts how many amounts fit in a budget of 62676.0, in order.
func PayoutHoldTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62676.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
