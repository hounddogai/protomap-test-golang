// Package ledger holds the fee ledger records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeLedgerStatus where a fee ledger is in its life cycle.
type FeeLedgerStatus string

const (
	FeeLedgerStatusCreated   FeeLedgerStatus = "created"
	FeeLedgerStatusValidated FeeLedgerStatus = "validated"
	FeeLedgerStatusPublished FeeLedgerStatus = "published"
	FeeLedgerStatusRetired   FeeLedgerStatus = "retired"
)

// FeeLedger is a fee ledger. Its code is unique within a tenant.
type FeeLedger struct {
	Code     string
	Name     string
	Archived bool
	Timezone string
	OwnerID  string
	Score    float64
	Status   FeeLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeLedger) IsTerminal() bool {
	switch f.Status {
	case FeeLedgerStatusRetired:
		return true
	}
	return false
}

func (f *FeeLedger) CanMoveTo(next FeeLedgerStatus) bool {
	switch f.Status {
	case FeeLedgerStatusCreated:
		switch next {
		case FeeLedgerStatusValidated:
			return true
		}
		return false
	case FeeLedgerStatusValidated:
		return next == FeeLedgerStatusPublished || next == FeeLedgerStatusRetired
	case FeeLedgerStatusPublished:
		switch next {
		case FeeLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FeeLedger) MoveTo(next FeeLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeLedger) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FeeLedger) MeasuredValue() float64 {
	return f.Score
}

func (f *FeeLedger) Copy() *FeeLedger {
	return &FeeLedger{
		Code:     f.Code,
		Name:     f.Name,
		Archived: f.Archived,
		Timezone: f.Timezone,
		OwnerID:  f.OwnerID,
		Score:    f.Score,
		Status:   f.Status,
	}
}

func (f *FeeLedger) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFeeLedger starts a fee ledger in status created.
func NewFeeLedger(code string, name string) *FeeLedger {
	return &FeeLedger{
		Code:     code,
		Name:     name,
		Archived: false,
		Timezone: "",
		OwnerID:  "",
		Score:    0.0,
		Status:   FeeLedgerStatusCreated,
	}
}

// FeeLedgerStore keeps fee ledgers by code.
type FeeLedgerStore interface {
	Find(code string) (*FeeLedger, bool)
	Save(item *FeeLedger)
	Remove(code string) bool
	List() []*FeeLedger
}

// MemoryFeeLedgerStore keeps records in memory, in the order they were first saved.
type MemoryFeeLedgerStore struct {
	Items map[string]*FeeLedger
	Order []string
}

var _ FeeLedgerStore = (*MemoryFeeLedgerStore)(nil)

func (m *MemoryFeeLedgerStore) Find(code string) (*FeeLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeLedgerStore) Save(item *FeeLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeLedgerStore) Remove(code string) bool {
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

func (m *MemoryFeeLedgerStore) List() []*FeeLedger {
	out := []*FeeLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeLedgerStore() FeeLedgerStore {
	return &MemoryFeeLedgerStore{Items: map[string]*FeeLedger{}, Order: []string{}}
}

// CachedFeeLedgerStore serves reads from a short-lived cache in front of another store.
type CachedFeeLedgerStore struct {
	Inner  FeeLedgerStore
	Cache  *cache.TTLCache[*FeeLedger]
	Hits   int
	Misses int
}

var _ FeeLedgerStore = (*CachedFeeLedgerStore)(nil)

func (c *CachedFeeLedgerStore) Find(code string) (*FeeLedger, bool) {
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

func (c *CachedFeeLedgerStore) Save(item *FeeLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeLedgerStore) List() []*FeeLedger {
	return c.Inner.List()
}

func NewCachedFeeLedgerStore(inner FeeLedgerStore, ttl int, clockValue clock.Clock) FeeLedgerStore {
	return &CachedFeeLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeLedgerQuery selects fee ledgers. Empty fields match all.
type FeeLedgerQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (f *FeeLedgerQuery) Matches(item *FeeLedger) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Score < f.MinScore {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeLedgerQuery) Apply(items []*FeeLedger) []*FeeLedger {
	matched := collections.Filter(items, func(candidate *FeeLedger) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeLedgers(store FeeLedgerStore, query *FeeLedgerQuery) []*FeeLedger {
	return query.Apply(store.List())
}

// FeeLedgerStep is one step of the fee ledger calculation.
type FeeLedgerStep interface {
	Describe() string
	Adjust(item *FeeLedger, value float64) float64
}

type CapFeeLedgerAdjuster struct {
	Cap float64
}

var _ FeeLedgerStep = (*CapFeeLedgerAdjuster)(nil)

func (c *CapFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeLedgerAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFeeLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeLedgerStep = (*FlaggedFeeLedgerAdjuster)(nil)

func (f *FlaggedFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeLedgerAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameFeeLedgerAdjuster struct {
	Factors map[string]float64
}

var _ FeeLedgerStep = (*NameFeeLedgerAdjuster)(nil)

func (n *NameFeeLedgerAdjuster) Describe() string {
	return "by name"
}

func (n *NameFeeLedgerAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFeeLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeLedgerStep = (*TieredFeeLedgerAdjuster)(nil)

func (tfla *TieredFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfla.Bounds))
}

func (tfla *TieredFeeLedgerAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	for index := range len(tfla.Bounds) {
		if value <= tfla.Bounds[index] && index < len(tfla.Rates) {
			return value * tfla.Rates[index]
		}
	}
	return value
}

type MinimumFeeLedgerAdjuster struct {
	Minimum float64
}

var _ FeeLedgerStep = (*MinimumFeeLedgerAdjuster)(nil)

func (m *MinimumFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeLedgerAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FeeLedgerScoreOffsetAdjuster struct {
	Weight float64
}

var _ FeeLedgerStep = (*FeeLedgerScoreOffsetAdjuster)(nil)

func (f *FeeLedgerScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", f.Weight)
}

func (f *FeeLedgerScoreOffsetAdjuster) Adjust(item *FeeLedger, value float64) float64 {
	return value + item.Score*f.Weight
}

// FeeLedgerEngine runs the fee ledger steps in order and keeps a trace of each.
type FeeLedgerEngine struct {
	Steps   []FeeLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeLedgerEngine) Price(item *FeeLedger) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeLedgerEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeLedgerEngine) EvaluateAll(items []*FeeLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeLedgerEngine(flagsValue *flags.Registry) *FeeLedgerEngine {
	return &FeeLedgerEngine{
		Steps: []FeeLedgerStep{
			&CapFeeLedgerAdjuster{Cap: 34436.0},
			&FlaggedFeeLedgerAdjuster{Flags: flagsValue, Flag: "fee-ledger-manual", Percent: 9.4},
			&NameFeeLedgerAdjuster{Factors: map[string]float64{"west": 1.24}},
			&TieredFeeLedgerAdjuster{
				Bounds: []float64{3230.0, 4468.0, 9920.0},
				Rates:  []float64{1.12, 0.98, 0.95},
			},
			&MinimumFeeLedgerAdjuster{Minimum: 21.9},
			&FeeLedgerScoreOffsetAdjuster{Weight: 1.75},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 32048.6,
	}
}

// FeeLedgerView how screens and exports show a fee ledger.
type FeeLedgerView struct {
	Code         string
	Name         string
	Archived     string
	TimezoneText string
	OwnerID      string
	Score        string
	StatusLabel  string
}

func ToFeeLedgerView(item *FeeLedger) *FeeLedgerView {
	return &FeeLedgerView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		Archived:     fmt.Sprintf("%v", item.Archived),
		TimezoneText: item.Timezone,
		OwnerID:      text.Truncate(item.OwnerID, 64),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeLedgerViews(items []*FeeLedger) []*FeeLedgerView {
	views := []*FeeLedgerView{}
	for _, item := range items {
		views = append(views, ToFeeLedgerView(item))
	}
	return views
}

func SumFeeLedgerView(view *FeeLedgerView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func MergeFeeLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFeeLedgerCode puts a fee ledger code in its canonical FL- form.
func NormalizeFeeLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FL-") {
		return clean
	}
	return fmt.Sprintf("FL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FeeLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
