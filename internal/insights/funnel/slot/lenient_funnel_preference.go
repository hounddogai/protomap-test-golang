package slot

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

// LenientFunnelPreferenceStatus where a lenient funnel preference is in its life cycle.
type LenientFunnelPreferenceStatus string

const (
	LenientFunnelPreferenceStatusRequested LenientFunnelPreferenceStatus = "requested"
	LenientFunnelPreferenceStatusGranted   LenientFunnelPreferenceStatus = "granted"
	LenientFunnelPreferenceStatusRevoked   LenientFunnelPreferenceStatus = "revoked"
	LenientFunnelPreferenceStatusExpired   LenientFunnelPreferenceStatus = "expired"
)

// LenientFunnelPreference is the record of a lenient funnel preference and its current status.
type LenientFunnelPreference struct {
	Code       string
	Label      string
	Priority   int
	Retries    int
	WindowDays int
	UpdatedAt  int
	Source     string
	Status     LenientFunnelPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientFunnelPreference) IsTerminal() bool {
	switch l.Status {
	case LenientFunnelPreferenceStatusExpired:
		return true
	}
	return false
}

func (l *LenientFunnelPreference) CanMoveTo(next LenientFunnelPreferenceStatus) bool {
	switch l.Status {
	case LenientFunnelPreferenceStatusRequested:
		return next == LenientFunnelPreferenceStatusExpired
	case LenientFunnelPreferenceStatusGranted:
		switch next {
		case LenientFunnelPreferenceStatusRevoked:
			return true
		}
		return false
	case LenientFunnelPreferenceStatusRevoked:
		return next == LenientFunnelPreferenceStatusExpired
	}
	return false
}

func (l *LenientFunnelPreference) MoveTo(next LenientFunnelPreferenceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient funnel preference %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientFunnelPreference) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *LenientFunnelPreference) ProjectedLoad() float64 {
	return math.Round((float64(l.UpdatedAt)-float64(l.Priority))*100) / 100
}

func (l *LenientFunnelPreference) Copy() *LenientFunnelPreference {
	return &LenientFunnelPreference{
		Code:       l.Code,
		Label:      l.Label,
		Priority:   l.Priority,
		Retries:    l.Retries,
		WindowDays: l.WindowDays,
		UpdatedAt:  l.UpdatedAt,
		Source:     l.Source,
		Status:     l.Status,
	}
}

func (l *LenientFunnelPreference) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientFunnelPreference starts a lenient funnel preference in status requested.
func NewLenientFunnelPreference(code string, label string) *LenientFunnelPreference {
	return &LenientFunnelPreference{
		Code:       code,
		Label:      label,
		Priority:   0,
		Retries:    0,
		WindowDays: 0,
		UpdatedAt:  0,
		Source:     "",
		Status:     LenientFunnelPreferenceStatusRequested,
	}
}

// LenientFunnelPreferenceStore keeps lenient funnel preferences by code.
type LenientFunnelPreferenceStore interface {
	Find(code string) (*LenientFunnelPreference, bool)
	Save(item *LenientFunnelPreference)
	Remove(code string) bool
	List() []*LenientFunnelPreference
}

// MemoryLenientFunnelPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryLenientFunnelPreferenceStore struct {
	Items map[string]*LenientFunnelPreference
	Order []string
}

var _ LenientFunnelPreferenceStore = (*MemoryLenientFunnelPreferenceStore)(nil)

func (m *MemoryLenientFunnelPreferenceStore) Find(code string) (*LenientFunnelPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientFunnelPreferenceStore) Save(item *LenientFunnelPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientFunnelPreferenceStore) Remove(code string) bool {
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

func (m *MemoryLenientFunnelPreferenceStore) List() []*LenientFunnelPreference {
	out := []*LenientFunnelPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientFunnelPreferenceStore() LenientFunnelPreferenceStore {
	return &MemoryLenientFunnelPreferenceStore{Items: map[string]*LenientFunnelPreference{}, Order: []string{}}
}

// CachedLenientFunnelPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedLenientFunnelPreferenceStore struct {
	Inner  LenientFunnelPreferenceStore
	Cache  *cache.TTLCache[*LenientFunnelPreference]
	Hits   int
	Misses int
}

var _ LenientFunnelPreferenceStore = (*CachedLenientFunnelPreferenceStore)(nil)

func (c *CachedLenientFunnelPreferenceStore) Find(code string) (*LenientFunnelPreference, bool) {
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

func (c *CachedLenientFunnelPreferenceStore) Save(item *LenientFunnelPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientFunnelPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientFunnelPreferenceStore) List() []*LenientFunnelPreference {
	return c.Inner.List()
}

func NewCachedLenientFunnelPreferenceStore(inner LenientFunnelPreferenceStore, ttl int, clockValue clock.Clock) LenientFunnelPreferenceStore {
	return &CachedLenientFunnelPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientFunnelPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientFunnelPreferenceQuery selects lenient funnel preferences. Empty fields match all.
type LenientFunnelPreferenceQuery struct {
	Source       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (l *LenientFunnelPreferenceQuery) Matches(item *LenientFunnelPreference) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.UpdatedAt < l.MinUpdatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientFunnelPreferenceQuery) Apply(items []*LenientFunnelPreference) []*LenientFunnelPreference {
	matched := collections.Filter(items, func(candidate *LenientFunnelPreference) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientFunnelPreferences(store LenientFunnelPreferenceStore, query *LenientFunnelPreferenceQuery) []*LenientFunnelPreference {
	return query.Apply(store.List())
}

// LenientFunnelPreferenceView how screens and exports show a lenient funnel preference.
type LenientFunnelPreferenceView struct {
	Code        string
	Label       string
	Priority    string
	RetriesText string
	WindowDays  string
	UpdatedAt   string
	Source      string
	StatusLabel string
}

func ToLenientFunnelPreferenceView(item *LenientFunnelPreference) *LenientFunnelPreferenceView {
	return &LenientFunnelPreferenceView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		Priority:    strconv.Itoa(item.Priority),
		RetriesText: strconv.Itoa(item.Retries),
		WindowDays:  strconv.Itoa(item.WindowDays),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Source:      text.Truncate(item.Source, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientFunnelPreferenceViews(items []*LenientFunnelPreference) []*LenientFunnelPreferenceView {
	views := []*LenientFunnelPreferenceView{}
	for _, item := range items {
		views = append(views, ToLenientFunnelPreferenceView(item))
	}
	return views
}

func SumLenientFunnelPreferenceView(view *LenientFunnelPreferenceView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedPriority) + float64(parsedRetries) + float64(parsedWindowDays), nil
}

// LenientFunnelPreferenceReport totals of lenient funnel preferences by source.
type LenientFunnelPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientFunnelPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientFunnelPreferenceReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLenientFunnelPreferenceReport(title string, items []*LenientFunnelPreference, clockValue clock.Clock) *LenientFunnelPreferenceReport {
	groups := collections.GroupBy(items, func(entry *LenientFunnelPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientFunnelPreference) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientFunnelPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyLenientFunnelPreference names the band a lenient funnel preference score falls in.
func ClassifyLenientFunnelPreference(score float64) string {
	if score < 5.9 {
		return "watch"
	}
	if score < 23.9 {
		return "critical"
	}
	if score < 59.7 {
		return "elevated"
	}
	return "medium"
}

// NormalizeLenientFunnelPreferenceCode puts a lenient funnel preference code in its canonical LFP- form.
func NormalizeLenientFunnelPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LFP-") {
		return clean
	}
	return fmt.Sprintf("LFP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLenientFunnelPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientFunnelPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
