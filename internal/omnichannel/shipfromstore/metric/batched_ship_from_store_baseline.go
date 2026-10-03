package metric

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedShipFromStoreBaselineStatus where a batched ship from store baseline is in its life cycle.
type BatchedShipFromStoreBaselineStatus string

const (
	BatchedShipFromStoreBaselineStatusCreated   BatchedShipFromStoreBaselineStatus = "created"
	BatchedShipFromStoreBaselineStatusValidated BatchedShipFromStoreBaselineStatus = "validated"
	BatchedShipFromStoreBaselineStatusPublished BatchedShipFromStoreBaselineStatus = "published"
	BatchedShipFromStoreBaselineStatusRetired   BatchedShipFromStoreBaselineStatus = "retired"
)

// BatchedShipFromStoreBaseline is a batched ship from store baseline as the ship from store team keeps it.
type BatchedShipFromStoreBaseline struct {
	Code       string
	Title      string
	Unit       string
	Segment    string
	Attributes map[string]string
	Ceiling    float64
	SKU        string
	Status     BatchedShipFromStoreBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedShipFromStoreBaseline) IsTerminal() bool {
	switch b.Status {
	case BatchedShipFromStoreBaselineStatusRetired:
		return true
	}
	return false
}

func (b *BatchedShipFromStoreBaseline) CanMoveTo(next BatchedShipFromStoreBaselineStatus) bool {
	switch b.Status {
	case BatchedShipFromStoreBaselineStatusCreated:
		return next == BatchedShipFromStoreBaselineStatusValidated
	case BatchedShipFromStoreBaselineStatusValidated:
		return next == BatchedShipFromStoreBaselineStatusPublished
	case BatchedShipFromStoreBaselineStatusPublished:
		return next == BatchedShipFromStoreBaselineStatusRetired
	}
	return false
}

func (b *BatchedShipFromStoreBaseline) MoveTo(next BatchedShipFromStoreBaselineStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched ship from store baseline %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedShipFromStoreBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BatchedShipFromStoreBaseline) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedShipFromStoreBaseline) MeasuredValue() float64 {
	return b.Ceiling
}

func (b *BatchedShipFromStoreBaseline) Copy() *BatchedShipFromStoreBaseline {
	return &BatchedShipFromStoreBaseline{
		Code:       b.Code,
		Title:      b.Title,
		Unit:       b.Unit,
		Segment:    b.Segment,
		Attributes: b.Attributes,
		Ceiling:    b.Ceiling,
		SKU:        b.SKU,
		Status:     b.Status,
	}
}

func (b *BatchedShipFromStoreBaseline) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBatchedShipFromStoreBaseline starts a batched ship from store baseline in status created.
func NewBatchedShipFromStoreBaseline(code string, title string) *BatchedShipFromStoreBaseline {
	return &BatchedShipFromStoreBaseline{
		Code:       code,
		Title:      title,
		Unit:       "",
		Segment:    "",
		Attributes: map[string]string{},
		Ceiling:    0.0,
		SKU:        "",
		Status:     BatchedShipFromStoreBaselineStatusCreated,
	}
}

// BatchedShipFromStoreBaselineRule is a rule a batched ship from store baseline must pass. Check returns its
// problems, or none.
type BatchedShipFromStoreBaselineRule interface {
	Check(item *BatchedShipFromStoreBaseline) []string
}

type BatchedShipFromStoreBaselineRequiredSegmentRule struct {
	Message string
}

var _ BatchedShipFromStoreBaselineRule = (*BatchedShipFromStoreBaselineRequiredSegmentRule)(nil)

func (b *BatchedShipFromStoreBaselineRequiredSegmentRule) Check(item *BatchedShipFromStoreBaseline) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedShipFromStoreBaselineCodePrefixRule struct {
	Prefix string
}

var _ BatchedShipFromStoreBaselineRule = (*BatchedShipFromStoreBaselineCodePrefixRule)(nil)

func (b *BatchedShipFromStoreBaselineCodePrefixRule) Check(item *BatchedShipFromStoreBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedShipFromStoreBaselineTitleLengthRule struct {
	MaxLength int
}

var _ BatchedShipFromStoreBaselineRule = (*BatchedShipFromStoreBaselineTitleLengthRule)(nil)

func (b *BatchedShipFromStoreBaselineTitleLengthRule) Check(item *BatchedShipFromStoreBaseline) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedShipFromStoreBaselineAllowedUnitRule struct {
	Allowed []string
}

var _ BatchedShipFromStoreBaselineRule = (*BatchedShipFromStoreBaselineAllowedUnitRule)(nil)

func (b *BatchedShipFromStoreBaselineAllowedUnitRule) Check(item *BatchedShipFromStoreBaseline) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is out of range", item.Unit)}
	}
	return []string{}
}

// BatchedShipFromStoreBaselineValidator runs every rule of a batched ship from store baseline.
type BatchedShipFromStoreBaselineValidator struct {
	Rules []BatchedShipFromStoreBaselineRule
}

func (b *BatchedShipFromStoreBaselineValidator) Validate(item *BatchedShipFromStoreBaseline) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedShipFromStoreBaselineValidator) RequireValid(item *BatchedShipFromStoreBaseline) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedShipFromStoreBaselineValidator) ValidateAll(items []*BatchedShipFromStoreBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedShipFromStoreBaselineValidator() *BatchedShipFromStoreBaselineValidator {
	return &BatchedShipFromStoreBaselineValidator{
		Rules: []BatchedShipFromStoreBaselineRule{
			&BatchedShipFromStoreBaselineRequiredSegmentRule{
				Message: "batched ship from store baseline needs this field",
			},
			&BatchedShipFromStoreBaselineCodePrefixRule{Prefix: "ACM"},
			&BatchedShipFromStoreBaselineTitleLengthRule{MaxLength: 80},
			&BatchedShipFromStoreBaselineAllowedUnitRule{Allowed: []string{"manual", "weighted"}},
		},
	}
}

// BatchedShipFromStoreBaselineStore keeps batched ship from store baselines by code.
type BatchedShipFromStoreBaselineStore interface {
	Find(code string) (*BatchedShipFromStoreBaseline, bool)
	Save(item *BatchedShipFromStoreBaseline)
	Remove(code string) bool
	List() []*BatchedShipFromStoreBaseline
}

// MemoryBatchedShipFromStoreBaselineStore keeps records in memory, in the order they were first saved.
type MemoryBatchedShipFromStoreBaselineStore struct {
	Items map[string]*BatchedShipFromStoreBaseline
	Order []string
}

var _ BatchedShipFromStoreBaselineStore = (*MemoryBatchedShipFromStoreBaselineStore)(nil)

func (m *MemoryBatchedShipFromStoreBaselineStore) Find(code string) (*BatchedShipFromStoreBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedShipFromStoreBaselineStore) Save(item *BatchedShipFromStoreBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedShipFromStoreBaselineStore) Remove(code string) bool {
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

func (m *MemoryBatchedShipFromStoreBaselineStore) List() []*BatchedShipFromStoreBaseline {
	out := []*BatchedShipFromStoreBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedShipFromStoreBaselineStore() BatchedShipFromStoreBaselineStore {
	return &MemoryBatchedShipFromStoreBaselineStore{
		Items: map[string]*BatchedShipFromStoreBaseline{},
		Order: []string{},
	}
}

// CachedBatchedShipFromStoreBaselineStore serves reads from a short-lived cache in front of another store.
type CachedBatchedShipFromStoreBaselineStore struct {
	Inner  BatchedShipFromStoreBaselineStore
	Cache  *cache.TTLCache[*BatchedShipFromStoreBaseline]
	Hits   int
	Misses int
}

var _ BatchedShipFromStoreBaselineStore = (*CachedBatchedShipFromStoreBaselineStore)(nil)

func (c *CachedBatchedShipFromStoreBaselineStore) Find(code string) (*BatchedShipFromStoreBaseline, bool) {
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

func (c *CachedBatchedShipFromStoreBaselineStore) Save(item *BatchedShipFromStoreBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedShipFromStoreBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedShipFromStoreBaselineStore) List() []*BatchedShipFromStoreBaseline {
	return c.Inner.List()
}

func NewCachedBatchedShipFromStoreBaselineStore(inner BatchedShipFromStoreBaselineStore, ttl int, clockValue clock.Clock) BatchedShipFromStoreBaselineStore {
	return &CachedBatchedShipFromStoreBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedShipFromStoreBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedShipFromStoreBaselineQuery selects batched ship from store baselines. Empty fields match all.
type BatchedShipFromStoreBaselineQuery struct {
	Unit       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (b *BatchedShipFromStoreBaselineQuery) Matches(item *BatchedShipFromStoreBaseline) bool {
	if b.Unit != "" && text.Normalize(item.Unit) != text.Normalize(b.Unit) {
		return false
	}
	if item.Ceiling < b.MinCeiling {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedShipFromStoreBaselineQuery) Apply(items []*BatchedShipFromStoreBaseline) []*BatchedShipFromStoreBaseline {
	matched := collections.Filter(items, func(candidate *BatchedShipFromStoreBaseline) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedShipFromStoreBaselines(store BatchedShipFromStoreBaselineStore, query *BatchedShipFromStoreBaselineQuery) []*BatchedShipFromStoreBaseline {
	return query.Apply(store.List())
}

// BatchedShipFromStoreBaselineWorkflow moves batched ship from store baselines through their life cycle and
// keeps a journal of what it did.
type BatchedShipFromStoreBaselineWorkflow struct {
	Store     BatchedShipFromStoreBaselineStore
	Validator *BatchedShipFromStoreBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedShipFromStoreBaselineWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedShipFromStoreBaselineWorkflow) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched ship from store baseline %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedShipFromStoreBaselineStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BatchedShipFromStoreBaselineWorkflow) Complete(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched ship from store baseline %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedShipFromStoreBaselineStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BatchedShipFromStoreBaselineWorkflow) Sweep(cutoff int) int {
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

func NewBatchedShipFromStoreBaselineWorkflow(store BatchedShipFromStoreBaselineStore, clockValue clock.Clock) *BatchedShipFromStoreBaselineWorkflow {
	return &BatchedShipFromStoreBaselineWorkflow{
		Store:     store,
		Validator: DefaultBatchedShipFromStoreBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeBatchedShipFromStoreBaseline runs the default retry policy against a probe that succeeds late.
func ProbeBatchedShipFromStoreBaseline() int {
	policy := retry.DefaultPolicy("batched-ship-from-store-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBatchedShipFromStoreBaseline names the band a batched ship from store baseline score falls in.
func ClassifyBatchedShipFromStoreBaseline(score float64) string {
	if score < 9.3 {
		return "low"
	}
	if score < 51.8 {
		return "critical"
	}
	if score < 59.8 {
		return "elevated"
	}
	if score < 77.1 {
		return "minimal"
	}
	return "ok"
}
