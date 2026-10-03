package taskwindow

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

// TaskTargetStatus where a task target is in its life cycle.
type TaskTargetStatus string

const (
	TaskTargetStatusProposed  TaskTargetStatus = "proposed"
	TaskTargetStatusApproved  TaskTargetStatus = "approved"
	TaskTargetStatusRejected  TaskTargetStatus = "rejected"
	TaskTargetStatusWithdrawn TaskTargetStatus = "withdrawn"
)

// TaskTarget is a task target. Its code is unique within a tenant.
type TaskTarget struct {
	Code         string
	Title        string
	ListPrice    float64
	Country      string
	Brand        string
	Amount       float64
	Discount     float64
	Visible      bool
	DiscountRate float64
	Status       TaskTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tt *TaskTarget) IsTerminal() bool {
	switch tt.Status {
	case TaskTargetStatusWithdrawn:
		return true
	}
	return false
}

func (tt *TaskTarget) CanMoveTo(next TaskTargetStatus) bool {
	switch tt.Status {
	case TaskTargetStatusProposed:
		return next == TaskTargetStatusRejected
	case TaskTargetStatusApproved:
		return next == TaskTargetStatusRejected
	case TaskTargetStatusRejected:
		switch next {
		case TaskTargetStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (tt *TaskTarget) MoveTo(next TaskTargetStatus) error {
	if !tt.CanMoveTo(next) {
		return fmt.Errorf("task target %v cannot move from %v to %v", tt.Code, tt.Status, next)
	}
	tt.Status = next
	return nil
}

func (tt *TaskTarget) Label() string {
	return fmt.Sprintf("%v [%v]", tt.Code, tt.Title)
}

func (tt *TaskTarget) NetValue() float64 {
	return math.Round(tt.Amount*tt.Discount*100) / 100
}

func (tt *TaskTarget) Copy() *TaskTarget {
	return &TaskTarget{
		Code:         tt.Code,
		Title:        tt.Title,
		ListPrice:    tt.ListPrice,
		Country:      tt.Country,
		Brand:        tt.Brand,
		Amount:       tt.Amount,
		Discount:     tt.Discount,
		Visible:      tt.Visible,
		DiscountRate: tt.DiscountRate,
		Status:       tt.Status,
	}
}

func (tt *TaskTarget) GroupKey() string {
	return text.Normalize(tt.Country)
}

// NewTaskTarget starts a task target in status proposed.
func NewTaskTarget(code string, title string) *TaskTarget {
	return &TaskTarget{
		Code:         code,
		Title:        title,
		ListPrice:    0.0,
		Country:      "",
		Brand:        "",
		Amount:       0.0,
		Discount:     0.0,
		Visible:      false,
		DiscountRate: 0.0,
		Status:       TaskTargetStatusProposed,
	}
}

// TaskTargetRule is a rule a task target must pass. Check returns its problems, or none.
type TaskTargetRule interface {
	Check(item *TaskTarget) []string
}

type TaskTargetCodePrefixRule struct {
	Prefix string
}

var _ TaskTargetRule = (*TaskTargetCodePrefixRule)(nil)

func (ttcpr *TaskTargetCodePrefixRule) Check(item *TaskTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(ttcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", ttcpr.Prefix)}
	}
	return []string{}
}

type TaskTargetTitleLengthRule struct {
	MaxLength int
}

var _ TaskTargetRule = (*TaskTargetTitleLengthRule)(nil)

func (tttlr *TaskTargetTitleLengthRule) Check(item *TaskTarget) []string {
	size := len(item.Title)
	if size > tttlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tttlr.MaxLength)}
	}
	return []string{}
}

type TaskTargetListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TaskTargetRule = (*TaskTargetListPriceRangeRule)(nil)

func (ttlprr *TaskTargetListPriceRangeRule) Check(item *TaskTarget) []string {
	value := item.ListPrice
	problems := []string{}
	if value < ttlprr.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, ttlprr.Min))
	}
	if value > ttlprr.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, ttlprr.Max))
	}
	return problems
}

// TaskTargetValidator runs every rule of a task target.
type TaskTargetValidator struct {
	Rules []TaskTargetRule
}

func (ttv *TaskTargetValidator) Validate(item *TaskTarget) []string {
	problems := []string{}
	for _, rule := range ttv.Rules {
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

func (ttv *TaskTargetValidator) RequireValid(item *TaskTarget) error {
	problems := ttv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (ttv *TaskTargetValidator) ValidateAll(items []*TaskTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := ttv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskTargetValidator() *TaskTargetValidator {
	return &TaskTargetValidator{
		Rules: []TaskTargetRule{
			&TaskTargetCodePrefixRule{Prefix: "OPS"},
			&TaskTargetTitleLengthRule{MaxLength: 1000},
			&TaskTargetListPriceRangeRule{Min: 9.1, Max: 3032.4},
		},
	}
}

// TaskTargetStore keeps task targets by code.
type TaskTargetStore interface {
	Find(code string) (*TaskTarget, bool)
	Save(item *TaskTarget)
	Remove(code string) bool
	List() []*TaskTarget
}

// MemoryTaskTargetStore keeps records in memory, in the order they were first saved.
type MemoryTaskTargetStore struct {
	Items map[string]*TaskTarget
	Order []string
}

var _ TaskTargetStore = (*MemoryTaskTargetStore)(nil)

func (m *MemoryTaskTargetStore) Find(code string) (*TaskTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskTargetStore) Save(item *TaskTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskTargetStore) Remove(code string) bool {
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

func (m *MemoryTaskTargetStore) List() []*TaskTarget {
	out := []*TaskTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskTargetStore() TaskTargetStore {
	return &MemoryTaskTargetStore{Items: map[string]*TaskTarget{}, Order: []string{}}
}

// CachedTaskTargetStore serves reads from a short-lived cache in front of another store.
type CachedTaskTargetStore struct {
	Inner  TaskTargetStore
	Cache  *cache.TTLCache[*TaskTarget]
	Hits   int
	Misses int
}

var _ TaskTargetStore = (*CachedTaskTargetStore)(nil)

func (c *CachedTaskTargetStore) Find(code string) (*TaskTarget, bool) {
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

func (c *CachedTaskTargetStore) Save(item *TaskTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskTargetStore) List() []*TaskTarget {
	return c.Inner.List()
}

func NewCachedTaskTargetStore(inner TaskTargetStore, ttl int, clockValue clock.Clock) TaskTargetStore {
	return &CachedTaskTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskTargetQuery selects task targets. Empty fields match all.
type TaskTargetQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (ttq *TaskTargetQuery) Matches(item *TaskTarget) bool {
	if ttq.Country != "" && text.Normalize(item.Country) != text.Normalize(ttq.Country) {
		return false
	}
	if item.Amount < ttq.MinAmount {
		return false
	}
	if len(ttq.Statuses) > 0 && !slices.Contains(ttq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttq *TaskTargetQuery) Apply(items []*TaskTarget) []*TaskTarget {
	matched := collections.Filter(items, func(candidate *TaskTarget) bool { return ttq.Matches(candidate) })
	if ttq.Limit > 0 && len(matched) > ttq.Limit {
		return collections.Take(matched, ttq.Limit)
	}
	return matched
}

func FindTaskTargets(store TaskTargetStore, query *TaskTargetQuery) []*TaskTarget {
	return query.Apply(store.List())
}

// TaskTargetFactor is one step of the task target calculation.
type TaskTargetFactor interface {
	Describe() string
	Adjust(item *TaskTarget, value float64) float64
}

type MinimumTaskTargetAdjuster struct {
	Minimum float64
}

var _ TaskTargetFactor = (*MinimumTaskTargetAdjuster)(nil)

func (m *MinimumTaskTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskTargetAdjuster) Adjust(item *TaskTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapTaskTargetAdjuster struct {
	Cap float64
}

var _ TaskTargetFactor = (*CapTaskTargetAdjuster)(nil)

func (c *CapTaskTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskTargetAdjuster) Adjust(item *TaskTarget, value float64) float64 {
	return min(value, c.Cap)
}

type TaskTargetDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ TaskTargetFactor = (*TaskTargetDiscountRateOffsetAdjuster)(nil)

func (ttdroa *TaskTargetDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", ttdroa.Weight)
}

func (ttdroa *TaskTargetDiscountRateOffsetAdjuster) Adjust(item *TaskTarget, value float64) float64 {
	return value + item.DiscountRate*ttdroa.Weight
}

// TaskTargetEngine runs the task target steps in order and keeps a trace of each.
type TaskTargetEngine struct {
	Steps   []TaskTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tte *TaskTargetEngine) Price(item *TaskTarget) float64 {
	current := item.NetValue()
	tte.Trace = []string{}
	for _, step := range tte.Steps {
		next := step.Adjust(item, current)
		tte.Trace = append(tte.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tte.Floor, tte.Ceiling)
}

func (tte *TaskTargetEngine) Explain() string {
	return strings.Join(tte.Trace, "\n")
}

func (tte *TaskTargetEngine) EvaluateAll(items []*TaskTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tte.Price(item)
	}
	return results
}

func DefaultTaskTargetEngine() *TaskTargetEngine {
	return &TaskTargetEngine{
		Steps: []TaskTargetFactor{
			&MinimumTaskTargetAdjuster{Minimum: 17.1},
			&CapTaskTargetAdjuster{Cap: 22405.0},
			&TaskTargetDiscountRateOffsetAdjuster{Weight: 1.37},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 87384.9,
	}
}

// TaskTargetView how screens and exports show a task target.
type TaskTargetView struct {
	CodeText     string
	TitleText    string
	ListPrice    string
	Country      string
	Brand        string
	Amount       string
	Discount     string
	Visible      string
	DiscountRate string
	StatusLabel  string
}

func ToTaskTargetView(item *TaskTarget) *TaskTargetView {
	return &TaskTargetView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Country:      item.Country,
		Brand:        item.Brand,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTaskTargetViews(items []*TaskTarget) []*TaskTargetView {
	views := []*TaskTargetView{}
	for _, item := range items {
		views = append(views, ToTaskTargetView(item))
	}
	return views
}

func SumTaskTargetView(view *TaskTargetView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedListPrice + parsedAmount + parsedDiscount, nil
}

// TaskTargetReport totals of task targets by country.
type TaskTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ttr *TaskTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ttr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ttr.Totals[key] })
	return collections.Take(ranked, count)
}

func (ttr *TaskTargetReport) Render() string {
	tableValue := table.NewTable(ttr.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ttr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskTargetReport(title string, items []*TaskTarget, clockValue clock.Clock) *TaskTargetReport {
	groups := collections.GroupBy(items, func(entry *TaskTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskTarget) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskTargetDesk moves task targets through their life cycle and keeps a journal of what it did.
type TaskTargetDesk struct {
	Store     TaskTargetStore
	Validator *TaskTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskTargetEngine
}

func (ttd *TaskTargetDesk) note(message string) {
	ttd.Journal = append(ttd.Journal, fmt.Sprintf("%v %v", ttd.Clock.Now(), message))
}

func (ttd *TaskTargetDesk) Start(code string) error {
	item, ok := ttd.Store.Find(code)
	if !ok {
		return fmt.Errorf("task target %v not found", code)
	}
	if err := ttd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskTargetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	ttd.Store.Save(item)
	ttd.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (ttd *TaskTargetDesk) Finish(code string, reason string) error {
	item, ok := ttd.Store.Find(code)
	if !ok {
		return fmt.Errorf("task target %v not found", code)
	}
	if item.IsTerminal() {
		ttd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskTargetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	ttd.Store.Save(item)
	ttd.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (ttd *TaskTargetDesk) Estimate(code string) (float64, error) {
	item, ok := ttd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task target %v not found", code)
	}
	result := ttd.Engine.Price(item)
	ttd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (ttd *TaskTargetDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range ttd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := ttd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		ttd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskTargetDesk(store TaskTargetStore, clockValue clock.Clock) *TaskTargetDesk {
	return &TaskTargetDesk{
		Store:     store,
		Validator: DefaultTaskTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskTargetEngine(),
	}
}

// TaskTargetBudgetFit counts how many amounts fit in a budget of 85734.0, in order.
func TaskTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85734.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeTaskTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TaskTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
