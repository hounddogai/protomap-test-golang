package estimate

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

// CappedAttributionBatchStatus where a capped attribution batch is in its life cycle.
type CappedAttributionBatchStatus string

const (
	CappedAttributionBatchStatusRequested CappedAttributionBatchStatus = "requested"
	CappedAttributionBatchStatusGranted   CappedAttributionBatchStatus = "granted"
	CappedAttributionBatchStatusRevoked   CappedAttributionBatchStatus = "revoked"
	CappedAttributionBatchStatusExpired   CappedAttributionBatchStatus = "expired"
)

// CappedAttributionBatch is one capped attribution batch, with what the planners need to act on it.
type CappedAttributionBatch struct {
	Code       string
	Name       string
	Priority   int
	Attempts   int
	Version    int
	Unit       string
	WindowDays int
	Channel    string
	MarginRate float64
	Status     CappedAttributionBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAttributionBatch) IsTerminal() bool {
	switch c.Status {
	case CappedAttributionBatchStatusExpired:
		return true
	}
	return false
}

func (c *CappedAttributionBatch) CanMoveTo(next CappedAttributionBatchStatus) bool {
	switch c.Status {
	case CappedAttributionBatchStatusRequested:
		return next == CappedAttributionBatchStatusExpired
	case CappedAttributionBatchStatusGranted:
		switch next {
		case CappedAttributionBatchStatusRevoked, CappedAttributionBatchStatusExpired:
			return true
		}
		return false
	case CappedAttributionBatchStatusRevoked:
		switch next {
		case CappedAttributionBatchStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedAttributionBatch) MoveTo(next CappedAttributionBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped attribution batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CappedAttributionBatch) Label() string {
	return fmt.Sprintf("%v %v", "capped attribution batch", c.Code)
}

func (c *CappedAttributionBatch) ProjectedValue() float64 {
	return math.Round(float64(c.Priority)*float64(c.Attempts)*100) / 100
}

func (c *CappedAttributionBatch) Copy() *CappedAttributionBatch {
	return &CappedAttributionBatch{
		Code:       c.Code,
		Name:       c.Name,
		Priority:   c.Priority,
		Attempts:   c.Attempts,
		Version:    c.Version,
		Unit:       c.Unit,
		WindowDays: c.WindowDays,
		Channel:    c.Channel,
		MarginRate: c.MarginRate,
		Status:     c.Status,
	}
}

func (c *CappedAttributionBatch) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedAttributionBatch starts a capped attribution batch in status requested.
func NewCappedAttributionBatch(code string, name string) *CappedAttributionBatch {
	return &CappedAttributionBatch{
		Code:       code,
		Name:       name,
		Priority:   0,
		Attempts:   0,
		Version:    0,
		Unit:       "",
		WindowDays: 0,
		Channel:    "",
		MarginRate: 0.0,
		Status:     CappedAttributionBatchStatusRequested,
	}
}

// CappedAttributionBatchRule is a rule a capped attribution batch must pass. Check returns its problems, or
// none.
type CappedAttributionBatchRule interface {
	Check(item *CappedAttributionBatch) []string
}

type CappedAttributionBatchAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CappedAttributionBatchRule = (*CappedAttributionBatchAttemptsRangeRule)(nil)

func (c *CappedAttributionBatchAttemptsRangeRule) Check(item *CappedAttributionBatch) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedAttributionBatchRequiredNameRule struct {
	Message string
}

var _ CappedAttributionBatchRule = (*CappedAttributionBatchRequiredNameRule)(nil)

func (c *CappedAttributionBatchRequiredNameRule) Check(item *CappedAttributionBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedAttributionBatchWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedAttributionBatchRule = (*CappedAttributionBatchWindowDaysRangeRule)(nil)

func (c *CappedAttributionBatchWindowDaysRangeRule) Check(item *CappedAttributionBatch) []string {
	value := item.WindowDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedAttributionBatchRequiredUnitRule struct {
	Message string
}

var _ CappedAttributionBatchRule = (*CappedAttributionBatchRequiredUnitRule)(nil)

func (c *CappedAttributionBatchRequiredUnitRule) Check(item *CappedAttributionBatch) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedAttributionBatchValidator runs every rule of a capped attribution batch.
type CappedAttributionBatchValidator struct {
	Rules []CappedAttributionBatchRule
}

func (c *CappedAttributionBatchValidator) Validate(item *CappedAttributionBatch) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedAttributionBatchValidator) RequireValid(item *CappedAttributionBatch) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAttributionBatchValidator) ValidateAll(items []*CappedAttributionBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAttributionBatchValidator() *CappedAttributionBatchValidator {
	return &CappedAttributionBatchValidator{
		Rules: []CappedAttributionBatchRule{
			&CappedAttributionBatchAttemptsRangeRule{Min: 16, Max: 86400},
			&CappedAttributionBatchRequiredNameRule{Message: "capped attribution batch needs this field"},
			&CappedAttributionBatchWindowDaysRangeRule{Min: 3600, Max: 86400},
			&CappedAttributionBatchRequiredUnitRule{Message: "capped attribution batch needs this field"},
		},
	}
}

// CappedAttributionBatchStore keeps capped attribution batches by code.
type CappedAttributionBatchStore interface {
	Find(code string) (*CappedAttributionBatch, bool)
	Save(item *CappedAttributionBatch)
	Remove(code string) bool
	List() []*CappedAttributionBatch
}

// MemoryCappedAttributionBatchStore keeps records in memory, in the order they were first saved.
type MemoryCappedAttributionBatchStore struct {
	Items map[string]*CappedAttributionBatch
	Order []string
}

var _ CappedAttributionBatchStore = (*MemoryCappedAttributionBatchStore)(nil)

func (m *MemoryCappedAttributionBatchStore) Find(code string) (*CappedAttributionBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedAttributionBatchStore) Save(item *CappedAttributionBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedAttributionBatchStore) Remove(code string) bool {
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

func (m *MemoryCappedAttributionBatchStore) List() []*CappedAttributionBatch {
	out := []*CappedAttributionBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedAttributionBatchStore() CappedAttributionBatchStore {
	return &MemoryCappedAttributionBatchStore{Items: map[string]*CappedAttributionBatch{}, Order: []string{}}
}

// CachedCappedAttributionBatchStore serves reads from a short-lived cache in front of another store.
type CachedCappedAttributionBatchStore struct {
	Inner  CappedAttributionBatchStore
	Cache  *cache.TTLCache[*CappedAttributionBatch]
	Hits   int
	Misses int
}

var _ CappedAttributionBatchStore = (*CachedCappedAttributionBatchStore)(nil)

func (c *CachedCappedAttributionBatchStore) Find(code string) (*CappedAttributionBatch, bool) {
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

func (c *CachedCappedAttributionBatchStore) Save(item *CappedAttributionBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedAttributionBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedAttributionBatchStore) List() []*CappedAttributionBatch {
	return c.Inner.List()
}

func NewCachedCappedAttributionBatchStore(inner CappedAttributionBatchStore, ttl int, clockValue clock.Clock) CappedAttributionBatchStore {
	return &CachedCappedAttributionBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedAttributionBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedAttributionBatchQuery selects capped attribution batches. Empty fields match all.
type CappedAttributionBatchQuery struct {
	Unit        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (c *CappedAttributionBatchQuery) Matches(item *CappedAttributionBatch) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Attempts < c.MinAttempts {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedAttributionBatchQuery) Apply(items []*CappedAttributionBatch) []*CappedAttributionBatch {
	matched := collections.Filter(items, func(candidate *CappedAttributionBatch) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedAttributionBatches(store CappedAttributionBatchStore, query *CappedAttributionBatchQuery) []*CappedAttributionBatch {
	return query.Apply(store.List())
}

// CappedAttributionBatchView how screens and exports show a capped attribution batch.
type CappedAttributionBatchView struct {
	CodeText       string
	Name           string
	Priority       string
	Attempts       string
	VersionText    string
	Unit           string
	WindowDaysText string
	Channel        string
	MarginRate     string
	StatusLabel    string
}

func ToCappedAttributionBatchView(item *CappedAttributionBatch) *CappedAttributionBatchView {
	return &CappedAttributionBatchView{
		CodeText:       item.Code,
		Name:           item.Name,
		Priority:       strconv.Itoa(item.Priority),
		Attempts:       strconv.Itoa(item.Attempts),
		VersionText:    strconv.Itoa(item.Version),
		Unit:           item.Unit,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Channel:        item.Channel,
		MarginRate:     strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCappedAttributionBatchViews(items []*CappedAttributionBatch) []*CappedAttributionBatchView {
	views := []*CappedAttributionBatchView{}
	for _, item := range items {
		views = append(views, ToCappedAttributionBatchView(item))
	}
	return views
}

func SumCappedAttributionBatchView(view *CappedAttributionBatchView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedPriority) + float64(parsedAttempts) + float64(parsedVersion), nil
}

// CappedAttributionBatchReport totals of capped attribution batches by unit.
type CappedAttributionBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedAttributionBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedAttributionBatchReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCappedAttributionBatchReport(title string, items []*CappedAttributionBatch, clockValue clock.Clock) *CappedAttributionBatchReport {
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
	return &CappedAttributionBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedAttributionBatchDesk moves capped attribution batches through their life cycle and keeps a journal of
// what it did.
type CappedAttributionBatchDesk struct {
	Store     CappedAttributionBatchStore
	Validator *CappedAttributionBatchValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedAttributionBatchDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedAttributionBatchDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped attribution batch %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedAttributionBatchStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CappedAttributionBatchDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped attribution batch %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedAttributionBatchStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CappedAttributionBatchDesk) Scan(cutoff int) int {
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

func NewCappedAttributionBatchDesk(store CappedAttributionBatchStore, clockValue clock.Clock) *CappedAttributionBatchDesk {
	return &CappedAttributionBatchDesk{
		Store:     store,
		Validator: DefaultCappedAttributionBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// CappedAttributionBatchBudgetFit counts how many amounts fit in a budget of 91770.0, in order.
func CappedAttributionBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91770.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedAttributionBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedAttributionBatch names the band a capped attribution batch score falls in.
func ClassifyCappedAttributionBatch(score float64) string {
	if score < 2.3 {
		return "high"
	}
	if score < 53.7 {
		return "elevated"
	}
	if score < 69.4 {
		return "watch"
	}
	return "ok"
}
