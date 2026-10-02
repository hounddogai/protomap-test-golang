package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityBatchStatus where a listing quality batch is in its life cycle.
type ListingQualityBatchStatus string

const (
	ListingQualityBatchStatusIdle     ListingQualityBatchStatus = "idle"
	ListingQualityBatchStatusWarming  ListingQualityBatchStatus = "warming"
	ListingQualityBatchStatusReady    ListingQualityBatchStatus = "ready"
	ListingQualityBatchStatusDraining ListingQualityBatchStatus = "draining"
	ListingQualityBatchStatusStopped  ListingQualityBatchStatus = "stopped"
)

// ListingQualityBatch is a listing quality batch. Its code is unique within a tenant.
type ListingQualityBatch struct {
	Code         string
	Label        string
	Revision     int
	Category     string
	TaxCode      string
	VendorID     string
	ExpiresAt    int
	MarginRate   float64
	Approved     bool
	ContactEmail string
	Status       ListingQualityBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityBatch) IsTerminal() bool {
	switch l.Status {
	case ListingQualityBatchStatusStopped:
		return true
	}
	return false
}

func (l *ListingQualityBatch) CanMoveTo(next ListingQualityBatchStatus) bool {
	switch l.Status {
	case ListingQualityBatchStatusIdle:
		switch next {
		case ListingQualityBatchStatusWarming:
			return true
		}
		return false
	case ListingQualityBatchStatusWarming:
		return next == ListingQualityBatchStatusReady
	case ListingQualityBatchStatusReady:
		switch next {
		case ListingQualityBatchStatusDraining, ListingQualityBatchStatusStopped:
			return true
		}
		return false
	case ListingQualityBatchStatusDraining:
		return next == ListingQualityBatchStatusStopped
	}
	return false
}

func (l *ListingQualityBatch) MoveTo(next ListingQualityBatchStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality batch %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *ListingQualityBatch) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *ListingQualityBatch) EffectiveLoad() float64 {
	return math.Round((l.MarginRate-float64(l.ExpiresAt))*100) / 100
}

func (l *ListingQualityBatch) Copy() *ListingQualityBatch {
	return &ListingQualityBatch{
		Code:         l.Code,
		Label:        l.Label,
		Revision:     l.Revision,
		Category:     l.Category,
		TaxCode:      l.TaxCode,
		VendorID:     l.VendorID,
		ExpiresAt:    l.ExpiresAt,
		MarginRate:   l.MarginRate,
		Approved:     l.Approved,
		ContactEmail: l.ContactEmail,
		Status:       l.Status,
	}
}

func (l *ListingQualityBatch) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewListingQualityBatch starts a listing quality batch in status idle.
func NewListingQualityBatch(code string, label string) *ListingQualityBatch {
	return &ListingQualityBatch{
		Code:         code,
		Label:        label,
		Revision:     0,
		Category:     "",
		TaxCode:      "",
		VendorID:     "",
		ExpiresAt:    0,
		MarginRate:   0.0,
		Approved:     false,
		ContactEmail: "",
		Status:       ListingQualityBatchStatusIdle,
	}
}

// ListingQualityBatchRule is a rule a listing quality batch must pass. Check returns its problems, or none.
type ListingQualityBatchRule interface {
	Check(item *ListingQualityBatch) []string
}

type ListingQualityBatchCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityBatchRule = (*ListingQualityBatchCodeLengthRule)(nil)

func (l *ListingQualityBatchCodeLengthRule) Check(item *ListingQualityBatch) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityBatchTaxCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityBatchRule = (*ListingQualityBatchTaxCodeLengthRule)(nil)

func (l *ListingQualityBatchTaxCodeLengthRule) Check(item *ListingQualityBatch) []string {
	size := len(item.TaxCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityBatchLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityBatchRule = (*ListingQualityBatchLabelLengthRule)(nil)

func (l *ListingQualityBatchLabelLengthRule) Check(item *ListingQualityBatch) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityBatchValidator runs every rule of a listing quality batch.
type ListingQualityBatchValidator struct {
	Rules []ListingQualityBatchRule
}

func (l *ListingQualityBatchValidator) Validate(item *ListingQualityBatch) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityBatchValidator) RequireValid(item *ListingQualityBatch) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityBatchValidator) ValidateAll(items []*ListingQualityBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityBatchValidator() *ListingQualityBatchValidator {
	return &ListingQualityBatchValidator{
		Rules: []ListingQualityBatchRule{
			&ListingQualityBatchCodeLengthRule{MaxLength: 255},
			&ListingQualityBatchTaxCodeLengthRule{MaxLength: 1000},
			&ListingQualityBatchLabelLengthRule{MaxLength: 64},
		},
	}
}

// ListingQualityBatchStore keeps listing quality batches by code.
type ListingQualityBatchStore interface {
	Find(code string) (*ListingQualityBatch, bool)
	Save(item *ListingQualityBatch)
	Remove(code string) bool
	List() []*ListingQualityBatch
}

// MemoryListingQualityBatchStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityBatchStore struct {
	Items map[string]*ListingQualityBatch
	Order []string
}

var _ ListingQualityBatchStore = (*MemoryListingQualityBatchStore)(nil)

func (m *MemoryListingQualityBatchStore) Find(code string) (*ListingQualityBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityBatchStore) Save(item *ListingQualityBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityBatchStore) Remove(code string) bool {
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

func (m *MemoryListingQualityBatchStore) List() []*ListingQualityBatch {
	out := []*ListingQualityBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityBatchStore() ListingQualityBatchStore {
	return &MemoryListingQualityBatchStore{Items: map[string]*ListingQualityBatch{}, Order: []string{}}
}

// CachedListingQualityBatchStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityBatchStore struct {
	Inner  ListingQualityBatchStore
	Cache  *cache.TTLCache[*ListingQualityBatch]
	Hits   int
	Misses int
}

var _ ListingQualityBatchStore = (*CachedListingQualityBatchStore)(nil)

func (c *CachedListingQualityBatchStore) Find(code string) (*ListingQualityBatch, bool) {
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

func (c *CachedListingQualityBatchStore) Save(item *ListingQualityBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityBatchStore) List() []*ListingQualityBatch {
	return c.Inner.List()
}

func NewCachedListingQualityBatchStore(inner ListingQualityBatchStore, ttl int, clockValue clock.Clock) ListingQualityBatchStore {
	return &CachedListingQualityBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityBatchQuery selects listing quality batches. Empty fields match all.
type ListingQualityBatchQuery struct {
	Category    string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityBatchQuery) Matches(item *ListingQualityBatch) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Revision < l.MinRevision {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityBatchQuery) Apply(items []*ListingQualityBatch) []*ListingQualityBatch {
	matched := collections.Filter(items, func(candidate *ListingQualityBatch) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityBatches(store ListingQualityBatchStore, query *ListingQualityBatchQuery) []*ListingQualityBatch {
	return query.Apply(store.List())
}

// ListingQualityBatchReport totals of listing quality batches by category.
type ListingQualityBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityBatchReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityBatchReport(title string, items []*ListingQualityBatch, clockValue clock.Clock) *ListingQualityBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &ListingQualityBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeListingQualityBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeListingQualityBatch runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityBatch() int {
	policy := retry.DefaultPolicy("listing-quality-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ListingQualityBatchBudgetFit counts how many amounts fit in a budget of 70479.0, in order.
func ListingQualityBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70479.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
