// Package allocationledger holds the tiered allocation ledger records of replenishment's allocation work, and
// the rules, stores, and calculations around them.
package allocationledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredAllocationLedgerStatus where a tiered allocation ledger is in its life cycle.
type TieredAllocationLedgerStatus string

const (
	TieredAllocationLedgerStatusDraft     TieredAllocationLedgerStatus = "draft"
	TieredAllocationLedgerStatusPending   TieredAllocationLedgerStatus = "pending"
	TieredAllocationLedgerStatusActive    TieredAllocationLedgerStatus = "active"
	TieredAllocationLedgerStatusSuspended TieredAllocationLedgerStatus = "suspended"
	TieredAllocationLedgerStatusClosed    TieredAllocationLedgerStatus = "closed"
)

// TieredAllocationLedger is a tiered allocation ledger. Its code is unique within a tenant.
type TieredAllocationLedger struct {
	Code    string
	Name    string
	Phone   string
	Brand   string
	Maximum float64
	Ceiling float64
	Status  TieredAllocationLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tal *TieredAllocationLedger) IsTerminal() bool {
	switch tal.Status {
	case TieredAllocationLedgerStatusClosed:
		return true
	}
	return false
}

func (tal *TieredAllocationLedger) CanMoveTo(next TieredAllocationLedgerStatus) bool {
	switch tal.Status {
	case TieredAllocationLedgerStatusDraft:
		return next == TieredAllocationLedgerStatusPending || next == TieredAllocationLedgerStatusClosed
	case TieredAllocationLedgerStatusPending:
		switch next {
		case TieredAllocationLedgerStatusActive:
			return true
		}
		return false
	case TieredAllocationLedgerStatusActive:
		return next == TieredAllocationLedgerStatusSuspended || next == TieredAllocationLedgerStatusClosed
	case TieredAllocationLedgerStatusSuspended:
		return next == TieredAllocationLedgerStatusClosed
	}
	return false
}

func (tal *TieredAllocationLedger) MoveTo(next TieredAllocationLedgerStatus) error {
	if !tal.CanMoveTo(next) {
		return fmt.Errorf("tiered allocation ledger %v cannot move from %v to %v", tal.Code, tal.Status, next)
	}
	tal.Status = next
	return nil
}

func (tal *TieredAllocationLedger) Label() string {
	return fmt.Sprintf("%v %v", "tiered allocation ledger", tal.Code)
}

func (tal *TieredAllocationLedger) NetExposure() float64 {
	return math.Round((tal.Maximum-tal.Ceiling)*100) / 100
}

func (tal *TieredAllocationLedger) Copy() *TieredAllocationLedger {
	return &TieredAllocationLedger{
		Code:    tal.Code,
		Name:    tal.Name,
		Phone:   tal.Phone,
		Brand:   tal.Brand,
		Maximum: tal.Maximum,
		Ceiling: tal.Ceiling,
		Status:  tal.Status,
	}
}

func (tal *TieredAllocationLedger) GroupKey() string {
	return text.Normalize(tal.Name)
}

// NewTieredAllocationLedger starts a tiered allocation ledger in status draft.
func NewTieredAllocationLedger(code string, name string) *TieredAllocationLedger {
	return &TieredAllocationLedger{
		Code:    code,
		Name:    name,
		Phone:   "",
		Brand:   "",
		Maximum: 0.0,
		Ceiling: 0.0,
		Status:  TieredAllocationLedgerStatusDraft,
	}
}

// TieredAllocationLedgerStore keeps tiered allocation ledgers by code.
type TieredAllocationLedgerStore interface {
	Find(code string) (*TieredAllocationLedger, bool)
	Save(item *TieredAllocationLedger)
	Remove(code string) bool
	List() []*TieredAllocationLedger
}

// MemoryTieredAllocationLedgerStore keeps records in memory, in the order they were first saved.
type MemoryTieredAllocationLedgerStore struct {
	Items map[string]*TieredAllocationLedger
	Order []string
}

var _ TieredAllocationLedgerStore = (*MemoryTieredAllocationLedgerStore)(nil)

func (m *MemoryTieredAllocationLedgerStore) Find(code string) (*TieredAllocationLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredAllocationLedgerStore) Save(item *TieredAllocationLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredAllocationLedgerStore) Remove(code string) bool {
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

func (m *MemoryTieredAllocationLedgerStore) List() []*TieredAllocationLedger {
	out := []*TieredAllocationLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredAllocationLedgerStore() TieredAllocationLedgerStore {
	return &MemoryTieredAllocationLedgerStore{Items: map[string]*TieredAllocationLedger{}, Order: []string{}}
}

// CachedTieredAllocationLedgerStore serves reads from a short-lived cache in front of another store.
type CachedTieredAllocationLedgerStore struct {
	Inner  TieredAllocationLedgerStore
	Cache  *cache.TTLCache[*TieredAllocationLedger]
	Hits   int
	Misses int
}

var _ TieredAllocationLedgerStore = (*CachedTieredAllocationLedgerStore)(nil)

func (c *CachedTieredAllocationLedgerStore) Find(code string) (*TieredAllocationLedger, bool) {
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

func (c *CachedTieredAllocationLedgerStore) Save(item *TieredAllocationLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredAllocationLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredAllocationLedgerStore) List() []*TieredAllocationLedger {
	return c.Inner.List()
}

func NewCachedTieredAllocationLedgerStore(inner TieredAllocationLedgerStore, ttl int, clockValue clock.Clock) TieredAllocationLedgerStore {
	return &CachedTieredAllocationLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredAllocationLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredAllocationLedgerQuery selects tiered allocation ledgers. Empty fields match all.
type TieredAllocationLedgerQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (talq *TieredAllocationLedgerQuery) Matches(item *TieredAllocationLedger) bool {
	if talq.Name != "" && text.Normalize(item.Name) != text.Normalize(talq.Name) {
		return false
	}
	if item.Ceiling < talq.MinCeiling {
		return false
	}
	if len(talq.Statuses) > 0 && !slices.Contains(talq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (talq *TieredAllocationLedgerQuery) Apply(items []*TieredAllocationLedger) []*TieredAllocationLedger {
	matched := collections.Filter(items, func(candidate *TieredAllocationLedger) bool { return talq.Matches(candidate) })
	if talq.Limit > 0 && len(matched) > talq.Limit {
		return collections.Take(matched, talq.Limit)
	}
	return matched
}

func FindTieredAllocationLedgers(store TieredAllocationLedgerStore, query *TieredAllocationLedgerQuery) []*TieredAllocationLedger {
	return query.Apply(store.List())
}

// TieredAllocationLedgerStep is one step of the tiered allocation ledger calculation.
type TieredAllocationLedgerStep interface {
	Describe() string
	Adjust(item *TieredAllocationLedger, value float64) float64
}

type CapTieredAllocationLedgerAdjuster struct {
	Cap float64
}

var _ TieredAllocationLedgerStep = (*CapTieredAllocationLedgerAdjuster)(nil)

func (c *CapTieredAllocationLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredAllocationLedgerAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAllocationLedgerCeilingOffsetAdjuster struct {
	Weight float64
}

var _ TieredAllocationLedgerStep = (*TieredAllocationLedgerCeilingOffsetAdjuster)(nil)

func (talcoa *TieredAllocationLedgerCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", talcoa.Weight)
}

func (talcoa *TieredAllocationLedgerCeilingOffsetAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	return value + item.Ceiling*talcoa.Weight
}

type NameTieredAllocationLedgerAdjuster struct {
	Factors map[string]float64
}

var _ TieredAllocationLedgerStep = (*NameTieredAllocationLedgerAdjuster)(nil)

func (n *NameTieredAllocationLedgerAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredAllocationLedgerAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTieredAllocationLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredAllocationLedgerStep = (*FlaggedTieredAllocationLedgerAdjuster)(nil)

func (f *FlaggedTieredAllocationLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredAllocationLedgerAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredTieredAllocationLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredAllocationLedgerStep = (*TieredTieredAllocationLedgerAdjuster)(nil)

func (ttala *TieredTieredAllocationLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttala.Bounds))
}

func (ttala *TieredTieredAllocationLedgerAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	for index := range len(ttala.Bounds) {
		if value <= ttala.Bounds[index] && index < len(ttala.Rates) {
			return value * ttala.Rates[index]
		}
	}
	return value
}

type PercentTieredAllocationLedgerAdjuster struct {
	Percent float64
}

var _ TieredAllocationLedgerStep = (*PercentTieredAllocationLedgerAdjuster)(nil)

func (p *PercentTieredAllocationLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredAllocationLedgerAdjuster) Adjust(item *TieredAllocationLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredAllocationLedgerEngine runs the tiered allocation ledger steps in order and keeps a trace of each.
type TieredAllocationLedgerEngine struct {
	Steps   []TieredAllocationLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tale *TieredAllocationLedgerEngine) Compute(item *TieredAllocationLedger) float64 {
	current := item.NetExposure()
	tale.Trace = []string{}
	for index := range len(tale.Steps) {
		step := tale.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tale.Trace = append(tale.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tale.Floor {
		return tale.Floor
	}
	if current > tale.Ceiling {
		return tale.Ceiling
	}
	return current
}

func (tale *TieredAllocationLedgerEngine) Explain() string {
	return strings.Join(tale.Trace, "\n")
}

func (tale *TieredAllocationLedgerEngine) EvaluateAll(items []*TieredAllocationLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tale.Compute(item)
	}
	return results
}

func DefaultTieredAllocationLedgerEngine(flagsValue *flags.Registry) *TieredAllocationLedgerEngine {
	return &TieredAllocationLedgerEngine{
		Steps: []TieredAllocationLedgerStep{
			&CapTieredAllocationLedgerAdjuster{Cap: 1137.0},
			&TieredAllocationLedgerCeilingOffsetAdjuster{Weight: 0.63},
			&NameTieredAllocationLedgerAdjuster{Factors: map[string]float64{"west": 0.89}},
			&FlaggedTieredAllocationLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-allocation-ledger-capped",
				Percent: 7.1,
			},
			&TieredTieredAllocationLedgerAdjuster{
				Bounds: []float64{1453.0, 7984.0, 8278.0, 9808.0},
				Rates:  []float64{1.07, 1.12, 0.84, 0.88},
			},
			&PercentTieredAllocationLedgerAdjuster{Percent: -16.2},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 17593.2,
	}
}

// TieredAllocationLedgerView how screens and exports show a tiered allocation ledger.
type TieredAllocationLedgerView struct {
	Code        string
	Name        string
	Phone       string
	Brand       string
	Maximum     string
	Ceiling     string
	StatusLabel string
}

func ToTieredAllocationLedgerView(item *TieredAllocationLedger) *TieredAllocationLedgerView {
	return &TieredAllocationLedgerView{
		Code:        item.Code,
		Name:        item.Name,
		Phone:       text.Truncate(item.Phone, 80),
		Brand:       item.Brand,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredAllocationLedgerViews(items []*TieredAllocationLedger) []*TieredAllocationLedgerView {
	views := []*TieredAllocationLedgerView{}
	for _, item := range items {
		views = append(views, ToTieredAllocationLedgerView(item))
	}
	return views
}

func SumTieredAllocationLedgerView(view *TieredAllocationLedgerView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedMaximum + parsedCeiling, nil
}

func TieredAllocationLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeTieredAllocationLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
