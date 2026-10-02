package agreement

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

// OnboardingTemplateStatus where a onboarding template is in its life cycle.
type OnboardingTemplateStatus string

const (
	OnboardingTemplateStatusIdle     OnboardingTemplateStatus = "idle"
	OnboardingTemplateStatusWarming  OnboardingTemplateStatus = "warming"
	OnboardingTemplateStatusReady    OnboardingTemplateStatus = "ready"
	OnboardingTemplateStatusDraining OnboardingTemplateStatus = "draining"
	OnboardingTemplateStatusStopped  OnboardingTemplateStatus = "stopped"
)

// OnboardingTemplate is a onboarding template. Its code is unique within a tenant.
type OnboardingTemplate struct {
	Code     string
	Label    string
	StoreID  string
	Aisle    string
	Attempts int
	Category string
	Budget   float64
	Channel  string
	Margin   float64
	Status   OnboardingTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingTemplate) IsTerminal() bool {
	switch o.Status {
	case OnboardingTemplateStatusStopped:
		return true
	}
	return false
}

func (o *OnboardingTemplate) CanMoveTo(next OnboardingTemplateStatus) bool {
	switch o.Status {
	case OnboardingTemplateStatusIdle:
		return next == OnboardingTemplateStatusStopped
	case OnboardingTemplateStatusWarming:
		switch next {
		case OnboardingTemplateStatusReady, OnboardingTemplateStatusStopped:
			return true
		}
		return false
	case OnboardingTemplateStatusReady:
		return next == OnboardingTemplateStatusStopped
	case OnboardingTemplateStatusDraining:
		switch next {
		case OnboardingTemplateStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingTemplate) MoveTo(next OnboardingTemplateStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding template %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OnboardingTemplate) AdjustedExposure() float64 {
	return math.Round(o.Budget*o.Margin*100) / 100
}

func (o *OnboardingTemplate) Copy() *OnboardingTemplate {
	return &OnboardingTemplate{
		Code:     o.Code,
		Label:    o.Label,
		StoreID:  o.StoreID,
		Aisle:    o.Aisle,
		Attempts: o.Attempts,
		Category: o.Category,
		Budget:   o.Budget,
		Channel:  o.Channel,
		Margin:   o.Margin,
		Status:   o.Status,
	}
}

func (o *OnboardingTemplate) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOnboardingTemplate starts a onboarding template in status idle.
func NewOnboardingTemplate(code string, label string) *OnboardingTemplate {
	return &OnboardingTemplate{
		Code:     code,
		Label:    label,
		StoreID:  "",
		Aisle:    "",
		Attempts: 0,
		Category: "",
		Budget:   0.0,
		Channel:  "",
		Margin:   0.0,
		Status:   OnboardingTemplateStatusIdle,
	}
}

// OnboardingTemplateStore keeps onboarding templates by code.
type OnboardingTemplateStore interface {
	Find(code string) (*OnboardingTemplate, bool)
	Save(item *OnboardingTemplate)
	Remove(code string) bool
	List() []*OnboardingTemplate
}

// MemoryOnboardingTemplateStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingTemplateStore struct {
	Items map[string]*OnboardingTemplate
	Order []string
}

var _ OnboardingTemplateStore = (*MemoryOnboardingTemplateStore)(nil)

func (m *MemoryOnboardingTemplateStore) Find(code string) (*OnboardingTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingTemplateStore) Save(item *OnboardingTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingTemplateStore) Remove(code string) bool {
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

func (m *MemoryOnboardingTemplateStore) List() []*OnboardingTemplate {
	out := []*OnboardingTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingTemplateStore() OnboardingTemplateStore {
	return &MemoryOnboardingTemplateStore{Items: map[string]*OnboardingTemplate{}, Order: []string{}}
}

// CachedOnboardingTemplateStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingTemplateStore struct {
	Inner  OnboardingTemplateStore
	Cache  *cache.TTLCache[*OnboardingTemplate]
	Hits   int
	Misses int
}

var _ OnboardingTemplateStore = (*CachedOnboardingTemplateStore)(nil)

func (c *CachedOnboardingTemplateStore) Find(code string) (*OnboardingTemplate, bool) {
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

func (c *CachedOnboardingTemplateStore) Save(item *OnboardingTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingTemplateStore) List() []*OnboardingTemplate {
	return c.Inner.List()
}

func NewCachedOnboardingTemplateStore(inner OnboardingTemplateStore, ttl int, clockValue clock.Clock) OnboardingTemplateStore {
	return &CachedOnboardingTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingTemplateQuery selects onboarding templates. Empty fields match all.
type OnboardingTemplateQuery struct {
	Category  string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (o *OnboardingTemplateQuery) Matches(item *OnboardingTemplate) bool {
	if o.Category != "" && text.Normalize(item.Category) != text.Normalize(o.Category) {
		return false
	}
	if item.Margin < o.MinMargin {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingTemplateQuery) Apply(items []*OnboardingTemplate) []*OnboardingTemplate {
	matched := collections.Filter(items, func(candidate *OnboardingTemplate) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingTemplates(store OnboardingTemplateStore, query *OnboardingTemplateQuery) []*OnboardingTemplate {
	return query.Apply(store.List())
}

// OnboardingTemplateView how screens and exports show a onboarding template.
type OnboardingTemplateView struct {
	Code         string
	Label        string
	StoreID      string
	AisleText    string
	AttemptsText string
	Category     string
	BudgetText   string
	Channel      string
	MarginText   string
	StatusLabel  string
}

func ToOnboardingTemplateView(item *OnboardingTemplate) *OnboardingTemplateView {
	return &OnboardingTemplateView{
		Code:         item.Code,
		Label:        item.Label,
		StoreID:      text.Truncate(item.StoreID, 64),
		AisleText:    text.Truncate(item.Aisle, 40),
		AttemptsText: strconv.Itoa(item.Attempts),
		Category:     item.Category,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Channel:      item.Channel,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingTemplateViews(items []*OnboardingTemplate) []*OnboardingTemplateView {
	views := []*OnboardingTemplateView{}
	for _, item := range items {
		views = append(views, ToOnboardingTemplateView(item))
	}
	return views
}

func SumOnboardingTemplateView(view *OnboardingTemplateView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedAttempts) + parsedBudget + parsedMargin, nil
}

// OnboardingTemplateReport totals of onboarding templates by category.
type OnboardingTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingTemplateReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingTemplateReport(title string, items []*OnboardingTemplate, clockValue clock.Clock) *OnboardingTemplateReport {
	groups := collections.GroupBy(items, func(entry *OnboardingTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingTemplate) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyOnboardingTemplate names the band a onboarding template score falls in.
func ClassifyOnboardingTemplate(score float64) string {
	if score < 34.6 {
		return "watch"
	}
	if score < 69.0 {
		return "elevated"
	}
	if score < 87.4 {
		return "minimal"
	}
	return "ok"
}

// ProbeOnboardingTemplate runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingTemplate() int {
	policy := retry.DefaultPolicy("onboarding-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOnboardingTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
