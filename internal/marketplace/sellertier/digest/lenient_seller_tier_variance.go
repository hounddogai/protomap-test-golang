package digest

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

// LenientSellerTierVarianceStatus where a lenient seller tier variance is in its life cycle.
type LenientSellerTierVarianceStatus string

const (
	LenientSellerTierVarianceStatusPlanned    LenientSellerTierVarianceStatus = "planned"
	LenientSellerTierVarianceStatusScheduled  LenientSellerTierVarianceStatus = "scheduled"
	LenientSellerTierVarianceStatusInProgress LenientSellerTierVarianceStatus = "in_progress"
	LenientSellerTierVarianceStatusCompleted  LenientSellerTierVarianceStatus = "completed"
	LenientSellerTierVarianceStatusCancelled  LenientSellerTierVarianceStatus = "cancelled"
)

// LenientSellerTierVariance is a lenient seller tier variance as the seller tier team keeps it.
type LenientSellerTierVariance struct {
	Code      string
	Name      string
	StartsAt  int
	StoreID   string
	Amount    float64
	Tags      []string
	UnitPrice float64
	Status    LenientSellerTierVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientSellerTierVariance) IsTerminal() bool {
	switch l.Status {
	case LenientSellerTierVarianceStatusCancelled:
		return true
	}
	return false
}

func (l *LenientSellerTierVariance) CanMoveTo(next LenientSellerTierVarianceStatus) bool {
	switch l.Status {
	case LenientSellerTierVarianceStatusPlanned:
		switch next {
		case LenientSellerTierVarianceStatusScheduled, LenientSellerTierVarianceStatusCompleted:
			return true
		}
		return false
	case LenientSellerTierVarianceStatusScheduled:
		switch next {
		case LenientSellerTierVarianceStatusInProgress, LenientSellerTierVarianceStatusCancelled:
			return true
		}
		return false
	case LenientSellerTierVarianceStatusInProgress:
		switch next {
		case LenientSellerTierVarianceStatusCompleted, LenientSellerTierVarianceStatusCancelled:
			return true
		}
		return false
	case LenientSellerTierVarianceStatusCompleted:
		return next == LenientSellerTierVarianceStatusCancelled
	}
	return false
}

func (l *LenientSellerTierVariance) MoveTo(next LenientSellerTierVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient seller tier variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientSellerTierVariance) Label() string {
	return fmt.Sprintf("%v %v", "lenient seller tier variance", l.Code)
}

func (l *LenientSellerTierVariance) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LenientSellerTierVariance) WeightedVolume() float64 {
	return math.Round((l.Amount-l.UnitPrice)*100) / 100
}

func (l *LenientSellerTierVariance) Copy() *LenientSellerTierVariance {
	return &LenientSellerTierVariance{
		Code:      l.Code,
		Name:      l.Name,
		StartsAt:  l.StartsAt,
		StoreID:   l.StoreID,
		Amount:    l.Amount,
		Tags:      l.Tags,
		UnitPrice: l.UnitPrice,
		Status:    l.Status,
	}
}

func (l *LenientSellerTierVariance) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientSellerTierVariance starts a lenient seller tier variance in status planned.
func NewLenientSellerTierVariance(code string, name string) *LenientSellerTierVariance {
	return &LenientSellerTierVariance{
		Code:      code,
		Name:      name,
		StartsAt:  0,
		StoreID:   "",
		Amount:    0.0,
		Tags:      []string{},
		UnitPrice: 0.0,
		Status:    LenientSellerTierVarianceStatusPlanned,
	}
}

// LenientSellerTierVarianceRule is a rule a lenient seller tier variance must pass. Check returns its
// problems, or none.
type LenientSellerTierVarianceRule interface {
	Check(item *LenientSellerTierVariance) []string
}

type LenientSellerTierVarianceAmountRangeRule struct {
	Min float64
	Max float64
}

var _ LenientSellerTierVarianceRule = (*LenientSellerTierVarianceAmountRangeRule)(nil)

func (l *LenientSellerTierVarianceAmountRangeRule) Check(item *LenientSellerTierVariance) []string {
	value := item.Amount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, l.Max))
	}
	return problems
}

type LenientSellerTierVarianceCodeLengthRule struct {
	MaxLength int
}

var _ LenientSellerTierVarianceRule = (*LenientSellerTierVarianceCodeLengthRule)(nil)

func (l *LenientSellerTierVarianceCodeLengthRule) Check(item *LenientSellerTierVariance) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientSellerTierVarianceUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LenientSellerTierVarianceRule = (*LenientSellerTierVarianceUnitPriceRangeRule)(nil)

func (l *LenientSellerTierVarianceUnitPriceRangeRule) Check(item *LenientSellerTierVariance) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, l.Max))
	}
	return problems
}

type LenientSellerTierVarianceNameLengthRule struct {
	MaxLength int
}

var _ LenientSellerTierVarianceRule = (*LenientSellerTierVarianceNameLengthRule)(nil)

func (l *LenientSellerTierVarianceNameLengthRule) Check(item *LenientSellerTierVariance) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientSellerTierVarianceValidator runs every rule of a lenient seller tier variance.
type LenientSellerTierVarianceValidator struct {
	Rules []LenientSellerTierVarianceRule
}

func (l *LenientSellerTierVarianceValidator) Validate(item *LenientSellerTierVariance) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientSellerTierVarianceValidator) RequireValid(item *LenientSellerTierVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientSellerTierVarianceValidator) ValidateAll(items []*LenientSellerTierVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientSellerTierVarianceValidator() *LenientSellerTierVarianceValidator {
	return &LenientSellerTierVarianceValidator{
		Rules: []LenientSellerTierVarianceRule{
			&LenientSellerTierVarianceAmountRangeRule{Min: 0.6, Max: 4749.0},
			&LenientSellerTierVarianceCodeLengthRule{MaxLength: 16},
			&LenientSellerTierVarianceUnitPriceRangeRule{Min: 4.9, Max: 543.5},
			&LenientSellerTierVarianceNameLengthRule{MaxLength: 32},
		},
	}
}

// LenientSellerTierVarianceStore keeps lenient seller tier variances by code.
type LenientSellerTierVarianceStore interface {
	Find(code string) (*LenientSellerTierVariance, bool)
	Save(item *LenientSellerTierVariance)
	Remove(code string) bool
	List() []*LenientSellerTierVariance
}

// MemoryLenientSellerTierVarianceStore keeps records in memory, in the order they were first saved.
type MemoryLenientSellerTierVarianceStore struct {
	Items map[string]*LenientSellerTierVariance
	Order []string
}

var _ LenientSellerTierVarianceStore = (*MemoryLenientSellerTierVarianceStore)(nil)

func (m *MemoryLenientSellerTierVarianceStore) Find(code string) (*LenientSellerTierVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientSellerTierVarianceStore) Save(item *LenientSellerTierVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientSellerTierVarianceStore) Remove(code string) bool {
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

func (m *MemoryLenientSellerTierVarianceStore) List() []*LenientSellerTierVariance {
	out := []*LenientSellerTierVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientSellerTierVarianceStore() LenientSellerTierVarianceStore {
	return &MemoryLenientSellerTierVarianceStore{
		Items: map[string]*LenientSellerTierVariance{},
		Order: []string{},
	}
}

// CachedLenientSellerTierVarianceStore serves reads from a short-lived cache in front of another store.
type CachedLenientSellerTierVarianceStore struct {
	Inner  LenientSellerTierVarianceStore
	Cache  *cache.TTLCache[*LenientSellerTierVariance]
	Hits   int
	Misses int
}

var _ LenientSellerTierVarianceStore = (*CachedLenientSellerTierVarianceStore)(nil)

func (c *CachedLenientSellerTierVarianceStore) Find(code string) (*LenientSellerTierVariance, bool) {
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

func (c *CachedLenientSellerTierVarianceStore) Save(item *LenientSellerTierVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientSellerTierVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientSellerTierVarianceStore) List() []*LenientSellerTierVariance {
	return c.Inner.List()
}

func NewCachedLenientSellerTierVarianceStore(inner LenientSellerTierVarianceStore, ttl int, clockValue clock.Clock) LenientSellerTierVarianceStore {
	return &CachedLenientSellerTierVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientSellerTierVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientSellerTierVarianceQuery selects lenient seller tier variances. Empty fields match all.
type LenientSellerTierVarianceQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (l *LenientSellerTierVarianceQuery) Matches(item *LenientSellerTierVariance) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.StartsAt < l.MinStartsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientSellerTierVarianceQuery) Apply(items []*LenientSellerTierVariance) []*LenientSellerTierVariance {
	matched := collections.Filter(items, func(candidate *LenientSellerTierVariance) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientSellerTierVariances(store LenientSellerTierVarianceStore, query *LenientSellerTierVarianceQuery) []*LenientSellerTierVariance {
	return query.Apply(store.List())
}

// LenientSellerTierVarianceView how screens and exports show a lenient seller tier variance.
type LenientSellerTierVarianceView struct {
	Code          string
	NameText      string
	StartsAtText  string
	StoreID       string
	Amount        string
	UnitPriceText string
	StatusLabel   string
}

func ToLenientSellerTierVarianceView(item *LenientSellerTierVariance) *LenientSellerTierVarianceView {
	return &LenientSellerTierVarianceView{
		Code:          text.Truncate(item.Code, 120),
		NameText:      item.Name,
		StartsAtText:  strconv.Itoa(item.StartsAt),
		StoreID:       text.Truncate(item.StoreID, 120),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientSellerTierVarianceViews(items []*LenientSellerTierVariance) []*LenientSellerTierVarianceView {
	views := []*LenientSellerTierVarianceView{}
	for _, item := range items {
		views = append(views, ToLenientSellerTierVarianceView(item))
	}
	return views
}

func SumLenientSellerTierVarianceView(view *LenientSellerTierVarianceView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedStartsAt) + parsedAmount + parsedUnitPrice, nil
}

// LenientSellerTierVarianceReport totals of lenient seller tier variances by name.
type LenientSellerTierVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientSellerTierVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientSellerTierVarianceReport) Render() string {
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

func BuildLenientSellerTierVarianceReport(title string, items []*LenientSellerTierVariance, clockValue clock.Clock) *LenientSellerTierVarianceReport {
	groups := collections.GroupBy(items, func(entry *LenientSellerTierVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientSellerTierVariance) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientSellerTierVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientSellerTierVarianceBudgetFit counts how many amounts fit in a budget of 32525.0, in order.
func LenientSellerTierVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32525.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LenientSellerTierVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
