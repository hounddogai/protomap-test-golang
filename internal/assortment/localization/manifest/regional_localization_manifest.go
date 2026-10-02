package manifest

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

// RegionalLocalizationManifestStatus where a regional localization manifest is in its life cycle.
type RegionalLocalizationManifestStatus string

const (
	RegionalLocalizationManifestStatusOpen     RegionalLocalizationManifestStatus = "open"
	RegionalLocalizationManifestStatusInReview RegionalLocalizationManifestStatus = "in_review"
	RegionalLocalizationManifestStatusResolved RegionalLocalizationManifestStatus = "resolved"
	RegionalLocalizationManifestStatusReopened RegionalLocalizationManifestStatus = "reopened"
	RegionalLocalizationManifestStatusArchived RegionalLocalizationManifestStatus = "archived"
)

// RegionalLocalizationManifest is one regional localization manifest, with what the planners need to act on
// it.
type RegionalLocalizationManifest struct {
	Code      string
	Title     string
	Pinned    bool
	CreatedAt int
	Aisle     string
	Discount  float64
	Name      string
	Archived  bool
	Label     string
	Status    RegionalLocalizationManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalLocalizationManifest) IsTerminal() bool {
	switch r.Status {
	case RegionalLocalizationManifestStatusArchived:
		return true
	}
	return false
}

func (r *RegionalLocalizationManifest) CanMoveTo(next RegionalLocalizationManifestStatus) bool {
	switch r.Status {
	case RegionalLocalizationManifestStatusOpen:
		return next == RegionalLocalizationManifestStatusResolved
	case RegionalLocalizationManifestStatusInReview:
		switch next {
		case RegionalLocalizationManifestStatusReopened:
			return true
		}
		return false
	case RegionalLocalizationManifestStatusResolved:
		return next == RegionalLocalizationManifestStatusReopened
	case RegionalLocalizationManifestStatusReopened:
		return next == RegionalLocalizationManifestStatusArchived
	}
	return false
}

func (r *RegionalLocalizationManifest) MoveTo(next RegionalLocalizationManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional localization manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalLocalizationManifest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RegionalLocalizationManifest) NetVolume() float64 {
	return math.Round((r.Discount+float64(r.CreatedAt))*100) / 100
}

func (r *RegionalLocalizationManifest) Copy() *RegionalLocalizationManifest {
	return &RegionalLocalizationManifest{
		Code:      r.Code,
		Title:     r.Title,
		Pinned:    r.Pinned,
		CreatedAt: r.CreatedAt,
		Aisle:     r.Aisle,
		Discount:  r.Discount,
		Name:      r.Name,
		Archived:  r.Archived,
		Label:     r.Label,
		Status:    r.Status,
	}
}

func (r *RegionalLocalizationManifest) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalLocalizationManifest starts a regional localization manifest in status open.
func NewRegionalLocalizationManifest(code string, title string) *RegionalLocalizationManifest {
	return &RegionalLocalizationManifest{
		Code:      code,
		Title:     title,
		Pinned:    false,
		CreatedAt: 0,
		Aisle:     "",
		Discount:  0.0,
		Name:      "",
		Archived:  false,
		Label:     "",
		Status:    RegionalLocalizationManifestStatusOpen,
	}
}

// RegionalLocalizationManifestStore keeps regional localization manifests by code.
type RegionalLocalizationManifestStore interface {
	Find(code string) (*RegionalLocalizationManifest, bool)
	Save(item *RegionalLocalizationManifest)
	Remove(code string) bool
	List() []*RegionalLocalizationManifest
}

// MemoryRegionalLocalizationManifestStore keeps records in memory, in the order they were first saved.
type MemoryRegionalLocalizationManifestStore struct {
	Items map[string]*RegionalLocalizationManifest
	Order []string
}

var _ RegionalLocalizationManifestStore = (*MemoryRegionalLocalizationManifestStore)(nil)

func (m *MemoryRegionalLocalizationManifestStore) Find(code string) (*RegionalLocalizationManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalLocalizationManifestStore) Save(item *RegionalLocalizationManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalLocalizationManifestStore) Remove(code string) bool {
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

func (m *MemoryRegionalLocalizationManifestStore) List() []*RegionalLocalizationManifest {
	out := []*RegionalLocalizationManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalLocalizationManifestStore() RegionalLocalizationManifestStore {
	return &MemoryRegionalLocalizationManifestStore{
		Items: map[string]*RegionalLocalizationManifest{},
		Order: []string{},
	}
}

// CachedRegionalLocalizationManifestStore serves reads from a short-lived cache in front of another store.
type CachedRegionalLocalizationManifestStore struct {
	Inner  RegionalLocalizationManifestStore
	Cache  *cache.TTLCache[*RegionalLocalizationManifest]
	Hits   int
	Misses int
}

var _ RegionalLocalizationManifestStore = (*CachedRegionalLocalizationManifestStore)(nil)

func (c *CachedRegionalLocalizationManifestStore) Find(code string) (*RegionalLocalizationManifest, bool) {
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

func (c *CachedRegionalLocalizationManifestStore) Save(item *RegionalLocalizationManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalLocalizationManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalLocalizationManifestStore) List() []*RegionalLocalizationManifest {
	return c.Inner.List()
}

func NewCachedRegionalLocalizationManifestStore(inner RegionalLocalizationManifestStore, ttl int, clockValue clock.Clock) RegionalLocalizationManifestStore {
	return &CachedRegionalLocalizationManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalLocalizationManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalLocalizationManifestQuery selects regional localization manifests. Empty fields match all.
type RegionalLocalizationManifestQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (r *RegionalLocalizationManifestQuery) Matches(item *RegionalLocalizationManifest) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Discount < r.MinDiscount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalLocalizationManifestQuery) Apply(items []*RegionalLocalizationManifest) []*RegionalLocalizationManifest {
	matched := collections.Filter(items, func(candidate *RegionalLocalizationManifest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalLocalizationManifests(store RegionalLocalizationManifestStore, query *RegionalLocalizationManifestQuery) []*RegionalLocalizationManifest {
	return query.Apply(store.List())
}

// RegionalLocalizationManifestStep is one step of the regional localization manifest calculation.
type RegionalLocalizationManifestStep interface {
	Describe() string
	Adjust(item *RegionalLocalizationManifest, value float64) float64
}

type RegionalLocalizationManifestDiscountOffsetAdjuster struct {
	Weight float64
}

var _ RegionalLocalizationManifestStep = (*RegionalLocalizationManifestDiscountOffsetAdjuster)(nil)

func (r *RegionalLocalizationManifestDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", r.Weight)
}

func (r *RegionalLocalizationManifestDiscountOffsetAdjuster) Adjust(item *RegionalLocalizationManifest, value float64) float64 {
	return value + item.Discount*r.Weight
}

type CapRegionalLocalizationManifestAdjuster struct {
	Cap float64
}

var _ RegionalLocalizationManifestStep = (*CapRegionalLocalizationManifestAdjuster)(nil)

func (c *CapRegionalLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalLocalizationManifestAdjuster) Adjust(item *RegionalLocalizationManifest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRegionalLocalizationManifestAdjuster struct {
	Percent float64
}

var _ RegionalLocalizationManifestStep = (*PercentRegionalLocalizationManifestAdjuster)(nil)

func (p *PercentRegionalLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalLocalizationManifestAdjuster) Adjust(item *RegionalLocalizationManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRegionalLocalizationManifestAdjuster struct {
	Step float64
}

var _ RegionalLocalizationManifestStep = (*RoundingRegionalLocalizationManifestAdjuster)(nil)

func (r *RoundingRegionalLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalLocalizationManifestAdjuster) Adjust(item *RegionalLocalizationManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumRegionalLocalizationManifestAdjuster struct {
	Minimum float64
}

var _ RegionalLocalizationManifestStep = (*MinimumRegionalLocalizationManifestAdjuster)(nil)

func (m *MinimumRegionalLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalLocalizationManifestAdjuster) Adjust(item *RegionalLocalizationManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RegionalLocalizationManifestEngine runs the regional localization manifest steps in order and keeps a trace
// of each.
type RegionalLocalizationManifestEngine struct {
	Steps   []RegionalLocalizationManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalLocalizationManifestEngine) Run(item *RegionalLocalizationManifest) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalLocalizationManifestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalLocalizationManifestEngine) EvaluateAll(items []*RegionalLocalizationManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalLocalizationManifestEngine() *RegionalLocalizationManifestEngine {
	return &RegionalLocalizationManifestEngine{
		Steps: []RegionalLocalizationManifestStep{
			&RegionalLocalizationManifestDiscountOffsetAdjuster{Weight: 0.19},
			&CapRegionalLocalizationManifestAdjuster{Cap: 14065.0},
			&PercentRegionalLocalizationManifestAdjuster{Percent: -16.3},
			&RoundingRegionalLocalizationManifestAdjuster{Step: 0.05},
			&MinimumRegionalLocalizationManifestAdjuster{Minimum: 5.2},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 31580.1,
	}
}

// RegionalLocalizationManifestView how screens and exports show a regional localization manifest.
type RegionalLocalizationManifestView struct {
	Code         string
	TitleText    string
	Pinned       string
	CreatedAt    string
	Aisle        string
	Discount     string
	Name         string
	ArchivedText string
	Label        string
	StatusLabel  string
}

func ToRegionalLocalizationManifestView(item *RegionalLocalizationManifest) *RegionalLocalizationManifestView {
	return &RegionalLocalizationManifestView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 120),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Aisle:        item.Aisle,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Name:         item.Name,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Label:        item.Label,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalLocalizationManifestViews(items []*RegionalLocalizationManifest) []*RegionalLocalizationManifestView {
	views := []*RegionalLocalizationManifestView{}
	for _, item := range items {
		views = append(views, ToRegionalLocalizationManifestView(item))
	}
	return views
}

func SumRegionalLocalizationManifestView(view *RegionalLocalizationManifestView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedCreatedAt) + parsedDiscount, nil
}

// RegionalLocalizationManifestReport totals of regional localization manifests by title.
type RegionalLocalizationManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalLocalizationManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalLocalizationManifestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRegionalLocalizationManifestReport(title string, items []*RegionalLocalizationManifest, clockValue clock.Clock) *RegionalLocalizationManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &RegionalLocalizationManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRegionalLocalizationManifestCode puts a regional localization manifest code in its canonical RLM-
// form.
func NormalizeRegionalLocalizationManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RLM-") {
		return clean
	}
	return fmt.Sprintf("RLM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalLocalizationManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRegionalLocalizationManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
