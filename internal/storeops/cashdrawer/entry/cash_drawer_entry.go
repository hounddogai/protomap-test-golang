// Package entry holds the cash drawer entry records of storeops's cash drawer work, and the rules, stores,
// and calculations around them.
package entry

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

// CashDrawerEntryStatus where a cash drawer entry is in its life cycle.
type CashDrawerEntryStatus string

const (
	CashDrawerEntryStatusRequested CashDrawerEntryStatus = "requested"
	CashDrawerEntryStatusGranted   CashDrawerEntryStatus = "granted"
	CashDrawerEntryStatusRevoked   CashDrawerEntryStatus = "revoked"
	CashDrawerEntryStatusExpired   CashDrawerEntryStatus = "expired"
)

// CashDrawerEntry is a cash drawer entry. Its code is unique within a tenant.
type CashDrawerEntry struct {
	Code            string
	Label           string
	GraceDays       int
	DurationMinutes int
	Ratio           float64
	ExternalRef     string
	StoreID         string
	Brand           string
	Visible         bool
	Attributes      map[string]string
	Status          CashDrawerEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerEntry) IsTerminal() bool {
	switch c.Status {
	case CashDrawerEntryStatusExpired:
		return true
	}
	return false
}

func (c *CashDrawerEntry) CanMoveTo(next CashDrawerEntryStatus) bool {
	switch c.Status {
	case CashDrawerEntryStatusRequested:
		return next == CashDrawerEntryStatusRevoked || next == CashDrawerEntryStatusExpired
	case CashDrawerEntryStatusGranted:
		return next == CashDrawerEntryStatusRevoked
	case CashDrawerEntryStatusRevoked:
		return next == CashDrawerEntryStatusExpired
	}
	return false
}

func (c *CashDrawerEntry) MoveTo(next CashDrawerEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer entry", c.Code)
}

func (c *CashDrawerEntry) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CashDrawerEntry) EffectiveTotal() float64 {
	return math.Round(float64(c.DurationMinutes)*float64(c.GraceDays)*100) / 100
}

func (c *CashDrawerEntry) Copy() *CashDrawerEntry {
	return &CashDrawerEntry{
		Code:            c.Code,
		Label:           c.Label,
		GraceDays:       c.GraceDays,
		DurationMinutes: c.DurationMinutes,
		Ratio:           c.Ratio,
		ExternalRef:     c.ExternalRef,
		StoreID:         c.StoreID,
		Brand:           c.Brand,
		Visible:         c.Visible,
		Attributes:      c.Attributes,
		Status:          c.Status,
	}
}

func (c *CashDrawerEntry) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerEntry starts a cash drawer entry in status requested.
func NewCashDrawerEntry(code string, label string) *CashDrawerEntry {
	return &CashDrawerEntry{
		Code:            code,
		Label:           label,
		GraceDays:       0,
		DurationMinutes: 0,
		Ratio:           0.0,
		ExternalRef:     "",
		StoreID:         "",
		Brand:           "",
		Visible:         false,
		Attributes:      map[string]string{},
		Status:          CashDrawerEntryStatusRequested,
	}
}

// CashDrawerEntryRule is a rule a cash drawer entry must pass. Check returns its problems, or none.
type CashDrawerEntryRule interface {
	Check(item *CashDrawerEntry) []string
}

type CashDrawerEntryStoreIDLengthRule struct {
	MaxLength int
}

var _ CashDrawerEntryRule = (*CashDrawerEntryStoreIDLengthRule)(nil)

func (c *CashDrawerEntryStoreIDLengthRule) Check(item *CashDrawerEntry) []string {
	size := len(item.StoreID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerEntryDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerEntryRule = (*CashDrawerEntryDurationMinutesRangeRule)(nil)

func (c *CashDrawerEntryDurationMinutesRangeRule) Check(item *CashDrawerEntry) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerEntryAllowedBrandRule struct {
	Allowed []string
}

var _ CashDrawerEntryRule = (*CashDrawerEntryAllowedBrandRule)(nil)

func (c *CashDrawerEntryAllowedBrandRule) Check(item *CashDrawerEntry) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is inconsistent", item.Brand)}
	}
	return []string{}
}

// CashDrawerEntryValidator runs every rule of a cash drawer entry.
type CashDrawerEntryValidator struct {
	Rules []CashDrawerEntryRule
}

func (c *CashDrawerEntryValidator) Validate(item *CashDrawerEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerEntryValidator) RequireValid(item *CashDrawerEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerEntryValidator) ValidateAll(items []*CashDrawerEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerEntryValidator() *CashDrawerEntryValidator {
	return &CashDrawerEntryValidator{
		Rules: []CashDrawerEntryRule{
			&CashDrawerEntryStoreIDLengthRule{MaxLength: 86400},
			&CashDrawerEntryDurationMinutesRangeRule{Min: 16, Max: 120},
			&CashDrawerEntryAllowedBrandRule{Allowed: []string{"pending", "tiered", "capped"}},
		},
	}
}

// CashDrawerEntryStore keeps cash drawer entries by code.
type CashDrawerEntryStore interface {
	Find(code string) (*CashDrawerEntry, bool)
	Save(item *CashDrawerEntry)
	Remove(code string) bool
	List() []*CashDrawerEntry
}

// MemoryCashDrawerEntryStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerEntryStore struct {
	Items map[string]*CashDrawerEntry
	Order []string
}

var _ CashDrawerEntryStore = (*MemoryCashDrawerEntryStore)(nil)

func (m *MemoryCashDrawerEntryStore) Find(code string) (*CashDrawerEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerEntryStore) Save(item *CashDrawerEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerEntryStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerEntryStore) List() []*CashDrawerEntry {
	out := []*CashDrawerEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerEntryStore() CashDrawerEntryStore {
	return &MemoryCashDrawerEntryStore{Items: map[string]*CashDrawerEntry{}, Order: []string{}}
}

// CachedCashDrawerEntryStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerEntryStore struct {
	Inner  CashDrawerEntryStore
	Cache  *cache.TTLCache[*CashDrawerEntry]
	Hits   int
	Misses int
}

var _ CashDrawerEntryStore = (*CachedCashDrawerEntryStore)(nil)

func (c *CachedCashDrawerEntryStore) Find(code string) (*CashDrawerEntry, bool) {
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

func (c *CachedCashDrawerEntryStore) Save(item *CashDrawerEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerEntryStore) List() []*CashDrawerEntry {
	return c.Inner.List()
}

func NewCachedCashDrawerEntryStore(inner CashDrawerEntryStore, ttl int, clockValue clock.Clock) CashDrawerEntryStore {
	return &CachedCashDrawerEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerEntryQuery selects cash drawer entries. Empty fields match all.
type CashDrawerEntryQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *CashDrawerEntryQuery) Matches(item *CashDrawerEntry) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerEntryQuery) Apply(items []*CashDrawerEntry) []*CashDrawerEntry {
	matched := collections.Filter(items, func(candidate *CashDrawerEntry) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerEntries(store CashDrawerEntryStore, query *CashDrawerEntryQuery) []*CashDrawerEntry {
	return query.Apply(store.List())
}

// CashDrawerEntryFactor is one step of the cash drawer entry calculation.
type CashDrawerEntryFactor interface {
	Describe() string
	Adjust(item *CashDrawerEntry, value float64) float64
}

type PercentCashDrawerEntryAdjuster struct {
	Percent float64
}

var _ CashDrawerEntryFactor = (*PercentCashDrawerEntryAdjuster)(nil)

func (p *PercentCashDrawerEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerEntryAdjuster) Adjust(item *CashDrawerEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCashDrawerEntryAdjuster struct {
	Minimum float64
}

var _ CashDrawerEntryFactor = (*MinimumCashDrawerEntryAdjuster)(nil)

func (m *MinimumCashDrawerEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerEntryAdjuster) Adjust(item *CashDrawerEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCashDrawerEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerEntryFactor = (*FlaggedCashDrawerEntryAdjuster)(nil)

func (f *FlaggedCashDrawerEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerEntryAdjuster) Adjust(item *CashDrawerEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCashDrawerEntryAdjuster struct {
	Cap float64
}

var _ CashDrawerEntryFactor = (*CapCashDrawerEntryAdjuster)(nil)

func (c *CapCashDrawerEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerEntryAdjuster) Adjust(item *CashDrawerEntry, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCashDrawerEntryAdjuster struct {
	Step float64
}

var _ CashDrawerEntryFactor = (*RoundingCashDrawerEntryAdjuster)(nil)

func (r *RoundingCashDrawerEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerEntryAdjuster) Adjust(item *CashDrawerEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CashDrawerEntryEngine runs the cash drawer entry steps in order and keeps a trace of each.
type CashDrawerEntryEngine struct {
	Steps   []CashDrawerEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerEntryEngine) Run(item *CashDrawerEntry) float64 {
	current := item.EffectiveTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CashDrawerEntryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerEntryEngine) EvaluateAll(items []*CashDrawerEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCashDrawerEntryEngine(flagsValue *flags.Registry) *CashDrawerEntryEngine {
	return &CashDrawerEntryEngine{
		Steps: []CashDrawerEntryFactor{
			&PercentCashDrawerEntryAdjuster{Percent: 0.1},
			&MinimumCashDrawerEntryAdjuster{Minimum: 20.1},
			&FlaggedCashDrawerEntryAdjuster{Flags: flagsValue, Flag: "cash-drawer-entry-rolling", Percent: 1.0},
			&CapCashDrawerEntryAdjuster{Cap: 41873.0},
			&RoundingCashDrawerEntryAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 3308.1,
	}
}

// CashDrawerEntryView how screens and exports show a cash drawer entry.
type CashDrawerEntryView struct {
	Code            string
	LabelText       string
	GraceDaysText   string
	DurationMinutes string
	RatioText       string
	ExternalRef     string
	StoreID         string
	Brand           string
	VisibleText     string
	StatusLabel     string
}

func ToCashDrawerEntryView(item *CashDrawerEntry) *CashDrawerEntryView {
	return &CashDrawerEntryView{
		Code:            text.Truncate(item.Code, 40),
		LabelText:       text.Truncate(item.Label, 80),
		GraceDaysText:   strconv.Itoa(item.GraceDays),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		RatioText:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExternalRef:     text.Truncate(item.ExternalRef, 64),
		StoreID:         item.StoreID,
		Brand:           item.Brand,
		VisibleText:     fmt.Sprintf("%v", item.Visible),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerEntryViews(items []*CashDrawerEntry) []*CashDrawerEntryView {
	views := []*CashDrawerEntryView{}
	for _, item := range items {
		views = append(views, ToCashDrawerEntryView(item))
	}
	return views
}

func SumCashDrawerEntryView(view *CashDrawerEntryView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedDurationMinutes) + parsedRatio, nil
}

// CashDrawerEntryCoordinator moves cash drawer entries through their life cycle and keeps a journal of what
// it did.
type CashDrawerEntryCoordinator struct {
	Store     CashDrawerEntryStore
	Validator *CashDrawerEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerEntryEngine
}

func (c *CashDrawerEntryCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerEntryCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer entry %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerEntryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CashDrawerEntryCoordinator) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer entry %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerEntryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CashDrawerEntryCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer entry %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerEntryCoordinator) ReviewStale(cutoff int) int {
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

func NewCashDrawerEntryCoordinator(store CashDrawerEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *CashDrawerEntryCoordinator {
	return &CashDrawerEntryCoordinator{
		Store:     store,
		Validator: DefaultCashDrawerEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerEntryEngine(flagsValue),
	}
}

func MergeCashDrawerEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CashDrawerEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func CashDrawerEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyCashDrawerEntry names the band a cash drawer entry score falls in.
func ClassifyCashDrawerEntry(score float64) string {
	if score < 34.3 {
		return "elevated"
	}
	if score < 55.0 {
		return "high"
	}
	return "ok"
}
