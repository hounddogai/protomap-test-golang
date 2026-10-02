package estimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedOnboardingGroupStatus where a batched onboarding group is in its life cycle.
type BatchedOnboardingGroupStatus string

const (
	BatchedOnboardingGroupStatusDraft     BatchedOnboardingGroupStatus = "draft"
	BatchedOnboardingGroupStatusPending   BatchedOnboardingGroupStatus = "pending"
	BatchedOnboardingGroupStatusActive    BatchedOnboardingGroupStatus = "active"
	BatchedOnboardingGroupStatusSuspended BatchedOnboardingGroupStatus = "suspended"
	BatchedOnboardingGroupStatusClosed    BatchedOnboardingGroupStatus = "closed"
)

// BatchedOnboardingGroup is a batched onboarding group. Its code is unique within a tenant.
type BatchedOnboardingGroup struct {
	Code        string
	Label       string
	FloorValue  float64
	Tags        []string
	Currency    string
	Description string
	Retries     int
	Status      BatchedOnboardingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedOnboardingGroup) IsTerminal() bool {
	switch b.Status {
	case BatchedOnboardingGroupStatusClosed:
		return true
	}
	return false
}

func (b *BatchedOnboardingGroup) CanMoveTo(next BatchedOnboardingGroupStatus) bool {
	switch b.Status {
	case BatchedOnboardingGroupStatusDraft:
		switch next {
		case BatchedOnboardingGroupStatusSuspended, BatchedOnboardingGroupStatusClosed:
			return true
		}
		return false
	case BatchedOnboardingGroupStatusPending:
		switch next {
		case BatchedOnboardingGroupStatusClosed:
			return true
		}
		return false
	case BatchedOnboardingGroupStatusActive:
		switch next {
		case BatchedOnboardingGroupStatusSuspended, BatchedOnboardingGroupStatusClosed:
			return true
		}
		return false
	case BatchedOnboardingGroupStatusSuspended:
		switch next {
		case BatchedOnboardingGroupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedOnboardingGroup) MoveTo(next BatchedOnboardingGroupStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched onboarding group %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedOnboardingGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched onboarding group", b.Code)
}

func (b *BatchedOnboardingGroup) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedOnboardingGroup) EffectiveTotal() float64 {
	return math.Round((float64(b.Retries)-b.FloorValue)*100) / 100
}

func (b *BatchedOnboardingGroup) Copy() *BatchedOnboardingGroup {
	return &BatchedOnboardingGroup{
		Code:        b.Code,
		Label:       b.Label,
		FloorValue:  b.FloorValue,
		Tags:        b.Tags,
		Currency:    b.Currency,
		Description: b.Description,
		Retries:     b.Retries,
		Status:      b.Status,
	}
}

func (b *BatchedOnboardingGroup) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedOnboardingGroup starts a batched onboarding group in status draft.
func NewBatchedOnboardingGroup(code string, label string) *BatchedOnboardingGroup {
	return &BatchedOnboardingGroup{
		Code:        code,
		Label:       label,
		FloorValue:  0.0,
		Tags:        []string{},
		Currency:    "",
		Description: "",
		Retries:     0,
		Status:      BatchedOnboardingGroupStatusDraft,
	}
}

// BatchedOnboardingGroupRule is a rule a batched onboarding group must pass. Check returns its problems, or
// none.
type BatchedOnboardingGroupRule interface {
	Check(item *BatchedOnboardingGroup) []string
}

type BatchedOnboardingGroupLabelLengthRule struct {
	MaxLength int
}

var _ BatchedOnboardingGroupRule = (*BatchedOnboardingGroupLabelLengthRule)(nil)

func (b *BatchedOnboardingGroupLabelLengthRule) Check(item *BatchedOnboardingGroup) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedOnboardingGroupRetriesRangeRule struct {
	Min int
	Max int
}

var _ BatchedOnboardingGroupRule = (*BatchedOnboardingGroupRetriesRangeRule)(nil)

func (b *BatchedOnboardingGroupRetriesRangeRule) Check(item *BatchedOnboardingGroup) []string {
	value := item.Retries
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedOnboardingGroupRequiredDescriptionRule struct {
	Message string
}

var _ BatchedOnboardingGroupRule = (*BatchedOnboardingGroupRequiredDescriptionRule)(nil)

func (b *BatchedOnboardingGroupRequiredDescriptionRule) Check(item *BatchedOnboardingGroup) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedOnboardingGroupValidator runs every rule of a batched onboarding group.
type BatchedOnboardingGroupValidator struct {
	Rules []BatchedOnboardingGroupRule
}

func (b *BatchedOnboardingGroupValidator) Validate(item *BatchedOnboardingGroup) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedOnboardingGroupValidator) RequireValid(item *BatchedOnboardingGroup) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedOnboardingGroupValidator) ValidateAll(items []*BatchedOnboardingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedOnboardingGroupValidator() *BatchedOnboardingGroupValidator {
	return &BatchedOnboardingGroupValidator{
		Rules: []BatchedOnboardingGroupRule{
			&BatchedOnboardingGroupLabelLengthRule{MaxLength: 32},
			&BatchedOnboardingGroupRetriesRangeRule{Min: 32, Max: 32},
			&BatchedOnboardingGroupRequiredDescriptionRule{Message: "batched onboarding group needs a value"},
		},
	}
}

// BatchedOnboardingGroupStore keeps batched onboarding groups by code.
type BatchedOnboardingGroupStore interface {
	Find(code string) (*BatchedOnboardingGroup, bool)
	Save(item *BatchedOnboardingGroup)
	Remove(code string) bool
	List() []*BatchedOnboardingGroup
}

// MemoryBatchedOnboardingGroupStore keeps records in memory, in the order they were first saved.
type MemoryBatchedOnboardingGroupStore struct {
	Items map[string]*BatchedOnboardingGroup
	Order []string
}

var _ BatchedOnboardingGroupStore = (*MemoryBatchedOnboardingGroupStore)(nil)

func (m *MemoryBatchedOnboardingGroupStore) Find(code string) (*BatchedOnboardingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedOnboardingGroupStore) Save(item *BatchedOnboardingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedOnboardingGroupStore) Remove(code string) bool {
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

func (m *MemoryBatchedOnboardingGroupStore) List() []*BatchedOnboardingGroup {
	out := []*BatchedOnboardingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedOnboardingGroupStore() BatchedOnboardingGroupStore {
	return &MemoryBatchedOnboardingGroupStore{Items: map[string]*BatchedOnboardingGroup{}, Order: []string{}}
}

// CachedBatchedOnboardingGroupStore serves reads from a short-lived cache in front of another store.
type CachedBatchedOnboardingGroupStore struct {
	Inner  BatchedOnboardingGroupStore
	Cache  *cache.TTLCache[*BatchedOnboardingGroup]
	Hits   int
	Misses int
}

var _ BatchedOnboardingGroupStore = (*CachedBatchedOnboardingGroupStore)(nil)

func (c *CachedBatchedOnboardingGroupStore) Find(code string) (*BatchedOnboardingGroup, bool) {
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

func (c *CachedBatchedOnboardingGroupStore) Save(item *BatchedOnboardingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedOnboardingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedOnboardingGroupStore) List() []*BatchedOnboardingGroup {
	return c.Inner.List()
}

func NewCachedBatchedOnboardingGroupStore(inner BatchedOnboardingGroupStore, ttl int, clockValue clock.Clock) BatchedOnboardingGroupStore {
	return &CachedBatchedOnboardingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedOnboardingGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedOnboardingGroupQuery selects batched onboarding groups. Empty fields match all.
type BatchedOnboardingGroupQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (b *BatchedOnboardingGroupQuery) Matches(item *BatchedOnboardingGroup) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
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

func (b *BatchedOnboardingGroupQuery) Apply(items []*BatchedOnboardingGroup) []*BatchedOnboardingGroup {
	matched := collections.Filter(items, func(candidate *BatchedOnboardingGroup) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedOnboardingGroups(store BatchedOnboardingGroupStore, query *BatchedOnboardingGroupQuery) []*BatchedOnboardingGroup {
	return query.Apply(store.List())
}

// BatchedOnboardingGroupView how screens and exports show a batched onboarding group.
type BatchedOnboardingGroupView struct {
	Code        string
	Label       string
	FloorValue  string
	Currency    string
	Description string
	Retries     string
	StatusLabel string
}

func ToBatchedOnboardingGroupView(item *BatchedOnboardingGroup) *BatchedOnboardingGroupView {
	return &BatchedOnboardingGroupView{
		Code:        item.Code,
		Label:       item.Label,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Currency:    item.Currency,
		Description: item.Description,
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedOnboardingGroupViews(items []*BatchedOnboardingGroup) []*BatchedOnboardingGroupView {
	views := []*BatchedOnboardingGroupView{}
	for _, item := range items {
		views = append(views, ToBatchedOnboardingGroupView(item))
	}
	return views
}

func SumBatchedOnboardingGroupView(view *BatchedOnboardingGroupView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedFloorValue + float64(parsedRetries), nil
}

// BatchedOnboardingGroupReport totals of batched onboarding groups by label.
type BatchedOnboardingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedOnboardingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedOnboardingGroupReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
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

func BuildBatchedOnboardingGroupReport(title string, items []*BatchedOnboardingGroup, clockValue clock.Clock) *BatchedOnboardingGroupReport {
	groups := collections.GroupBy(items, func(entry *BatchedOnboardingGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedOnboardingGroup) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedOnboardingGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedOnboardingGroupDesk moves batched onboarding groups through their life cycle and keeps a journal of
// what it did.
type BatchedOnboardingGroupDesk struct {
	Store     BatchedOnboardingGroupStore
	Validator *BatchedOnboardingGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedOnboardingGroupDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedOnboardingGroupDesk) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched onboarding group %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedOnboardingGroupStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (b *BatchedOnboardingGroupDesk) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched onboarding group %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedOnboardingGroupStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (b *BatchedOnboardingGroupDesk) Scan(cutoff int) int {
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

func NewBatchedOnboardingGroupDesk(store BatchedOnboardingGroupStore, clockValue clock.Clock) *BatchedOnboardingGroupDesk {
	return &BatchedOnboardingGroupDesk{
		Store:     store,
		Validator: DefaultBatchedOnboardingGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyBatchedOnboardingGroup names the band a batched onboarding group score falls in.
func ClassifyBatchedOnboardingGroup(score float64) string {
	if score < 50.8 {
		return "medium"
	}
	if score < 52.1 {
		return "watch"
	}
	return "ok"
}

// BatchedOnboardingGroupBudgetFit counts how many amounts fit in a budget of 8843.0, in order.
func BatchedOnboardingGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8843.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedOnboardingGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
