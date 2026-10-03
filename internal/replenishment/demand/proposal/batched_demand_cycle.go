package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedDemandCycleStatus where a batched demand cycle is in its life cycle.
type BatchedDemandCycleStatus string

const (
	BatchedDemandCycleStatusPlanned    BatchedDemandCycleStatus = "planned"
	BatchedDemandCycleStatusScheduled  BatchedDemandCycleStatus = "scheduled"
	BatchedDemandCycleStatusInProgress BatchedDemandCycleStatus = "in_progress"
	BatchedDemandCycleStatusCompleted  BatchedDemandCycleStatus = "completed"
	BatchedDemandCycleStatusCancelled  BatchedDemandCycleStatus = "cancelled"
)

// BatchedDemandCycle is a batched demand cycle. Its code is unique within a tenant.
type BatchedDemandCycle struct {
	Code       string
	Name       string
	UpdatedAt  int
	ListPrice  float64
	Locale     string
	FloorValue float64
	Active     bool
	BasketSize int
	Retries    int
	PackSize   int
	Status     BatchedDemandCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedDemandCycle) IsTerminal() bool {
	switch b.Status {
	case BatchedDemandCycleStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedDemandCycle) CanMoveTo(next BatchedDemandCycleStatus) bool {
	switch b.Status {
	case BatchedDemandCycleStatusPlanned:
		return next == BatchedDemandCycleStatusInProgress || next == BatchedDemandCycleStatusCompleted
	case BatchedDemandCycleStatusScheduled:
		return next == BatchedDemandCycleStatusInProgress || next == BatchedDemandCycleStatusCancelled
	case BatchedDemandCycleStatusInProgress:
		switch next {
		case BatchedDemandCycleStatusCompleted, BatchedDemandCycleStatusCancelled:
			return true
		}
		return false
	case BatchedDemandCycleStatusCompleted:
		switch next {
		case BatchedDemandCycleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedDemandCycle) MoveTo(next BatchedDemandCycleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched demand cycle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedDemandCycle) Label() string {
	return fmt.Sprintf("%v %v", "batched demand cycle", b.Code)
}

func (b *BatchedDemandCycle) WeightedExposure() float64 {
	return math.Round((float64(b.PackSize)+float64(b.Retries))*100) / 100
}

func (b *BatchedDemandCycle) Copy() *BatchedDemandCycle {
	return &BatchedDemandCycle{
		Code:       b.Code,
		Name:       b.Name,
		UpdatedAt:  b.UpdatedAt,
		ListPrice:  b.ListPrice,
		Locale:     b.Locale,
		FloorValue: b.FloorValue,
		Active:     b.Active,
		BasketSize: b.BasketSize,
		Retries:    b.Retries,
		PackSize:   b.PackSize,
		Status:     b.Status,
	}
}

func (b *BatchedDemandCycle) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBatchedDemandCycle starts a batched demand cycle in status planned.
func NewBatchedDemandCycle(code string, name string) *BatchedDemandCycle {
	return &BatchedDemandCycle{
		Code:       code,
		Name:       name,
		UpdatedAt:  0,
		ListPrice:  0.0,
		Locale:     "",
		FloorValue: 0.0,
		Active:     false,
		BasketSize: 0,
		Retries:    0,
		PackSize:   0,
		Status:     BatchedDemandCycleStatusPlanned,
	}
}

// BatchedDemandCycleRule is a rule a batched demand cycle must pass. Check returns its problems, or none.
type BatchedDemandCycleRule interface {
	Check(item *BatchedDemandCycle) []string
}

type BatchedDemandCycleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleUpdatedAtRangeRule)(nil)

func (b *BatchedDemandCycleUpdatedAtRangeRule) Check(item *BatchedDemandCycle) []string {
	value := item.UpdatedAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedDemandCycleCodePrefixRule struct {
	Prefix string
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleCodePrefixRule)(nil)

func (b *BatchedDemandCycleCodePrefixRule) Check(item *BatchedDemandCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedDemandCycleActiveGuardRule struct {
	Limit int
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleActiveGuardRule)(nil)

func (b *BatchedDemandCycleActiveGuardRule) Check(item *BatchedDemandCycle) []string {
	if item.Active && item.UpdatedAt > b.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while active", item.UpdatedAt, b.Limit)}
	}
	return []string{}
}

type BatchedDemandCycleCodeLengthRule struct {
	MaxLength int
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleCodeLengthRule)(nil)

func (b *BatchedDemandCycleCodeLengthRule) Check(item *BatchedDemandCycle) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedDemandCycleLocaleLengthRule struct {
	MaxLength int
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleLocaleLengthRule)(nil)

func (b *BatchedDemandCycleLocaleLengthRule) Check(item *BatchedDemandCycle) []string {
	size := len(item.Locale)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedDemandCycleAllowedNameRule struct {
	Allowed []string
}

var _ BatchedDemandCycleRule = (*BatchedDemandCycleAllowedNameRule)(nil)

func (b *BatchedDemandCycleAllowedNameRule) Check(item *BatchedDemandCycle) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

// BatchedDemandCycleValidator runs every rule of a batched demand cycle.
type BatchedDemandCycleValidator struct {
	Rules []BatchedDemandCycleRule
}

func (b *BatchedDemandCycleValidator) Validate(item *BatchedDemandCycle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedDemandCycleValidator) RequireValid(item *BatchedDemandCycle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedDemandCycleValidator) ValidateAll(items []*BatchedDemandCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedDemandCycleValidator() *BatchedDemandCycleValidator {
	return &BatchedDemandCycleValidator{
		Rules: []BatchedDemandCycleRule{
			&BatchedDemandCycleUpdatedAtRangeRule{Min: 16, Max: 3600},
			&BatchedDemandCycleCodePrefixRule{Prefix: "REF"},
			&BatchedDemandCycleActiveGuardRule{Limit: 1000},
			&BatchedDemandCycleCodeLengthRule{MaxLength: 3600},
			&BatchedDemandCycleLocaleLengthRule{MaxLength: 120},
			&BatchedDemandCycleAllowedNameRule{Allowed: []string{"default"}},
		},
	}
}

// BatchedDemandCycleStore keeps batched demand cycles by code.
type BatchedDemandCycleStore interface {
	Find(code string) (*BatchedDemandCycle, bool)
	Save(item *BatchedDemandCycle)
	Remove(code string) bool
	List() []*BatchedDemandCycle
}

// MemoryBatchedDemandCycleStore keeps records in memory, in the order they were first saved.
type MemoryBatchedDemandCycleStore struct {
	Items map[string]*BatchedDemandCycle
	Order []string
}

var _ BatchedDemandCycleStore = (*MemoryBatchedDemandCycleStore)(nil)

func (m *MemoryBatchedDemandCycleStore) Find(code string) (*BatchedDemandCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedDemandCycleStore) Save(item *BatchedDemandCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedDemandCycleStore) Remove(code string) bool {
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

func (m *MemoryBatchedDemandCycleStore) List() []*BatchedDemandCycle {
	out := []*BatchedDemandCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedDemandCycleStore() BatchedDemandCycleStore {
	return &MemoryBatchedDemandCycleStore{Items: map[string]*BatchedDemandCycle{}, Order: []string{}}
}

// CachedBatchedDemandCycleStore serves reads from a short-lived cache in front of another store.
type CachedBatchedDemandCycleStore struct {
	Inner  BatchedDemandCycleStore
	Cache  *cache.TTLCache[*BatchedDemandCycle]
	Hits   int
	Misses int
}

var _ BatchedDemandCycleStore = (*CachedBatchedDemandCycleStore)(nil)

func (c *CachedBatchedDemandCycleStore) Find(code string) (*BatchedDemandCycle, bool) {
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

func (c *CachedBatchedDemandCycleStore) Save(item *BatchedDemandCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedDemandCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedDemandCycleStore) List() []*BatchedDemandCycle {
	return c.Inner.List()
}

func NewCachedBatchedDemandCycleStore(inner BatchedDemandCycleStore, ttl int, clockValue clock.Clock) BatchedDemandCycleStore {
	return &CachedBatchedDemandCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedDemandCycle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedDemandCycleQuery selects batched demand cycles. Empty fields match all.
type BatchedDemandCycleQuery struct {
	Locale        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (b *BatchedDemandCycleQuery) Matches(item *BatchedDemandCycle) bool {
	if b.Locale != "" && text.Normalize(item.Locale) != text.Normalize(b.Locale) {
		return false
	}
	if item.FloorValue < b.MinFloorValue {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedDemandCycleQuery) Apply(items []*BatchedDemandCycle) []*BatchedDemandCycle {
	matched := collections.Filter(items, func(candidate *BatchedDemandCycle) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedDemandCycles(store BatchedDemandCycleStore, query *BatchedDemandCycleQuery) []*BatchedDemandCycle {
	return query.Apply(store.List())
}

// BatchedDemandCycleReport totals of batched demand cycles by locale.
type BatchedDemandCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedDemandCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedDemandCycleReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"locale", "count", "total", "share"})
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

func BuildBatchedDemandCycleReport(title string, items []*BatchedDemandCycle, clockValue clock.Clock) *BatchedDemandCycleReport {
	groups := collections.GroupBy(items, func(entry *BatchedDemandCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedDemandCycle) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedDemandCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedDemandCycleCoordinator moves batched demand cycles through their life cycle and keeps a journal of
// what it did.
type BatchedDemandCycleCoordinator struct {
	Store     BatchedDemandCycleStore
	Validator *BatchedDemandCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedDemandCycleCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedDemandCycleCoordinator) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched demand cycle %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedDemandCycleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (b *BatchedDemandCycleCoordinator) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched demand cycle %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedDemandCycleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (b *BatchedDemandCycleCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewBatchedDemandCycleCoordinator(store BatchedDemandCycleStore, clockValue clock.Clock) *BatchedDemandCycleCoordinator {
	return &BatchedDemandCycleCoordinator{
		Store:     store,
		Validator: DefaultBatchedDemandCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func BatchedDemandCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// BatchedDemandCycleBudgetFit counts how many amounts fit in a budget of 6934.0, in order.
func BatchedDemandCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 6934.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeBatchedDemandCycleCode puts a batched demand cycle code in its canonical BDC- form.
func NormalizeBatchedDemandCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BDC-") {
		return clean
	}
	return fmt.Sprintf("BDC-%v", strings.ReplaceAll(clean, " ", "-"))
}
