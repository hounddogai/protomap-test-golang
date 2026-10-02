package allocation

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

// CommissionRuleStatus where a commission rule is in its life cycle.
type CommissionRuleStatus string

const (
	CommissionRuleStatusPlanned    CommissionRuleStatus = "planned"
	CommissionRuleStatusScheduled  CommissionRuleStatus = "scheduled"
	CommissionRuleStatusInProgress CommissionRuleStatus = "in_progress"
	CommissionRuleStatusCompleted  CommissionRuleStatus = "completed"
	CommissionRuleStatusCancelled  CommissionRuleStatus = "cancelled"
)

// CommissionRule is one commission rule, with what the planners need to act on it.
type CommissionRule struct {
	Code    string
	Label   string
	Unit    string
	EndsAt  int
	TaxCode string
	Status  CommissionRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionRule) IsTerminal() bool {
	switch c.Status {
	case CommissionRuleStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionRule) CanMoveTo(next CommissionRuleStatus) bool {
	switch c.Status {
	case CommissionRuleStatusPlanned:
		return next == CommissionRuleStatusInProgress || next == CommissionRuleStatusCompleted
	case CommissionRuleStatusScheduled:
		return next == CommissionRuleStatusInProgress
	case CommissionRuleStatusInProgress:
		return next == CommissionRuleStatusCancelled
	case CommissionRuleStatusCompleted:
		switch next {
		case CommissionRuleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionRule) MoveTo(next CommissionRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CommissionRule) MeasuredValue() float64 {
	return float64(c.EndsAt)
}

func (c *CommissionRule) Copy() *CommissionRule {
	return &CommissionRule{
		Code:    c.Code,
		Label:   c.Label,
		Unit:    c.Unit,
		EndsAt:  c.EndsAt,
		TaxCode: c.TaxCode,
		Status:  c.Status,
	}
}

func (c *CommissionRule) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCommissionRule starts a commission rule in status planned.
func NewCommissionRule(code string, label string) *CommissionRule {
	return &CommissionRule{
		Code:    code,
		Label:   label,
		Unit:    "",
		EndsAt:  0,
		TaxCode: "",
		Status:  CommissionRuleStatusPlanned,
	}
}

// CommissionRuleRule is a rule a commission rule must pass. Check returns its problems, or none.
type CommissionRuleRule interface {
	Check(item *CommissionRule) []string
}

type CommissionRuleUnitLengthRule struct {
	MaxLength int
}

var _ CommissionRuleRule = (*CommissionRuleUnitLengthRule)(nil)

func (c *CommissionRuleUnitLengthRule) Check(item *CommissionRule) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionRuleEndsAtRangeRule struct {
	Min int
	Max int
}

var _ CommissionRuleRule = (*CommissionRuleEndsAtRangeRule)(nil)

func (c *CommissionRuleEndsAtRangeRule) Check(item *CommissionRule) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionRuleRequiredCodeRule struct {
	Message string
}

var _ CommissionRuleRule = (*CommissionRuleRequiredCodeRule)(nil)

func (c *CommissionRuleRequiredCodeRule) Check(item *CommissionRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionRuleAllowedCodeRule struct {
	Allowed []string
}

var _ CommissionRuleRule = (*CommissionRuleAllowedCodeRule)(nil)

func (c *CommissionRuleAllowedCodeRule) Check(item *CommissionRule) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type CommissionRuleTaxCodeLengthRule struct {
	MaxLength int
}

var _ CommissionRuleRule = (*CommissionRuleTaxCodeLengthRule)(nil)

func (c *CommissionRuleTaxCodeLengthRule) Check(item *CommissionRule) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionRuleValidator runs every rule of a commission rule.
type CommissionRuleValidator struct {
	Rules []CommissionRuleRule
}

func (c *CommissionRuleValidator) Validate(item *CommissionRule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionRuleValidator) RequireValid(item *CommissionRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionRuleValidator) ValidateAll(items []*CommissionRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionRuleValidator() *CommissionRuleValidator {
	return &CommissionRuleValidator{
		Rules: []CommissionRuleRule{
			&CommissionRuleUnitLengthRule{MaxLength: 86400},
			&CommissionRuleEndsAtRangeRule{Min: 32, Max: 120},
			&CommissionRuleRequiredCodeRule{Message: "commission rule needs this field"},
			&CommissionRuleAllowedCodeRule{Allowed: []string{}},
			&CommissionRuleTaxCodeLengthRule{MaxLength: 86400},
		},
	}
}

// CommissionRuleStore keeps commission rules by code.
type CommissionRuleStore interface {
	Find(code string) (*CommissionRule, bool)
	Save(item *CommissionRule)
	Remove(code string) bool
	List() []*CommissionRule
}

// MemoryCommissionRuleStore keeps records in memory, in the order they were first saved.
type MemoryCommissionRuleStore struct {
	Items map[string]*CommissionRule
	Order []string
}

var _ CommissionRuleStore = (*MemoryCommissionRuleStore)(nil)

func (m *MemoryCommissionRuleStore) Find(code string) (*CommissionRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionRuleStore) Save(item *CommissionRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionRuleStore) Remove(code string) bool {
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

func (m *MemoryCommissionRuleStore) List() []*CommissionRule {
	out := []*CommissionRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionRuleStore() CommissionRuleStore {
	return &MemoryCommissionRuleStore{Items: map[string]*CommissionRule{}, Order: []string{}}
}

// CachedCommissionRuleStore serves reads from a short-lived cache in front of another store.
type CachedCommissionRuleStore struct {
	Inner  CommissionRuleStore
	Cache  *cache.TTLCache[*CommissionRule]
	Hits   int
	Misses int
}

var _ CommissionRuleStore = (*CachedCommissionRuleStore)(nil)

func (c *CachedCommissionRuleStore) Find(code string) (*CommissionRule, bool) {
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

func (c *CachedCommissionRuleStore) Save(item *CommissionRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionRuleStore) List() []*CommissionRule {
	return c.Inner.List()
}

func NewCachedCommissionRuleStore(inner CommissionRuleStore, ttl int, clockValue clock.Clock) CommissionRuleStore {
	return &CachedCommissionRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionRuleQuery selects commission rules. Empty fields match all.
type CommissionRuleQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CommissionRuleQuery) Matches(item *CommissionRule) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionRuleQuery) Apply(items []*CommissionRule) []*CommissionRule {
	matched := collections.Filter(items, func(candidate *CommissionRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionRules(store CommissionRuleStore, query *CommissionRuleQuery) []*CommissionRule {
	return query.Apply(store.List())
}

// CommissionRuleView how screens and exports show a commission rule.
type CommissionRuleView struct {
	Code        string
	Label       string
	Unit        string
	EndsAtText  string
	TaxCode     string
	StatusLabel string
}

func ToCommissionRuleView(item *CommissionRule) *CommissionRuleView {
	return &CommissionRuleView{
		Code:        text.Truncate(item.Code, 40),
		Label:       item.Label,
		Unit:        item.Unit,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		TaxCode:     text.Truncate(item.TaxCode, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionRuleViews(items []*CommissionRule) []*CommissionRuleView {
	views := []*CommissionRuleView{}
	for _, item := range items {
		views = append(views, ToCommissionRuleView(item))
	}
	return views
}

func SumCommissionRuleView(view *CommissionRuleView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// CommissionRuleReport totals of commission rules by unit.
type CommissionRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionRuleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionRuleReport(title string, items []*CommissionRule, clockValue clock.Clock) *CommissionRuleReport {
	groups := collections.GroupBy(items, func(entry *CommissionRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionRule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeCommissionRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CommissionRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
