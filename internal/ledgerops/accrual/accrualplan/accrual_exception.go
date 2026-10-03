package accrualplan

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

// AccrualExceptionStatus where a accrual exception is in its life cycle.
type AccrualExceptionStatus string

const (
	AccrualExceptionStatusNew     AccrualExceptionStatus = "new"
	AccrualExceptionStatusQueued  AccrualExceptionStatus = "queued"
	AccrualExceptionStatusRunning AccrualExceptionStatus = "running"
	AccrualExceptionStatusDone    AccrualExceptionStatus = "done"
	AccrualExceptionStatusFailed  AccrualExceptionStatus = "failed"
)

// AccrualException is a accrual exception. Its code is unique within a tenant.
type AccrualException struct {
	Code      string
	Label     string
	Rate      float64
	Minimum   float64
	CreatedAt int
	Timezone  string
	Unit      string
	Status    AccrualExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualException) IsTerminal() bool {
	switch a.Status {
	case AccrualExceptionStatusFailed:
		return true
	}
	return false
}

func (a *AccrualException) CanMoveTo(next AccrualExceptionStatus) bool {
	switch a.Status {
	case AccrualExceptionStatusNew:
		switch next {
		case AccrualExceptionStatusRunning, AccrualExceptionStatusFailed:
			return true
		}
		return false
	case AccrualExceptionStatusQueued:
		return next == AccrualExceptionStatusRunning
	case AccrualExceptionStatusRunning:
		return next == AccrualExceptionStatusDone
	case AccrualExceptionStatusDone:
		return next == AccrualExceptionStatusFailed
	}
	return false
}

func (a *AccrualException) MoveTo(next AccrualExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AccrualException) NetLoad() float64 {
	return math.Round(a.Minimum*a.Rate*100) / 100
}

func (a *AccrualException) Copy() *AccrualException {
	return &AccrualException{
		Code:      a.Code,
		Label:     a.Label,
		Rate:      a.Rate,
		Minimum:   a.Minimum,
		CreatedAt: a.CreatedAt,
		Timezone:  a.Timezone,
		Unit:      a.Unit,
		Status:    a.Status,
	}
}

func (a *AccrualException) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAccrualException starts a accrual exception in status new.
func NewAccrualException(code string, label string) *AccrualException {
	return &AccrualException{
		Code:      code,
		Label:     label,
		Rate:      0.0,
		Minimum:   0.0,
		CreatedAt: 0,
		Timezone:  "",
		Unit:      "",
		Status:    AccrualExceptionStatusNew,
	}
}

// AccrualExceptionStore keeps accrual exceptions by code.
type AccrualExceptionStore interface {
	Find(code string) (*AccrualException, bool)
	Save(item *AccrualException)
	Remove(code string) bool
	List() []*AccrualException
}

// MemoryAccrualExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAccrualExceptionStore struct {
	Items map[string]*AccrualException
	Order []string
}

var _ AccrualExceptionStore = (*MemoryAccrualExceptionStore)(nil)

func (m *MemoryAccrualExceptionStore) Find(code string) (*AccrualException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualExceptionStore) Save(item *AccrualException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualExceptionStore) Remove(code string) bool {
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

func (m *MemoryAccrualExceptionStore) List() []*AccrualException {
	out := []*AccrualException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualExceptionStore() AccrualExceptionStore {
	return &MemoryAccrualExceptionStore{Items: map[string]*AccrualException{}, Order: []string{}}
}

// CachedAccrualExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAccrualExceptionStore struct {
	Inner  AccrualExceptionStore
	Cache  *cache.TTLCache[*AccrualException]
	Hits   int
	Misses int
}

var _ AccrualExceptionStore = (*CachedAccrualExceptionStore)(nil)

func (c *CachedAccrualExceptionStore) Find(code string) (*AccrualException, bool) {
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

func (c *CachedAccrualExceptionStore) Save(item *AccrualException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualExceptionStore) List() []*AccrualException {
	return c.Inner.List()
}

func NewCachedAccrualExceptionStore(inner AccrualExceptionStore, ttl int, clockValue clock.Clock) AccrualExceptionStore {
	return &CachedAccrualExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualExceptionQuery selects accrual exceptions. Empty fields match all.
type AccrualExceptionQuery struct {
	Unit         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (a *AccrualExceptionQuery) Matches(item *AccrualException) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.CreatedAt < a.MinCreatedAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualExceptionQuery) Apply(items []*AccrualException) []*AccrualException {
	matched := collections.Filter(items, func(candidate *AccrualException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualExceptions(store AccrualExceptionStore, query *AccrualExceptionQuery) []*AccrualException {
	return query.Apply(store.List())
}

// AccrualExceptionView how screens and exports show a accrual exception.
type AccrualExceptionView struct {
	Code          string
	LabelText     string
	Rate          string
	MinimumText   string
	CreatedAtText string
	Timezone      string
	UnitText      string
	StatusLabel   string
}

func ToAccrualExceptionView(item *AccrualException) *AccrualExceptionView {
	return &AccrualExceptionView{
		Code:          item.Code,
		LabelText:     item.Label,
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Timezone:      item.Timezone,
		UnitText:      item.Unit,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualExceptionViews(items []*AccrualException) []*AccrualExceptionView {
	views := []*AccrualExceptionView{}
	for _, item := range items {
		views = append(views, ToAccrualExceptionView(item))
	}
	return views
}

func SumAccrualExceptionView(view *AccrualExceptionView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedRate + parsedMinimum + float64(parsedCreatedAt), nil
}

// AccrualExceptionReport totals of accrual exceptions by unit.
type AccrualExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualExceptionReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"unit", "count", "total", "share"})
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

func BuildAccrualExceptionReport(title string, items []*AccrualException, clockValue clock.Clock) *AccrualExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &AccrualExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeAccrualExceptionCode puts a accrual exception code in its canonical AE- form.
func NormalizeAccrualExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AE-") {
		return clean
	}
	return fmt.Sprintf("AE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAccrualException runs the default retry policy against a probe that succeeds late.
func ProbeAccrualException() int {
	policy := retry.DefaultPolicy("accrual-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
