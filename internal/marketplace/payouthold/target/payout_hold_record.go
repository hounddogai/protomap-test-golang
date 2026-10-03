package target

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

// PayoutHoldRecordStatus where a payout hold record is in its life cycle.
type PayoutHoldRecordStatus string

const (
	PayoutHoldRecordStatusProposed  PayoutHoldRecordStatus = "proposed"
	PayoutHoldRecordStatusApproved  PayoutHoldRecordStatus = "approved"
	PayoutHoldRecordStatusRejected  PayoutHoldRecordStatus = "rejected"
	PayoutHoldRecordStatusWithdrawn PayoutHoldRecordStatus = "withdrawn"
)

// PayoutHoldRecord is the record of a payout hold record and its current status.
type PayoutHoldRecord struct {
	Code      string
	Name      string
	Category  string
	EndsAt    int
	Tags      []string
	BatchSize int
	Country   string
	Notes     string
	UpdatedAt int
	Reviewer  string
	Status    PayoutHoldRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldRecord) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldRecordStatusWithdrawn:
		return true
	}
	return false
}

func (p *PayoutHoldRecord) CanMoveTo(next PayoutHoldRecordStatus) bool {
	switch p.Status {
	case PayoutHoldRecordStatusProposed:
		switch next {
		case PayoutHoldRecordStatusApproved:
			return true
		}
		return false
	case PayoutHoldRecordStatusApproved:
		return next == PayoutHoldRecordStatusRejected || next == PayoutHoldRecordStatusWithdrawn
	case PayoutHoldRecordStatusRejected:
		switch next {
		case PayoutHoldRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldRecord) MoveTo(next PayoutHoldRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldRecord) Label() string {
	return fmt.Sprintf("%v %v", "payout hold record", p.Code)
}

func (p *PayoutHoldRecord) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldRecord) NetValue() float64 {
	return math.Round((float64(p.BatchSize)+float64(p.EndsAt))*100) / 100
}

func (p *PayoutHoldRecord) Copy() *PayoutHoldRecord {
	return &PayoutHoldRecord{
		Code:      p.Code,
		Name:      p.Name,
		Category:  p.Category,
		EndsAt:    p.EndsAt,
		Tags:      p.Tags,
		BatchSize: p.BatchSize,
		Country:   p.Country,
		Notes:     p.Notes,
		UpdatedAt: p.UpdatedAt,
		Reviewer:  p.Reviewer,
		Status:    p.Status,
	}
}

func (p *PayoutHoldRecord) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPayoutHoldRecord starts a payout hold record in status proposed.
func NewPayoutHoldRecord(code string, name string) *PayoutHoldRecord {
	return &PayoutHoldRecord{
		Code:      code,
		Name:      name,
		Category:  "",
		EndsAt:    0,
		Tags:      []string{},
		BatchSize: 0,
		Country:   "",
		Notes:     "",
		UpdatedAt: 0,
		Reviewer:  "",
		Status:    PayoutHoldRecordStatusProposed,
	}
}

// PayoutHoldRecordStore keeps payout hold records by code.
type PayoutHoldRecordStore interface {
	Find(code string) (*PayoutHoldRecord, bool)
	Save(item *PayoutHoldRecord)
	Remove(code string) bool
	List() []*PayoutHoldRecord
}

// MemoryPayoutHoldRecordStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldRecordStore struct {
	Items map[string]*PayoutHoldRecord
	Order []string
}

var _ PayoutHoldRecordStore = (*MemoryPayoutHoldRecordStore)(nil)

func (m *MemoryPayoutHoldRecordStore) Find(code string) (*PayoutHoldRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldRecordStore) Save(item *PayoutHoldRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldRecordStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldRecordStore) List() []*PayoutHoldRecord {
	out := []*PayoutHoldRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldRecordStore() PayoutHoldRecordStore {
	return &MemoryPayoutHoldRecordStore{Items: map[string]*PayoutHoldRecord{}, Order: []string{}}
}

// CachedPayoutHoldRecordStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldRecordStore struct {
	Inner  PayoutHoldRecordStore
	Cache  *cache.TTLCache[*PayoutHoldRecord]
	Hits   int
	Misses int
}

var _ PayoutHoldRecordStore = (*CachedPayoutHoldRecordStore)(nil)

func (c *CachedPayoutHoldRecordStore) Find(code string) (*PayoutHoldRecord, bool) {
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

func (c *CachedPayoutHoldRecordStore) Save(item *PayoutHoldRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldRecordStore) List() []*PayoutHoldRecord {
	return c.Inner.List()
}

func NewCachedPayoutHoldRecordStore(inner PayoutHoldRecordStore, ttl int, clockValue clock.Clock) PayoutHoldRecordStore {
	return &CachedPayoutHoldRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldRecordQuery selects payout hold records. Empty fields match all.
type PayoutHoldRecordQuery struct {
	Category  string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldRecordQuery) Matches(item *PayoutHoldRecord) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldRecordQuery) Apply(items []*PayoutHoldRecord) []*PayoutHoldRecord {
	matched := collections.Filter(items, func(candidate *PayoutHoldRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldRecords(store PayoutHoldRecordStore, query *PayoutHoldRecordQuery) []*PayoutHoldRecord {
	return query.Apply(store.List())
}

// PayoutHoldRecordAdjuster is one step of the payout hold record calculation.
type PayoutHoldRecordAdjuster interface {
	Describe() string
	Adjust(item *PayoutHoldRecord, value float64) float64
}

type RoundingPayoutHoldRecordAdjuster struct {
	Step float64
}

var _ PayoutHoldRecordAdjuster = (*RoundingPayoutHoldRecordAdjuster)(nil)

func (r *RoundingPayoutHoldRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldRecordAdjuster) Adjust(item *PayoutHoldRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryPayoutHoldRecordAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldRecordAdjuster = (*CategoryPayoutHoldRecordAdjuster)(nil)

func (c *CategoryPayoutHoldRecordAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryPayoutHoldRecordAdjuster) Adjust(item *PayoutHoldRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPayoutHoldRecordAdjuster struct {
	Minimum float64
}

var _ PayoutHoldRecordAdjuster = (*MinimumPayoutHoldRecordAdjuster)(nil)

func (m *MinimumPayoutHoldRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldRecordAdjuster) Adjust(item *PayoutHoldRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PayoutHoldRecordUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldRecordAdjuster = (*PayoutHoldRecordUpdatedAtOffsetAdjuster)(nil)

func (p *PayoutHoldRecordUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", p.Weight)
}

func (p *PayoutHoldRecordUpdatedAtOffsetAdjuster) Adjust(item *PayoutHoldRecord, value float64) float64 {
	return value + float64(item.UpdatedAt)*p.Weight
}

type CapPayoutHoldRecordAdjuster struct {
	Cap float64
}

var _ PayoutHoldRecordAdjuster = (*CapPayoutHoldRecordAdjuster)(nil)

func (c *CapPayoutHoldRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldRecordAdjuster) Adjust(item *PayoutHoldRecord, value float64) float64 {
	return min(value, c.Cap)
}

// PayoutHoldRecordEngine runs the payout hold record steps in order and keeps a trace of each.
type PayoutHoldRecordEngine struct {
	Steps   []PayoutHoldRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldRecordEngine) Run(item *PayoutHoldRecord) float64 {
	current := item.NetValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PayoutHoldRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldRecordEngine) EvaluateAll(items []*PayoutHoldRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPayoutHoldRecordEngine() *PayoutHoldRecordEngine {
	return &PayoutHoldRecordEngine{
		Steps: []PayoutHoldRecordAdjuster{
			&RoundingPayoutHoldRecordAdjuster{Step: 0.5},
			&CategoryPayoutHoldRecordAdjuster{Factors: map[string]float64{"central": 1.08, "south": 0.91}},
			&MinimumPayoutHoldRecordAdjuster{Minimum: 9.8},
			&PayoutHoldRecordUpdatedAtOffsetAdjuster{Weight: 1.73},
			&CapPayoutHoldRecordAdjuster{Cap: 34054.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 88800.2,
	}
}

// PayoutHoldRecordReport totals of payout hold records by category.
type PayoutHoldRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldRecordReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldRecordReport(title string, items []*PayoutHoldRecord, clockValue clock.Clock) *PayoutHoldRecordReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldRecord) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PayoutHoldRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func PayoutHoldRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func PayoutHoldRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
