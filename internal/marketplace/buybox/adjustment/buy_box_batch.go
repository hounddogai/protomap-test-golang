package adjustment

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

// BuyBoxBatchStatus where a buy box batch is in its life cycle.
type BuyBoxBatchStatus string

const (
	BuyBoxBatchStatusCreated   BuyBoxBatchStatus = "created"
	BuyBoxBatchStatusValidated BuyBoxBatchStatus = "validated"
	BuyBoxBatchStatusPublished BuyBoxBatchStatus = "published"
	BuyBoxBatchStatusRetired   BuyBoxBatchStatus = "retired"
)

// BuyBoxBatch is a buy box batch. Its code is unique within a tenant.
type BuyBoxBatch struct {
	Code     string
	Title    string
	Priority int
	Currency string
	Ceiling  float64
	Archived bool
	Sequence int
	Margin   float64
	StartsAt int
	Revision int
	Status   BuyBoxBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxBatch) IsTerminal() bool {
	switch b.Status {
	case BuyBoxBatchStatusRetired:
		return true
	}
	return false
}

func (b *BuyBoxBatch) CanMoveTo(next BuyBoxBatchStatus) bool {
	switch b.Status {
	case BuyBoxBatchStatusCreated:
		switch next {
		case BuyBoxBatchStatusPublished, BuyBoxBatchStatusRetired:
			return true
		}
		return false
	case BuyBoxBatchStatusValidated:
		return next == BuyBoxBatchStatusRetired
	case BuyBoxBatchStatusPublished:
		switch next {
		case BuyBoxBatchStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxBatch) MoveTo(next BuyBoxBatchStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box batch %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	b.Revision += 1
	return nil
}

func (b *BuyBoxBatch) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BuyBoxBatch) NetLoad() float64 {
	return math.Round(float64(b.Priority)*float64(b.Sequence)*100) / 100
}

func (b *BuyBoxBatch) Copy() *BuyBoxBatch {
	return &BuyBoxBatch{
		Code:     b.Code,
		Title:    b.Title,
		Priority: b.Priority,
		Currency: b.Currency,
		Ceiling:  b.Ceiling,
		Archived: b.Archived,
		Sequence: b.Sequence,
		Margin:   b.Margin,
		StartsAt: b.StartsAt,
		Revision: b.Revision,
		Status:   b.Status,
	}
}

func (b *BuyBoxBatch) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBuyBoxBatch starts a buy box batch in status created.
func NewBuyBoxBatch(code string, title string) *BuyBoxBatch {
	return &BuyBoxBatch{
		Code:     code,
		Title:    title,
		Priority: 0,
		Currency: "",
		Ceiling:  0.0,
		Archived: false,
		Sequence: 0,
		Margin:   0.0,
		StartsAt: 0,
		Revision: 0,
		Status:   BuyBoxBatchStatusCreated,
	}
}

// BuyBoxBatchRule is a rule a buy box batch must pass. Check returns its problems, or none.
type BuyBoxBatchRule interface {
	Check(item *BuyBoxBatch) []string
}

type BuyBoxBatchCurrencyLengthRule struct {
	MaxLength int
}

var _ BuyBoxBatchRule = (*BuyBoxBatchCurrencyLengthRule)(nil)

func (b *BuyBoxBatchCurrencyLengthRule) Check(item *BuyBoxBatch) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxBatchArchivedGuardRule struct {
	Limit int
}

var _ BuyBoxBatchRule = (*BuyBoxBatchArchivedGuardRule)(nil)

func (b *BuyBoxBatchArchivedGuardRule) Check(item *BuyBoxBatch) []string {
	if item.Archived && item.Priority > b.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while archived", item.Priority, b.Limit)}
	}
	return []string{}
}

type BuyBoxBatchAllowedCodeRule struct {
	Allowed []string
}

var _ BuyBoxBatchRule = (*BuyBoxBatchAllowedCodeRule)(nil)

func (b *BuyBoxBatchAllowedCodeRule) Check(item *BuyBoxBatch) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type BuyBoxBatchRequiredTitleRule struct {
	Message string
}

var _ BuyBoxBatchRule = (*BuyBoxBatchRequiredTitleRule)(nil)

func (b *BuyBoxBatchRequiredTitleRule) Check(item *BuyBoxBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxBatchTitleLengthRule struct {
	MaxLength int
}

var _ BuyBoxBatchRule = (*BuyBoxBatchTitleLengthRule)(nil)

func (b *BuyBoxBatchTitleLengthRule) Check(item *BuyBoxBatch) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxBatchSequenceRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxBatchRule = (*BuyBoxBatchSequenceRangeRule)(nil)

func (b *BuyBoxBatchSequenceRangeRule) Check(item *BuyBoxBatch) []string {
	value := item.Sequence
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, b.Max))
	}
	return problems
}

// BuyBoxBatchValidator runs every rule of a buy box batch.
type BuyBoxBatchValidator struct {
	Rules []BuyBoxBatchRule
}

func (b *BuyBoxBatchValidator) Validate(item *BuyBoxBatch) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxBatchValidator) RequireValid(item *BuyBoxBatch) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxBatchValidator) ValidateAll(items []*BuyBoxBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxBatchValidator() *BuyBoxBatchValidator {
	return &BuyBoxBatchValidator{
		Rules: []BuyBoxBatchRule{
			&BuyBoxBatchCurrencyLengthRule{MaxLength: 32},
			&BuyBoxBatchArchivedGuardRule{Limit: 255},
			&BuyBoxBatchAllowedCodeRule{Allowed: []string{}},
			&BuyBoxBatchRequiredTitleRule{Message: "buy box batch needs an entry"},
			&BuyBoxBatchTitleLengthRule{MaxLength: 86400},
			&BuyBoxBatchSequenceRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// BuyBoxBatchStore keeps buy box batches by code.
type BuyBoxBatchStore interface {
	Find(code string) (*BuyBoxBatch, bool)
	Save(item *BuyBoxBatch)
	Remove(code string) bool
	List() []*BuyBoxBatch
}

// MemoryBuyBoxBatchStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxBatchStore struct {
	Items map[string]*BuyBoxBatch
	Order []string
}

var _ BuyBoxBatchStore = (*MemoryBuyBoxBatchStore)(nil)

func (m *MemoryBuyBoxBatchStore) Find(code string) (*BuyBoxBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxBatchStore) Save(item *BuyBoxBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxBatchStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxBatchStore) List() []*BuyBoxBatch {
	out := []*BuyBoxBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxBatchStore() BuyBoxBatchStore {
	return &MemoryBuyBoxBatchStore{Items: map[string]*BuyBoxBatch{}, Order: []string{}}
}

// CachedBuyBoxBatchStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxBatchStore struct {
	Inner  BuyBoxBatchStore
	Cache  *cache.TTLCache[*BuyBoxBatch]
	Hits   int
	Misses int
}

var _ BuyBoxBatchStore = (*CachedBuyBoxBatchStore)(nil)

func (c *CachedBuyBoxBatchStore) Find(code string) (*BuyBoxBatch, bool) {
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

func (c *CachedBuyBoxBatchStore) Save(item *BuyBoxBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxBatchStore) List() []*BuyBoxBatch {
	return c.Inner.List()
}

func NewCachedBuyBoxBatchStore(inner BuyBoxBatchStore, ttl int, clockValue clock.Clock) BuyBoxBatchStore {
	return &CachedBuyBoxBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxBatchQuery selects buy box batches. Empty fields match all.
type BuyBoxBatchQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (b *BuyBoxBatchQuery) Matches(item *BuyBoxBatch) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Margin < b.MinMargin {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxBatchQuery) Apply(items []*BuyBoxBatch) []*BuyBoxBatch {
	matched := collections.Filter(items, func(candidate *BuyBoxBatch) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxBatches(store BuyBoxBatchStore, query *BuyBoxBatchQuery) []*BuyBoxBatch {
	return query.Apply(store.List())
}

// BuyBoxBatchView how screens and exports show a buy box batch.
type BuyBoxBatchView struct {
	Code         string
	Title        string
	Priority     string
	Currency     string
	CeilingText  string
	Archived     string
	Sequence     string
	MarginText   string
	StartsAtText string
	RevisionText string
	StatusLabel  string
}

func ToBuyBoxBatchView(item *BuyBoxBatch) *BuyBoxBatchView {
	return &BuyBoxBatchView{
		Code:         item.Code,
		Title:        item.Title,
		Priority:     strconv.Itoa(item.Priority),
		Currency:     item.Currency,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Sequence:     strconv.Itoa(item.Sequence),
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StartsAtText: strconv.Itoa(item.StartsAt),
		RevisionText: strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxBatchViews(items []*BuyBoxBatch) []*BuyBoxBatchView {
	views := []*BuyBoxBatchView{}
	for _, item := range items {
		views = append(views, ToBuyBoxBatchView(item))
	}
	return views
}

func SumBuyBoxBatchView(view *BuyBoxBatchView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedPriority) + parsedCeiling + float64(parsedSequence), nil
}

// BuyBoxBatchReport totals of buy box batches by title.
type BuyBoxBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxBatchReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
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

func BuildBuyBoxBatchReport(title string, items []*BuyBoxBatch, clockValue clock.Clock) *BuyBoxBatchReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxBatch) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxBatchDesk moves buy box batches through their life cycle and keeps a journal of what it did.
type BuyBoxBatchDesk struct {
	Store     BuyBoxBatchStore
	Validator *BuyBoxBatchValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BuyBoxBatchDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxBatchDesk) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box batch %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxBatchStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BuyBoxBatchDesk) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box batch %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxBatchStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BuyBoxBatchDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewBuyBoxBatchDesk(store BuyBoxBatchStore, clockValue clock.Clock) *BuyBoxBatchDesk {
	return &BuyBoxBatchDesk{
		Store:     store,
		Validator: DefaultBuyBoxBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// BuyBoxBatchBudgetFit counts how many amounts fit in a budget of 7564.0, in order.
func BuyBoxBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7564.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBuyBoxBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
