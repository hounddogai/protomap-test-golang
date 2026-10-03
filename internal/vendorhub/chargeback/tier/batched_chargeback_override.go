package tier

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

// BatchedChargebackOverrideStatus where a batched chargeback override is in its life cycle.
type BatchedChargebackOverrideStatus string

const (
	BatchedChargebackOverrideStatusNew     BatchedChargebackOverrideStatus = "new"
	BatchedChargebackOverrideStatusQueued  BatchedChargebackOverrideStatus = "queued"
	BatchedChargebackOverrideStatusRunning BatchedChargebackOverrideStatus = "running"
	BatchedChargebackOverrideStatusDone    BatchedChargebackOverrideStatus = "done"
	BatchedChargebackOverrideStatusFailed  BatchedChargebackOverrideStatus = "failed"
)

// BatchedChargebackOverride is a batched chargeback override. Its code is unique within a tenant.
type BatchedChargebackOverride struct {
	Code      string
	Label     string
	Notes     string
	EndsAt    int
	Capacity  int
	Tags      []string
	Name      string
	Region    string
	Margin    float64
	Locale    string
	CreatedAt int
	Status    BatchedChargebackOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedChargebackOverride) IsTerminal() bool {
	switch b.Status {
	case BatchedChargebackOverrideStatusFailed:
		return true
	}
	return false
}

func (b *BatchedChargebackOverride) CanMoveTo(next BatchedChargebackOverrideStatus) bool {
	switch b.Status {
	case BatchedChargebackOverrideStatusNew:
		return next == BatchedChargebackOverrideStatusFailed
	case BatchedChargebackOverrideStatusQueued:
		return next == BatchedChargebackOverrideStatusDone || next == BatchedChargebackOverrideStatusFailed
	case BatchedChargebackOverrideStatusRunning:
		return next == BatchedChargebackOverrideStatusDone
	case BatchedChargebackOverrideStatusDone:
		switch next {
		case BatchedChargebackOverrideStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedChargebackOverride) MoveTo(next BatchedChargebackOverrideStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched chargeback override %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedChargebackOverride) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BatchedChargebackOverride) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedChargebackOverride) NetTotal() float64 {
	return math.Round((float64(b.EndsAt)+b.Margin)*100) / 100
}

func (b *BatchedChargebackOverride) Copy() *BatchedChargebackOverride {
	return &BatchedChargebackOverride{
		Code:      b.Code,
		Label:     b.Label,
		Notes:     b.Notes,
		EndsAt:    b.EndsAt,
		Capacity:  b.Capacity,
		Tags:      b.Tags,
		Name:      b.Name,
		Region:    b.Region,
		Margin:    b.Margin,
		Locale:    b.Locale,
		CreatedAt: b.CreatedAt,
		Status:    b.Status,
	}
}

func (b *BatchedChargebackOverride) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBatchedChargebackOverride starts a batched chargeback override in status new.
func NewBatchedChargebackOverride(code string, label string) *BatchedChargebackOverride {
	return &BatchedChargebackOverride{
		Code:      code,
		Label:     label,
		Notes:     "",
		EndsAt:    0,
		Capacity:  0,
		Tags:      []string{},
		Name:      "",
		Region:    "",
		Margin:    0.0,
		Locale:    "",
		CreatedAt: 0,
		Status:    BatchedChargebackOverrideStatusNew,
	}
}

// BatchedChargebackOverrideRule is a rule a batched chargeback override must pass. Check returns its
// problems, or none.
type BatchedChargebackOverrideRule interface {
	Check(item *BatchedChargebackOverride) []string
}

type BatchedChargebackOverrideRequiredNotesRule struct {
	Message string
}

var _ BatchedChargebackOverrideRule = (*BatchedChargebackOverrideRequiredNotesRule)(nil)

func (b *BatchedChargebackOverrideRequiredNotesRule) Check(item *BatchedChargebackOverride) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedChargebackOverrideRequiredLabelRule struct {
	Message string
}

var _ BatchedChargebackOverrideRule = (*BatchedChargebackOverrideRequiredLabelRule)(nil)

func (b *BatchedChargebackOverrideRequiredLabelRule) Check(item *BatchedChargebackOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedChargebackOverrideAllowedRegionRule struct {
	Allowed []string
}

var _ BatchedChargebackOverrideRule = (*BatchedChargebackOverrideAllowedRegionRule)(nil)

func (b *BatchedChargebackOverrideAllowedRegionRule) Check(item *BatchedChargebackOverride) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is below minimum", item.Region)}
	}
	return []string{}
}

type BatchedChargebackOverrideNotesLengthRule struct {
	MaxLength int
}

var _ BatchedChargebackOverrideRule = (*BatchedChargebackOverrideNotesLengthRule)(nil)

func (b *BatchedChargebackOverrideNotesLengthRule) Check(item *BatchedChargebackOverride) []string {
	size := len(item.Notes)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedChargebackOverrideValidator runs every rule of a batched chargeback override.
type BatchedChargebackOverrideValidator struct {
	Rules []BatchedChargebackOverrideRule
}

func (b *BatchedChargebackOverrideValidator) Validate(item *BatchedChargebackOverride) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedChargebackOverrideValidator) RequireValid(item *BatchedChargebackOverride) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedChargebackOverrideValidator) ValidateAll(items []*BatchedChargebackOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedChargebackOverrideValidator() *BatchedChargebackOverrideValidator {
	return &BatchedChargebackOverrideValidator{
		Rules: []BatchedChargebackOverrideRule{
			&BatchedChargebackOverrideRequiredNotesRule{Message: "batched chargeback override needs this field"},
			&BatchedChargebackOverrideRequiredLabelRule{Message: "batched chargeback override needs a value"},
			&BatchedChargebackOverrideAllowedRegionRule{Allowed: []string{"fallback"}},
			&BatchedChargebackOverrideNotesLengthRule{MaxLength: 120},
		},
	}
}

// BatchedChargebackOverrideStore keeps batched chargeback overrides by code.
type BatchedChargebackOverrideStore interface {
	Find(code string) (*BatchedChargebackOverride, bool)
	Save(item *BatchedChargebackOverride)
	Remove(code string) bool
	List() []*BatchedChargebackOverride
}

// MemoryBatchedChargebackOverrideStore keeps records in memory, in the order they were first saved.
type MemoryBatchedChargebackOverrideStore struct {
	Items map[string]*BatchedChargebackOverride
	Order []string
}

var _ BatchedChargebackOverrideStore = (*MemoryBatchedChargebackOverrideStore)(nil)

func (m *MemoryBatchedChargebackOverrideStore) Find(code string) (*BatchedChargebackOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedChargebackOverrideStore) Save(item *BatchedChargebackOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedChargebackOverrideStore) Remove(code string) bool {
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

func (m *MemoryBatchedChargebackOverrideStore) List() []*BatchedChargebackOverride {
	out := []*BatchedChargebackOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedChargebackOverrideStore() BatchedChargebackOverrideStore {
	return &MemoryBatchedChargebackOverrideStore{
		Items: map[string]*BatchedChargebackOverride{},
		Order: []string{},
	}
}

// CachedBatchedChargebackOverrideStore serves reads from a short-lived cache in front of another store.
type CachedBatchedChargebackOverrideStore struct {
	Inner  BatchedChargebackOverrideStore
	Cache  *cache.TTLCache[*BatchedChargebackOverride]
	Hits   int
	Misses int
}

var _ BatchedChargebackOverrideStore = (*CachedBatchedChargebackOverrideStore)(nil)

func (c *CachedBatchedChargebackOverrideStore) Find(code string) (*BatchedChargebackOverride, bool) {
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

func (c *CachedBatchedChargebackOverrideStore) Save(item *BatchedChargebackOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedChargebackOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedChargebackOverrideStore) List() []*BatchedChargebackOverride {
	return c.Inner.List()
}

func NewCachedBatchedChargebackOverrideStore(inner BatchedChargebackOverrideStore, ttl int, clockValue clock.Clock) BatchedChargebackOverrideStore {
	return &CachedBatchedChargebackOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedChargebackOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedChargebackOverrideQuery selects batched chargeback overrides. Empty fields match all.
type BatchedChargebackOverrideQuery struct {
	Region    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (b *BatchedChargebackOverrideQuery) Matches(item *BatchedChargebackOverride) bool {
	if b.Region != "" && text.Normalize(item.Region) != text.Normalize(b.Region) {
		return false
	}
	if item.EndsAt < b.MinEndsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedChargebackOverrideQuery) Apply(items []*BatchedChargebackOverride) []*BatchedChargebackOverride {
	matched := collections.Filter(items, func(candidate *BatchedChargebackOverride) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedChargebackOverrides(store BatchedChargebackOverrideStore, query *BatchedChargebackOverrideQuery) []*BatchedChargebackOverride {
	return query.Apply(store.List())
}

// BatchedChargebackOverrideFactor is one step of the batched chargeback override calculation.
type BatchedChargebackOverrideFactor interface {
	Describe() string
	Adjust(item *BatchedChargebackOverride, value float64) float64
}

type CapBatchedChargebackOverrideAdjuster struct {
	Cap float64
}

var _ BatchedChargebackOverrideFactor = (*CapBatchedChargebackOverrideAdjuster)(nil)

func (c *CapBatchedChargebackOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedChargebackOverrideAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBatchedChargebackOverrideAdjuster struct {
	Minimum float64
}

var _ BatchedChargebackOverrideFactor = (*MinimumBatchedChargebackOverrideAdjuster)(nil)

func (m *MinimumBatchedChargebackOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedChargebackOverrideAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type BatchedChargebackOverrideCapacityOffsetAdjuster struct {
	Weight float64
}

var _ BatchedChargebackOverrideFactor = (*BatchedChargebackOverrideCapacityOffsetAdjuster)(nil)

func (b *BatchedChargebackOverrideCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", b.Weight)
}

func (b *BatchedChargebackOverrideCapacityOffsetAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	return value + float64(item.Capacity)*b.Weight
}

type TieredBatchedChargebackOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedChargebackOverrideFactor = (*TieredBatchedChargebackOverrideAdjuster)(nil)

func (tbcoa *TieredBatchedChargebackOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbcoa.Bounds))
}

func (tbcoa *TieredBatchedChargebackOverrideAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	for index := range len(tbcoa.Bounds) {
		if value <= tbcoa.Bounds[index] && index < len(tbcoa.Rates) {
			return value * tbcoa.Rates[index]
		}
	}
	return value
}

type PercentBatchedChargebackOverrideAdjuster struct {
	Percent float64
}

var _ BatchedChargebackOverrideFactor = (*PercentBatchedChargebackOverrideAdjuster)(nil)

func (p *PercentBatchedChargebackOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedChargebackOverrideAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedBatchedChargebackOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedChargebackOverrideFactor = (*FlaggedBatchedChargebackOverrideAdjuster)(nil)

func (f *FlaggedBatchedChargebackOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedChargebackOverrideAdjuster) Adjust(item *BatchedChargebackOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BatchedChargebackOverrideEngine runs the batched chargeback override steps in order and keeps a trace of
// each.
type BatchedChargebackOverrideEngine struct {
	Steps   []BatchedChargebackOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedChargebackOverrideEngine) Price(item *BatchedChargebackOverride) float64 {
	current := item.NetTotal()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedChargebackOverrideEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedChargebackOverrideEngine) EvaluateAll(items []*BatchedChargebackOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBatchedChargebackOverrideEngine(flagsValue *flags.Registry) *BatchedChargebackOverrideEngine {
	return &BatchedChargebackOverrideEngine{
		Steps: []BatchedChargebackOverrideFactor{
			&CapBatchedChargebackOverrideAdjuster{Cap: 38782.0},
			&MinimumBatchedChargebackOverrideAdjuster{Minimum: 11.7},
			&BatchedChargebackOverrideCapacityOffsetAdjuster{Weight: 0.81},
			&TieredBatchedChargebackOverrideAdjuster{
				Bounds: []float64{4036.0, 4317.0},
				Rates:  []float64{0.98, 1.19},
			},
			&PercentBatchedChargebackOverrideAdjuster{Percent: -20.5},
			&FlaggedBatchedChargebackOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-chargeback-override-weighted",
				Percent: -1.1,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 30564.2,
	}
}

// BatchedChargebackOverrideReport totals of batched chargeback overrides by region.
type BatchedChargebackOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedChargebackOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedChargebackOverrideReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedChargebackOverrideReport(title string, items []*BatchedChargebackOverride, clockValue clock.Clock) *BatchedChargebackOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &BatchedChargebackOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedChargebackOverrideManager moves batched chargeback overrides through their life cycle and keeps a
// journal of what it did.
type BatchedChargebackOverrideManager struct {
	Store     BatchedChargebackOverrideStore
	Validator *BatchedChargebackOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedChargebackOverrideEngine
}

func (b *BatchedChargebackOverrideManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedChargebackOverrideManager) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched chargeback override %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedChargebackOverrideStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BatchedChargebackOverrideManager) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched chargeback override %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedChargebackOverrideStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BatchedChargebackOverrideManager) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched chargeback override %v not found", code)
	}
	result := b.Engine.Price(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedChargebackOverrideManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedChargebackOverrideManager(store BatchedChargebackOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedChargebackOverrideManager {
	return &BatchedChargebackOverrideManager{
		Store:     store,
		Validator: DefaultBatchedChargebackOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedChargebackOverrideEngine(flagsValue),
	}
}

func BatchedChargebackOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyBatchedChargebackOverride names the band a batched chargeback override score falls in.
func ClassifyBatchedChargebackOverride(score float64) string {
	if score < 68.2 {
		return "elevated"
	}
	if score < 96.3 {
		return "ok"
	}
	return "minimal"
}

func BatchedChargebackOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
