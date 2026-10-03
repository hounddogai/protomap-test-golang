package allocation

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

// CurbsideRecordStatus where a curbside record is in its life cycle.
type CurbsideRecordStatus string

const (
	CurbsideRecordStatusOpen     CurbsideRecordStatus = "open"
	CurbsideRecordStatusInReview CurbsideRecordStatus = "in_review"
	CurbsideRecordStatusResolved CurbsideRecordStatus = "resolved"
	CurbsideRecordStatusReopened CurbsideRecordStatus = "reopened"
	CurbsideRecordStatusArchived CurbsideRecordStatus = "archived"
)

// CurbsideRecord is one curbside record, with what the planners need to act on it.
type CurbsideRecord struct {
	Code       string
	Label      string
	Amount     float64
	MarginRate float64
	Category   string
	Status     CurbsideRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideRecord) IsTerminal() bool {
	switch c.Status {
	case CurbsideRecordStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideRecord) CanMoveTo(next CurbsideRecordStatus) bool {
	switch c.Status {
	case CurbsideRecordStatusOpen:
		return next == CurbsideRecordStatusReopened || next == CurbsideRecordStatusArchived
	case CurbsideRecordStatusInReview:
		return next == CurbsideRecordStatusResolved || next == CurbsideRecordStatusReopened
	case CurbsideRecordStatusResolved:
		return next == CurbsideRecordStatusReopened || next == CurbsideRecordStatusArchived
	case CurbsideRecordStatusReopened:
		switch next {
		case CurbsideRecordStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideRecord) MoveTo(next CurbsideRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideRecord) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "curbside record", c.Code)
}

func (c *CurbsideRecord) NetTotal() float64 {
	return math.Round(c.MarginRate*c.Amount*100) / 100
}

func (c *CurbsideRecord) Copy() *CurbsideRecord {
	return &CurbsideRecord{
		Code:       c.Code,
		Label:      c.Label,
		Amount:     c.Amount,
		MarginRate: c.MarginRate,
		Category:   c.Category,
		Status:     c.Status,
	}
}

func (c *CurbsideRecord) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCurbsideRecord starts a curbside record in status open.
func NewCurbsideRecord(code string, label string) *CurbsideRecord {
	return &CurbsideRecord{
		Code:       code,
		Label:      label,
		Amount:     0.0,
		MarginRate: 0.0,
		Category:   "",
		Status:     CurbsideRecordStatusOpen,
	}
}

// CurbsideRecordRule is a rule a curbside record must pass. Check returns its problems, or none.
type CurbsideRecordRule interface {
	Check(item *CurbsideRecord) []string
}

type CurbsideRecordLabelLengthRule struct {
	MaxLength int
}

var _ CurbsideRecordRule = (*CurbsideRecordLabelLengthRule)(nil)

func (c *CurbsideRecordLabelLengthRule) Check(item *CurbsideRecord) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideRecordCodePrefixRule struct {
	Prefix string
}

var _ CurbsideRecordRule = (*CurbsideRecordCodePrefixRule)(nil)

func (c *CurbsideRecordCodePrefixRule) Check(item *CurbsideRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CurbsideRecordAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideRecordRule = (*CurbsideRecordAmountRangeRule)(nil)

func (c *CurbsideRecordAmountRangeRule) Check(item *CurbsideRecord) []string {
	value := item.Amount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideRecordCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideRecordRule = (*CurbsideRecordCodeLengthRule)(nil)

func (c *CurbsideRecordCodeLengthRule) Check(item *CurbsideRecord) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideRecordValidator runs every rule of a curbside record.
type CurbsideRecordValidator struct {
	Rules []CurbsideRecordRule
}

func (c *CurbsideRecordValidator) Validate(item *CurbsideRecord) []string {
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

func (c *CurbsideRecordValidator) RequireValid(item *CurbsideRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideRecordValidator) ValidateAll(items []*CurbsideRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideRecordValidator() *CurbsideRecordValidator {
	return &CurbsideRecordValidator{
		Rules: []CurbsideRecordRule{
			&CurbsideRecordLabelLengthRule{MaxLength: 120},
			&CurbsideRecordCodePrefixRule{Prefix: "REF"},
			&CurbsideRecordAmountRangeRule{Min: 7.6, Max: 1401.9},
			&CurbsideRecordCodeLengthRule{MaxLength: 255},
		},
	}
}

// CurbsideRecordStore keeps curbside records by code.
type CurbsideRecordStore interface {
	Find(code string) (*CurbsideRecord, bool)
	Save(item *CurbsideRecord)
	Remove(code string) bool
	List() []*CurbsideRecord
}

// MemoryCurbsideRecordStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideRecordStore struct {
	Items map[string]*CurbsideRecord
	Order []string
}

var _ CurbsideRecordStore = (*MemoryCurbsideRecordStore)(nil)

func (m *MemoryCurbsideRecordStore) Find(code string) (*CurbsideRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideRecordStore) Save(item *CurbsideRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideRecordStore) Remove(code string) bool {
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

func (m *MemoryCurbsideRecordStore) List() []*CurbsideRecord {
	out := []*CurbsideRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideRecordStore() CurbsideRecordStore {
	return &MemoryCurbsideRecordStore{Items: map[string]*CurbsideRecord{}, Order: []string{}}
}

// CachedCurbsideRecordStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideRecordStore struct {
	Inner  CurbsideRecordStore
	Cache  *cache.TTLCache[*CurbsideRecord]
	Hits   int
	Misses int
}

var _ CurbsideRecordStore = (*CachedCurbsideRecordStore)(nil)

func (c *CachedCurbsideRecordStore) Find(code string) (*CurbsideRecord, bool) {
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

func (c *CachedCurbsideRecordStore) Save(item *CurbsideRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideRecordStore) List() []*CurbsideRecord {
	return c.Inner.List()
}

func NewCachedCurbsideRecordStore(inner CurbsideRecordStore, ttl int, clockValue clock.Clock) CurbsideRecordStore {
	return &CachedCurbsideRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideRecordQuery selects curbside records. Empty fields match all.
type CurbsideRecordQuery struct {
	Category      string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *CurbsideRecordQuery) Matches(item *CurbsideRecord) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideRecordQuery) Apply(items []*CurbsideRecord) []*CurbsideRecord {
	matched := collections.Filter(items, func(candidate *CurbsideRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideRecords(store CurbsideRecordStore, query *CurbsideRecordQuery) []*CurbsideRecord {
	return query.Apply(store.List())
}

// CurbsideRecordView how screens and exports show a curbside record.
type CurbsideRecordView struct {
	Code        string
	LabelText   string
	Amount      string
	MarginRate  string
	Category    string
	StatusLabel string
}

func ToCurbsideRecordView(item *CurbsideRecord) *CurbsideRecordView {
	return &CurbsideRecordView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 80),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Category:    text.Truncate(item.Category, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideRecordViews(items []*CurbsideRecord) []*CurbsideRecordView {
	views := []*CurbsideRecordView{}
	for _, item := range items {
		views = append(views, ToCurbsideRecordView(item))
	}
	return views
}

func SumCurbsideRecordView(view *CurbsideRecordView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedAmount + parsedMarginRate, nil
}

// CurbsideRecordWorkflow moves curbside records through their life cycle and keeps a journal of what it did.
type CurbsideRecordWorkflow struct {
	Store     CurbsideRecordStore
	Validator *CurbsideRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideRecordWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideRecordWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside record %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideRecordStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CurbsideRecordWorkflow) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside record %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideRecordStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CurbsideRecordWorkflow) ReviewStale(cutoff int) int {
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

func NewCurbsideRecordWorkflow(store CurbsideRecordStore, clockValue clock.Clock) *CurbsideRecordWorkflow {
	return &CurbsideRecordWorkflow{
		Store:     store,
		Validator: DefaultCurbsideRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// CurbsideRecordBudgetFit counts how many amounts fit in a budget of 98192.0, in order.
func CurbsideRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98192.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CurbsideRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func CurbsideRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeCurbsideRecord runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideRecord() int {
	policy := retry.DefaultPolicy("curbside-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
