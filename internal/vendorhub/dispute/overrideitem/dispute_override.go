// Package overrideitem holds the dispute override records of vendorhub's dispute work, and the rules, stores,
// and calculations around them.
package overrideitem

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

// DisputeOverrideStatus where a dispute override is in its life cycle.
type DisputeOverrideStatus string

const (
	DisputeOverrideStatusOpen     DisputeOverrideStatus = "open"
	DisputeOverrideStatusInReview DisputeOverrideStatus = "in_review"
	DisputeOverrideStatusResolved DisputeOverrideStatus = "resolved"
	DisputeOverrideStatusReopened DisputeOverrideStatus = "reopened"
	DisputeOverrideStatusArchived DisputeOverrideStatus = "archived"
)

// DisputeOverride is a dispute override. Its code is unique within a tenant.
type DisputeOverride struct {
	Code       string
	Name       string
	SKU        string
	Currency   string
	FloorValue float64
	Channel    string
	Threshold  float64
	ShelfCode  string
	Score      float64
	Phone      string
	GraceDays  int
	Status     DisputeOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeOverride) IsTerminal() bool {
	switch d.Status {
	case DisputeOverrideStatusArchived:
		return true
	}
	return false
}

func (d *DisputeOverride) CanMoveTo(next DisputeOverrideStatus) bool {
	switch d.Status {
	case DisputeOverrideStatusOpen:
		return next == DisputeOverrideStatusReopened
	case DisputeOverrideStatusInReview:
		switch next {
		case DisputeOverrideStatusReopened, DisputeOverrideStatusArchived:
			return true
		}
		return false
	case DisputeOverrideStatusResolved:
		return next == DisputeOverrideStatusReopened || next == DisputeOverrideStatusArchived
	case DisputeOverrideStatusReopened:
		return next == DisputeOverrideStatusArchived
	}
	return false
}

func (d *DisputeOverride) MoveTo(next DisputeOverrideStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute override %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeOverride) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DisputeOverride) NetLoad() float64 {
	return math.Round(float64(d.GraceDays)*d.Threshold*100) / 100
}

func (d *DisputeOverride) Copy() *DisputeOverride {
	return &DisputeOverride{
		Code:       d.Code,
		Name:       d.Name,
		SKU:        d.SKU,
		Currency:   d.Currency,
		FloorValue: d.FloorValue,
		Channel:    d.Channel,
		Threshold:  d.Threshold,
		ShelfCode:  d.ShelfCode,
		Score:      d.Score,
		Phone:      d.Phone,
		GraceDays:  d.GraceDays,
		Status:     d.Status,
	}
}

func (d *DisputeOverride) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDisputeOverride starts a dispute override in status open.
func NewDisputeOverride(code string, name string) *DisputeOverride {
	return &DisputeOverride{
		Code:       code,
		Name:       name,
		SKU:        "",
		Currency:   "",
		FloorValue: 0.0,
		Channel:    "",
		Threshold:  0.0,
		ShelfCode:  "",
		Score:      0.0,
		Phone:      "",
		GraceDays:  0,
		Status:     DisputeOverrideStatusOpen,
	}
}

// DisputeOverrideRule is a rule a dispute override must pass. Check returns its problems, or none.
type DisputeOverrideRule interface {
	Check(item *DisputeOverride) []string
}

type DisputeOverrideFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeOverrideRule = (*DisputeOverrideFloorValueRangeRule)(nil)

func (d *DisputeOverrideFloorValueRangeRule) Check(item *DisputeOverride) []string {
	value := item.FloorValue
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, d.Max))
	}
	return problems
}

type DisputeOverrideNameLengthRule struct {
	MaxLength int
}

var _ DisputeOverrideRule = (*DisputeOverrideNameLengthRule)(nil)

func (d *DisputeOverrideNameLengthRule) Check(item *DisputeOverride) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeOverrideCurrencyLengthRule struct {
	MaxLength int
}

var _ DisputeOverrideRule = (*DisputeOverrideCurrencyLengthRule)(nil)

func (d *DisputeOverrideCurrencyLengthRule) Check(item *DisputeOverride) []string {
	size := len(item.Currency)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeOverrideCodeLengthRule struct {
	MaxLength int
}

var _ DisputeOverrideRule = (*DisputeOverrideCodeLengthRule)(nil)

func (d *DisputeOverrideCodeLengthRule) Check(item *DisputeOverride) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeOverrideCodePrefixRule struct {
	Prefix string
}

var _ DisputeOverrideRule = (*DisputeOverrideCodePrefixRule)(nil)

func (d *DisputeOverrideCodePrefixRule) Check(item *DisputeOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DisputeOverrideValidator runs every rule of a dispute override.
type DisputeOverrideValidator struct {
	Rules []DisputeOverrideRule
}

func (d *DisputeOverrideValidator) Validate(item *DisputeOverride) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DisputeOverrideValidator) RequireValid(item *DisputeOverride) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeOverrideValidator) ValidateAll(items []*DisputeOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeOverrideValidator() *DisputeOverrideValidator {
	return &DisputeOverrideValidator{
		Rules: []DisputeOverrideRule{
			&DisputeOverrideFloorValueRangeRule{Min: 0.3, Max: 3387.4},
			&DisputeOverrideNameLengthRule{MaxLength: 86400},
			&DisputeOverrideCurrencyLengthRule{MaxLength: 1000},
			&DisputeOverrideCodeLengthRule{MaxLength: 64},
			&DisputeOverrideCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DisputeOverrideStore keeps dispute overrides by code.
type DisputeOverrideStore interface {
	Find(code string) (*DisputeOverride, bool)
	Save(item *DisputeOverride)
	Remove(code string) bool
	List() []*DisputeOverride
}

// MemoryDisputeOverrideStore keeps records in memory, in the order they were first saved.
type MemoryDisputeOverrideStore struct {
	Items map[string]*DisputeOverride
	Order []string
}

var _ DisputeOverrideStore = (*MemoryDisputeOverrideStore)(nil)

func (m *MemoryDisputeOverrideStore) Find(code string) (*DisputeOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeOverrideStore) Save(item *DisputeOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeOverrideStore) Remove(code string) bool {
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

func (m *MemoryDisputeOverrideStore) List() []*DisputeOverride {
	out := []*DisputeOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeOverrideStore() DisputeOverrideStore {
	return &MemoryDisputeOverrideStore{Items: map[string]*DisputeOverride{}, Order: []string{}}
}

// CachedDisputeOverrideStore serves reads from a short-lived cache in front of another store.
type CachedDisputeOverrideStore struct {
	Inner  DisputeOverrideStore
	Cache  *cache.TTLCache[*DisputeOverride]
	Hits   int
	Misses int
}

var _ DisputeOverrideStore = (*CachedDisputeOverrideStore)(nil)

func (c *CachedDisputeOverrideStore) Find(code string) (*DisputeOverride, bool) {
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

func (c *CachedDisputeOverrideStore) Save(item *DisputeOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeOverrideStore) List() []*DisputeOverride {
	return c.Inner.List()
}

func NewCachedDisputeOverrideStore(inner DisputeOverrideStore, ttl int, clockValue clock.Clock) DisputeOverrideStore {
	return &CachedDisputeOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeOverrideQuery selects dispute overrides. Empty fields match all.
type DisputeOverrideQuery struct {
	Channel      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (d *DisputeOverrideQuery) Matches(item *DisputeOverride) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.Threshold < d.MinThreshold {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeOverrideQuery) Apply(items []*DisputeOverride) []*DisputeOverride {
	matched := collections.Filter(items, func(candidate *DisputeOverride) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeOverrides(store DisputeOverrideStore, query *DisputeOverrideQuery) []*DisputeOverride {
	return query.Apply(store.List())
}

// DisputeOverrideReport totals of dispute overrides by channel.
type DisputeOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeOverrideReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeOverrideReport(title string, items []*DisputeOverride, clockValue clock.Clock) *DisputeOverrideReport {
	groups := collections.GroupBy(items, func(entry *DisputeOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeOverride) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeOverrideManager moves dispute overrides through their life cycle and keeps a journal of what it did.
type DisputeOverrideManager struct {
	Store     DisputeOverrideStore
	Validator *DisputeOverrideValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DisputeOverrideManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeOverrideManager) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute override %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeOverrideStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DisputeOverrideManager) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute override %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeOverrideStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DisputeOverrideManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeOverrideManager(store DisputeOverrideStore, clockValue clock.Clock) *DisputeOverrideManager {
	return &DisputeOverrideManager{
		Store:     store,
		Validator: DefaultDisputeOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeDisputeOverrideCode puts a dispute override code in its canonical DO- form.
func NormalizeDisputeOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DO-") {
		return clean
	}
	return fmt.Sprintf("DO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDisputeOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DisputeOverrideBudgetFit counts how many amounts fit in a budget of 25545.0, in order.
func DisputeOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25545.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
