package quota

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

// TaskLedgerStatus where a task ledger is in its life cycle.
type TaskLedgerStatus string

const (
	TaskLedgerStatusCreated   TaskLedgerStatus = "created"
	TaskLedgerStatusValidated TaskLedgerStatus = "validated"
	TaskLedgerStatusPublished TaskLedgerStatus = "published"
	TaskLedgerStatusRetired   TaskLedgerStatus = "retired"
)

// TaskLedger is a task ledger as the task team keeps it.
type TaskLedger struct {
	Code       string
	Name       string
	FloorValue float64
	Ratio      float64
	Title      string
	Amount     float64
	TaxCode    string
	Status     TaskLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tl *TaskLedger) IsTerminal() bool {
	switch tl.Status {
	case TaskLedgerStatusRetired:
		return true
	}
	return false
}

func (tl *TaskLedger) CanMoveTo(next TaskLedgerStatus) bool {
	switch tl.Status {
	case TaskLedgerStatusCreated:
		return next == TaskLedgerStatusValidated || next == TaskLedgerStatusRetired
	case TaskLedgerStatusValidated:
		switch next {
		case TaskLedgerStatusPublished:
			return true
		}
		return false
	case TaskLedgerStatusPublished:
		return next == TaskLedgerStatusRetired
	}
	return false
}

func (tl *TaskLedger) MoveTo(next TaskLedgerStatus) error {
	if !tl.CanMoveTo(next) {
		return fmt.Errorf("task ledger %v cannot move from %v to %v", tl.Code, tl.Status, next)
	}
	tl.Status = next
	return nil
}

func (tl *TaskLedger) Label() string {
	return fmt.Sprintf("%v / %v", tl.Code, tl.Name)
}

func (tl *TaskLedger) EffectiveVolume() float64 {
	return math.Round((tl.Amount+tl.Ratio)*100) / 100
}

func (tl *TaskLedger) Copy() *TaskLedger {
	return &TaskLedger{
		Code:       tl.Code,
		Name:       tl.Name,
		FloorValue: tl.FloorValue,
		Ratio:      tl.Ratio,
		Title:      tl.Title,
		Amount:     tl.Amount,
		TaxCode:    tl.TaxCode,
		Status:     tl.Status,
	}
}

func (tl *TaskLedger) GroupKey() string {
	return text.Normalize(tl.Name)
}

// NewTaskLedger starts a task ledger in status created.
func NewTaskLedger(code string, name string) *TaskLedger {
	return &TaskLedger{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		Ratio:      0.0,
		Title:      "",
		Amount:     0.0,
		TaxCode:    "",
		Status:     TaskLedgerStatusCreated,
	}
}

// TaskLedgerRule is a rule a task ledger must pass. Check returns its problems, or none.
type TaskLedgerRule interface {
	Check(item *TaskLedger) []string
}

type TaskLedgerTitleLengthRule struct {
	MaxLength int
}

var _ TaskLedgerRule = (*TaskLedgerTitleLengthRule)(nil)

func (tltlr *TaskLedgerTitleLengthRule) Check(item *TaskLedger) []string {
	size := len(item.Title)
	if size > tltlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tltlr.MaxLength)}
	}
	return []string{}
}

type TaskLedgerNameLengthRule struct {
	MaxLength int
}

var _ TaskLedgerRule = (*TaskLedgerNameLengthRule)(nil)

func (tlnlr *TaskLedgerNameLengthRule) Check(item *TaskLedger) []string {
	size := len(item.Name)
	if size > tlnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tlnlr.MaxLength)}
	}
	return []string{}
}

type TaskLedgerRequiredCodeRule struct {
	Message string
}

var _ TaskLedgerRule = (*TaskLedgerRequiredCodeRule)(nil)

func (tlrcr *TaskLedgerRequiredCodeRule) Check(item *TaskLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tlrcr.Message}
	}
	return []string{}
}

type TaskLedgerRequiredNameRule struct {
	Message string
}

var _ TaskLedgerRule = (*TaskLedgerRequiredNameRule)(nil)

func (tlrnr *TaskLedgerRequiredNameRule) Check(item *TaskLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tlrnr.Message}
	}
	return []string{}
}

// TaskLedgerValidator runs every rule of a task ledger.
type TaskLedgerValidator struct {
	Rules []TaskLedgerRule
}

func (tlv *TaskLedgerValidator) Validate(item *TaskLedger) []string {
	problems := []string{}
	for _, rule := range tlv.Rules {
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

func (tlv *TaskLedgerValidator) RequireValid(item *TaskLedger) error {
	problems := tlv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tlv *TaskLedgerValidator) ValidateAll(items []*TaskLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tlv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskLedgerValidator() *TaskLedgerValidator {
	return &TaskLedgerValidator{
		Rules: []TaskLedgerRule{
			&TaskLedgerTitleLengthRule{MaxLength: 80},
			&TaskLedgerNameLengthRule{MaxLength: 1000},
			&TaskLedgerRequiredCodeRule{Message: "task ledger needs a value"},
			&TaskLedgerRequiredNameRule{Message: "task ledger needs this field"},
		},
	}
}

// TaskLedgerStore keeps task ledgers by code.
type TaskLedgerStore interface {
	Find(code string) (*TaskLedger, bool)
	Save(item *TaskLedger)
	Remove(code string) bool
	List() []*TaskLedger
}

// MemoryTaskLedgerStore keeps records in memory, in the order they were first saved.
type MemoryTaskLedgerStore struct {
	Items map[string]*TaskLedger
	Order []string
}

var _ TaskLedgerStore = (*MemoryTaskLedgerStore)(nil)

func (m *MemoryTaskLedgerStore) Find(code string) (*TaskLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskLedgerStore) Save(item *TaskLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskLedgerStore) Remove(code string) bool {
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

func (m *MemoryTaskLedgerStore) List() []*TaskLedger {
	out := []*TaskLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskLedgerStore() TaskLedgerStore {
	return &MemoryTaskLedgerStore{Items: map[string]*TaskLedger{}, Order: []string{}}
}

// CachedTaskLedgerStore serves reads from a short-lived cache in front of another store.
type CachedTaskLedgerStore struct {
	Inner  TaskLedgerStore
	Cache  *cache.TTLCache[*TaskLedger]
	Hits   int
	Misses int
}

var _ TaskLedgerStore = (*CachedTaskLedgerStore)(nil)

func (c *CachedTaskLedgerStore) Find(code string) (*TaskLedger, bool) {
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

func (c *CachedTaskLedgerStore) Save(item *TaskLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskLedgerStore) List() []*TaskLedger {
	return c.Inner.List()
}

func NewCachedTaskLedgerStore(inner TaskLedgerStore, ttl int, clockValue clock.Clock) TaskLedgerStore {
	return &CachedTaskLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskLedgerQuery selects task ledgers. Empty fields match all.
type TaskLedgerQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (tlq *TaskLedgerQuery) Matches(item *TaskLedger) bool {
	if tlq.Name != "" && text.Normalize(item.Name) != text.Normalize(tlq.Name) {
		return false
	}
	if item.Ratio < tlq.MinRatio {
		return false
	}
	if len(tlq.Statuses) > 0 && !slices.Contains(tlq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tlq *TaskLedgerQuery) Apply(items []*TaskLedger) []*TaskLedger {
	matched := collections.Filter(items, func(candidate *TaskLedger) bool { return tlq.Matches(candidate) })
	if tlq.Limit > 0 && len(matched) > tlq.Limit {
		return collections.Take(matched, tlq.Limit)
	}
	return matched
}

func FindTaskLedgers(store TaskLedgerStore, query *TaskLedgerQuery) []*TaskLedger {
	return query.Apply(store.List())
}

// TaskLedgerStep is one step of the task ledger calculation.
type TaskLedgerStep interface {
	Describe() string
	Adjust(item *TaskLedger, value float64) float64
}

type TieredTaskLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskLedgerStep = (*TieredTaskLedgerAdjuster)(nil)

func (ttla *TieredTaskLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttla.Bounds))
}

func (ttla *TieredTaskLedgerAdjuster) Adjust(item *TaskLedger, value float64) float64 {
	for index := range len(ttla.Bounds) {
		if value <= ttla.Bounds[index] && index < len(ttla.Rates) {
			return value * ttla.Rates[index]
		}
	}
	return value
}

type CapTaskLedgerAdjuster struct {
	Cap float64
}

var _ TaskLedgerStep = (*CapTaskLedgerAdjuster)(nil)

func (c *CapTaskLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskLedgerAdjuster) Adjust(item *TaskLedger, value float64) float64 {
	return min(value, c.Cap)
}

type PercentTaskLedgerAdjuster struct {
	Percent float64
}

var _ TaskLedgerStep = (*PercentTaskLedgerAdjuster)(nil)

func (p *PercentTaskLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskLedgerAdjuster) Adjust(item *TaskLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TaskLedgerEngine runs the task ledger steps in order and keeps a trace of each.
type TaskLedgerEngine struct {
	Steps   []TaskLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tle *TaskLedgerEngine) Price(item *TaskLedger) float64 {
	current := item.EffectiveVolume()
	tle.Trace = []string{}
	for _, step := range tle.Steps {
		next := step.Adjust(item, current)
		tle.Trace = append(tle.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tle.Floor, tle.Ceiling)
}

func (tle *TaskLedgerEngine) Explain() string {
	return strings.Join(tle.Trace, "\n")
}

func (tle *TaskLedgerEngine) EvaluateAll(items []*TaskLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tle.Price(item)
	}
	return results
}

func DefaultTaskLedgerEngine() *TaskLedgerEngine {
	return &TaskLedgerEngine{
		Steps: []TaskLedgerStep{
			&TieredTaskLedgerAdjuster{Bounds: []float64{1219.0, 8999.0}, Rates: []float64{1.17, 0.83}},
			&CapTaskLedgerAdjuster{Cap: 49925.0},
			&PercentTaskLedgerAdjuster{Percent: -22.1},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 52215.1,
	}
}

// TaskLedgerView how screens and exports show a task ledger.
type TaskLedgerView struct {
	CodeText       string
	Name           string
	FloorValueText string
	Ratio          string
	TitleText      string
	Amount         string
	TaxCode        string
	StatusLabel    string
}

func ToTaskLedgerView(item *TaskLedger) *TaskLedgerView {
	return &TaskLedgerView{
		CodeText:       item.Code,
		Name:           item.Name,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		TitleText:      item.Title,
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		TaxCode:        item.TaxCode,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTaskLedgerViews(items []*TaskLedger) []*TaskLedgerView {
	views := []*TaskLedgerView{}
	for _, item := range items {
		views = append(views, ToTaskLedgerView(item))
	}
	return views
}

func SumTaskLedgerView(view *TaskLedgerView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedFloorValue + parsedRatio + parsedAmount, nil
}

// TaskLedgerReport totals of task ledgers by name.
type TaskLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tlr *TaskLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tlr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tlr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tlr *TaskLedgerReport) Render() string {
	tableValue := table.NewTable(tlr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tlr.Totals)) {
		total := tlr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tlr.Totals)) {
		total := tlr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tlr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskLedgerReport(title string, items []*TaskLedger, clockValue clock.Clock) *TaskLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &TaskLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskLedgerService moves task ledgers through their life cycle and keeps a journal of what it did.
type TaskLedgerService struct {
	Store     TaskLedgerStore
	Validator *TaskLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskLedgerEngine
}

func (tls *TaskLedgerService) note(message string) {
	tls.Journal = append(tls.Journal, fmt.Sprintf("%v %v", tls.Clock.Now(), message))
}

func (tls *TaskLedgerService) Start(code string) error {
	item, ok := tls.Store.Find(code)
	if !ok {
		return fmt.Errorf("task ledger %v not found", code)
	}
	if err := tls.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tls.Store.Save(item)
	tls.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (tls *TaskLedgerService) Complete(code string, reason string) error {
	item, ok := tls.Store.Find(code)
	if !ok {
		return fmt.Errorf("task ledger %v not found", code)
	}
	if item.IsTerminal() {
		tls.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tls.Store.Save(item)
	tls.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (tls *TaskLedgerService) Score(code string) (float64, error) {
	item, ok := tls.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task ledger %v not found", code)
	}
	result := tls.Engine.Price(item)
	tls.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tls *TaskLedgerService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tls.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tls.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tls.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskLedgerService(store TaskLedgerStore, clockValue clock.Clock) *TaskLedgerService {
	return &TaskLedgerService{
		Store:     store,
		Validator: DefaultTaskLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskLedgerEngine(),
	}
}

func TaskLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TaskLedgerBudgetFit counts how many amounts fit in a budget of 65972.0, in order.
func TaskLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65972.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTaskLedger names the band a task ledger score falls in.
func ClassifyTaskLedger(score float64) string {
	if score < 55.3 {
		return "elevated"
	}
	if score < 80.2 {
		return "medium"
	}
	if score < 82.7 {
		return "minimal"
	}
	return "high"
}

func TaskLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
