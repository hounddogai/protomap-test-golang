package rule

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

// MarkdownMetricStatus where a markdown metric is in its life cycle.
type MarkdownMetricStatus string

const (
	MarkdownMetricStatusNew     MarkdownMetricStatus = "new"
	MarkdownMetricStatusQueued  MarkdownMetricStatus = "queued"
	MarkdownMetricStatusRunning MarkdownMetricStatus = "running"
	MarkdownMetricStatusDone    MarkdownMetricStatus = "done"
	MarkdownMetricStatusFailed  MarkdownMetricStatus = "failed"
)

// MarkdownMetric is one markdown metric, with what the planners need to act on it.
type MarkdownMetric struct {
	Code      string
	Name      string
	CreatedAt int
	Approved  bool
	Label     string
	Visible   bool
	Quantity  int
	Status    MarkdownMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownMetric) IsTerminal() bool {
	switch m.Status {
	case MarkdownMetricStatusFailed:
		return true
	}
	return false
}

func (m *MarkdownMetric) CanMoveTo(next MarkdownMetricStatus) bool {
	switch m.Status {
	case MarkdownMetricStatusNew:
		switch next {
		case MarkdownMetricStatusDone, MarkdownMetricStatusFailed:
			return true
		}
		return false
	case MarkdownMetricStatusQueued:
		return next == MarkdownMetricStatusDone || next == MarkdownMetricStatusFailed
	case MarkdownMetricStatusRunning:
		switch next {
		case MarkdownMetricStatusDone, MarkdownMetricStatusFailed:
			return true
		}
		return false
	case MarkdownMetricStatusDone:
		return next == MarkdownMetricStatusFailed
	}
	return false
}

func (m *MarkdownMetric) MoveTo(next MarkdownMetricStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown metric %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownMetric) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Name)
}

func (m *MarkdownMetric) ProjectedValue() float64 {
	return math.Round((float64(m.CreatedAt)-float64(m.Quantity))*100) / 100
}

func (m *MarkdownMetric) Copy() *MarkdownMetric {
	return &MarkdownMetric{
		Code:      m.Code,
		Name:      m.Name,
		CreatedAt: m.CreatedAt,
		Approved:  m.Approved,
		Label:     m.Label,
		Visible:   m.Visible,
		Quantity:  m.Quantity,
		Status:    m.Status,
	}
}

func (m *MarkdownMetric) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewMarkdownMetric starts a markdown metric in status new.
func NewMarkdownMetric(code string, name string) *MarkdownMetric {
	return &MarkdownMetric{
		Code:      code,
		Name:      name,
		CreatedAt: 0,
		Approved:  false,
		Label:     "",
		Visible:   false,
		Quantity:  0,
		Status:    MarkdownMetricStatusNew,
	}
}

// MarkdownMetricRule is a rule a markdown metric must pass. Check returns its problems, or none.
type MarkdownMetricRule interface {
	Check(item *MarkdownMetric) []string
}

type MarkdownMetricRequiredNameRule struct {
	Message string
}

var _ MarkdownMetricRule = (*MarkdownMetricRequiredNameRule)(nil)

func (m *MarkdownMetricRequiredNameRule) Check(item *MarkdownMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownMetricAllowedLabelRule struct {
	Allowed []string
}

var _ MarkdownMetricRule = (*MarkdownMetricAllowedLabelRule)(nil)

func (m *MarkdownMetricAllowedLabelRule) Check(item *MarkdownMetric) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type MarkdownMetricApprovedGuardRule struct {
	Limit int
}

var _ MarkdownMetricRule = (*MarkdownMetricApprovedGuardRule)(nil)

func (m *MarkdownMetricApprovedGuardRule) Check(item *MarkdownMetric) []string {
	if item.Approved && item.CreatedAt > m.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while approved", item.CreatedAt, m.Limit)}
	}
	return []string{}
}

// MarkdownMetricValidator runs every rule of a markdown metric.
type MarkdownMetricValidator struct {
	Rules []MarkdownMetricRule
}

func (m *MarkdownMetricValidator) Validate(item *MarkdownMetric) []string {
	problems := []string{}
	for _, ruleValue := range m.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (m *MarkdownMetricValidator) RequireValid(item *MarkdownMetric) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownMetricValidator) ValidateAll(items []*MarkdownMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownMetricValidator() *MarkdownMetricValidator {
	return &MarkdownMetricValidator{
		Rules: []MarkdownMetricRule{
			&MarkdownMetricRequiredNameRule{Message: "markdown metric needs this field"},
			&MarkdownMetricAllowedLabelRule{Allowed: []string{"rolling", "scheduled", "rolling"}},
			&MarkdownMetricApprovedGuardRule{Limit: 64},
		},
	}
}

// MarkdownMetricStore keeps markdown metrics by code.
type MarkdownMetricStore interface {
	Find(code string) (*MarkdownMetric, bool)
	Save(item *MarkdownMetric)
	Remove(code string) bool
	List() []*MarkdownMetric
}

// MemoryMarkdownMetricStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownMetricStore struct {
	Items map[string]*MarkdownMetric
	Order []string
}

var _ MarkdownMetricStore = (*MemoryMarkdownMetricStore)(nil)

func (m *MemoryMarkdownMetricStore) Find(code string) (*MarkdownMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownMetricStore) Save(item *MarkdownMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownMetricStore) Remove(code string) bool {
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

func (m *MemoryMarkdownMetricStore) List() []*MarkdownMetric {
	out := []*MarkdownMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownMetricStore() MarkdownMetricStore {
	return &MemoryMarkdownMetricStore{Items: map[string]*MarkdownMetric{}, Order: []string{}}
}

// CachedMarkdownMetricStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownMetricStore struct {
	Inner  MarkdownMetricStore
	Cache  *cache.TTLCache[*MarkdownMetric]
	Hits   int
	Misses int
}

var _ MarkdownMetricStore = (*CachedMarkdownMetricStore)(nil)

func (c *CachedMarkdownMetricStore) Find(code string) (*MarkdownMetric, bool) {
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

func (c *CachedMarkdownMetricStore) Save(item *MarkdownMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownMetricStore) List() []*MarkdownMetric {
	return c.Inner.List()
}

func NewCachedMarkdownMetricStore(inner MarkdownMetricStore, ttl int, clockValue clock.Clock) MarkdownMetricStore {
	return &CachedMarkdownMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownMetricQuery selects markdown metrics. Empty fields match all.
type MarkdownMetricQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *MarkdownMetricQuery) Matches(item *MarkdownMetric) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownMetricQuery) Apply(items []*MarkdownMetric) []*MarkdownMetric {
	matched := collections.Filter(items, func(candidate *MarkdownMetric) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownMetrics(store MarkdownMetricStore, query *MarkdownMetricQuery) []*MarkdownMetric {
	return query.Apply(store.List())
}

// MarkdownMetricView how screens and exports show a markdown metric.
type MarkdownMetricView struct {
	CodeText      string
	Name          string
	CreatedAtText string
	Approved      string
	Label         string
	VisibleText   string
	QuantityText  string
	StatusLabel   string
}

func ToMarkdownMetricView(item *MarkdownMetric) *MarkdownMetricView {
	return &MarkdownMetricView{
		CodeText:      item.Code,
		Name:          item.Name,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Label:         item.Label,
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		QuantityText:  strconv.Itoa(item.Quantity),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownMetricViews(items []*MarkdownMetric) []*MarkdownMetricView {
	views := []*MarkdownMetricView{}
	for _, item := range items {
		views = append(views, ToMarkdownMetricView(item))
	}
	return views
}

func SumMarkdownMetricView(view *MarkdownMetricView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedQuantity), nil
}

// MarkdownMetricReport totals of markdown metrics by name.
type MarkdownMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownMetricReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownMetricReport(title string, items []*MarkdownMetric, clockValue clock.Clock) *MarkdownMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &MarkdownMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownMetricDesk moves markdown metrics through their life cycle and keeps a journal of what it did.
type MarkdownMetricDesk struct {
	Store     MarkdownMetricStore
	Validator *MarkdownMetricValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *MarkdownMetricDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownMetricDesk) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown metric %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownMetricStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (m *MarkdownMetricDesk) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown metric %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownMetricStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (m *MarkdownMetricDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewMarkdownMetricDesk(store MarkdownMetricStore, clockValue clock.Clock) *MarkdownMetricDesk {
	return &MarkdownMetricDesk{
		Store:     store,
		Validator: DefaultMarkdownMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeMarkdownMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// MarkdownMetricBudgetFit counts how many amounts fit in a budget of 83770.0, in order.
func MarkdownMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83770.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyMarkdownMetric names the band a markdown metric score falls in.
func ClassifyMarkdownMetric(score float64) string {
	if score < 13.9 {
		return "ok"
	}
	if score < 99.6 {
		return "minimal"
	}
	return "low"
}
