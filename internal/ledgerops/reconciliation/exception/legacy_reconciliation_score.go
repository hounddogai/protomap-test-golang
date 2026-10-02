package exception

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

// LegacyReconciliationScoreStatus where a legacy reconciliation score is in its life cycle.
type LegacyReconciliationScoreStatus string

const (
	LegacyReconciliationScoreStatusOpen     LegacyReconciliationScoreStatus = "open"
	LegacyReconciliationScoreStatusInReview LegacyReconciliationScoreStatus = "in_review"
	LegacyReconciliationScoreStatusResolved LegacyReconciliationScoreStatus = "resolved"
	LegacyReconciliationScoreStatusReopened LegacyReconciliationScoreStatus = "reopened"
	LegacyReconciliationScoreStatusArchived LegacyReconciliationScoreStatus = "archived"
)

// LegacyReconciliationScore is one legacy reconciliation score, with what the planners need to act on it.
type LegacyReconciliationScore struct {
	Code         string
	Name         string
	ContactEmail string
	Aisle        string
	DiscountRate float64
	Attributes   map[string]string
	Segment      string
	StartsAt     int
	Weight       float64
	TaxCode      string
	Status       LegacyReconciliationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyReconciliationScore) IsTerminal() bool {
	switch l.Status {
	case LegacyReconciliationScoreStatusArchived:
		return true
	}
	return false
}

func (l *LegacyReconciliationScore) CanMoveTo(next LegacyReconciliationScoreStatus) bool {
	switch l.Status {
	case LegacyReconciliationScoreStatusOpen:
		return next == LegacyReconciliationScoreStatusReopened
	case LegacyReconciliationScoreStatusInReview:
		return next == LegacyReconciliationScoreStatusResolved || next == LegacyReconciliationScoreStatusArchived
	case LegacyReconciliationScoreStatusResolved:
		return next == LegacyReconciliationScoreStatusReopened
	case LegacyReconciliationScoreStatusReopened:
		return next == LegacyReconciliationScoreStatusArchived
	}
	return false
}

func (l *LegacyReconciliationScore) MoveTo(next LegacyReconciliationScoreStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy reconciliation score %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyReconciliationScore) Label() string {
	return fmt.Sprintf("%v %v", "legacy reconciliation score", l.Code)
}

func (l *LegacyReconciliationScore) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyReconciliationScore) AdjustedVolume() float64 {
	return math.Round((float64(l.StartsAt)+l.Weight)*100) / 100
}

func (l *LegacyReconciliationScore) Copy() *LegacyReconciliationScore {
	return &LegacyReconciliationScore{
		Code:         l.Code,
		Name:         l.Name,
		ContactEmail: l.ContactEmail,
		Aisle:        l.Aisle,
		DiscountRate: l.DiscountRate,
		Attributes:   l.Attributes,
		Segment:      l.Segment,
		StartsAt:     l.StartsAt,
		Weight:       l.Weight,
		TaxCode:      l.TaxCode,
		Status:       l.Status,
	}
}

func (l *LegacyReconciliationScore) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLegacyReconciliationScore starts a legacy reconciliation score in status open.
func NewLegacyReconciliationScore(code string, name string) *LegacyReconciliationScore {
	return &LegacyReconciliationScore{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		Aisle:        "",
		DiscountRate: 0.0,
		Attributes:   map[string]string{},
		Segment:      "",
		StartsAt:     0,
		Weight:       0.0,
		TaxCode:      "",
		Status:       LegacyReconciliationScoreStatusOpen,
	}
}

// LegacyReconciliationScoreRule is a rule a legacy reconciliation score must pass. Check returns its
// problems, or none.
type LegacyReconciliationScoreRule interface {
	Check(item *LegacyReconciliationScore) []string
}

type LegacyReconciliationScoreStartsAtRangeRule struct {
	Min int
	Max int
}

var _ LegacyReconciliationScoreRule = (*LegacyReconciliationScoreStartsAtRangeRule)(nil)

func (l *LegacyReconciliationScoreStartsAtRangeRule) Check(item *LegacyReconciliationScore) []string {
	value := item.StartsAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyReconciliationScoreAllowedContactEmailRule struct {
	Allowed []string
}

var _ LegacyReconciliationScoreRule = (*LegacyReconciliationScoreAllowedContactEmailRule)(nil)

func (l *LegacyReconciliationScoreAllowedContactEmailRule) Check(item *LegacyReconciliationScore) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is inconsistent", item.ContactEmail)}
	}
	return []string{}
}

type LegacyReconciliationScoreAisleLengthRule struct {
	MaxLength int
}

var _ LegacyReconciliationScoreRule = (*LegacyReconciliationScoreAisleLengthRule)(nil)

func (l *LegacyReconciliationScoreAisleLengthRule) Check(item *LegacyReconciliationScore) []string {
	size := len(item.Aisle)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyReconciliationScoreCodeLengthRule struct {
	MaxLength int
}

var _ LegacyReconciliationScoreRule = (*LegacyReconciliationScoreCodeLengthRule)(nil)

func (l *LegacyReconciliationScoreCodeLengthRule) Check(item *LegacyReconciliationScore) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyReconciliationScoreRequiredAisleRule struct {
	Message string
}

var _ LegacyReconciliationScoreRule = (*LegacyReconciliationScoreRequiredAisleRule)(nil)

func (l *LegacyReconciliationScoreRequiredAisleRule) Check(item *LegacyReconciliationScore) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyReconciliationScoreValidator runs every rule of a legacy reconciliation score.
type LegacyReconciliationScoreValidator struct {
	Rules []LegacyReconciliationScoreRule
}

func (l *LegacyReconciliationScoreValidator) Validate(item *LegacyReconciliationScore) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyReconciliationScoreValidator) RequireValid(item *LegacyReconciliationScore) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyReconciliationScoreValidator) ValidateAll(items []*LegacyReconciliationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyReconciliationScoreValidator() *LegacyReconciliationScoreValidator {
	return &LegacyReconciliationScoreValidator{
		Rules: []LegacyReconciliationScoreRule{
			&LegacyReconciliationScoreStartsAtRangeRule{Min: 80, Max: 255},
			&LegacyReconciliationScoreAllowedContactEmailRule{Allowed: []string{"capped", "weighted"}},
			&LegacyReconciliationScoreAisleLengthRule{MaxLength: 255},
			&LegacyReconciliationScoreCodeLengthRule{MaxLength: 255},
			&LegacyReconciliationScoreRequiredAisleRule{Message: "legacy reconciliation score needs a value"},
		},
	}
}

// LegacyReconciliationScoreStore keeps legacy reconciliation scores by code.
type LegacyReconciliationScoreStore interface {
	Find(code string) (*LegacyReconciliationScore, bool)
	Save(item *LegacyReconciliationScore)
	Remove(code string) bool
	List() []*LegacyReconciliationScore
}

// MemoryLegacyReconciliationScoreStore keeps records in memory, in the order they were first saved.
type MemoryLegacyReconciliationScoreStore struct {
	Items map[string]*LegacyReconciliationScore
	Order []string
}

var _ LegacyReconciliationScoreStore = (*MemoryLegacyReconciliationScoreStore)(nil)

func (m *MemoryLegacyReconciliationScoreStore) Find(code string) (*LegacyReconciliationScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyReconciliationScoreStore) Save(item *LegacyReconciliationScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyReconciliationScoreStore) Remove(code string) bool {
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

func (m *MemoryLegacyReconciliationScoreStore) List() []*LegacyReconciliationScore {
	out := []*LegacyReconciliationScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyReconciliationScoreStore() LegacyReconciliationScoreStore {
	return &MemoryLegacyReconciliationScoreStore{
		Items: map[string]*LegacyReconciliationScore{},
		Order: []string{},
	}
}

// CachedLegacyReconciliationScoreStore serves reads from a short-lived cache in front of another store.
type CachedLegacyReconciliationScoreStore struct {
	Inner  LegacyReconciliationScoreStore
	Cache  *cache.TTLCache[*LegacyReconciliationScore]
	Hits   int
	Misses int
}

var _ LegacyReconciliationScoreStore = (*CachedLegacyReconciliationScoreStore)(nil)

func (c *CachedLegacyReconciliationScoreStore) Find(code string) (*LegacyReconciliationScore, bool) {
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

func (c *CachedLegacyReconciliationScoreStore) Save(item *LegacyReconciliationScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyReconciliationScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyReconciliationScoreStore) List() []*LegacyReconciliationScore {
	return c.Inner.List()
}

func NewCachedLegacyReconciliationScoreStore(inner LegacyReconciliationScoreStore, ttl int, clockValue clock.Clock) LegacyReconciliationScoreStore {
	return &CachedLegacyReconciliationScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyReconciliationScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyReconciliationScoreQuery selects legacy reconciliation scores. Empty fields match all.
type LegacyReconciliationScoreQuery struct {
	Segment   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (l *LegacyReconciliationScoreQuery) Matches(item *LegacyReconciliationScore) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Weight < l.MinWeight {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyReconciliationScoreQuery) Apply(items []*LegacyReconciliationScore) []*LegacyReconciliationScore {
	matched := collections.Filter(items, func(candidate *LegacyReconciliationScore) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyReconciliationScores(store LegacyReconciliationScoreStore, query *LegacyReconciliationScoreQuery) []*LegacyReconciliationScore {
	return query.Apply(store.List())
}

// LegacyReconciliationScoreFactor is one step of the legacy reconciliation score calculation.
type LegacyReconciliationScoreFactor interface {
	Describe() string
	Adjust(item *LegacyReconciliationScore, value float64) float64
}

type FlaggedLegacyReconciliationScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyReconciliationScoreFactor = (*FlaggedLegacyReconciliationScoreAdjuster)(nil)

func (f *FlaggedLegacyReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyReconciliationScoreAdjuster) Adjust(item *LegacyReconciliationScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLegacyReconciliationScoreAdjuster struct {
	Step float64
}

var _ LegacyReconciliationScoreFactor = (*RoundingLegacyReconciliationScoreAdjuster)(nil)

func (r *RoundingLegacyReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyReconciliationScoreAdjuster) Adjust(item *LegacyReconciliationScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLegacyReconciliationScoreAdjuster struct {
	Percent float64
}

var _ LegacyReconciliationScoreFactor = (*PercentLegacyReconciliationScoreAdjuster)(nil)

func (p *PercentLegacyReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyReconciliationScoreAdjuster) Adjust(item *LegacyReconciliationScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapLegacyReconciliationScoreAdjuster struct {
	Cap float64
}

var _ LegacyReconciliationScoreFactor = (*CapLegacyReconciliationScoreAdjuster)(nil)

func (c *CapLegacyReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyReconciliationScoreAdjuster) Adjust(item *LegacyReconciliationScore, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyReconciliationScoreEngine runs the legacy reconciliation score steps in order and keeps a trace of
// each.
type LegacyReconciliationScoreEngine struct {
	Steps   []LegacyReconciliationScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyReconciliationScoreEngine) Evaluate(item *LegacyReconciliationScore) float64 {
	current := item.AdjustedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyReconciliationScoreEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyReconciliationScoreEngine) EvaluateAll(items []*LegacyReconciliationScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyReconciliationScoreEngine(flagsValue *flags.Registry) *LegacyReconciliationScoreEngine {
	return &LegacyReconciliationScoreEngine{
		Steps: []LegacyReconciliationScoreFactor{
			&FlaggedLegacyReconciliationScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-reconciliation-score-regional",
				Percent: -3.1,
			},
			&RoundingLegacyReconciliationScoreAdjuster{Step: 1.0},
			&PercentLegacyReconciliationScoreAdjuster{Percent: -10.7},
			&CapLegacyReconciliationScoreAdjuster{Cap: 24626.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 53872.7,
	}
}

// LegacyReconciliationScoreView how screens and exports show a legacy reconciliation score.
type LegacyReconciliationScoreView struct {
	Code         string
	Name         string
	ContactEmail string
	Aisle        string
	DiscountRate string
	Segment      string
	StartsAtText string
	Weight       string
	TaxCode      string
	StatusLabel  string
}

func ToLegacyReconciliationScoreView(item *LegacyReconciliationScore) *LegacyReconciliationScoreView {
	return &LegacyReconciliationScoreView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 80),
		ContactEmail: text.Truncate(item.ContactEmail, 120),
		Aisle:        item.Aisle,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Segment:      item.Segment,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		TaxCode:      item.TaxCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyReconciliationScoreViews(items []*LegacyReconciliationScore) []*LegacyReconciliationScoreView {
	views := []*LegacyReconciliationScoreView{}
	for _, item := range items {
		views = append(views, ToLegacyReconciliationScoreView(item))
	}
	return views
}

func SumLegacyReconciliationScoreView(view *LegacyReconciliationScoreView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedDiscountRate + float64(parsedStartsAt) + parsedWeight, nil
}

// LegacyReconciliationScoreReport totals of legacy reconciliation scores by segment.
type LegacyReconciliationScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyReconciliationScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyReconciliationScoreReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyReconciliationScoreReport(title string, items []*LegacyReconciliationScore, clockValue clock.Clock) *LegacyReconciliationScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &LegacyReconciliationScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyReconciliationScoreManager moves legacy reconciliation scores through their life cycle and keeps a
// journal of what it did.
type LegacyReconciliationScoreManager struct {
	Store     LegacyReconciliationScoreStore
	Validator *LegacyReconciliationScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyReconciliationScoreEngine
}

func (l *LegacyReconciliationScoreManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyReconciliationScoreManager) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy reconciliation score %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyReconciliationScoreStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LegacyReconciliationScoreManager) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy reconciliation score %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyReconciliationScoreStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LegacyReconciliationScoreManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy reconciliation score %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyReconciliationScoreManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyReconciliationScoreManager(store LegacyReconciliationScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyReconciliationScoreManager {
	return &LegacyReconciliationScoreManager{
		Store:     store,
		Validator: DefaultLegacyReconciliationScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyReconciliationScoreEngine(flagsValue),
	}
}

func MergeLegacyReconciliationScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LegacyReconciliationScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func LegacyReconciliationScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
