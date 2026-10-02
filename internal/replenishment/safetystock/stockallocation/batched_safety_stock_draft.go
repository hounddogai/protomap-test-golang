package stockallocation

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

// BatchedSafetyStockDraftStatus where a batched safety stock draft is in its life cycle.
type BatchedSafetyStockDraftStatus string

const (
	BatchedSafetyStockDraftStatusOpen     BatchedSafetyStockDraftStatus = "open"
	BatchedSafetyStockDraftStatusInReview BatchedSafetyStockDraftStatus = "in_review"
	BatchedSafetyStockDraftStatusResolved BatchedSafetyStockDraftStatus = "resolved"
	BatchedSafetyStockDraftStatusReopened BatchedSafetyStockDraftStatus = "reopened"
	BatchedSafetyStockDraftStatusArchived BatchedSafetyStockDraftStatus = "archived"
)

// BatchedSafetyStockDraft is a batched safety stock draft. Its code is unique within a tenant.
type BatchedSafetyStockDraft struct {
	Code            string
	Label           string
	Notes           string
	Ratio           float64
	DurationMinutes int
	Name            string
	LeadTimeDays    int
	Status          BatchedSafetyStockDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedSafetyStockDraft) IsTerminal() bool {
	switch b.Status {
	case BatchedSafetyStockDraftStatusArchived:
		return true
	}
	return false
}

func (b *BatchedSafetyStockDraft) CanMoveTo(next BatchedSafetyStockDraftStatus) bool {
	switch b.Status {
	case BatchedSafetyStockDraftStatusOpen:
		return next == BatchedSafetyStockDraftStatusReopened || next == BatchedSafetyStockDraftStatusArchived
	case BatchedSafetyStockDraftStatusInReview:
		switch next {
		case BatchedSafetyStockDraftStatusResolved, BatchedSafetyStockDraftStatusReopened:
			return true
		}
		return false
	case BatchedSafetyStockDraftStatusResolved:
		return next == BatchedSafetyStockDraftStatusReopened || next == BatchedSafetyStockDraftStatusArchived
	case BatchedSafetyStockDraftStatusReopened:
		return next == BatchedSafetyStockDraftStatusArchived
	}
	return false
}

func (b *BatchedSafetyStockDraft) MoveTo(next BatchedSafetyStockDraftStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched safety stock draft %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedSafetyStockDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BatchedSafetyStockDraft) EffectiveTotal() float64 {
	return math.Round((b.Ratio+float64(b.DurationMinutes))*100) / 100
}

func (b *BatchedSafetyStockDraft) Copy() *BatchedSafetyStockDraft {
	return &BatchedSafetyStockDraft{
		Code:            b.Code,
		Label:           b.Label,
		Notes:           b.Notes,
		Ratio:           b.Ratio,
		DurationMinutes: b.DurationMinutes,
		Name:            b.Name,
		LeadTimeDays:    b.LeadTimeDays,
		Status:          b.Status,
	}
}

func (b *BatchedSafetyStockDraft) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedSafetyStockDraft starts a batched safety stock draft in status open.
func NewBatchedSafetyStockDraft(code string, label string) *BatchedSafetyStockDraft {
	return &BatchedSafetyStockDraft{
		Code:            code,
		Label:           label,
		Notes:           "",
		Ratio:           0.0,
		DurationMinutes: 0,
		Name:            "",
		LeadTimeDays:    0,
		Status:          BatchedSafetyStockDraftStatusOpen,
	}
}

// BatchedSafetyStockDraftRule is a rule a batched safety stock draft must pass. Check returns its problems,
// or none.
type BatchedSafetyStockDraftRule interface {
	Check(item *BatchedSafetyStockDraft) []string
}

type BatchedSafetyStockDraftRequiredLabelRule struct {
	Message string
}

var _ BatchedSafetyStockDraftRule = (*BatchedSafetyStockDraftRequiredLabelRule)(nil)

func (b *BatchedSafetyStockDraftRequiredLabelRule) Check(item *BatchedSafetyStockDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedSafetyStockDraftNameLengthRule struct {
	MaxLength int
}

var _ BatchedSafetyStockDraftRule = (*BatchedSafetyStockDraftNameLengthRule)(nil)

func (b *BatchedSafetyStockDraftNameLengthRule) Check(item *BatchedSafetyStockDraft) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSafetyStockDraftCodeLengthRule struct {
	MaxLength int
}

var _ BatchedSafetyStockDraftRule = (*BatchedSafetyStockDraftCodeLengthRule)(nil)

func (b *BatchedSafetyStockDraftCodeLengthRule) Check(item *BatchedSafetyStockDraft) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSafetyStockDraftRequiredNotesRule struct {
	Message string
}

var _ BatchedSafetyStockDraftRule = (*BatchedSafetyStockDraftRequiredNotesRule)(nil)

func (b *BatchedSafetyStockDraftRequiredNotesRule) Check(item *BatchedSafetyStockDraft) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedSafetyStockDraftValidator runs every rule of a batched safety stock draft.
type BatchedSafetyStockDraftValidator struct {
	Rules []BatchedSafetyStockDraftRule
}

func (b *BatchedSafetyStockDraftValidator) Validate(item *BatchedSafetyStockDraft) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedSafetyStockDraftValidator) RequireValid(item *BatchedSafetyStockDraft) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedSafetyStockDraftValidator) ValidateAll(items []*BatchedSafetyStockDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedSafetyStockDraftValidator() *BatchedSafetyStockDraftValidator {
	return &BatchedSafetyStockDraftValidator{
		Rules: []BatchedSafetyStockDraftRule{
			&BatchedSafetyStockDraftRequiredLabelRule{Message: "batched safety stock draft needs an entry"},
			&BatchedSafetyStockDraftNameLengthRule{MaxLength: 3600},
			&BatchedSafetyStockDraftCodeLengthRule{MaxLength: 32},
			&BatchedSafetyStockDraftRequiredNotesRule{Message: "batched safety stock draft needs a value"},
		},
	}
}

// BatchedSafetyStockDraftStore keeps batched safety stock drafts by code.
type BatchedSafetyStockDraftStore interface {
	Find(code string) (*BatchedSafetyStockDraft, bool)
	Save(item *BatchedSafetyStockDraft)
	Remove(code string) bool
	List() []*BatchedSafetyStockDraft
}

// MemoryBatchedSafetyStockDraftStore keeps records in memory, in the order they were first saved.
type MemoryBatchedSafetyStockDraftStore struct {
	Items map[string]*BatchedSafetyStockDraft
	Order []string
}

var _ BatchedSafetyStockDraftStore = (*MemoryBatchedSafetyStockDraftStore)(nil)

func (m *MemoryBatchedSafetyStockDraftStore) Find(code string) (*BatchedSafetyStockDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedSafetyStockDraftStore) Save(item *BatchedSafetyStockDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedSafetyStockDraftStore) Remove(code string) bool {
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

func (m *MemoryBatchedSafetyStockDraftStore) List() []*BatchedSafetyStockDraft {
	out := []*BatchedSafetyStockDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedSafetyStockDraftStore() BatchedSafetyStockDraftStore {
	return &MemoryBatchedSafetyStockDraftStore{Items: map[string]*BatchedSafetyStockDraft{}, Order: []string{}}
}

// CachedBatchedSafetyStockDraftStore serves reads from a short-lived cache in front of another store.
type CachedBatchedSafetyStockDraftStore struct {
	Inner  BatchedSafetyStockDraftStore
	Cache  *cache.TTLCache[*BatchedSafetyStockDraft]
	Hits   int
	Misses int
}

var _ BatchedSafetyStockDraftStore = (*CachedBatchedSafetyStockDraftStore)(nil)

func (c *CachedBatchedSafetyStockDraftStore) Find(code string) (*BatchedSafetyStockDraft, bool) {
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

func (c *CachedBatchedSafetyStockDraftStore) Save(item *BatchedSafetyStockDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedSafetyStockDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedSafetyStockDraftStore) List() []*BatchedSafetyStockDraft {
	return c.Inner.List()
}

func NewCachedBatchedSafetyStockDraftStore(inner BatchedSafetyStockDraftStore, ttl int, clockValue clock.Clock) BatchedSafetyStockDraftStore {
	return &CachedBatchedSafetyStockDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedSafetyStockDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedSafetyStockDraftQuery selects batched safety stock drafts. Empty fields match all.
type BatchedSafetyStockDraftQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (b *BatchedSafetyStockDraftQuery) Matches(item *BatchedSafetyStockDraft) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.DurationMinutes < b.MinDurationMinutes {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedSafetyStockDraftQuery) Apply(items []*BatchedSafetyStockDraft) []*BatchedSafetyStockDraft {
	matched := collections.Filter(items, func(candidate *BatchedSafetyStockDraft) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedSafetyStockDrafts(store BatchedSafetyStockDraftStore, query *BatchedSafetyStockDraftQuery) []*BatchedSafetyStockDraft {
	return query.Apply(store.List())
}

// BatchedSafetyStockDraftView how screens and exports show a batched safety stock draft.
type BatchedSafetyStockDraftView struct {
	Code            string
	LabelText       string
	NotesText       string
	Ratio           string
	DurationMinutes string
	Name            string
	LeadTimeDays    string
	StatusLabel     string
}

func ToBatchedSafetyStockDraftView(item *BatchedSafetyStockDraft) *BatchedSafetyStockDraftView {
	return &BatchedSafetyStockDraftView{
		Code:            text.Truncate(item.Code, 40),
		LabelText:       item.Label,
		NotesText:       item.Notes,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Name:            item.Name,
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedSafetyStockDraftViews(items []*BatchedSafetyStockDraft) []*BatchedSafetyStockDraftView {
	views := []*BatchedSafetyStockDraftView{}
	for _, item := range items {
		views = append(views, ToBatchedSafetyStockDraftView(item))
	}
	return views
}

func SumBatchedSafetyStockDraftView(view *BatchedSafetyStockDraftView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedRatio + float64(parsedDurationMinutes) + float64(parsedLeadTimeDays), nil
}

// BatchedSafetyStockDraftReport totals of batched safety stock drafts by label.
type BatchedSafetyStockDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedSafetyStockDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedSafetyStockDraftReport) Render() string {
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

func BuildBatchedSafetyStockDraftReport(title string, items []*BatchedSafetyStockDraft, clockValue clock.Clock) *BatchedSafetyStockDraftReport {
	groups := collections.GroupBy(items, func(entry *BatchedSafetyStockDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedSafetyStockDraft) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedSafetyStockDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedSafetyStockDraftDesk moves batched safety stock drafts through their life cycle and keeps a journal
// of what it did.
type BatchedSafetyStockDraftDesk struct {
	Store     BatchedSafetyStockDraftStore
	Validator *BatchedSafetyStockDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedSafetyStockDraftDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedSafetyStockDraftDesk) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched safety stock draft %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedSafetyStockDraftStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BatchedSafetyStockDraftDesk) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched safety stock draft %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedSafetyStockDraftStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BatchedSafetyStockDraftDesk) Audit(cutoff int) int {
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

func NewBatchedSafetyStockDraftDesk(store BatchedSafetyStockDraftStore, clockValue clock.Clock) *BatchedSafetyStockDraftDesk {
	return &BatchedSafetyStockDraftDesk{
		Store:     store,
		Validator: DefaultBatchedSafetyStockDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// BatchedSafetyStockDraftBudgetFit counts how many amounts fit in a budget of 52739.0, in order.
func BatchedSafetyStockDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52739.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBatchedSafetyStockDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BatchedSafetyStockDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
