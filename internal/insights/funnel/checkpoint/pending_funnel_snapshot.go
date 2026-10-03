package checkpoint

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

// PendingFunnelSnapshotStatus where a pending funnel snapshot is in its life cycle.
type PendingFunnelSnapshotStatus string

const (
	PendingFunnelSnapshotStatusNew     PendingFunnelSnapshotStatus = "new"
	PendingFunnelSnapshotStatusQueued  PendingFunnelSnapshotStatus = "queued"
	PendingFunnelSnapshotStatusRunning PendingFunnelSnapshotStatus = "running"
	PendingFunnelSnapshotStatusDone    PendingFunnelSnapshotStatus = "done"
	PendingFunnelSnapshotStatusFailed  PendingFunnelSnapshotStatus = "failed"
)

// PendingFunnelSnapshot is a pending funnel snapshot. Its code is unique within a tenant.
type PendingFunnelSnapshot struct {
	Code         string
	Title        string
	Limit        int
	EndsAt       int
	MarginRate   float64
	ContactEmail string
	FloorValue   float64
	StartsAt     int
	Source       string
	Amount       float64
	Status       PendingFunnelSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFunnelSnapshot) IsTerminal() bool {
	switch p.Status {
	case PendingFunnelSnapshotStatusFailed:
		return true
	}
	return false
}

func (p *PendingFunnelSnapshot) CanMoveTo(next PendingFunnelSnapshotStatus) bool {
	switch p.Status {
	case PendingFunnelSnapshotStatusNew:
		return next == PendingFunnelSnapshotStatusQueued
	case PendingFunnelSnapshotStatusQueued:
		return next == PendingFunnelSnapshotStatusRunning || next == PendingFunnelSnapshotStatusFailed
	case PendingFunnelSnapshotStatusRunning:
		return next == PendingFunnelSnapshotStatusFailed
	case PendingFunnelSnapshotStatusDone:
		switch next {
		case PendingFunnelSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingFunnelSnapshot) MoveTo(next PendingFunnelSnapshotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending funnel snapshot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PendingFunnelSnapshot) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PendingFunnelSnapshot) AdjustedLoad() float64 {
	return math.Round((float64(p.StartsAt)-p.FloorValue)*100) / 100
}

func (p *PendingFunnelSnapshot) Copy() *PendingFunnelSnapshot {
	return &PendingFunnelSnapshot{
		Code:         p.Code,
		Title:        p.Title,
		Limit:        p.Limit,
		EndsAt:       p.EndsAt,
		MarginRate:   p.MarginRate,
		ContactEmail: p.ContactEmail,
		FloorValue:   p.FloorValue,
		StartsAt:     p.StartsAt,
		Source:       p.Source,
		Amount:       p.Amount,
		Status:       p.Status,
	}
}

func (p *PendingFunnelSnapshot) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPendingFunnelSnapshot starts a pending funnel snapshot in status new.
func NewPendingFunnelSnapshot(code string, title string) *PendingFunnelSnapshot {
	return &PendingFunnelSnapshot{
		Code:         code,
		Title:        title,
		Limit:        0,
		EndsAt:       0,
		MarginRate:   0.0,
		ContactEmail: "",
		FloorValue:   0.0,
		StartsAt:     0,
		Source:       "",
		Amount:       0.0,
		Status:       PendingFunnelSnapshotStatusNew,
	}
}

// PendingFunnelSnapshotRule is a rule a pending funnel snapshot must pass. Check returns its problems, or
// none.
type PendingFunnelSnapshotRule interface {
	Check(item *PendingFunnelSnapshot) []string
}

type PendingFunnelSnapshotWindowRule struct {
	MaxSpan int
}

var _ PendingFunnelSnapshotRule = (*PendingFunnelSnapshotWindowRule)(nil)

func (p *PendingFunnelSnapshotWindowRule) Check(item *PendingFunnelSnapshot) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if p.MaxSpan > 0 && item.EndsAt-item.StartsAt > p.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", p.MaxSpan)}
	}
	return []string{}
}

type PendingFunnelSnapshotFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PendingFunnelSnapshotRule = (*PendingFunnelSnapshotFloorValueRangeRule)(nil)

func (p *PendingFunnelSnapshotFloorValueRangeRule) Check(item *PendingFunnelSnapshot) []string {
	value := item.FloorValue
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingFunnelSnapshotSourceLengthRule struct {
	MaxLength int
}

var _ PendingFunnelSnapshotRule = (*PendingFunnelSnapshotSourceLengthRule)(nil)

func (p *PendingFunnelSnapshotSourceLengthRule) Check(item *PendingFunnelSnapshot) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingFunnelSnapshotValidator runs every rule of a pending funnel snapshot.
type PendingFunnelSnapshotValidator struct {
	Rules []PendingFunnelSnapshotRule
}

func (p *PendingFunnelSnapshotValidator) Validate(item *PendingFunnelSnapshot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingFunnelSnapshotValidator) RequireValid(item *PendingFunnelSnapshot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFunnelSnapshotValidator) ValidateAll(items []*PendingFunnelSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFunnelSnapshotValidator() *PendingFunnelSnapshotValidator {
	return &PendingFunnelSnapshotValidator{
		Rules: []PendingFunnelSnapshotRule{
			&PendingFunnelSnapshotWindowRule{MaxSpan: 1000},
			&PendingFunnelSnapshotFloorValueRangeRule{Min: 9.4, Max: 921.1},
			&PendingFunnelSnapshotSourceLengthRule{MaxLength: 1000},
		},
	}
}

// PendingFunnelSnapshotStore keeps pending funnel snapshots by code.
type PendingFunnelSnapshotStore interface {
	Find(code string) (*PendingFunnelSnapshot, bool)
	Save(item *PendingFunnelSnapshot)
	Remove(code string) bool
	List() []*PendingFunnelSnapshot
}

// MemoryPendingFunnelSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryPendingFunnelSnapshotStore struct {
	Items map[string]*PendingFunnelSnapshot
	Order []string
}

var _ PendingFunnelSnapshotStore = (*MemoryPendingFunnelSnapshotStore)(nil)

func (m *MemoryPendingFunnelSnapshotStore) Find(code string) (*PendingFunnelSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingFunnelSnapshotStore) Save(item *PendingFunnelSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingFunnelSnapshotStore) Remove(code string) bool {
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

func (m *MemoryPendingFunnelSnapshotStore) List() []*PendingFunnelSnapshot {
	out := []*PendingFunnelSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingFunnelSnapshotStore() PendingFunnelSnapshotStore {
	return &MemoryPendingFunnelSnapshotStore{Items: map[string]*PendingFunnelSnapshot{}, Order: []string{}}
}

// CachedPendingFunnelSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedPendingFunnelSnapshotStore struct {
	Inner  PendingFunnelSnapshotStore
	Cache  *cache.TTLCache[*PendingFunnelSnapshot]
	Hits   int
	Misses int
}

var _ PendingFunnelSnapshotStore = (*CachedPendingFunnelSnapshotStore)(nil)

func (c *CachedPendingFunnelSnapshotStore) Find(code string) (*PendingFunnelSnapshot, bool) {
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

func (c *CachedPendingFunnelSnapshotStore) Save(item *PendingFunnelSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingFunnelSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingFunnelSnapshotStore) List() []*PendingFunnelSnapshot {
	return c.Inner.List()
}

func NewCachedPendingFunnelSnapshotStore(inner PendingFunnelSnapshotStore, ttl int, clockValue clock.Clock) PendingFunnelSnapshotStore {
	return &CachedPendingFunnelSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingFunnelSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingFunnelSnapshotQuery selects pending funnel snapshots. Empty fields match all.
type PendingFunnelSnapshotQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PendingFunnelSnapshotQuery) Matches(item *PendingFunnelSnapshot) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingFunnelSnapshotQuery) Apply(items []*PendingFunnelSnapshot) []*PendingFunnelSnapshot {
	matched := collections.Filter(items, func(candidate *PendingFunnelSnapshot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingFunnelSnapshots(store PendingFunnelSnapshotStore, query *PendingFunnelSnapshotQuery) []*PendingFunnelSnapshot {
	return query.Apply(store.List())
}

// PendingFunnelSnapshotAdjuster is one step of the pending funnel snapshot calculation.
type PendingFunnelSnapshotAdjuster interface {
	Describe() string
	Adjust(item *PendingFunnelSnapshot, value float64) float64
}

type FlaggedPendingFunnelSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingFunnelSnapshotAdjuster = (*FlaggedPendingFunnelSnapshotAdjuster)(nil)

func (f *FlaggedPendingFunnelSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingFunnelSnapshotAdjuster) Adjust(item *PendingFunnelSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourcePendingFunnelSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ PendingFunnelSnapshotAdjuster = (*SourcePendingFunnelSnapshotAdjuster)(nil)

func (s *SourcePendingFunnelSnapshotAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePendingFunnelSnapshotAdjuster) Adjust(item *PendingFunnelSnapshot, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPendingFunnelSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingFunnelSnapshotAdjuster = (*TieredPendingFunnelSnapshotAdjuster)(nil)

func (tpfsa *TieredPendingFunnelSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpfsa.Bounds))
}

func (tpfsa *TieredPendingFunnelSnapshotAdjuster) Adjust(item *PendingFunnelSnapshot, value float64) float64 {
	for index := range len(tpfsa.Bounds) {
		if value <= tpfsa.Bounds[index] && index < len(tpfsa.Rates) {
			return value * tpfsa.Rates[index]
		}
	}
	return value
}

type MinimumPendingFunnelSnapshotAdjuster struct {
	Minimum float64
}

var _ PendingFunnelSnapshotAdjuster = (*MinimumPendingFunnelSnapshotAdjuster)(nil)

func (m *MinimumPendingFunnelSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingFunnelSnapshotAdjuster) Adjust(item *PendingFunnelSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingFunnelSnapshotEngine runs the pending funnel snapshot steps in order and keeps a trace of each.
type PendingFunnelSnapshotEngine struct {
	Steps   []PendingFunnelSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingFunnelSnapshotEngine) Compute(item *PendingFunnelSnapshot) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingFunnelSnapshotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingFunnelSnapshotEngine) EvaluateAll(items []*PendingFunnelSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingFunnelSnapshotEngine(flagsValue *flags.Registry) *PendingFunnelSnapshotEngine {
	return &PendingFunnelSnapshotEngine{
		Steps: []PendingFunnelSnapshotAdjuster{
			&FlaggedPendingFunnelSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-funnel-snapshot-adaptive",
				Percent: -5.4,
			},
			&SourcePendingFunnelSnapshotAdjuster{
				Factors: map[string]float64{"west": 1.05, "north": 1.38, "retail": 1.2},
			},
			&TieredPendingFunnelSnapshotAdjuster{Bounds: []float64{4265.0, 6834.0}, Rates: []float64{0.84, 1.1}},
			&MinimumPendingFunnelSnapshotAdjuster{Minimum: 20.9},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 33222.5,
	}
}

// PendingFunnelSnapshotView how screens and exports show a pending funnel snapshot.
type PendingFunnelSnapshotView struct {
	Code             string
	Title            string
	Limit            string
	EndsAtText       string
	MarginRate       string
	ContactEmailText string
	FloorValueText   string
	StartsAt         string
	Source           string
	Amount           string
	StatusLabel      string
}

func ToPendingFunnelSnapshotView(item *PendingFunnelSnapshot) *PendingFunnelSnapshotView {
	return &PendingFunnelSnapshotView{
		Code:             item.Code,
		Title:            item.Title,
		Limit:            strconv.Itoa(item.Limit),
		EndsAtText:       strconv.Itoa(item.EndsAt),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ContactEmailText: text.Truncate(item.ContactEmail, 64),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StartsAt:         strconv.Itoa(item.StartsAt),
		Source:           item.Source,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPendingFunnelSnapshotViews(items []*PendingFunnelSnapshot) []*PendingFunnelSnapshotView {
	views := []*PendingFunnelSnapshotView{}
	for _, item := range items {
		views = append(views, ToPendingFunnelSnapshotView(item))
	}
	return views
}

func SumPendingFunnelSnapshotView(view *PendingFunnelSnapshotView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedLimit) + float64(parsedEndsAt) + parsedMarginRate, nil
}

// PendingFunnelSnapshotReport totals of pending funnel snapshots by source.
type PendingFunnelSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingFunnelSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingFunnelSnapshotReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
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

func BuildPendingFunnelSnapshotReport(title string, items []*PendingFunnelSnapshot, clockValue clock.Clock) *PendingFunnelSnapshotReport {
	groups := collections.GroupBy(items, func(entry *PendingFunnelSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingFunnelSnapshot) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingFunnelSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingFunnelSnapshotManager moves pending funnel snapshots through their life cycle and keeps a journal of
// what it did.
type PendingFunnelSnapshotManager struct {
	Store     PendingFunnelSnapshotStore
	Validator *PendingFunnelSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingFunnelSnapshotEngine
}

func (p *PendingFunnelSnapshotManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingFunnelSnapshotManager) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending funnel snapshot %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingFunnelSnapshotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PendingFunnelSnapshotManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending funnel snapshot %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingFunnelSnapshotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PendingFunnelSnapshotManager) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending funnel snapshot %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingFunnelSnapshotManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPendingFunnelSnapshotManager(store PendingFunnelSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingFunnelSnapshotManager {
	return &PendingFunnelSnapshotManager{
		Store:     store,
		Validator: DefaultPendingFunnelSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingFunnelSnapshotEngine(flagsValue),
	}
}

func PendingFunnelSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyPendingFunnelSnapshot names the band a pending funnel snapshot score falls in.
func ClassifyPendingFunnelSnapshot(score float64) string {
	if score < 2.9 {
		return "high"
	}
	if score < 48.0 {
		return "medium"
	}
	if score < 73.7 {
		return "low"
	}
	return "minimal"
}

func PendingFunnelSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
