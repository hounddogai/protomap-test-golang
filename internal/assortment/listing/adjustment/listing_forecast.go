package adjustment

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

// ListingForecastStatus where a listing forecast is in its life cycle.
type ListingForecastStatus string

const (
	ListingForecastStatusRequested ListingForecastStatus = "requested"
	ListingForecastStatusGranted   ListingForecastStatus = "granted"
	ListingForecastStatusRevoked   ListingForecastStatus = "revoked"
	ListingForecastStatusExpired   ListingForecastStatus = "expired"
)

// ListingForecast is one listing forecast, with what the planners need to act on it.
type ListingForecast struct {
	Code        string
	Label       string
	Priority    int
	Quantity    int
	Minimum     float64
	ListPrice   float64
	FloorValue  float64
	Brand       string
	Tags        []string
	Description string
	Status      ListingForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingForecast) IsTerminal() bool {
	switch l.Status {
	case ListingForecastStatusExpired:
		return true
	}
	return false
}

func (l *ListingForecast) CanMoveTo(next ListingForecastStatus) bool {
	switch l.Status {
	case ListingForecastStatusRequested:
		switch next {
		case ListingForecastStatusGranted, ListingForecastStatusRevoked:
			return true
		}
		return false
	case ListingForecastStatusGranted:
		return next == ListingForecastStatusRevoked || next == ListingForecastStatusExpired
	case ListingForecastStatusRevoked:
		return next == ListingForecastStatusExpired
	}
	return false
}

func (l *ListingForecast) MoveTo(next ListingForecastStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing forecast %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingForecast) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingForecast) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *ListingForecast) EffectiveLoad() float64 {
	return math.Round((l.FloorValue-l.ListPrice)*100) / 100
}

func (l *ListingForecast) Copy() *ListingForecast {
	return &ListingForecast{
		Code:        l.Code,
		Label:       l.Label,
		Priority:    l.Priority,
		Quantity:    l.Quantity,
		Minimum:     l.Minimum,
		ListPrice:   l.ListPrice,
		FloorValue:  l.FloorValue,
		Brand:       l.Brand,
		Tags:        l.Tags,
		Description: l.Description,
		Status:      l.Status,
	}
}

func (l *ListingForecast) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingForecast starts a listing forecast in status requested.
func NewListingForecast(code string, label string) *ListingForecast {
	return &ListingForecast{
		Code:        code,
		Label:       label,
		Priority:    0,
		Quantity:    0,
		Minimum:     0.0,
		ListPrice:   0.0,
		FloorValue:  0.0,
		Brand:       "",
		Tags:        []string{},
		Description: "",
		Status:      ListingForecastStatusRequested,
	}
}

// ListingForecastRule is a rule a listing forecast must pass. Check returns its problems, or none.
type ListingForecastRule interface {
	Check(item *ListingForecast) []string
}

type ListingForecastCodeLengthRule struct {
	MaxLength int
}

var _ ListingForecastRule = (*ListingForecastCodeLengthRule)(nil)

func (l *ListingForecastCodeLengthRule) Check(item *ListingForecast) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingForecastCodePrefixRule struct {
	Prefix string
}

var _ ListingForecastRule = (*ListingForecastCodePrefixRule)(nil)

func (l *ListingForecastCodePrefixRule) Check(item *ListingForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingForecastRequiredDescriptionRule struct {
	Message string
}

var _ ListingForecastRule = (*ListingForecastRequiredDescriptionRule)(nil)

func (l *ListingForecastRequiredDescriptionRule) Check(item *ListingForecast) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingForecastValidator runs every rule of a listing forecast.
type ListingForecastValidator struct {
	Rules []ListingForecastRule
}

func (l *ListingForecastValidator) Validate(item *ListingForecast) []string {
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

func (l *ListingForecastValidator) RequireValid(item *ListingForecast) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingForecastValidator) ValidateAll(items []*ListingForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingForecastValidator() *ListingForecastValidator {
	return &ListingForecastValidator{
		Rules: []ListingForecastRule{
			&ListingForecastCodeLengthRule{MaxLength: 32},
			&ListingForecastCodePrefixRule{Prefix: "ACM"},
			&ListingForecastRequiredDescriptionRule{Message: "listing forecast needs an entry"},
		},
	}
}

// ListingForecastStore keeps listing forecasts by code.
type ListingForecastStore interface {
	Find(code string) (*ListingForecast, bool)
	Save(item *ListingForecast)
	Remove(code string) bool
	List() []*ListingForecast
}

// MemoryListingForecastStore keeps records in memory, in the order they were first saved.
type MemoryListingForecastStore struct {
	Items map[string]*ListingForecast
	Order []string
}

var _ ListingForecastStore = (*MemoryListingForecastStore)(nil)

func (m *MemoryListingForecastStore) Find(code string) (*ListingForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingForecastStore) Save(item *ListingForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingForecastStore) Remove(code string) bool {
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

func (m *MemoryListingForecastStore) List() []*ListingForecast {
	out := []*ListingForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingForecastStore() ListingForecastStore {
	return &MemoryListingForecastStore{Items: map[string]*ListingForecast{}, Order: []string{}}
}

// CachedListingForecastStore serves reads from a short-lived cache in front of another store.
type CachedListingForecastStore struct {
	Inner  ListingForecastStore
	Cache  *cache.TTLCache[*ListingForecast]
	Hits   int
	Misses int
}

var _ ListingForecastStore = (*CachedListingForecastStore)(nil)

func (c *CachedListingForecastStore) Find(code string) (*ListingForecast, bool) {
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

func (c *CachedListingForecastStore) Save(item *ListingForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingForecastStore) List() []*ListingForecast {
	return c.Inner.List()
}

func NewCachedListingForecastStore(inner ListingForecastStore, ttl int, clockValue clock.Clock) ListingForecastStore {
	return &CachedListingForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingForecastQuery selects listing forecasts. Empty fields match all.
type ListingForecastQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *ListingForecastQuery) Matches(item *ListingForecast) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingForecastQuery) Apply(items []*ListingForecast) []*ListingForecast {
	matched := collections.Filter(items, func(candidate *ListingForecast) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingForecasts(store ListingForecastStore, query *ListingForecastQuery) []*ListingForecast {
	return query.Apply(store.List())
}

// ListingForecastView how screens and exports show a listing forecast.
type ListingForecastView struct {
	Code         string
	Label        string
	PriorityText string
	QuantityText string
	Minimum      string
	ListPrice    string
	FloorValue   string
	BrandText    string
	Description  string
	StatusLabel  string
}

func ToListingForecastView(item *ListingForecast) *ListingForecastView {
	return &ListingForecastView{
		Code:         item.Code,
		Label:        item.Label,
		PriorityText: strconv.Itoa(item.Priority),
		QuantityText: strconv.Itoa(item.Quantity),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BrandText:    text.Truncate(item.Brand, 64),
		Description:  item.Description,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingForecastViews(items []*ListingForecast) []*ListingForecastView {
	views := []*ListingForecastView{}
	for _, item := range items {
		views = append(views, ToListingForecastView(item))
	}
	return views
}

func SumListingForecastView(view *ListingForecastView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedPriority) + float64(parsedQuantity) + parsedMinimum, nil
}

// ListingForecastReport totals of listing forecasts by label.
type ListingForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingForecastReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildListingForecastReport(title string, items []*ListingForecast, clockValue clock.Clock) *ListingForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &ListingForecastReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingForecastCoordinator moves listing forecasts through their life cycle and keeps a journal of what it
// did.
type ListingForecastCoordinator struct {
	Store     ListingForecastStore
	Validator *ListingForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingForecastCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingForecastCoordinator) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing forecast %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingForecastStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *ListingForecastCoordinator) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing forecast %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingForecastStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *ListingForecastCoordinator) Sweep(cutoff int) int {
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

func NewListingForecastCoordinator(store ListingForecastStore, clockValue clock.Clock) *ListingForecastCoordinator {
	return &ListingForecastCoordinator{
		Store:     store,
		Validator: DefaultListingForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ListingForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ListingForecastBudgetFit counts how many amounts fit in a budget of 7984.0, in order.
func ListingForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7984.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeListingForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeListingForecast runs the default retry policy against a probe that succeeds late.
func ProbeListingForecast() int {
	policy := retry.DefaultPolicy("listing-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
