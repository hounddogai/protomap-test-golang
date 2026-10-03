package markdownwindow

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownTemplateStatus where a markdown template is in its life cycle.
type MarkdownTemplateStatus string

const (
	MarkdownTemplateStatusIdle     MarkdownTemplateStatus = "idle"
	MarkdownTemplateStatusWarming  MarkdownTemplateStatus = "warming"
	MarkdownTemplateStatusReady    MarkdownTemplateStatus = "ready"
	MarkdownTemplateStatusDraining MarkdownTemplateStatus = "draining"
	MarkdownTemplateStatusStopped  MarkdownTemplateStatus = "stopped"
)

// MarkdownTemplate is one markdown template, with what the planners need to act on it.
type MarkdownTemplate struct {
	Code       string
	Title      string
	BatchSize  int
	Phone      string
	Revision   int
	FloorValue float64
	WindowDays int
	Name       string
	GraceDays  int
	Category   string
	Locale     string
	Status     MarkdownTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownTemplate) IsTerminal() bool {
	switch m.Status {
	case MarkdownTemplateStatusStopped:
		return true
	}
	return false
}

func (m *MarkdownTemplate) CanMoveTo(next MarkdownTemplateStatus) bool {
	switch m.Status {
	case MarkdownTemplateStatusIdle:
		return next == MarkdownTemplateStatusWarming || next == MarkdownTemplateStatusReady
	case MarkdownTemplateStatusWarming:
		switch next {
		case MarkdownTemplateStatusDraining, MarkdownTemplateStatusStopped:
			return true
		}
		return false
	case MarkdownTemplateStatusReady:
		return next == MarkdownTemplateStatusStopped
	case MarkdownTemplateStatusDraining:
		return next == MarkdownTemplateStatusStopped
	}
	return false
}

func (m *MarkdownTemplate) MoveTo(next MarkdownTemplateStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown template %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Revision += 1
	return nil
}

func (m *MarkdownTemplate) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Title)
}

func (m *MarkdownTemplate) EffectiveLoad() float64 {
	return math.Round((float64(m.WindowDays)+float64(m.GraceDays))*100) / 100
}

func (m *MarkdownTemplate) Copy() *MarkdownTemplate {
	return &MarkdownTemplate{
		Code:       m.Code,
		Title:      m.Title,
		BatchSize:  m.BatchSize,
		Phone:      m.Phone,
		Revision:   m.Revision,
		FloorValue: m.FloorValue,
		WindowDays: m.WindowDays,
		Name:       m.Name,
		GraceDays:  m.GraceDays,
		Category:   m.Category,
		Locale:     m.Locale,
		Status:     m.Status,
	}
}

func (m *MarkdownTemplate) GroupKey() string {
	return text.Normalize(m.Category)
}

// NewMarkdownTemplate starts a markdown template in status idle.
func NewMarkdownTemplate(code string, title string) *MarkdownTemplate {
	return &MarkdownTemplate{
		Code:       code,
		Title:      title,
		BatchSize:  0,
		Phone:      "",
		Revision:   0,
		FloorValue: 0.0,
		WindowDays: 0,
		Name:       "",
		GraceDays:  0,
		Category:   "",
		Locale:     "",
		Status:     MarkdownTemplateStatusIdle,
	}
}

// MarkdownTemplateRule is a rule a markdown template must pass. Check returns its problems, or none.
type MarkdownTemplateRule interface {
	Check(item *MarkdownTemplate) []string
}

type MarkdownTemplateRevisionRangeRule struct {
	Min int
	Max int
}

var _ MarkdownTemplateRule = (*MarkdownTemplateRevisionRangeRule)(nil)

func (m *MarkdownTemplateRevisionRangeRule) Check(item *MarkdownTemplate) []string {
	value := item.Revision
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownTemplateBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ MarkdownTemplateRule = (*MarkdownTemplateBatchSizeRangeRule)(nil)

func (m *MarkdownTemplateBatchSizeRangeRule) Check(item *MarkdownTemplate) []string {
	value := item.BatchSize
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownTemplateRequiredCodeRule struct {
	Message string
}

var _ MarkdownTemplateRule = (*MarkdownTemplateRequiredCodeRule)(nil)

func (m *MarkdownTemplateRequiredCodeRule) Check(item *MarkdownTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownTemplateCodePrefixRule struct {
	Prefix string
}

var _ MarkdownTemplateRule = (*MarkdownTemplateCodePrefixRule)(nil)

func (m *MarkdownTemplateCodePrefixRule) Check(item *MarkdownTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownTemplateFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownTemplateRule = (*MarkdownTemplateFloorValueRangeRule)(nil)

func (m *MarkdownTemplateFloorValueRangeRule) Check(item *MarkdownTemplate) []string {
	value := item.FloorValue
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, m.Max))
	}
	return problems
}

// MarkdownTemplateValidator runs every rule of a markdown template.
type MarkdownTemplateValidator struct {
	Rules []MarkdownTemplateRule
}

func (m *MarkdownTemplateValidator) Validate(item *MarkdownTemplate) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownTemplateValidator) RequireValid(item *MarkdownTemplate) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownTemplateValidator) ValidateAll(items []*MarkdownTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownTemplateValidator() *MarkdownTemplateValidator {
	return &MarkdownTemplateValidator{
		Rules: []MarkdownTemplateRule{
			&MarkdownTemplateRevisionRangeRule{Min: 32, Max: 80},
			&MarkdownTemplateBatchSizeRangeRule{Min: 16, Max: 64},
			&MarkdownTemplateRequiredCodeRule{Message: "markdown template needs an entry"},
			&MarkdownTemplateCodePrefixRule{Prefix: "Q"},
			&MarkdownTemplateFloorValueRangeRule{Min: 4.5, Max: 4117.0},
		},
	}
}

// MarkdownTemplateStore keeps markdown templates by code.
type MarkdownTemplateStore interface {
	Find(code string) (*MarkdownTemplate, bool)
	Save(item *MarkdownTemplate)
	Remove(code string) bool
	List() []*MarkdownTemplate
}

// MemoryMarkdownTemplateStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownTemplateStore struct {
	Items map[string]*MarkdownTemplate
	Order []string
}

var _ MarkdownTemplateStore = (*MemoryMarkdownTemplateStore)(nil)

func (m *MemoryMarkdownTemplateStore) Find(code string) (*MarkdownTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownTemplateStore) Save(item *MarkdownTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownTemplateStore) Remove(code string) bool {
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

func (m *MemoryMarkdownTemplateStore) List() []*MarkdownTemplate {
	out := []*MarkdownTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownTemplateStore() MarkdownTemplateStore {
	return &MemoryMarkdownTemplateStore{Items: map[string]*MarkdownTemplate{}, Order: []string{}}
}

// CachedMarkdownTemplateStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownTemplateStore struct {
	Inner  MarkdownTemplateStore
	Cache  *cache.TTLCache[*MarkdownTemplate]
	Hits   int
	Misses int
}

var _ MarkdownTemplateStore = (*CachedMarkdownTemplateStore)(nil)

func (c *CachedMarkdownTemplateStore) Find(code string) (*MarkdownTemplate, bool) {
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

func (c *CachedMarkdownTemplateStore) Save(item *MarkdownTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownTemplateStore) List() []*MarkdownTemplate {
	return c.Inner.List()
}

func NewCachedMarkdownTemplateStore(inner MarkdownTemplateStore, ttl int, clockValue clock.Clock) MarkdownTemplateStore {
	return &CachedMarkdownTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownTemplateQuery selects markdown templates. Empty fields match all.
type MarkdownTemplateQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (m *MarkdownTemplateQuery) Matches(item *MarkdownTemplate) bool {
	if m.Category != "" && text.Normalize(item.Category) != text.Normalize(m.Category) {
		return false
	}
	if item.GraceDays < m.MinGraceDays {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownTemplateQuery) Apply(items []*MarkdownTemplate) []*MarkdownTemplate {
	matched := collections.Filter(items, func(candidate *MarkdownTemplate) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownTemplates(store MarkdownTemplateStore, query *MarkdownTemplateQuery) []*MarkdownTemplate {
	return query.Apply(store.List())
}

// MarkdownTemplateFactor is one step of the markdown template calculation.
type MarkdownTemplateFactor interface {
	Describe() string
	Adjust(item *MarkdownTemplate, value float64) float64
}

type PercentMarkdownTemplateAdjuster struct {
	Percent float64
}

var _ MarkdownTemplateFactor = (*PercentMarkdownTemplateAdjuster)(nil)

func (p *PercentMarkdownTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownTemplateAdjuster) Adjust(item *MarkdownTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapMarkdownTemplateAdjuster struct {
	Cap float64
}

var _ MarkdownTemplateFactor = (*CapMarkdownTemplateAdjuster)(nil)

func (c *CapMarkdownTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownTemplateAdjuster) Adjust(item *MarkdownTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type CategoryMarkdownTemplateAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownTemplateFactor = (*CategoryMarkdownTemplateAdjuster)(nil)

func (c *CategoryMarkdownTemplateAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryMarkdownTemplateAdjuster) Adjust(item *MarkdownTemplate, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumMarkdownTemplateAdjuster struct {
	Minimum float64
}

var _ MarkdownTemplateFactor = (*MinimumMarkdownTemplateAdjuster)(nil)

func (m *MinimumMarkdownTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownTemplateAdjuster) Adjust(item *MarkdownTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownTemplateEngine runs the markdown template steps in order and keeps a trace of each.
type MarkdownTemplateEngine struct {
	Steps   []MarkdownTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownTemplateEngine) Run(item *MarkdownTemplate) float64 {
	current := item.EffectiveLoad()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownTemplateEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownTemplateEngine) EvaluateAll(items []*MarkdownTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownTemplateEngine() *MarkdownTemplateEngine {
	return &MarkdownTemplateEngine{
		Steps: []MarkdownTemplateFactor{
			&PercentMarkdownTemplateAdjuster{Percent: 18.4},
			&CapMarkdownTemplateAdjuster{Cap: 16539.0},
			&CategoryMarkdownTemplateAdjuster{Factors: map[string]float64{"retail": 1.2, "west": 1.18}},
			&MinimumMarkdownTemplateAdjuster{Minimum: 7.6},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 63588.3,
	}
}

// MarkdownTemplateView how screens and exports show a markdown template.
type MarkdownTemplateView struct {
	CodeText      string
	TitleText     string
	BatchSize     string
	Phone         string
	RevisionText  string
	FloorValue    string
	WindowDays    string
	Name          string
	GraceDaysText string
	Category      string
	LocaleText    string
	StatusLabel   string
}

func ToMarkdownTemplateView(item *MarkdownTemplate) *MarkdownTemplateView {
	return &MarkdownTemplateView{
		CodeText:      text.Truncate(item.Code, 80),
		TitleText:     item.Title,
		BatchSize:     strconv.Itoa(item.BatchSize),
		Phone:         item.Phone,
		RevisionText:  strconv.Itoa(item.Revision),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Name:          item.Name,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Category:      item.Category,
		LocaleText:    text.Truncate(item.Locale, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownTemplateViews(items []*MarkdownTemplate) []*MarkdownTemplateView {
	views := []*MarkdownTemplateView{}
	for _, item := range items {
		views = append(views, ToMarkdownTemplateView(item))
	}
	return views
}

func SumMarkdownTemplateView(view *MarkdownTemplateView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedRevision) + parsedFloorValue, nil
}

// MarkdownTemplateBudgetFit counts how many amounts fit in a budget of 82738.0, in order.
func MarkdownTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82738.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MarkdownTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeMarkdownTemplate runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownTemplate() int {
	policy := retry.DefaultPolicy("markdown-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
