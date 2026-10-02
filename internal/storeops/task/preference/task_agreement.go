package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskAgreementStatus where a task agreement is in its life cycle.
type TaskAgreementStatus string

const (
	TaskAgreementStatusOpen     TaskAgreementStatus = "open"
	TaskAgreementStatusInReview TaskAgreementStatus = "in_review"
	TaskAgreementStatusResolved TaskAgreementStatus = "resolved"
	TaskAgreementStatusReopened TaskAgreementStatus = "reopened"
	TaskAgreementStatusArchived TaskAgreementStatus = "archived"
)

// TaskAgreement is one task agreement, with what the planners need to act on it.
type TaskAgreement struct {
	Code        string
	Label       string
	ListPrice   float64
	Attributes  map[string]string
	Aisle       string
	Description string
	WindowDays  int
	Unit        string
	Ceiling     float64
	Status      TaskAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TaskAgreement) IsTerminal() bool {
	switch ta.Status {
	case TaskAgreementStatusArchived:
		return true
	}
	return false
}

func (ta *TaskAgreement) CanMoveTo(next TaskAgreementStatus) bool {
	switch ta.Status {
	case TaskAgreementStatusOpen:
		return next == TaskAgreementStatusArchived
	case TaskAgreementStatusInReview:
		switch next {
		case TaskAgreementStatusReopened:
			return true
		}
		return false
	case TaskAgreementStatusResolved:
		return next == TaskAgreementStatusReopened || next == TaskAgreementStatusArchived
	case TaskAgreementStatusReopened:
		return next == TaskAgreementStatusArchived
	}
	return false
}

func (ta *TaskAgreement) MoveTo(next TaskAgreementStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("task agreement %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	return nil
}

func (ta *TaskAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", ta.Code, ta.Label)
}

func (ta *TaskAgreement) Attribute(key string, fallback string) string {
	found, ok := ta.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (ta *TaskAgreement) WeightedExposure() float64 {
	return math.Round((ta.Ceiling-float64(ta.WindowDays))*100) / 100
}

func (ta *TaskAgreement) Copy() *TaskAgreement {
	return &TaskAgreement{
		Code:        ta.Code,
		Label:       ta.Label,
		ListPrice:   ta.ListPrice,
		Attributes:  ta.Attributes,
		Aisle:       ta.Aisle,
		Description: ta.Description,
		WindowDays:  ta.WindowDays,
		Unit:        ta.Unit,
		Ceiling:     ta.Ceiling,
		Status:      ta.Status,
	}
}

func (ta *TaskAgreement) GroupKey() string {
	return text.Normalize(ta.Unit)
}

// NewTaskAgreement starts a task agreement in status open.
func NewTaskAgreement(code string, label string) *TaskAgreement {
	return &TaskAgreement{
		Code:        code,
		Label:       label,
		ListPrice:   0.0,
		Attributes:  map[string]string{},
		Aisle:       "",
		Description: "",
		WindowDays:  0,
		Unit:        "",
		Ceiling:     0.0,
		Status:      TaskAgreementStatusOpen,
	}
}

// TaskAgreementRule is a rule a task agreement must pass. Check returns its problems, or none.
type TaskAgreementRule interface {
	Check(item *TaskAgreement) []string
}

type TaskAgreementListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TaskAgreementRule = (*TaskAgreementListPriceRangeRule)(nil)

func (talprr *TaskAgreementListPriceRangeRule) Check(item *TaskAgreement) []string {
	value := item.ListPrice
	problems := []string{}
	if value < talprr.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, talprr.Min))
	}
	if value > talprr.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, talprr.Max))
	}
	return problems
}

type TaskAgreementRequiredAisleRule struct {
	Message string
}

var _ TaskAgreementRule = (*TaskAgreementRequiredAisleRule)(nil)

func (tarar *TaskAgreementRequiredAisleRule) Check(item *TaskAgreement) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{tarar.Message}
	}
	return []string{}
}

type TaskAgreementCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ TaskAgreementRule = (*TaskAgreementCeilingRangeRule)(nil)

func (tacrr *TaskAgreementCeilingRangeRule) Check(item *TaskAgreement) []string {
	value := item.Ceiling
	if value < tacrr.Min || value > tacrr.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, tacrr.Min, tacrr.Max)}
	}
	return []string{}
}

type TaskAgreementLabelLengthRule struct {
	MaxLength int
}

var _ TaskAgreementRule = (*TaskAgreementLabelLengthRule)(nil)

func (tallr *TaskAgreementLabelLengthRule) Check(item *TaskAgreement) []string {
	size := len(item.Label)
	if size > tallr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tallr.MaxLength)}
	}
	return []string{}
}

type TaskAgreementAisleLengthRule struct {
	MaxLength int
}

var _ TaskAgreementRule = (*TaskAgreementAisleLengthRule)(nil)

func (taalr *TaskAgreementAisleLengthRule) Check(item *TaskAgreement) []string {
	size := len(item.Aisle)
	if size > taalr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, taalr.MaxLength)}
	}
	return []string{}
}

// TaskAgreementValidator runs every rule of a task agreement.
type TaskAgreementValidator struct {
	Rules []TaskAgreementRule
}

func (tav *TaskAgreementValidator) Validate(item *TaskAgreement) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tav *TaskAgreementValidator) RequireValid(item *TaskAgreement) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TaskAgreementValidator) ValidateAll(items []*TaskAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskAgreementValidator() *TaskAgreementValidator {
	return &TaskAgreementValidator{
		Rules: []TaskAgreementRule{
			&TaskAgreementListPriceRangeRule{Min: 2.9, Max: 195.8},
			&TaskAgreementRequiredAisleRule{Message: "task agreement needs a value"},
			&TaskAgreementCeilingRangeRule{Min: 4.1, Max: 4400.2},
			&TaskAgreementLabelLengthRule{MaxLength: 3600},
			&TaskAgreementAisleLengthRule{MaxLength: 255},
		},
	}
}

// TaskAgreementStore keeps task agreements by code.
type TaskAgreementStore interface {
	Find(code string) (*TaskAgreement, bool)
	Save(item *TaskAgreement)
	Remove(code string) bool
	List() []*TaskAgreement
}

// MemoryTaskAgreementStore keeps records in memory, in the order they were first saved.
type MemoryTaskAgreementStore struct {
	Items map[string]*TaskAgreement
	Order []string
}

var _ TaskAgreementStore = (*MemoryTaskAgreementStore)(nil)

func (m *MemoryTaskAgreementStore) Find(code string) (*TaskAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskAgreementStore) Save(item *TaskAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskAgreementStore) Remove(code string) bool {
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

func (m *MemoryTaskAgreementStore) List() []*TaskAgreement {
	out := []*TaskAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskAgreementStore() TaskAgreementStore {
	return &MemoryTaskAgreementStore{Items: map[string]*TaskAgreement{}, Order: []string{}}
}

// CachedTaskAgreementStore serves reads from a short-lived cache in front of another store.
type CachedTaskAgreementStore struct {
	Inner  TaskAgreementStore
	Cache  *cache.TTLCache[*TaskAgreement]
	Hits   int
	Misses int
}

var _ TaskAgreementStore = (*CachedTaskAgreementStore)(nil)

func (c *CachedTaskAgreementStore) Find(code string) (*TaskAgreement, bool) {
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

func (c *CachedTaskAgreementStore) Save(item *TaskAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskAgreementStore) List() []*TaskAgreement {
	return c.Inner.List()
}

func NewCachedTaskAgreementStore(inner TaskAgreementStore, ttl int, clockValue clock.Clock) TaskAgreementStore {
	return &CachedTaskAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskAgreementQuery selects task agreements. Empty fields match all.
type TaskAgreementQuery struct {
	Unit         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (taq *TaskAgreementQuery) Matches(item *TaskAgreement) bool {
	if taq.Unit != "" && text.Normalize(item.Unit) != text.Normalize(taq.Unit) {
		return false
	}
	if item.ListPrice < taq.MinListPrice {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TaskAgreementQuery) Apply(items []*TaskAgreement) []*TaskAgreement {
	matched := collections.Filter(items, func(candidate *TaskAgreement) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTaskAgreements(store TaskAgreementStore, query *TaskAgreementQuery) []*TaskAgreement {
	return query.Apply(store.List())
}

// TaskAgreementAdjuster is one step of the task agreement calculation.
type TaskAgreementAdjuster interface {
	Describe() string
	Adjust(item *TaskAgreement, value float64) float64
}

type RoundingTaskAgreementAdjuster struct {
	Step float64
}

var _ TaskAgreementAdjuster = (*RoundingTaskAgreementAdjuster)(nil)

func (r *RoundingTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskAgreementAdjuster) Adjust(item *TaskAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitTaskAgreementAdjuster struct {
	Factors map[string]float64
}

var _ TaskAgreementAdjuster = (*UnitTaskAgreementAdjuster)(nil)

func (u *UnitTaskAgreementAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitTaskAgreementAdjuster) Adjust(item *TaskAgreement, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTaskAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskAgreementAdjuster = (*FlaggedTaskAgreementAdjuster)(nil)

func (f *FlaggedTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskAgreementAdjuster) Adjust(item *TaskAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTaskAgreementAdjuster struct {
	Minimum float64
}

var _ TaskAgreementAdjuster = (*MinimumTaskAgreementAdjuster)(nil)

func (m *MinimumTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskAgreementAdjuster) Adjust(item *TaskAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TaskAgreementEngine runs the task agreement steps in order and keeps a trace of each.
type TaskAgreementEngine struct {
	Steps   []TaskAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TaskAgreementEngine) Run(item *TaskAgreement) float64 {
	current := item.WeightedExposure()
	tae.Trace = []string{}
	for _, step := range tae.Steps {
		next := step.Adjust(item, current)
		tae.Trace = append(tae.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tae.Floor, tae.Ceiling)
}

func (tae *TaskAgreementEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TaskAgreementEngine) EvaluateAll(items []*TaskAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Run(item)
	}
	return results
}

func DefaultTaskAgreementEngine(flagsValue *flags.Registry) *TaskAgreementEngine {
	return &TaskAgreementEngine{
		Steps: []TaskAgreementAdjuster{
			&RoundingTaskAgreementAdjuster{Step: 0.5},
			&UnitTaskAgreementAdjuster{Factors: map[string]float64{"retail": 1.26, "south": 1.11, "west": 0.8}},
			&FlaggedTaskAgreementAdjuster{Flags: flagsValue, Flag: "task-agreement-tiered", Percent: -6.2},
			&MinimumTaskAgreementAdjuster{Minimum: 40.8},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 35172.0,
	}
}

// TaskAgreementView how screens and exports show a task agreement.
type TaskAgreementView struct {
	CodeText      string
	Label         string
	ListPriceText string
	AisleText     string
	Description   string
	WindowDays    string
	Unit          string
	Ceiling       string
	StatusLabel   string
}

func ToTaskAgreementView(item *TaskAgreement) *TaskAgreementView {
	return &TaskAgreementView{
		CodeText:      item.Code,
		Label:         item.Label,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		AisleText:     item.Aisle,
		Description:   item.Description,
		WindowDays:    strconv.Itoa(item.WindowDays),
		Unit:          text.Truncate(item.Unit, 40),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTaskAgreementViews(items []*TaskAgreement) []*TaskAgreementView {
	views := []*TaskAgreementView{}
	for _, item := range items {
		views = append(views, ToTaskAgreementView(item))
	}
	return views
}

func SumTaskAgreementView(view *TaskAgreementView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedListPrice + float64(parsedWindowDays) + parsedCeiling, nil
}

// TaskAgreementReport totals of task agreements by unit.
type TaskAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TaskAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TaskAgreementReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskAgreementReport(title string, items []*TaskAgreement, clockValue clock.Clock) *TaskAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &TaskAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskAgreementService moves task agreements through their life cycle and keeps a journal of what it did.
type TaskAgreementService struct {
	Store     TaskAgreementStore
	Validator *TaskAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskAgreementEngine
}

func (tas *TaskAgreementService) note(message string) {
	tas.Journal = append(tas.Journal, fmt.Sprintf("%v %v", tas.Clock.Now(), message))
}

func (tas *TaskAgreementService) Submit(code string) error {
	item, ok := tas.Store.Find(code)
	if !ok {
		return fmt.Errorf("task agreement %v not found", code)
	}
	if err := tas.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskAgreementStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tas.Store.Save(item)
	tas.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (tas *TaskAgreementService) Retire(code string, reason string) error {
	item, ok := tas.Store.Find(code)
	if !ok {
		return fmt.Errorf("task agreement %v not found", code)
	}
	if item.IsTerminal() {
		tas.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskAgreementStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tas.Store.Save(item)
	tas.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (tas *TaskAgreementService) Score(code string) (float64, error) {
	item, ok := tas.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task agreement %v not found", code)
	}
	result := tas.Engine.Run(item)
	tas.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tas *TaskAgreementService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tas.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tas.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tas.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskAgreementService(store TaskAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *TaskAgreementService {
	return &TaskAgreementService{
		Store:     store,
		Validator: DefaultTaskAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskAgreementEngine(flagsValue),
	}
}

func TaskAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeTaskAgreementCode puts a task agreement code in its canonical TA- form.
func NormalizeTaskAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TA-") {
		return clean
	}
	return fmt.Sprintf("TA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyTaskAgreement names the band a task agreement score falls in.
func ClassifyTaskAgreement(score float64) string {
	if score < 14.7 {
		return "low"
	}
	if score < 21.3 {
		return "high"
	}
	if score < 71.8 {
		return "minimal"
	}
	if score < 75.0 {
		return "ok"
	}
	return "medium"
}

func TaskAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
