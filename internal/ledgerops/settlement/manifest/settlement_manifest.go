// Package manifest holds the settlement manifest records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementManifestStatus where a settlement manifest is in its life cycle.
type SettlementManifestStatus string

const (
	SettlementManifestStatusProposed  SettlementManifestStatus = "proposed"
	SettlementManifestStatusApproved  SettlementManifestStatus = "approved"
	SettlementManifestStatusRejected  SettlementManifestStatus = "rejected"
	SettlementManifestStatusWithdrawn SettlementManifestStatus = "withdrawn"
)

// SettlementManifest is a settlement manifest. Its code is unique within a tenant.
type SettlementManifest struct {
	Code            string
	Label           string
	Brand           string
	GraceDays       int
	Visible         bool
	EndsAt          int
	Limit           int
	DurationMinutes int
	Notes           string
	Discount        float64
	Country         string
	Status          SettlementManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementManifest) IsTerminal() bool {
	switch s.Status {
	case SettlementManifestStatusWithdrawn:
		return true
	}
	return false
}

func (s *SettlementManifest) CanMoveTo(next SettlementManifestStatus) bool {
	switch s.Status {
	case SettlementManifestStatusProposed:
		return next == SettlementManifestStatusRejected
	case SettlementManifestStatusApproved:
		return next == SettlementManifestStatusRejected || next == SettlementManifestStatusWithdrawn
	case SettlementManifestStatusRejected:
		switch next {
		case SettlementManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementManifest) MoveTo(next SettlementManifestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement manifest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement manifest", s.Code)
}

func (s *SettlementManifest) WeightedValue() float64 {
	return math.Round(s.Discount*float64(s.EndsAt)*100) / 100
}

func (s *SettlementManifest) Copy() *SettlementManifest {
	return &SettlementManifest{
		Code:            s.Code,
		Label:           s.Label,
		Brand:           s.Brand,
		GraceDays:       s.GraceDays,
		Visible:         s.Visible,
		EndsAt:          s.EndsAt,
		Limit:           s.Limit,
		DurationMinutes: s.DurationMinutes,
		Notes:           s.Notes,
		Discount:        s.Discount,
		Country:         s.Country,
		Status:          s.Status,
	}
}

func (s *SettlementManifest) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSettlementManifest starts a settlement manifest in status proposed.
func NewSettlementManifest(code string, label string) *SettlementManifest {
	return &SettlementManifest{
		Code:            code,
		Label:           label,
		Brand:           "",
		GraceDays:       0,
		Visible:         false,
		EndsAt:          0,
		Limit:           0,
		DurationMinutes: 0,
		Notes:           "",
		Discount:        0.0,
		Country:         "",
		Status:          SettlementManifestStatusProposed,
	}
}

// SettlementManifestRule is a rule a settlement manifest must pass. Check returns its problems, or none.
type SettlementManifestRule interface {
	Check(item *SettlementManifest) []string
}

type SettlementManifestDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ SettlementManifestRule = (*SettlementManifestDurationMinutesRangeRule)(nil)

func (s *SettlementManifestDurationMinutesRangeRule) Check(item *SettlementManifest) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementManifestLabelLengthRule struct {
	MaxLength int
}

var _ SettlementManifestRule = (*SettlementManifestLabelLengthRule)(nil)

func (s *SettlementManifestLabelLengthRule) Check(item *SettlementManifest) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementManifestAllowedLabelRule struct {
	Allowed []string
}

var _ SettlementManifestRule = (*SettlementManifestAllowedLabelRule)(nil)

func (s *SettlementManifestAllowedLabelRule) Check(item *SettlementManifest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

type SettlementManifestRequiredNotesRule struct {
	Message string
}

var _ SettlementManifestRule = (*SettlementManifestRequiredNotesRule)(nil)

func (s *SettlementManifestRequiredNotesRule) Check(item *SettlementManifest) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementManifestRequiredBrandRule struct {
	Message string
}

var _ SettlementManifestRule = (*SettlementManifestRequiredBrandRule)(nil)

func (s *SettlementManifestRequiredBrandRule) Check(item *SettlementManifest) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementManifestGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementManifestRule = (*SettlementManifestGraceDaysRangeRule)(nil)

func (s *SettlementManifestGraceDaysRangeRule) Check(item *SettlementManifest) []string {
	value := item.GraceDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementManifestValidator runs every rule of a settlement manifest.
type SettlementManifestValidator struct {
	Rules []SettlementManifestRule
}

func (s *SettlementManifestValidator) Validate(item *SettlementManifest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementManifestValidator) RequireValid(item *SettlementManifest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementManifestValidator) ValidateAll(items []*SettlementManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementManifestValidator() *SettlementManifestValidator {
	return &SettlementManifestValidator{
		Rules: []SettlementManifestRule{
			&SettlementManifestDurationMinutesRangeRule{Min: 32, Max: 1000},
			&SettlementManifestLabelLengthRule{MaxLength: 64},
			&SettlementManifestAllowedLabelRule{Allowed: []string{"weighted"}},
			&SettlementManifestRequiredNotesRule{Message: "settlement manifest needs this field"},
			&SettlementManifestRequiredBrandRule{Message: "settlement manifest needs an entry"},
			&SettlementManifestGraceDaysRangeRule{Min: 80, Max: 86400},
		},
	}
}

// SettlementManifestStore keeps settlement manifests by code.
type SettlementManifestStore interface {
	Find(code string) (*SettlementManifest, bool)
	Save(item *SettlementManifest)
	Remove(code string) bool
	List() []*SettlementManifest
}

// MemorySettlementManifestStore keeps records in memory, in the order they were first saved.
type MemorySettlementManifestStore struct {
	Items map[string]*SettlementManifest
	Order []string
}

var _ SettlementManifestStore = (*MemorySettlementManifestStore)(nil)

func (m *MemorySettlementManifestStore) Find(code string) (*SettlementManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementManifestStore) Save(item *SettlementManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementManifestStore) Remove(code string) bool {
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

func (m *MemorySettlementManifestStore) List() []*SettlementManifest {
	out := []*SettlementManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementManifestStore() SettlementManifestStore {
	return &MemorySettlementManifestStore{Items: map[string]*SettlementManifest{}, Order: []string{}}
}

// CachedSettlementManifestStore serves reads from a short-lived cache in front of another store.
type CachedSettlementManifestStore struct {
	Inner  SettlementManifestStore
	Cache  *cache.TTLCache[*SettlementManifest]
	Hits   int
	Misses int
}

var _ SettlementManifestStore = (*CachedSettlementManifestStore)(nil)

func (c *CachedSettlementManifestStore) Find(code string) (*SettlementManifest, bool) {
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

func (c *CachedSettlementManifestStore) Save(item *SettlementManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementManifestStore) List() []*SettlementManifest {
	return c.Inner.List()
}

func NewCachedSettlementManifestStore(inner SettlementManifestStore, ttl int, clockValue clock.Clock) SettlementManifestStore {
	return &CachedSettlementManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementManifestQuery selects settlement manifests. Empty fields match all.
type SettlementManifestQuery struct {
	Country  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (s *SettlementManifestQuery) Matches(item *SettlementManifest) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Limit < s.MinLimit {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementManifestQuery) Apply(items []*SettlementManifest) []*SettlementManifest {
	matched := collections.Filter(items, func(candidate *SettlementManifest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementManifests(store SettlementManifestStore, query *SettlementManifestQuery) []*SettlementManifest {
	return query.Apply(store.List())
}

// SettlementManifestAdjuster is one step of the settlement manifest calculation.
type SettlementManifestAdjuster interface {
	Describe() string
	Adjust(item *SettlementManifest, value float64) float64
}

type RoundingSettlementManifestAdjuster struct {
	Step float64
}

var _ SettlementManifestAdjuster = (*RoundingSettlementManifestAdjuster)(nil)

func (r *RoundingSettlementManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementManifestAdjuster) Adjust(item *SettlementManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedSettlementManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementManifestAdjuster = (*FlaggedSettlementManifestAdjuster)(nil)

func (f *FlaggedSettlementManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementManifestAdjuster) Adjust(item *SettlementManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountrySettlementManifestAdjuster struct {
	Factors map[string]float64
}

var _ SettlementManifestAdjuster = (*CountrySettlementManifestAdjuster)(nil)

func (c *CountrySettlementManifestAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySettlementManifestAdjuster) Adjust(item *SettlementManifest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SettlementManifestEngine runs the settlement manifest steps in order and keeps a trace of each.
type SettlementManifestEngine struct {
	Steps   []SettlementManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementManifestEngine) Run(item *SettlementManifest) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SettlementManifestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementManifestEngine) EvaluateAll(items []*SettlementManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSettlementManifestEngine(flagsValue *flags.Registry) *SettlementManifestEngine {
	return &SettlementManifestEngine{
		Steps: []SettlementManifestAdjuster{
			&RoundingSettlementManifestAdjuster{Step: 0.5},
			&FlaggedSettlementManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-manifest-rolling",
				Percent: -3.1,
			},
			&CountrySettlementManifestAdjuster{Factors: map[string]float64{"east": 0.91}},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 94326.8,
	}
}

// SettlementManifestView how screens and exports show a settlement manifest.
type SettlementManifestView struct {
	CodeText        string
	Label           string
	BrandText       string
	GraceDays       string
	Visible         string
	EndsAt          string
	Limit           string
	DurationMinutes string
	NotesText       string
	Discount        string
	Country         string
	StatusLabel     string
}

func ToSettlementManifestView(item *SettlementManifest) *SettlementManifestView {
	return &SettlementManifestView{
		CodeText:        item.Code,
		Label:           text.Truncate(item.Label, 80),
		BrandText:       text.Truncate(item.Brand, 40),
		GraceDays:       strconv.Itoa(item.GraceDays),
		Visible:         fmt.Sprintf("%v", item.Visible),
		EndsAt:          strconv.Itoa(item.EndsAt),
		Limit:           strconv.Itoa(item.Limit),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		NotesText:       item.Notes,
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Country:         text.Truncate(item.Country, 40),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementManifestViews(items []*SettlementManifest) []*SettlementManifestView {
	views := []*SettlementManifestView{}
	for _, item := range items {
		views = append(views, ToSettlementManifestView(item))
	}
	return views
}

func SumSettlementManifestView(view *SettlementManifestView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedEndsAt) + float64(parsedLimit), nil
}

// SettlementManifestReport totals of settlement manifests by country.
type SettlementManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementManifestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildSettlementManifestReport(title string, items []*SettlementManifest, clockValue clock.Clock) *SettlementManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &SettlementManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SettlementManifestCoordinator moves settlement manifests through their life cycle and keeps a journal of
// what it did.
type SettlementManifestCoordinator struct {
	Store     SettlementManifestStore
	Validator *SettlementManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementManifestEngine
}

func (s *SettlementManifestCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementManifestCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement manifest %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementManifestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *SettlementManifestCoordinator) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement manifest %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementManifestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *SettlementManifestCoordinator) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement manifest %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementManifestCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewSettlementManifestCoordinator(store SettlementManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementManifestCoordinator {
	return &SettlementManifestCoordinator{
		Store:     store,
		Validator: DefaultSettlementManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementManifestEngine(flagsValue),
	}
}

func SettlementManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func MergeSettlementManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
