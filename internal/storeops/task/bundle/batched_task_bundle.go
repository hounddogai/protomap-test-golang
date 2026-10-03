// Package bundle holds the batched task bundle records of storeops's task work, and the rules, stores, and
// calculations around them.
package bundle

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

// BatchedTaskBundleStatus where a batched task bundle is in its life cycle.
type BatchedTaskBundleStatus string

const (
	BatchedTaskBundleStatusIdle     BatchedTaskBundleStatus = "idle"
	BatchedTaskBundleStatusWarming  BatchedTaskBundleStatus = "warming"
	BatchedTaskBundleStatusReady    BatchedTaskBundleStatus = "ready"
	BatchedTaskBundleStatusDraining BatchedTaskBundleStatus = "draining"
	BatchedTaskBundleStatusStopped  BatchedTaskBundleStatus = "stopped"
)

// BatchedTaskBundle is a batched task bundle. Its code is unique within a tenant.
type BatchedTaskBundle struct {
	Code      string
	Title     string
	Label     string
	Capacity  int
	Retries   int
	GraceDays int
	Currency  string
	Brand     string
	Status    BatchedTaskBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedTaskBundle) IsTerminal() bool {
	switch b.Status {
	case BatchedTaskBundleStatusStopped:
		return true
	}
	return false
}

func (b *BatchedTaskBundle) CanMoveTo(next BatchedTaskBundleStatus) bool {
	switch b.Status {
	case BatchedTaskBundleStatusIdle:
		switch next {
		case BatchedTaskBundleStatusReady, BatchedTaskBundleStatusDraining:
			return true
		}
		return false
	case BatchedTaskBundleStatusWarming:
		switch next {
		case BatchedTaskBundleStatusReady:
			return true
		}
		return false
	case BatchedTaskBundleStatusReady:
		switch next {
		case BatchedTaskBundleStatusDraining, BatchedTaskBundleStatusStopped:
			return true
		}
		return false
	case BatchedTaskBundleStatusDraining:
		switch next {
		case BatchedTaskBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedTaskBundle) MoveTo(next BatchedTaskBundleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched task bundle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedTaskBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Title)
}

func (b *BatchedTaskBundle) ProjectedVolume() float64 {
	return math.Round((float64(b.GraceDays)-float64(b.Retries))*100) / 100
}

func (b *BatchedTaskBundle) Copy() *BatchedTaskBundle {
	return &BatchedTaskBundle{
		Code:      b.Code,
		Title:     b.Title,
		Label:     b.Label,
		Capacity:  b.Capacity,
		Retries:   b.Retries,
		GraceDays: b.GraceDays,
		Currency:  b.Currency,
		Brand:     b.Brand,
		Status:    b.Status,
	}
}

func (b *BatchedTaskBundle) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedTaskBundle starts a batched task bundle in status idle.
func NewBatchedTaskBundle(code string, title string) *BatchedTaskBundle {
	return &BatchedTaskBundle{
		Code:      code,
		Title:     title,
		Label:     "",
		Capacity:  0,
		Retries:   0,
		GraceDays: 0,
		Currency:  "",
		Brand:     "",
		Status:    BatchedTaskBundleStatusIdle,
	}
}

// BatchedTaskBundleRule is a rule a batched task bundle must pass. Check returns its problems, or none.
type BatchedTaskBundleRule interface {
	Check(item *BatchedTaskBundle) []string
}

type BatchedTaskBundleLabelLengthRule struct {
	MaxLength int
}

var _ BatchedTaskBundleRule = (*BatchedTaskBundleLabelLengthRule)(nil)

func (b *BatchedTaskBundleLabelLengthRule) Check(item *BatchedTaskBundle) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedTaskBundleCodeLengthRule struct {
	MaxLength int
}

var _ BatchedTaskBundleRule = (*BatchedTaskBundleCodeLengthRule)(nil)

func (b *BatchedTaskBundleCodeLengthRule) Check(item *BatchedTaskBundle) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedTaskBundleCapacityRangeRule struct {
	Min int
	Max int
}

var _ BatchedTaskBundleRule = (*BatchedTaskBundleCapacityRangeRule)(nil)

func (b *BatchedTaskBundleCapacityRangeRule) Check(item *BatchedTaskBundle) []string {
	value := item.Capacity
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, b.Max))
	}
	return problems
}

// BatchedTaskBundleValidator runs every rule of a batched task bundle.
type BatchedTaskBundleValidator struct {
	Rules []BatchedTaskBundleRule
}

func (b *BatchedTaskBundleValidator) Validate(item *BatchedTaskBundle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedTaskBundleValidator) RequireValid(item *BatchedTaskBundle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedTaskBundleValidator) ValidateAll(items []*BatchedTaskBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedTaskBundleValidator() *BatchedTaskBundleValidator {
	return &BatchedTaskBundleValidator{
		Rules: []BatchedTaskBundleRule{
			&BatchedTaskBundleLabelLengthRule{MaxLength: 3600},
			&BatchedTaskBundleCodeLengthRule{MaxLength: 1000},
			&BatchedTaskBundleCapacityRangeRule{Min: 32, Max: 3600},
		},
	}
}

// BatchedTaskBundleStore keeps batched task bundles by code.
type BatchedTaskBundleStore interface {
	Find(code string) (*BatchedTaskBundle, bool)
	Save(item *BatchedTaskBundle)
	Remove(code string) bool
	List() []*BatchedTaskBundle
}

// MemoryBatchedTaskBundleStore keeps records in memory, in the order they were first saved.
type MemoryBatchedTaskBundleStore struct {
	Items map[string]*BatchedTaskBundle
	Order []string
}

var _ BatchedTaskBundleStore = (*MemoryBatchedTaskBundleStore)(nil)

func (m *MemoryBatchedTaskBundleStore) Find(code string) (*BatchedTaskBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedTaskBundleStore) Save(item *BatchedTaskBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedTaskBundleStore) Remove(code string) bool {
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

func (m *MemoryBatchedTaskBundleStore) List() []*BatchedTaskBundle {
	out := []*BatchedTaskBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedTaskBundleStore() BatchedTaskBundleStore {
	return &MemoryBatchedTaskBundleStore{Items: map[string]*BatchedTaskBundle{}, Order: []string{}}
}

// CachedBatchedTaskBundleStore serves reads from a short-lived cache in front of another store.
type CachedBatchedTaskBundleStore struct {
	Inner  BatchedTaskBundleStore
	Cache  *cache.TTLCache[*BatchedTaskBundle]
	Hits   int
	Misses int
}

var _ BatchedTaskBundleStore = (*CachedBatchedTaskBundleStore)(nil)

func (c *CachedBatchedTaskBundleStore) Find(code string) (*BatchedTaskBundle, bool) {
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

func (c *CachedBatchedTaskBundleStore) Save(item *BatchedTaskBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedTaskBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedTaskBundleStore) List() []*BatchedTaskBundle {
	return c.Inner.List()
}

func NewCachedBatchedTaskBundleStore(inner BatchedTaskBundleStore, ttl int, clockValue clock.Clock) BatchedTaskBundleStore {
	return &CachedBatchedTaskBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedTaskBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedTaskBundleQuery selects batched task bundles. Empty fields match all.
type BatchedTaskBundleQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (b *BatchedTaskBundleQuery) Matches(item *BatchedTaskBundle) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Capacity < b.MinCapacity {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedTaskBundleQuery) Apply(items []*BatchedTaskBundle) []*BatchedTaskBundle {
	matched := collections.Filter(items, func(candidate *BatchedTaskBundle) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedTaskBundles(store BatchedTaskBundleStore, query *BatchedTaskBundleQuery) []*BatchedTaskBundle {
	return query.Apply(store.List())
}

// BatchedTaskBundleModifier is one step of the batched task bundle calculation.
type BatchedTaskBundleModifier interface {
	Describe() string
	Adjust(item *BatchedTaskBundle, value float64) float64
}

type TitleBatchedTaskBundleAdjuster struct {
	Factors map[string]float64
}

var _ BatchedTaskBundleModifier = (*TitleBatchedTaskBundleAdjuster)(nil)

func (tbtba *TitleBatchedTaskBundleAdjuster) Describe() string {
	return "by title"
}

func (tbtba *TitleBatchedTaskBundleAdjuster) Adjust(item *BatchedTaskBundle, value float64) float64 {
	factor, ok := tbtba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type BatchedTaskBundleCapacityOffsetAdjuster struct {
	Weight float64
}

var _ BatchedTaskBundleModifier = (*BatchedTaskBundleCapacityOffsetAdjuster)(nil)

func (b *BatchedTaskBundleCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", b.Weight)
}

func (b *BatchedTaskBundleCapacityOffsetAdjuster) Adjust(item *BatchedTaskBundle, value float64) float64 {
	return value + float64(item.Capacity)*b.Weight
}

type FlaggedBatchedTaskBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedTaskBundleModifier = (*FlaggedBatchedTaskBundleAdjuster)(nil)

func (f *FlaggedBatchedTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedTaskBundleAdjuster) Adjust(item *BatchedTaskBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BatchedTaskBundleEngine runs the batched task bundle steps in order and keeps a trace of each.
type BatchedTaskBundleEngine struct {
	Steps   []BatchedTaskBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedTaskBundleEngine) Run(item *BatchedTaskBundle) float64 {
	current := item.ProjectedVolume()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedTaskBundleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedTaskBundleEngine) EvaluateAll(items []*BatchedTaskBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedTaskBundleEngine(flagsValue *flags.Registry) *BatchedTaskBundleEngine {
	return &BatchedTaskBundleEngine{
		Steps: []BatchedTaskBundleModifier{
			&TitleBatchedTaskBundleAdjuster{Factors: map[string]float64{"north": 0.84, "retail": 0.75}},
			&BatchedTaskBundleCapacityOffsetAdjuster{Weight: 0.39},
			&FlaggedBatchedTaskBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-task-bundle-rolling",
				Percent: -7.1,
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 84755.6,
	}
}

func BatchedTaskBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeBatchedTaskBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedTaskBundleCode puts a batched task bundle code in its canonical BTB- form.
func NormalizeBatchedTaskBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BTB-") {
		return clean
	}
	return fmt.Sprintf("BTB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyBatchedTaskBundle names the band a batched task bundle score falls in.
func ClassifyBatchedTaskBundle(score float64) string {
	if score < 72.0 {
		return "high"
	}
	if score < 94.5 {
		return "elevated"
	}
	return "minimal"
}
