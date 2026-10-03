// Package recorditem holds the click reserve record records of omnichannel's click reserve work, and the
// rules, stores, and calculations around them.
package recorditem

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

// ClickReserveRecordStatus where a click reserve record is in its life cycle.
type ClickReserveRecordStatus string

const (
	ClickReserveRecordStatusIdle     ClickReserveRecordStatus = "idle"
	ClickReserveRecordStatusWarming  ClickReserveRecordStatus = "warming"
	ClickReserveRecordStatusReady    ClickReserveRecordStatus = "ready"
	ClickReserveRecordStatusDraining ClickReserveRecordStatus = "draining"
	ClickReserveRecordStatusStopped  ClickReserveRecordStatus = "stopped"
)

// ClickReserveRecord is the record of a click reserve record and its current status.
type ClickReserveRecord struct {
	Code     string
	Title    string
	Timezone string
	Weight   float64
	Category string
	Visible  bool
	Version  int
	EndsAt   int
	Minimum  float64
	Status   ClickReserveRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveRecord) IsTerminal() bool {
	switch c.Status {
	case ClickReserveRecordStatusStopped:
		return true
	}
	return false
}

func (c *ClickReserveRecord) CanMoveTo(next ClickReserveRecordStatus) bool {
	switch c.Status {
	case ClickReserveRecordStatusIdle:
		switch next {
		case ClickReserveRecordStatusDraining, ClickReserveRecordStatusStopped:
			return true
		}
		return false
	case ClickReserveRecordStatusWarming:
		switch next {
		case ClickReserveRecordStatusDraining:
			return true
		}
		return false
	case ClickReserveRecordStatusReady:
		switch next {
		case ClickReserveRecordStatusDraining, ClickReserveRecordStatusStopped:
			return true
		}
		return false
	case ClickReserveRecordStatusDraining:
		return next == ClickReserveRecordStatusStopped
	}
	return false
}

func (c *ClickReserveRecord) MoveTo(next ClickReserveRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *ClickReserveRecord) Label() string {
	return fmt.Sprintf("%v %v", "click reserve record", c.Code)
}

func (c *ClickReserveRecord) NetTotal() float64 {
	return math.Round((c.Weight+float64(c.Version))*100) / 100
}

func (c *ClickReserveRecord) Copy() *ClickReserveRecord {
	return &ClickReserveRecord{
		Code:     c.Code,
		Title:    c.Title,
		Timezone: c.Timezone,
		Weight:   c.Weight,
		Category: c.Category,
		Visible:  c.Visible,
		Version:  c.Version,
		EndsAt:   c.EndsAt,
		Minimum:  c.Minimum,
		Status:   c.Status,
	}
}

func (c *ClickReserveRecord) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewClickReserveRecord starts a click reserve record in status idle.
func NewClickReserveRecord(code string, title string) *ClickReserveRecord {
	return &ClickReserveRecord{
		Code:     code,
		Title:    title,
		Timezone: "",
		Weight:   0.0,
		Category: "",
		Visible:  false,
		Version:  0,
		EndsAt:   0,
		Minimum:  0.0,
		Status:   ClickReserveRecordStatusIdle,
	}
}

// ClickReserveRecordRule is a rule a click reserve record must pass. Check returns its problems, or none.
type ClickReserveRecordRule interface {
	Check(item *ClickReserveRecord) []string
}

type ClickReserveRecordRequiredTitleRule struct {
	Message string
}

var _ ClickReserveRecordRule = (*ClickReserveRecordRequiredTitleRule)(nil)

func (c *ClickReserveRecordRequiredTitleRule) Check(item *ClickReserveRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveRecordRequiredCodeRule struct {
	Message string
}

var _ ClickReserveRecordRule = (*ClickReserveRecordRequiredCodeRule)(nil)

func (c *ClickReserveRecordRequiredCodeRule) Check(item *ClickReserveRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveRecordEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveRecordRule = (*ClickReserveRecordEndsAtRangeRule)(nil)

func (c *ClickReserveRecordEndsAtRangeRule) Check(item *ClickReserveRecord) []string {
	value := item.EndsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveRecordVisibleGuardRule struct {
	Limit float64
}

var _ ClickReserveRecordRule = (*ClickReserveRecordVisibleGuardRule)(nil)

func (c *ClickReserveRecordVisibleGuardRule) Check(item *ClickReserveRecord) []string {
	if item.Visible && item.Weight > c.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while visible", item.Weight, c.Limit)}
	}
	return []string{}
}

type ClickReserveRecordCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveRecordRule = (*ClickReserveRecordCodePrefixRule)(nil)

func (c *ClickReserveRecordCodePrefixRule) Check(item *ClickReserveRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveRecordCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveRecordRule = (*ClickReserveRecordCodeLengthRule)(nil)

func (c *ClickReserveRecordCodeLengthRule) Check(item *ClickReserveRecord) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveRecordValidator runs every rule of a click reserve record.
type ClickReserveRecordValidator struct {
	Rules []ClickReserveRecordRule
}

func (c *ClickReserveRecordValidator) Validate(item *ClickReserveRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveRecordValidator) RequireValid(item *ClickReserveRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveRecordValidator) ValidateAll(items []*ClickReserveRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveRecordValidator() *ClickReserveRecordValidator {
	return &ClickReserveRecordValidator{
		Rules: []ClickReserveRecordRule{
			&ClickReserveRecordRequiredTitleRule{Message: "click reserve record needs a value"},
			&ClickReserveRecordRequiredCodeRule{Message: "click reserve record needs this field"},
			&ClickReserveRecordEndsAtRangeRule{Min: 120, Max: 86400},
			&ClickReserveRecordVisibleGuardRule{Limit: 0.0},
			&ClickReserveRecordCodePrefixRule{Prefix: "X"},
			&ClickReserveRecordCodeLengthRule{MaxLength: 64},
		},
	}
}

// ClickReserveRecordStore keeps click reserve records by code.
type ClickReserveRecordStore interface {
	Find(code string) (*ClickReserveRecord, bool)
	Save(item *ClickReserveRecord)
	Remove(code string) bool
	List() []*ClickReserveRecord
}

// MemoryClickReserveRecordStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveRecordStore struct {
	Items map[string]*ClickReserveRecord
	Order []string
}

var _ ClickReserveRecordStore = (*MemoryClickReserveRecordStore)(nil)

func (m *MemoryClickReserveRecordStore) Find(code string) (*ClickReserveRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveRecordStore) Save(item *ClickReserveRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveRecordStore) Remove(code string) bool {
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

func (m *MemoryClickReserveRecordStore) List() []*ClickReserveRecord {
	out := []*ClickReserveRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveRecordStore() ClickReserveRecordStore {
	return &MemoryClickReserveRecordStore{Items: map[string]*ClickReserveRecord{}, Order: []string{}}
}

// CachedClickReserveRecordStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveRecordStore struct {
	Inner  ClickReserveRecordStore
	Cache  *cache.TTLCache[*ClickReserveRecord]
	Hits   int
	Misses int
}

var _ ClickReserveRecordStore = (*CachedClickReserveRecordStore)(nil)

func (c *CachedClickReserveRecordStore) Find(code string) (*ClickReserveRecord, bool) {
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

func (c *CachedClickReserveRecordStore) Save(item *ClickReserveRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveRecordStore) List() []*ClickReserveRecord {
	return c.Inner.List()
}

func NewCachedClickReserveRecordStore(inner ClickReserveRecordStore, ttl int, clockValue clock.Clock) ClickReserveRecordStore {
	return &CachedClickReserveRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveRecordQuery selects click reserve records. Empty fields match all.
type ClickReserveRecordQuery struct {
	Category  string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *ClickReserveRecordQuery) Matches(item *ClickReserveRecord) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveRecordQuery) Apply(items []*ClickReserveRecord) []*ClickReserveRecord {
	matched := collections.Filter(items, func(candidate *ClickReserveRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveRecords(store ClickReserveRecordStore, query *ClickReserveRecordQuery) []*ClickReserveRecord {
	return query.Apply(store.List())
}

// ClickReserveRecordView how screens and exports show a click reserve record.
type ClickReserveRecordView struct {
	Code         string
	Title        string
	TimezoneText string
	Weight       string
	Category     string
	Visible      string
	Version      string
	EndsAt       string
	Minimum      string
	StatusLabel  string
}

func ToClickReserveRecordView(item *ClickReserveRecord) *ClickReserveRecordView {
	return &ClickReserveRecordView{
		Code:         item.Code,
		Title:        item.Title,
		TimezoneText: item.Timezone,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Category:     item.Category,
		Visible:      fmt.Sprintf("%v", item.Visible),
		Version:      strconv.Itoa(item.Version),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveRecordViews(items []*ClickReserveRecord) []*ClickReserveRecordView {
	views := []*ClickReserveRecordView{}
	for _, item := range items {
		views = append(views, ToClickReserveRecordView(item))
	}
	return views
}

func SumClickReserveRecordView(view *ClickReserveRecordView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedWeight + float64(parsedVersion) + float64(parsedEndsAt), nil
}

// ClickReserveRecordReport totals of click reserve records by category.
type ClickReserveRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveRecordReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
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

func BuildClickReserveRecordReport(title string, items []*ClickReserveRecord, clockValue clock.Clock) *ClickReserveRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ClickReserveRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveRecordService moves click reserve records through their life cycle and keeps a journal of what
// it did.
type ClickReserveRecordService struct {
	Store     ClickReserveRecordStore
	Validator *ClickReserveRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveRecordService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveRecordService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve record %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveRecordStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *ClickReserveRecordService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve record %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveRecordStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *ClickReserveRecordService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewClickReserveRecordService(store ClickReserveRecordStore, clockValue clock.Clock) *ClickReserveRecordService {
	return &ClickReserveRecordService{
		Store:     store,
		Validator: DefaultClickReserveRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeClickReserveRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClickReserveRecord names the band a click reserve record score falls in.
func ClassifyClickReserveRecord(score float64) string {
	if score < 59.7 {
		return "elevated"
	}
	if score < 69.1 {
		return "low"
	}
	return "ok"
}

func ClickReserveRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
