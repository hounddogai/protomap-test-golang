// Package estimate holds the preference estimate records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package estimate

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

// PreferenceEstimateStatus where a preference estimate is in its life cycle.
type PreferenceEstimateStatus string

const (
	PreferenceEstimateStatusProposed  PreferenceEstimateStatus = "proposed"
	PreferenceEstimateStatusApproved  PreferenceEstimateStatus = "approved"
	PreferenceEstimateStatusRejected  PreferenceEstimateStatus = "rejected"
	PreferenceEstimateStatusWithdrawn PreferenceEstimateStatus = "withdrawn"
)

// PreferenceEstimate is a preference estimate as the preference team keeps it.
type PreferenceEstimate struct {
	Code       string
	Name       string
	BasketSize int
	Category   string
	Minimum    float64
	Region     string
	Title      string
	Status     PreferenceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceEstimate) IsTerminal() bool {
	switch p.Status {
	case PreferenceEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (p *PreferenceEstimate) CanMoveTo(next PreferenceEstimateStatus) bool {
	switch p.Status {
	case PreferenceEstimateStatusProposed:
		switch next {
		case PreferenceEstimateStatusApproved, PreferenceEstimateStatusRejected:
			return true
		}
		return false
	case PreferenceEstimateStatusApproved:
		switch next {
		case PreferenceEstimateStatusRejected, PreferenceEstimateStatusWithdrawn:
			return true
		}
		return false
	case PreferenceEstimateStatusRejected:
		switch next {
		case PreferenceEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceEstimate) MoveTo(next PreferenceEstimateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference estimate %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceEstimate) Label() string {
	return fmt.Sprintf("%v %v", "preference estimate", p.Code)
}

func (p *PreferenceEstimate) EffectiveValue() float64 {
	return math.Round((p.Minimum-float64(p.BasketSize))*100) / 100
}

func (p *PreferenceEstimate) Copy() *PreferenceEstimate {
	return &PreferenceEstimate{
		Code:       p.Code,
		Name:       p.Name,
		BasketSize: p.BasketSize,
		Category:   p.Category,
		Minimum:    p.Minimum,
		Region:     p.Region,
		Title:      p.Title,
		Status:     p.Status,
	}
}

func (p *PreferenceEstimate) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPreferenceEstimate starts a preference estimate in status proposed.
func NewPreferenceEstimate(code string, name string) *PreferenceEstimate {
	return &PreferenceEstimate{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		Category:   "",
		Minimum:    0.0,
		Region:     "",
		Title:      "",
		Status:     PreferenceEstimateStatusProposed,
	}
}

// PreferenceEstimateRule is a rule a preference estimate must pass. Check returns its problems, or none.
type PreferenceEstimateRule interface {
	Check(item *PreferenceEstimate) []string
}

type PreferenceEstimateRequiredNameRule struct {
	Message string
}

var _ PreferenceEstimateRule = (*PreferenceEstimateRequiredNameRule)(nil)

func (p *PreferenceEstimateRequiredNameRule) Check(item *PreferenceEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceEstimateRequiredCategoryRule struct {
	Message string
}

var _ PreferenceEstimateRule = (*PreferenceEstimateRequiredCategoryRule)(nil)

func (p *PreferenceEstimateRequiredCategoryRule) Check(item *PreferenceEstimate) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceEstimateCategoryLengthRule struct {
	MaxLength int
}

var _ PreferenceEstimateRule = (*PreferenceEstimateCategoryLengthRule)(nil)

func (p *PreferenceEstimateCategoryLengthRule) Check(item *PreferenceEstimate) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceEstimateMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceEstimateRule = (*PreferenceEstimateMinimumRangeRule)(nil)

func (p *PreferenceEstimateMinimumRangeRule) Check(item *PreferenceEstimate) []string {
	value := item.Minimum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceEstimateBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PreferenceEstimateRule = (*PreferenceEstimateBasketSizeRangeRule)(nil)

func (p *PreferenceEstimateBasketSizeRangeRule) Check(item *PreferenceEstimate) []string {
	value := item.BasketSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PreferenceEstimateValidator runs every rule of a preference estimate.
type PreferenceEstimateValidator struct {
	Rules []PreferenceEstimateRule
}

func (p *PreferenceEstimateValidator) Validate(item *PreferenceEstimate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceEstimateValidator) RequireValid(item *PreferenceEstimate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceEstimateValidator) ValidateAll(items []*PreferenceEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceEstimateValidator() *PreferenceEstimateValidator {
	return &PreferenceEstimateValidator{
		Rules: []PreferenceEstimateRule{
			&PreferenceEstimateRequiredNameRule{Message: "preference estimate needs this field"},
			&PreferenceEstimateRequiredCategoryRule{Message: "preference estimate needs an entry"},
			&PreferenceEstimateCategoryLengthRule{MaxLength: 255},
			&PreferenceEstimateMinimumRangeRule{Min: 1.1, Max: 2633.5},
			&PreferenceEstimateBasketSizeRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// PreferenceEstimateStore keeps preference estimates by code.
type PreferenceEstimateStore interface {
	Find(code string) (*PreferenceEstimate, bool)
	Save(item *PreferenceEstimate)
	Remove(code string) bool
	List() []*PreferenceEstimate
}

// MemoryPreferenceEstimateStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceEstimateStore struct {
	Items map[string]*PreferenceEstimate
	Order []string
}

var _ PreferenceEstimateStore = (*MemoryPreferenceEstimateStore)(nil)

func (m *MemoryPreferenceEstimateStore) Find(code string) (*PreferenceEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceEstimateStore) Save(item *PreferenceEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceEstimateStore) Remove(code string) bool {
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

func (m *MemoryPreferenceEstimateStore) List() []*PreferenceEstimate {
	out := []*PreferenceEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceEstimateStore() PreferenceEstimateStore {
	return &MemoryPreferenceEstimateStore{Items: map[string]*PreferenceEstimate{}, Order: []string{}}
}

// CachedPreferenceEstimateStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceEstimateStore struct {
	Inner  PreferenceEstimateStore
	Cache  *cache.TTLCache[*PreferenceEstimate]
	Hits   int
	Misses int
}

var _ PreferenceEstimateStore = (*CachedPreferenceEstimateStore)(nil)

func (c *CachedPreferenceEstimateStore) Find(code string) (*PreferenceEstimate, bool) {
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

func (c *CachedPreferenceEstimateStore) Save(item *PreferenceEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceEstimateStore) List() []*PreferenceEstimate {
	return c.Inner.List()
}

func NewCachedPreferenceEstimateStore(inner PreferenceEstimateStore, ttl int, clockValue clock.Clock) PreferenceEstimateStore {
	return &CachedPreferenceEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceEstimateQuery selects preference estimates. Empty fields match all.
type PreferenceEstimateQuery struct {
	Category   string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PreferenceEstimateQuery) Matches(item *PreferenceEstimate) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceEstimateQuery) Apply(items []*PreferenceEstimate) []*PreferenceEstimate {
	matched := collections.Filter(items, func(candidate *PreferenceEstimate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceEstimates(store PreferenceEstimateStore, query *PreferenceEstimateQuery) []*PreferenceEstimate {
	return query.Apply(store.List())
}

// PreferenceEstimateView how screens and exports show a preference estimate.
type PreferenceEstimateView struct {
	CodeText    string
	Name        string
	BasketSize  string
	Category    string
	Minimum     string
	RegionText  string
	TitleText   string
	StatusLabel string
}

func ToPreferenceEstimateView(item *PreferenceEstimate) *PreferenceEstimateView {
	return &PreferenceEstimateView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 40),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Category:    item.Category,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		RegionText:  item.Region,
		TitleText:   text.Truncate(item.Title, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceEstimateViews(items []*PreferenceEstimate) []*PreferenceEstimateView {
	views := []*PreferenceEstimateView{}
	for _, item := range items {
		views = append(views, ToPreferenceEstimateView(item))
	}
	return views
}

func SumPreferenceEstimateView(view *PreferenceEstimateView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedBasketSize) + parsedMinimum, nil
}

// PreferenceEstimateReport totals of preference estimates by category.
type PreferenceEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceEstimateReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceEstimateReport(title string, items []*PreferenceEstimate, clockValue clock.Clock) *PreferenceEstimateReport {
	groups := collections.GroupBy(items, func(entry *PreferenceEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PreferenceEstimate) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PreferenceEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PreferenceEstimateService moves preference estimates through their life cycle and keeps a journal of what
// it did.
type PreferenceEstimateService struct {
	Store     PreferenceEstimateStore
	Validator *PreferenceEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceEstimateService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceEstimateService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference estimate %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PreferenceEstimateService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference estimate %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PreferenceEstimateService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPreferenceEstimateService(store PreferenceEstimateStore, clockValue clock.Clock) *PreferenceEstimateService {
	return &PreferenceEstimateService{
		Store:     store,
		Validator: DefaultPreferenceEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePreferenceEstimate runs the default retry policy against a probe that succeeds late.
func ProbePreferenceEstimate() int {
	policy := retry.DefaultPolicy("preference-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePreferenceEstimateCode puts a preference estimate code in its canonical PE- form.
func NormalizePreferenceEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PE-") {
		return clean
	}
	return fmt.Sprintf("PE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PreferenceEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyPreferenceEstimate names the band a preference estimate score falls in.
func ClassifyPreferenceEstimate(score float64) string {
	if score < 5.9 {
		return "elevated"
	}
	if score < 38.0 {
		return "ok"
	}
	if score < 60.8 {
		return "watch"
	}
	return "minimal"
}
