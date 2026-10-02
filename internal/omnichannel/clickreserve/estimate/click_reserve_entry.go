package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveEntryStatus where a click reserve entry is in its life cycle.
type ClickReserveEntryStatus string

const (
	ClickReserveEntryStatusIdle     ClickReserveEntryStatus = "idle"
	ClickReserveEntryStatusWarming  ClickReserveEntryStatus = "warming"
	ClickReserveEntryStatusReady    ClickReserveEntryStatus = "ready"
	ClickReserveEntryStatusDraining ClickReserveEntryStatus = "draining"
	ClickReserveEntryStatusStopped  ClickReserveEntryStatus = "stopped"
)

// ClickReserveEntry is a click reserve entry as the click reserve team keeps it.
type ClickReserveEntry struct {
	Code     string
	Title    string
	Minimum  float64
	Source   string
	PackSize int
	StoreID  string
	Status   ClickReserveEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveEntry) IsTerminal() bool {
	switch c.Status {
	case ClickReserveEntryStatusStopped:
		return true
	}
	return false
}

func (c *ClickReserveEntry) CanMoveTo(next ClickReserveEntryStatus) bool {
	switch c.Status {
	case ClickReserveEntryStatusIdle:
		return next == ClickReserveEntryStatusStopped
	case ClickReserveEntryStatusWarming:
		switch next {
		case ClickReserveEntryStatusReady, ClickReserveEntryStatusStopped:
			return true
		}
		return false
	case ClickReserveEntryStatusReady:
		return next == ClickReserveEntryStatusStopped
	case ClickReserveEntryStatusDraining:
		switch next {
		case ClickReserveEntryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveEntry) MoveTo(next ClickReserveEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveEntry) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ClickReserveEntry) NetLoad() float64 {
	return math.Round((float64(c.PackSize)-c.Minimum)*100) / 100
}

func (c *ClickReserveEntry) Copy() *ClickReserveEntry {
	return &ClickReserveEntry{
		Code:     c.Code,
		Title:    c.Title,
		Minimum:  c.Minimum,
		Source:   c.Source,
		PackSize: c.PackSize,
		StoreID:  c.StoreID,
		Status:   c.Status,
	}
}

func (c *ClickReserveEntry) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewClickReserveEntry starts a click reserve entry in status idle.
func NewClickReserveEntry(code string, title string) *ClickReserveEntry {
	return &ClickReserveEntry{
		Code:     code,
		Title:    title,
		Minimum:  0.0,
		Source:   "",
		PackSize: 0,
		StoreID:  "",
		Status:   ClickReserveEntryStatusIdle,
	}
}

// ClickReserveEntryRule is a rule a click reserve entry must pass. Check returns its problems, or none.
type ClickReserveEntryRule interface {
	Check(item *ClickReserveEntry) []string
}

type ClickReserveEntryStoreIDLengthRule struct {
	MaxLength int
}

var _ ClickReserveEntryRule = (*ClickReserveEntryStoreIDLengthRule)(nil)

func (c *ClickReserveEntryStoreIDLengthRule) Check(item *ClickReserveEntry) []string {
	size := len(item.StoreID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveEntryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveEntryRule = (*ClickReserveEntryMinimumRangeRule)(nil)

func (c *ClickReserveEntryMinimumRangeRule) Check(item *ClickReserveEntry) []string {
	value := item.Minimum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveEntryRequiredSourceRule struct {
	Message string
}

var _ ClickReserveEntryRule = (*ClickReserveEntryRequiredSourceRule)(nil)

func (c *ClickReserveEntryRequiredSourceRule) Check(item *ClickReserveEntry) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveEntryRequiredCodeRule struct {
	Message string
}

var _ ClickReserveEntryRule = (*ClickReserveEntryRequiredCodeRule)(nil)

func (c *ClickReserveEntryRequiredCodeRule) Check(item *ClickReserveEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveEntryCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveEntryRule = (*ClickReserveEntryCodePrefixRule)(nil)

func (c *ClickReserveEntryCodePrefixRule) Check(item *ClickReserveEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClickReserveEntryValidator runs every rule of a click reserve entry.
type ClickReserveEntryValidator struct {
	Rules []ClickReserveEntryRule
}

func (c *ClickReserveEntryValidator) Validate(item *ClickReserveEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveEntryValidator) RequireValid(item *ClickReserveEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveEntryValidator) ValidateAll(items []*ClickReserveEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveEntryValidator() *ClickReserveEntryValidator {
	return &ClickReserveEntryValidator{
		Rules: []ClickReserveEntryRule{
			&ClickReserveEntryStoreIDLengthRule{MaxLength: 64},
			&ClickReserveEntryMinimumRangeRule{Min: 3.8, Max: 2152.9},
			&ClickReserveEntryRequiredSourceRule{Message: "click reserve entry needs this field"},
			&ClickReserveEntryRequiredCodeRule{Message: "click reserve entry needs this field"},
			&ClickReserveEntryCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ClickReserveEntryStore keeps click reserve entries by code.
type ClickReserveEntryStore interface {
	Find(code string) (*ClickReserveEntry, bool)
	Save(item *ClickReserveEntry)
	Remove(code string) bool
	List() []*ClickReserveEntry
}

// MemoryClickReserveEntryStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveEntryStore struct {
	Items map[string]*ClickReserveEntry
	Order []string
}

var _ ClickReserveEntryStore = (*MemoryClickReserveEntryStore)(nil)

func (m *MemoryClickReserveEntryStore) Find(code string) (*ClickReserveEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveEntryStore) Save(item *ClickReserveEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveEntryStore) Remove(code string) bool {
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

func (m *MemoryClickReserveEntryStore) List() []*ClickReserveEntry {
	out := []*ClickReserveEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveEntryStore() ClickReserveEntryStore {
	return &MemoryClickReserveEntryStore{Items: map[string]*ClickReserveEntry{}, Order: []string{}}
}

// CachedClickReserveEntryStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveEntryStore struct {
	Inner  ClickReserveEntryStore
	Cache  *cache.TTLCache[*ClickReserveEntry]
	Hits   int
	Misses int
}

var _ ClickReserveEntryStore = (*CachedClickReserveEntryStore)(nil)

func (c *CachedClickReserveEntryStore) Find(code string) (*ClickReserveEntry, bool) {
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

func (c *CachedClickReserveEntryStore) Save(item *ClickReserveEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveEntryStore) List() []*ClickReserveEntry {
	return c.Inner.List()
}

func NewCachedClickReserveEntryStore(inner ClickReserveEntryStore, ttl int, clockValue clock.Clock) ClickReserveEntryStore {
	return &CachedClickReserveEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveEntryQuery selects click reserve entries. Empty fields match all.
type ClickReserveEntryQuery struct {
	Source      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (c *ClickReserveEntryQuery) Matches(item *ClickReserveEntry) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.PackSize < c.MinPackSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveEntryQuery) Apply(items []*ClickReserveEntry) []*ClickReserveEntry {
	matched := collections.Filter(items, func(candidate *ClickReserveEntry) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveEntries(store ClickReserveEntryStore, query *ClickReserveEntryQuery) []*ClickReserveEntry {
	return query.Apply(store.List())
}

// ClickReserveEntryModifier is one step of the click reserve entry calculation.
type ClickReserveEntryModifier interface {
	Describe() string
	Adjust(item *ClickReserveEntry, value float64) float64
}

type ClickReserveEntryPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveEntryModifier = (*ClickReserveEntryPackSizeOffsetAdjuster)(nil)

func (c *ClickReserveEntryPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", c.Weight)
}

func (c *ClickReserveEntryPackSizeOffsetAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	return value + float64(item.PackSize)*c.Weight
}

type SourceClickReserveEntryAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveEntryModifier = (*SourceClickReserveEntryAdjuster)(nil)

func (s *SourceClickReserveEntryAdjuster) Describe() string {
	return "by source"
}

func (s *SourceClickReserveEntryAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClickReserveEntryAdjuster struct {
	Cap float64
}

var _ ClickReserveEntryModifier = (*CapClickReserveEntryAdjuster)(nil)

func (c *CapClickReserveEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveEntryAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClickReserveEntryAdjuster struct {
	Step float64
}

var _ ClickReserveEntryModifier = (*RoundingClickReserveEntryAdjuster)(nil)

func (r *RoundingClickReserveEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveEntryAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentClickReserveEntryAdjuster struct {
	Percent float64
}

var _ ClickReserveEntryModifier = (*PercentClickReserveEntryAdjuster)(nil)

func (p *PercentClickReserveEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveEntryAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredClickReserveEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveEntryModifier = (*TieredClickReserveEntryAdjuster)(nil)

func (tcrea *TieredClickReserveEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrea.Bounds))
}

func (tcrea *TieredClickReserveEntryAdjuster) Adjust(item *ClickReserveEntry, value float64) float64 {
	for index := range len(tcrea.Bounds) {
		if value <= tcrea.Bounds[index] && index < len(tcrea.Rates) {
			return value * tcrea.Rates[index]
		}
	}
	return value
}

// ClickReserveEntryEngine runs the click reserve entry steps in order and keeps a trace of each.
type ClickReserveEntryEngine struct {
	Steps   []ClickReserveEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveEntryEngine) Price(item *ClickReserveEntry) float64 {
	current := item.NetLoad()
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

func (c *ClickReserveEntryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveEntryEngine) EvaluateAll(items []*ClickReserveEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveEntryEngine() *ClickReserveEntryEngine {
	return &ClickReserveEntryEngine{
		Steps: []ClickReserveEntryModifier{
			&ClickReserveEntryPackSizeOffsetAdjuster{Weight: 1.15},
			&SourceClickReserveEntryAdjuster{Factors: map[string]float64{"west": 1.17}},
			&CapClickReserveEntryAdjuster{Cap: 21252.0},
			&RoundingClickReserveEntryAdjuster{Step: 0.05},
			&PercentClickReserveEntryAdjuster{Percent: 16.1},
			&TieredClickReserveEntryAdjuster{Bounds: []float64{7837.0, 8096.0}, Rates: []float64{0.95, 1.05}},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 32552.3,
	}
}

// ClickReserveEntryView how screens and exports show a click reserve entry.
type ClickReserveEntryView struct {
	CodeText    string
	Title       string
	Minimum     string
	Source      string
	PackSize    string
	StoreID     string
	StatusLabel string
}

func ToClickReserveEntryView(item *ClickReserveEntry) *ClickReserveEntryView {
	return &ClickReserveEntryView{
		CodeText:    item.Code,
		Title:       item.Title,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Source:      item.Source,
		PackSize:    strconv.Itoa(item.PackSize),
		StoreID:     item.StoreID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveEntryViews(items []*ClickReserveEntry) []*ClickReserveEntryView {
	views := []*ClickReserveEntryView{}
	for _, item := range items {
		views = append(views, ToClickReserveEntryView(item))
	}
	return views
}

func SumClickReserveEntryView(view *ClickReserveEntryView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedMinimum + float64(parsedPackSize), nil
}

// ClickReserveEntryService moves click reserve entries through their life cycle and keeps a journal of what
// it did.
type ClickReserveEntryService struct {
	Store     ClickReserveEntryStore
	Validator *ClickReserveEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveEntryEngine
}

func (c *ClickReserveEntryService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveEntryService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve entry %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveEntryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *ClickReserveEntryService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve entry %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveEntryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *ClickReserveEntryService) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve entry %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveEntryService) ReviewStale(cutoff int) int {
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

func NewClickReserveEntryService(store ClickReserveEntryStore, clockValue clock.Clock) *ClickReserveEntryService {
	return &ClickReserveEntryService{
		Store:     store,
		Validator: DefaultClickReserveEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveEntryEngine(),
	}
}

// NormalizeClickReserveEntryCode puts a click reserve entry code in its canonical CRE- form.
func NormalizeClickReserveEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRE-") {
		return clean
	}
	return fmt.Sprintf("CRE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClickReserveEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClickReserveEntryBudgetFit counts how many amounts fit in a budget of 5272.0, in order.
func ClickReserveEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5272.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeClickReserveEntry runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveEntry() int {
	policy := retry.DefaultPolicy("click-reserve-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
