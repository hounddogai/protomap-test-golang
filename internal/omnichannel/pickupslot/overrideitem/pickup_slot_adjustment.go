package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotAdjustmentStatus where a pickup slot adjustment is in its life cycle.
type PickupSlotAdjustmentStatus string

const (
	PickupSlotAdjustmentStatusIdle     PickupSlotAdjustmentStatus = "idle"
	PickupSlotAdjustmentStatusWarming  PickupSlotAdjustmentStatus = "warming"
	PickupSlotAdjustmentStatusReady    PickupSlotAdjustmentStatus = "ready"
	PickupSlotAdjustmentStatusDraining PickupSlotAdjustmentStatus = "draining"
	PickupSlotAdjustmentStatusStopped  PickupSlotAdjustmentStatus = "stopped"
)

// PickupSlotAdjustment is a pickup slot adjustment as the pickup slot team keeps it.
type PickupSlotAdjustment struct {
	Code         string
	Name         string
	Amount       float64
	EndsAt       int
	LeadTimeDays int
	Version      int
	ContactEmail string
	Aisle        string
	Visible      bool
	Status       PickupSlotAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotAdjustment) IsTerminal() bool {
	switch p.Status {
	case PickupSlotAdjustmentStatusStopped:
		return true
	}
	return false
}

func (p *PickupSlotAdjustment) CanMoveTo(next PickupSlotAdjustmentStatus) bool {
	switch p.Status {
	case PickupSlotAdjustmentStatusIdle:
		switch next {
		case PickupSlotAdjustmentStatusWarming, PickupSlotAdjustmentStatusStopped:
			return true
		}
		return false
	case PickupSlotAdjustmentStatusWarming:
		return next == PickupSlotAdjustmentStatusReady || next == PickupSlotAdjustmentStatusDraining
	case PickupSlotAdjustmentStatusReady:
		switch next {
		case PickupSlotAdjustmentStatusDraining:
			return true
		}
		return false
	case PickupSlotAdjustmentStatusDraining:
		return next == PickupSlotAdjustmentStatusStopped
	}
	return false
}

func (p *PickupSlotAdjustment) MoveTo(next PickupSlotAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	p.Version += 1
	return nil
}

func (p *PickupSlotAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot adjustment", p.Code)
}

func (p *PickupSlotAdjustment) EffectiveTotal() float64 {
	return math.Round((float64(p.EndsAt)-p.Amount)*100) / 100
}

func (p *PickupSlotAdjustment) Copy() *PickupSlotAdjustment {
	return &PickupSlotAdjustment{
		Code:         p.Code,
		Name:         p.Name,
		Amount:       p.Amount,
		EndsAt:       p.EndsAt,
		LeadTimeDays: p.LeadTimeDays,
		Version:      p.Version,
		ContactEmail: p.ContactEmail,
		Aisle:        p.Aisle,
		Visible:      p.Visible,
		Status:       p.Status,
	}
}

func (p *PickupSlotAdjustment) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotAdjustment starts a pickup slot adjustment in status idle.
func NewPickupSlotAdjustment(code string, name string) *PickupSlotAdjustment {
	return &PickupSlotAdjustment{
		Code:         code,
		Name:         name,
		Amount:       0.0,
		EndsAt:       0,
		LeadTimeDays: 0,
		Version:      0,
		ContactEmail: "",
		Aisle:        "",
		Visible:      false,
		Status:       PickupSlotAdjustmentStatusIdle,
	}
}

// PickupSlotAdjustmentRule is a rule a pickup slot adjustment must pass. Check returns its problems, or none.
type PickupSlotAdjustmentRule interface {
	Check(item *PickupSlotAdjustment) []string
}

type PickupSlotAdjustmentRequiredCodeRule struct {
	Message string
}

var _ PickupSlotAdjustmentRule = (*PickupSlotAdjustmentRequiredCodeRule)(nil)

func (p *PickupSlotAdjustmentRequiredCodeRule) Check(item *PickupSlotAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotAdjustmentAisleLengthRule struct {
	MaxLength int
}

var _ PickupSlotAdjustmentRule = (*PickupSlotAdjustmentAisleLengthRule)(nil)

func (p *PickupSlotAdjustmentAisleLengthRule) Check(item *PickupSlotAdjustment) []string {
	size := len(item.Aisle)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotAdjustmentEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotAdjustmentRule = (*PickupSlotAdjustmentEndsAtRangeRule)(nil)

func (p *PickupSlotAdjustmentEndsAtRangeRule) Check(item *PickupSlotAdjustment) []string {
	value := item.EndsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotAdjustmentValidator runs every rule of a pickup slot adjustment.
type PickupSlotAdjustmentValidator struct {
	Rules []PickupSlotAdjustmentRule
}

func (p *PickupSlotAdjustmentValidator) Validate(item *PickupSlotAdjustment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotAdjustmentValidator) RequireValid(item *PickupSlotAdjustment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotAdjustmentValidator) ValidateAll(items []*PickupSlotAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotAdjustmentValidator() *PickupSlotAdjustmentValidator {
	return &PickupSlotAdjustmentValidator{
		Rules: []PickupSlotAdjustmentRule{
			&PickupSlotAdjustmentRequiredCodeRule{Message: "pickup slot adjustment needs a value"},
			&PickupSlotAdjustmentAisleLengthRule{MaxLength: 120},
			&PickupSlotAdjustmentEndsAtRangeRule{Min: 16, Max: 120},
		},
	}
}

// PickupSlotAdjustmentStore keeps pickup slot adjustments by code.
type PickupSlotAdjustmentStore interface {
	Find(code string) (*PickupSlotAdjustment, bool)
	Save(item *PickupSlotAdjustment)
	Remove(code string) bool
	List() []*PickupSlotAdjustment
}

// MemoryPickupSlotAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotAdjustmentStore struct {
	Items map[string]*PickupSlotAdjustment
	Order []string
}

var _ PickupSlotAdjustmentStore = (*MemoryPickupSlotAdjustmentStore)(nil)

func (m *MemoryPickupSlotAdjustmentStore) Find(code string) (*PickupSlotAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotAdjustmentStore) Save(item *PickupSlotAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotAdjustmentStore) List() []*PickupSlotAdjustment {
	out := []*PickupSlotAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotAdjustmentStore() PickupSlotAdjustmentStore {
	return &MemoryPickupSlotAdjustmentStore{Items: map[string]*PickupSlotAdjustment{}, Order: []string{}}
}

// CachedPickupSlotAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotAdjustmentStore struct {
	Inner  PickupSlotAdjustmentStore
	Cache  *cache.TTLCache[*PickupSlotAdjustment]
	Hits   int
	Misses int
}

var _ PickupSlotAdjustmentStore = (*CachedPickupSlotAdjustmentStore)(nil)

func (c *CachedPickupSlotAdjustmentStore) Find(code string) (*PickupSlotAdjustment, bool) {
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

func (c *CachedPickupSlotAdjustmentStore) Save(item *PickupSlotAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotAdjustmentStore) List() []*PickupSlotAdjustment {
	return c.Inner.List()
}

func NewCachedPickupSlotAdjustmentStore(inner PickupSlotAdjustmentStore, ttl int, clockValue clock.Clock) PickupSlotAdjustmentStore {
	return &CachedPickupSlotAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotAdjustmentQuery selects pickup slot adjustments. Empty fields match all.
type PickupSlotAdjustmentQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PickupSlotAdjustmentQuery) Matches(item *PickupSlotAdjustment) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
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

func (p *PickupSlotAdjustmentQuery) Apply(items []*PickupSlotAdjustment) []*PickupSlotAdjustment {
	matched := collections.Filter(items, func(candidate *PickupSlotAdjustment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotAdjustments(store PickupSlotAdjustmentStore, query *PickupSlotAdjustmentQuery) []*PickupSlotAdjustment {
	return query.Apply(store.List())
}

// PickupSlotAdjustmentView how screens and exports show a pickup slot adjustment.
type PickupSlotAdjustmentView struct {
	Code             string
	NameText         string
	Amount           string
	EndsAtText       string
	LeadTimeDays     string
	Version          string
	ContactEmailText string
	Aisle            string
	Visible          string
	StatusLabel      string
}

func ToPickupSlotAdjustmentView(item *PickupSlotAdjustment) *PickupSlotAdjustmentView {
	return &PickupSlotAdjustmentView{
		Code:             text.Truncate(item.Code, 80),
		NameText:         item.Name,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		EndsAtText:       strconv.Itoa(item.EndsAt),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		Version:          strconv.Itoa(item.Version),
		ContactEmailText: item.ContactEmail,
		Aisle:            item.Aisle,
		Visible:          fmt.Sprintf("%v", item.Visible),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotAdjustmentViews(items []*PickupSlotAdjustment) []*PickupSlotAdjustmentView {
	views := []*PickupSlotAdjustmentView{}
	for _, item := range items {
		views = append(views, ToPickupSlotAdjustmentView(item))
	}
	return views
}

func SumPickupSlotAdjustmentView(view *PickupSlotAdjustmentView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedAmount + float64(parsedEndsAt) + float64(parsedLeadTimeDays), nil
}

// PickupSlotAdjustmentReport totals of pickup slot adjustments by name.
type PickupSlotAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotAdjustmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPickupSlotAdjustmentReport(title string, items []*PickupSlotAdjustment, clockValue clock.Clock) *PickupSlotAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotAdjustment) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PickupSlotAdjustmentDesk moves pickup slot adjustments through their life cycle and keeps a journal of what
// it did.
type PickupSlotAdjustmentDesk struct {
	Store     PickupSlotAdjustmentStore
	Validator *PickupSlotAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotAdjustmentDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotAdjustmentDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot adjustment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotAdjustmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PickupSlotAdjustmentDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot adjustment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotAdjustmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PickupSlotAdjustmentDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPickupSlotAdjustmentDesk(store PickupSlotAdjustmentStore, clockValue clock.Clock) *PickupSlotAdjustmentDesk {
	return &PickupSlotAdjustmentDesk{
		Store:     store,
		Validator: DefaultPickupSlotAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PickupSlotAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbePickupSlotAdjustment runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotAdjustment() int {
	policy := retry.DefaultPolicy("pickup-slot-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
