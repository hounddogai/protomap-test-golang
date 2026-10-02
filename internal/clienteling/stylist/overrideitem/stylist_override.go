// Package overrideitem holds the stylist override records of clienteling's stylist work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistOverrideStatus where a stylist override is in its life cycle.
type StylistOverrideStatus string

const (
	StylistOverrideStatusIdle     StylistOverrideStatus = "idle"
	StylistOverrideStatusWarming  StylistOverrideStatus = "warming"
	StylistOverrideStatusReady    StylistOverrideStatus = "ready"
	StylistOverrideStatusDraining StylistOverrideStatus = "draining"
	StylistOverrideStatusStopped  StylistOverrideStatus = "stopped"
)

// StylistOverride is one stylist override, with what the planners need to act on it.
type StylistOverride struct {
	Code         string
	Name         string
	Currency     string
	ReorderPoint int
	Approved     bool
	Status       StylistOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistOverride) IsTerminal() bool {
	switch s.Status {
	case StylistOverrideStatusStopped:
		return true
	}
	return false
}

func (s *StylistOverride) CanMoveTo(next StylistOverrideStatus) bool {
	switch s.Status {
	case StylistOverrideStatusIdle:
		switch next {
		case StylistOverrideStatusReady, StylistOverrideStatusDraining:
			return true
		}
		return false
	case StylistOverrideStatusWarming:
		return next == StylistOverrideStatusReady || next == StylistOverrideStatusStopped
	case StylistOverrideStatusReady:
		switch next {
		case StylistOverrideStatusStopped:
			return true
		}
		return false
	case StylistOverrideStatusDraining:
		switch next {
		case StylistOverrideStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StylistOverride) MoveTo(next StylistOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistOverride) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *StylistOverride) MeasuredValue() float64 {
	return float64(s.ReorderPoint)
}

func (s *StylistOverride) Copy() *StylistOverride {
	return &StylistOverride{
		Code:         s.Code,
		Name:         s.Name,
		Currency:     s.Currency,
		ReorderPoint: s.ReorderPoint,
		Approved:     s.Approved,
		Status:       s.Status,
	}
}

func (s *StylistOverride) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistOverride starts a stylist override in status idle.
func NewStylistOverride(code string, name string) *StylistOverride {
	return &StylistOverride{
		Code:         code,
		Name:         name,
		Currency:     "",
		ReorderPoint: 0,
		Approved:     false,
		Status:       StylistOverrideStatusIdle,
	}
}

// StylistOverrideRule is a rule a stylist override must pass. Check returns its problems, or none.
type StylistOverrideRule interface {
	Check(item *StylistOverride) []string
}

type StylistOverrideRequiredNameRule struct {
	Message string
}

var _ StylistOverrideRule = (*StylistOverrideRequiredNameRule)(nil)

func (s *StylistOverrideRequiredNameRule) Check(item *StylistOverride) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistOverrideCodePrefixRule struct {
	Prefix string
}

var _ StylistOverrideRule = (*StylistOverrideCodePrefixRule)(nil)

func (s *StylistOverrideCodePrefixRule) Check(item *StylistOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistOverrideNameLengthRule struct {
	MaxLength int
}

var _ StylistOverrideRule = (*StylistOverrideNameLengthRule)(nil)

func (s *StylistOverrideNameLengthRule) Check(item *StylistOverride) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistOverrideApprovedGuardRule struct {
	Limit int
}

var _ StylistOverrideRule = (*StylistOverrideApprovedGuardRule)(nil)

func (s *StylistOverrideApprovedGuardRule) Check(item *StylistOverride) []string {
	if item.Approved && item.ReorderPoint > s.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while approved", item.ReorderPoint, s.Limit)}
	}
	return []string{}
}

type StylistOverrideCodeLengthRule struct {
	MaxLength int
}

var _ StylistOverrideRule = (*StylistOverrideCodeLengthRule)(nil)

func (s *StylistOverrideCodeLengthRule) Check(item *StylistOverride) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistOverrideValidator runs every rule of a stylist override.
type StylistOverrideValidator struct {
	Rules []StylistOverrideRule
}

func (s *StylistOverrideValidator) Validate(item *StylistOverride) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistOverrideValidator) RequireValid(item *StylistOverride) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistOverrideValidator) ValidateAll(items []*StylistOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistOverrideValidator() *StylistOverrideValidator {
	return &StylistOverrideValidator{
		Rules: []StylistOverrideRule{
			&StylistOverrideRequiredNameRule{Message: "stylist override needs this field"},
			&StylistOverrideCodePrefixRule{Prefix: "OPS"},
			&StylistOverrideNameLengthRule{MaxLength: 3600},
			&StylistOverrideApprovedGuardRule{Limit: 120},
			&StylistOverrideCodeLengthRule{MaxLength: 64},
		},
	}
}

// StylistOverrideStore keeps stylist overrides by code.
type StylistOverrideStore interface {
	Find(code string) (*StylistOverride, bool)
	Save(item *StylistOverride)
	Remove(code string) bool
	List() []*StylistOverride
}

// MemoryStylistOverrideStore keeps records in memory, in the order they were first saved.
type MemoryStylistOverrideStore struct {
	Items map[string]*StylistOverride
	Order []string
}

var _ StylistOverrideStore = (*MemoryStylistOverrideStore)(nil)

func (m *MemoryStylistOverrideStore) Find(code string) (*StylistOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistOverrideStore) Save(item *StylistOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistOverrideStore) Remove(code string) bool {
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

func (m *MemoryStylistOverrideStore) List() []*StylistOverride {
	out := []*StylistOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistOverrideStore() StylistOverrideStore {
	return &MemoryStylistOverrideStore{Items: map[string]*StylistOverride{}, Order: []string{}}
}

// CachedStylistOverrideStore serves reads from a short-lived cache in front of another store.
type CachedStylistOverrideStore struct {
	Inner  StylistOverrideStore
	Cache  *cache.TTLCache[*StylistOverride]
	Hits   int
	Misses int
}

var _ StylistOverrideStore = (*CachedStylistOverrideStore)(nil)

func (c *CachedStylistOverrideStore) Find(code string) (*StylistOverride, bool) {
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

func (c *CachedStylistOverrideStore) Save(item *StylistOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistOverrideStore) List() []*StylistOverride {
	return c.Inner.List()
}

func NewCachedStylistOverrideStore(inner StylistOverrideStore, ttl int, clockValue clock.Clock) StylistOverrideStore {
	return &CachedStylistOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistOverrideQuery selects stylist overrides. Empty fields match all.
type StylistOverrideQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *StylistOverrideQuery) Matches(item *StylistOverride) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistOverrideQuery) Apply(items []*StylistOverride) []*StylistOverride {
	matched := collections.Filter(items, func(candidate *StylistOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistOverrides(store StylistOverrideStore, query *StylistOverrideQuery) []*StylistOverride {
	return query.Apply(store.List())
}

// StylistOverrideFactor is one step of the stylist override calculation.
type StylistOverrideFactor interface {
	Describe() string
	Adjust(item *StylistOverride, value float64) float64
}

type RoundingStylistOverrideAdjuster struct {
	Step float64
}

var _ StylistOverrideFactor = (*RoundingStylistOverrideAdjuster)(nil)

func (r *RoundingStylistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistOverrideAdjuster) Adjust(item *StylistOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapStylistOverrideAdjuster struct {
	Cap float64
}

var _ StylistOverrideFactor = (*CapStylistOverrideAdjuster)(nil)

func (c *CapStylistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistOverrideAdjuster) Adjust(item *StylistOverride, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedStylistOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistOverrideFactor = (*FlaggedStylistOverrideAdjuster)(nil)

func (f *FlaggedStylistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistOverrideAdjuster) Adjust(item *StylistOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type StylistOverrideReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ StylistOverrideFactor = (*StylistOverrideReorderPointOffsetAdjuster)(nil)

func (s *StylistOverrideReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", s.Weight)
}

func (s *StylistOverrideReorderPointOffsetAdjuster) Adjust(item *StylistOverride, value float64) float64 {
	return value + float64(item.ReorderPoint)*s.Weight
}

type MinimumStylistOverrideAdjuster struct {
	Minimum float64
}

var _ StylistOverrideFactor = (*MinimumStylistOverrideAdjuster)(nil)

func (m *MinimumStylistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistOverrideAdjuster) Adjust(item *StylistOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StylistOverrideEngine runs the stylist override steps in order and keeps a trace of each.
type StylistOverrideEngine struct {
	Steps   []StylistOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistOverrideEngine) Run(item *StylistOverride) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistOverrideEngine) EvaluateAll(items []*StylistOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStylistOverrideEngine(flagsValue *flags.Registry) *StylistOverrideEngine {
	return &StylistOverrideEngine{
		Steps: []StylistOverrideFactor{
			&RoundingStylistOverrideAdjuster{Step: 1.0},
			&CapStylistOverrideAdjuster{Cap: 915.0},
			&FlaggedStylistOverrideAdjuster{Flags: flagsValue, Flag: "stylist-override-weighted", Percent: 4.9},
			&StylistOverrideReorderPointOffsetAdjuster{Weight: 0.86},
			&MinimumStylistOverrideAdjuster{Minimum: 11.7},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 75035.1,
	}
}

// StylistOverrideView how screens and exports show a stylist override.
type StylistOverrideView struct {
	Code         string
	Name         string
	Currency     string
	ReorderPoint string
	Approved     string
	StatusLabel  string
}

func ToStylistOverrideView(item *StylistOverride) *StylistOverrideView {
	return &StylistOverrideView{
		Code:         text.Truncate(item.Code, 40),
		Name:         text.Truncate(item.Name, 80),
		Currency:     text.Truncate(item.Currency, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Approved:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistOverrideViews(items []*StylistOverride) []*StylistOverrideView {
	views := []*StylistOverrideView{}
	for _, item := range items {
		views = append(views, ToStylistOverrideView(item))
	}
	return views
}

func SumStylistOverrideView(view *StylistOverrideView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedReorderPoint), nil
}

// StylistOverrideReport totals of stylist overrides by name.
type StylistOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistOverrideReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistOverrideReport(title string, items []*StylistOverride, clockValue clock.Clock) *StylistOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &StylistOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistOverrideCoordinator moves stylist overrides through their life cycle and keeps a journal of what it
// did.
type StylistOverrideCoordinator struct {
	Store     StylistOverrideStore
	Validator *StylistOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistOverrideEngine
}

func (s *StylistOverrideCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistOverrideCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist override %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistOverrideStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *StylistOverrideCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist override %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistOverrideStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *StylistOverrideCoordinator) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist override %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistOverrideCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewStylistOverrideCoordinator(store StylistOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *StylistOverrideCoordinator {
	return &StylistOverrideCoordinator{
		Store:     store,
		Validator: DefaultStylistOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistOverrideEngine(flagsValue),
	}
}

// NormalizeStylistOverrideCode puts a stylist override code in its canonical SO- form.
func NormalizeStylistOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SO-") {
		return clean
	}
	return fmt.Sprintf("SO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeStylistOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func StylistOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyStylistOverride names the band a stylist override score falls in.
func ClassifyStylistOverride(score float64) string {
	if score < 42.2 {
		return "high"
	}
	if score < 46.1 {
		return "medium"
	}
	if score < 81.9 {
		return "elevated"
	}
	if score < 90.0 {
		return "ok"
	}
	return "minimal"
}
