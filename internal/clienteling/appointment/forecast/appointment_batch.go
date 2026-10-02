package forecast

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

// AppointmentBatchStatus where a appointment batch is in its life cycle.
type AppointmentBatchStatus string

const (
	AppointmentBatchStatusCreated   AppointmentBatchStatus = "created"
	AppointmentBatchStatusValidated AppointmentBatchStatus = "validated"
	AppointmentBatchStatusPublished AppointmentBatchStatus = "published"
	AppointmentBatchStatusRetired   AppointmentBatchStatus = "retired"
)

// AppointmentBatch is one appointment batch, with what the planners need to act on it.
type AppointmentBatch struct {
	Code      string
	Name      string
	Source    string
	Threshold float64
	Notes     string
	Amount    float64
	BatchSize int
	Status    AppointmentBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentBatch) IsTerminal() bool {
	switch a.Status {
	case AppointmentBatchStatusRetired:
		return true
	}
	return false
}

func (a *AppointmentBatch) CanMoveTo(next AppointmentBatchStatus) bool {
	switch a.Status {
	case AppointmentBatchStatusCreated:
		return next == AppointmentBatchStatusValidated || next == AppointmentBatchStatusRetired
	case AppointmentBatchStatusValidated:
		switch next {
		case AppointmentBatchStatusRetired:
			return true
		}
		return false
	case AppointmentBatchStatusPublished:
		switch next {
		case AppointmentBatchStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentBatch) MoveTo(next AppointmentBatchStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment batch %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentBatch) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AppointmentBatch) AdjustedValue() float64 {
	return math.Round(a.Threshold*float64(a.BatchSize)*100) / 100
}

func (a *AppointmentBatch) Copy() *AppointmentBatch {
	return &AppointmentBatch{
		Code:      a.Code,
		Name:      a.Name,
		Source:    a.Source,
		Threshold: a.Threshold,
		Notes:     a.Notes,
		Amount:    a.Amount,
		BatchSize: a.BatchSize,
		Status:    a.Status,
	}
}

func (a *AppointmentBatch) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAppointmentBatch starts a appointment batch in status created.
func NewAppointmentBatch(code string, name string) *AppointmentBatch {
	return &AppointmentBatch{
		Code:      code,
		Name:      name,
		Source:    "",
		Threshold: 0.0,
		Notes:     "",
		Amount:    0.0,
		BatchSize: 0,
		Status:    AppointmentBatchStatusCreated,
	}
}

// AppointmentBatchRule is a rule a appointment batch must pass. Check returns its problems, or none.
type AppointmentBatchRule interface {
	Check(item *AppointmentBatch) []string
}

type AppointmentBatchRequiredSourceRule struct {
	Message string
}

var _ AppointmentBatchRule = (*AppointmentBatchRequiredSourceRule)(nil)

func (a *AppointmentBatchRequiredSourceRule) Check(item *AppointmentBatch) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentBatchCodePrefixRule struct {
	Prefix string
}

var _ AppointmentBatchRule = (*AppointmentBatchCodePrefixRule)(nil)

func (a *AppointmentBatchCodePrefixRule) Check(item *AppointmentBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentBatchThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentBatchRule = (*AppointmentBatchThresholdRangeRule)(nil)

func (a *AppointmentBatchThresholdRangeRule) Check(item *AppointmentBatch) []string {
	value := item.Threshold
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentBatchValidator runs every rule of a appointment batch.
type AppointmentBatchValidator struct {
	Rules []AppointmentBatchRule
}

func (a *AppointmentBatchValidator) Validate(item *AppointmentBatch) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentBatchValidator) RequireValid(item *AppointmentBatch) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentBatchValidator) ValidateAll(items []*AppointmentBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentBatchValidator() *AppointmentBatchValidator {
	return &AppointmentBatchValidator{
		Rules: []AppointmentBatchRule{
			&AppointmentBatchRequiredSourceRule{Message: "appointment batch needs a value"},
			&AppointmentBatchCodePrefixRule{Prefix: "X"},
			&AppointmentBatchThresholdRangeRule{Min: 5.9, Max: 3438.8},
		},
	}
}

// AppointmentBatchStore keeps appointment batches by code.
type AppointmentBatchStore interface {
	Find(code string) (*AppointmentBatch, bool)
	Save(item *AppointmentBatch)
	Remove(code string) bool
	List() []*AppointmentBatch
}

// MemoryAppointmentBatchStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentBatchStore struct {
	Items map[string]*AppointmentBatch
	Order []string
}

var _ AppointmentBatchStore = (*MemoryAppointmentBatchStore)(nil)

func (m *MemoryAppointmentBatchStore) Find(code string) (*AppointmentBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentBatchStore) Save(item *AppointmentBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentBatchStore) Remove(code string) bool {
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

func (m *MemoryAppointmentBatchStore) List() []*AppointmentBatch {
	out := []*AppointmentBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentBatchStore() AppointmentBatchStore {
	return &MemoryAppointmentBatchStore{Items: map[string]*AppointmentBatch{}, Order: []string{}}
}

// CachedAppointmentBatchStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentBatchStore struct {
	Inner  AppointmentBatchStore
	Cache  *cache.TTLCache[*AppointmentBatch]
	Hits   int
	Misses int
}

var _ AppointmentBatchStore = (*CachedAppointmentBatchStore)(nil)

func (c *CachedAppointmentBatchStore) Find(code string) (*AppointmentBatch, bool) {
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

func (c *CachedAppointmentBatchStore) Save(item *AppointmentBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentBatchStore) List() []*AppointmentBatch {
	return c.Inner.List()
}

func NewCachedAppointmentBatchStore(inner AppointmentBatchStore, ttl int, clockValue clock.Clock) AppointmentBatchStore {
	return &CachedAppointmentBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentBatchQuery selects appointment batches. Empty fields match all.
type AppointmentBatchQuery struct {
	Source    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AppointmentBatchQuery) Matches(item *AppointmentBatch) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentBatchQuery) Apply(items []*AppointmentBatch) []*AppointmentBatch {
	matched := collections.Filter(items, func(candidate *AppointmentBatch) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentBatches(store AppointmentBatchStore, query *AppointmentBatchQuery) []*AppointmentBatch {
	return query.Apply(store.List())
}

// AppointmentBatchReport totals of appointment batches by source.
type AppointmentBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentBatchReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"source", "count", "total", "share"})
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

func BuildAppointmentBatchReport(title string, items []*AppointmentBatch, clockValue clock.Clock) *AppointmentBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &AppointmentBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AppointmentBatchBudgetFit counts how many amounts fit in a budget of 99635.0, in order.
func AppointmentBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99635.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeAppointmentBatch runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentBatch() int {
	policy := retry.DefaultPolicy("appointment-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AppointmentBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyAppointmentBatch names the band a appointment batch score falls in.
func ClassifyAppointmentBatch(score float64) string {
	if score < 4.5 {
		return "minimal"
	}
	if score < 70.4 {
		return "elevated"
	}
	if score < 85.4 {
		return "ok"
	}
	return "high"
}
