// Package rule holds the manual endless aisle rule records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package rule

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

// ManualEndlessAisleRuleStatus where a manual endless aisle rule is in its life cycle.
type ManualEndlessAisleRuleStatus string

const (
	ManualEndlessAisleRuleStatusProposed  ManualEndlessAisleRuleStatus = "proposed"
	ManualEndlessAisleRuleStatusApproved  ManualEndlessAisleRuleStatus = "approved"
	ManualEndlessAisleRuleStatusRejected  ManualEndlessAisleRuleStatus = "rejected"
	ManualEndlessAisleRuleStatusWithdrawn ManualEndlessAisleRuleStatus = "withdrawn"
)

// ManualEndlessAisleRule is a manual endless aisle rule. Its code is unique within a tenant.
type ManualEndlessAisleRule struct {
	Code         string
	Label        string
	Attributes   map[string]string
	ContactEmail string
	UpdatedAt    int
	Amount       float64
	GraceDays    int
	EndsAt       int
	Status       ManualEndlessAisleRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualEndlessAisleRule) IsTerminal() bool {
	switch m.Status {
	case ManualEndlessAisleRuleStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualEndlessAisleRule) CanMoveTo(next ManualEndlessAisleRuleStatus) bool {
	switch m.Status {
	case ManualEndlessAisleRuleStatusProposed:
		return next == ManualEndlessAisleRuleStatusRejected
	case ManualEndlessAisleRuleStatusApproved:
		return next == ManualEndlessAisleRuleStatusRejected
	case ManualEndlessAisleRuleStatusRejected:
		switch next {
		case ManualEndlessAisleRuleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualEndlessAisleRule) MoveTo(next ManualEndlessAisleRuleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual endless aisle rule %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualEndlessAisleRule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual endless aisle rule", m.Code)
}

func (m *ManualEndlessAisleRule) Attribute(key string, fallback string) string {
	found, ok := m.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (m *ManualEndlessAisleRule) ProjectedLoad() float64 {
	return math.Round((float64(m.GraceDays)-float64(m.UpdatedAt))*100) / 100
}

func (m *ManualEndlessAisleRule) Copy() *ManualEndlessAisleRule {
	return &ManualEndlessAisleRule{
		Code:         m.Code,
		Label:        m.Label,
		Attributes:   m.Attributes,
		ContactEmail: m.ContactEmail,
		UpdatedAt:    m.UpdatedAt,
		Amount:       m.Amount,
		GraceDays:    m.GraceDays,
		EndsAt:       m.EndsAt,
		Status:       m.Status,
	}
}

func (m *ManualEndlessAisleRule) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualEndlessAisleRule starts a manual endless aisle rule in status proposed.
func NewManualEndlessAisleRule(code string, label string) *ManualEndlessAisleRule {
	return &ManualEndlessAisleRule{
		Code:         code,
		Label:        label,
		Attributes:   map[string]string{},
		ContactEmail: "",
		UpdatedAt:    0,
		Amount:       0.0,
		GraceDays:    0,
		EndsAt:       0,
		Status:       ManualEndlessAisleRuleStatusProposed,
	}
}

// ManualEndlessAisleRuleRule is a rule a manual endless aisle rule must pass. Check returns its problems, or
// none.
type ManualEndlessAisleRuleRule interface {
	Check(item *ManualEndlessAisleRule) []string
}

type ManualEndlessAisleRuleCodePrefixRule struct {
	Prefix string
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleCodePrefixRule)(nil)

func (m *ManualEndlessAisleRuleCodePrefixRule) Check(item *ManualEndlessAisleRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualEndlessAisleRuleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleUpdatedAtRangeRule)(nil)

func (m *ManualEndlessAisleRuleUpdatedAtRangeRule) Check(item *ManualEndlessAisleRule) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, m.Max))
	}
	return problems
}

type ManualEndlessAisleRuleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleEndsAtRangeRule)(nil)

func (m *ManualEndlessAisleRuleEndsAtRangeRule) Check(item *ManualEndlessAisleRule) []string {
	value := item.EndsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualEndlessAisleRuleLabelLengthRule struct {
	MaxLength int
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleLabelLengthRule)(nil)

func (m *ManualEndlessAisleRuleLabelLengthRule) Check(item *ManualEndlessAisleRule) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualEndlessAisleRuleAllowedContactEmailRule struct {
	Allowed []string
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleAllowedContactEmailRule)(nil)

func (m *ManualEndlessAisleRuleAllowedContactEmailRule) Check(item *ManualEndlessAisleRule) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is inconsistent", item.ContactEmail)}
	}
	return []string{}
}

type ManualEndlessAisleRuleRequiredContactEmailRule struct {
	Message string
}

var _ ManualEndlessAisleRuleRule = (*ManualEndlessAisleRuleRequiredContactEmailRule)(nil)

func (m *ManualEndlessAisleRuleRequiredContactEmailRule) Check(item *ManualEndlessAisleRule) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualEndlessAisleRuleValidator runs every rule of a manual endless aisle rule.
type ManualEndlessAisleRuleValidator struct {
	Rules []ManualEndlessAisleRuleRule
}

func (m *ManualEndlessAisleRuleValidator) Validate(item *ManualEndlessAisleRule) []string {
	problems := []string{}
	for _, ruleValue := range m.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualEndlessAisleRuleValidator) RequireValid(item *ManualEndlessAisleRule) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualEndlessAisleRuleValidator) ValidateAll(items []*ManualEndlessAisleRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualEndlessAisleRuleValidator() *ManualEndlessAisleRuleValidator {
	return &ManualEndlessAisleRuleValidator{
		Rules: []ManualEndlessAisleRuleRule{
			&ManualEndlessAisleRuleCodePrefixRule{Prefix: "X"},
			&ManualEndlessAisleRuleUpdatedAtRangeRule{Min: 255, Max: 86400},
			&ManualEndlessAisleRuleEndsAtRangeRule{Min: 1000, Max: 3600},
			&ManualEndlessAisleRuleLabelLengthRule{MaxLength: 120},
			&ManualEndlessAisleRuleAllowedContactEmailRule{Allowed: []string{"adaptive", "tiered"}},
			&ManualEndlessAisleRuleRequiredContactEmailRule{Message: "manual endless aisle rule needs a value"},
		},
	}
}

// ManualEndlessAisleRuleStore keeps manual endless aisle rules by code.
type ManualEndlessAisleRuleStore interface {
	Find(code string) (*ManualEndlessAisleRule, bool)
	Save(item *ManualEndlessAisleRule)
	Remove(code string) bool
	List() []*ManualEndlessAisleRule
}

// MemoryManualEndlessAisleRuleStore keeps records in memory, in the order they were first saved.
type MemoryManualEndlessAisleRuleStore struct {
	Items map[string]*ManualEndlessAisleRule
	Order []string
}

var _ ManualEndlessAisleRuleStore = (*MemoryManualEndlessAisleRuleStore)(nil)

func (m *MemoryManualEndlessAisleRuleStore) Find(code string) (*ManualEndlessAisleRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualEndlessAisleRuleStore) Save(item *ManualEndlessAisleRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualEndlessAisleRuleStore) Remove(code string) bool {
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

func (m *MemoryManualEndlessAisleRuleStore) List() []*ManualEndlessAisleRule {
	out := []*ManualEndlessAisleRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualEndlessAisleRuleStore() ManualEndlessAisleRuleStore {
	return &MemoryManualEndlessAisleRuleStore{Items: map[string]*ManualEndlessAisleRule{}, Order: []string{}}
}

// CachedManualEndlessAisleRuleStore serves reads from a short-lived cache in front of another store.
type CachedManualEndlessAisleRuleStore struct {
	Inner  ManualEndlessAisleRuleStore
	Cache  *cache.TTLCache[*ManualEndlessAisleRule]
	Hits   int
	Misses int
}

var _ ManualEndlessAisleRuleStore = (*CachedManualEndlessAisleRuleStore)(nil)

func (c *CachedManualEndlessAisleRuleStore) Find(code string) (*ManualEndlessAisleRule, bool) {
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

func (c *CachedManualEndlessAisleRuleStore) Save(item *ManualEndlessAisleRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualEndlessAisleRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualEndlessAisleRuleStore) List() []*ManualEndlessAisleRule {
	return c.Inner.List()
}

func NewCachedManualEndlessAisleRuleStore(inner ManualEndlessAisleRuleStore, ttl int, clockValue clock.Clock) ManualEndlessAisleRuleStore {
	return &CachedManualEndlessAisleRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualEndlessAisleRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualEndlessAisleRuleQuery selects manual endless aisle rules. Empty fields match all.
type ManualEndlessAisleRuleQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (m *ManualEndlessAisleRuleQuery) Matches(item *ManualEndlessAisleRule) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.UpdatedAt < m.MinUpdatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualEndlessAisleRuleQuery) Apply(items []*ManualEndlessAisleRule) []*ManualEndlessAisleRule {
	matched := collections.Filter(items, func(candidate *ManualEndlessAisleRule) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualEndlessAisleRules(store ManualEndlessAisleRuleStore, query *ManualEndlessAisleRuleQuery) []*ManualEndlessAisleRule {
	return query.Apply(store.List())
}

// ManualEndlessAisleRuleStep is one step of the manual endless aisle rule calculation.
type ManualEndlessAisleRuleStep interface {
	Describe() string
	Adjust(item *ManualEndlessAisleRule, value float64) float64
}

type ManualEndlessAisleRuleUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ManualEndlessAisleRuleStep = (*ManualEndlessAisleRuleUpdatedAtOffsetAdjuster)(nil)

func (m *ManualEndlessAisleRuleUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", m.Weight)
}

func (m *ManualEndlessAisleRuleUpdatedAtOffsetAdjuster) Adjust(item *ManualEndlessAisleRule, value float64) float64 {
	return value + float64(item.UpdatedAt)*m.Weight
}

type PercentManualEndlessAisleRuleAdjuster struct {
	Percent float64
}

var _ ManualEndlessAisleRuleStep = (*PercentManualEndlessAisleRuleAdjuster)(nil)

func (p *PercentManualEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualEndlessAisleRuleAdjuster) Adjust(item *ManualEndlessAisleRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedManualEndlessAisleRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualEndlessAisleRuleStep = (*FlaggedManualEndlessAisleRuleAdjuster)(nil)

func (f *FlaggedManualEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualEndlessAisleRuleAdjuster) Adjust(item *ManualEndlessAisleRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingManualEndlessAisleRuleAdjuster struct {
	Step float64
}

var _ ManualEndlessAisleRuleStep = (*RoundingManualEndlessAisleRuleAdjuster)(nil)

func (r *RoundingManualEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualEndlessAisleRuleAdjuster) Adjust(item *ManualEndlessAisleRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ManualEndlessAisleRuleEngine runs the manual endless aisle rule steps in order and keeps a trace of each.
type ManualEndlessAisleRuleEngine struct {
	Steps   []ManualEndlessAisleRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualEndlessAisleRuleEngine) Run(item *ManualEndlessAisleRule) float64 {
	current := item.ProjectedLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualEndlessAisleRuleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualEndlessAisleRuleEngine) EvaluateAll(items []*ManualEndlessAisleRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualEndlessAisleRuleEngine(flagsValue *flags.Registry) *ManualEndlessAisleRuleEngine {
	return &ManualEndlessAisleRuleEngine{
		Steps: []ManualEndlessAisleRuleStep{
			&ManualEndlessAisleRuleUpdatedAtOffsetAdjuster{Weight: 0.17},
			&PercentManualEndlessAisleRuleAdjuster{Percent: -14.5},
			&FlaggedManualEndlessAisleRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-endless-aisle-rule-global",
				Percent: 0.4,
			},
			&RoundingManualEndlessAisleRuleAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 26363.4,
	}
}

// ManualEndlessAisleRuleView how screens and exports show a manual endless aisle rule.
type ManualEndlessAisleRuleView struct {
	Code          string
	Label         string
	ContactEmail  string
	UpdatedAtText string
	Amount        string
	GraceDays     string
	EndsAt        string
	StatusLabel   string
}

func ToManualEndlessAisleRuleView(item *ManualEndlessAisleRule) *ManualEndlessAisleRuleView {
	return &ManualEndlessAisleRuleView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		ContactEmail:  text.Truncate(item.ContactEmail, 40),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		EndsAt:        strconv.Itoa(item.EndsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToManualEndlessAisleRuleViews(items []*ManualEndlessAisleRule) []*ManualEndlessAisleRuleView {
	views := []*ManualEndlessAisleRuleView{}
	for _, item := range items {
		views = append(views, ToManualEndlessAisleRuleView(item))
	}
	return views
}

func SumManualEndlessAisleRuleView(view *ManualEndlessAisleRuleView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedAmount + float64(parsedGraceDays), nil
}

// ManualEndlessAisleRuleReport totals of manual endless aisle rules by label.
type ManualEndlessAisleRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualEndlessAisleRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualEndlessAisleRuleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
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

func BuildManualEndlessAisleRuleReport(title string, items []*ManualEndlessAisleRule, clockValue clock.Clock) *ManualEndlessAisleRuleReport {
	groups := collections.GroupBy(items, func(entry *ManualEndlessAisleRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualEndlessAisleRule) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualEndlessAisleRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualEndlessAisleRuleService moves manual endless aisle rules through their life cycle and keeps a journal
// of what it did.
type ManualEndlessAisleRuleService struct {
	Store     ManualEndlessAisleRuleStore
	Validator *ManualEndlessAisleRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualEndlessAisleRuleEngine
}

func (m *ManualEndlessAisleRuleService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualEndlessAisleRuleService) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual endless aisle rule %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualEndlessAisleRuleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *ManualEndlessAisleRuleService) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual endless aisle rule %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualEndlessAisleRuleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *ManualEndlessAisleRuleService) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual endless aisle rule %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualEndlessAisleRuleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewManualEndlessAisleRuleService(store ManualEndlessAisleRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualEndlessAisleRuleService {
	return &ManualEndlessAisleRuleService{
		Store:     store,
		Validator: DefaultManualEndlessAisleRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualEndlessAisleRuleEngine(flagsValue),
	}
}

// ClassifyManualEndlessAisleRule names the band a manual endless aisle rule score falls in.
func ClassifyManualEndlessAisleRule(score float64) string {
	if score < 38.6 {
		return "minimal"
	}
	if score < 64.4 {
		return "medium"
	}
	if score < 93.9 {
		return "ok"
	}
	if score < 96.7 {
		return "critical"
	}
	return "elevated"
}

func ManualEndlessAisleRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func ManualEndlessAisleRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeManualEndlessAisleRuleCode puts a manual endless aisle rule code in its canonical MEAR- form.
func NormalizeManualEndlessAisleRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MEAR-") {
		return clean
	}
	return fmt.Sprintf("MEAR-%v", strings.ReplaceAll(clean, " ", "-"))
}
