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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyRangeReviewBundleStatus where a legacy range review bundle is in its life cycle.
type LegacyRangeReviewBundleStatus string

const (
	LegacyRangeReviewBundleStatusRequested LegacyRangeReviewBundleStatus = "requested"
	LegacyRangeReviewBundleStatusGranted   LegacyRangeReviewBundleStatus = "granted"
	LegacyRangeReviewBundleStatusRevoked   LegacyRangeReviewBundleStatus = "revoked"
	LegacyRangeReviewBundleStatusExpired   LegacyRangeReviewBundleStatus = "expired"
)

// LegacyRangeReviewBundle is the record of a legacy range review bundle and its current status.
type LegacyRangeReviewBundle struct {
	Code      string
	Title     string
	ListPrice float64
	Quantity  int
	TaxCode   string
	Summary   string
	SKU       string
	Ceiling   float64
	GraceDays int
	Status    LegacyRangeReviewBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyRangeReviewBundle) IsTerminal() bool {
	switch l.Status {
	case LegacyRangeReviewBundleStatusExpired:
		return true
	}
	return false
}

func (l *LegacyRangeReviewBundle) CanMoveTo(next LegacyRangeReviewBundleStatus) bool {
	switch l.Status {
	case LegacyRangeReviewBundleStatusRequested:
		switch next {
		case LegacyRangeReviewBundleStatusGranted, LegacyRangeReviewBundleStatusRevoked:
			return true
		}
		return false
	case LegacyRangeReviewBundleStatusGranted:
		switch next {
		case LegacyRangeReviewBundleStatusRevoked, LegacyRangeReviewBundleStatusExpired:
			return true
		}
		return false
	case LegacyRangeReviewBundleStatusRevoked:
		return next == LegacyRangeReviewBundleStatusExpired
	}
	return false
}

func (l *LegacyRangeReviewBundle) MoveTo(next LegacyRangeReviewBundleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy range review bundle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyRangeReviewBundle) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyRangeReviewBundle) EffectiveValue() float64 {
	return math.Round((l.Ceiling+l.ListPrice)*100) / 100
}

func (l *LegacyRangeReviewBundle) Copy() *LegacyRangeReviewBundle {
	return &LegacyRangeReviewBundle{
		Code:      l.Code,
		Title:     l.Title,
		ListPrice: l.ListPrice,
		Quantity:  l.Quantity,
		TaxCode:   l.TaxCode,
		Summary:   l.Summary,
		SKU:       l.SKU,
		Ceiling:   l.Ceiling,
		GraceDays: l.GraceDays,
		Status:    l.Status,
	}
}

func (l *LegacyRangeReviewBundle) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyRangeReviewBundle starts a legacy range review bundle in status requested.
func NewLegacyRangeReviewBundle(code string, title string) *LegacyRangeReviewBundle {
	return &LegacyRangeReviewBundle{
		Code:      code,
		Title:     title,
		ListPrice: 0.0,
		Quantity:  0,
		TaxCode:   "",
		Summary:   "",
		SKU:       "",
		Ceiling:   0.0,
		GraceDays: 0,
		Status:    LegacyRangeReviewBundleStatusRequested,
	}
}

// LegacyRangeReviewBundleRule is a rule a legacy range review bundle must pass. Check returns its problems,
// or none.
type LegacyRangeReviewBundleRule interface {
	Check(item *LegacyRangeReviewBundle) []string
}

type LegacyRangeReviewBundleAllowedTitleRule struct {
	Allowed []string
}

var _ LegacyRangeReviewBundleRule = (*LegacyRangeReviewBundleAllowedTitleRule)(nil)

func (l *LegacyRangeReviewBundleAllowedTitleRule) Check(item *LegacyRangeReviewBundle) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

type LegacyRangeReviewBundleGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ LegacyRangeReviewBundleRule = (*LegacyRangeReviewBundleGraceDaysRangeRule)(nil)

func (l *LegacyRangeReviewBundleGraceDaysRangeRule) Check(item *LegacyRangeReviewBundle) []string {
	value := item.GraceDays
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyRangeReviewBundleRequiredTitleRule struct {
	Message string
}

var _ LegacyRangeReviewBundleRule = (*LegacyRangeReviewBundleRequiredTitleRule)(nil)

func (l *LegacyRangeReviewBundleRequiredTitleRule) Check(item *LegacyRangeReviewBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyRangeReviewBundleCodeLengthRule struct {
	MaxLength int
}

var _ LegacyRangeReviewBundleRule = (*LegacyRangeReviewBundleCodeLengthRule)(nil)

func (l *LegacyRangeReviewBundleCodeLengthRule) Check(item *LegacyRangeReviewBundle) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyRangeReviewBundleCodePrefixRule struct {
	Prefix string
}

var _ LegacyRangeReviewBundleRule = (*LegacyRangeReviewBundleCodePrefixRule)(nil)

func (l *LegacyRangeReviewBundleCodePrefixRule) Check(item *LegacyRangeReviewBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LegacyRangeReviewBundleValidator runs every rule of a legacy range review bundle.
type LegacyRangeReviewBundleValidator struct {
	Rules []LegacyRangeReviewBundleRule
}

func (l *LegacyRangeReviewBundleValidator) Validate(item *LegacyRangeReviewBundle) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LegacyRangeReviewBundleValidator) RequireValid(item *LegacyRangeReviewBundle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyRangeReviewBundleValidator) ValidateAll(items []*LegacyRangeReviewBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyRangeReviewBundleValidator() *LegacyRangeReviewBundleValidator {
	return &LegacyRangeReviewBundleValidator{
		Rules: []LegacyRangeReviewBundleRule{
			&LegacyRangeReviewBundleAllowedTitleRule{Allowed: []string{"tiered"}},
			&LegacyRangeReviewBundleGraceDaysRangeRule{Min: 32, Max: 86400},
			&LegacyRangeReviewBundleRequiredTitleRule{Message: "legacy range review bundle needs an entry"},
			&LegacyRangeReviewBundleCodeLengthRule{MaxLength: 64},
			&LegacyRangeReviewBundleCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// LegacyRangeReviewBundleStore keeps legacy range review bundles by code.
type LegacyRangeReviewBundleStore interface {
	Find(code string) (*LegacyRangeReviewBundle, bool)
	Save(item *LegacyRangeReviewBundle)
	Remove(code string) bool
	List() []*LegacyRangeReviewBundle
}

// MemoryLegacyRangeReviewBundleStore keeps records in memory, in the order they were first saved.
type MemoryLegacyRangeReviewBundleStore struct {
	Items map[string]*LegacyRangeReviewBundle
	Order []string
}

var _ LegacyRangeReviewBundleStore = (*MemoryLegacyRangeReviewBundleStore)(nil)

func (m *MemoryLegacyRangeReviewBundleStore) Find(code string) (*LegacyRangeReviewBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyRangeReviewBundleStore) Save(item *LegacyRangeReviewBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyRangeReviewBundleStore) Remove(code string) bool {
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

func (m *MemoryLegacyRangeReviewBundleStore) List() []*LegacyRangeReviewBundle {
	out := []*LegacyRangeReviewBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyRangeReviewBundleStore() LegacyRangeReviewBundleStore {
	return &MemoryLegacyRangeReviewBundleStore{Items: map[string]*LegacyRangeReviewBundle{}, Order: []string{}}
}

// CachedLegacyRangeReviewBundleStore serves reads from a short-lived cache in front of another store.
type CachedLegacyRangeReviewBundleStore struct {
	Inner  LegacyRangeReviewBundleStore
	Cache  *cache.TTLCache[*LegacyRangeReviewBundle]
	Hits   int
	Misses int
}

var _ LegacyRangeReviewBundleStore = (*CachedLegacyRangeReviewBundleStore)(nil)

func (c *CachedLegacyRangeReviewBundleStore) Find(code string) (*LegacyRangeReviewBundle, bool) {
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

func (c *CachedLegacyRangeReviewBundleStore) Save(item *LegacyRangeReviewBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyRangeReviewBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyRangeReviewBundleStore) List() []*LegacyRangeReviewBundle {
	return c.Inner.List()
}

func NewCachedLegacyRangeReviewBundleStore(inner LegacyRangeReviewBundleStore, ttl int, clockValue clock.Clock) LegacyRangeReviewBundleStore {
	return &CachedLegacyRangeReviewBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyRangeReviewBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyRangeReviewBundleQuery selects legacy range review bundles. Empty fields match all.
type LegacyRangeReviewBundleQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (l *LegacyRangeReviewBundleQuery) Matches(item *LegacyRangeReviewBundle) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Quantity < l.MinQuantity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyRangeReviewBundleQuery) Apply(items []*LegacyRangeReviewBundle) []*LegacyRangeReviewBundle {
	matched := collections.Filter(items, func(candidate *LegacyRangeReviewBundle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyRangeReviewBundles(store LegacyRangeReviewBundleStore, query *LegacyRangeReviewBundleQuery) []*LegacyRangeReviewBundle {
	return query.Apply(store.List())
}

// LegacyRangeReviewBundleReport totals of legacy range review bundles by title.
type LegacyRangeReviewBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyRangeReviewBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyRangeReviewBundleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildLegacyRangeReviewBundleReport(title string, items []*LegacyRangeReviewBundle, clockValue clock.Clock) *LegacyRangeReviewBundleReport {
	groups := collections.GroupBy(items, func(entry *LegacyRangeReviewBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyRangeReviewBundle) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyRangeReviewBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyRangeReviewBundleService moves legacy range review bundles through their life cycle and keeps a
// journal of what it did.
type LegacyRangeReviewBundleService struct {
	Store     LegacyRangeReviewBundleStore
	Validator *LegacyRangeReviewBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyRangeReviewBundleService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyRangeReviewBundleService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy range review bundle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyRangeReviewBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LegacyRangeReviewBundleService) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy range review bundle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyRangeReviewBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LegacyRangeReviewBundleService) ReviewStale(cutoff int) int {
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

func NewLegacyRangeReviewBundleService(store LegacyRangeReviewBundleStore, clockValue clock.Clock) *LegacyRangeReviewBundleService {
	return &LegacyRangeReviewBundleService{
		Store:     store,
		Validator: DefaultLegacyRangeReviewBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLegacyRangeReviewBundle names the band a legacy range review bundle score falls in.
func ClassifyLegacyRangeReviewBundle(score float64) string {
	if score < 2.9 {
		return "high"
	}
	if score < 7.7 {
		return "critical"
	}
	if score < 96.0 {
		return "minimal"
	}
	return "watch"
}

func MergeLegacyRangeReviewBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeLegacyRangeReviewBundle runs the default retry policy against a probe that succeeds late.
func ProbeLegacyRangeReviewBundle() int {
	policy := retry.DefaultPolicy("legacy-range-review-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
