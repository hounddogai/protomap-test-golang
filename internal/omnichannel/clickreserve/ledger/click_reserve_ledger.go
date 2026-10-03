// Package ledger holds the click reserve ledger records of omnichannel's click reserve work, and the rules,
// stores, and calculations around them.
package ledger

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

// ClickReserveLedgerStatus where a click reserve ledger is in its life cycle.
type ClickReserveLedgerStatus string

const (
	ClickReserveLedgerStatusDraft     ClickReserveLedgerStatus = "draft"
	ClickReserveLedgerStatusPending   ClickReserveLedgerStatus = "pending"
	ClickReserveLedgerStatusActive    ClickReserveLedgerStatus = "active"
	ClickReserveLedgerStatusSuspended ClickReserveLedgerStatus = "suspended"
	ClickReserveLedgerStatusClosed    ClickReserveLedgerStatus = "closed"
)

// ClickReserveLedger is the record of a click reserve ledger and its current status.
type ClickReserveLedger struct {
	Code         string
	Name         string
	Attributes   map[string]string
	OwnerID      string
	LeadTimeDays int
	Status       ClickReserveLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveLedger) IsTerminal() bool {
	switch c.Status {
	case ClickReserveLedgerStatusClosed:
		return true
	}
	return false
}

func (c *ClickReserveLedger) CanMoveTo(next ClickReserveLedgerStatus) bool {
	switch c.Status {
	case ClickReserveLedgerStatusDraft:
		return next == ClickReserveLedgerStatusSuspended
	case ClickReserveLedgerStatusPending:
		switch next {
		case ClickReserveLedgerStatusClosed:
			return true
		}
		return false
	case ClickReserveLedgerStatusActive:
		switch next {
		case ClickReserveLedgerStatusSuspended, ClickReserveLedgerStatusClosed:
			return true
		}
		return false
	case ClickReserveLedgerStatusSuspended:
		return next == ClickReserveLedgerStatusClosed
	}
	return false
}

func (c *ClickReserveLedger) MoveTo(next ClickReserveLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveLedger) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ClickReserveLedger) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ClickReserveLedger) MeasuredValue() float64 {
	return float64(c.LeadTimeDays)
}

func (c *ClickReserveLedger) Copy() *ClickReserveLedger {
	return &ClickReserveLedger{
		Code:         c.Code,
		Name:         c.Name,
		Attributes:   c.Attributes,
		OwnerID:      c.OwnerID,
		LeadTimeDays: c.LeadTimeDays,
		Status:       c.Status,
	}
}

func (c *ClickReserveLedger) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveLedger starts a click reserve ledger in status draft.
func NewClickReserveLedger(code string, name string) *ClickReserveLedger {
	return &ClickReserveLedger{
		Code:         code,
		Name:         name,
		Attributes:   map[string]string{},
		OwnerID:      "",
		LeadTimeDays: 0,
		Status:       ClickReserveLedgerStatusDraft,
	}
}

// ClickReserveLedgerRule is a rule a click reserve ledger must pass. Check returns its problems, or none.
type ClickReserveLedgerRule interface {
	Check(item *ClickReserveLedger) []string
}

type ClickReserveLedgerCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerCodePrefixRule)(nil)

func (c *ClickReserveLedgerCodePrefixRule) Check(item *ClickReserveLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveLedgerLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerLeadTimeDaysRangeRule)(nil)

func (c *ClickReserveLedgerLeadTimeDaysRangeRule) Check(item *ClickReserveLedger) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveLedgerRequiredOwnerIDRule struct {
	Message string
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerRequiredOwnerIDRule)(nil)

func (c *ClickReserveLedgerRequiredOwnerIDRule) Check(item *ClickReserveLedger) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveLedgerCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerCodeLengthRule)(nil)

func (c *ClickReserveLedgerCodeLengthRule) Check(item *ClickReserveLedger) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveLedgerRequiredCodeRule struct {
	Message string
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerRequiredCodeRule)(nil)

func (c *ClickReserveLedgerRequiredCodeRule) Check(item *ClickReserveLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveLedgerRequiredNameRule struct {
	Message string
}

var _ ClickReserveLedgerRule = (*ClickReserveLedgerRequiredNameRule)(nil)

func (c *ClickReserveLedgerRequiredNameRule) Check(item *ClickReserveLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveLedgerValidator runs every rule of a click reserve ledger.
type ClickReserveLedgerValidator struct {
	Rules []ClickReserveLedgerRule
}

func (c *ClickReserveLedgerValidator) Validate(item *ClickReserveLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveLedgerValidator) RequireValid(item *ClickReserveLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveLedgerValidator) ValidateAll(items []*ClickReserveLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveLedgerValidator() *ClickReserveLedgerValidator {
	return &ClickReserveLedgerValidator{
		Rules: []ClickReserveLedgerRule{
			&ClickReserveLedgerCodePrefixRule{Prefix: "REF"},
			&ClickReserveLedgerLeadTimeDaysRangeRule{Min: 16, Max: 86400},
			&ClickReserveLedgerRequiredOwnerIDRule{Message: "click reserve ledger needs this field"},
			&ClickReserveLedgerCodeLengthRule{MaxLength: 255},
			&ClickReserveLedgerRequiredCodeRule{Message: "click reserve ledger needs this field"},
			&ClickReserveLedgerRequiredNameRule{Message: "click reserve ledger needs this field"},
		},
	}
}

// ClickReserveLedgerStore keeps click reserve ledgers by code.
type ClickReserveLedgerStore interface {
	Find(code string) (*ClickReserveLedger, bool)
	Save(item *ClickReserveLedger)
	Remove(code string) bool
	List() []*ClickReserveLedger
}

// MemoryClickReserveLedgerStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveLedgerStore struct {
	Items map[string]*ClickReserveLedger
	Order []string
}

var _ ClickReserveLedgerStore = (*MemoryClickReserveLedgerStore)(nil)

func (m *MemoryClickReserveLedgerStore) Find(code string) (*ClickReserveLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveLedgerStore) Save(item *ClickReserveLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveLedgerStore) Remove(code string) bool {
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

func (m *MemoryClickReserveLedgerStore) List() []*ClickReserveLedger {
	out := []*ClickReserveLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveLedgerStore() ClickReserveLedgerStore {
	return &MemoryClickReserveLedgerStore{Items: map[string]*ClickReserveLedger{}, Order: []string{}}
}

// CachedClickReserveLedgerStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveLedgerStore struct {
	Inner  ClickReserveLedgerStore
	Cache  *cache.TTLCache[*ClickReserveLedger]
	Hits   int
	Misses int
}

var _ ClickReserveLedgerStore = (*CachedClickReserveLedgerStore)(nil)

func (c *CachedClickReserveLedgerStore) Find(code string) (*ClickReserveLedger, bool) {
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

func (c *CachedClickReserveLedgerStore) Save(item *ClickReserveLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveLedgerStore) List() []*ClickReserveLedger {
	return c.Inner.List()
}

func NewCachedClickReserveLedgerStore(inner ClickReserveLedgerStore, ttl int, clockValue clock.Clock) ClickReserveLedgerStore {
	return &CachedClickReserveLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveLedgerQuery selects click reserve ledgers. Empty fields match all.
type ClickReserveLedgerQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *ClickReserveLedgerQuery) Matches(item *ClickReserveLedger) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveLedgerQuery) Apply(items []*ClickReserveLedger) []*ClickReserveLedger {
	matched := collections.Filter(items, func(candidate *ClickReserveLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveLedgers(store ClickReserveLedgerStore, query *ClickReserveLedgerQuery) []*ClickReserveLedger {
	return query.Apply(store.List())
}

// ClickReserveLedgerView how screens and exports show a click reserve ledger.
type ClickReserveLedgerView struct {
	Code             string
	NameText         string
	OwnerID          string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToClickReserveLedgerView(item *ClickReserveLedger) *ClickReserveLedgerView {
	return &ClickReserveLedgerView{
		Code:             item.Code,
		NameText:         item.Name,
		OwnerID:          text.Truncate(item.OwnerID, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveLedgerViews(items []*ClickReserveLedger) []*ClickReserveLedgerView {
	views := []*ClickReserveLedgerView{}
	for _, item := range items {
		views = append(views, ToClickReserveLedgerView(item))
	}
	return views
}

func SumClickReserveLedgerView(view *ClickReserveLedgerView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// ClickReserveLedgerReport totals of click reserve ledgers by name.
type ClickReserveLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveLedgerReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveLedgerReport(title string, items []*ClickReserveLedger, clockValue clock.Clock) *ClickReserveLedgerReport {
	groups := collections.GroupBy(items, func(entry *ClickReserveLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClickReserveLedger) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClickReserveLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveLedgerManager moves click reserve ledgers through their life cycle and keeps a journal of what
// it did.
type ClickReserveLedgerManager struct {
	Store     ClickReserveLedgerStore
	Validator *ClickReserveLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveLedgerManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveLedgerManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve ledger %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveLedgerStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *ClickReserveLedgerManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve ledger %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveLedgerStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *ClickReserveLedgerManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClickReserveLedgerManager(store ClickReserveLedgerStore, clockValue clock.Clock) *ClickReserveLedgerManager {
	return &ClickReserveLedgerManager{
		Store:     store,
		Validator: DefaultClickReserveLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ClickReserveLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeClickReserveLedger runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveLedger() int {
	policy := retry.DefaultPolicy("click-reserve-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeClickReserveLedgerCode puts a click reserve ledger code in its canonical CRL- form.
func NormalizeClickReserveLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRL-") {
		return clean
	}
	return fmt.Sprintf("CRL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClickReserveLedger names the band a click reserve ledger score falls in.
func ClassifyClickReserveLedger(score float64) string {
	if score < 2.4 {
		return "minimal"
	}
	if score < 69.8 {
		return "elevated"
	}
	if score < 80.8 {
		return "ok"
	}
	if score < 87.6 {
		return "high"
	}
	return "medium"
}
