package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientShipFromStoreTemplateStatus where a lenient ship from store template is in its life cycle.
type LenientShipFromStoreTemplateStatus string

const (
	LenientShipFromStoreTemplateStatusOpen     LenientShipFromStoreTemplateStatus = "open"
	LenientShipFromStoreTemplateStatusInReview LenientShipFromStoreTemplateStatus = "in_review"
	LenientShipFromStoreTemplateStatusResolved LenientShipFromStoreTemplateStatus = "resolved"
	LenientShipFromStoreTemplateStatusReopened LenientShipFromStoreTemplateStatus = "reopened"
	LenientShipFromStoreTemplateStatusArchived LenientShipFromStoreTemplateStatus = "archived"
)

// LenientShipFromStoreTemplate is the record of a lenient ship from store template and its current status.
type LenientShipFromStoreTemplate struct {
	Code         string
	Title        string
	StoreID      string
	Threshold    float64
	Region       string
	Capacity     int
	Brand        string
	DiscountRate float64
	Status       LenientShipFromStoreTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientShipFromStoreTemplate) IsTerminal() bool {
	switch l.Status {
	case LenientShipFromStoreTemplateStatusArchived:
		return true
	}
	return false
}

func (l *LenientShipFromStoreTemplate) CanMoveTo(next LenientShipFromStoreTemplateStatus) bool {
	switch l.Status {
	case LenientShipFromStoreTemplateStatusOpen:
		return next == LenientShipFromStoreTemplateStatusInReview || next == LenientShipFromStoreTemplateStatusReopened
	case LenientShipFromStoreTemplateStatusInReview:
		return next == LenientShipFromStoreTemplateStatusReopened
	case LenientShipFromStoreTemplateStatusResolved:
		return next == LenientShipFromStoreTemplateStatusReopened || next == LenientShipFromStoreTemplateStatusArchived
	case LenientShipFromStoreTemplateStatusReopened:
		return next == LenientShipFromStoreTemplateStatusArchived
	}
	return false
}

func (l *LenientShipFromStoreTemplate) MoveTo(next LenientShipFromStoreTemplateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient ship from store template %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientShipFromStoreTemplate) Label() string {
	return fmt.Sprintf("%v %v", "lenient ship from store template", l.Code)
}

func (l *LenientShipFromStoreTemplate) WeightedExposure() float64 {
	return math.Round(float64(l.Capacity)*l.Threshold*100) / 100
}

func (l *LenientShipFromStoreTemplate) Copy() *LenientShipFromStoreTemplate {
	return &LenientShipFromStoreTemplate{
		Code:         l.Code,
		Title:        l.Title,
		StoreID:      l.StoreID,
		Threshold:    l.Threshold,
		Region:       l.Region,
		Capacity:     l.Capacity,
		Brand:        l.Brand,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *LenientShipFromStoreTemplate) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLenientShipFromStoreTemplate starts a lenient ship from store template in status open.
func NewLenientShipFromStoreTemplate(code string, title string) *LenientShipFromStoreTemplate {
	return &LenientShipFromStoreTemplate{
		Code:         code,
		Title:        title,
		StoreID:      "",
		Threshold:    0.0,
		Region:       "",
		Capacity:     0,
		Brand:        "",
		DiscountRate: 0.0,
		Status:       LenientShipFromStoreTemplateStatusOpen,
	}
}

// LenientShipFromStoreTemplateRule is a rule a lenient ship from store template must pass. Check returns its
// problems, or none.
type LenientShipFromStoreTemplateRule interface {
	Check(item *LenientShipFromStoreTemplate) []string
}

type LenientShipFromStoreTemplateRequiredCodeRule struct {
	Message string
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateRequiredCodeRule)(nil)

func (l *LenientShipFromStoreTemplateRequiredCodeRule) Check(item *LenientShipFromStoreTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShipFromStoreTemplateRequiredTitleRule struct {
	Message string
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateRequiredTitleRule)(nil)

func (l *LenientShipFromStoreTemplateRequiredTitleRule) Check(item *LenientShipFromStoreTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShipFromStoreTemplateDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateDiscountRateRangeRule)(nil)

func (l *LenientShipFromStoreTemplateDiscountRateRangeRule) Check(item *LenientShipFromStoreTemplate) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, l.Max))
	}
	return problems
}

type LenientShipFromStoreTemplateStoreIDLengthRule struct {
	MaxLength int
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateStoreIDLengthRule)(nil)

func (l *LenientShipFromStoreTemplateStoreIDLengthRule) Check(item *LenientShipFromStoreTemplate) []string {
	size := len(item.StoreID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShipFromStoreTemplateRequiredRegionRule struct {
	Message string
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateRequiredRegionRule)(nil)

func (l *LenientShipFromStoreTemplateRequiredRegionRule) Check(item *LenientShipFromStoreTemplate) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShipFromStoreTemplateCodePrefixRule struct {
	Prefix string
}

var _ LenientShipFromStoreTemplateRule = (*LenientShipFromStoreTemplateCodePrefixRule)(nil)

func (l *LenientShipFromStoreTemplateCodePrefixRule) Check(item *LenientShipFromStoreTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientShipFromStoreTemplateValidator runs every rule of a lenient ship from store template.
type LenientShipFromStoreTemplateValidator struct {
	Rules []LenientShipFromStoreTemplateRule
}

func (l *LenientShipFromStoreTemplateValidator) Validate(item *LenientShipFromStoreTemplate) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientShipFromStoreTemplateValidator) RequireValid(item *LenientShipFromStoreTemplate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientShipFromStoreTemplateValidator) ValidateAll(items []*LenientShipFromStoreTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientShipFromStoreTemplateValidator() *LenientShipFromStoreTemplateValidator {
	return &LenientShipFromStoreTemplateValidator{
		Rules: []LenientShipFromStoreTemplateRule{
			&LenientShipFromStoreTemplateRequiredCodeRule{
				Message: "lenient ship from store template needs an entry",
			},
			&LenientShipFromStoreTemplateRequiredTitleRule{
				Message: "lenient ship from store template needs a value",
			},
			&LenientShipFromStoreTemplateDiscountRateRangeRule{Min: 4.4, Max: 4695.2},
			&LenientShipFromStoreTemplateStoreIDLengthRule{MaxLength: 16},
			&LenientShipFromStoreTemplateRequiredRegionRule{
				Message: "lenient ship from store template needs a value",
			},
			&LenientShipFromStoreTemplateCodePrefixRule{Prefix: "X"},
		},
	}
}

// LenientShipFromStoreTemplateStore keeps lenient ship from store templates by code.
type LenientShipFromStoreTemplateStore interface {
	Find(code string) (*LenientShipFromStoreTemplate, bool)
	Save(item *LenientShipFromStoreTemplate)
	Remove(code string) bool
	List() []*LenientShipFromStoreTemplate
}

// MemoryLenientShipFromStoreTemplateStore keeps records in memory, in the order they were first saved.
type MemoryLenientShipFromStoreTemplateStore struct {
	Items map[string]*LenientShipFromStoreTemplate
	Order []string
}

var _ LenientShipFromStoreTemplateStore = (*MemoryLenientShipFromStoreTemplateStore)(nil)

func (m *MemoryLenientShipFromStoreTemplateStore) Find(code string) (*LenientShipFromStoreTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientShipFromStoreTemplateStore) Save(item *LenientShipFromStoreTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientShipFromStoreTemplateStore) Remove(code string) bool {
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

func (m *MemoryLenientShipFromStoreTemplateStore) List() []*LenientShipFromStoreTemplate {
	out := []*LenientShipFromStoreTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientShipFromStoreTemplateStore() LenientShipFromStoreTemplateStore {
	return &MemoryLenientShipFromStoreTemplateStore{
		Items: map[string]*LenientShipFromStoreTemplate{},
		Order: []string{},
	}
}

// CachedLenientShipFromStoreTemplateStore serves reads from a short-lived cache in front of another store.
type CachedLenientShipFromStoreTemplateStore struct {
	Inner  LenientShipFromStoreTemplateStore
	Cache  *cache.TTLCache[*LenientShipFromStoreTemplate]
	Hits   int
	Misses int
}

var _ LenientShipFromStoreTemplateStore = (*CachedLenientShipFromStoreTemplateStore)(nil)

func (c *CachedLenientShipFromStoreTemplateStore) Find(code string) (*LenientShipFromStoreTemplate, bool) {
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

func (c *CachedLenientShipFromStoreTemplateStore) Save(item *LenientShipFromStoreTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientShipFromStoreTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientShipFromStoreTemplateStore) List() []*LenientShipFromStoreTemplate {
	return c.Inner.List()
}

func NewCachedLenientShipFromStoreTemplateStore(inner LenientShipFromStoreTemplateStore, ttl int, clockValue clock.Clock) LenientShipFromStoreTemplateStore {
	return &CachedLenientShipFromStoreTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientShipFromStoreTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientShipFromStoreTemplateQuery selects lenient ship from store templates. Empty fields match all.
type LenientShipFromStoreTemplateQuery struct {
	Region       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LenientShipFromStoreTemplateQuery) Matches(item *LenientShipFromStoreTemplate) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientShipFromStoreTemplateQuery) Apply(items []*LenientShipFromStoreTemplate) []*LenientShipFromStoreTemplate {
	matched := collections.Filter(items, func(candidate *LenientShipFromStoreTemplate) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientShipFromStoreTemplates(store LenientShipFromStoreTemplateStore, query *LenientShipFromStoreTemplateQuery) []*LenientShipFromStoreTemplate {
	return query.Apply(store.List())
}

// LenientShipFromStoreTemplateReport totals of lenient ship from store templates by region.
type LenientShipFromStoreTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientShipFromStoreTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientShipFromStoreTemplateReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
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

func BuildLenientShipFromStoreTemplateReport(title string, items []*LenientShipFromStoreTemplate, clockValue clock.Clock) *LenientShipFromStoreTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &LenientShipFromStoreTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientShipFromStoreTemplateDesk moves lenient ship from store templates through their life cycle and keeps
// a journal of what it did.
type LenientShipFromStoreTemplateDesk struct {
	Store     LenientShipFromStoreTemplateStore
	Validator *LenientShipFromStoreTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientShipFromStoreTemplateDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientShipFromStoreTemplateDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient ship from store template %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientShipFromStoreTemplateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LenientShipFromStoreTemplateDesk) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient ship from store template %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientShipFromStoreTemplateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LenientShipFromStoreTemplateDesk) Scan(cutoff int) int {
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

func NewLenientShipFromStoreTemplateDesk(store LenientShipFromStoreTemplateStore, clockValue clock.Clock) *LenientShipFromStoreTemplateDesk {
	return &LenientShipFromStoreTemplateDesk{
		Store:     store,
		Validator: DefaultLenientShipFromStoreTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientShipFromStoreTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func LenientShipFromStoreTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
