package planogrampolicy

import (
	"fmt"
	"maps"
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

// RollingPlanogramPolicyRule is a rule a rolling planogram policy must pass. Check returns its problems, or
// none.
type RollingPlanogramPolicyRule interface {
	Check(item *RollingPlanogramPolicy) []string
}

type RollingPlanogramPolicyNameLengthRule struct {
	MaxLength int
}

var _ RollingPlanogramPolicyRule = (*RollingPlanogramPolicyNameLengthRule)(nil)

func (r *RollingPlanogramPolicyNameLengthRule) Check(item *RollingPlanogramPolicy) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPlanogramPolicyMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ RollingPlanogramPolicyRule = (*RollingPlanogramPolicyMarginRateRangeRule)(nil)

func (r *RollingPlanogramPolicyMarginRateRangeRule) Check(item *RollingPlanogramPolicy) []string {
	value := item.MarginRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingPlanogramPolicyCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ RollingPlanogramPolicyRule = (*RollingPlanogramPolicyCreatedAtRangeRule)(nil)

func (r *RollingPlanogramPolicyCreatedAtRangeRule) Check(item *RollingPlanogramPolicy) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, r.Max))
	}
	return problems
}

type RollingPlanogramPolicyChecksumLengthRule struct {
	MaxLength int
}

var _ RollingPlanogramPolicyRule = (*RollingPlanogramPolicyChecksumLengthRule)(nil)

func (r *RollingPlanogramPolicyChecksumLengthRule) Check(item *RollingPlanogramPolicy) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPlanogramPolicyApprovedGuardRule struct {
	Limit int
}

var _ RollingPlanogramPolicyRule = (*RollingPlanogramPolicyApprovedGuardRule)(nil)

func (r *RollingPlanogramPolicyApprovedGuardRule) Check(item *RollingPlanogramPolicy) []string {
	if item.Approved && item.CreatedAt > r.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while approved", item.CreatedAt, r.Limit)}
	}
	return []string{}
}

// RollingPlanogramPolicyValidator runs every rule of a rolling planogram policy.
type RollingPlanogramPolicyValidator struct {
	Rules []RollingPlanogramPolicyRule
}

func (r *RollingPlanogramPolicyValidator) Validate(item *RollingPlanogramPolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingPlanogramPolicyValidator) RequireValid(item *RollingPlanogramPolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingPlanogramPolicyValidator) ValidateAll(items []*RollingPlanogramPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingPlanogramPolicyValidator() *RollingPlanogramPolicyValidator {
	return &RollingPlanogramPolicyValidator{
		Rules: []RollingPlanogramPolicyRule{
			&RollingPlanogramPolicyNameLengthRule{MaxLength: 80},
			&RollingPlanogramPolicyMarginRateRangeRule{Min: 1.3, Max: 3599.9},
			&RollingPlanogramPolicyCreatedAtRangeRule{Min: 80, Max: 120},
			&RollingPlanogramPolicyChecksumLengthRule{MaxLength: 32},
			&RollingPlanogramPolicyApprovedGuardRule{Limit: 16},
		},
	}
}

// RollingPlanogramPolicyStore keeps rolling planogram policies by code.
type RollingPlanogramPolicyStore interface {
	Find(code string) (*RollingPlanogramPolicy, bool)
	Save(item *RollingPlanogramPolicy)
	Remove(code string) bool
	List() []*RollingPlanogramPolicy
}

// MemoryRollingPlanogramPolicyStore keeps records in memory, in the order they were first saved.
type MemoryRollingPlanogramPolicyStore struct {
	Items map[string]*RollingPlanogramPolicy
	Order []string
}

var _ RollingPlanogramPolicyStore = (*MemoryRollingPlanogramPolicyStore)(nil)

func (m *MemoryRollingPlanogramPolicyStore) Find(code string) (*RollingPlanogramPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingPlanogramPolicyStore) Save(item *RollingPlanogramPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingPlanogramPolicyStore) Remove(code string) bool {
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

func (m *MemoryRollingPlanogramPolicyStore) List() []*RollingPlanogramPolicy {
	out := []*RollingPlanogramPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingPlanogramPolicyStore() RollingPlanogramPolicyStore {
	return &MemoryRollingPlanogramPolicyStore{Items: map[string]*RollingPlanogramPolicy{}, Order: []string{}}
}

// CachedRollingPlanogramPolicyStore serves reads from a short-lived cache in front of another store.
type CachedRollingPlanogramPolicyStore struct {
	Inner  RollingPlanogramPolicyStore
	Cache  *cache.TTLCache[*RollingPlanogramPolicy]
	Hits   int
	Misses int
}

var _ RollingPlanogramPolicyStore = (*CachedRollingPlanogramPolicyStore)(nil)

func (c *CachedRollingPlanogramPolicyStore) Find(code string) (*RollingPlanogramPolicy, bool) {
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

func (c *CachedRollingPlanogramPolicyStore) Save(item *RollingPlanogramPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingPlanogramPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingPlanogramPolicyStore) List() []*RollingPlanogramPolicy {
	return c.Inner.List()
}

func NewCachedRollingPlanogramPolicyStore(inner RollingPlanogramPolicyStore, ttl int, clockValue clock.Clock) RollingPlanogramPolicyStore {
	return &CachedRollingPlanogramPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingPlanogramPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingPlanogramPolicyQuery selects rolling planogram policies. Empty fields match all.
type RollingPlanogramPolicyQuery struct {
	Channel      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (r *RollingPlanogramPolicyQuery) Matches(item *RollingPlanogramPolicy) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.CreatedAt < r.MinCreatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingPlanogramPolicyQuery) Apply(items []*RollingPlanogramPolicy) []*RollingPlanogramPolicy {
	matched := collections.Filter(items, func(candidate *RollingPlanogramPolicy) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingPlanogramPolicies(store RollingPlanogramPolicyStore, query *RollingPlanogramPolicyQuery) []*RollingPlanogramPolicy {
	return query.Apply(store.List())
}

// RollingPlanogramPolicyView how screens and exports show a rolling planogram policy.
type RollingPlanogramPolicyView struct {
	CodeText      string
	Name          string
	ApprovedText  string
	CreatedAtText string
	Channel       string
	Checksum      string
	MarginRate    string
	CeilingText   string
	StoreIDText   string
	ShelfCode     string
	Title         string
	StatusLabel   string
}

func ToRollingPlanogramPolicyView(item *RollingPlanogramPolicy) *RollingPlanogramPolicyView {
	return &RollingPlanogramPolicyView{
		CodeText:      item.Code,
		Name:          item.Name,
		ApprovedText:  fmt.Sprintf("%v", item.Approved),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Channel:       item.Channel,
		Checksum:      item.Checksum,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StoreIDText:   item.StoreID,
		ShelfCode:     text.Truncate(item.ShelfCode, 80),
		Title:         item.Title,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingPlanogramPolicyViews(items []*RollingPlanogramPolicy) []*RollingPlanogramPolicyView {
	views := []*RollingPlanogramPolicyView{}
	for _, item := range items {
		views = append(views, ToRollingPlanogramPolicyView(item))
	}
	return views
}

func SumRollingPlanogramPolicyView(view *RollingPlanogramPolicyView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedCreatedAt) + parsedMarginRate + parsedCeiling, nil
}

// RollingPlanogramPolicyReport totals of rolling planogram policies by channel.
type RollingPlanogramPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingPlanogramPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingPlanogramPolicyReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingPlanogramPolicyReport(title string, items []*RollingPlanogramPolicy, clockValue clock.Clock) *RollingPlanogramPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &RollingPlanogramPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingPlanogramPolicyDesk moves rolling planogram policies through their life cycle and keeps a journal of
// what it did.
type RollingPlanogramPolicyDesk struct {
	Store     RollingPlanogramPolicyStore
	Validator *RollingPlanogramPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingPlanogramPolicyDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingPlanogramPolicyDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling planogram policy %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingPlanogramPolicyStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingPlanogramPolicyDesk) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling planogram policy %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingPlanogramPolicyStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingPlanogramPolicyDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingPlanogramPolicyDesk(store RollingPlanogramPolicyStore, clockValue clock.Clock) *RollingPlanogramPolicyDesk {
	return &RollingPlanogramPolicyDesk{
		Store:     store,
		Validator: DefaultRollingPlanogramPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRollingPlanogramPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRollingPlanogramPolicy runs the default retry policy against a probe that succeeds late.
func ProbeRollingPlanogramPolicy() int {
	policy := retry.DefaultPolicy("rolling-planogram-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
