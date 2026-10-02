package churndraft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnSnapshotStatus where a churn snapshot is in its life cycle.
type ChurnSnapshotStatus string

const (
	ChurnSnapshotStatusDraft     ChurnSnapshotStatus = "draft"
	ChurnSnapshotStatusPending   ChurnSnapshotStatus = "pending"
	ChurnSnapshotStatusActive    ChurnSnapshotStatus = "active"
	ChurnSnapshotStatusSuspended ChurnSnapshotStatus = "suspended"
	ChurnSnapshotStatusClosed    ChurnSnapshotStatus = "closed"
)

// ChurnSnapshot is a churn snapshot as the churn team keeps it.
type ChurnSnapshot struct {
	Code        string
	Label       string
	SKU         string
	GraceDays   int
	Locale      string
	Timezone    string
	Budget      float64
	ExpiresAt   int
	Description string
	Status      ChurnSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnSnapshot) IsTerminal() bool {
	switch c.Status {
	case ChurnSnapshotStatusClosed:
		return true
	}
	return false
}

func (c *ChurnSnapshot) CanMoveTo(next ChurnSnapshotStatus) bool {
	switch c.Status {
	case ChurnSnapshotStatusDraft:
		switch next {
		case ChurnSnapshotStatusClosed:
			return true
		}
		return false
	case ChurnSnapshotStatusPending:
		return next == ChurnSnapshotStatusActive
	case ChurnSnapshotStatusActive:
		return next == ChurnSnapshotStatusClosed
	case ChurnSnapshotStatusSuspended:
		return next == ChurnSnapshotStatusClosed
	}
	return false
}

func (c *ChurnSnapshot) MoveTo(next ChurnSnapshotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn snapshot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "churn snapshot", c.Code)
}

func (c *ChurnSnapshot) NetExposure() float64 {
	return math.Round((c.Budget+float64(c.ExpiresAt))*100) / 100
}

func (c *ChurnSnapshot) Copy() *ChurnSnapshot {
	return &ChurnSnapshot{
		Code:        c.Code,
		Label:       c.Label,
		SKU:         c.SKU,
		GraceDays:   c.GraceDays,
		Locale:      c.Locale,
		Timezone:    c.Timezone,
		Budget:      c.Budget,
		ExpiresAt:   c.ExpiresAt,
		Description: c.Description,
		Status:      c.Status,
	}
}

func (c *ChurnSnapshot) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewChurnSnapshot starts a churn snapshot in status draft.
func NewChurnSnapshot(code string, label string) *ChurnSnapshot {
	return &ChurnSnapshot{
		Code:        code,
		Label:       label,
		SKU:         "",
		GraceDays:   0,
		Locale:      "",
		Timezone:    "",
		Budget:      0.0,
		ExpiresAt:   0,
		Description: "",
		Status:      ChurnSnapshotStatusDraft,
	}
}

// ChurnSnapshotRule is a rule a churn snapshot must pass. Check returns its problems, or none.
type ChurnSnapshotRule interface {
	Check(item *ChurnSnapshot) []string
}

type ChurnSnapshotAllowedTimezoneRule struct {
	Allowed []string
}

var _ ChurnSnapshotRule = (*ChurnSnapshotAllowedTimezoneRule)(nil)

func (c *ChurnSnapshotAllowedTimezoneRule) Check(item *ChurnSnapshot) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is below minimum", item.Timezone)}
	}
	return []string{}
}

type ChurnSnapshotRequiredCodeRule struct {
	Message string
}

var _ ChurnSnapshotRule = (*ChurnSnapshotRequiredCodeRule)(nil)

func (c *ChurnSnapshotRequiredCodeRule) Check(item *ChurnSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnSnapshotRequiredLabelRule struct {
	Message string
}

var _ ChurnSnapshotRule = (*ChurnSnapshotRequiredLabelRule)(nil)

func (c *ChurnSnapshotRequiredLabelRule) Check(item *ChurnSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ ChurnSnapshotRule = (*ChurnSnapshotLabelLengthRule)(nil)

func (c *ChurnSnapshotLabelLengthRule) Check(item *ChurnSnapshot) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnSnapshotSKULengthRule struct {
	MaxLength int
}

var _ ChurnSnapshotRule = (*ChurnSnapshotSKULengthRule)(nil)

func (c *ChurnSnapshotSKULengthRule) Check(item *ChurnSnapshot) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnSnapshotCodePrefixRule struct {
	Prefix string
}

var _ ChurnSnapshotRule = (*ChurnSnapshotCodePrefixRule)(nil)

func (c *ChurnSnapshotCodePrefixRule) Check(item *ChurnSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChurnSnapshotValidator runs every rule of a churn snapshot.
type ChurnSnapshotValidator struct {
	Rules []ChurnSnapshotRule
}

func (c *ChurnSnapshotValidator) Validate(item *ChurnSnapshot) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnSnapshotValidator) RequireValid(item *ChurnSnapshot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnSnapshotValidator) ValidateAll(items []*ChurnSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnSnapshotValidator() *ChurnSnapshotValidator {
	return &ChurnSnapshotValidator{
		Rules: []ChurnSnapshotRule{
			&ChurnSnapshotAllowedTimezoneRule{Allowed: []string{"pending", "adaptive", "weighted"}},
			&ChurnSnapshotRequiredCodeRule{Message: "churn snapshot needs an entry"},
			&ChurnSnapshotRequiredLabelRule{Message: "churn snapshot needs this field"},
			&ChurnSnapshotLabelLengthRule{MaxLength: 255},
			&ChurnSnapshotSKULengthRule{MaxLength: 80},
			&ChurnSnapshotCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ChurnSnapshotStore keeps churn snapshots by code.
type ChurnSnapshotStore interface {
	Find(code string) (*ChurnSnapshot, bool)
	Save(item *ChurnSnapshot)
	Remove(code string) bool
	List() []*ChurnSnapshot
}

// MemoryChurnSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryChurnSnapshotStore struct {
	Items map[string]*ChurnSnapshot
	Order []string
}

var _ ChurnSnapshotStore = (*MemoryChurnSnapshotStore)(nil)

func (m *MemoryChurnSnapshotStore) Find(code string) (*ChurnSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnSnapshotStore) Save(item *ChurnSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnSnapshotStore) Remove(code string) bool {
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

func (m *MemoryChurnSnapshotStore) List() []*ChurnSnapshot {
	out := []*ChurnSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnSnapshotStore() ChurnSnapshotStore {
	return &MemoryChurnSnapshotStore{Items: map[string]*ChurnSnapshot{}, Order: []string{}}
}

// CachedChurnSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedChurnSnapshotStore struct {
	Inner  ChurnSnapshotStore
	Cache  *cache.TTLCache[*ChurnSnapshot]
	Hits   int
	Misses int
}

var _ ChurnSnapshotStore = (*CachedChurnSnapshotStore)(nil)

func (c *CachedChurnSnapshotStore) Find(code string) (*ChurnSnapshot, bool) {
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

func (c *CachedChurnSnapshotStore) Save(item *ChurnSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnSnapshotStore) List() []*ChurnSnapshot {
	return c.Inner.List()
}

func NewCachedChurnSnapshotStore(inner ChurnSnapshotStore, ttl int, clockValue clock.Clock) ChurnSnapshotStore {
	return &CachedChurnSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnSnapshotQuery selects churn snapshots. Empty fields match all.
type ChurnSnapshotQuery struct {
	Locale       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnSnapshotQuery) Matches(item *ChurnSnapshot) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnSnapshotQuery) Apply(items []*ChurnSnapshot) []*ChurnSnapshot {
	matched := collections.Filter(items, func(candidate *ChurnSnapshot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnSnapshots(store ChurnSnapshotStore, query *ChurnSnapshotQuery) []*ChurnSnapshot {
	return query.Apply(store.List())
}

// ChurnSnapshotStep is one step of the churn snapshot calculation.
type ChurnSnapshotStep interface {
	Describe() string
	Adjust(item *ChurnSnapshot, value float64) float64
}

type MinimumChurnSnapshotAdjuster struct {
	Minimum float64
}

var _ ChurnSnapshotStep = (*MinimumChurnSnapshotAdjuster)(nil)

func (m *MinimumChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredChurnSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnSnapshotStep = (*TieredChurnSnapshotAdjuster)(nil)

func (tcsa *TieredChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type FlaggedChurnSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnSnapshotStep = (*FlaggedChurnSnapshotAdjuster)(nil)

func (f *FlaggedChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChurnSnapshotAdjuster struct {
	Step float64
}

var _ ChurnSnapshotStep = (*RoundingChurnSnapshotAdjuster)(nil)

func (r *RoundingChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapChurnSnapshotAdjuster struct {
	Cap float64
}

var _ ChurnSnapshotStep = (*CapChurnSnapshotAdjuster)(nil)

func (c *CapChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleChurnSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ ChurnSnapshotStep = (*LocaleChurnSnapshotAdjuster)(nil)

func (l *LocaleChurnSnapshotAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleChurnSnapshotAdjuster) Adjust(item *ChurnSnapshot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnSnapshotEngine runs the churn snapshot steps in order and keeps a trace of each.
type ChurnSnapshotEngine struct {
	Steps   []ChurnSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnSnapshotEngine) Run(item *ChurnSnapshot) float64 {
	current := item.NetExposure()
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

func (c *ChurnSnapshotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnSnapshotEngine) EvaluateAll(items []*ChurnSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnSnapshotEngine(flagsValue *flags.Registry) *ChurnSnapshotEngine {
	return &ChurnSnapshotEngine{
		Steps: []ChurnSnapshotStep{
			&MinimumChurnSnapshotAdjuster{Minimum: 12.0},
			&TieredChurnSnapshotAdjuster{
				Bounds: []float64{718.0, 4229.0, 8230.0, 8289.0},
				Rates:  []float64{0.86, 1.11, 1.14, 0.95},
			},
			&FlaggedChurnSnapshotAdjuster{Flags: flagsValue, Flag: "churn-snapshot-batched", Percent: 6.3},
			&RoundingChurnSnapshotAdjuster{Step: 0.1},
			&CapChurnSnapshotAdjuster{Cap: 32623.0},
			&LocaleChurnSnapshotAdjuster{Factors: map[string]float64{"central": 0.78}},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 80834.0,
	}
}

// ChurnSnapshotReport totals of churn snapshots by locale.
type ChurnSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnSnapshotReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnSnapshotReport(title string, items []*ChurnSnapshot, clockValue clock.Clock) *ChurnSnapshotReport {
	groups := collections.GroupBy(items, func(entry *ChurnSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnSnapshot) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnSnapshotManager moves churn snapshots through their life cycle and keeps a journal of what it did.
type ChurnSnapshotManager struct {
	Store     ChurnSnapshotStore
	Validator *ChurnSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnSnapshotEngine
}

func (c *ChurnSnapshotManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnSnapshotManager) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn snapshot %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnSnapshotStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *ChurnSnapshotManager) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn snapshot %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnSnapshotStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *ChurnSnapshotManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn snapshot %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnSnapshotManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewChurnSnapshotManager(store ChurnSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnSnapshotManager {
	return &ChurnSnapshotManager{
		Store:     store,
		Validator: DefaultChurnSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnSnapshotEngine(flagsValue),
	}
}

func ChurnSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeChurnSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeChurnSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeChurnSnapshot() int {
	policy := retry.DefaultPolicy("churn-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
