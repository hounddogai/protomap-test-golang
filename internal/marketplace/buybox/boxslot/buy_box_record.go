package boxslot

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

// BuyBoxRecordStatus where a buy box record is in its life cycle.
type BuyBoxRecordStatus string

const (
	BuyBoxRecordStatusIdle     BuyBoxRecordStatus = "idle"
	BuyBoxRecordStatusWarming  BuyBoxRecordStatus = "warming"
	BuyBoxRecordStatusReady    BuyBoxRecordStatus = "ready"
	BuyBoxRecordStatusDraining BuyBoxRecordStatus = "draining"
	BuyBoxRecordStatusStopped  BuyBoxRecordStatus = "stopped"
)

// BuyBoxRecord is a buy box record as the buy box team keeps it.
type BuyBoxRecord struct {
	Code      string
	Name      string
	Tags      []string
	Segment   string
	EndsAt    int
	OwnerID   string
	GraceDays int
	Amount    float64
	Ceiling   float64
	Status    BuyBoxRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxRecord) IsTerminal() bool {
	switch b.Status {
	case BuyBoxRecordStatusStopped:
		return true
	}
	return false
}

func (b *BuyBoxRecord) CanMoveTo(next BuyBoxRecordStatus) bool {
	switch b.Status {
	case BuyBoxRecordStatusIdle:
		return next == BuyBoxRecordStatusReady || next == BuyBoxRecordStatusStopped
	case BuyBoxRecordStatusWarming:
		switch next {
		case BuyBoxRecordStatusReady, BuyBoxRecordStatusStopped:
			return true
		}
		return false
	case BuyBoxRecordStatusReady:
		return next == BuyBoxRecordStatusDraining || next == BuyBoxRecordStatusStopped
	case BuyBoxRecordStatusDraining:
		switch next {
		case BuyBoxRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxRecord) MoveTo(next BuyBoxRecordStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box record %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxRecord) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Name)
}

func (b *BuyBoxRecord) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BuyBoxRecord) NetVolume() float64 {
	return math.Round(float64(b.EndsAt)*b.Ceiling*100) / 100
}

func (b *BuyBoxRecord) Copy() *BuyBoxRecord {
	return &BuyBoxRecord{
		Code:      b.Code,
		Name:      b.Name,
		Tags:      b.Tags,
		Segment:   b.Segment,
		EndsAt:    b.EndsAt,
		OwnerID:   b.OwnerID,
		GraceDays: b.GraceDays,
		Amount:    b.Amount,
		Ceiling:   b.Ceiling,
		Status:    b.Status,
	}
}

func (b *BuyBoxRecord) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBuyBoxRecord starts a buy box record in status idle.
func NewBuyBoxRecord(code string, name string) *BuyBoxRecord {
	return &BuyBoxRecord{
		Code:      code,
		Name:      name,
		Tags:      []string{},
		Segment:   "",
		EndsAt:    0,
		OwnerID:   "",
		GraceDays: 0,
		Amount:    0.0,
		Ceiling:   0.0,
		Status:    BuyBoxRecordStatusIdle,
	}
}

// BuyBoxRecordRule is a rule a buy box record must pass. Check returns its problems, or none.
type BuyBoxRecordRule interface {
	Check(item *BuyBoxRecord) []string
}

type BuyBoxRecordRequiredCodeRule struct {
	Message string
}

var _ BuyBoxRecordRule = (*BuyBoxRecordRequiredCodeRule)(nil)

func (b *BuyBoxRecordRequiredCodeRule) Check(item *BuyBoxRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxRecordRequiredSegmentRule struct {
	Message string
}

var _ BuyBoxRecordRule = (*BuyBoxRecordRequiredSegmentRule)(nil)

func (b *BuyBoxRecordRequiredSegmentRule) Check(item *BuyBoxRecord) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxRecordOwnerIDLengthRule struct {
	MaxLength int
}

var _ BuyBoxRecordRule = (*BuyBoxRecordOwnerIDLengthRule)(nil)

func (b *BuyBoxRecordOwnerIDLengthRule) Check(item *BuyBoxRecord) []string {
	size := len(item.OwnerID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxRecordAmountRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxRecordRule = (*BuyBoxRecordAmountRangeRule)(nil)

func (b *BuyBoxRecordAmountRangeRule) Check(item *BuyBoxRecord) []string {
	value := item.Amount
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, b.Max))
	}
	return problems
}

// BuyBoxRecordValidator runs every rule of a buy box record.
type BuyBoxRecordValidator struct {
	Rules []BuyBoxRecordRule
}

func (b *BuyBoxRecordValidator) Validate(item *BuyBoxRecord) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxRecordValidator) RequireValid(item *BuyBoxRecord) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxRecordValidator) ValidateAll(items []*BuyBoxRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxRecordValidator() *BuyBoxRecordValidator {
	return &BuyBoxRecordValidator{
		Rules: []BuyBoxRecordRule{
			&BuyBoxRecordRequiredCodeRule{Message: "buy box record needs a value"},
			&BuyBoxRecordRequiredSegmentRule{Message: "buy box record needs this field"},
			&BuyBoxRecordOwnerIDLengthRule{MaxLength: 255},
			&BuyBoxRecordAmountRangeRule{Min: 4.8, Max: 822.6},
		},
	}
}

// BuyBoxRecordStore keeps buy box records by code.
type BuyBoxRecordStore interface {
	Find(code string) (*BuyBoxRecord, bool)
	Save(item *BuyBoxRecord)
	Remove(code string) bool
	List() []*BuyBoxRecord
}

// MemoryBuyBoxRecordStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxRecordStore struct {
	Items map[string]*BuyBoxRecord
	Order []string
}

var _ BuyBoxRecordStore = (*MemoryBuyBoxRecordStore)(nil)

func (m *MemoryBuyBoxRecordStore) Find(code string) (*BuyBoxRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxRecordStore) Save(item *BuyBoxRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxRecordStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxRecordStore) List() []*BuyBoxRecord {
	out := []*BuyBoxRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxRecordStore() BuyBoxRecordStore {
	return &MemoryBuyBoxRecordStore{Items: map[string]*BuyBoxRecord{}, Order: []string{}}
}

// CachedBuyBoxRecordStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxRecordStore struct {
	Inner  BuyBoxRecordStore
	Cache  *cache.TTLCache[*BuyBoxRecord]
	Hits   int
	Misses int
}

var _ BuyBoxRecordStore = (*CachedBuyBoxRecordStore)(nil)

func (c *CachedBuyBoxRecordStore) Find(code string) (*BuyBoxRecord, bool) {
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

func (c *CachedBuyBoxRecordStore) Save(item *BuyBoxRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxRecordStore) List() []*BuyBoxRecord {
	return c.Inner.List()
}

func NewCachedBuyBoxRecordStore(inner BuyBoxRecordStore, ttl int, clockValue clock.Clock) BuyBoxRecordStore {
	return &CachedBuyBoxRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxRecordQuery selects buy box records. Empty fields match all.
type BuyBoxRecordQuery struct {
	Segment    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (b *BuyBoxRecordQuery) Matches(item *BuyBoxRecord) bool {
	if b.Segment != "" && text.Normalize(item.Segment) != text.Normalize(b.Segment) {
		return false
	}
	if item.Ceiling < b.MinCeiling {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxRecordQuery) Apply(items []*BuyBoxRecord) []*BuyBoxRecord {
	matched := collections.Filter(items, func(candidate *BuyBoxRecord) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxRecords(store BuyBoxRecordStore, query *BuyBoxRecordQuery) []*BuyBoxRecord {
	return query.Apply(store.List())
}

// BuyBoxRecordAdjuster is one step of the buy box record calculation.
type BuyBoxRecordAdjuster interface {
	Describe() string
	Adjust(item *BuyBoxRecord, value float64) float64
}

type SegmentBuyBoxRecordAdjuster struct {
	Factors map[string]float64
}

var _ BuyBoxRecordAdjuster = (*SegmentBuyBoxRecordAdjuster)(nil)

func (s *SegmentBuyBoxRecordAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentBuyBoxRecordAdjuster) Adjust(item *BuyBoxRecord, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumBuyBoxRecordAdjuster struct {
	Minimum float64
}

var _ BuyBoxRecordAdjuster = (*MinimumBuyBoxRecordAdjuster)(nil)

func (m *MinimumBuyBoxRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxRecordAdjuster) Adjust(item *BuyBoxRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBuyBoxRecordAdjuster struct {
	Percent float64
}

var _ BuyBoxRecordAdjuster = (*PercentBuyBoxRecordAdjuster)(nil)

func (p *PercentBuyBoxRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBuyBoxRecordAdjuster) Adjust(item *BuyBoxRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBuyBoxRecordAdjuster struct {
	Step float64
}

var _ BuyBoxRecordAdjuster = (*RoundingBuyBoxRecordAdjuster)(nil)

func (r *RoundingBuyBoxRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxRecordAdjuster) Adjust(item *BuyBoxRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type BuyBoxRecordAmountOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxRecordAdjuster = (*BuyBoxRecordAmountOffsetAdjuster)(nil)

func (b *BuyBoxRecordAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", b.Weight)
}

func (b *BuyBoxRecordAmountOffsetAdjuster) Adjust(item *BuyBoxRecord, value float64) float64 {
	return value + item.Amount*b.Weight
}

// BuyBoxRecordEngine runs the buy box record steps in order and keeps a trace of each.
type BuyBoxRecordEngine struct {
	Steps   []BuyBoxRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxRecordEngine) Evaluate(item *BuyBoxRecord) float64 {
	current := item.NetVolume()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxRecordEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxRecordEngine) EvaluateAll(items []*BuyBoxRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBuyBoxRecordEngine() *BuyBoxRecordEngine {
	return &BuyBoxRecordEngine{
		Steps: []BuyBoxRecordAdjuster{
			&SegmentBuyBoxRecordAdjuster{Factors: map[string]float64{"online": 1.04}},
			&MinimumBuyBoxRecordAdjuster{Minimum: 36.5},
			&PercentBuyBoxRecordAdjuster{Percent: -8.5},
			&RoundingBuyBoxRecordAdjuster{Step: 0.25},
			&BuyBoxRecordAmountOffsetAdjuster{Weight: 0.95},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 84972.2,
	}
}

// BuyBoxRecordView how screens and exports show a buy box record.
type BuyBoxRecordView struct {
	Code          string
	Name          string
	Segment       string
	EndsAt        string
	OwnerIDText   string
	GraceDaysText string
	Amount        string
	CeilingText   string
	StatusLabel   string
}

func ToBuyBoxRecordView(item *BuyBoxRecord) *BuyBoxRecordView {
	return &BuyBoxRecordView{
		Code:          item.Code,
		Name:          item.Name,
		Segment:       text.Truncate(item.Segment, 40),
		EndsAt:        strconv.Itoa(item.EndsAt),
		OwnerIDText:   text.Truncate(item.OwnerID, 40),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxRecordViews(items []*BuyBoxRecord) []*BuyBoxRecordView {
	views := []*BuyBoxRecordView{}
	for _, item := range items {
		views = append(views, ToBuyBoxRecordView(item))
	}
	return views
}

func SumBuyBoxRecordView(view *BuyBoxRecordView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedGraceDays) + parsedAmount, nil
}

// BuyBoxRecordBudgetFit counts how many amounts fit in a budget of 59538.0, in order.
func BuyBoxRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59538.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeBuyBoxRecord runs the default retry policy against a probe that succeeds late.
func ProbeBuyBoxRecord() int {
	policy := retry.DefaultPolicy("buy-box-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BuyBoxRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
