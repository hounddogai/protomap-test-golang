package reservation

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferEntryStatus where a transfer entry is in its life cycle.
type TransferEntryStatus string

const (
	TransferEntryStatusProposed  TransferEntryStatus = "proposed"
	TransferEntryStatusApproved  TransferEntryStatus = "approved"
	TransferEntryStatusRejected  TransferEntryStatus = "rejected"
	TransferEntryStatusWithdrawn TransferEntryStatus = "withdrawn"
)

// TransferEntry is a transfer entry. Its code is unique within a tenant.
type TransferEntry struct {
	Code     string
	Title    string
	Checksum string
	PackSize int
	SKU      string
	Reviewer string
	Status   TransferEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (te *TransferEntry) IsTerminal() bool {
	switch te.Status {
	case TransferEntryStatusWithdrawn:
		return true
	}
	return false
}

func (te *TransferEntry) CanMoveTo(next TransferEntryStatus) bool {
	switch te.Status {
	case TransferEntryStatusProposed:
		switch next {
		case TransferEntryStatusApproved, TransferEntryStatusRejected:
			return true
		}
		return false
	case TransferEntryStatusApproved:
		switch next {
		case TransferEntryStatusRejected:
			return true
		}
		return false
	case TransferEntryStatusRejected:
		switch next {
		case TransferEntryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (te *TransferEntry) MoveTo(next TransferEntryStatus) error {
	if !te.CanMoveTo(next) {
		return fmt.Errorf("transfer entry %v cannot move from %v to %v", te.Code, te.Status, next)
	}
	te.Status = next
	return nil
}

func (te *TransferEntry) Label() string {
	return fmt.Sprintf("%v (%v)", te.Code, te.Title)
}

func (te *TransferEntry) MeasuredValue() float64 {
	return float64(te.PackSize)
}

func (te *TransferEntry) Copy() *TransferEntry {
	return &TransferEntry{
		Code:     te.Code,
		Title:    te.Title,
		Checksum: te.Checksum,
		PackSize: te.PackSize,
		SKU:      te.SKU,
		Reviewer: te.Reviewer,
		Status:   te.Status,
	}
}

func (te *TransferEntry) GroupKey() string {
	return text.Normalize(te.Title)
}

// NewTransferEntry starts a transfer entry in status proposed.
func NewTransferEntry(code string, title string) *TransferEntry {
	return &TransferEntry{
		Code:     code,
		Title:    title,
		Checksum: "",
		PackSize: 0,
		SKU:      "",
		Reviewer: "",
		Status:   TransferEntryStatusProposed,
	}
}

// TransferEntryRule is a rule a transfer entry must pass. Check returns its problems, or none.
type TransferEntryRule interface {
	Check(item *TransferEntry) []string
}

type TransferEntryRequiredSKURule struct {
	Message string
}

var _ TransferEntryRule = (*TransferEntryRequiredSKURule)(nil)

func (tersr *TransferEntryRequiredSKURule) Check(item *TransferEntry) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{tersr.Message}
	}
	return []string{}
}

type TransferEntryAllowedChecksumRule struct {
	Allowed []string
}

var _ TransferEntryRule = (*TransferEntryAllowedChecksumRule)(nil)

func (teacr *TransferEntryAllowedChecksumRule) Check(item *TransferEntry) []string {
	if len(teacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(teacr.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is too long", item.Checksum)}
	}
	return []string{}
}

type TransferEntryCodePrefixRule struct {
	Prefix string
}

var _ TransferEntryRule = (*TransferEntryCodePrefixRule)(nil)

func (tecpr *TransferEntryCodePrefixRule) Check(item *TransferEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tecpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tecpr.Prefix)}
	}
	return []string{}
}

type TransferEntryCodeLengthRule struct {
	MaxLength int
}

var _ TransferEntryRule = (*TransferEntryCodeLengthRule)(nil)

func (teclr *TransferEntryCodeLengthRule) Check(item *TransferEntry) []string {
	size := len(item.Code)
	if size > teclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, teclr.MaxLength)}
	}
	return []string{}
}

// TransferEntryValidator runs every rule of a transfer entry.
type TransferEntryValidator struct {
	Rules []TransferEntryRule
}

func (tev *TransferEntryValidator) Validate(item *TransferEntry) []string {
	problems := []string{}
	for _, rule := range tev.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tev *TransferEntryValidator) RequireValid(item *TransferEntry) error {
	problems := tev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tev *TransferEntryValidator) ValidateAll(items []*TransferEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferEntryValidator() *TransferEntryValidator {
	return &TransferEntryValidator{
		Rules: []TransferEntryRule{
			&TransferEntryRequiredSKURule{Message: "transfer entry needs an entry"},
			&TransferEntryAllowedChecksumRule{Allowed: []string{"tiered", "primary"}},
			&TransferEntryCodePrefixRule{Prefix: "OPS"},
			&TransferEntryCodeLengthRule{MaxLength: 86400},
		},
	}
}

// TransferEntryStore keeps transfer entries by code.
type TransferEntryStore interface {
	Find(code string) (*TransferEntry, bool)
	Save(item *TransferEntry)
	Remove(code string) bool
	List() []*TransferEntry
}

// MemoryTransferEntryStore keeps records in memory, in the order they were first saved.
type MemoryTransferEntryStore struct {
	Items map[string]*TransferEntry
	Order []string
}

var _ TransferEntryStore = (*MemoryTransferEntryStore)(nil)

func (m *MemoryTransferEntryStore) Find(code string) (*TransferEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferEntryStore) Save(item *TransferEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferEntryStore) Remove(code string) bool {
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

func (m *MemoryTransferEntryStore) List() []*TransferEntry {
	out := []*TransferEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferEntryStore() TransferEntryStore {
	return &MemoryTransferEntryStore{Items: map[string]*TransferEntry{}, Order: []string{}}
}

// CachedTransferEntryStore serves reads from a short-lived cache in front of another store.
type CachedTransferEntryStore struct {
	Inner  TransferEntryStore
	Cache  *cache.TTLCache[*TransferEntry]
	Hits   int
	Misses int
}

var _ TransferEntryStore = (*CachedTransferEntryStore)(nil)

func (c *CachedTransferEntryStore) Find(code string) (*TransferEntry, bool) {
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

func (c *CachedTransferEntryStore) Save(item *TransferEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferEntryStore) List() []*TransferEntry {
	return c.Inner.List()
}

func NewCachedTransferEntryStore(inner TransferEntryStore, ttl int, clockValue clock.Clock) TransferEntryStore {
	return &CachedTransferEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferEntryQuery selects transfer entries. Empty fields match all.
type TransferEntryQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (teq *TransferEntryQuery) Matches(item *TransferEntry) bool {
	if teq.Title != "" && text.Normalize(item.Title) != text.Normalize(teq.Title) {
		return false
	}
	if item.PackSize < teq.MinPackSize {
		return false
	}
	if len(teq.Statuses) > 0 && !slices.Contains(teq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (teq *TransferEntryQuery) Apply(items []*TransferEntry) []*TransferEntry {
	matched := collections.Filter(items, func(candidate *TransferEntry) bool { return teq.Matches(candidate) })
	if teq.Limit > 0 && len(matched) > teq.Limit {
		return collections.Take(matched, teq.Limit)
	}
	return matched
}

func FindTransferEntries(store TransferEntryStore, query *TransferEntryQuery) []*TransferEntry {
	return query.Apply(store.List())
}

// TransferEntryModifier is one step of the transfer entry calculation.
type TransferEntryModifier interface {
	Describe() string
	Adjust(item *TransferEntry, value float64) float64
}

type TieredTransferEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferEntryModifier = (*TieredTransferEntryAdjuster)(nil)

func (ttea *TieredTransferEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttea.Bounds))
}

func (ttea *TieredTransferEntryAdjuster) Adjust(item *TransferEntry, value float64) float64 {
	for index := range len(ttea.Bounds) {
		if value <= ttea.Bounds[index] && index < len(ttea.Rates) {
			return value * ttea.Rates[index]
		}
	}
	return value
}

type RoundingTransferEntryAdjuster struct {
	Step float64
}

var _ TransferEntryModifier = (*RoundingTransferEntryAdjuster)(nil)

func (r *RoundingTransferEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferEntryAdjuster) Adjust(item *TransferEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumTransferEntryAdjuster struct {
	Minimum float64
}

var _ TransferEntryModifier = (*MinimumTransferEntryAdjuster)(nil)

func (m *MinimumTransferEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferEntryAdjuster) Adjust(item *TransferEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentTransferEntryAdjuster struct {
	Percent float64
}

var _ TransferEntryModifier = (*PercentTransferEntryAdjuster)(nil)

func (p *PercentTransferEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferEntryAdjuster) Adjust(item *TransferEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TransferEntryEngine runs the transfer entry steps in order and keeps a trace of each.
type TransferEntryEngine struct {
	Steps   []TransferEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tee *TransferEntryEngine) Price(item *TransferEntry) float64 {
	current := item.MeasuredValue()
	tee.Trace = []string{}
	for index := range len(tee.Steps) {
		step := tee.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tee.Trace = append(tee.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tee.Floor {
		return tee.Floor
	}
	if current > tee.Ceiling {
		return tee.Ceiling
	}
	return current
}

func (tee *TransferEntryEngine) Explain() string {
	return strings.Join(tee.Trace, "\n")
}

func (tee *TransferEntryEngine) EvaluateAll(items []*TransferEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tee.Price(item)
	}
	return results
}

func DefaultTransferEntryEngine() *TransferEntryEngine {
	return &TransferEntryEngine{
		Steps: []TransferEntryModifier{
			&TieredTransferEntryAdjuster{Bounds: []float64{5082.0, 5188.0}, Rates: []float64{1.04, 1.13}},
			&RoundingTransferEntryAdjuster{Step: 1.0},
			&MinimumTransferEntryAdjuster{Minimum: 0.0},
			&PercentTransferEntryAdjuster{Percent: 5.9},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 15712.7,
	}
}

// TransferEntryReport totals of transfer entries by title.
type TransferEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ter *TransferEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ter.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ter.Totals[key] })
	return collections.Take(ranked, count)
}

func (ter *TransferEntryReport) Render() string {
	tableValue := table.NewTable(ter.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ter.Totals)) {
		total := ter.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ter.Totals)) {
		total := ter.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ter.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferEntryReport(title string, items []*TransferEntry, clockValue clock.Clock) *TransferEntryReport {
	groups := collections.GroupBy(items, func(entry *TransferEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferEntry) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeTransferEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TransferEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyTransferEntry names the band a transfer entry score falls in.
func ClassifyTransferEntry(score float64) string {
	if score < 11.6 {
		return "high"
	}
	if score < 46.8 {
		return "low"
	}
	return "ok"
}
