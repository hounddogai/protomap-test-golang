package mapping

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedOrderProposalBatchStatus where a batched order proposal batch is in its life cycle.
type BatchedOrderProposalBatchStatus string

const (
	BatchedOrderProposalBatchStatusDraft     BatchedOrderProposalBatchStatus = "draft"
	BatchedOrderProposalBatchStatusPending   BatchedOrderProposalBatchStatus = "pending"
	BatchedOrderProposalBatchStatusActive    BatchedOrderProposalBatchStatus = "active"
	BatchedOrderProposalBatchStatusSuspended BatchedOrderProposalBatchStatus = "suspended"
	BatchedOrderProposalBatchStatusClosed    BatchedOrderProposalBatchStatus = "closed"
)

// BatchedOrderProposalBatch is the record of a batched order proposal batch and its current status.
type BatchedOrderProposalBatch struct {
	Code     string
	Title    string
	Visible  bool
	VendorID string
	Locale   string
	Capacity int
	Status   BatchedOrderProposalBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedOrderProposalBatch) IsTerminal() bool {
	switch b.Status {
	case BatchedOrderProposalBatchStatusClosed:
		return true
	}
	return false
}

func (b *BatchedOrderProposalBatch) CanMoveTo(next BatchedOrderProposalBatchStatus) bool {
	switch b.Status {
	case BatchedOrderProposalBatchStatusDraft:
		switch next {
		case BatchedOrderProposalBatchStatusActive, BatchedOrderProposalBatchStatusSuspended:
			return true
		}
		return false
	case BatchedOrderProposalBatchStatusPending:
		return next == BatchedOrderProposalBatchStatusSuspended || next == BatchedOrderProposalBatchStatusClosed
	case BatchedOrderProposalBatchStatusActive:
		return next == BatchedOrderProposalBatchStatusSuspended
	case BatchedOrderProposalBatchStatusSuspended:
		return next == BatchedOrderProposalBatchStatusClosed
	}
	return false
}

func (b *BatchedOrderProposalBatch) MoveTo(next BatchedOrderProposalBatchStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched order proposal batch %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedOrderProposalBatch) Label() string {
	return fmt.Sprintf("%v %v", "batched order proposal batch", b.Code)
}

func (b *BatchedOrderProposalBatch) MeasuredValue() float64 {
	return float64(b.Capacity)
}

func (b *BatchedOrderProposalBatch) Copy() *BatchedOrderProposalBatch {
	return &BatchedOrderProposalBatch{
		Code:     b.Code,
		Title:    b.Title,
		Visible:  b.Visible,
		VendorID: b.VendorID,
		Locale:   b.Locale,
		Capacity: b.Capacity,
		Status:   b.Status,
	}
}

func (b *BatchedOrderProposalBatch) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBatchedOrderProposalBatch starts a batched order proposal batch in status draft.
func NewBatchedOrderProposalBatch(code string, title string) *BatchedOrderProposalBatch {
	return &BatchedOrderProposalBatch{
		Code:     code,
		Title:    title,
		Visible:  false,
		VendorID: "",
		Locale:   "",
		Capacity: 0,
		Status:   BatchedOrderProposalBatchStatusDraft,
	}
}

// BatchedOrderProposalBatchRule is a rule a batched order proposal batch must pass. Check returns its
// problems, or none.
type BatchedOrderProposalBatchRule interface {
	Check(item *BatchedOrderProposalBatch) []string
}

type BatchedOrderProposalBatchCodeLengthRule struct {
	MaxLength int
}

var _ BatchedOrderProposalBatchRule = (*BatchedOrderProposalBatchCodeLengthRule)(nil)

func (b *BatchedOrderProposalBatchCodeLengthRule) Check(item *BatchedOrderProposalBatch) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedOrderProposalBatchAllowedTitleRule struct {
	Allowed []string
}

var _ BatchedOrderProposalBatchRule = (*BatchedOrderProposalBatchAllowedTitleRule)(nil)

func (b *BatchedOrderProposalBatchAllowedTitleRule) Check(item *BatchedOrderProposalBatch) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type BatchedOrderProposalBatchRequiredVendorIDRule struct {
	Message string
}

var _ BatchedOrderProposalBatchRule = (*BatchedOrderProposalBatchRequiredVendorIDRule)(nil)

func (b *BatchedOrderProposalBatchRequiredVendorIDRule) Check(item *BatchedOrderProposalBatch) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedOrderProposalBatchValidator runs every rule of a batched order proposal batch.
type BatchedOrderProposalBatchValidator struct {
	Rules []BatchedOrderProposalBatchRule
}

func (b *BatchedOrderProposalBatchValidator) Validate(item *BatchedOrderProposalBatch) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedOrderProposalBatchValidator) RequireValid(item *BatchedOrderProposalBatch) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedOrderProposalBatchValidator) ValidateAll(items []*BatchedOrderProposalBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedOrderProposalBatchValidator() *BatchedOrderProposalBatchValidator {
	return &BatchedOrderProposalBatchValidator{
		Rules: []BatchedOrderProposalBatchRule{
			&BatchedOrderProposalBatchCodeLengthRule{MaxLength: 255},
			&BatchedOrderProposalBatchAllowedTitleRule{Allowed: []string{"scheduled"}},
			&BatchedOrderProposalBatchRequiredVendorIDRule{
				Message: "batched order proposal batch needs a value",
			},
		},
	}
}

// BatchedOrderProposalBatchStore keeps batched order proposal batches by code.
type BatchedOrderProposalBatchStore interface {
	Find(code string) (*BatchedOrderProposalBatch, bool)
	Save(item *BatchedOrderProposalBatch)
	Remove(code string) bool
	List() []*BatchedOrderProposalBatch
}

// MemoryBatchedOrderProposalBatchStore keeps records in memory, in the order they were first saved.
type MemoryBatchedOrderProposalBatchStore struct {
	Items map[string]*BatchedOrderProposalBatch
	Order []string
}

var _ BatchedOrderProposalBatchStore = (*MemoryBatchedOrderProposalBatchStore)(nil)

func (m *MemoryBatchedOrderProposalBatchStore) Find(code string) (*BatchedOrderProposalBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedOrderProposalBatchStore) Save(item *BatchedOrderProposalBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedOrderProposalBatchStore) Remove(code string) bool {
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

func (m *MemoryBatchedOrderProposalBatchStore) List() []*BatchedOrderProposalBatch {
	out := []*BatchedOrderProposalBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedOrderProposalBatchStore() BatchedOrderProposalBatchStore {
	return &MemoryBatchedOrderProposalBatchStore{
		Items: map[string]*BatchedOrderProposalBatch{},
		Order: []string{},
	}
}

// CachedBatchedOrderProposalBatchStore serves reads from a short-lived cache in front of another store.
type CachedBatchedOrderProposalBatchStore struct {
	Inner  BatchedOrderProposalBatchStore
	Cache  *cache.TTLCache[*BatchedOrderProposalBatch]
	Hits   int
	Misses int
}

var _ BatchedOrderProposalBatchStore = (*CachedBatchedOrderProposalBatchStore)(nil)

func (c *CachedBatchedOrderProposalBatchStore) Find(code string) (*BatchedOrderProposalBatch, bool) {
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

func (c *CachedBatchedOrderProposalBatchStore) Save(item *BatchedOrderProposalBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedOrderProposalBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedOrderProposalBatchStore) List() []*BatchedOrderProposalBatch {
	return c.Inner.List()
}

func NewCachedBatchedOrderProposalBatchStore(inner BatchedOrderProposalBatchStore, ttl int, clockValue clock.Clock) BatchedOrderProposalBatchStore {
	return &CachedBatchedOrderProposalBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedOrderProposalBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedOrderProposalBatchQuery selects batched order proposal batches. Empty fields match all.
type BatchedOrderProposalBatchQuery struct {
	Locale      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (b *BatchedOrderProposalBatchQuery) Matches(item *BatchedOrderProposalBatch) bool {
	if b.Locale != "" && text.Normalize(item.Locale) != text.Normalize(b.Locale) {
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

func (b *BatchedOrderProposalBatchQuery) Apply(items []*BatchedOrderProposalBatch) []*BatchedOrderProposalBatch {
	matched := collections.Filter(items, func(candidate *BatchedOrderProposalBatch) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedOrderProposalBatches(store BatchedOrderProposalBatchStore, query *BatchedOrderProposalBatchQuery) []*BatchedOrderProposalBatch {
	return query.Apply(store.List())
}

// BatchedOrderProposalBatchView how screens and exports show a batched order proposal batch.
type BatchedOrderProposalBatchView struct {
	Code         string
	TitleText    string
	VisibleText  string
	VendorIDText string
	LocaleText   string
	Capacity     string
	StatusLabel  string
}

func ToBatchedOrderProposalBatchView(item *BatchedOrderProposalBatch) *BatchedOrderProposalBatchView {
	return &BatchedOrderProposalBatchView{
		Code:         item.Code,
		TitleText:    item.Title,
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		VendorIDText: item.VendorID,
		LocaleText:   item.Locale,
		Capacity:     strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedOrderProposalBatchViews(items []*BatchedOrderProposalBatch) []*BatchedOrderProposalBatchView {
	views := []*BatchedOrderProposalBatchView{}
	for _, item := range items {
		views = append(views, ToBatchedOrderProposalBatchView(item))
	}
	return views
}

func SumBatchedOrderProposalBatchView(view *BatchedOrderProposalBatchView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedCapacity), nil
}

func BatchedOrderProposalBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeBatchedOrderProposalBatchCode puts a batched order proposal batch code in its canonical BOPB-
// form.
func NormalizeBatchedOrderProposalBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BOPB-") {
		return clean
	}
	return fmt.Sprintf("BOPB-%v", strings.ReplaceAll(clean, " ", "-"))
}
