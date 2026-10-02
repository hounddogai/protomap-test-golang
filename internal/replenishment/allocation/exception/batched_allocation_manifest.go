package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedAllocationManifestStatus where a batched allocation manifest is in its life cycle.
type BatchedAllocationManifestStatus string

const (
	BatchedAllocationManifestStatusCreated   BatchedAllocationManifestStatus = "created"
	BatchedAllocationManifestStatusValidated BatchedAllocationManifestStatus = "validated"
	BatchedAllocationManifestStatusPublished BatchedAllocationManifestStatus = "published"
	BatchedAllocationManifestStatusRetired   BatchedAllocationManifestStatus = "retired"
)

// BatchedAllocationManifest is one batched allocation manifest, with what the planners need to act on it.
type BatchedAllocationManifest struct {
	Code            string
	Title           string
	Name            string
	GraceDays       int
	Limit           int
	Approved        bool
	DurationMinutes int
	MarginRate      float64
	Retries         int
	Priority        int
	Status          BatchedAllocationManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAllocationManifest) IsTerminal() bool {
	switch b.Status {
	case BatchedAllocationManifestStatusRetired:
		return true
	}
	return false
}

func (b *BatchedAllocationManifest) CanMoveTo(next BatchedAllocationManifestStatus) bool {
	switch b.Status {
	case BatchedAllocationManifestStatusCreated:
		switch next {
		case BatchedAllocationManifestStatusValidated:
			return true
		}
		return false
	case BatchedAllocationManifestStatusValidated:
		switch next {
		case BatchedAllocationManifestStatusPublished:
			return true
		}
		return false
	case BatchedAllocationManifestStatusPublished:
		switch next {
		case BatchedAllocationManifestStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedAllocationManifest) MoveTo(next BatchedAllocationManifestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched allocation manifest %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedAllocationManifest) Label() string {
	return fmt.Sprintf("%v %v", "batched allocation manifest", b.Code)
}

func (b *BatchedAllocationManifest) AdjustedExposure() float64 {
	return math.Round((float64(b.Retries)-float64(b.Priority))*100) / 100
}

func (b *BatchedAllocationManifest) Copy() *BatchedAllocationManifest {
	return &BatchedAllocationManifest{
		Code:            b.Code,
		Title:           b.Title,
		Name:            b.Name,
		GraceDays:       b.GraceDays,
		Limit:           b.Limit,
		Approved:        b.Approved,
		DurationMinutes: b.DurationMinutes,
		MarginRate:      b.MarginRate,
		Retries:         b.Retries,
		Priority:        b.Priority,
		Status:          b.Status,
	}
}

func (b *BatchedAllocationManifest) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedAllocationManifest starts a batched allocation manifest in status created.
func NewBatchedAllocationManifest(code string, title string) *BatchedAllocationManifest {
	return &BatchedAllocationManifest{
		Code:            code,
		Title:           title,
		Name:            "",
		GraceDays:       0,
		Limit:           0,
		Approved:        false,
		DurationMinutes: 0,
		MarginRate:      0.0,
		Retries:         0,
		Priority:        0,
		Status:          BatchedAllocationManifestStatusCreated,
	}
}

// BatchedAllocationManifestRule is a rule a batched allocation manifest must pass. Check returns its
// problems, or none.
type BatchedAllocationManifestRule interface {
	Check(item *BatchedAllocationManifest) []string
}

type BatchedAllocationManifestRequiredTitleRule struct {
	Message string
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestRequiredTitleRule)(nil)

func (b *BatchedAllocationManifestRequiredTitleRule) Check(item *BatchedAllocationManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedAllocationManifestMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestMarginRateRangeRule)(nil)

func (b *BatchedAllocationManifestMarginRateRangeRule) Check(item *BatchedAllocationManifest) []string {
	value := item.MarginRate
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedAllocationManifestCodeLengthRule struct {
	MaxLength int
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestCodeLengthRule)(nil)

func (b *BatchedAllocationManifestCodeLengthRule) Check(item *BatchedAllocationManifest) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedAllocationManifestNameLengthRule struct {
	MaxLength int
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestNameLengthRule)(nil)

func (b *BatchedAllocationManifestNameLengthRule) Check(item *BatchedAllocationManifest) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedAllocationManifestApprovedGuardRule struct {
	Limit int
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestApprovedGuardRule)(nil)

func (b *BatchedAllocationManifestApprovedGuardRule) Check(item *BatchedAllocationManifest) []string {
	if item.Approved && item.GraceDays > b.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while approved", item.GraceDays, b.Limit)}
	}
	return []string{}
}

type BatchedAllocationManifestAllowedCodeRule struct {
	Allowed []string
}

var _ BatchedAllocationManifestRule = (*BatchedAllocationManifestAllowedCodeRule)(nil)

func (b *BatchedAllocationManifestAllowedCodeRule) Check(item *BatchedAllocationManifest) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

// BatchedAllocationManifestValidator runs every rule of a batched allocation manifest.
type BatchedAllocationManifestValidator struct {
	Rules []BatchedAllocationManifestRule
}

func (b *BatchedAllocationManifestValidator) Validate(item *BatchedAllocationManifest) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedAllocationManifestValidator) RequireValid(item *BatchedAllocationManifest) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedAllocationManifestValidator) ValidateAll(items []*BatchedAllocationManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedAllocationManifestValidator() *BatchedAllocationManifestValidator {
	return &BatchedAllocationManifestValidator{
		Rules: []BatchedAllocationManifestRule{
			&BatchedAllocationManifestRequiredTitleRule{Message: "batched allocation manifest needs an entry"},
			&BatchedAllocationManifestMarginRateRangeRule{Min: 9.5, Max: 1727.9},
			&BatchedAllocationManifestCodeLengthRule{MaxLength: 3600},
			&BatchedAllocationManifestNameLengthRule{MaxLength: 3600},
			&BatchedAllocationManifestApprovedGuardRule{Limit: 32},
			&BatchedAllocationManifestAllowedCodeRule{Allowed: []string{"default"}},
		},
	}
}

// BatchedAllocationManifestStore keeps batched allocation manifests by code.
type BatchedAllocationManifestStore interface {
	Find(code string) (*BatchedAllocationManifest, bool)
	Save(item *BatchedAllocationManifest)
	Remove(code string) bool
	List() []*BatchedAllocationManifest
}

// MemoryBatchedAllocationManifestStore keeps records in memory, in the order they were first saved.
type MemoryBatchedAllocationManifestStore struct {
	Items map[string]*BatchedAllocationManifest
	Order []string
}

var _ BatchedAllocationManifestStore = (*MemoryBatchedAllocationManifestStore)(nil)

func (m *MemoryBatchedAllocationManifestStore) Find(code string) (*BatchedAllocationManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedAllocationManifestStore) Save(item *BatchedAllocationManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedAllocationManifestStore) Remove(code string) bool {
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

func (m *MemoryBatchedAllocationManifestStore) List() []*BatchedAllocationManifest {
	out := []*BatchedAllocationManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedAllocationManifestStore() BatchedAllocationManifestStore {
	return &MemoryBatchedAllocationManifestStore{
		Items: map[string]*BatchedAllocationManifest{},
		Order: []string{},
	}
}

// CachedBatchedAllocationManifestStore serves reads from a short-lived cache in front of another store.
type CachedBatchedAllocationManifestStore struct {
	Inner  BatchedAllocationManifestStore
	Cache  *cache.TTLCache[*BatchedAllocationManifest]
	Hits   int
	Misses int
}

var _ BatchedAllocationManifestStore = (*CachedBatchedAllocationManifestStore)(nil)

func (c *CachedBatchedAllocationManifestStore) Find(code string) (*BatchedAllocationManifest, bool) {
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

func (c *CachedBatchedAllocationManifestStore) Save(item *BatchedAllocationManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedAllocationManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedAllocationManifestStore) List() []*BatchedAllocationManifest {
	return c.Inner.List()
}

func NewCachedBatchedAllocationManifestStore(inner BatchedAllocationManifestStore, ttl int, clockValue clock.Clock) BatchedAllocationManifestStore {
	return &CachedBatchedAllocationManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedAllocationManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedAllocationManifestQuery selects batched allocation manifests. Empty fields match all.
type BatchedAllocationManifestQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (b *BatchedAllocationManifestQuery) Matches(item *BatchedAllocationManifest) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.MarginRate < b.MinMarginRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedAllocationManifestQuery) Apply(items []*BatchedAllocationManifest) []*BatchedAllocationManifest {
	matched := collections.Filter(items, func(candidate *BatchedAllocationManifest) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedAllocationManifests(store BatchedAllocationManifestStore, query *BatchedAllocationManifestQuery) []*BatchedAllocationManifest {
	return query.Apply(store.List())
}

// BatchedAllocationManifestModifier is one step of the batched allocation manifest calculation.
type BatchedAllocationManifestModifier interface {
	Describe() string
	Adjust(item *BatchedAllocationManifest, value float64) float64
}

type BatchedAllocationManifestPriorityOffsetAdjuster struct {
	Weight float64
}

var _ BatchedAllocationManifestModifier = (*BatchedAllocationManifestPriorityOffsetAdjuster)(nil)

func (b *BatchedAllocationManifestPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", b.Weight)
}

func (b *BatchedAllocationManifestPriorityOffsetAdjuster) Adjust(item *BatchedAllocationManifest, value float64) float64 {
	return value + float64(item.Priority)*b.Weight
}

type CapBatchedAllocationManifestAdjuster struct {
	Cap float64
}

var _ BatchedAllocationManifestModifier = (*CapBatchedAllocationManifestAdjuster)(nil)

func (c *CapBatchedAllocationManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedAllocationManifestAdjuster) Adjust(item *BatchedAllocationManifest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingBatchedAllocationManifestAdjuster struct {
	Step float64
}

var _ BatchedAllocationManifestModifier = (*RoundingBatchedAllocationManifestAdjuster)(nil)

func (r *RoundingBatchedAllocationManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedAllocationManifestAdjuster) Adjust(item *BatchedAllocationManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentBatchedAllocationManifestAdjuster struct {
	Percent float64
}

var _ BatchedAllocationManifestModifier = (*PercentBatchedAllocationManifestAdjuster)(nil)

func (p *PercentBatchedAllocationManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedAllocationManifestAdjuster) Adjust(item *BatchedAllocationManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleBatchedAllocationManifestAdjuster struct {
	Factors map[string]float64
}

var _ BatchedAllocationManifestModifier = (*TitleBatchedAllocationManifestAdjuster)(nil)

func (tbama *TitleBatchedAllocationManifestAdjuster) Describe() string {
	return "by title"
}

func (tbama *TitleBatchedAllocationManifestAdjuster) Adjust(item *BatchedAllocationManifest, value float64) float64 {
	factor, ok := tbama.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BatchedAllocationManifestEngine runs the batched allocation manifest steps in order and keeps a trace of
// each.
type BatchedAllocationManifestEngine struct {
	Steps   []BatchedAllocationManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedAllocationManifestEngine) Run(item *BatchedAllocationManifest) float64 {
	current := item.AdjustedExposure()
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

func (b *BatchedAllocationManifestEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedAllocationManifestEngine) EvaluateAll(items []*BatchedAllocationManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedAllocationManifestEngine() *BatchedAllocationManifestEngine {
	return &BatchedAllocationManifestEngine{
		Steps: []BatchedAllocationManifestModifier{
			&BatchedAllocationManifestPriorityOffsetAdjuster{Weight: 1.67},
			&CapBatchedAllocationManifestAdjuster{Cap: 48617.0},
			&RoundingBatchedAllocationManifestAdjuster{Step: 5.0},
			&PercentBatchedAllocationManifestAdjuster{Percent: 19.2},
			&TitleBatchedAllocationManifestAdjuster{Factors: map[string]float64{"retail": 0.75, "east": 1.03}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 74288.8,
	}
}

// BatchedAllocationManifestWorkflow moves batched allocation manifests through their life cycle and keeps a
// journal of what it did.
type BatchedAllocationManifestWorkflow struct {
	Store     BatchedAllocationManifestStore
	Validator *BatchedAllocationManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedAllocationManifestEngine
}

func (b *BatchedAllocationManifestWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedAllocationManifestWorkflow) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched allocation manifest %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedAllocationManifestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BatchedAllocationManifestWorkflow) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched allocation manifest %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedAllocationManifestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BatchedAllocationManifestWorkflow) Estimate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched allocation manifest %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedAllocationManifestWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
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

func NewBatchedAllocationManifestWorkflow(store BatchedAllocationManifestStore, clockValue clock.Clock) *BatchedAllocationManifestWorkflow {
	return &BatchedAllocationManifestWorkflow{
		Store:     store,
		Validator: DefaultBatchedAllocationManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedAllocationManifestEngine(),
	}
}

func MergeBatchedAllocationManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedAllocationManifestCode puts a batched allocation manifest code in its canonical BAM- form.
func NormalizeBatchedAllocationManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BAM-") {
		return clean
	}
	return fmt.Sprintf("BAM-%v", strings.ReplaceAll(clean, " ", "-"))
}
