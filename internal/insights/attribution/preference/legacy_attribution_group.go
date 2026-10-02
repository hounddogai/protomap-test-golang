package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyAttributionGroupStatus where a legacy attribution group is in its life cycle.
type LegacyAttributionGroupStatus string

const (
	LegacyAttributionGroupStatusCreated   LegacyAttributionGroupStatus = "created"
	LegacyAttributionGroupStatusValidated LegacyAttributionGroupStatus = "validated"
	LegacyAttributionGroupStatusPublished LegacyAttributionGroupStatus = "published"
	LegacyAttributionGroupStatusRetired   LegacyAttributionGroupStatus = "retired"
)

// LegacyAttributionGroup is a legacy attribution group. Its code is unique within a tenant.
type LegacyAttributionGroup struct {
	Code        string
	Name        string
	Archived    bool
	Rate        float64
	PromoCode   string
	Brand       string
	Description string
	Summary     string
	Status      LegacyAttributionGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyAttributionGroup) IsTerminal() bool {
	switch l.Status {
	case LegacyAttributionGroupStatusRetired:
		return true
	}
	return false
}

func (l *LegacyAttributionGroup) CanMoveTo(next LegacyAttributionGroupStatus) bool {
	switch l.Status {
	case LegacyAttributionGroupStatusCreated:
		switch next {
		case LegacyAttributionGroupStatusPublished:
			return true
		}
		return false
	case LegacyAttributionGroupStatusValidated:
		return next == LegacyAttributionGroupStatusPublished || next == LegacyAttributionGroupStatusRetired
	case LegacyAttributionGroupStatusPublished:
		switch next {
		case LegacyAttributionGroupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyAttributionGroup) MoveTo(next LegacyAttributionGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy attribution group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyAttributionGroup) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LegacyAttributionGroup) MeasuredValue() float64 {
	return l.Rate
}

func (l *LegacyAttributionGroup) Copy() *LegacyAttributionGroup {
	return &LegacyAttributionGroup{
		Code:        l.Code,
		Name:        l.Name,
		Archived:    l.Archived,
		Rate:        l.Rate,
		PromoCode:   l.PromoCode,
		Brand:       l.Brand,
		Description: l.Description,
		Summary:     l.Summary,
		Status:      l.Status,
	}
}

func (l *LegacyAttributionGroup) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyAttributionGroup starts a legacy attribution group in status created.
func NewLegacyAttributionGroup(code string, name string) *LegacyAttributionGroup {
	return &LegacyAttributionGroup{
		Code:        code,
		Name:        name,
		Archived:    false,
		Rate:        0.0,
		PromoCode:   "",
		Brand:       "",
		Description: "",
		Summary:     "",
		Status:      LegacyAttributionGroupStatusCreated,
	}
}

// LegacyAttributionGroupRule is a rule a legacy attribution group must pass. Check returns its problems, or
// none.
type LegacyAttributionGroupRule interface {
	Check(item *LegacyAttributionGroup) []string
}

type LegacyAttributionGroupCodePrefixRule struct {
	Prefix string
}

var _ LegacyAttributionGroupRule = (*LegacyAttributionGroupCodePrefixRule)(nil)

func (l *LegacyAttributionGroupCodePrefixRule) Check(item *LegacyAttributionGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyAttributionGroupRequiredBrandRule struct {
	Message string
}

var _ LegacyAttributionGroupRule = (*LegacyAttributionGroupRequiredBrandRule)(nil)

func (l *LegacyAttributionGroupRequiredBrandRule) Check(item *LegacyAttributionGroup) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyAttributionGroupRequiredNameRule struct {
	Message string
}

var _ LegacyAttributionGroupRule = (*LegacyAttributionGroupRequiredNameRule)(nil)

func (l *LegacyAttributionGroupRequiredNameRule) Check(item *LegacyAttributionGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyAttributionGroupValidator runs every rule of a legacy attribution group.
type LegacyAttributionGroupValidator struct {
	Rules []LegacyAttributionGroupRule
}

func (l *LegacyAttributionGroupValidator) Validate(item *LegacyAttributionGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyAttributionGroupValidator) RequireValid(item *LegacyAttributionGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyAttributionGroupValidator) ValidateAll(items []*LegacyAttributionGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyAttributionGroupValidator() *LegacyAttributionGroupValidator {
	return &LegacyAttributionGroupValidator{
		Rules: []LegacyAttributionGroupRule{
			&LegacyAttributionGroupCodePrefixRule{Prefix: "Q"},
			&LegacyAttributionGroupRequiredBrandRule{Message: "legacy attribution group needs this field"},
			&LegacyAttributionGroupRequiredNameRule{Message: "legacy attribution group needs a value"},
		},
	}
}

// LegacyAttributionGroupStore keeps legacy attribution groups by code.
type LegacyAttributionGroupStore interface {
	Find(code string) (*LegacyAttributionGroup, bool)
	Save(item *LegacyAttributionGroup)
	Remove(code string) bool
	List() []*LegacyAttributionGroup
}

// MemoryLegacyAttributionGroupStore keeps records in memory, in the order they were first saved.
type MemoryLegacyAttributionGroupStore struct {
	Items map[string]*LegacyAttributionGroup
	Order []string
}

var _ LegacyAttributionGroupStore = (*MemoryLegacyAttributionGroupStore)(nil)

func (m *MemoryLegacyAttributionGroupStore) Find(code string) (*LegacyAttributionGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyAttributionGroupStore) Save(item *LegacyAttributionGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyAttributionGroupStore) Remove(code string) bool {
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

func (m *MemoryLegacyAttributionGroupStore) List() []*LegacyAttributionGroup {
	out := []*LegacyAttributionGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyAttributionGroupStore() LegacyAttributionGroupStore {
	return &MemoryLegacyAttributionGroupStore{Items: map[string]*LegacyAttributionGroup{}, Order: []string{}}
}

// CachedLegacyAttributionGroupStore serves reads from a short-lived cache in front of another store.
type CachedLegacyAttributionGroupStore struct {
	Inner  LegacyAttributionGroupStore
	Cache  *cache.TTLCache[*LegacyAttributionGroup]
	Hits   int
	Misses int
}

var _ LegacyAttributionGroupStore = (*CachedLegacyAttributionGroupStore)(nil)

func (c *CachedLegacyAttributionGroupStore) Find(code string) (*LegacyAttributionGroup, bool) {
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

func (c *CachedLegacyAttributionGroupStore) Save(item *LegacyAttributionGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyAttributionGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyAttributionGroupStore) List() []*LegacyAttributionGroup {
	return c.Inner.List()
}

func NewCachedLegacyAttributionGroupStore(inner LegacyAttributionGroupStore, ttl int, clockValue clock.Clock) LegacyAttributionGroupStore {
	return &CachedLegacyAttributionGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyAttributionGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyAttributionGroupQuery selects legacy attribution groups. Empty fields match all.
type LegacyAttributionGroupQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *LegacyAttributionGroupQuery) Matches(item *LegacyAttributionGroup) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyAttributionGroupQuery) Apply(items []*LegacyAttributionGroup) []*LegacyAttributionGroup {
	matched := collections.Filter(items, func(candidate *LegacyAttributionGroup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyAttributionGroups(store LegacyAttributionGroupStore, query *LegacyAttributionGroupQuery) []*LegacyAttributionGroup {
	return query.Apply(store.List())
}

// LegacyAttributionGroupReport totals of legacy attribution groups by name.
type LegacyAttributionGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyAttributionGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyAttributionGroupReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLegacyAttributionGroupReport(title string, items []*LegacyAttributionGroup, clockValue clock.Clock) *LegacyAttributionGroupReport {
	groups := collections.GroupBy(items, func(entry *LegacyAttributionGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyAttributionGroup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyAttributionGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyAttributionGroupService moves legacy attribution groups through their life cycle and keeps a journal
// of what it did.
type LegacyAttributionGroupService struct {
	Store     LegacyAttributionGroupStore
	Validator *LegacyAttributionGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyAttributionGroupService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyAttributionGroupService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy attribution group %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyAttributionGroupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LegacyAttributionGroupService) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy attribution group %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyAttributionGroupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LegacyAttributionGroupService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLegacyAttributionGroupService(store LegacyAttributionGroupStore, clockValue clock.Clock) *LegacyAttributionGroupService {
	return &LegacyAttributionGroupService{
		Store:     store,
		Validator: DefaultLegacyAttributionGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLegacyAttributionGroup names the band a legacy attribution group score falls in.
func ClassifyLegacyAttributionGroup(score float64) string {
	if score < 47.8 {
		return "low"
	}
	if score < 62.1 {
		return "minimal"
	}
	if score < 69.4 {
		return "elevated"
	}
	if score < 89.9 {
		return "medium"
	}
	return "critical"
}

func MergeLegacyAttributionGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeLegacyAttributionGroup runs the default retry policy against a probe that succeeds late.
func ProbeLegacyAttributionGroup() int {
	policy := retry.DefaultPolicy("legacy-attribution-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
