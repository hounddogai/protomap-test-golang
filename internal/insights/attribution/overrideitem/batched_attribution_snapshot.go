package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedAttributionSnapshotStatus where a batched attribution snapshot is in its life cycle.
type BatchedAttributionSnapshotStatus string

const (
	BatchedAttributionSnapshotStatusProposed  BatchedAttributionSnapshotStatus = "proposed"
	BatchedAttributionSnapshotStatusApproved  BatchedAttributionSnapshotStatus = "approved"
	BatchedAttributionSnapshotStatusRejected  BatchedAttributionSnapshotStatus = "rejected"
	BatchedAttributionSnapshotStatusWithdrawn BatchedAttributionSnapshotStatus = "withdrawn"
)

// BatchedAttributionSnapshot is one batched attribution snapshot, with what the planners need to act on it.
type BatchedAttributionSnapshot struct {
	Code         string
	Label        string
	Segment      string
	Channel      string
	Name         string
	Attempts     int
	UpdatedAt    int
	WindowDays   int
	Limit        int
	Brand        string
	DiscountRate float64
	Status       BatchedAttributionSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAttributionSnapshot) IsTerminal() bool {
	switch b.Status {
	case BatchedAttributionSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (b *BatchedAttributionSnapshot) CanMoveTo(next BatchedAttributionSnapshotStatus) bool {
	switch b.Status {
	case BatchedAttributionSnapshotStatusProposed:
		return next == BatchedAttributionSnapshotStatusWithdrawn
	case BatchedAttributionSnapshotStatusApproved:
		switch next {
		case BatchedAttributionSnapshotStatusRejected:
			return true
		}
		return false
	case BatchedAttributionSnapshotStatusRejected:
		return next == BatchedAttributionSnapshotStatusWithdrawn
	}
	return false
}

func (b *BatchedAttributionSnapshot) MoveTo(next BatchedAttributionSnapshotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched attribution snapshot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedAttributionSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BatchedAttributionSnapshot) EffectiveExposure() float64 {
	return math.Round((float64(b.WindowDays)+float64(b.Attempts))*100) / 100
}

func (b *BatchedAttributionSnapshot) Copy() *BatchedAttributionSnapshot {
	return &BatchedAttributionSnapshot{
		Code:         b.Code,
		Label:        b.Label,
		Segment:      b.Segment,
		Channel:      b.Channel,
		Name:         b.Name,
		Attempts:     b.Attempts,
		UpdatedAt:    b.UpdatedAt,
		WindowDays:   b.WindowDays,
		Limit:        b.Limit,
		Brand:        b.Brand,
		DiscountRate: b.DiscountRate,
		Status:       b.Status,
	}
}

func (b *BatchedAttributionSnapshot) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBatchedAttributionSnapshot starts a batched attribution snapshot in status proposed.
func NewBatchedAttributionSnapshot(code string, label string) *BatchedAttributionSnapshot {
	return &BatchedAttributionSnapshot{
		Code:         code,
		Label:        label,
		Segment:      "",
		Channel:      "",
		Name:         "",
		Attempts:     0,
		UpdatedAt:    0,
		WindowDays:   0,
		Limit:        0,
		Brand:        "",
		DiscountRate: 0.0,
		Status:       BatchedAttributionSnapshotStatusProposed,
	}
}

// BatchedAttributionSnapshotRule is a rule a batched attribution snapshot must pass. Check returns its
// problems, or none.
type BatchedAttributionSnapshotRule interface {
	Check(item *BatchedAttributionSnapshot) []string
}

type BatchedAttributionSnapshotRequiredChannelRule struct {
	Message string
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotRequiredChannelRule)(nil)

func (b *BatchedAttributionSnapshotRequiredChannelRule) Check(item *BatchedAttributionSnapshot) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedAttributionSnapshotRequiredCodeRule struct {
	Message string
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotRequiredCodeRule)(nil)

func (b *BatchedAttributionSnapshotRequiredCodeRule) Check(item *BatchedAttributionSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedAttributionSnapshotCodePrefixRule struct {
	Prefix string
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotCodePrefixRule)(nil)

func (b *BatchedAttributionSnapshotCodePrefixRule) Check(item *BatchedAttributionSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedAttributionSnapshotAllowedSegmentRule struct {
	Allowed []string
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotAllowedSegmentRule)(nil)

func (b *BatchedAttributionSnapshotAllowedSegmentRule) Check(item *BatchedAttributionSnapshot) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is duplicated", item.Segment)}
	}
	return []string{}
}

type BatchedAttributionSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotCodeLengthRule)(nil)

func (b *BatchedAttributionSnapshotCodeLengthRule) Check(item *BatchedAttributionSnapshot) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedAttributionSnapshotAttemptsRangeRule struct {
	Min int
	Max int
}

var _ BatchedAttributionSnapshotRule = (*BatchedAttributionSnapshotAttemptsRangeRule)(nil)

func (b *BatchedAttributionSnapshotAttemptsRangeRule) Check(item *BatchedAttributionSnapshot) []string {
	value := item.Attempts
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BatchedAttributionSnapshotValidator runs every rule of a batched attribution snapshot.
type BatchedAttributionSnapshotValidator struct {
	Rules []BatchedAttributionSnapshotRule
}

func (b *BatchedAttributionSnapshotValidator) Validate(item *BatchedAttributionSnapshot) []string {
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

func (b *BatchedAttributionSnapshotValidator) RequireValid(item *BatchedAttributionSnapshot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedAttributionSnapshotValidator) ValidateAll(items []*BatchedAttributionSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedAttributionSnapshotValidator() *BatchedAttributionSnapshotValidator {
	return &BatchedAttributionSnapshotValidator{
		Rules: []BatchedAttributionSnapshotRule{
			&BatchedAttributionSnapshotRequiredChannelRule{
				Message: "batched attribution snapshot needs an entry",
			},
			&BatchedAttributionSnapshotRequiredCodeRule{Message: "batched attribution snapshot needs an entry"},
			&BatchedAttributionSnapshotCodePrefixRule{Prefix: "OPS"},
			&BatchedAttributionSnapshotAllowedSegmentRule{Allowed: []string{"regional", "legacy", "rolling"}},
			&BatchedAttributionSnapshotCodeLengthRule{MaxLength: 3600},
			&BatchedAttributionSnapshotAttemptsRangeRule{Min: 255, Max: 86400},
		},
	}
}

// BatchedAttributionSnapshotStore keeps batched attribution snapshots by code.
type BatchedAttributionSnapshotStore interface {
	Find(code string) (*BatchedAttributionSnapshot, bool)
	Save(item *BatchedAttributionSnapshot)
	Remove(code string) bool
	List() []*BatchedAttributionSnapshot
}

// MemoryBatchedAttributionSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryBatchedAttributionSnapshotStore struct {
	Items map[string]*BatchedAttributionSnapshot
	Order []string
}

var _ BatchedAttributionSnapshotStore = (*MemoryBatchedAttributionSnapshotStore)(nil)

func (m *MemoryBatchedAttributionSnapshotStore) Find(code string) (*BatchedAttributionSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedAttributionSnapshotStore) Save(item *BatchedAttributionSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedAttributionSnapshotStore) Remove(code string) bool {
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

func (m *MemoryBatchedAttributionSnapshotStore) List() []*BatchedAttributionSnapshot {
	out := []*BatchedAttributionSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedAttributionSnapshotStore() BatchedAttributionSnapshotStore {
	return &MemoryBatchedAttributionSnapshotStore{
		Items: map[string]*BatchedAttributionSnapshot{},
		Order: []string{},
	}
}

// CachedBatchedAttributionSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedBatchedAttributionSnapshotStore struct {
	Inner  BatchedAttributionSnapshotStore
	Cache  *cache.TTLCache[*BatchedAttributionSnapshot]
	Hits   int
	Misses int
}

var _ BatchedAttributionSnapshotStore = (*CachedBatchedAttributionSnapshotStore)(nil)

func (c *CachedBatchedAttributionSnapshotStore) Find(code string) (*BatchedAttributionSnapshot, bool) {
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

func (c *CachedBatchedAttributionSnapshotStore) Save(item *BatchedAttributionSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedAttributionSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedAttributionSnapshotStore) List() []*BatchedAttributionSnapshot {
	return c.Inner.List()
}

func NewCachedBatchedAttributionSnapshotStore(inner BatchedAttributionSnapshotStore, ttl int, clockValue clock.Clock) BatchedAttributionSnapshotStore {
	return &CachedBatchedAttributionSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedAttributionSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedAttributionSnapshotQuery selects batched attribution snapshots. Empty fields match all.
type BatchedAttributionSnapshotQuery struct {
	Segment       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (b *BatchedAttributionSnapshotQuery) Matches(item *BatchedAttributionSnapshot) bool {
	if b.Segment != "" && text.Normalize(item.Segment) != text.Normalize(b.Segment) {
		return false
	}
	if item.WindowDays < b.MinWindowDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedAttributionSnapshotQuery) Apply(items []*BatchedAttributionSnapshot) []*BatchedAttributionSnapshot {
	matched := collections.Filter(items, func(candidate *BatchedAttributionSnapshot) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedAttributionSnapshots(store BatchedAttributionSnapshotStore, query *BatchedAttributionSnapshotQuery) []*BatchedAttributionSnapshot {
	return query.Apply(store.List())
}

// BatchedAttributionSnapshotFactor is one step of the batched attribution snapshot calculation.
type BatchedAttributionSnapshotFactor interface {
	Describe() string
	Adjust(item *BatchedAttributionSnapshot, value float64) float64
}

type SegmentBatchedAttributionSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ BatchedAttributionSnapshotFactor = (*SegmentBatchedAttributionSnapshotAdjuster)(nil)

func (s *SegmentBatchedAttributionSnapshotAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentBatchedAttributionSnapshotAdjuster) Adjust(item *BatchedAttributionSnapshot, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedBatchedAttributionSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedAttributionSnapshotFactor = (*FlaggedBatchedAttributionSnapshotAdjuster)(nil)

func (f *FlaggedBatchedAttributionSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedAttributionSnapshotAdjuster) Adjust(item *BatchedAttributionSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingBatchedAttributionSnapshotAdjuster struct {
	Step float64
}

var _ BatchedAttributionSnapshotFactor = (*RoundingBatchedAttributionSnapshotAdjuster)(nil)

func (r *RoundingBatchedAttributionSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedAttributionSnapshotAdjuster) Adjust(item *BatchedAttributionSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBatchedAttributionSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedAttributionSnapshotFactor = (*TieredBatchedAttributionSnapshotAdjuster)(nil)

func (tbasa *TieredBatchedAttributionSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbasa.Bounds))
}

func (tbasa *TieredBatchedAttributionSnapshotAdjuster) Adjust(item *BatchedAttributionSnapshot, value float64) float64 {
	for index := range len(tbasa.Bounds) {
		if value <= tbasa.Bounds[index] && index < len(tbasa.Rates) {
			return value * tbasa.Rates[index]
		}
	}
	return value
}

// BatchedAttributionSnapshotEngine runs the batched attribution snapshot steps in order and keeps a trace of
// each.
type BatchedAttributionSnapshotEngine struct {
	Steps   []BatchedAttributionSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedAttributionSnapshotEngine) Compute(item *BatchedAttributionSnapshot) float64 {
	current := item.EffectiveExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedAttributionSnapshotEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedAttributionSnapshotEngine) EvaluateAll(items []*BatchedAttributionSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedAttributionSnapshotEngine(flagsValue *flags.Registry) *BatchedAttributionSnapshotEngine {
	return &BatchedAttributionSnapshotEngine{
		Steps: []BatchedAttributionSnapshotFactor{
			&SegmentBatchedAttributionSnapshotAdjuster{
				Factors: map[string]float64{"online": 1.07, "north": 1.06, "south": 1.08},
			},
			&FlaggedBatchedAttributionSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-attribution-snapshot-primary",
				Percent: 3.5,
			},
			&RoundingBatchedAttributionSnapshotAdjuster{Step: 5.0},
			&TieredBatchedAttributionSnapshotAdjuster{
				Bounds: []float64{1691.0, 8818.0},
				Rates:  []float64{1.08, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 38000.5,
	}
}

// BatchedAttributionSnapshotView how screens and exports show a batched attribution snapshot.
type BatchedAttributionSnapshotView struct {
	Code          string
	Label         string
	SegmentText   string
	Channel       string
	NameText      string
	Attempts      string
	UpdatedAtText string
	WindowDays    string
	LimitText     string
	BrandText     string
	DiscountRate  string
	StatusLabel   string
}

func ToBatchedAttributionSnapshotView(item *BatchedAttributionSnapshot) *BatchedAttributionSnapshotView {
	return &BatchedAttributionSnapshotView{
		Code:          item.Code,
		Label:         item.Label,
		SegmentText:   item.Segment,
		Channel:       item.Channel,
		NameText:      item.Name,
		Attempts:      strconv.Itoa(item.Attempts),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		LimitText:     strconv.Itoa(item.Limit),
		BrandText:     item.Brand,
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedAttributionSnapshotViews(items []*BatchedAttributionSnapshot) []*BatchedAttributionSnapshotView {
	views := []*BatchedAttributionSnapshotView{}
	for _, item := range items {
		views = append(views, ToBatchedAttributionSnapshotView(item))
	}
	return views
}

func SumBatchedAttributionSnapshotView(view *BatchedAttributionSnapshotView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedUpdatedAt) + float64(parsedWindowDays), nil
}

// BatchedAttributionSnapshotCoordinator moves batched attribution snapshots through their life cycle and
// keeps a journal of what it did.
type BatchedAttributionSnapshotCoordinator struct {
	Store     BatchedAttributionSnapshotStore
	Validator *BatchedAttributionSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedAttributionSnapshotEngine
}

func (b *BatchedAttributionSnapshotCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedAttributionSnapshotCoordinator) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched attribution snapshot %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedAttributionSnapshotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (b *BatchedAttributionSnapshotCoordinator) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched attribution snapshot %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedAttributionSnapshotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (b *BatchedAttributionSnapshotCoordinator) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched attribution snapshot %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedAttributionSnapshotCoordinator) Audit(cutoff int) int {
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

func NewBatchedAttributionSnapshotCoordinator(store BatchedAttributionSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedAttributionSnapshotCoordinator {
	return &BatchedAttributionSnapshotCoordinator{
		Store:     store,
		Validator: DefaultBatchedAttributionSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedAttributionSnapshotEngine(flagsValue),
	}
}

func BatchedAttributionSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// BatchedAttributionSnapshotBudgetFit counts how many amounts fit in a budget of 24896.0, in order.
func BatchedAttributionSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 24896.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedAttributionSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
