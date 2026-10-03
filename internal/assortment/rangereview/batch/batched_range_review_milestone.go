package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedRangeReviewMilestoneStatus where a batched range review milestone is in its life cycle.
type BatchedRangeReviewMilestoneStatus string

const (
	BatchedRangeReviewMilestoneStatusProposed  BatchedRangeReviewMilestoneStatus = "proposed"
	BatchedRangeReviewMilestoneStatusApproved  BatchedRangeReviewMilestoneStatus = "approved"
	BatchedRangeReviewMilestoneStatusRejected  BatchedRangeReviewMilestoneStatus = "rejected"
	BatchedRangeReviewMilestoneStatusWithdrawn BatchedRangeReviewMilestoneStatus = "withdrawn"
)

// BatchedRangeReviewMilestone is a batched range review milestone as the range review team keeps it.
type BatchedRangeReviewMilestone struct {
	Code      string
	Label     string
	Archived  bool
	UnitPrice float64
	ShelfCode string
	Status    BatchedRangeReviewMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedRangeReviewMilestone) IsTerminal() bool {
	switch b.Status {
	case BatchedRangeReviewMilestoneStatusWithdrawn:
		return true
	}
	return false
}

func (b *BatchedRangeReviewMilestone) CanMoveTo(next BatchedRangeReviewMilestoneStatus) bool {
	switch b.Status {
	case BatchedRangeReviewMilestoneStatusProposed:
		return next == BatchedRangeReviewMilestoneStatusRejected
	case BatchedRangeReviewMilestoneStatusApproved:
		switch next {
		case BatchedRangeReviewMilestoneStatusRejected, BatchedRangeReviewMilestoneStatusWithdrawn:
			return true
		}
		return false
	case BatchedRangeReviewMilestoneStatusRejected:
		switch next {
		case BatchedRangeReviewMilestoneStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedRangeReviewMilestone) MoveTo(next BatchedRangeReviewMilestoneStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched range review milestone %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedRangeReviewMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BatchedRangeReviewMilestone) MeasuredValue() float64 {
	return b.UnitPrice
}

func (b *BatchedRangeReviewMilestone) Copy() *BatchedRangeReviewMilestone {
	return &BatchedRangeReviewMilestone{
		Code:      b.Code,
		Label:     b.Label,
		Archived:  b.Archived,
		UnitPrice: b.UnitPrice,
		ShelfCode: b.ShelfCode,
		Status:    b.Status,
	}
}

func (b *BatchedRangeReviewMilestone) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedRangeReviewMilestone starts a batched range review milestone in status proposed.
func NewBatchedRangeReviewMilestone(code string, label string) *BatchedRangeReviewMilestone {
	return &BatchedRangeReviewMilestone{
		Code:      code,
		Label:     label,
		Archived:  false,
		UnitPrice: 0.0,
		ShelfCode: "",
		Status:    BatchedRangeReviewMilestoneStatusProposed,
	}
}

// BatchedRangeReviewMilestoneRule is a rule a batched range review milestone must pass. Check returns its
// problems, or none.
type BatchedRangeReviewMilestoneRule interface {
	Check(item *BatchedRangeReviewMilestone) []string
}

type BatchedRangeReviewMilestoneRequiredLabelRule struct {
	Message string
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneRequiredLabelRule)(nil)

func (b *BatchedRangeReviewMilestoneRequiredLabelRule) Check(item *BatchedRangeReviewMilestone) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedRangeReviewMilestoneArchivedGuardRule struct {
	Limit float64
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneArchivedGuardRule)(nil)

func (b *BatchedRangeReviewMilestoneArchivedGuardRule) Check(item *BatchedRangeReviewMilestone) []string {
	if item.Archived && item.UnitPrice > b.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while archived", item.UnitPrice, b.Limit)}
	}
	return []string{}
}

type BatchedRangeReviewMilestoneUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneUnitPriceRangeRule)(nil)

func (b *BatchedRangeReviewMilestoneUnitPriceRangeRule) Check(item *BatchedRangeReviewMilestone) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedRangeReviewMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneCodeLengthRule)(nil)

func (b *BatchedRangeReviewMilestoneCodeLengthRule) Check(item *BatchedRangeReviewMilestone) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedRangeReviewMilestoneRequiredCodeRule struct {
	Message string
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneRequiredCodeRule)(nil)

func (b *BatchedRangeReviewMilestoneRequiredCodeRule) Check(item *BatchedRangeReviewMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedRangeReviewMilestoneCodePrefixRule struct {
	Prefix string
}

var _ BatchedRangeReviewMilestoneRule = (*BatchedRangeReviewMilestoneCodePrefixRule)(nil)

func (b *BatchedRangeReviewMilestoneCodePrefixRule) Check(item *BatchedRangeReviewMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedRangeReviewMilestoneValidator runs every rule of a batched range review milestone.
type BatchedRangeReviewMilestoneValidator struct {
	Rules []BatchedRangeReviewMilestoneRule
}

func (b *BatchedRangeReviewMilestoneValidator) Validate(item *BatchedRangeReviewMilestone) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedRangeReviewMilestoneValidator) RequireValid(item *BatchedRangeReviewMilestone) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedRangeReviewMilestoneValidator) ValidateAll(items []*BatchedRangeReviewMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedRangeReviewMilestoneValidator() *BatchedRangeReviewMilestoneValidator {
	return &BatchedRangeReviewMilestoneValidator{
		Rules: []BatchedRangeReviewMilestoneRule{
			&BatchedRangeReviewMilestoneRequiredLabelRule{
				Message: "batched range review milestone needs an entry",
			},
			&BatchedRangeReviewMilestoneArchivedGuardRule{Limit: 6.4},
			&BatchedRangeReviewMilestoneUnitPriceRangeRule{Min: 1.0, Max: 1640.0},
			&BatchedRangeReviewMilestoneCodeLengthRule{MaxLength: 86400},
			&BatchedRangeReviewMilestoneRequiredCodeRule{
				Message: "batched range review milestone needs this field",
			},
			&BatchedRangeReviewMilestoneCodePrefixRule{Prefix: "Q"},
		},
	}
}

// BatchedRangeReviewMilestoneStore keeps batched range review milestones by code.
type BatchedRangeReviewMilestoneStore interface {
	Find(code string) (*BatchedRangeReviewMilestone, bool)
	Save(item *BatchedRangeReviewMilestone)
	Remove(code string) bool
	List() []*BatchedRangeReviewMilestone
}

// MemoryBatchedRangeReviewMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryBatchedRangeReviewMilestoneStore struct {
	Items map[string]*BatchedRangeReviewMilestone
	Order []string
}

var _ BatchedRangeReviewMilestoneStore = (*MemoryBatchedRangeReviewMilestoneStore)(nil)

func (m *MemoryBatchedRangeReviewMilestoneStore) Find(code string) (*BatchedRangeReviewMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedRangeReviewMilestoneStore) Save(item *BatchedRangeReviewMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedRangeReviewMilestoneStore) Remove(code string) bool {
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

func (m *MemoryBatchedRangeReviewMilestoneStore) List() []*BatchedRangeReviewMilestone {
	out := []*BatchedRangeReviewMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedRangeReviewMilestoneStore() BatchedRangeReviewMilestoneStore {
	return &MemoryBatchedRangeReviewMilestoneStore{
		Items: map[string]*BatchedRangeReviewMilestone{},
		Order: []string{},
	}
}

// CachedBatchedRangeReviewMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedBatchedRangeReviewMilestoneStore struct {
	Inner  BatchedRangeReviewMilestoneStore
	Cache  *cache.TTLCache[*BatchedRangeReviewMilestone]
	Hits   int
	Misses int
}

var _ BatchedRangeReviewMilestoneStore = (*CachedBatchedRangeReviewMilestoneStore)(nil)

func (c *CachedBatchedRangeReviewMilestoneStore) Find(code string) (*BatchedRangeReviewMilestone, bool) {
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

func (c *CachedBatchedRangeReviewMilestoneStore) Save(item *BatchedRangeReviewMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedRangeReviewMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedRangeReviewMilestoneStore) List() []*BatchedRangeReviewMilestone {
	return c.Inner.List()
}

func NewCachedBatchedRangeReviewMilestoneStore(inner BatchedRangeReviewMilestoneStore, ttl int, clockValue clock.Clock) BatchedRangeReviewMilestoneStore {
	return &CachedBatchedRangeReviewMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedRangeReviewMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedRangeReviewMilestoneQuery selects batched range review milestones. Empty fields match all.
type BatchedRangeReviewMilestoneQuery struct {
	Label        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (b *BatchedRangeReviewMilestoneQuery) Matches(item *BatchedRangeReviewMilestone) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.UnitPrice < b.MinUnitPrice {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedRangeReviewMilestoneQuery) Apply(items []*BatchedRangeReviewMilestone) []*BatchedRangeReviewMilestone {
	matched := collections.Filter(items, func(candidate *BatchedRangeReviewMilestone) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedRangeReviewMilestones(store BatchedRangeReviewMilestoneStore, query *BatchedRangeReviewMilestoneQuery) []*BatchedRangeReviewMilestone {
	return query.Apply(store.List())
}

// BatchedRangeReviewMilestoneView how screens and exports show a batched range review milestone.
type BatchedRangeReviewMilestoneView struct {
	CodeText      string
	Label         string
	ArchivedText  string
	UnitPriceText string
	ShelfCode     string
	StatusLabel   string
}

func ToBatchedRangeReviewMilestoneView(item *BatchedRangeReviewMilestone) *BatchedRangeReviewMilestoneView {
	return &BatchedRangeReviewMilestoneView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 120),
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ShelfCode:     text.Truncate(item.ShelfCode, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedRangeReviewMilestoneViews(items []*BatchedRangeReviewMilestone) []*BatchedRangeReviewMilestoneView {
	views := []*BatchedRangeReviewMilestoneView{}
	for _, item := range items {
		views = append(views, ToBatchedRangeReviewMilestoneView(item))
	}
	return views
}

func SumBatchedRangeReviewMilestoneView(view *BatchedRangeReviewMilestoneView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// BatchedRangeReviewMilestoneReport totals of batched range review milestones by label.
type BatchedRangeReviewMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedRangeReviewMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedRangeReviewMilestoneReport) Render() string {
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

func BuildBatchedRangeReviewMilestoneReport(title string, items []*BatchedRangeReviewMilestone, clockValue clock.Clock) *BatchedRangeReviewMilestoneReport {
	groups := collections.GroupBy(items, func(entry *BatchedRangeReviewMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BatchedRangeReviewMilestone) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &BatchedRangeReviewMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeBatchedRangeReviewMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedRangeReviewMilestoneCode puts a batched range review milestone code in its canonical BRRM-
// form.
func NormalizeBatchedRangeReviewMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BRRM-") {
		return clean
	}
	return fmt.Sprintf("BRRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeBatchedRangeReviewMilestone runs the default retry policy against a probe that succeeds late.
func ProbeBatchedRangeReviewMilestone() int {
	policy := retry.DefaultPolicy("batched-range-review-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
