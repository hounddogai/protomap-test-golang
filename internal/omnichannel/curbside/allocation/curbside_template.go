package allocation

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

// CurbsideTemplateStatus where a curbside template is in its life cycle.
type CurbsideTemplateStatus string

const (
	CurbsideTemplateStatusRequested CurbsideTemplateStatus = "requested"
	CurbsideTemplateStatusGranted   CurbsideTemplateStatus = "granted"
	CurbsideTemplateStatusRevoked   CurbsideTemplateStatus = "revoked"
	CurbsideTemplateStatusExpired   CurbsideTemplateStatus = "expired"
)

// CurbsideTemplate is the record of a curbside template and its current status.
type CurbsideTemplate struct {
	Code       string
	Label      string
	BasketSize int
	Priority   int
	Brand      string
	ListPrice  float64
	WindowDays int
	Status     CurbsideTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideTemplate) IsTerminal() bool {
	switch c.Status {
	case CurbsideTemplateStatusExpired:
		return true
	}
	return false
}

func (c *CurbsideTemplate) CanMoveTo(next CurbsideTemplateStatus) bool {
	switch c.Status {
	case CurbsideTemplateStatusRequested:
		switch next {
		case CurbsideTemplateStatusExpired:
			return true
		}
		return false
	case CurbsideTemplateStatusGranted:
		return next == CurbsideTemplateStatusExpired
	case CurbsideTemplateStatusRevoked:
		switch next {
		case CurbsideTemplateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideTemplate) MoveTo(next CurbsideTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "curbside template", c.Code)
}

func (c *CurbsideTemplate) EffectiveLoad() float64 {
	return math.Round((float64(c.Priority)-float64(c.BasketSize))*100) / 100
}

func (c *CurbsideTemplate) Copy() *CurbsideTemplate {
	return &CurbsideTemplate{
		Code:       c.Code,
		Label:      c.Label,
		BasketSize: c.BasketSize,
		Priority:   c.Priority,
		Brand:      c.Brand,
		ListPrice:  c.ListPrice,
		WindowDays: c.WindowDays,
		Status:     c.Status,
	}
}

func (c *CurbsideTemplate) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideTemplate starts a curbside template in status requested.
func NewCurbsideTemplate(code string, label string) *CurbsideTemplate {
	return &CurbsideTemplate{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Priority:   0,
		Brand:      "",
		ListPrice:  0.0,
		WindowDays: 0,
		Status:     CurbsideTemplateStatusRequested,
	}
}

// CurbsideTemplateRule is a rule a curbside template must pass. Check returns its problems, or none.
type CurbsideTemplateRule interface {
	Check(item *CurbsideTemplate) []string
}

type CurbsideTemplateBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CurbsideTemplateRule = (*CurbsideTemplateBasketSizeRangeRule)(nil)

func (c *CurbsideTemplateBasketSizeRangeRule) Check(item *CurbsideTemplate) []string {
	value := item.BasketSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideTemplatePriorityRangeRule struct {
	Min int
	Max int
}

var _ CurbsideTemplateRule = (*CurbsideTemplatePriorityRangeRule)(nil)

func (c *CurbsideTemplatePriorityRangeRule) Check(item *CurbsideTemplate) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideTemplateCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideTemplateRule = (*CurbsideTemplateCodeLengthRule)(nil)

func (c *CurbsideTemplateCodeLengthRule) Check(item *CurbsideTemplate) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideTemplateRequiredCodeRule struct {
	Message string
}

var _ CurbsideTemplateRule = (*CurbsideTemplateRequiredCodeRule)(nil)

func (c *CurbsideTemplateRequiredCodeRule) Check(item *CurbsideTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideTemplateValidator runs every rule of a curbside template.
type CurbsideTemplateValidator struct {
	Rules []CurbsideTemplateRule
}

func (c *CurbsideTemplateValidator) Validate(item *CurbsideTemplate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CurbsideTemplateValidator) RequireValid(item *CurbsideTemplate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideTemplateValidator) ValidateAll(items []*CurbsideTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideTemplateValidator() *CurbsideTemplateValidator {
	return &CurbsideTemplateValidator{
		Rules: []CurbsideTemplateRule{
			&CurbsideTemplateBasketSizeRangeRule{Min: 120, Max: 255},
			&CurbsideTemplatePriorityRangeRule{Min: 120, Max: 255},
			&CurbsideTemplateCodeLengthRule{MaxLength: 80},
			&CurbsideTemplateRequiredCodeRule{Message: "curbside template needs a value"},
		},
	}
}

// CurbsideTemplateStore keeps curbside templates by code.
type CurbsideTemplateStore interface {
	Find(code string) (*CurbsideTemplate, bool)
	Save(item *CurbsideTemplate)
	Remove(code string) bool
	List() []*CurbsideTemplate
}

// MemoryCurbsideTemplateStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideTemplateStore struct {
	Items map[string]*CurbsideTemplate
	Order []string
}

var _ CurbsideTemplateStore = (*MemoryCurbsideTemplateStore)(nil)

func (m *MemoryCurbsideTemplateStore) Find(code string) (*CurbsideTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideTemplateStore) Save(item *CurbsideTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideTemplateStore) Remove(code string) bool {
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

func (m *MemoryCurbsideTemplateStore) List() []*CurbsideTemplate {
	out := []*CurbsideTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideTemplateStore() CurbsideTemplateStore {
	return &MemoryCurbsideTemplateStore{Items: map[string]*CurbsideTemplate{}, Order: []string{}}
}

// CachedCurbsideTemplateStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideTemplateStore struct {
	Inner  CurbsideTemplateStore
	Cache  *cache.TTLCache[*CurbsideTemplate]
	Hits   int
	Misses int
}

var _ CurbsideTemplateStore = (*CachedCurbsideTemplateStore)(nil)

func (c *CachedCurbsideTemplateStore) Find(code string) (*CurbsideTemplate, bool) {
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

func (c *CachedCurbsideTemplateStore) Save(item *CurbsideTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideTemplateStore) List() []*CurbsideTemplate {
	return c.Inner.List()
}

func NewCachedCurbsideTemplateStore(inner CurbsideTemplateStore, ttl int, clockValue clock.Clock) CurbsideTemplateStore {
	return &CachedCurbsideTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideTemplateQuery selects curbside templates. Empty fields match all.
type CurbsideTemplateQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *CurbsideTemplateQuery) Matches(item *CurbsideTemplate) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideTemplateQuery) Apply(items []*CurbsideTemplate) []*CurbsideTemplate {
	matched := collections.Filter(items, func(candidate *CurbsideTemplate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideTemplates(store CurbsideTemplateStore, query *CurbsideTemplateQuery) []*CurbsideTemplate {
	return query.Apply(store.List())
}

// CurbsideTemplateView how screens and exports show a curbside template.
type CurbsideTemplateView struct {
	CodeText    string
	Label       string
	BasketSize  string
	Priority    string
	Brand       string
	ListPrice   string
	WindowDays  string
	StatusLabel string
}

func ToCurbsideTemplateView(item *CurbsideTemplate) *CurbsideTemplateView {
	return &CurbsideTemplateView{
		CodeText:    item.Code,
		Label:       item.Label,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Priority:    strconv.Itoa(item.Priority),
		Brand:       item.Brand,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideTemplateViews(items []*CurbsideTemplate) []*CurbsideTemplateView {
	views := []*CurbsideTemplateView{}
	for _, item := range items {
		views = append(views, ToCurbsideTemplateView(item))
	}
	return views
}

func SumCurbsideTemplateView(view *CurbsideTemplateView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedPriority) + parsedListPrice, nil
}

// CurbsideTemplateReport totals of curbside templates by label.
type CurbsideTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideTemplateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideTemplateReport(title string, items []*CurbsideTemplate, clockValue clock.Clock) *CurbsideTemplateReport {
	groups := collections.GroupBy(items, func(entry *CurbsideTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CurbsideTemplate) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CurbsideTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CurbsideTemplateWorkflow moves curbside templates through their life cycle and keeps a journal of what it
// did.
type CurbsideTemplateWorkflow struct {
	Store     CurbsideTemplateStore
	Validator *CurbsideTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideTemplateWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideTemplateWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside template %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideTemplateStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CurbsideTemplateWorkflow) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside template %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideTemplateStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CurbsideTemplateWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideTemplateWorkflow(store CurbsideTemplateStore, clockValue clock.Clock) *CurbsideTemplateWorkflow {
	return &CurbsideTemplateWorkflow{
		Store:     store,
		Validator: DefaultCurbsideTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeCurbsideTemplate runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideTemplate() int {
	policy := retry.DefaultPolicy("curbside-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CurbsideTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
