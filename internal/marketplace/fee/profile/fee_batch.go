package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeBatchStatus where a fee batch is in its life cycle.
type FeeBatchStatus string

const (
	FeeBatchStatusNew     FeeBatchStatus = "new"
	FeeBatchStatusQueued  FeeBatchStatus = "queued"
	FeeBatchStatusRunning FeeBatchStatus = "running"
	FeeBatchStatusDone    FeeBatchStatus = "done"
	FeeBatchStatusFailed  FeeBatchStatus = "failed"
)

// FeeBatch is the record of a fee batch and its current status.
type FeeBatch struct {
	Code            string
	Label           string
	Revision        int
	Summary         string
	Margin          float64
	PromoCode       string
	DurationMinutes int
	Status          FeeBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeBatch) IsTerminal() bool {
	switch f.Status {
	case FeeBatchStatusFailed:
		return true
	}
	return false
}

func (f *FeeBatch) CanMoveTo(next FeeBatchStatus) bool {
	switch f.Status {
	case FeeBatchStatusNew:
		return next == FeeBatchStatusQueued
	case FeeBatchStatusQueued:
		switch next {
		case FeeBatchStatusDone, FeeBatchStatusFailed:
			return true
		}
		return false
	case FeeBatchStatusRunning:
		return next == FeeBatchStatusDone || next == FeeBatchStatusFailed
	case FeeBatchStatusDone:
		return next == FeeBatchStatusFailed
	}
	return false
}

func (f *FeeBatch) MoveTo(next FeeBatchStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee batch %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FeeBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fee batch", f.Code)
}

func (f *FeeBatch) ProjectedValue() float64 {
	return math.Round((f.Margin+float64(f.DurationMinutes))*100) / 100
}

func (f *FeeBatch) Copy() *FeeBatch {
	return &FeeBatch{
		Code:            f.Code,
		Label:           f.Label,
		Revision:        f.Revision,
		Summary:         f.Summary,
		Margin:          f.Margin,
		PromoCode:       f.PromoCode,
		DurationMinutes: f.DurationMinutes,
		Status:          f.Status,
	}
}

func (f *FeeBatch) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFeeBatch starts a fee batch in status new.
func NewFeeBatch(code string, label string) *FeeBatch {
	return &FeeBatch{
		Code:            code,
		Label:           label,
		Revision:        0,
		Summary:         "",
		Margin:          0.0,
		PromoCode:       "",
		DurationMinutes: 0,
		Status:          FeeBatchStatusNew,
	}
}

// FeeBatchRule is a rule a fee batch must pass. Check returns its problems, or none.
type FeeBatchRule interface {
	Check(item *FeeBatch) []string
}

type FeeBatchSummaryLengthRule struct {
	MaxLength int
}

var _ FeeBatchRule = (*FeeBatchSummaryLengthRule)(nil)

func (f *FeeBatchSummaryLengthRule) Check(item *FeeBatch) []string {
	size := len(item.Summary)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBatchMarginRangeRule struct {
	Min float64
	Max float64
}

var _ FeeBatchRule = (*FeeBatchMarginRangeRule)(nil)

func (f *FeeBatchMarginRangeRule) Check(item *FeeBatch) []string {
	value := item.Margin
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeBatchPromoCodeLengthRule struct {
	MaxLength int
}

var _ FeeBatchRule = (*FeeBatchPromoCodeLengthRule)(nil)

func (f *FeeBatchPromoCodeLengthRule) Check(item *FeeBatch) []string {
	size := len(item.PromoCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBatchCodeLengthRule struct {
	MaxLength int
}

var _ FeeBatchRule = (*FeeBatchCodeLengthRule)(nil)

func (f *FeeBatchCodeLengthRule) Check(item *FeeBatch) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBatchRevisionRangeRule struct {
	Min int
	Max int
}

var _ FeeBatchRule = (*FeeBatchRevisionRangeRule)(nil)

func (f *FeeBatchRevisionRangeRule) Check(item *FeeBatch) []string {
	value := item.Revision
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeBatchAllowedPromoCodeRule struct {
	Allowed []string
}

var _ FeeBatchRule = (*FeeBatchAllowedPromoCodeRule)(nil)

func (f *FeeBatchAllowedPromoCodeRule) Check(item *FeeBatch) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is duplicated", item.PromoCode)}
	}
	return []string{}
}

// FeeBatchValidator runs every rule of a fee batch.
type FeeBatchValidator struct {
	Rules []FeeBatchRule
}

func (f *FeeBatchValidator) Validate(item *FeeBatch) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeBatchValidator) RequireValid(item *FeeBatch) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeBatchValidator) ValidateAll(items []*FeeBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeBatchValidator() *FeeBatchValidator {
	return &FeeBatchValidator{
		Rules: []FeeBatchRule{
			&FeeBatchSummaryLengthRule{MaxLength: 255},
			&FeeBatchMarginRangeRule{Min: 5.5, Max: 3730.0},
			&FeeBatchPromoCodeLengthRule{MaxLength: 255},
			&FeeBatchCodeLengthRule{MaxLength: 64},
			&FeeBatchRevisionRangeRule{Min: 32, Max: 64},
			&FeeBatchAllowedPromoCodeRule{Allowed: []string{"regional", "primary"}},
		},
	}
}

// FeeBatchStore keeps fee batches by code.
type FeeBatchStore interface {
	Find(code string) (*FeeBatch, bool)
	Save(item *FeeBatch)
	Remove(code string) bool
	List() []*FeeBatch
}

// MemoryFeeBatchStore keeps records in memory, in the order they were first saved.
type MemoryFeeBatchStore struct {
	Items map[string]*FeeBatch
	Order []string
}

var _ FeeBatchStore = (*MemoryFeeBatchStore)(nil)

func (m *MemoryFeeBatchStore) Find(code string) (*FeeBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeBatchStore) Save(item *FeeBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeBatchStore) Remove(code string) bool {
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

func (m *MemoryFeeBatchStore) List() []*FeeBatch {
	out := []*FeeBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeBatchStore() FeeBatchStore {
	return &MemoryFeeBatchStore{Items: map[string]*FeeBatch{}, Order: []string{}}
}

// CachedFeeBatchStore serves reads from a short-lived cache in front of another store.
type CachedFeeBatchStore struct {
	Inner  FeeBatchStore
	Cache  *cache.TTLCache[*FeeBatch]
	Hits   int
	Misses int
}

var _ FeeBatchStore = (*CachedFeeBatchStore)(nil)

func (c *CachedFeeBatchStore) Find(code string) (*FeeBatch, bool) {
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

func (c *CachedFeeBatchStore) Save(item *FeeBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeBatchStore) List() []*FeeBatch {
	return c.Inner.List()
}

func NewCachedFeeBatchStore(inner FeeBatchStore, ttl int, clockValue clock.Clock) FeeBatchStore {
	return &CachedFeeBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeBatchQuery selects fee batches. Empty fields match all.
type FeeBatchQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (f *FeeBatchQuery) Matches(item *FeeBatch) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.DurationMinutes < f.MinDurationMinutes {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeBatchQuery) Apply(items []*FeeBatch) []*FeeBatch {
	matched := collections.Filter(items, func(candidate *FeeBatch) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeBatches(store FeeBatchStore, query *FeeBatchQuery) []*FeeBatch {
	return query.Apply(store.List())
}

// ClassifyFeeBatch names the band a fee batch score falls in.
func ClassifyFeeBatch(score float64) string {
	if score < 19.8 {
		return "high"
	}
	if score < 30.3 {
		return "minimal"
	}
	return "watch"
}

func FeeBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
