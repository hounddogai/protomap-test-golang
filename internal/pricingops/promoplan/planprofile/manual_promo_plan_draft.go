package planprofile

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

// ManualPromoPlanDraftStatus where a manual promo plan draft is in its life cycle.
type ManualPromoPlanDraftStatus string

const (
	ManualPromoPlanDraftStatusProposed  ManualPromoPlanDraftStatus = "proposed"
	ManualPromoPlanDraftStatusApproved  ManualPromoPlanDraftStatus = "approved"
	ManualPromoPlanDraftStatusRejected  ManualPromoPlanDraftStatus = "rejected"
	ManualPromoPlanDraftStatusWithdrawn ManualPromoPlanDraftStatus = "withdrawn"
)

// ManualPromoPlanDraft is a manual promo plan draft. Its code is unique within a tenant.
type ManualPromoPlanDraft struct {
	Code      string
	Label     string
	Locale    string
	PackSize  int
	CreatedAt int
	ListPrice float64
	Rate      float64
	Ceiling   float64
	Status    ManualPromoPlanDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPromoPlanDraft) IsTerminal() bool {
	switch m.Status {
	case ManualPromoPlanDraftStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualPromoPlanDraft) CanMoveTo(next ManualPromoPlanDraftStatus) bool {
	switch m.Status {
	case ManualPromoPlanDraftStatusProposed:
		switch next {
		case ManualPromoPlanDraftStatusWithdrawn:
			return true
		}
		return false
	case ManualPromoPlanDraftStatusApproved:
		return next == ManualPromoPlanDraftStatusRejected || next == ManualPromoPlanDraftStatusWithdrawn
	case ManualPromoPlanDraftStatusRejected:
		return next == ManualPromoPlanDraftStatusWithdrawn
	}
	return false
}

func (m *ManualPromoPlanDraft) MoveTo(next ManualPromoPlanDraftStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual promo plan draft %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualPromoPlanDraft) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Label)
}

func (m *ManualPromoPlanDraft) EffectiveValue() float64 {
	return math.Round((m.Ceiling-m.ListPrice)*100) / 100
}

func (m *ManualPromoPlanDraft) Copy() *ManualPromoPlanDraft {
	return &ManualPromoPlanDraft{
		Code:      m.Code,
		Label:     m.Label,
		Locale:    m.Locale,
		PackSize:  m.PackSize,
		CreatedAt: m.CreatedAt,
		ListPrice: m.ListPrice,
		Rate:      m.Rate,
		Ceiling:   m.Ceiling,
		Status:    m.Status,
	}
}

func (m *ManualPromoPlanDraft) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewManualPromoPlanDraft starts a manual promo plan draft in status proposed.
func NewManualPromoPlanDraft(code string, label string) *ManualPromoPlanDraft {
	return &ManualPromoPlanDraft{
		Code:      code,
		Label:     label,
		Locale:    "",
		PackSize:  0,
		CreatedAt: 0,
		ListPrice: 0.0,
		Rate:      0.0,
		Ceiling:   0.0,
		Status:    ManualPromoPlanDraftStatusProposed,
	}
}

// ManualPromoPlanDraftRule is a rule a manual promo plan draft must pass. Check returns its problems, or
// none.
type ManualPromoPlanDraftRule interface {
	Check(item *ManualPromoPlanDraft) []string
}

type ManualPromoPlanDraftCodePrefixRule struct {
	Prefix string
}

var _ ManualPromoPlanDraftRule = (*ManualPromoPlanDraftCodePrefixRule)(nil)

func (m *ManualPromoPlanDraftCodePrefixRule) Check(item *ManualPromoPlanDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualPromoPlanDraftRequiredLocaleRule struct {
	Message string
}

var _ ManualPromoPlanDraftRule = (*ManualPromoPlanDraftRequiredLocaleRule)(nil)

func (m *ManualPromoPlanDraftRequiredLocaleRule) Check(item *ManualPromoPlanDraft) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPromoPlanDraftCodeLengthRule struct {
	MaxLength int
}

var _ ManualPromoPlanDraftRule = (*ManualPromoPlanDraftCodeLengthRule)(nil)

func (m *ManualPromoPlanDraftCodeLengthRule) Check(item *ManualPromoPlanDraft) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPromoPlanDraftLocaleLengthRule struct {
	MaxLength int
}

var _ ManualPromoPlanDraftRule = (*ManualPromoPlanDraftLocaleLengthRule)(nil)

func (m *ManualPromoPlanDraftLocaleLengthRule) Check(item *ManualPromoPlanDraft) []string {
	size := len(item.Locale)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPromoPlanDraftCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualPromoPlanDraftRule = (*ManualPromoPlanDraftCreatedAtRangeRule)(nil)

func (m *ManualPromoPlanDraftCreatedAtRangeRule) Check(item *ManualPromoPlanDraft) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, m.Max))
	}
	return problems
}

// ManualPromoPlanDraftValidator runs every rule of a manual promo plan draft.
type ManualPromoPlanDraftValidator struct {
	Rules []ManualPromoPlanDraftRule
}

func (m *ManualPromoPlanDraftValidator) Validate(item *ManualPromoPlanDraft) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualPromoPlanDraftValidator) RequireValid(item *ManualPromoPlanDraft) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPromoPlanDraftValidator) ValidateAll(items []*ManualPromoPlanDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPromoPlanDraftValidator() *ManualPromoPlanDraftValidator {
	return &ManualPromoPlanDraftValidator{
		Rules: []ManualPromoPlanDraftRule{
			&ManualPromoPlanDraftCodePrefixRule{Prefix: "Q"},
			&ManualPromoPlanDraftRequiredLocaleRule{Message: "manual promo plan draft needs a value"},
			&ManualPromoPlanDraftCodeLengthRule{MaxLength: 120},
			&ManualPromoPlanDraftLocaleLengthRule{MaxLength: 255},
			&ManualPromoPlanDraftCreatedAtRangeRule{Min: 64, Max: 3600},
		},
	}
}

// ManualPromoPlanDraftStore keeps manual promo plan drafts by code.
type ManualPromoPlanDraftStore interface {
	Find(code string) (*ManualPromoPlanDraft, bool)
	Save(item *ManualPromoPlanDraft)
	Remove(code string) bool
	List() []*ManualPromoPlanDraft
}

// MemoryManualPromoPlanDraftStore keeps records in memory, in the order they were first saved.
type MemoryManualPromoPlanDraftStore struct {
	Items map[string]*ManualPromoPlanDraft
	Order []string
}

var _ ManualPromoPlanDraftStore = (*MemoryManualPromoPlanDraftStore)(nil)

func (m *MemoryManualPromoPlanDraftStore) Find(code string) (*ManualPromoPlanDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualPromoPlanDraftStore) Save(item *ManualPromoPlanDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualPromoPlanDraftStore) Remove(code string) bool {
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

func (m *MemoryManualPromoPlanDraftStore) List() []*ManualPromoPlanDraft {
	out := []*ManualPromoPlanDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualPromoPlanDraftStore() ManualPromoPlanDraftStore {
	return &MemoryManualPromoPlanDraftStore{Items: map[string]*ManualPromoPlanDraft{}, Order: []string{}}
}

// CachedManualPromoPlanDraftStore serves reads from a short-lived cache in front of another store.
type CachedManualPromoPlanDraftStore struct {
	Inner  ManualPromoPlanDraftStore
	Cache  *cache.TTLCache[*ManualPromoPlanDraft]
	Hits   int
	Misses int
}

var _ ManualPromoPlanDraftStore = (*CachedManualPromoPlanDraftStore)(nil)

func (c *CachedManualPromoPlanDraftStore) Find(code string) (*ManualPromoPlanDraft, bool) {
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

func (c *CachedManualPromoPlanDraftStore) Save(item *ManualPromoPlanDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualPromoPlanDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualPromoPlanDraftStore) List() []*ManualPromoPlanDraft {
	return c.Inner.List()
}

func NewCachedManualPromoPlanDraftStore(inner ManualPromoPlanDraftStore, ttl int, clockValue clock.Clock) ManualPromoPlanDraftStore {
	return &CachedManualPromoPlanDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualPromoPlanDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualPromoPlanDraftQuery selects manual promo plan drafts. Empty fields match all.
type ManualPromoPlanDraftQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (m *ManualPromoPlanDraftQuery) Matches(item *ManualPromoPlanDraft) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.ListPrice < m.MinListPrice {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualPromoPlanDraftQuery) Apply(items []*ManualPromoPlanDraft) []*ManualPromoPlanDraft {
	matched := collections.Filter(items, func(candidate *ManualPromoPlanDraft) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualPromoPlanDrafts(store ManualPromoPlanDraftStore, query *ManualPromoPlanDraftQuery) []*ManualPromoPlanDraft {
	return query.Apply(store.List())
}

// ManualPromoPlanDraftFactor is one step of the manual promo plan draft calculation.
type ManualPromoPlanDraftFactor interface {
	Describe() string
	Adjust(item *ManualPromoPlanDraft, value float64) float64
}

type RoundingManualPromoPlanDraftAdjuster struct {
	Step float64
}

var _ ManualPromoPlanDraftFactor = (*RoundingManualPromoPlanDraftAdjuster)(nil)

func (r *RoundingManualPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualPromoPlanDraftAdjuster) Adjust(item *ManualPromoPlanDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentManualPromoPlanDraftAdjuster struct {
	Percent float64
}

var _ ManualPromoPlanDraftFactor = (*PercentManualPromoPlanDraftAdjuster)(nil)

func (p *PercentManualPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualPromoPlanDraftAdjuster) Adjust(item *ManualPromoPlanDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleManualPromoPlanDraftAdjuster struct {
	Factors map[string]float64
}

var _ ManualPromoPlanDraftFactor = (*LocaleManualPromoPlanDraftAdjuster)(nil)

func (l *LocaleManualPromoPlanDraftAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleManualPromoPlanDraftAdjuster) Adjust(item *ManualPromoPlanDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualPromoPlanDraftEngine runs the manual promo plan draft steps in order and keeps a trace of each.
type ManualPromoPlanDraftEngine struct {
	Steps   []ManualPromoPlanDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualPromoPlanDraftEngine) Evaluate(item *ManualPromoPlanDraft) float64 {
	current := item.EffectiveValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualPromoPlanDraftEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualPromoPlanDraftEngine) EvaluateAll(items []*ManualPromoPlanDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualPromoPlanDraftEngine() *ManualPromoPlanDraftEngine {
	return &ManualPromoPlanDraftEngine{
		Steps: []ManualPromoPlanDraftFactor{
			&RoundingManualPromoPlanDraftAdjuster{Step: 0.25},
			&PercentManualPromoPlanDraftAdjuster{Percent: -15.5},
			&LocaleManualPromoPlanDraftAdjuster{Factors: map[string]float64{"retail": 1.33, "online": 1.29}},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 55697.3,
	}
}

// ManualPromoPlanDraftView how screens and exports show a manual promo plan draft.
type ManualPromoPlanDraftView struct {
	Code        string
	Label       string
	LocaleText  string
	PackSize    string
	CreatedAt   string
	ListPrice   string
	Rate        string
	CeilingText string
	StatusLabel string
}

func ToManualPromoPlanDraftView(item *ManualPromoPlanDraft) *ManualPromoPlanDraftView {
	return &ManualPromoPlanDraftView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 120),
		LocaleText:  item.Locale,
		PackSize:    strconv.Itoa(item.PackSize),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualPromoPlanDraftViews(items []*ManualPromoPlanDraft) []*ManualPromoPlanDraftView {
	views := []*ManualPromoPlanDraftView{}
	for _, item := range items {
		views = append(views, ToManualPromoPlanDraftView(item))
	}
	return views
}

func SumManualPromoPlanDraftView(view *ManualPromoPlanDraftView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedCreatedAt) + parsedListPrice, nil
}

// ManualPromoPlanDraftReport totals of manual promo plan drafts by locale.
type ManualPromoPlanDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualPromoPlanDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualPromoPlanDraftReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualPromoPlanDraftReport(title string, items []*ManualPromoPlanDraft, clockValue clock.Clock) *ManualPromoPlanDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &ManualPromoPlanDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualPromoPlanDraftManager moves manual promo plan drafts through their life cycle and keeps a journal of
// what it did.
type ManualPromoPlanDraftManager struct {
	Store     ManualPromoPlanDraftStore
	Validator *ManualPromoPlanDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualPromoPlanDraftEngine
}

func (m *ManualPromoPlanDraftManager) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualPromoPlanDraftManager) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual promo plan draft %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualPromoPlanDraftStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *ManualPromoPlanDraftManager) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual promo plan draft %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualPromoPlanDraftStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *ManualPromoPlanDraftManager) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual promo plan draft %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualPromoPlanDraftManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewManualPromoPlanDraftManager(store ManualPromoPlanDraftStore, clockValue clock.Clock) *ManualPromoPlanDraftManager {
	return &ManualPromoPlanDraftManager{
		Store:     store,
		Validator: DefaultManualPromoPlanDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualPromoPlanDraftEngine(),
	}
}

func ManualPromoPlanDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ManualPromoPlanDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeManualPromoPlanDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
