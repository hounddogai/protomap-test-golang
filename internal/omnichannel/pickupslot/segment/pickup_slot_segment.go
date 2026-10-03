// Package segment holds the pickup slot segment records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotSegmentStatus where a pickup slot segment is in its life cycle.
type PickupSlotSegmentStatus string

const (
	PickupSlotSegmentStatusProposed  PickupSlotSegmentStatus = "proposed"
	PickupSlotSegmentStatusApproved  PickupSlotSegmentStatus = "approved"
	PickupSlotSegmentStatusRejected  PickupSlotSegmentStatus = "rejected"
	PickupSlotSegmentStatusWithdrawn PickupSlotSegmentStatus = "withdrawn"
)

// PickupSlotSegment is a pickup slot segment. Its code is unique within a tenant.
type PickupSlotSegment struct {
	Code      string
	Title     string
	Source    string
	Attempts  int
	UnitPrice float64
	VendorID  string
	Status    PickupSlotSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotSegment) IsTerminal() bool {
	switch p.Status {
	case PickupSlotSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (p *PickupSlotSegment) CanMoveTo(next PickupSlotSegmentStatus) bool {
	switch p.Status {
	case PickupSlotSegmentStatusProposed:
		return next == PickupSlotSegmentStatusApproved
	case PickupSlotSegmentStatusApproved:
		switch next {
		case PickupSlotSegmentStatusRejected:
			return true
		}
		return false
	case PickupSlotSegmentStatusRejected:
		return next == PickupSlotSegmentStatusWithdrawn
	}
	return false
}

func (p *PickupSlotSegment) MoveTo(next PickupSlotSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotSegment) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot segment", p.Code)
}

func (p *PickupSlotSegment) AdjustedExposure() float64 {
	return math.Round((p.UnitPrice-float64(p.Attempts))*100) / 100
}

func (p *PickupSlotSegment) Copy() *PickupSlotSegment {
	return &PickupSlotSegment{
		Code:      p.Code,
		Title:     p.Title,
		Source:    p.Source,
		Attempts:  p.Attempts,
		UnitPrice: p.UnitPrice,
		VendorID:  p.VendorID,
		Status:    p.Status,
	}
}

func (p *PickupSlotSegment) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPickupSlotSegment starts a pickup slot segment in status proposed.
func NewPickupSlotSegment(code string, title string) *PickupSlotSegment {
	return &PickupSlotSegment{
		Code:      code,
		Title:     title,
		Source:    "",
		Attempts:  0,
		UnitPrice: 0.0,
		VendorID:  "",
		Status:    PickupSlotSegmentStatusProposed,
	}
}

// PickupSlotSegmentRule is a rule a pickup slot segment must pass. Check returns its problems, or none.
type PickupSlotSegmentRule interface {
	Check(item *PickupSlotSegment) []string
}

type PickupSlotSegmentRequiredVendorIDRule struct {
	Message string
}

var _ PickupSlotSegmentRule = (*PickupSlotSegmentRequiredVendorIDRule)(nil)

func (p *PickupSlotSegmentRequiredVendorIDRule) Check(item *PickupSlotSegment) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotSegmentAllowedSourceRule struct {
	Allowed []string
}

var _ PickupSlotSegmentRule = (*PickupSlotSegmentAllowedSourceRule)(nil)

func (p *PickupSlotSegmentAllowedSourceRule) Check(item *PickupSlotSegment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is out of range", item.Source)}
	}
	return []string{}
}

type PickupSlotSegmentRequiredSourceRule struct {
	Message string
}

var _ PickupSlotSegmentRule = (*PickupSlotSegmentRequiredSourceRule)(nil)

func (p *PickupSlotSegmentRequiredSourceRule) Check(item *PickupSlotSegment) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotSegmentValidator runs every rule of a pickup slot segment.
type PickupSlotSegmentValidator struct {
	Rules []PickupSlotSegmentRule
}

func (p *PickupSlotSegmentValidator) Validate(item *PickupSlotSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotSegmentValidator) RequireValid(item *PickupSlotSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotSegmentValidator) ValidateAll(items []*PickupSlotSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotSegmentValidator() *PickupSlotSegmentValidator {
	return &PickupSlotSegmentValidator{
		Rules: []PickupSlotSegmentRule{
			&PickupSlotSegmentRequiredVendorIDRule{Message: "pickup slot segment needs a value"},
			&PickupSlotSegmentAllowedSourceRule{Allowed: []string{"regional", "adaptive", "tiered"}},
			&PickupSlotSegmentRequiredSourceRule{Message: "pickup slot segment needs a value"},
		},
	}
}

// PickupSlotSegmentStore keeps pickup slot segments by code.
type PickupSlotSegmentStore interface {
	Find(code string) (*PickupSlotSegment, bool)
	Save(item *PickupSlotSegment)
	Remove(code string) bool
	List() []*PickupSlotSegment
}

// MemoryPickupSlotSegmentStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotSegmentStore struct {
	Items map[string]*PickupSlotSegment
	Order []string
}

var _ PickupSlotSegmentStore = (*MemoryPickupSlotSegmentStore)(nil)

func (m *MemoryPickupSlotSegmentStore) Find(code string) (*PickupSlotSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotSegmentStore) Save(item *PickupSlotSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotSegmentStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotSegmentStore) List() []*PickupSlotSegment {
	out := []*PickupSlotSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotSegmentStore() PickupSlotSegmentStore {
	return &MemoryPickupSlotSegmentStore{Items: map[string]*PickupSlotSegment{}, Order: []string{}}
}

// CachedPickupSlotSegmentStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotSegmentStore struct {
	Inner  PickupSlotSegmentStore
	Cache  *cache.TTLCache[*PickupSlotSegment]
	Hits   int
	Misses int
}

var _ PickupSlotSegmentStore = (*CachedPickupSlotSegmentStore)(nil)

func (c *CachedPickupSlotSegmentStore) Find(code string) (*PickupSlotSegment, bool) {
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

func (c *CachedPickupSlotSegmentStore) Save(item *PickupSlotSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotSegmentStore) List() []*PickupSlotSegment {
	return c.Inner.List()
}

func NewCachedPickupSlotSegmentStore(inner PickupSlotSegmentStore, ttl int, clockValue clock.Clock) PickupSlotSegmentStore {
	return &CachedPickupSlotSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotSegmentQuery selects pickup slot segments. Empty fields match all.
type PickupSlotSegmentQuery struct {
	Source       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (p *PickupSlotSegmentQuery) Matches(item *PickupSlotSegment) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.UnitPrice < p.MinUnitPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotSegmentQuery) Apply(items []*PickupSlotSegment) []*PickupSlotSegment {
	matched := collections.Filter(items, func(candidate *PickupSlotSegment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotSegments(store PickupSlotSegmentStore, query *PickupSlotSegmentQuery) []*PickupSlotSegment {
	return query.Apply(store.List())
}

// PickupSlotSegmentView how screens and exports show a pickup slot segment.
type PickupSlotSegmentView struct {
	Code          string
	Title         string
	Source        string
	AttemptsText  string
	UnitPriceText string
	VendorID      string
	StatusLabel   string
}

func ToPickupSlotSegmentView(item *PickupSlotSegment) *PickupSlotSegmentView {
	return &PickupSlotSegmentView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 64),
		Source:        item.Source,
		AttemptsText:  strconv.Itoa(item.Attempts),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		VendorID:      item.VendorID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotSegmentViews(items []*PickupSlotSegment) []*PickupSlotSegmentView {
	views := []*PickupSlotSegmentView{}
	for _, item := range items {
		views = append(views, ToPickupSlotSegmentView(item))
	}
	return views
}

func SumPickupSlotSegmentView(view *PickupSlotSegmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedAttempts) + parsedUnitPrice, nil
}

// PickupSlotSegmentReport totals of pickup slot segments by source.
type PickupSlotSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotSegmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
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

func BuildPickupSlotSegmentReport(title string, items []*PickupSlotSegment, clockValue clock.Clock) *PickupSlotSegmentReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotSegment) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PickupSlotSegmentWorkflow moves pickup slot segments through their life cycle and keeps a journal of what
// it did.
type PickupSlotSegmentWorkflow struct {
	Store     PickupSlotSegmentStore
	Validator *PickupSlotSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotSegmentWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotSegmentWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot segment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotSegmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PickupSlotSegmentWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot segment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotSegmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PickupSlotSegmentWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotSegmentWorkflow(store PickupSlotSegmentStore, clockValue clock.Clock) *PickupSlotSegmentWorkflow {
	return &PickupSlotSegmentWorkflow{
		Store:     store,
		Validator: DefaultPickupSlotSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePickupSlotSegment runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotSegment() int {
	policy := retry.DefaultPolicy("pickup-slot-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePickupSlotSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
