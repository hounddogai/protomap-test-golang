// Package manifest holds the markdown manifest records of storeops's markdown work, and the rules, stores,
// and calculations around them.
package manifest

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

// MarkdownManifestStatus where a markdown manifest is in its life cycle.
type MarkdownManifestStatus string

const (
	MarkdownManifestStatusPlanned    MarkdownManifestStatus = "planned"
	MarkdownManifestStatusScheduled  MarkdownManifestStatus = "scheduled"
	MarkdownManifestStatusInProgress MarkdownManifestStatus = "in_progress"
	MarkdownManifestStatusCompleted  MarkdownManifestStatus = "completed"
	MarkdownManifestStatusCancelled  MarkdownManifestStatus = "cancelled"
)

// MarkdownManifest is the record of a markdown manifest and its current status.
type MarkdownManifest struct {
	Code       string
	Title      string
	Archived   bool
	Aisle      string
	Label      string
	Brand      string
	BasketSize int
	Status     MarkdownManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownManifest) IsTerminal() bool {
	switch m.Status {
	case MarkdownManifestStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownManifest) CanMoveTo(next MarkdownManifestStatus) bool {
	switch m.Status {
	case MarkdownManifestStatusPlanned:
		switch next {
		case MarkdownManifestStatusCancelled:
			return true
		}
		return false
	case MarkdownManifestStatusScheduled:
		switch next {
		case MarkdownManifestStatusInProgress:
			return true
		}
		return false
	case MarkdownManifestStatusInProgress:
		switch next {
		case MarkdownManifestStatusCompleted, MarkdownManifestStatusCancelled:
			return true
		}
		return false
	case MarkdownManifestStatusCompleted:
		switch next {
		case MarkdownManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownManifest) MoveTo(next MarkdownManifestStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown manifest %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownManifest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *MarkdownManifest) MeasuredValue() float64 {
	return float64(m.BasketSize)
}

func (m *MarkdownManifest) Copy() *MarkdownManifest {
	return &MarkdownManifest{
		Code:       m.Code,
		Title:      m.Title,
		Archived:   m.Archived,
		Aisle:      m.Aisle,
		Label:      m.Label,
		Brand:      m.Brand,
		BasketSize: m.BasketSize,
		Status:     m.Status,
	}
}

func (m *MarkdownManifest) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewMarkdownManifest starts a markdown manifest in status planned.
func NewMarkdownManifest(code string, title string) *MarkdownManifest {
	return &MarkdownManifest{
		Code:       code,
		Title:      title,
		Archived:   false,
		Aisle:      "",
		Label:      "",
		Brand:      "",
		BasketSize: 0,
		Status:     MarkdownManifestStatusPlanned,
	}
}

// MarkdownManifestRule is a rule a markdown manifest must pass. Check returns its problems, or none.
type MarkdownManifestRule interface {
	Check(item *MarkdownManifest) []string
}

type MarkdownManifestTitleLengthRule struct {
	MaxLength int
}

var _ MarkdownManifestRule = (*MarkdownManifestTitleLengthRule)(nil)

func (m *MarkdownManifestTitleLengthRule) Check(item *MarkdownManifest) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownManifestArchivedGuardRule struct {
	Limit int
}

var _ MarkdownManifestRule = (*MarkdownManifestArchivedGuardRule)(nil)

func (m *MarkdownManifestArchivedGuardRule) Check(item *MarkdownManifest) []string {
	if item.Archived && item.BasketSize > m.Limit {
		return []string{fmt.Sprintf("basket size %v exceeds %v while archived", item.BasketSize, m.Limit)}
	}
	return []string{}
}

type MarkdownManifestCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownManifestRule = (*MarkdownManifestCodeLengthRule)(nil)

func (m *MarkdownManifestCodeLengthRule) Check(item *MarkdownManifest) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownManifestAisleLengthRule struct {
	MaxLength int
}

var _ MarkdownManifestRule = (*MarkdownManifestAisleLengthRule)(nil)

func (m *MarkdownManifestAisleLengthRule) Check(item *MarkdownManifest) []string {
	size := len(item.Aisle)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownManifestValidator runs every rule of a markdown manifest.
type MarkdownManifestValidator struct {
	Rules []MarkdownManifestRule
}

func (m *MarkdownManifestValidator) Validate(item *MarkdownManifest) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownManifestValidator) RequireValid(item *MarkdownManifest) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownManifestValidator) ValidateAll(items []*MarkdownManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownManifestValidator() *MarkdownManifestValidator {
	return &MarkdownManifestValidator{
		Rules: []MarkdownManifestRule{
			&MarkdownManifestTitleLengthRule{MaxLength: 3600},
			&MarkdownManifestArchivedGuardRule{Limit: 3600},
			&MarkdownManifestCodeLengthRule{MaxLength: 86400},
			&MarkdownManifestAisleLengthRule{MaxLength: 86400},
		},
	}
}

// MarkdownManifestStore keeps markdown manifests by code.
type MarkdownManifestStore interface {
	Find(code string) (*MarkdownManifest, bool)
	Save(item *MarkdownManifest)
	Remove(code string) bool
	List() []*MarkdownManifest
}

// MemoryMarkdownManifestStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownManifestStore struct {
	Items map[string]*MarkdownManifest
	Order []string
}

var _ MarkdownManifestStore = (*MemoryMarkdownManifestStore)(nil)

func (m *MemoryMarkdownManifestStore) Find(code string) (*MarkdownManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownManifestStore) Save(item *MarkdownManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownManifestStore) Remove(code string) bool {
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

func (m *MemoryMarkdownManifestStore) List() []*MarkdownManifest {
	out := []*MarkdownManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownManifestStore() MarkdownManifestStore {
	return &MemoryMarkdownManifestStore{Items: map[string]*MarkdownManifest{}, Order: []string{}}
}

// CachedMarkdownManifestStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownManifestStore struct {
	Inner  MarkdownManifestStore
	Cache  *cache.TTLCache[*MarkdownManifest]
	Hits   int
	Misses int
}

var _ MarkdownManifestStore = (*CachedMarkdownManifestStore)(nil)

func (c *CachedMarkdownManifestStore) Find(code string) (*MarkdownManifest, bool) {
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

func (c *CachedMarkdownManifestStore) Save(item *MarkdownManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownManifestStore) List() []*MarkdownManifest {
	return c.Inner.List()
}

func NewCachedMarkdownManifestStore(inner MarkdownManifestStore, ttl int, clockValue clock.Clock) MarkdownManifestStore {
	return &CachedMarkdownManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownManifestQuery selects markdown manifests. Empty fields match all.
type MarkdownManifestQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (m *MarkdownManifestQuery) Matches(item *MarkdownManifest) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.BasketSize < m.MinBasketSize {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownManifestQuery) Apply(items []*MarkdownManifest) []*MarkdownManifest {
	matched := collections.Filter(items, func(candidate *MarkdownManifest) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownManifests(store MarkdownManifestStore, query *MarkdownManifestQuery) []*MarkdownManifest {
	return query.Apply(store.List())
}

// MarkdownManifestAdjuster is one step of the markdown manifest calculation.
type MarkdownManifestAdjuster interface {
	Describe() string
	Adjust(item *MarkdownManifest, value float64) float64
}

type MarkdownManifestBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownManifestAdjuster = (*MarkdownManifestBasketSizeOffsetAdjuster)(nil)

func (m *MarkdownManifestBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", m.Weight)
}

func (m *MarkdownManifestBasketSizeOffsetAdjuster) Adjust(item *MarkdownManifest, value float64) float64 {
	return value + float64(item.BasketSize)*m.Weight
}

type FlaggedMarkdownManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownManifestAdjuster = (*FlaggedMarkdownManifestAdjuster)(nil)

func (f *FlaggedMarkdownManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownManifestAdjuster) Adjust(item *MarkdownManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentMarkdownManifestAdjuster struct {
	Percent float64
}

var _ MarkdownManifestAdjuster = (*PercentMarkdownManifestAdjuster)(nil)

func (p *PercentMarkdownManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownManifestAdjuster) Adjust(item *MarkdownManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// MarkdownManifestEngine runs the markdown manifest steps in order and keeps a trace of each.
type MarkdownManifestEngine struct {
	Steps   []MarkdownManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownManifestEngine) Price(item *MarkdownManifest) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownManifestEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownManifestEngine) EvaluateAll(items []*MarkdownManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownManifestEngine(flagsValue *flags.Registry) *MarkdownManifestEngine {
	return &MarkdownManifestEngine{
		Steps: []MarkdownManifestAdjuster{
			&MarkdownManifestBasketSizeOffsetAdjuster{Weight: 1.84},
			&FlaggedMarkdownManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-manifest-regional",
				Percent: -8.0,
			},
			&PercentMarkdownManifestAdjuster{Percent: 14.3},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 42571.7,
	}
}

// MarkdownManifestView how screens and exports show a markdown manifest.
type MarkdownManifestView struct {
	Code        string
	Title       string
	Archived    string
	Aisle       string
	Label       string
	Brand       string
	BasketSize  string
	StatusLabel string
}

func ToMarkdownManifestView(item *MarkdownManifest) *MarkdownManifestView {
	return &MarkdownManifestView{
		Code:        item.Code,
		Title:       item.Title,
		Archived:    fmt.Sprintf("%v", item.Archived),
		Aisle:       item.Aisle,
		Label:       text.Truncate(item.Label, 120),
		Brand:       item.Brand,
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownManifestViews(items []*MarkdownManifest) []*MarkdownManifestView {
	views := []*MarkdownManifestView{}
	for _, item := range items {
		views = append(views, ToMarkdownManifestView(item))
	}
	return views
}

func SumMarkdownManifestView(view *MarkdownManifestView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// MarkdownManifestDesk moves markdown manifests through their life cycle and keeps a journal of what it did.
type MarkdownManifestDesk struct {
	Store     MarkdownManifestStore
	Validator *MarkdownManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownManifestEngine
}

func (m *MarkdownManifestDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownManifestDesk) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown manifest %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownManifestDesk) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown manifest %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownManifestDesk) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown manifest %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownManifestDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownManifestDesk(store MarkdownManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownManifestDesk {
	return &MarkdownManifestDesk{
		Store:     store,
		Validator: DefaultMarkdownManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownManifestEngine(flagsValue),
	}
}

func MarkdownManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.01
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MarkdownManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MarkdownManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
