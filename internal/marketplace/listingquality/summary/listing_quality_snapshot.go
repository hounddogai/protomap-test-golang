package summary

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

// ListingQualitySnapshotStatus where a listing quality snapshot is in its life cycle.
type ListingQualitySnapshotStatus string

const (
	ListingQualitySnapshotStatusProposed  ListingQualitySnapshotStatus = "proposed"
	ListingQualitySnapshotStatusApproved  ListingQualitySnapshotStatus = "approved"
	ListingQualitySnapshotStatusRejected  ListingQualitySnapshotStatus = "rejected"
	ListingQualitySnapshotStatusWithdrawn ListingQualitySnapshotStatus = "withdrawn"
)

// ListingQualitySnapshot is a listing quality snapshot. Its code is unique within a tenant.
type ListingQualitySnapshot struct {
	Code       string
	Label      string
	Summary    string
	MarginRate float64
	Minimum    float64
	Discount   float64
	Reviewer   string
	Status     ListingQualitySnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualitySnapshot) IsTerminal() bool {
	switch l.Status {
	case ListingQualitySnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingQualitySnapshot) CanMoveTo(next ListingQualitySnapshotStatus) bool {
	switch l.Status {
	case ListingQualitySnapshotStatusProposed:
		switch next {
		case ListingQualitySnapshotStatusRejected:
			return true
		}
		return false
	case ListingQualitySnapshotStatusApproved:
		return next == ListingQualitySnapshotStatusRejected
	case ListingQualitySnapshotStatusRejected:
		switch next {
		case ListingQualitySnapshotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualitySnapshot) MoveTo(next ListingQualitySnapshotStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality snapshot %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualitySnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *ListingQualitySnapshot) ProjectedVolume() float64 {
	return math.Round((l.MarginRate+l.Discount)*100) / 100
}

func (l *ListingQualitySnapshot) Copy() *ListingQualitySnapshot {
	return &ListingQualitySnapshot{
		Code:       l.Code,
		Label:      l.Label,
		Summary:    l.Summary,
		MarginRate: l.MarginRate,
		Minimum:    l.Minimum,
		Discount:   l.Discount,
		Reviewer:   l.Reviewer,
		Status:     l.Status,
	}
}

func (l *ListingQualitySnapshot) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingQualitySnapshot starts a listing quality snapshot in status proposed.
func NewListingQualitySnapshot(code string, label string) *ListingQualitySnapshot {
	return &ListingQualitySnapshot{
		Code:       code,
		Label:      label,
		Summary:    "",
		MarginRate: 0.0,
		Minimum:    0.0,
		Discount:   0.0,
		Reviewer:   "",
		Status:     ListingQualitySnapshotStatusProposed,
	}
}

// ListingQualitySnapshotRule is a rule a listing quality snapshot must pass. Check returns its problems, or
// none.
type ListingQualitySnapshotRule interface {
	Check(item *ListingQualitySnapshot) []string
}

type ListingQualitySnapshotCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualitySnapshotRule = (*ListingQualitySnapshotCodeLengthRule)(nil)

func (l *ListingQualitySnapshotCodeLengthRule) Check(item *ListingQualitySnapshot) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualitySnapshotMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualitySnapshotRule = (*ListingQualitySnapshotMarginRateRangeRule)(nil)

func (l *ListingQualitySnapshotMarginRateRangeRule) Check(item *ListingQualitySnapshot) []string {
	value := item.MarginRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySnapshotMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualitySnapshotRule = (*ListingQualitySnapshotMinimumRangeRule)(nil)

func (l *ListingQualitySnapshotMinimumRangeRule) Check(item *ListingQualitySnapshot) []string {
	value := item.Minimum
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySnapshotDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualitySnapshotRule = (*ListingQualitySnapshotDiscountRangeRule)(nil)

func (l *ListingQualitySnapshotDiscountRangeRule) Check(item *ListingQualitySnapshot) []string {
	value := item.Discount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySnapshotLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualitySnapshotRule = (*ListingQualitySnapshotLabelLengthRule)(nil)

func (l *ListingQualitySnapshotLabelLengthRule) Check(item *ListingQualitySnapshot) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualitySnapshotValidator runs every rule of a listing quality snapshot.
type ListingQualitySnapshotValidator struct {
	Rules []ListingQualitySnapshotRule
}

func (l *ListingQualitySnapshotValidator) Validate(item *ListingQualitySnapshot) []string {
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

func (l *ListingQualitySnapshotValidator) RequireValid(item *ListingQualitySnapshot) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualitySnapshotValidator) ValidateAll(items []*ListingQualitySnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualitySnapshotValidator() *ListingQualitySnapshotValidator {
	return &ListingQualitySnapshotValidator{
		Rules: []ListingQualitySnapshotRule{
			&ListingQualitySnapshotCodeLengthRule{MaxLength: 16},
			&ListingQualitySnapshotMarginRateRangeRule{Min: 7.2, Max: 2241.3},
			&ListingQualitySnapshotMinimumRangeRule{Min: 9.9, Max: 3559.5},
			&ListingQualitySnapshotDiscountRangeRule{Min: 6.3, Max: 2977.2},
			&ListingQualitySnapshotLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ListingQualitySnapshotStore keeps listing quality snapshots by code.
type ListingQualitySnapshotStore interface {
	Find(code string) (*ListingQualitySnapshot, bool)
	Save(item *ListingQualitySnapshot)
	Remove(code string) bool
	List() []*ListingQualitySnapshot
}

// MemoryListingQualitySnapshotStore keeps records in memory, in the order they were first saved.
type MemoryListingQualitySnapshotStore struct {
	Items map[string]*ListingQualitySnapshot
	Order []string
}

var _ ListingQualitySnapshotStore = (*MemoryListingQualitySnapshotStore)(nil)

func (m *MemoryListingQualitySnapshotStore) Find(code string) (*ListingQualitySnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualitySnapshotStore) Save(item *ListingQualitySnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualitySnapshotStore) Remove(code string) bool {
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

func (m *MemoryListingQualitySnapshotStore) List() []*ListingQualitySnapshot {
	out := []*ListingQualitySnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualitySnapshotStore() ListingQualitySnapshotStore {
	return &MemoryListingQualitySnapshotStore{Items: map[string]*ListingQualitySnapshot{}, Order: []string{}}
}

// CachedListingQualitySnapshotStore serves reads from a short-lived cache in front of another store.
type CachedListingQualitySnapshotStore struct {
	Inner  ListingQualitySnapshotStore
	Cache  *cache.TTLCache[*ListingQualitySnapshot]
	Hits   int
	Misses int
}

var _ ListingQualitySnapshotStore = (*CachedListingQualitySnapshotStore)(nil)

func (c *CachedListingQualitySnapshotStore) Find(code string) (*ListingQualitySnapshot, bool) {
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

func (c *CachedListingQualitySnapshotStore) Save(item *ListingQualitySnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualitySnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualitySnapshotStore) List() []*ListingQualitySnapshot {
	return c.Inner.List()
}

func NewCachedListingQualitySnapshotStore(inner ListingQualitySnapshotStore, ttl int, clockValue clock.Clock) ListingQualitySnapshotStore {
	return &CachedListingQualitySnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualitySnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualitySnapshotQuery selects listing quality snapshots. Empty fields match all.
type ListingQualitySnapshotQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *ListingQualitySnapshotQuery) Matches(item *ListingQualitySnapshot) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.MarginRate < l.MinMarginRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualitySnapshotQuery) Apply(items []*ListingQualitySnapshot) []*ListingQualitySnapshot {
	matched := collections.Filter(items, func(candidate *ListingQualitySnapshot) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualitySnapshots(store ListingQualitySnapshotStore, query *ListingQualitySnapshotQuery) []*ListingQualitySnapshot {
	return query.Apply(store.List())
}

// ListingQualitySnapshotView how screens and exports show a listing quality snapshot.
type ListingQualitySnapshotView struct {
	Code           string
	Label          string
	Summary        string
	MarginRateText string
	Minimum        string
	Discount       string
	ReviewerText   string
	StatusLabel    string
}

func ToListingQualitySnapshotView(item *ListingQualitySnapshot) *ListingQualitySnapshotView {
	return &ListingQualitySnapshotView{
		Code:           item.Code,
		Label:          item.Label,
		Summary:        text.Truncate(item.Summary, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ReviewerText:   text.Truncate(item.Reviewer, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualitySnapshotViews(items []*ListingQualitySnapshot) []*ListingQualitySnapshotView {
	views := []*ListingQualitySnapshotView{}
	for _, item := range items {
		views = append(views, ToListingQualitySnapshotView(item))
	}
	return views
}

func SumListingQualitySnapshotView(view *ListingQualitySnapshotView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedMarginRate + parsedMinimum + parsedDiscount, nil
}

// ListingQualitySnapshotReport totals of listing quality snapshots by label.
type ListingQualitySnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualitySnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualitySnapshotReport) Render() string {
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

func BuildListingQualitySnapshotReport(title string, items []*ListingQualitySnapshot, clockValue clock.Clock) *ListingQualitySnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &ListingQualitySnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualitySnapshotCoordinator moves listing quality snapshots through their life cycle and keeps a
// journal of what it did.
type ListingQualitySnapshotCoordinator struct {
	Store     ListingQualitySnapshotStore
	Validator *ListingQualitySnapshotValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualitySnapshotCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualitySnapshotCoordinator) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality snapshot %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualitySnapshotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *ListingQualitySnapshotCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality snapshot %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualitySnapshotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *ListingQualitySnapshotCoordinator) ReviewStale(cutoff int) int {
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

func NewListingQualitySnapshotCoordinator(store ListingQualitySnapshotStore, clockValue clock.Clock) *ListingQualitySnapshotCoordinator {
	return &ListingQualitySnapshotCoordinator{
		Store:     store,
		Validator: DefaultListingQualitySnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ListingQualitySnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyListingQualitySnapshot names the band a listing quality snapshot score falls in.
func ClassifyListingQualitySnapshot(score float64) string {
	if score < 21.1 {
		return "high"
	}
	if score < 92.8 {
		return "minimal"
	}
	return "ok"
}

func ListingQualitySnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
