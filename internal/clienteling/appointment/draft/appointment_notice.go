package draft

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

// AppointmentNoticeStatus where a appointment notice is in its life cycle.
type AppointmentNoticeStatus string

const (
	AppointmentNoticeStatusDraft     AppointmentNoticeStatus = "draft"
	AppointmentNoticeStatusPending   AppointmentNoticeStatus = "pending"
	AppointmentNoticeStatusActive    AppointmentNoticeStatus = "active"
	AppointmentNoticeStatusSuspended AppointmentNoticeStatus = "suspended"
	AppointmentNoticeStatusClosed    AppointmentNoticeStatus = "closed"
)

// AppointmentNotice is a appointment notice. Its code is unique within a tenant.
type AppointmentNotice struct {
	Code         string
	Label        string
	Retries      int
	Attributes   map[string]string
	Revision     int
	Priority     int
	Cost         float64
	LeadTimeDays int
	Region       string
	Title        string
	BasketSize   int
	Status       AppointmentNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentNotice) IsTerminal() bool {
	switch a.Status {
	case AppointmentNoticeStatusClosed:
		return true
	}
	return false
}

func (a *AppointmentNotice) CanMoveTo(next AppointmentNoticeStatus) bool {
	switch a.Status {
	case AppointmentNoticeStatusDraft:
		return next == AppointmentNoticeStatusClosed
	case AppointmentNoticeStatusPending:
		return next == AppointmentNoticeStatusClosed
	case AppointmentNoticeStatusActive:
		return next == AppointmentNoticeStatusClosed
	case AppointmentNoticeStatusSuspended:
		switch next {
		case AppointmentNoticeStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentNotice) MoveTo(next AppointmentNoticeStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment notice %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AppointmentNotice) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AppointmentNotice) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AppointmentNotice) ProjectedValue() float64 {
	return math.Round((float64(a.Revision)-float64(a.LeadTimeDays))*100) / 100
}

func (a *AppointmentNotice) Copy() *AppointmentNotice {
	return &AppointmentNotice{
		Code:         a.Code,
		Label:        a.Label,
		Retries:      a.Retries,
		Attributes:   a.Attributes,
		Revision:     a.Revision,
		Priority:     a.Priority,
		Cost:         a.Cost,
		LeadTimeDays: a.LeadTimeDays,
		Region:       a.Region,
		Title:        a.Title,
		BasketSize:   a.BasketSize,
		Status:       a.Status,
	}
}

func (a *AppointmentNotice) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAppointmentNotice starts a appointment notice in status draft.
func NewAppointmentNotice(code string, label string) *AppointmentNotice {
	return &AppointmentNotice{
		Code:         code,
		Label:        label,
		Retries:      0,
		Attributes:   map[string]string{},
		Revision:     0,
		Priority:     0,
		Cost:         0.0,
		LeadTimeDays: 0,
		Region:       "",
		Title:        "",
		BasketSize:   0,
		Status:       AppointmentNoticeStatusDraft,
	}
}

// AppointmentNoticeStore keeps appointment notices by code.
type AppointmentNoticeStore interface {
	Find(code string) (*AppointmentNotice, bool)
	Save(item *AppointmentNotice)
	Remove(code string) bool
	List() []*AppointmentNotice
}

// MemoryAppointmentNoticeStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentNoticeStore struct {
	Items map[string]*AppointmentNotice
	Order []string
}

var _ AppointmentNoticeStore = (*MemoryAppointmentNoticeStore)(nil)

func (m *MemoryAppointmentNoticeStore) Find(code string) (*AppointmentNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentNoticeStore) Save(item *AppointmentNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentNoticeStore) Remove(code string) bool {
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

func (m *MemoryAppointmentNoticeStore) List() []*AppointmentNotice {
	out := []*AppointmentNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentNoticeStore() AppointmentNoticeStore {
	return &MemoryAppointmentNoticeStore{Items: map[string]*AppointmentNotice{}, Order: []string{}}
}

// CachedAppointmentNoticeStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentNoticeStore struct {
	Inner  AppointmentNoticeStore
	Cache  *cache.TTLCache[*AppointmentNotice]
	Hits   int
	Misses int
}

var _ AppointmentNoticeStore = (*CachedAppointmentNoticeStore)(nil)

func (c *CachedAppointmentNoticeStore) Find(code string) (*AppointmentNotice, bool) {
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

func (c *CachedAppointmentNoticeStore) Save(item *AppointmentNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentNoticeStore) List() []*AppointmentNotice {
	return c.Inner.List()
}

func NewCachedAppointmentNoticeStore(inner AppointmentNoticeStore, ttl int, clockValue clock.Clock) AppointmentNoticeStore {
	return &CachedAppointmentNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentNoticeQuery selects appointment notices. Empty fields match all.
type AppointmentNoticeQuery struct {
	Region      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (a *AppointmentNoticeQuery) Matches(item *AppointmentNotice) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.Revision < a.MinRevision {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentNoticeQuery) Apply(items []*AppointmentNotice) []*AppointmentNotice {
	matched := collections.Filter(items, func(candidate *AppointmentNotice) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentNotices(store AppointmentNoticeStore, query *AppointmentNoticeQuery) []*AppointmentNotice {
	return query.Apply(store.List())
}

// AppointmentNoticeModifier is one step of the appointment notice calculation.
type AppointmentNoticeModifier interface {
	Describe() string
	Adjust(item *AppointmentNotice, value float64) float64
}

type PercentAppointmentNoticeAdjuster struct {
	Percent float64
}

var _ AppointmentNoticeModifier = (*PercentAppointmentNoticeAdjuster)(nil)

func (p *PercentAppointmentNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentNoticeAdjuster) Adjust(item *AppointmentNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAppointmentNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentNoticeModifier = (*TieredAppointmentNoticeAdjuster)(nil)

func (tana *TieredAppointmentNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tana.Bounds))
}

func (tana *TieredAppointmentNoticeAdjuster) Adjust(item *AppointmentNotice, value float64) float64 {
	for index := range len(tana.Bounds) {
		if value <= tana.Bounds[index] && index < len(tana.Rates) {
			return value * tana.Rates[index]
		}
	}
	return value
}

type CapAppointmentNoticeAdjuster struct {
	Cap float64
}

var _ AppointmentNoticeModifier = (*CapAppointmentNoticeAdjuster)(nil)

func (c *CapAppointmentNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentNoticeAdjuster) Adjust(item *AppointmentNotice, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAppointmentNoticeAdjuster struct {
	Minimum float64
}

var _ AppointmentNoticeModifier = (*MinimumAppointmentNoticeAdjuster)(nil)

func (m *MinimumAppointmentNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentNoticeAdjuster) Adjust(item *AppointmentNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AppointmentNoticeEngine runs the appointment notice steps in order and keeps a trace of each.
type AppointmentNoticeEngine struct {
	Steps   []AppointmentNoticeModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentNoticeEngine) Run(item *AppointmentNotice) float64 {
	current := item.ProjectedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentNoticeEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentNoticeEngine) EvaluateAll(items []*AppointmentNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAppointmentNoticeEngine() *AppointmentNoticeEngine {
	return &AppointmentNoticeEngine{
		Steps: []AppointmentNoticeModifier{
			&PercentAppointmentNoticeAdjuster{Percent: -3.4},
			&TieredAppointmentNoticeAdjuster{Bounds: []float64{941.0, 7054.0}, Rates: []float64{1.03, 0.85}},
			&CapAppointmentNoticeAdjuster{Cap: 27718.0},
			&MinimumAppointmentNoticeAdjuster{Minimum: 28.7},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 62959.6,
	}
}

// AppointmentNoticeView how screens and exports show a appointment notice.
type AppointmentNoticeView struct {
	Code         string
	LabelText    string
	Retries      string
	RevisionText string
	Priority     string
	Cost         string
	LeadTimeDays string
	Region       string
	Title        string
	BasketSize   string
	StatusLabel  string
}

func ToAppointmentNoticeView(item *AppointmentNotice) *AppointmentNoticeView {
	return &AppointmentNoticeView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 40),
		Retries:      strconv.Itoa(item.Retries),
		RevisionText: strconv.Itoa(item.Revision),
		Priority:     strconv.Itoa(item.Priority),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Region:       item.Region,
		Title:        item.Title,
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentNoticeViews(items []*AppointmentNotice) []*AppointmentNoticeView {
	views := []*AppointmentNoticeView{}
	for _, item := range items {
		views = append(views, ToAppointmentNoticeView(item))
	}
	return views
}

func SumAppointmentNoticeView(view *AppointmentNoticeView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedRetries) + float64(parsedRevision) + float64(parsedPriority), nil
}

// AppointmentNoticeReport totals of appointment notices by region.
type AppointmentNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentNoticeReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentNoticeReport(title string, items []*AppointmentNotice, clockValue clock.Clock) *AppointmentNoticeReport {
	groups := collections.GroupBy(items, func(entry *AppointmentNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentNotice) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAppointmentNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AppointmentNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AppointmentNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeAppointmentNoticeCode puts a appointment notice code in its canonical AN- form.
func NormalizeAppointmentNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AN-") {
		return clean
	}
	return fmt.Sprintf("AN-%v", strings.ReplaceAll(clean, " ", "-"))
}
