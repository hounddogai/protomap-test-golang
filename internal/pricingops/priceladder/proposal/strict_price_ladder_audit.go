package proposal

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

// StrictPriceLadderAuditStatus where a strict price ladder audit is in its life cycle.
type StrictPriceLadderAuditStatus string

const (
	StrictPriceLadderAuditStatusIdle     StrictPriceLadderAuditStatus = "idle"
	StrictPriceLadderAuditStatusWarming  StrictPriceLadderAuditStatus = "warming"
	StrictPriceLadderAuditStatusReady    StrictPriceLadderAuditStatus = "ready"
	StrictPriceLadderAuditStatusDraining StrictPriceLadderAuditStatus = "draining"
	StrictPriceLadderAuditStatusStopped  StrictPriceLadderAuditStatus = "stopped"
)

// StrictPriceLadderAudit is one strict price ladder audit, with what the planners need to act on it.
type StrictPriceLadderAudit struct {
	Code     string
	Title    string
	Approved bool
	Brand    string
	Timezone string
	PackSize int
	Status   StrictPriceLadderAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictPriceLadderAudit) IsTerminal() bool {
	switch s.Status {
	case StrictPriceLadderAuditStatusStopped:
		return true
	}
	return false
}

func (s *StrictPriceLadderAudit) CanMoveTo(next StrictPriceLadderAuditStatus) bool {
	switch s.Status {
	case StrictPriceLadderAuditStatusIdle:
		switch next {
		case StrictPriceLadderAuditStatusWarming, StrictPriceLadderAuditStatusReady:
			return true
		}
		return false
	case StrictPriceLadderAuditStatusWarming:
		return next == StrictPriceLadderAuditStatusReady || next == StrictPriceLadderAuditStatusStopped
	case StrictPriceLadderAuditStatusReady:
		return next == StrictPriceLadderAuditStatusDraining
	case StrictPriceLadderAuditStatusDraining:
		switch next {
		case StrictPriceLadderAuditStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StrictPriceLadderAudit) MoveTo(next StrictPriceLadderAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict price ladder audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictPriceLadderAudit) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *StrictPriceLadderAudit) MeasuredValue() float64 {
	return float64(s.PackSize)
}

func (s *StrictPriceLadderAudit) Copy() *StrictPriceLadderAudit {
	return &StrictPriceLadderAudit{
		Code:     s.Code,
		Title:    s.Title,
		Approved: s.Approved,
		Brand:    s.Brand,
		Timezone: s.Timezone,
		PackSize: s.PackSize,
		Status:   s.Status,
	}
}

func (s *StrictPriceLadderAudit) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictPriceLadderAudit starts a strict price ladder audit in status idle.
func NewStrictPriceLadderAudit(code string, title string) *StrictPriceLadderAudit {
	return &StrictPriceLadderAudit{
		Code:     code,
		Title:    title,
		Approved: false,
		Brand:    "",
		Timezone: "",
		PackSize: 0,
		Status:   StrictPriceLadderAuditStatusIdle,
	}
}

// StrictPriceLadderAuditRule is a rule a strict price ladder audit must pass. Check returns its problems, or
// none.
type StrictPriceLadderAuditRule interface {
	Check(item *StrictPriceLadderAudit) []string
}

type StrictPriceLadderAuditRequiredCodeRule struct {
	Message string
}

var _ StrictPriceLadderAuditRule = (*StrictPriceLadderAuditRequiredCodeRule)(nil)

func (s *StrictPriceLadderAuditRequiredCodeRule) Check(item *StrictPriceLadderAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictPriceLadderAuditRequiredTitleRule struct {
	Message string
}

var _ StrictPriceLadderAuditRule = (*StrictPriceLadderAuditRequiredTitleRule)(nil)

func (s *StrictPriceLadderAuditRequiredTitleRule) Check(item *StrictPriceLadderAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictPriceLadderAuditPackSizeRangeRule struct {
	Min int
	Max int
}

var _ StrictPriceLadderAuditRule = (*StrictPriceLadderAuditPackSizeRangeRule)(nil)

func (s *StrictPriceLadderAuditPackSizeRangeRule) Check(item *StrictPriceLadderAudit) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictPriceLadderAuditBrandLengthRule struct {
	MaxLength int
}

var _ StrictPriceLadderAuditRule = (*StrictPriceLadderAuditBrandLengthRule)(nil)

func (s *StrictPriceLadderAuditBrandLengthRule) Check(item *StrictPriceLadderAudit) []string {
	size := len(item.Brand)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictPriceLadderAuditCodeLengthRule struct {
	MaxLength int
}

var _ StrictPriceLadderAuditRule = (*StrictPriceLadderAuditCodeLengthRule)(nil)

func (s *StrictPriceLadderAuditCodeLengthRule) Check(item *StrictPriceLadderAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictPriceLadderAuditValidator runs every rule of a strict price ladder audit.
type StrictPriceLadderAuditValidator struct {
	Rules []StrictPriceLadderAuditRule
}

func (s *StrictPriceLadderAuditValidator) Validate(item *StrictPriceLadderAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictPriceLadderAuditValidator) RequireValid(item *StrictPriceLadderAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictPriceLadderAuditValidator) ValidateAll(items []*StrictPriceLadderAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictPriceLadderAuditValidator() *StrictPriceLadderAuditValidator {
	return &StrictPriceLadderAuditValidator{
		Rules: []StrictPriceLadderAuditRule{
			&StrictPriceLadderAuditRequiredCodeRule{Message: "strict price ladder audit needs a value"},
			&StrictPriceLadderAuditRequiredTitleRule{Message: "strict price ladder audit needs an entry"},
			&StrictPriceLadderAuditPackSizeRangeRule{Min: 32, Max: 255},
			&StrictPriceLadderAuditBrandLengthRule{MaxLength: 86400},
			&StrictPriceLadderAuditCodeLengthRule{MaxLength: 80},
		},
	}
}

// StrictPriceLadderAuditStore keeps strict price ladder audits by code.
type StrictPriceLadderAuditStore interface {
	Find(code string) (*StrictPriceLadderAudit, bool)
	Save(item *StrictPriceLadderAudit)
	Remove(code string) bool
	List() []*StrictPriceLadderAudit
}

// MemoryStrictPriceLadderAuditStore keeps records in memory, in the order they were first saved.
type MemoryStrictPriceLadderAuditStore struct {
	Items map[string]*StrictPriceLadderAudit
	Order []string
}

var _ StrictPriceLadderAuditStore = (*MemoryStrictPriceLadderAuditStore)(nil)

func (m *MemoryStrictPriceLadderAuditStore) Find(code string) (*StrictPriceLadderAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictPriceLadderAuditStore) Save(item *StrictPriceLadderAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictPriceLadderAuditStore) Remove(code string) bool {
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

func (m *MemoryStrictPriceLadderAuditStore) List() []*StrictPriceLadderAudit {
	out := []*StrictPriceLadderAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictPriceLadderAuditStore() StrictPriceLadderAuditStore {
	return &MemoryStrictPriceLadderAuditStore{Items: map[string]*StrictPriceLadderAudit{}, Order: []string{}}
}

// CachedStrictPriceLadderAuditStore serves reads from a short-lived cache in front of another store.
type CachedStrictPriceLadderAuditStore struct {
	Inner  StrictPriceLadderAuditStore
	Cache  *cache.TTLCache[*StrictPriceLadderAudit]
	Hits   int
	Misses int
}

var _ StrictPriceLadderAuditStore = (*CachedStrictPriceLadderAuditStore)(nil)

func (c *CachedStrictPriceLadderAuditStore) Find(code string) (*StrictPriceLadderAudit, bool) {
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

func (c *CachedStrictPriceLadderAuditStore) Save(item *StrictPriceLadderAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictPriceLadderAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictPriceLadderAuditStore) List() []*StrictPriceLadderAudit {
	return c.Inner.List()
}

func NewCachedStrictPriceLadderAuditStore(inner StrictPriceLadderAuditStore, ttl int, clockValue clock.Clock) StrictPriceLadderAuditStore {
	return &CachedStrictPriceLadderAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictPriceLadderAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictPriceLadderAuditQuery selects strict price ladder audits. Empty fields match all.
type StrictPriceLadderAuditQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *StrictPriceLadderAuditQuery) Matches(item *StrictPriceLadderAudit) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictPriceLadderAuditQuery) Apply(items []*StrictPriceLadderAudit) []*StrictPriceLadderAudit {
	matched := collections.Filter(items, func(candidate *StrictPriceLadderAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictPriceLadderAudits(store StrictPriceLadderAuditStore, query *StrictPriceLadderAuditQuery) []*StrictPriceLadderAudit {
	return query.Apply(store.List())
}

// StrictPriceLadderAuditStep is one step of the strict price ladder audit calculation.
type StrictPriceLadderAuditStep interface {
	Describe() string
	Adjust(item *StrictPriceLadderAudit, value float64) float64
}

type TieredStrictPriceLadderAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictPriceLadderAuditStep = (*TieredStrictPriceLadderAuditAdjuster)(nil)

func (tsplaa *TieredStrictPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsplaa.Bounds))
}

func (tsplaa *TieredStrictPriceLadderAuditAdjuster) Adjust(item *StrictPriceLadderAudit, value float64) float64 {
	for index := range len(tsplaa.Bounds) {
		if value <= tsplaa.Bounds[index] && index < len(tsplaa.Rates) {
			return value * tsplaa.Rates[index]
		}
	}
	return value
}

type TitleStrictPriceLadderAuditAdjuster struct {
	Factors map[string]float64
}

var _ StrictPriceLadderAuditStep = (*TitleStrictPriceLadderAuditAdjuster)(nil)

func (tsplaa *TitleStrictPriceLadderAuditAdjuster) Describe() string {
	return "by title"
}

func (tsplaa *TitleStrictPriceLadderAuditAdjuster) Adjust(item *StrictPriceLadderAudit, value float64) float64 {
	factor, ok := tsplaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictPriceLadderAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictPriceLadderAuditStep = (*FlaggedStrictPriceLadderAuditAdjuster)(nil)

func (f *FlaggedStrictPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictPriceLadderAuditAdjuster) Adjust(item *StrictPriceLadderAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type StrictPriceLadderAuditPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ StrictPriceLadderAuditStep = (*StrictPriceLadderAuditPackSizeOffsetAdjuster)(nil)

func (s *StrictPriceLadderAuditPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", s.Weight)
}

func (s *StrictPriceLadderAuditPackSizeOffsetAdjuster) Adjust(item *StrictPriceLadderAudit, value float64) float64 {
	return value + float64(item.PackSize)*s.Weight
}

// StrictPriceLadderAuditEngine runs the strict price ladder audit steps in order and keeps a trace of each.
type StrictPriceLadderAuditEngine struct {
	Steps   []StrictPriceLadderAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictPriceLadderAuditEngine) Evaluate(item *StrictPriceLadderAudit) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictPriceLadderAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictPriceLadderAuditEngine) EvaluateAll(items []*StrictPriceLadderAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictPriceLadderAuditEngine(flagsValue *flags.Registry) *StrictPriceLadderAuditEngine {
	return &StrictPriceLadderAuditEngine{
		Steps: []StrictPriceLadderAuditStep{
			&TieredStrictPriceLadderAuditAdjuster{
				Bounds: []float64{113.0, 2125.0, 2648.0, 8041.0},
				Rates:  []float64{1.06, 0.9, 1.09, 1.09},
			},
			&TitleStrictPriceLadderAuditAdjuster{Factors: map[string]float64{"north": 1.02}},
			&FlaggedStrictPriceLadderAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-price-ladder-audit-global",
				Percent: -9.1,
			},
			&StrictPriceLadderAuditPackSizeOffsetAdjuster{Weight: 0.07},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 87861.4,
	}
}

// StrictPriceLadderAuditView how screens and exports show a strict price ladder audit.
type StrictPriceLadderAuditView struct {
	CodeText     string
	Title        string
	Approved     string
	Brand        string
	Timezone     string
	PackSizeText string
	StatusLabel  string
}

func ToStrictPriceLadderAuditView(item *StrictPriceLadderAudit) *StrictPriceLadderAuditView {
	return &StrictPriceLadderAuditView{
		CodeText:     item.Code,
		Title:        item.Title,
		Approved:     fmt.Sprintf("%v", item.Approved),
		Brand:        item.Brand,
		Timezone:     item.Timezone,
		PackSizeText: strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictPriceLadderAuditViews(items []*StrictPriceLadderAudit) []*StrictPriceLadderAuditView {
	views := []*StrictPriceLadderAuditView{}
	for _, item := range items {
		views = append(views, ToStrictPriceLadderAuditView(item))
	}
	return views
}

func SumStrictPriceLadderAuditView(view *StrictPriceLadderAuditView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedPackSize), nil
}

// StrictPriceLadderAuditReport totals of strict price ladder audits by title.
type StrictPriceLadderAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictPriceLadderAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictPriceLadderAuditReport) Render() string {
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

func BuildStrictPriceLadderAuditReport(title string, items []*StrictPriceLadderAudit, clockValue clock.Clock) *StrictPriceLadderAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &StrictPriceLadderAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictPriceLadderAuditManager moves strict price ladder audits through their life cycle and keeps a journal
// of what it did.
type StrictPriceLadderAuditManager struct {
	Store     StrictPriceLadderAuditStore
	Validator *StrictPriceLadderAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictPriceLadderAuditEngine
}

func (s *StrictPriceLadderAuditManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictPriceLadderAuditManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict price ladder audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictPriceLadderAuditStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *StrictPriceLadderAuditManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict price ladder audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictPriceLadderAuditStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *StrictPriceLadderAuditManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict price ladder audit %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictPriceLadderAuditManager) Scan(cutoff int) int {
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

func NewStrictPriceLadderAuditManager(store StrictPriceLadderAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *StrictPriceLadderAuditManager {
	return &StrictPriceLadderAuditManager{
		Store:     store,
		Validator: DefaultStrictPriceLadderAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictPriceLadderAuditEngine(flagsValue),
	}
}

func StrictPriceLadderAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// StrictPriceLadderAuditBudgetFit counts how many amounts fit in a budget of 85519.0, in order.
func StrictPriceLadderAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85519.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StrictPriceLadderAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func StrictPriceLadderAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
