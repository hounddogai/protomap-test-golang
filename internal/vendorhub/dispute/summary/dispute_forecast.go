package summary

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

// DisputeForecastStatus where a dispute forecast is in its life cycle.
type DisputeForecastStatus string

const (
	DisputeForecastStatusDraft     DisputeForecastStatus = "draft"
	DisputeForecastStatusPending   DisputeForecastStatus = "pending"
	DisputeForecastStatusActive    DisputeForecastStatus = "active"
	DisputeForecastStatusSuspended DisputeForecastStatus = "suspended"
	DisputeForecastStatusClosed    DisputeForecastStatus = "closed"
)

// DisputeForecast is the record of a dispute forecast and its current status.
type DisputeForecast struct {
	Code         string
	Title        string
	OwnerID      string
	MarginRate   float64
	Sequence     int
	GraceDays    int
	UpdatedAt    int
	ShelfCode    string
	DiscountRate float64
	Revision     int
	Attempts     int
	Status       DisputeForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeForecast) IsTerminal() bool {
	switch d.Status {
	case DisputeForecastStatusClosed:
		return true
	}
	return false
}

func (d *DisputeForecast) CanMoveTo(next DisputeForecastStatus) bool {
	switch d.Status {
	case DisputeForecastStatusDraft:
		switch next {
		case DisputeForecastStatusPending:
			return true
		}
		return false
	case DisputeForecastStatusPending:
		return next == DisputeForecastStatusActive
	case DisputeForecastStatusActive:
		return next == DisputeForecastStatusSuspended || next == DisputeForecastStatusClosed
	case DisputeForecastStatusSuspended:
		switch next {
		case DisputeForecastStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeForecast) MoveTo(next DisputeForecastStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute forecast %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	d.Revision += 1
	return nil
}

func (d *DisputeForecast) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DisputeForecast) EffectiveLoad() float64 {
	return math.Round((float64(d.Sequence)+float64(d.Attempts))*100) / 100
}

func (d *DisputeForecast) Copy() *DisputeForecast {
	return &DisputeForecast{
		Code:         d.Code,
		Title:        d.Title,
		OwnerID:      d.OwnerID,
		MarginRate:   d.MarginRate,
		Sequence:     d.Sequence,
		GraceDays:    d.GraceDays,
		UpdatedAt:    d.UpdatedAt,
		ShelfCode:    d.ShelfCode,
		DiscountRate: d.DiscountRate,
		Revision:     d.Revision,
		Attempts:     d.Attempts,
		Status:       d.Status,
	}
}

func (d *DisputeForecast) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeForecast starts a dispute forecast in status draft.
func NewDisputeForecast(code string, title string) *DisputeForecast {
	return &DisputeForecast{
		Code:         code,
		Title:        title,
		OwnerID:      "",
		MarginRate:   0.0,
		Sequence:     0,
		GraceDays:    0,
		UpdatedAt:    0,
		ShelfCode:    "",
		DiscountRate: 0.0,
		Revision:     0,
		Attempts:     0,
		Status:       DisputeForecastStatusDraft,
	}
}

// DisputeForecastRule is a rule a dispute forecast must pass. Check returns its problems, or none.
type DisputeForecastRule interface {
	Check(item *DisputeForecast) []string
}

type DisputeForecastTitleLengthRule struct {
	MaxLength int
}

var _ DisputeForecastRule = (*DisputeForecastTitleLengthRule)(nil)

func (d *DisputeForecastTitleLengthRule) Check(item *DisputeForecast) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeForecastCodeLengthRule struct {
	MaxLength int
}

var _ DisputeForecastRule = (*DisputeForecastCodeLengthRule)(nil)

func (d *DisputeForecastCodeLengthRule) Check(item *DisputeForecast) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeForecastRequiredCodeRule struct {
	Message string
}

var _ DisputeForecastRule = (*DisputeForecastRequiredCodeRule)(nil)

func (d *DisputeForecastRequiredCodeRule) Check(item *DisputeForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeForecastValidator runs every rule of a dispute forecast.
type DisputeForecastValidator struct {
	Rules []DisputeForecastRule
}

func (d *DisputeForecastValidator) Validate(item *DisputeForecast) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeForecastValidator) RequireValid(item *DisputeForecast) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeForecastValidator) ValidateAll(items []*DisputeForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeForecastValidator() *DisputeForecastValidator {
	return &DisputeForecastValidator{
		Rules: []DisputeForecastRule{
			&DisputeForecastTitleLengthRule{MaxLength: 80},
			&DisputeForecastCodeLengthRule{MaxLength: 64},
			&DisputeForecastRequiredCodeRule{Message: "dispute forecast needs an entry"},
		},
	}
}

// DisputeForecastStore keeps dispute forecasts by code.
type DisputeForecastStore interface {
	Find(code string) (*DisputeForecast, bool)
	Save(item *DisputeForecast)
	Remove(code string) bool
	List() []*DisputeForecast
}

// MemoryDisputeForecastStore keeps records in memory, in the order they were first saved.
type MemoryDisputeForecastStore struct {
	Items map[string]*DisputeForecast
	Order []string
}

var _ DisputeForecastStore = (*MemoryDisputeForecastStore)(nil)

func (m *MemoryDisputeForecastStore) Find(code string) (*DisputeForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeForecastStore) Save(item *DisputeForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeForecastStore) Remove(code string) bool {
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

func (m *MemoryDisputeForecastStore) List() []*DisputeForecast {
	out := []*DisputeForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeForecastStore() DisputeForecastStore {
	return &MemoryDisputeForecastStore{Items: map[string]*DisputeForecast{}, Order: []string{}}
}

// CachedDisputeForecastStore serves reads from a short-lived cache in front of another store.
type CachedDisputeForecastStore struct {
	Inner  DisputeForecastStore
	Cache  *cache.TTLCache[*DisputeForecast]
	Hits   int
	Misses int
}

var _ DisputeForecastStore = (*CachedDisputeForecastStore)(nil)

func (c *CachedDisputeForecastStore) Find(code string) (*DisputeForecast, bool) {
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

func (c *CachedDisputeForecastStore) Save(item *DisputeForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeForecastStore) List() []*DisputeForecast {
	return c.Inner.List()
}

func NewCachedDisputeForecastStore(inner DisputeForecastStore, ttl int, clockValue clock.Clock) DisputeForecastStore {
	return &CachedDisputeForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeForecastQuery selects dispute forecasts. Empty fields match all.
type DisputeForecastQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (d *DisputeForecastQuery) Matches(item *DisputeForecast) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Revision < d.MinRevision {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeForecastQuery) Apply(items []*DisputeForecast) []*DisputeForecast {
	matched := collections.Filter(items, func(candidate *DisputeForecast) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeForecasts(store DisputeForecastStore, query *DisputeForecastQuery) []*DisputeForecast {
	return query.Apply(store.List())
}

// DisputeForecastReport totals of dispute forecasts by title.
type DisputeForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeForecastReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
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

func BuildDisputeForecastReport(title string, items []*DisputeForecast, clockValue clock.Clock) *DisputeForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &DisputeForecastReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeForecastService moves dispute forecasts through their life cycle and keeps a journal of what it did.
type DisputeForecastService struct {
	Store     DisputeForecastStore
	Validator *DisputeForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DisputeForecastService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeForecastService) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute forecast %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeForecastStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DisputeForecastService) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute forecast %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeForecastStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DisputeForecastService) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewDisputeForecastService(store DisputeForecastStore, clockValue clock.Clock) *DisputeForecastService {
	return &DisputeForecastService{
		Store:     store,
		Validator: DefaultDisputeForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeDisputeForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DisputeForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DisputeForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
