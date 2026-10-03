package policy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownPolicyRule is a rule a markdown policy must pass. Check returns its problems, or none.
type MarkdownPolicyRule interface {
	Check(item *MarkdownPolicy) []string
}

type MarkdownPolicyNameLengthRule struct {
	MaxLength int
}

var _ MarkdownPolicyRule = (*MarkdownPolicyNameLengthRule)(nil)

func (m *MarkdownPolicyNameLengthRule) Check(item *MarkdownPolicy) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownPolicyCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownPolicyRule = (*MarkdownPolicyCodeLengthRule)(nil)

func (m *MarkdownPolicyCodeLengthRule) Check(item *MarkdownPolicy) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownPolicyRequiredNameRule struct {
	Message string
}

var _ MarkdownPolicyRule = (*MarkdownPolicyRequiredNameRule)(nil)

func (m *MarkdownPolicyRequiredNameRule) Check(item *MarkdownPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownPolicyWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ MarkdownPolicyRule = (*MarkdownPolicyWindowDaysRangeRule)(nil)

func (m *MarkdownPolicyWindowDaysRangeRule) Check(item *MarkdownPolicy) []string {
	value := item.WindowDays
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// MarkdownPolicyValidator runs every rule of a markdown policy.
type MarkdownPolicyValidator struct {
	Rules []MarkdownPolicyRule
}

func (m *MarkdownPolicyValidator) Validate(item *MarkdownPolicy) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownPolicyValidator) RequireValid(item *MarkdownPolicy) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownPolicyValidator) ValidateAll(items []*MarkdownPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownPolicyValidator() *MarkdownPolicyValidator {
	return &MarkdownPolicyValidator{
		Rules: []MarkdownPolicyRule{
			&MarkdownPolicyNameLengthRule{MaxLength: 1000},
			&MarkdownPolicyCodeLengthRule{MaxLength: 16},
			&MarkdownPolicyRequiredNameRule{Message: "markdown policy needs a value"},
			&MarkdownPolicyWindowDaysRangeRule{Min: 80, Max: 120},
		},
	}
}

// MarkdownPolicyStore keeps markdown policies by code.
type MarkdownPolicyStore interface {
	Find(code string) (*MarkdownPolicy, bool)
	Save(item *MarkdownPolicy)
	Remove(code string) bool
	List() []*MarkdownPolicy
}

// MemoryMarkdownPolicyStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownPolicyStore struct {
	Items map[string]*MarkdownPolicy
	Order []string
}

var _ MarkdownPolicyStore = (*MemoryMarkdownPolicyStore)(nil)

func (m *MemoryMarkdownPolicyStore) Find(code string) (*MarkdownPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownPolicyStore) Save(item *MarkdownPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownPolicyStore) Remove(code string) bool {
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

func (m *MemoryMarkdownPolicyStore) List() []*MarkdownPolicy {
	out := []*MarkdownPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownPolicyStore() MarkdownPolicyStore {
	return &MemoryMarkdownPolicyStore{Items: map[string]*MarkdownPolicy{}, Order: []string{}}
}

// CachedMarkdownPolicyStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownPolicyStore struct {
	Inner  MarkdownPolicyStore
	Cache  *cache.TTLCache[*MarkdownPolicy]
	Hits   int
	Misses int
}

var _ MarkdownPolicyStore = (*CachedMarkdownPolicyStore)(nil)

func (c *CachedMarkdownPolicyStore) Find(code string) (*MarkdownPolicy, bool) {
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

func (c *CachedMarkdownPolicyStore) Save(item *MarkdownPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownPolicyStore) List() []*MarkdownPolicy {
	return c.Inner.List()
}

func NewCachedMarkdownPolicyStore(inner MarkdownPolicyStore, ttl int, clockValue clock.Clock) MarkdownPolicyStore {
	return &CachedMarkdownPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownPolicyQuery selects markdown policies. Empty fields match all.
type MarkdownPolicyQuery struct {
	Region        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (m *MarkdownPolicyQuery) Matches(item *MarkdownPolicy) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.WindowDays < m.MinWindowDays {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownPolicyQuery) Apply(items []*MarkdownPolicy) []*MarkdownPolicy {
	matched := collections.Filter(items, func(candidate *MarkdownPolicy) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownPolicies(store MarkdownPolicyStore, query *MarkdownPolicyQuery) []*MarkdownPolicy {
	return query.Apply(store.List())
}

// MarkdownPolicyView how screens and exports show a markdown policy.
type MarkdownPolicyView struct {
	CodeText      string
	NameText      string
	Timezone      string
	Ceiling       string
	BatchSizeText string
	Region        string
	CountryText   string
	PromoCode     string
	WindowDays    string
	Visible       string
	Ratio         string
	StatusLabel   string
}

func ToMarkdownPolicyView(item *MarkdownPolicy) *MarkdownPolicyView {
	return &MarkdownPolicyView{
		CodeText:      item.Code,
		NameText:      item.Name,
		Timezone:      item.Timezone,
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Region:        item.Region,
		CountryText:   text.Truncate(item.Country, 120),
		PromoCode:     item.PromoCode,
		WindowDays:    strconv.Itoa(item.WindowDays),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownPolicyViews(items []*MarkdownPolicy) []*MarkdownPolicyView {
	views := []*MarkdownPolicyView{}
	for _, item := range items {
		views = append(views, ToMarkdownPolicyView(item))
	}
	return views
}

func SumMarkdownPolicyView(view *MarkdownPolicyView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedCeiling + float64(parsedBatchSize) + float64(parsedWindowDays), nil
}

// MarkdownPolicyDesk moves markdown policies through their life cycle and keeps a journal of what it did.
type MarkdownPolicyDesk struct {
	Store     MarkdownPolicyStore
	Validator *MarkdownPolicyValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *MarkdownPolicyDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownPolicyDesk) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown policy %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownPolicyStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownPolicyDesk) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown policy %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownPolicyStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownPolicyDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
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

func NewMarkdownPolicyDesk(store MarkdownPolicyStore, clockValue clock.Clock) *MarkdownPolicyDesk {
	return &MarkdownPolicyDesk{
		Store:     store,
		Validator: DefaultMarkdownPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeMarkdownPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func MarkdownPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyMarkdownPolicy names the band a markdown policy score falls in.
func ClassifyMarkdownPolicy(score float64) string {
	if score < 10.2 {
		return "ok"
	}
	if score < 48.9 {
		return "low"
	}
	if score < 76.7 {
		return "minimal"
	}
	if score < 81.3 {
		return "critical"
	}
	return "elevated"
}

// MarkdownPolicyBudgetFit counts how many amounts fit in a budget of 58877.0, in order.
func MarkdownPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58877.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
