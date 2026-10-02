package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityTemplateStatus where a elasticity template is in its life cycle.
type ElasticityTemplateStatus string

const (
	ElasticityTemplateStatusProposed  ElasticityTemplateStatus = "proposed"
	ElasticityTemplateStatusApproved  ElasticityTemplateStatus = "approved"
	ElasticityTemplateStatusRejected  ElasticityTemplateStatus = "rejected"
	ElasticityTemplateStatusWithdrawn ElasticityTemplateStatus = "withdrawn"
)

// ElasticityTemplate is a elasticity template as the elasticity team keeps it.
type ElasticityTemplate struct {
	Code       string
	Name       string
	UpdatedAt  int
	Margin     float64
	CreatedAt  int
	ShelfCode  string
	WindowDays int
	Active     bool
	Reviewer   string
	EndsAt     int
	Status     ElasticityTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityTemplate) IsTerminal() bool {
	switch e.Status {
	case ElasticityTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (e *ElasticityTemplate) CanMoveTo(next ElasticityTemplateStatus) bool {
	switch e.Status {
	case ElasticityTemplateStatusProposed:
		return next == ElasticityTemplateStatusApproved
	case ElasticityTemplateStatusApproved:
		switch next {
		case ElasticityTemplateStatusRejected, ElasticityTemplateStatusWithdrawn:
			return true
		}
		return false
	case ElasticityTemplateStatusRejected:
		switch next {
		case ElasticityTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityTemplate) MoveTo(next ElasticityTemplateStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity template %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *ElasticityTemplate) NetVolume() float64 {
	return math.Round((e.Margin-float64(e.WindowDays))*100) / 100
}

func (e *ElasticityTemplate) Copy() *ElasticityTemplate {
	return &ElasticityTemplate{
		Code:       e.Code,
		Name:       e.Name,
		UpdatedAt:  e.UpdatedAt,
		Margin:     e.Margin,
		CreatedAt:  e.CreatedAt,
		ShelfCode:  e.ShelfCode,
		WindowDays: e.WindowDays,
		Active:     e.Active,
		Reviewer:   e.Reviewer,
		EndsAt:     e.EndsAt,
		Status:     e.Status,
	}
}

func (e *ElasticityTemplate) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewElasticityTemplate starts a elasticity template in status proposed.
func NewElasticityTemplate(code string, name string) *ElasticityTemplate {
	return &ElasticityTemplate{
		Code:       code,
		Name:       name,
		UpdatedAt:  0,
		Margin:     0.0,
		CreatedAt:  0,
		ShelfCode:  "",
		WindowDays: 0,
		Active:     false,
		Reviewer:   "",
		EndsAt:     0,
		Status:     ElasticityTemplateStatusProposed,
	}
}

// ElasticityTemplateRule is a rule a elasticity template must pass. Check returns its problems, or none.
type ElasticityTemplateRule interface {
	Check(item *ElasticityTemplate) []string
}

type ElasticityTemplateRequiredCodeRule struct {
	Message string
}

var _ ElasticityTemplateRule = (*ElasticityTemplateRequiredCodeRule)(nil)

func (e *ElasticityTemplateRequiredCodeRule) Check(item *ElasticityTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityTemplateRequiredShelfCodeRule struct {
	Message string
}

var _ ElasticityTemplateRule = (*ElasticityTemplateRequiredShelfCodeRule)(nil)

func (e *ElasticityTemplateRequiredShelfCodeRule) Check(item *ElasticityTemplate) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityTemplateShelfCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityTemplateRule = (*ElasticityTemplateShelfCodeLengthRule)(nil)

func (e *ElasticityTemplateShelfCodeLengthRule) Check(item *ElasticityTemplate) []string {
	size := len(item.ShelfCode)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityTemplateUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ElasticityTemplateRule = (*ElasticityTemplateUpdatedAtRangeRule)(nil)

func (e *ElasticityTemplateUpdatedAtRangeRule) Check(item *ElasticityTemplate) []string {
	value := item.UpdatedAt
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

// ElasticityTemplateValidator runs every rule of a elasticity template.
type ElasticityTemplateValidator struct {
	Rules []ElasticityTemplateRule
}

func (e *ElasticityTemplateValidator) Validate(item *ElasticityTemplate) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityTemplateValidator) RequireValid(item *ElasticityTemplate) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityTemplateValidator) ValidateAll(items []*ElasticityTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityTemplateValidator() *ElasticityTemplateValidator {
	return &ElasticityTemplateValidator{
		Rules: []ElasticityTemplateRule{
			&ElasticityTemplateRequiredCodeRule{Message: "elasticity template needs an entry"},
			&ElasticityTemplateRequiredShelfCodeRule{Message: "elasticity template needs an entry"},
			&ElasticityTemplateShelfCodeLengthRule{MaxLength: 120},
			&ElasticityTemplateUpdatedAtRangeRule{Min: 32, Max: 3600},
		},
	}
}

// ElasticityTemplateStore keeps elasticity templates by code.
type ElasticityTemplateStore interface {
	Find(code string) (*ElasticityTemplate, bool)
	Save(item *ElasticityTemplate)
	Remove(code string) bool
	List() []*ElasticityTemplate
}

// MemoryElasticityTemplateStore keeps records in memory, in the order they were first saved.
type MemoryElasticityTemplateStore struct {
	Items map[string]*ElasticityTemplate
	Order []string
}

var _ ElasticityTemplateStore = (*MemoryElasticityTemplateStore)(nil)

func (m *MemoryElasticityTemplateStore) Find(code string) (*ElasticityTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityTemplateStore) Save(item *ElasticityTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityTemplateStore) Remove(code string) bool {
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

func (m *MemoryElasticityTemplateStore) List() []*ElasticityTemplate {
	out := []*ElasticityTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityTemplateStore() ElasticityTemplateStore {
	return &MemoryElasticityTemplateStore{Items: map[string]*ElasticityTemplate{}, Order: []string{}}
}

// CachedElasticityTemplateStore serves reads from a short-lived cache in front of another store.
type CachedElasticityTemplateStore struct {
	Inner  ElasticityTemplateStore
	Cache  *cache.TTLCache[*ElasticityTemplate]
	Hits   int
	Misses int
}

var _ ElasticityTemplateStore = (*CachedElasticityTemplateStore)(nil)

func (c *CachedElasticityTemplateStore) Find(code string) (*ElasticityTemplate, bool) {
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

func (c *CachedElasticityTemplateStore) Save(item *ElasticityTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityTemplateStore) List() []*ElasticityTemplate {
	return c.Inner.List()
}

func NewCachedElasticityTemplateStore(inner ElasticityTemplateStore, ttl int, clockValue clock.Clock) ElasticityTemplateStore {
	return &CachedElasticityTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityTemplateQuery selects elasticity templates. Empty fields match all.
type ElasticityTemplateQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (e *ElasticityTemplateQuery) Matches(item *ElasticityTemplate) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.Margin < e.MinMargin {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityTemplateQuery) Apply(items []*ElasticityTemplate) []*ElasticityTemplate {
	matched := collections.Filter(items, func(candidate *ElasticityTemplate) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityTemplates(store ElasticityTemplateStore, query *ElasticityTemplateQuery) []*ElasticityTemplate {
	return query.Apply(store.List())
}

// ElasticityTemplateView how screens and exports show a elasticity template.
type ElasticityTemplateView struct {
	Code           string
	Name           string
	UpdatedAt      string
	Margin         string
	CreatedAt      string
	ShelfCode      string
	WindowDaysText string
	ActiveText     string
	ReviewerText   string
	EndsAtText     string
	StatusLabel    string
}

func ToElasticityTemplateView(item *ElasticityTemplate) *ElasticityTemplateView {
	return &ElasticityTemplateView{
		Code:           text.Truncate(item.Code, 80),
		Name:           item.Name,
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		ShelfCode:      text.Truncate(item.ShelfCode, 120),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		ActiveText:     fmt.Sprintf("%v", item.Active),
		ReviewerText:   text.Truncate(item.Reviewer, 80),
		EndsAtText:     strconv.Itoa(item.EndsAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityTemplateViews(items []*ElasticityTemplate) []*ElasticityTemplateView {
	views := []*ElasticityTemplateView{}
	for _, item := range items {
		views = append(views, ToElasticityTemplateView(item))
	}
	return views
}

func SumElasticityTemplateView(view *ElasticityTemplateView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMargin + float64(parsedCreatedAt), nil
}

// ElasticityTemplateReport totals of elasticity templates by name.
type ElasticityTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityTemplateReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityTemplateReport(title string, items []*ElasticityTemplate, clockValue clock.Clock) *ElasticityTemplateReport {
	groups := collections.GroupBy(items, func(entry *ElasticityTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityTemplate) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeElasticityTemplate runs the default retry policy against a probe that succeeds late.
func ProbeElasticityTemplate() int {
	policy := retry.DefaultPolicy("elasticity-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ElasticityTemplateBudgetFit counts how many amounts fit in a budget of 93906.0, in order.
func ElasticityTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93906.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyElasticityTemplate names the band a elasticity template score falls in.
func ClassifyElasticityTemplate(score float64) string {
	if score < 17.7 {
		return "minimal"
	}
	if score < 41.3 {
		return "ok"
	}
	if score < 91.3 {
		return "medium"
	}
	return "high"
}
