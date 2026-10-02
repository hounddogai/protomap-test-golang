package assignment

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

// TaskExceptionStatus where a task exception is in its life cycle.
type TaskExceptionStatus string

const (
	TaskExceptionStatusProposed  TaskExceptionStatus = "proposed"
	TaskExceptionStatusApproved  TaskExceptionStatus = "approved"
	TaskExceptionStatusRejected  TaskExceptionStatus = "rejected"
	TaskExceptionStatusWithdrawn TaskExceptionStatus = "withdrawn"
)

// TaskException is the record of a task exception and its current status.
type TaskException struct {
	Code      string
	Name      string
	StartsAt  int
	Pinned    bool
	EndsAt    int
	Checksum  string
	Phone     string
	Currency  string
	BatchSize int
	Threshold float64
	Status    TaskExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (te *TaskException) IsTerminal() bool {
	switch te.Status {
	case TaskExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (te *TaskException) CanMoveTo(next TaskExceptionStatus) bool {
	switch te.Status {
	case TaskExceptionStatusProposed:
		switch next {
		case TaskExceptionStatusApproved, TaskExceptionStatusWithdrawn:
			return true
		}
		return false
	case TaskExceptionStatusApproved:
		return next == TaskExceptionStatusRejected || next == TaskExceptionStatusWithdrawn
	case TaskExceptionStatusRejected:
		return next == TaskExceptionStatusWithdrawn
	}
	return false
}

func (te *TaskException) MoveTo(next TaskExceptionStatus) error {
	if !te.CanMoveTo(next) {
		return fmt.Errorf("task exception %v cannot move from %v to %v", te.Code, te.Status, next)
	}
	te.Status = next
	te.StartsAt = int(time.Now().Unix())
	return nil
}

func (te *TaskException) Label() string {
	return fmt.Sprintf("%v [%v]", te.Code, te.Name)
}

func (te *TaskException) WeightedLoad() float64 {
	return math.Round(float64(te.StartsAt)*float64(te.BatchSize)*100) / 100
}

func (te *TaskException) Copy() *TaskException {
	return &TaskException{
		Code:      te.Code,
		Name:      te.Name,
		StartsAt:  te.StartsAt,
		Pinned:    te.Pinned,
		EndsAt:    te.EndsAt,
		Checksum:  te.Checksum,
		Phone:     te.Phone,
		Currency:  te.Currency,
		BatchSize: te.BatchSize,
		Threshold: te.Threshold,
		Status:    te.Status,
	}
}

func (te *TaskException) GroupKey() string {
	return text.Normalize(te.Name)
}

// NewTaskException starts a task exception in status proposed.
func NewTaskException(code string, name string) *TaskException {
	return &TaskException{
		Code:      code,
		Name:      name,
		StartsAt:  0,
		Pinned:    false,
		EndsAt:    0,
		Checksum:  "",
		Phone:     "",
		Currency:  "",
		BatchSize: 0,
		Threshold: 0.0,
		Status:    TaskExceptionStatusProposed,
	}
}

// TaskExceptionStore keeps task exceptions by code.
type TaskExceptionStore interface {
	Find(code string) (*TaskException, bool)
	Save(item *TaskException)
	Remove(code string) bool
	List() []*TaskException
}

// MemoryTaskExceptionStore keeps records in memory, in the order they were first saved.
type MemoryTaskExceptionStore struct {
	Items map[string]*TaskException
	Order []string
}

var _ TaskExceptionStore = (*MemoryTaskExceptionStore)(nil)

func (m *MemoryTaskExceptionStore) Find(code string) (*TaskException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskExceptionStore) Save(item *TaskException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskExceptionStore) Remove(code string) bool {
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

func (m *MemoryTaskExceptionStore) List() []*TaskException {
	out := []*TaskException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskExceptionStore() TaskExceptionStore {
	return &MemoryTaskExceptionStore{Items: map[string]*TaskException{}, Order: []string{}}
}

// CachedTaskExceptionStore serves reads from a short-lived cache in front of another store.
type CachedTaskExceptionStore struct {
	Inner  TaskExceptionStore
	Cache  *cache.TTLCache[*TaskException]
	Hits   int
	Misses int
}

var _ TaskExceptionStore = (*CachedTaskExceptionStore)(nil)

func (c *CachedTaskExceptionStore) Find(code string) (*TaskException, bool) {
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

func (c *CachedTaskExceptionStore) Save(item *TaskException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskExceptionStore) List() []*TaskException {
	return c.Inner.List()
}

func NewCachedTaskExceptionStore(inner TaskExceptionStore, ttl int, clockValue clock.Clock) TaskExceptionStore {
	return &CachedTaskExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskExceptionQuery selects task exceptions. Empty fields match all.
type TaskExceptionQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (teq *TaskExceptionQuery) Matches(item *TaskException) bool {
	if teq.Name != "" && text.Normalize(item.Name) != text.Normalize(teq.Name) {
		return false
	}
	if item.EndsAt < teq.MinEndsAt {
		return false
	}
	if len(teq.Statuses) > 0 && !slices.Contains(teq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (teq *TaskExceptionQuery) Apply(items []*TaskException) []*TaskException {
	matched := collections.Filter(items, func(candidate *TaskException) bool { return teq.Matches(candidate) })
	if teq.Limit > 0 && len(matched) > teq.Limit {
		return collections.Take(matched, teq.Limit)
	}
	return matched
}

func FindTaskExceptions(store TaskExceptionStore, query *TaskExceptionQuery) []*TaskException {
	return query.Apply(store.List())
}

// TaskExceptionView how screens and exports show a task exception.
type TaskExceptionView struct {
	Code         string
	NameText     string
	StartsAtText string
	PinnedText   string
	EndsAt       string
	Checksum     string
	PhoneText    string
	Currency     string
	BatchSize    string
	Threshold    string
	StatusLabel  string
}

func ToTaskExceptionView(item *TaskException) *TaskExceptionView {
	return &TaskExceptionView{
		Code:         item.Code,
		NameText:     item.Name,
		StartsAtText: strconv.Itoa(item.StartsAt),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Checksum:     item.Checksum,
		PhoneText:    item.Phone,
		Currency:     text.Truncate(item.Currency, 80),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskExceptionViews(items []*TaskException) []*TaskExceptionView {
	views := []*TaskExceptionView{}
	for _, item := range items {
		views = append(views, ToTaskExceptionView(item))
	}
	return views
}

func SumTaskExceptionView(view *TaskExceptionView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedEndsAt) + float64(parsedBatchSize), nil
}

// TaskExceptionReport totals of task exceptions by name.
type TaskExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ter *TaskExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ter.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ter.Totals[key] })
	return collections.Take(ranked, count)
}

func (ter *TaskExceptionReport) Render() string {
	tableValue := table.NewTable(ter.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ter.Totals)) {
		total := ter.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ter.Totals)) {
		total := ter.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ter.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskExceptionReport(title string, items []*TaskException, clockValue clock.Clock) *TaskExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &TaskExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeTaskExceptionCode puts a task exception code in its canonical TE- form.
func NormalizeTaskExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TE-") {
		return clean
	}
	return fmt.Sprintf("TE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TaskExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// TaskExceptionBudgetFit counts how many amounts fit in a budget of 1249.0, in order.
func TaskExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1249.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TaskExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
