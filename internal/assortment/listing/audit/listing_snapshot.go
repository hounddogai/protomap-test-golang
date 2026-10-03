package audit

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

// ListingSnapshotStatus where a listing snapshot is in its life cycle.
type ListingSnapshotStatus string

const (
	ListingSnapshotStatusIdle     ListingSnapshotStatus = "idle"
	ListingSnapshotStatusWarming  ListingSnapshotStatus = "warming"
	ListingSnapshotStatusReady    ListingSnapshotStatus = "ready"
	ListingSnapshotStatusDraining ListingSnapshotStatus = "draining"
	ListingSnapshotStatusStopped  ListingSnapshotStatus = "stopped"
)

// ListingSnapshot is a listing snapshot. Its code is unique within a tenant.
type ListingSnapshot struct {
	Code      string
	Label     string
	CreatedAt int
	Brand     string
	Ceiling   float64
	Status    ListingSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingSnapshot) IsTerminal() bool {
	switch l.Status {
	case ListingSnapshotStatusStopped:
		return true
	}
	return false
}

func (l *ListingSnapshot) CanMoveTo(next ListingSnapshotStatus) bool {
	switch l.Status {
	case ListingSnapshotStatusIdle:
		switch next {
		case ListingSnapshotStatusReady, ListingSnapshotStatusStopped:
			return true
		}
		return false
	case ListingSnapshotStatusWarming:
		return next == ListingSnapshotStatusReady || next == ListingSnapshotStatusStopped
	case ListingSnapshotStatusReady:
		switch next {
		case ListingSnapshotStatusStopped:
			return true
		}
		return false
	case ListingSnapshotStatusDraining:
		switch next {
		case ListingSnapshotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *ListingSnapshot) MoveTo(next ListingSnapshotStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing snapshot %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *ListingSnapshot) ProjectedLoad() float64 {
	return math.Round((float64(l.CreatedAt)-l.Ceiling)*100) / 100
}

func (l *ListingSnapshot) Copy() *ListingSnapshot {
	return &ListingSnapshot{
		Code:      l.Code,
		Label:     l.Label,
		CreatedAt: l.CreatedAt,
		Brand:     l.Brand,
		Ceiling:   l.Ceiling,
		Status:    l.Status,
	}
}

func (l *ListingSnapshot) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingSnapshot starts a listing snapshot in status idle.
func NewListingSnapshot(code string, label string) *ListingSnapshot {
	return &ListingSnapshot{
		Code:      code,
		Label:     label,
		CreatedAt: 0,
		Brand:     "",
		Ceiling:   0.0,
		Status:    ListingSnapshotStatusIdle,
	}
}

// ListingSnapshotRule is a rule a listing snapshot must pass. Check returns its problems, or none.
type ListingSnapshotRule interface {
	Check(item *ListingSnapshot) []string
}

type ListingSnapshotCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ListingSnapshotRule = (*ListingSnapshotCreatedAtRangeRule)(nil)

func (l *ListingSnapshotCreatedAtRangeRule) Check(item *ListingSnapshot) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, l.Max))
	}
	return problems
}

type ListingSnapshotRequiredLabelRule struct {
	Message string
}

var _ ListingSnapshotRule = (*ListingSnapshotRequiredLabelRule)(nil)

func (l *ListingSnapshotRequiredLabelRule) Check(item *ListingSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ ListingSnapshotRule = (*ListingSnapshotCodeLengthRule)(nil)

func (l *ListingSnapshotCodeLengthRule) Check(item *ListingSnapshot) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingSnapshotValidator runs every rule of a listing snapshot.
type ListingSnapshotValidator struct {
	Rules []ListingSnapshotRule
}

func (l *ListingSnapshotValidator) Validate(item *ListingSnapshot) []string {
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

func (l *ListingSnapshotValidator) RequireValid(item *ListingSnapshot) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingSnapshotValidator) ValidateAll(items []*ListingSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingSnapshotValidator() *ListingSnapshotValidator {
	return &ListingSnapshotValidator{
		Rules: []ListingSnapshotRule{
			&ListingSnapshotCreatedAtRangeRule{Min: 16, Max: 3600},
			&ListingSnapshotRequiredLabelRule{Message: "listing snapshot needs an entry"},
			&ListingSnapshotCodeLengthRule{MaxLength: 64},
		},
	}
}

// ListingSnapshotStore keeps listing snapshots by code.
type ListingSnapshotStore interface {
	Find(code string) (*ListingSnapshot, bool)
	Save(item *ListingSnapshot)
	Remove(code string) bool
	List() []*ListingSnapshot
}

// MemoryListingSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryListingSnapshotStore struct {
	Items map[string]*ListingSnapshot
	Order []string
}

var _ ListingSnapshotStore = (*MemoryListingSnapshotStore)(nil)

func (m *MemoryListingSnapshotStore) Find(code string) (*ListingSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingSnapshotStore) Save(item *ListingSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingSnapshotStore) Remove(code string) bool {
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

func (m *MemoryListingSnapshotStore) List() []*ListingSnapshot {
	out := []*ListingSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingSnapshotStore() ListingSnapshotStore {
	return &MemoryListingSnapshotStore{Items: map[string]*ListingSnapshot{}, Order: []string{}}
}

// CachedListingSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedListingSnapshotStore struct {
	Inner  ListingSnapshotStore
	Cache  *cache.TTLCache[*ListingSnapshot]
	Hits   int
	Misses int
}

var _ ListingSnapshotStore = (*CachedListingSnapshotStore)(nil)

func (c *CachedListingSnapshotStore) Find(code string) (*ListingSnapshot, bool) {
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

func (c *CachedListingSnapshotStore) Save(item *ListingSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingSnapshotStore) List() []*ListingSnapshot {
	return c.Inner.List()
}

func NewCachedListingSnapshotStore(inner ListingSnapshotStore, ttl int, clockValue clock.Clock) ListingSnapshotStore {
	return &CachedListingSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingSnapshotQuery selects listing snapshots. Empty fields match all.
type ListingSnapshotQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (l *ListingSnapshotQuery) Matches(item *ListingSnapshot) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.CreatedAt < l.MinCreatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingSnapshotQuery) Apply(items []*ListingSnapshot) []*ListingSnapshot {
	matched := collections.Filter(items, func(candidate *ListingSnapshot) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingSnapshots(store ListingSnapshotStore, query *ListingSnapshotQuery) []*ListingSnapshot {
	return query.Apply(store.List())
}

// ListingSnapshotView how screens and exports show a listing snapshot.
type ListingSnapshotView struct {
	Code        string
	LabelText   string
	CreatedAt   string
	Brand       string
	CeilingText string
	StatusLabel string
}

func ToListingSnapshotView(item *ListingSnapshot) *ListingSnapshotView {
	return &ListingSnapshotView{
		Code:        item.Code,
		LabelText:   item.Label,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Brand:       item.Brand,
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingSnapshotViews(items []*ListingSnapshot) []*ListingSnapshotView {
	views := []*ListingSnapshotView{}
	for _, item := range items {
		views = append(views, ToListingSnapshotView(item))
	}
	return views
}

func SumListingSnapshotView(view *ListingSnapshotView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedCreatedAt) + parsedCeiling, nil
}

// ListingSnapshotReport totals of listing snapshots by label.
type ListingSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingSnapshotReport) Render() string {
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

func BuildListingSnapshotReport(title string, items []*ListingSnapshot, clockValue clock.Clock) *ListingSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &ListingSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ListingSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyListingSnapshot names the band a listing snapshot score falls in.
func ClassifyListingSnapshot(score float64) string {
	if score < 13.1 {
		return "watch"
	}
	if score < 27.4 {
		return "medium"
	}
	if score < 38.3 {
		return "low"
	}
	return "high"
}

// NormalizeListingSnapshotCode puts a listing snapshot code in its canonical LS- form.
func NormalizeListingSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LS-") {
		return clean
	}
	return fmt.Sprintf("LS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
