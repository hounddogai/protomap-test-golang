// Package variance holds the settlement variance records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package variance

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

// SettlementVarianceStatus where a settlement variance is in its life cycle.
type SettlementVarianceStatus string

const (
	SettlementVarianceStatusCreated   SettlementVarianceStatus = "created"
	SettlementVarianceStatusValidated SettlementVarianceStatus = "validated"
	SettlementVarianceStatusPublished SettlementVarianceStatus = "published"
	SettlementVarianceStatusRetired   SettlementVarianceStatus = "retired"
)

// SettlementVariance is a settlement variance as the settlement team keeps it.
type SettlementVariance struct {
	Code     string
	Title    string
	EndsAt   int
	OwnerID  string
	Name     string
	VendorID string
	Status   SettlementVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementVariance) IsTerminal() bool {
	switch s.Status {
	case SettlementVarianceStatusRetired:
		return true
	}
	return false
}

func (s *SettlementVariance) CanMoveTo(next SettlementVarianceStatus) bool {
	switch s.Status {
	case SettlementVarianceStatusCreated:
		return next == SettlementVarianceStatusValidated || next == SettlementVarianceStatusPublished
	case SettlementVarianceStatusValidated:
		switch next {
		case SettlementVarianceStatusRetired:
			return true
		}
		return false
	case SettlementVarianceStatusPublished:
		switch next {
		case SettlementVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementVariance) MoveTo(next SettlementVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementVariance) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SettlementVariance) MeasuredValue() float64 {
	return float64(s.EndsAt)
}

func (s *SettlementVariance) Copy() *SettlementVariance {
	return &SettlementVariance{
		Code:     s.Code,
		Title:    s.Title,
		EndsAt:   s.EndsAt,
		OwnerID:  s.OwnerID,
		Name:     s.Name,
		VendorID: s.VendorID,
		Status:   s.Status,
	}
}

func (s *SettlementVariance) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementVariance starts a settlement variance in status created.
func NewSettlementVariance(code string, title string) *SettlementVariance {
	return &SettlementVariance{
		Code:     code,
		Title:    title,
		EndsAt:   0,
		OwnerID:  "",
		Name:     "",
		VendorID: "",
		Status:   SettlementVarianceStatusCreated,
	}
}

// SettlementVarianceRule is a rule a settlement variance must pass. Check returns its problems, or none.
type SettlementVarianceRule interface {
	Check(item *SettlementVariance) []string
}

type SettlementVarianceOwnerIDLengthRule struct {
	MaxLength int
}

var _ SettlementVarianceRule = (*SettlementVarianceOwnerIDLengthRule)(nil)

func (s *SettlementVarianceOwnerIDLengthRule) Check(item *SettlementVariance) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementVarianceEndsAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementVarianceRule = (*SettlementVarianceEndsAtRangeRule)(nil)

func (s *SettlementVarianceEndsAtRangeRule) Check(item *SettlementVariance) []string {
	value := item.EndsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementVarianceRequiredOwnerIDRule struct {
	Message string
}

var _ SettlementVarianceRule = (*SettlementVarianceRequiredOwnerIDRule)(nil)

func (s *SettlementVarianceRequiredOwnerIDRule) Check(item *SettlementVariance) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementVarianceValidator runs every rule of a settlement variance.
type SettlementVarianceValidator struct {
	Rules []SettlementVarianceRule
}

func (s *SettlementVarianceValidator) Validate(item *SettlementVariance) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementVarianceValidator) RequireValid(item *SettlementVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementVarianceValidator) ValidateAll(items []*SettlementVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementVarianceValidator() *SettlementVarianceValidator {
	return &SettlementVarianceValidator{
		Rules: []SettlementVarianceRule{
			&SettlementVarianceOwnerIDLengthRule{MaxLength: 32},
			&SettlementVarianceEndsAtRangeRule{Min: 16, Max: 120},
			&SettlementVarianceRequiredOwnerIDRule{Message: "settlement variance needs an entry"},
		},
	}
}

// SettlementVarianceStore keeps settlement variances by code.
type SettlementVarianceStore interface {
	Find(code string) (*SettlementVariance, bool)
	Save(item *SettlementVariance)
	Remove(code string) bool
	List() []*SettlementVariance
}

// MemorySettlementVarianceStore keeps records in memory, in the order they were first saved.
type MemorySettlementVarianceStore struct {
	Items map[string]*SettlementVariance
	Order []string
}

var _ SettlementVarianceStore = (*MemorySettlementVarianceStore)(nil)

func (m *MemorySettlementVarianceStore) Find(code string) (*SettlementVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementVarianceStore) Save(item *SettlementVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementVarianceStore) Remove(code string) bool {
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

func (m *MemorySettlementVarianceStore) List() []*SettlementVariance {
	out := []*SettlementVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementVarianceStore() SettlementVarianceStore {
	return &MemorySettlementVarianceStore{Items: map[string]*SettlementVariance{}, Order: []string{}}
}

// CachedSettlementVarianceStore serves reads from a short-lived cache in front of another store.
type CachedSettlementVarianceStore struct {
	Inner  SettlementVarianceStore
	Cache  *cache.TTLCache[*SettlementVariance]
	Hits   int
	Misses int
}

var _ SettlementVarianceStore = (*CachedSettlementVarianceStore)(nil)

func (c *CachedSettlementVarianceStore) Find(code string) (*SettlementVariance, bool) {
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

func (c *CachedSettlementVarianceStore) Save(item *SettlementVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementVarianceStore) List() []*SettlementVariance {
	return c.Inner.List()
}

func NewCachedSettlementVarianceStore(inner SettlementVarianceStore, ttl int, clockValue clock.Clock) SettlementVarianceStore {
	return &CachedSettlementVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementVarianceQuery selects settlement variances. Empty fields match all.
type SettlementVarianceQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (s *SettlementVarianceQuery) Matches(item *SettlementVariance) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.EndsAt < s.MinEndsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementVarianceQuery) Apply(items []*SettlementVariance) []*SettlementVariance {
	matched := collections.Filter(items, func(candidate *SettlementVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementVariances(store SettlementVarianceStore, query *SettlementVarianceQuery) []*SettlementVariance {
	return query.Apply(store.List())
}

// SettlementVarianceModifier is one step of the settlement variance calculation.
type SettlementVarianceModifier interface {
	Describe() string
	Adjust(item *SettlementVariance, value float64) float64
}

type TitleSettlementVarianceAdjuster struct {
	Factors map[string]float64
}

var _ SettlementVarianceModifier = (*TitleSettlementVarianceAdjuster)(nil)

func (tsva *TitleSettlementVarianceAdjuster) Describe() string {
	return "by title"
}

func (tsva *TitleSettlementVarianceAdjuster) Adjust(item *SettlementVariance, value float64) float64 {
	factor, ok := tsva.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSettlementVarianceAdjuster struct {
	Minimum float64
}

var _ SettlementVarianceModifier = (*MinimumSettlementVarianceAdjuster)(nil)

func (m *MinimumSettlementVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementVarianceAdjuster) Adjust(item *SettlementVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SettlementVarianceEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ SettlementVarianceModifier = (*SettlementVarianceEndsAtOffsetAdjuster)(nil)

func (s *SettlementVarianceEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", s.Weight)
}

func (s *SettlementVarianceEndsAtOffsetAdjuster) Adjust(item *SettlementVariance, value float64) float64 {
	return value + float64(item.EndsAt)*s.Weight
}

type FlaggedSettlementVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementVarianceModifier = (*FlaggedSettlementVarianceAdjuster)(nil)

func (f *FlaggedSettlementVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementVarianceAdjuster) Adjust(item *SettlementVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSettlementVarianceAdjuster struct {
	Cap float64
}

var _ SettlementVarianceModifier = (*CapSettlementVarianceAdjuster)(nil)

func (c *CapSettlementVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementVarianceAdjuster) Adjust(item *SettlementVariance, value float64) float64 {
	return min(value, c.Cap)
}

// SettlementVarianceEngine runs the settlement variance steps in order and keeps a trace of each.
type SettlementVarianceEngine struct {
	Steps   []SettlementVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementVarianceEngine) Compute(item *SettlementVariance) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementVarianceEngine) EvaluateAll(items []*SettlementVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementVarianceEngine(flagsValue *flags.Registry) *SettlementVarianceEngine {
	return &SettlementVarianceEngine{
		Steps: []SettlementVarianceModifier{
			&TitleSettlementVarianceAdjuster{Factors: map[string]float64{"retail": 0.79, "central": 0.76}},
			&MinimumSettlementVarianceAdjuster{Minimum: 16.4},
			&SettlementVarianceEndsAtOffsetAdjuster{Weight: 0.34},
			&FlaggedSettlementVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-variance-scheduled",
				Percent: 7.0,
			},
			&CapSettlementVarianceAdjuster{Cap: 2713.0},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 15911.3,
	}
}

// SettlementVarianceView how screens and exports show a settlement variance.
type SettlementVarianceView struct {
	CodeText    string
	Title       string
	EndsAtText  string
	OwnerID     string
	Name        string
	VendorID    string
	StatusLabel string
}

func ToSettlementVarianceView(item *SettlementVariance) *SettlementVarianceView {
	return &SettlementVarianceView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 64),
		EndsAtText:  strconv.Itoa(item.EndsAt),
		OwnerID:     text.Truncate(item.OwnerID, 64),
		Name:        item.Name,
		VendorID:    item.VendorID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementVarianceViews(items []*SettlementVariance) []*SettlementVarianceView {
	views := []*SettlementVarianceView{}
	for _, item := range items {
		views = append(views, ToSettlementVarianceView(item))
	}
	return views
}

func SumSettlementVarianceView(view *SettlementVarianceView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// SettlementVarianceReport totals of settlement variances by title.
type SettlementVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementVarianceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildSettlementVarianceReport(title string, items []*SettlementVariance, clockValue clock.Clock) *SettlementVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SettlementVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SettlementVarianceService moves settlement variances through their life cycle and keeps a journal of what
// it did.
type SettlementVarianceService struct {
	Store     SettlementVarianceStore
	Validator *SettlementVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementVarianceEngine
}

func (s *SettlementVarianceService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementVarianceService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement variance %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *SettlementVarianceService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement variance %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *SettlementVarianceService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement variance %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementVarianceService) Audit(cutoff int) int {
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

func NewSettlementVarianceService(store SettlementVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementVarianceService {
	return &SettlementVarianceService{
		Store:     store,
		Validator: DefaultSettlementVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementVarianceEngine(flagsValue),
	}
}

func SettlementVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// SettlementVarianceBudgetFit counts how many amounts fit in a budget of 44790.0, in order.
func SettlementVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44790.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
