package draft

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

// TaskDigestStatus where a task digest is in its life cycle.
type TaskDigestStatus string

const (
	TaskDigestStatusRequested TaskDigestStatus = "requested"
	TaskDigestStatusGranted   TaskDigestStatus = "granted"
	TaskDigestStatusRevoked   TaskDigestStatus = "revoked"
	TaskDigestStatusExpired   TaskDigestStatus = "expired"
)

// TaskDigest is a task digest. Its code is unique within a tenant.
type TaskDigest struct {
	Code            string
	Title           string
	Name            string
	DurationMinutes int
	Description     string
	Status          TaskDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (td *TaskDigest) IsTerminal() bool {
	switch td.Status {
	case TaskDigestStatusExpired:
		return true
	}
	return false
}

func (td *TaskDigest) CanMoveTo(next TaskDigestStatus) bool {
	switch td.Status {
	case TaskDigestStatusRequested:
		switch next {
		case TaskDigestStatusRevoked:
			return true
		}
		return false
	case TaskDigestStatusGranted:
		return next == TaskDigestStatusRevoked || next == TaskDigestStatusExpired
	case TaskDigestStatusRevoked:
		return next == TaskDigestStatusExpired
	}
	return false
}

func (td *TaskDigest) MoveTo(next TaskDigestStatus) error {
	if !td.CanMoveTo(next) {
		return fmt.Errorf("task digest %v cannot move from %v to %v", td.Code, td.Status, next)
	}
	td.Status = next
	return nil
}

func (td *TaskDigest) Label() string {
	return fmt.Sprintf("%v: %v", td.Code, td.Title)
}

func (td *TaskDigest) MeasuredValue() float64 {
	return float64(td.DurationMinutes)
}

func (td *TaskDigest) Copy() *TaskDigest {
	return &TaskDigest{
		Code:            td.Code,
		Title:           td.Title,
		Name:            td.Name,
		DurationMinutes: td.DurationMinutes,
		Description:     td.Description,
		Status:          td.Status,
	}
}

func (td *TaskDigest) GroupKey() string {
	return text.Normalize(td.Title)
}

// NewTaskDigest starts a task digest in status requested.
func NewTaskDigest(code string, title string) *TaskDigest {
	return &TaskDigest{
		Code:            code,
		Title:           title,
		Name:            "",
		DurationMinutes: 0,
		Description:     "",
		Status:          TaskDigestStatusRequested,
	}
}

// TaskDigestRule is a rule a task digest must pass. Check returns its problems, or none.
type TaskDigestRule interface {
	Check(item *TaskDigest) []string
}

type TaskDigestCodePrefixRule struct {
	Prefix string
}

var _ TaskDigestRule = (*TaskDigestCodePrefixRule)(nil)

func (tdcpr *TaskDigestCodePrefixRule) Check(item *TaskDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tdcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tdcpr.Prefix)}
	}
	return []string{}
}

type TaskDigestRequiredNameRule struct {
	Message string
}

var _ TaskDigestRule = (*TaskDigestRequiredNameRule)(nil)

func (tdrnr *TaskDigestRequiredNameRule) Check(item *TaskDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tdrnr.Message}
	}
	return []string{}
}

type TaskDigestRequiredTitleRule struct {
	Message string
}

var _ TaskDigestRule = (*TaskDigestRequiredTitleRule)(nil)

func (tdrtr *TaskDigestRequiredTitleRule) Check(item *TaskDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tdrtr.Message}
	}
	return []string{}
}

type TaskDigestRequiredDescriptionRule struct {
	Message string
}

var _ TaskDigestRule = (*TaskDigestRequiredDescriptionRule)(nil)

func (tdrdr *TaskDigestRequiredDescriptionRule) Check(item *TaskDigest) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{tdrdr.Message}
	}
	return []string{}
}

type TaskDigestAllowedNameRule struct {
	Allowed []string
}

var _ TaskDigestRule = (*TaskDigestAllowedNameRule)(nil)

func (tdanr *TaskDigestAllowedNameRule) Check(item *TaskDigest) []string {
	if len(tdanr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tdanr.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type TaskDigestNameLengthRule struct {
	MaxLength int
}

var _ TaskDigestRule = (*TaskDigestNameLengthRule)(nil)

func (tdnlr *TaskDigestNameLengthRule) Check(item *TaskDigest) []string {
	size := len(item.Name)
	if size > tdnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tdnlr.MaxLength)}
	}
	return []string{}
}

// TaskDigestValidator runs every rule of a task digest.
type TaskDigestValidator struct {
	Rules []TaskDigestRule
}

func (tdv *TaskDigestValidator) Validate(item *TaskDigest) []string {
	problems := []string{}
	for _, rule := range tdv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tdv *TaskDigestValidator) RequireValid(item *TaskDigest) error {
	problems := tdv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tdv *TaskDigestValidator) ValidateAll(items []*TaskDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tdv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskDigestValidator() *TaskDigestValidator {
	return &TaskDigestValidator{
		Rules: []TaskDigestRule{
			&TaskDigestCodePrefixRule{Prefix: "OPS"},
			&TaskDigestRequiredNameRule{Message: "task digest needs a value"},
			&TaskDigestRequiredTitleRule{Message: "task digest needs an entry"},
			&TaskDigestRequiredDescriptionRule{Message: "task digest needs this field"},
			&TaskDigestAllowedNameRule{Allowed: []string{}},
			&TaskDigestNameLengthRule{MaxLength: 32},
		},
	}
}

// TaskDigestStore keeps task digests by code.
type TaskDigestStore interface {
	Find(code string) (*TaskDigest, bool)
	Save(item *TaskDigest)
	Remove(code string) bool
	List() []*TaskDigest
}

// MemoryTaskDigestStore keeps records in memory, in the order they were first saved.
type MemoryTaskDigestStore struct {
	Items map[string]*TaskDigest
	Order []string
}

var _ TaskDigestStore = (*MemoryTaskDigestStore)(nil)

func (m *MemoryTaskDigestStore) Find(code string) (*TaskDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTaskDigestStore) Save(item *TaskDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTaskDigestStore) Remove(code string) bool {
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

func (m *MemoryTaskDigestStore) List() []*TaskDigest {
	out := []*TaskDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTaskDigestStore() TaskDigestStore {
	return &MemoryTaskDigestStore{Items: map[string]*TaskDigest{}, Order: []string{}}
}

// CachedTaskDigestStore serves reads from a short-lived cache in front of another store.
type CachedTaskDigestStore struct {
	Inner  TaskDigestStore
	Cache  *cache.TTLCache[*TaskDigest]
	Hits   int
	Misses int
}

var _ TaskDigestStore = (*CachedTaskDigestStore)(nil)

func (c *CachedTaskDigestStore) Find(code string) (*TaskDigest, bool) {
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

func (c *CachedTaskDigestStore) Save(item *TaskDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTaskDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTaskDigestStore) List() []*TaskDigest {
	return c.Inner.List()
}

func NewCachedTaskDigestStore(inner TaskDigestStore, ttl int, clockValue clock.Clock) TaskDigestStore {
	return &CachedTaskDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TaskDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TaskDigestQuery selects task digests. Empty fields match all.
type TaskDigestQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (tdq *TaskDigestQuery) Matches(item *TaskDigest) bool {
	if tdq.Title != "" && text.Normalize(item.Title) != text.Normalize(tdq.Title) {
		return false
	}
	if item.DurationMinutes < tdq.MinDurationMinutes {
		return false
	}
	if len(tdq.Statuses) > 0 && !slices.Contains(tdq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tdq *TaskDigestQuery) Apply(items []*TaskDigest) []*TaskDigest {
	matched := collections.Filter(items, func(candidate *TaskDigest) bool { return tdq.Matches(candidate) })
	if tdq.Limit > 0 && len(matched) > tdq.Limit {
		return collections.Take(matched, tdq.Limit)
	}
	return matched
}

func FindTaskDigests(store TaskDigestStore, query *TaskDigestQuery) []*TaskDigest {
	return query.Apply(store.List())
}

// TaskDigestFactor is one step of the task digest calculation.
type TaskDigestFactor interface {
	Describe() string
	Adjust(item *TaskDigest, value float64) float64
}

type TitleTaskDigestAdjuster struct {
	Factors map[string]float64
}

var _ TaskDigestFactor = (*TitleTaskDigestAdjuster)(nil)

func (ttda *TitleTaskDigestAdjuster) Describe() string {
	return "by title"
}

func (ttda *TitleTaskDigestAdjuster) Adjust(item *TaskDigest, value float64) float64 {
	factor, ok := ttda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTaskDigestAdjuster struct {
	Percent float64
}

var _ TaskDigestFactor = (*PercentTaskDigestAdjuster)(nil)

func (p *PercentTaskDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskDigestAdjuster) Adjust(item *TaskDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TaskDigestDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ TaskDigestFactor = (*TaskDigestDurationMinutesOffsetAdjuster)(nil)

func (tddmoa *TaskDigestDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", tddmoa.Weight)
}

func (tddmoa *TaskDigestDurationMinutesOffsetAdjuster) Adjust(item *TaskDigest, value float64) float64 {
	return value + float64(item.DurationMinutes)*tddmoa.Weight
}

type FlaggedTaskDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskDigestFactor = (*FlaggedTaskDigestAdjuster)(nil)

func (f *FlaggedTaskDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskDigestAdjuster) Adjust(item *TaskDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TaskDigestEngine runs the task digest steps in order and keeps a trace of each.
type TaskDigestEngine struct {
	Steps   []TaskDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tde *TaskDigestEngine) Run(item *TaskDigest) float64 {
	current := item.MeasuredValue()
	tde.Trace = []string{}
	for _, step := range tde.Steps {
		next := step.Adjust(item, current)
		tde.Trace = append(tde.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tde.Floor, tde.Ceiling)
}

func (tde *TaskDigestEngine) Explain() string {
	return strings.Join(tde.Trace, "\n")
}

func (tde *TaskDigestEngine) EvaluateAll(items []*TaskDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tde.Run(item)
	}
	return results
}

func DefaultTaskDigestEngine(flagsValue *flags.Registry) *TaskDigestEngine {
	return &TaskDigestEngine{
		Steps: []TaskDigestFactor{
			&TitleTaskDigestAdjuster{Factors: map[string]float64{"retail": 0.85, "east": 1.12, "west": 1.17}},
			&PercentTaskDigestAdjuster{Percent: 21.2},
			&TaskDigestDurationMinutesOffsetAdjuster{Weight: 1.08},
			&FlaggedTaskDigestAdjuster{Flags: flagsValue, Flag: "task-digest-rolling", Percent: 3.3},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 87803.4,
	}
}

// TaskDigestView how screens and exports show a task digest.
type TaskDigestView struct {
	Code            string
	Title           string
	Name            string
	DurationMinutes string
	Description     string
	StatusLabel     string
}

func ToTaskDigestView(item *TaskDigest) *TaskDigestView {
	return &TaskDigestView{
		Code:            item.Code,
		Title:           text.Truncate(item.Title, 80),
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Description:     item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTaskDigestViews(items []*TaskDigest) []*TaskDigestView {
	views := []*TaskDigestView{}
	for _, item := range items {
		views = append(views, ToTaskDigestView(item))
	}
	return views
}

func SumTaskDigestView(view *TaskDigestView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

// TaskDigestReport totals of task digests by title.
type TaskDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tdr *TaskDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tdr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tdr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tdr *TaskDigestReport) Render() string {
	tableValue := table.NewTable(tdr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tdr.Totals)) {
		total := tdr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tdr.Totals)) {
		total := tdr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tdr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskDigestReport(title string, items []*TaskDigest, clockValue clock.Clock) *TaskDigestReport {
	groups := collections.GroupBy(items, func(entry *TaskDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskDigest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskDigestService moves task digests through their life cycle and keeps a journal of what it did.
type TaskDigestService struct {
	Store     TaskDigestStore
	Validator *TaskDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TaskDigestEngine
}

func (tds *TaskDigestService) note(message string) {
	tds.Journal = append(tds.Journal, fmt.Sprintf("%v %v", tds.Clock.Now(), message))
}

func (tds *TaskDigestService) Open(code string) error {
	item, ok := tds.Store.Find(code)
	if !ok {
		return fmt.Errorf("task digest %v not found", code)
	}
	if err := tds.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TaskDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tds.Store.Save(item)
	tds.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tds *TaskDigestService) Close(code string, reason string) error {
	item, ok := tds.Store.Find(code)
	if !ok {
		return fmt.Errorf("task digest %v not found", code)
	}
	if item.IsTerminal() {
		tds.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TaskDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tds.Store.Save(item)
	tds.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tds *TaskDigestService) Estimate(code string) (float64, error) {
	item, ok := tds.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("task digest %v not found", code)
	}
	result := tds.Engine.Run(item)
	tds.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tds *TaskDigestService) Audit(cutoff int) int {
	changed := 0
	for _, item := range tds.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tds.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tds.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTaskDigestService(store TaskDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *TaskDigestService {
	return &TaskDigestService{
		Store:     store,
		Validator: DefaultTaskDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTaskDigestEngine(flagsValue),
	}
}

// ClassifyTaskDigest names the band a task digest score falls in.
func ClassifyTaskDigest(score float64) string {
	if score < 14.1 {
		return "minimal"
	}
	if score < 19.0 {
		return "elevated"
	}
	if score < 65.7 {
		return "critical"
	}
	return "watch"
}

func TaskDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
