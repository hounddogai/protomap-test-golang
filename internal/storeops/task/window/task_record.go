package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskRecordStatus where a task record is in its life cycle.
type TaskRecordStatus string

const (
	TaskRecordStatusIdle     TaskRecordStatus = "idle"
	TaskRecordStatusWarming  TaskRecordStatus = "warming"
	TaskRecordStatusReady    TaskRecordStatus = "ready"
	TaskRecordStatusDraining TaskRecordStatus = "draining"
	TaskRecordStatusStopped  TaskRecordStatus = "stopped"
)

// TaskRecord is a task record as the task team keeps it.
type TaskRecord struct {
	Code         string
	Title        string
	Discount     float64
	Ratio        float64
	Minimum      float64
	Retries      int
	DiscountRate float64
	Margin       float64
	Budget       float64
	Ceiling      float64
	Sequence     int
	Status       TaskRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TaskRecord) IsTerminal() bool {
	switch tr.Status {
	case TaskRecordStatusStopped:
		return true
	}
	return false
}

func (tr *TaskRecord) CanMoveTo(next TaskRecordStatus) bool {
	switch tr.Status {
	case TaskRecordStatusIdle:
		switch next {
		case TaskRecordStatusReady:
			return true
		}
		return false
	case TaskRecordStatusWarming:
		return next == TaskRecordStatusStopped
	case TaskRecordStatusReady:
		return next == TaskRecordStatusDraining
	case TaskRecordStatusDraining:
		switch next {
		case TaskRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (tr *TaskRecord) MoveTo(next TaskRecordStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("task record %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	return nil
}

func (tr *TaskRecord) Label() string {
	return fmt.Sprintf("%v %v", "task record", tr.Code)
}

func (tr *TaskRecord) NetLoad() float64 {
	return math.Round(tr.Ratio*tr.DiscountRate*100) / 100
}

func (tr *TaskRecord) Copy() *TaskRecord {
	return &TaskRecord{
		Code:         tr.Code,
		Title:        tr.Title,
		Discount:     tr.Discount,
		Ratio:        tr.Ratio,
		Minimum:      tr.Minimum,
		Retries:      tr.Retries,
		DiscountRate: tr.DiscountRate,
		Margin:       tr.Margin,
		Budget:       tr.Budget,
		Ceiling:      tr.Ceiling,
		Sequence:     tr.Sequence,
		Status:       tr.Status,
	}
}

func (tr *TaskRecord) GroupKey() string {
	return text.Normalize(tr.Title)
}

// NewTaskRecord starts a task record in status idle.
func NewTaskRecord(code string, title string) *TaskRecord {
	return &TaskRecord{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		Ratio:        0.0,
		Minimum:      0.0,
		Retries:      0,
		DiscountRate: 0.0,
		Margin:       0.0,
		Budget:       0.0,
		Ceiling:      0.0,
		Sequence:     0,
		Status:       TaskRecordStatusIdle,
	}
}

// TaskRecordRule is a rule a task record must pass. Check returns its problems, or none.
type TaskRecordRule interface {
	Check(item *TaskRecord) []string
}

type TaskRecordAllowedCodeRule struct {
	Allowed []string
}

var _ TaskRecordRule = (*TaskRecordAllowedCodeRule)(nil)

func (tracr *TaskRecordAllowedCodeRule) Check(item *TaskRecord) []string {
	if len(tracr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tracr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type TaskRecordMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ TaskRecordRule = (*TaskRecordMinimumRangeRule)(nil)

func (trmrr *TaskRecordMinimumRangeRule) Check(item *TaskRecord) []string {
	value := item.Minimum
	problems := []string{}
	if value < trmrr.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, trmrr.Min))
	}
	if value > trmrr.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, trmrr.Max))
	}
	return problems
}

type TaskRecordDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ TaskRecordRule = (*TaskRecordDiscountRangeRule)(nil)

func (trdrr *TaskRecordDiscountRangeRule) Check(item *TaskRecord) []string {
	value := item.Discount
	if value < trdrr.Min || value > trdrr.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, trdrr.Min, trdrr.Max)}
	}
	return []string{}
}

type TaskRecordCodePrefixRule struct {
	Prefix string
}

var _ TaskRecordRule = (*TaskRecordCodePrefixRule)(nil)

func (trcpr *TaskRecordCodePrefixRule) Check(item *TaskRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(trcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", trcpr.Prefix)}
	}
	return []string{}
}

type TaskRecordCodeLengthRule struct {
	MaxLength int
}

var _ TaskRecordRule = (*TaskRecordCodeLengthRule)(nil)

func (trclr *TaskRecordCodeLengthRule) Check(item *TaskRecord) []string {
	size := len(item.Code)
	if size > trclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trclr.MaxLength)}
	}
	return []string{}
}

// TaskRecordValidator runs every rule of a task record.
type TaskRecordValidator struct {
	Rules []TaskRecordRule
}

func (trv *TaskRecordValidator) Validate(item *TaskRecord) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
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

func (trv *TaskRecordValidator) RequireValid(item *TaskRecord) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TaskRecordValidator) ValidateAll(items []*TaskRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskRecordValidator() *TaskRecordValidator {
	return &TaskRecordValidator{
		Rules: []TaskRecordRule{
			&TaskRecordAllowedCodeRule{Allowed: []string{"global", "weighted"}},
			&TaskRecordMinimumRangeRule{Min: 4.0, Max: 999.9},
			&TaskRecordDiscountRangeRule{Min: 8.8, Max: 4884.9},
			&TaskRecordCodePrefixRule{Prefix: "OPS"},
			&TaskRecordCodeLengthRule{MaxLength: 32},
		},
	}
}

// TaskRecordStore keeps task records by code.
type TaskRecordStore interface {
	Find(code string) (*TaskRecord, bool)
	Save(item *TaskRecord)
	Remove(code string) bool
	List() []*TaskRecord
}

// MemoryTaskRecordStore keeps records in memory, in the order they were first saved.
type MemoryTaskRecordStore struct {
	Items map[string]*TaskRecord
	Order []string
}

var _ TaskRecordStore = (*MemoryTaskRecordStore)(nil)

func (m *MemoryTaskRecordStore) Find(code string) (*TaskRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskRecordStore) Save(item *TaskRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskRecordStore) Remove(code string) bool {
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

func (m *MemoryTaskRecordStore) List() []*TaskRecord {
	out := []*TaskRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskRecordStore() TaskRecordStore {
	return &MemoryTaskRecordStore{Items: map[string]*TaskRecord{}, Order: []string{}}
}

// CachedTaskRecordStore serves reads from a short-lived cache in front of another store.
type CachedTaskRecordStore struct {
	Inner  TaskRecordStore
	Cache  *cache.TTLCache[*TaskRecord]
	Hits   int
	Misses int
}

var _ TaskRecordStore = (*CachedTaskRecordStore)(nil)

func (c *CachedTaskRecordStore) Find(code string) (*TaskRecord, bool) {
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

func (c *CachedTaskRecordStore) Save(item *TaskRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskRecordStore) List() []*TaskRecord {
	return c.Inner.List()
}

func NewCachedTaskRecordStore(inner TaskRecordStore, ttl int, clockValue clock.Clock) TaskRecordStore {
	return &CachedTaskRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskRecordQuery selects task records. Empty fields match all.
type TaskRecordQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (trq *TaskRecordQuery) Matches(item *TaskRecord) bool {
	if trq.Title != "" && text.Normalize(item.Title) != text.Normalize(trq.Title) {
		return false
	}
	if item.Margin < trq.MinMargin {
		return false
	}
	if len(trq.Statuses) > 0 && !slices.Contains(trq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (trq *TaskRecordQuery) Apply(items []*TaskRecord) []*TaskRecord {
	matched := collections.Filter(items, func(candidate *TaskRecord) bool { return trq.Matches(candidate) })
	if trq.Limit > 0 && len(matched) > trq.Limit {
		return collections.Take(matched, trq.Limit)
	}
	return matched
}

func FindTaskRecords(store TaskRecordStore, query *TaskRecordQuery) []*TaskRecord {
	return query.Apply(store.List())
}

// TaskRecordView how screens and exports show a task record.
type TaskRecordView struct {
	CodeText     string
	Title        string
	Discount     string
	RatioText    string
	Minimum      string
	Retries      string
	DiscountRate string
	MarginText   string
	Budget       string
	Ceiling      string
	Sequence     string
	StatusLabel  string
}

func ToTaskRecordView(item *TaskRecord) *TaskRecordView {
	return &TaskRecordView{
		CodeText:     item.Code,
		Title:        item.Title,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Retries:      strconv.Itoa(item.Retries),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Sequence:     strconv.Itoa(item.Sequence),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskRecordViews(items []*TaskRecord) []*TaskRecordView {
	views := []*TaskRecordView{}
	for _, item := range items {
		views = append(views, ToTaskRecordView(item))
	}
	return views
}

func SumTaskRecordView(view *TaskRecordView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedDiscount + parsedRatio + parsedMinimum, nil
}

func TaskRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func TaskRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
