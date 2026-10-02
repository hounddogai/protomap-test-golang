// Package recorditem holds the batched cash drawer record records of storeops's cash drawer work, and the
// rules, stores, and calculations around them.
package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedCashDrawerRecordStatus where a batched cash drawer record is in its life cycle.
type BatchedCashDrawerRecordStatus string

const (
	BatchedCashDrawerRecordStatusRequested BatchedCashDrawerRecordStatus = "requested"
	BatchedCashDrawerRecordStatusGranted   BatchedCashDrawerRecordStatus = "granted"
	BatchedCashDrawerRecordStatusRevoked   BatchedCashDrawerRecordStatus = "revoked"
	BatchedCashDrawerRecordStatusExpired   BatchedCashDrawerRecordStatus = "expired"
)

// BatchedCashDrawerRecord is a batched cash drawer record as the cash drawer team keeps it.
type BatchedCashDrawerRecord struct {
	Code      string
	Name      string
	PromoCode string
	Threshold float64
	Amount    float64
	Tags      []string
	BatchSize int
	Score     float64
	Approved  bool
	Title     string
	GraceDays int
	Status    BatchedCashDrawerRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedCashDrawerRecord) IsTerminal() bool {
	switch b.Status {
	case BatchedCashDrawerRecordStatusExpired:
		return true
	}
	return false
}

func (b *BatchedCashDrawerRecord) CanMoveTo(next BatchedCashDrawerRecordStatus) bool {
	switch b.Status {
	case BatchedCashDrawerRecordStatusRequested:
		switch next {
		case BatchedCashDrawerRecordStatusExpired:
			return true
		}
		return false
	case BatchedCashDrawerRecordStatusGranted:
		switch next {
		case BatchedCashDrawerRecordStatusRevoked:
			return true
		}
		return false
	case BatchedCashDrawerRecordStatusRevoked:
		switch next {
		case BatchedCashDrawerRecordStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedCashDrawerRecord) MoveTo(next BatchedCashDrawerRecordStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched cash drawer record %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedCashDrawerRecord) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Name)
}

func (b *BatchedCashDrawerRecord) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedCashDrawerRecord) NetVolume() float64 {
	return math.Round((b.Threshold-float64(b.BatchSize))*100) / 100
}

func (b *BatchedCashDrawerRecord) Copy() *BatchedCashDrawerRecord {
	return &BatchedCashDrawerRecord{
		Code:      b.Code,
		Name:      b.Name,
		PromoCode: b.PromoCode,
		Threshold: b.Threshold,
		Amount:    b.Amount,
		Tags:      b.Tags,
		BatchSize: b.BatchSize,
		Score:     b.Score,
		Approved:  b.Approved,
		Title:     b.Title,
		GraceDays: b.GraceDays,
		Status:    b.Status,
	}
}

func (b *BatchedCashDrawerRecord) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedCashDrawerRecord starts a batched cash drawer record in status requested.
func NewBatchedCashDrawerRecord(code string, name string) *BatchedCashDrawerRecord {
	return &BatchedCashDrawerRecord{
		Code:      code,
		Name:      name,
		PromoCode: "",
		Threshold: 0.0,
		Amount:    0.0,
		Tags:      []string{},
		BatchSize: 0,
		Score:     0.0,
		Approved:  false,
		Title:     "",
		GraceDays: 0,
		Status:    BatchedCashDrawerRecordStatusRequested,
	}
}

// BatchedCashDrawerRecordRule is a rule a batched cash drawer record must pass. Check returns its problems,
// or none.
type BatchedCashDrawerRecordRule interface {
	Check(item *BatchedCashDrawerRecord) []string
}

type BatchedCashDrawerRecordTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ BatchedCashDrawerRecordRule = (*BatchedCashDrawerRecordTagsLimitRule)(nil)

func (b *BatchedCashDrawerRecordTagsLimitRule) Check(item *BatchedCashDrawerRecord) []string {
	problems := []string{}
	if len(item.Tags) > b.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), b.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(b.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type BatchedCashDrawerRecordCodePrefixRule struct {
	Prefix string
}

var _ BatchedCashDrawerRecordRule = (*BatchedCashDrawerRecordCodePrefixRule)(nil)

func (b *BatchedCashDrawerRecordCodePrefixRule) Check(item *BatchedCashDrawerRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedCashDrawerRecordRequiredTitleRule struct {
	Message string
}

var _ BatchedCashDrawerRecordRule = (*BatchedCashDrawerRecordRequiredTitleRule)(nil)

func (b *BatchedCashDrawerRecordRequiredTitleRule) Check(item *BatchedCashDrawerRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedCashDrawerRecordApprovedGuardRule struct {
	Limit float64
}

var _ BatchedCashDrawerRecordRule = (*BatchedCashDrawerRecordApprovedGuardRule)(nil)

func (b *BatchedCashDrawerRecordApprovedGuardRule) Check(item *BatchedCashDrawerRecord) []string {
	if item.Approved && item.Threshold > b.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while approved", item.Threshold, b.Limit)}
	}
	return []string{}
}

type BatchedCashDrawerRecordRequiredCodeRule struct {
	Message string
}

var _ BatchedCashDrawerRecordRule = (*BatchedCashDrawerRecordRequiredCodeRule)(nil)

func (b *BatchedCashDrawerRecordRequiredCodeRule) Check(item *BatchedCashDrawerRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedCashDrawerRecordValidator runs every rule of a batched cash drawer record.
type BatchedCashDrawerRecordValidator struct {
	Rules []BatchedCashDrawerRecordRule
}

func (b *BatchedCashDrawerRecordValidator) Validate(item *BatchedCashDrawerRecord) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedCashDrawerRecordValidator) RequireValid(item *BatchedCashDrawerRecord) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedCashDrawerRecordValidator) ValidateAll(items []*BatchedCashDrawerRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedCashDrawerRecordValidator() *BatchedCashDrawerRecordValidator {
	return &BatchedCashDrawerRecordValidator{
		Rules: []BatchedCashDrawerRecordRule{
			&BatchedCashDrawerRecordTagsLimitRule{MaxCount: 32, Banned: []string{"lenient"}},
			&BatchedCashDrawerRecordCodePrefixRule{Prefix: "OPS"},
			&BatchedCashDrawerRecordRequiredTitleRule{Message: "batched cash drawer record needs this field"},
			&BatchedCashDrawerRecordApprovedGuardRule{Limit: 0.2},
			&BatchedCashDrawerRecordRequiredCodeRule{Message: "batched cash drawer record needs this field"},
		},
	}
}

// BatchedCashDrawerRecordStore keeps batched cash drawer records by code.
type BatchedCashDrawerRecordStore interface {
	Find(code string) (*BatchedCashDrawerRecord, bool)
	Save(item *BatchedCashDrawerRecord)
	Remove(code string) bool
	List() []*BatchedCashDrawerRecord
}

// MemoryBatchedCashDrawerRecordStore keeps records in memory, in the order they were first saved.
type MemoryBatchedCashDrawerRecordStore struct {
	Items map[string]*BatchedCashDrawerRecord
	Order []string
}

var _ BatchedCashDrawerRecordStore = (*MemoryBatchedCashDrawerRecordStore)(nil)

func (m *MemoryBatchedCashDrawerRecordStore) Find(code string) (*BatchedCashDrawerRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedCashDrawerRecordStore) Save(item *BatchedCashDrawerRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedCashDrawerRecordStore) Remove(code string) bool {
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

func (m *MemoryBatchedCashDrawerRecordStore) List() []*BatchedCashDrawerRecord {
	out := []*BatchedCashDrawerRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedCashDrawerRecordStore() BatchedCashDrawerRecordStore {
	return &MemoryBatchedCashDrawerRecordStore{Items: map[string]*BatchedCashDrawerRecord{}, Order: []string{}}
}

// CachedBatchedCashDrawerRecordStore serves reads from a short-lived cache in front of another store.
type CachedBatchedCashDrawerRecordStore struct {
	Inner  BatchedCashDrawerRecordStore
	Cache  *cache.TTLCache[*BatchedCashDrawerRecord]
	Hits   int
	Misses int
}

var _ BatchedCashDrawerRecordStore = (*CachedBatchedCashDrawerRecordStore)(nil)

func (c *CachedBatchedCashDrawerRecordStore) Find(code string) (*BatchedCashDrawerRecord, bool) {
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

func (c *CachedBatchedCashDrawerRecordStore) Save(item *BatchedCashDrawerRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedCashDrawerRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedCashDrawerRecordStore) List() []*BatchedCashDrawerRecord {
	return c.Inner.List()
}

func NewCachedBatchedCashDrawerRecordStore(inner BatchedCashDrawerRecordStore, ttl int, clockValue clock.Clock) BatchedCashDrawerRecordStore {
	return &CachedBatchedCashDrawerRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedCashDrawerRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedCashDrawerRecordQuery selects batched cash drawer records. Empty fields match all.
type BatchedCashDrawerRecordQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (b *BatchedCashDrawerRecordQuery) Matches(item *BatchedCashDrawerRecord) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Score < b.MinScore {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedCashDrawerRecordQuery) Apply(items []*BatchedCashDrawerRecord) []*BatchedCashDrawerRecord {
	matched := collections.Filter(items, func(candidate *BatchedCashDrawerRecord) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedCashDrawerRecords(store BatchedCashDrawerRecordStore, query *BatchedCashDrawerRecordQuery) []*BatchedCashDrawerRecord {
	return query.Apply(store.List())
}

// BatchedCashDrawerRecordView how screens and exports show a batched cash drawer record.
type BatchedCashDrawerRecordView struct {
	CodeText      string
	Name          string
	PromoCode     string
	ThresholdText string
	Amount        string
	BatchSize     string
	ScoreText     string
	Approved      string
	Title         string
	GraceDaysText string
	StatusLabel   string
}

func ToBatchedCashDrawerRecordView(item *BatchedCashDrawerRecord) *BatchedCashDrawerRecordView {
	return &BatchedCashDrawerRecordView{
		CodeText:      text.Truncate(item.Code, 120),
		Name:          item.Name,
		PromoCode:     item.PromoCode,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		BatchSize:     strconv.Itoa(item.BatchSize),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Title:         item.Title,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedCashDrawerRecordViews(items []*BatchedCashDrawerRecord) []*BatchedCashDrawerRecordView {
	views := []*BatchedCashDrawerRecordView{}
	for _, item := range items {
		views = append(views, ToBatchedCashDrawerRecordView(item))
	}
	return views
}

func SumBatchedCashDrawerRecordView(view *BatchedCashDrawerRecordView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedThreshold + parsedAmount + float64(parsedBatchSize), nil
}

// BatchedCashDrawerRecordDesk moves batched cash drawer records through their life cycle and keeps a journal
// of what it did.
type BatchedCashDrawerRecordDesk struct {
	Store     BatchedCashDrawerRecordStore
	Validator *BatchedCashDrawerRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedCashDrawerRecordDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedCashDrawerRecordDesk) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched cash drawer record %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedCashDrawerRecordStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (b *BatchedCashDrawerRecordDesk) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched cash drawer record %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedCashDrawerRecordStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (b *BatchedCashDrawerRecordDesk) ReviewStale(cutoff int) int {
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

func NewBatchedCashDrawerRecordDesk(store BatchedCashDrawerRecordStore, clockValue clock.Clock) *BatchedCashDrawerRecordDesk {
	return &BatchedCashDrawerRecordDesk{
		Store:     store,
		Validator: DefaultBatchedCashDrawerRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func BatchedCashDrawerRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyBatchedCashDrawerRecord names the band a batched cash drawer record score falls in.
func ClassifyBatchedCashDrawerRecord(score float64) string {
	if score < 6.4 {
		return "high"
	}
	if score < 72.6 {
		return "critical"
	}
	return "elevated"
}
