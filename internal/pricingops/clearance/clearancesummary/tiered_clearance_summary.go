// Package clearancesummary holds the tiered clearance summary records of pricingops's clearance work, and the
// rules, stores, and calculations around them.
package clearancesummary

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

// TieredClearanceSummaryStatus where a tiered clearance summary is in its life cycle.
type TieredClearanceSummaryStatus string

const (
	TieredClearanceSummaryStatusDraft     TieredClearanceSummaryStatus = "draft"
	TieredClearanceSummaryStatusPending   TieredClearanceSummaryStatus = "pending"
	TieredClearanceSummaryStatusActive    TieredClearanceSummaryStatus = "active"
	TieredClearanceSummaryStatusSuspended TieredClearanceSummaryStatus = "suspended"
	TieredClearanceSummaryStatusClosed    TieredClearanceSummaryStatus = "closed"
)

// TieredClearanceSummary is a tiered clearance summary as the clearance team keeps it.
type TieredClearanceSummary struct {
	Code        string
	Name        string
	Description string
	CreatedAt   int
	Tags        []string
	Priority    int
	Discount    float64
	Segment     string
	ShelfCode   string
	Aisle       string
	Status      TieredClearanceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcs *TieredClearanceSummary) IsTerminal() bool {
	switch tcs.Status {
	case TieredClearanceSummaryStatusClosed:
		return true
	}
	return false
}

func (tcs *TieredClearanceSummary) CanMoveTo(next TieredClearanceSummaryStatus) bool {
	switch tcs.Status {
	case TieredClearanceSummaryStatusDraft:
		return next == TieredClearanceSummaryStatusPending || next == TieredClearanceSummaryStatusActive
	case TieredClearanceSummaryStatusPending:
		switch next {
		case TieredClearanceSummaryStatusActive, TieredClearanceSummaryStatusClosed:
			return true
		}
		return false
	case TieredClearanceSummaryStatusActive:
		return next == TieredClearanceSummaryStatusSuspended
	case TieredClearanceSummaryStatusSuspended:
		return next == TieredClearanceSummaryStatusClosed
	}
	return false
}

func (tcs *TieredClearanceSummary) MoveTo(next TieredClearanceSummaryStatus) error {
	if !tcs.CanMoveTo(next) {
		return fmt.Errorf("tiered clearance summary %v cannot move from %v to %v", tcs.Code, tcs.Status, next)
	}
	tcs.Status = next
	tcs.CreatedAt = int(time.Now().Unix())
	return nil
}

func (tcs *TieredClearanceSummary) Label() string {
	return fmt.Sprintf("%v %v", "tiered clearance summary", tcs.Code)
}

func (tcs *TieredClearanceSummary) HasTag(tag string) bool {
	for _, candidate := range tcs.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (tcs *TieredClearanceSummary) NetValue() float64 {
	return math.Round(tcs.Discount*float64(tcs.CreatedAt)*100) / 100
}

func (tcs *TieredClearanceSummary) Copy() *TieredClearanceSummary {
	return &TieredClearanceSummary{
		Code:        tcs.Code,
		Name:        tcs.Name,
		Description: tcs.Description,
		CreatedAt:   tcs.CreatedAt,
		Tags:        tcs.Tags,
		Priority:    tcs.Priority,
		Discount:    tcs.Discount,
		Segment:     tcs.Segment,
		ShelfCode:   tcs.ShelfCode,
		Aisle:       tcs.Aisle,
		Status:      tcs.Status,
	}
}

func (tcs *TieredClearanceSummary) GroupKey() string {
	return text.Normalize(tcs.Segment)
}

// NewTieredClearanceSummary starts a tiered clearance summary in status draft.
func NewTieredClearanceSummary(code string, name string) *TieredClearanceSummary {
	return &TieredClearanceSummary{
		Code:        code,
		Name:        name,
		Description: "",
		CreatedAt:   0,
		Tags:        []string{},
		Priority:    0,
		Discount:    0.0,
		Segment:     "",
		ShelfCode:   "",
		Aisle:       "",
		Status:      TieredClearanceSummaryStatusDraft,
	}
}

// TieredClearanceSummaryRule is a rule a tiered clearance summary must pass. Check returns its problems, or
// none.
type TieredClearanceSummaryRule interface {
	Check(item *TieredClearanceSummary) []string
}

type TieredClearanceSummaryRequiredNameRule struct {
	Message string
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryRequiredNameRule)(nil)

func (tcsrnr *TieredClearanceSummaryRequiredNameRule) Check(item *TieredClearanceSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tcsrnr.Message}
	}
	return []string{}
}

type TieredClearanceSummaryCodeLengthRule struct {
	MaxLength int
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryCodeLengthRule)(nil)

func (tcsclr *TieredClearanceSummaryCodeLengthRule) Check(item *TieredClearanceSummary) []string {
	size := len(item.Code)
	if size > tcsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tcsclr.MaxLength)}
	}
	return []string{}
}

type TieredClearanceSummaryCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryCreatedAtRangeRule)(nil)

func (tcscarr *TieredClearanceSummaryCreatedAtRangeRule) Check(item *TieredClearanceSummary) []string {
	value := item.CreatedAt
	if value < tcscarr.Min || value > tcscarr.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, tcscarr.Min, tcscarr.Max)}
	}
	return []string{}
}

type TieredClearanceSummaryRequiredDescriptionRule struct {
	Message string
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryRequiredDescriptionRule)(nil)

func (tcsrdr *TieredClearanceSummaryRequiredDescriptionRule) Check(item *TieredClearanceSummary) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{tcsrdr.Message}
	}
	return []string{}
}

type TieredClearanceSummaryRequiredCodeRule struct {
	Message string
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryRequiredCodeRule)(nil)

func (tcsrcr *TieredClearanceSummaryRequiredCodeRule) Check(item *TieredClearanceSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcsrcr.Message}
	}
	return []string{}
}

type TieredClearanceSummaryRequiredSegmentRule struct {
	Message string
}

var _ TieredClearanceSummaryRule = (*TieredClearanceSummaryRequiredSegmentRule)(nil)

func (tcsrsr *TieredClearanceSummaryRequiredSegmentRule) Check(item *TieredClearanceSummary) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{tcsrsr.Message}
	}
	return []string{}
}

// TieredClearanceSummaryValidator runs every rule of a tiered clearance summary.
type TieredClearanceSummaryValidator struct {
	Rules []TieredClearanceSummaryRule
}

func (tcsv *TieredClearanceSummaryValidator) Validate(item *TieredClearanceSummary) []string {
	problems := []string{}
	for _, rule := range tcsv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcsv *TieredClearanceSummaryValidator) RequireValid(item *TieredClearanceSummary) error {
	problems := tcsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcsv *TieredClearanceSummaryValidator) ValidateAll(items []*TieredClearanceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredClearanceSummaryValidator() *TieredClearanceSummaryValidator {
	return &TieredClearanceSummaryValidator{
		Rules: []TieredClearanceSummaryRule{
			&TieredClearanceSummaryRequiredNameRule{Message: "tiered clearance summary needs this field"},
			&TieredClearanceSummaryCodeLengthRule{MaxLength: 32},
			&TieredClearanceSummaryCreatedAtRangeRule{Min: 64, Max: 80},
			&TieredClearanceSummaryRequiredDescriptionRule{Message: "tiered clearance summary needs a value"},
			&TieredClearanceSummaryRequiredCodeRule{Message: "tiered clearance summary needs an entry"},
			&TieredClearanceSummaryRequiredSegmentRule{Message: "tiered clearance summary needs a value"},
		},
	}
}

// TieredClearanceSummaryStore keeps tiered clearance summaries by code.
type TieredClearanceSummaryStore interface {
	Find(code string) (*TieredClearanceSummary, bool)
	Save(item *TieredClearanceSummary)
	Remove(code string) bool
	List() []*TieredClearanceSummary
}

// MemoryTieredClearanceSummaryStore keeps records in memory, in the order they were first saved.
type MemoryTieredClearanceSummaryStore struct {
	Items map[string]*TieredClearanceSummary
	Order []string
}

var _ TieredClearanceSummaryStore = (*MemoryTieredClearanceSummaryStore)(nil)

func (m *MemoryTieredClearanceSummaryStore) Find(code string) (*TieredClearanceSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredClearanceSummaryStore) Save(item *TieredClearanceSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredClearanceSummaryStore) Remove(code string) bool {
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

func (m *MemoryTieredClearanceSummaryStore) List() []*TieredClearanceSummary {
	out := []*TieredClearanceSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredClearanceSummaryStore() TieredClearanceSummaryStore {
	return &MemoryTieredClearanceSummaryStore{Items: map[string]*TieredClearanceSummary{}, Order: []string{}}
}

// CachedTieredClearanceSummaryStore serves reads from a short-lived cache in front of another store.
type CachedTieredClearanceSummaryStore struct {
	Inner  TieredClearanceSummaryStore
	Cache  *cache.TTLCache[*TieredClearanceSummary]
	Hits   int
	Misses int
}

var _ TieredClearanceSummaryStore = (*CachedTieredClearanceSummaryStore)(nil)

func (c *CachedTieredClearanceSummaryStore) Find(code string) (*TieredClearanceSummary, bool) {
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

func (c *CachedTieredClearanceSummaryStore) Save(item *TieredClearanceSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredClearanceSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredClearanceSummaryStore) List() []*TieredClearanceSummary {
	return c.Inner.List()
}

func NewCachedTieredClearanceSummaryStore(inner TieredClearanceSummaryStore, ttl int, clockValue clock.Clock) TieredClearanceSummaryStore {
	return &CachedTieredClearanceSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredClearanceSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredClearanceSummaryQuery selects tiered clearance summaries. Empty fields match all.
type TieredClearanceSummaryQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (tcsq *TieredClearanceSummaryQuery) Matches(item *TieredClearanceSummary) bool {
	if tcsq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(tcsq.Segment) {
		return false
	}
	if item.Discount < tcsq.MinDiscount {
		return false
	}
	if len(tcsq.Statuses) > 0 && !slices.Contains(tcsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcsq *TieredClearanceSummaryQuery) Apply(items []*TieredClearanceSummary) []*TieredClearanceSummary {
	matched := collections.Filter(items, func(candidate *TieredClearanceSummary) bool { return tcsq.Matches(candidate) })
	if tcsq.Limit > 0 && len(matched) > tcsq.Limit {
		return collections.Take(matched, tcsq.Limit)
	}
	return matched
}

func FindTieredClearanceSummaries(store TieredClearanceSummaryStore, query *TieredClearanceSummaryQuery) []*TieredClearanceSummary {
	return query.Apply(store.List())
}

// TieredClearanceSummaryReport totals of tiered clearance summaries by segment.
type TieredClearanceSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcsr *TieredClearanceSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcsr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcsr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcsr *TieredClearanceSummaryReport) Render() string {
	tableValue := table.NewTable(tcsr.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcsr.Totals)) {
		total := tcsr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcsr.Totals)) {
		total := tcsr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcsr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredClearanceSummaryReport(title string, items []*TieredClearanceSummary, clockValue clock.Clock) *TieredClearanceSummaryReport {
	groups := collections.GroupBy(items, func(entry *TieredClearanceSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredClearanceSummary) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredClearanceSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredClearanceSummaryBudgetFit counts how many amounts fit in a budget of 55980.0, in order.
func TieredClearanceSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55980.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TieredClearanceSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeTieredClearanceSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
