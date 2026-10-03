// Package planogramsummary holds the batched planogram summary records of assortment's planogram work, and
// the rules, stores, and calculations around them.
package planogramsummary

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedPlanogramSummaryStatus where a batched planogram summary is in its life cycle.
type BatchedPlanogramSummaryStatus string

const (
	BatchedPlanogramSummaryStatusOpen     BatchedPlanogramSummaryStatus = "open"
	BatchedPlanogramSummaryStatusInReview BatchedPlanogramSummaryStatus = "in_review"
	BatchedPlanogramSummaryStatusResolved BatchedPlanogramSummaryStatus = "resolved"
	BatchedPlanogramSummaryStatusReopened BatchedPlanogramSummaryStatus = "reopened"
	BatchedPlanogramSummaryStatusArchived BatchedPlanogramSummaryStatus = "archived"
)

// BatchedPlanogramSummary is one batched planogram summary, with what the planners need to act on it.
type BatchedPlanogramSummary struct {
	Code         string
	Name         string
	Quantity     int
	Minimum      float64
	Title        string
	OwnerID      string
	Retries      int
	Attributes   map[string]string
	DiscountRate float64
	Version      int
	ExpiresAt    int
	Status       BatchedPlanogramSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPlanogramSummary) IsTerminal() bool {
	switch b.Status {
	case BatchedPlanogramSummaryStatusArchived:
		return true
	}
	return false
}

func (b *BatchedPlanogramSummary) CanMoveTo(next BatchedPlanogramSummaryStatus) bool {
	switch b.Status {
	case BatchedPlanogramSummaryStatusOpen:
		switch next {
		case BatchedPlanogramSummaryStatusReopened:
			return true
		}
		return false
	case BatchedPlanogramSummaryStatusInReview:
		switch next {
		case BatchedPlanogramSummaryStatusResolved:
			return true
		}
		return false
	case BatchedPlanogramSummaryStatusResolved:
		return next == BatchedPlanogramSummaryStatusReopened || next == BatchedPlanogramSummaryStatusArchived
	case BatchedPlanogramSummaryStatusReopened:
		switch next {
		case BatchedPlanogramSummaryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedPlanogramSummary) MoveTo(next BatchedPlanogramSummaryStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched planogram summary %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	b.Version += 1
	return nil
}

func (b *BatchedPlanogramSummary) Label() string {
	return fmt.Sprintf("%v %v", "batched planogram summary", b.Code)
}

func (b *BatchedPlanogramSummary) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedPlanogramSummary) ProjectedExposure() float64 {
	return math.Round((float64(b.Retries)+b.Minimum)*100) / 100
}

func (b *BatchedPlanogramSummary) Copy() *BatchedPlanogramSummary {
	return &BatchedPlanogramSummary{
		Code:         b.Code,
		Name:         b.Name,
		Quantity:     b.Quantity,
		Minimum:      b.Minimum,
		Title:        b.Title,
		OwnerID:      b.OwnerID,
		Retries:      b.Retries,
		Attributes:   b.Attributes,
		DiscountRate: b.DiscountRate,
		Version:      b.Version,
		ExpiresAt:    b.ExpiresAt,
		Status:       b.Status,
	}
}

func (b *BatchedPlanogramSummary) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedPlanogramSummary starts a batched planogram summary in status open.
func NewBatchedPlanogramSummary(code string, name string) *BatchedPlanogramSummary {
	return &BatchedPlanogramSummary{
		Code:         code,
		Name:         name,
		Quantity:     0,
		Minimum:      0.0,
		Title:        "",
		OwnerID:      "",
		Retries:      0,
		Attributes:   map[string]string{},
		DiscountRate: 0.0,
		Version:      0,
		ExpiresAt:    0,
		Status:       BatchedPlanogramSummaryStatusOpen,
	}
}

// BatchedPlanogramSummaryRule is a rule a batched planogram summary must pass. Check returns its problems, or
// none.
type BatchedPlanogramSummaryRule interface {
	Check(item *BatchedPlanogramSummary) []string
}

type BatchedPlanogramSummaryCodeLengthRule struct {
	MaxLength int
}

var _ BatchedPlanogramSummaryRule = (*BatchedPlanogramSummaryCodeLengthRule)(nil)

func (b *BatchedPlanogramSummaryCodeLengthRule) Check(item *BatchedPlanogramSummary) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedPlanogramSummaryRequiredNameRule struct {
	Message string
}

var _ BatchedPlanogramSummaryRule = (*BatchedPlanogramSummaryRequiredNameRule)(nil)

func (b *BatchedPlanogramSummaryRequiredNameRule) Check(item *BatchedPlanogramSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPlanogramSummaryOwnerIDLengthRule struct {
	MaxLength int
}

var _ BatchedPlanogramSummaryRule = (*BatchedPlanogramSummaryOwnerIDLengthRule)(nil)

func (b *BatchedPlanogramSummaryOwnerIDLengthRule) Check(item *BatchedPlanogramSummary) []string {
	size := len(item.OwnerID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedPlanogramSummaryValidator runs every rule of a batched planogram summary.
type BatchedPlanogramSummaryValidator struct {
	Rules []BatchedPlanogramSummaryRule
}

func (b *BatchedPlanogramSummaryValidator) Validate(item *BatchedPlanogramSummary) []string {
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

func (b *BatchedPlanogramSummaryValidator) RequireValid(item *BatchedPlanogramSummary) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedPlanogramSummaryValidator) ValidateAll(items []*BatchedPlanogramSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedPlanogramSummaryValidator() *BatchedPlanogramSummaryValidator {
	return &BatchedPlanogramSummaryValidator{
		Rules: []BatchedPlanogramSummaryRule{
			&BatchedPlanogramSummaryCodeLengthRule{MaxLength: 80},
			&BatchedPlanogramSummaryRequiredNameRule{Message: "batched planogram summary needs this field"},
			&BatchedPlanogramSummaryOwnerIDLengthRule{MaxLength: 80},
		},
	}
}

// BatchedPlanogramSummaryStore keeps batched planogram summaries by code.
type BatchedPlanogramSummaryStore interface {
	Find(code string) (*BatchedPlanogramSummary, bool)
	Save(item *BatchedPlanogramSummary)
	Remove(code string) bool
	List() []*BatchedPlanogramSummary
}

// MemoryBatchedPlanogramSummaryStore keeps records in memory, in the order they were first saved.
type MemoryBatchedPlanogramSummaryStore struct {
	Items map[string]*BatchedPlanogramSummary
	Order []string
}

var _ BatchedPlanogramSummaryStore = (*MemoryBatchedPlanogramSummaryStore)(nil)

func (m *MemoryBatchedPlanogramSummaryStore) Find(code string) (*BatchedPlanogramSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedPlanogramSummaryStore) Save(item *BatchedPlanogramSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedPlanogramSummaryStore) Remove(code string) bool {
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

func (m *MemoryBatchedPlanogramSummaryStore) List() []*BatchedPlanogramSummary {
	out := []*BatchedPlanogramSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedPlanogramSummaryStore() BatchedPlanogramSummaryStore {
	return &MemoryBatchedPlanogramSummaryStore{Items: map[string]*BatchedPlanogramSummary{}, Order: []string{}}
}

// CachedBatchedPlanogramSummaryStore serves reads from a short-lived cache in front of another store.
type CachedBatchedPlanogramSummaryStore struct {
	Inner  BatchedPlanogramSummaryStore
	Cache  *cache.TTLCache[*BatchedPlanogramSummary]
	Hits   int
	Misses int
}

var _ BatchedPlanogramSummaryStore = (*CachedBatchedPlanogramSummaryStore)(nil)

func (c *CachedBatchedPlanogramSummaryStore) Find(code string) (*BatchedPlanogramSummary, bool) {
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

func (c *CachedBatchedPlanogramSummaryStore) Save(item *BatchedPlanogramSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedPlanogramSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedPlanogramSummaryStore) List() []*BatchedPlanogramSummary {
	return c.Inner.List()
}

func NewCachedBatchedPlanogramSummaryStore(inner BatchedPlanogramSummaryStore, ttl int, clockValue clock.Clock) BatchedPlanogramSummaryStore {
	return &CachedBatchedPlanogramSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedPlanogramSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedPlanogramSummaryQuery selects batched planogram summaries. Empty fields match all.
type BatchedPlanogramSummaryQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (b *BatchedPlanogramSummaryQuery) Matches(item *BatchedPlanogramSummary) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.ExpiresAt < b.MinExpiresAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedPlanogramSummaryQuery) Apply(items []*BatchedPlanogramSummary) []*BatchedPlanogramSummary {
	matched := collections.Filter(items, func(candidate *BatchedPlanogramSummary) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedPlanogramSummaries(store BatchedPlanogramSummaryStore, query *BatchedPlanogramSummaryQuery) []*BatchedPlanogramSummary {
	return query.Apply(store.List())
}

// BatchedPlanogramSummaryView how screens and exports show a batched planogram summary.
type BatchedPlanogramSummaryView struct {
	Code             string
	NameText         string
	QuantityText     string
	Minimum          string
	TitleText        string
	OwnerIDText      string
	RetriesText      string
	DiscountRateText string
	Version          string
	ExpiresAt        string
	StatusLabel      string
}

func ToBatchedPlanogramSummaryView(item *BatchedPlanogramSummary) *BatchedPlanogramSummaryView {
	return &BatchedPlanogramSummaryView{
		Code:             item.Code,
		NameText:         item.Name,
		QuantityText:     strconv.Itoa(item.Quantity),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		TitleText:        text.Truncate(item.Title, 120),
		OwnerIDText:      text.Truncate(item.OwnerID, 80),
		RetriesText:      strconv.Itoa(item.Retries),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Version:          strconv.Itoa(item.Version),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedPlanogramSummaryViews(items []*BatchedPlanogramSummary) []*BatchedPlanogramSummaryView {
	views := []*BatchedPlanogramSummaryView{}
	for _, item := range items {
		views = append(views, ToBatchedPlanogramSummaryView(item))
	}
	return views
}

func SumBatchedPlanogramSummaryView(view *BatchedPlanogramSummaryView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedQuantity) + parsedMinimum + float64(parsedRetries), nil
}

// BatchedPlanogramSummaryCoordinator moves batched planogram summaries through their life cycle and keeps a
// journal of what it did.
type BatchedPlanogramSummaryCoordinator struct {
	Store     BatchedPlanogramSummaryStore
	Validator *BatchedPlanogramSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedPlanogramSummaryCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedPlanogramSummaryCoordinator) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched planogram summary %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedPlanogramSummaryStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BatchedPlanogramSummaryCoordinator) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched planogram summary %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedPlanogramSummaryStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BatchedPlanogramSummaryCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewBatchedPlanogramSummaryCoordinator(store BatchedPlanogramSummaryStore, clockValue clock.Clock) *BatchedPlanogramSummaryCoordinator {
	return &BatchedPlanogramSummaryCoordinator{
		Store:     store,
		Validator: DefaultBatchedPlanogramSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyBatchedPlanogramSummary names the band a batched planogram summary score falls in.
func ClassifyBatchedPlanogramSummary(score float64) string {
	if score < 7.2 {
		return "watch"
	}
	if score < 40.0 {
		return "ok"
	}
	if score < 96.5 {
		return "low"
	}
	return "high"
}

func BatchedPlanogramSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeBatchedPlanogramSummary runs the default retry policy against a probe that succeeds late.
func ProbeBatchedPlanogramSummary() int {
	policy := retry.DefaultPolicy("batched-planogram-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeBatchedPlanogramSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
