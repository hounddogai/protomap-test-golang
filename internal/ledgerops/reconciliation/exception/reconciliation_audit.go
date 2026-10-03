package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationAuditStatus where a reconciliation audit is in its life cycle.
type ReconciliationAuditStatus string

const (
	ReconciliationAuditStatusNew     ReconciliationAuditStatus = "new"
	ReconciliationAuditStatusQueued  ReconciliationAuditStatus = "queued"
	ReconciliationAuditStatusRunning ReconciliationAuditStatus = "running"
	ReconciliationAuditStatusDone    ReconciliationAuditStatus = "done"
	ReconciliationAuditStatusFailed  ReconciliationAuditStatus = "failed"
)

// ReconciliationAudit is a reconciliation audit. Its code is unique within a tenant.
type ReconciliationAudit struct {
	Code       string
	Title      string
	Country    string
	Score      float64
	Unit       string
	StoreID    string
	WindowDays int
	Status     ReconciliationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationAudit) IsTerminal() bool {
	switch r.Status {
	case ReconciliationAuditStatusFailed:
		return true
	}
	return false
}

func (r *ReconciliationAudit) CanMoveTo(next ReconciliationAuditStatus) bool {
	switch r.Status {
	case ReconciliationAuditStatusNew:
		return next == ReconciliationAuditStatusRunning || next == ReconciliationAuditStatusFailed
	case ReconciliationAuditStatusQueued:
		return next == ReconciliationAuditStatusDone || next == ReconciliationAuditStatusFailed
	case ReconciliationAuditStatusRunning:
		switch next {
		case ReconciliationAuditStatusDone, ReconciliationAuditStatusFailed:
			return true
		}
		return false
	case ReconciliationAuditStatusDone:
		return next == ReconciliationAuditStatusFailed
	}
	return false
}

func (r *ReconciliationAudit) MoveTo(next ReconciliationAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationAudit) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *ReconciliationAudit) ProjectedValue() float64 {
	return math.Round((r.Score-float64(r.WindowDays))*100) / 100
}

func (r *ReconciliationAudit) Copy() *ReconciliationAudit {
	return &ReconciliationAudit{
		Code:       r.Code,
		Title:      r.Title,
		Country:    r.Country,
		Score:      r.Score,
		Unit:       r.Unit,
		StoreID:    r.StoreID,
		WindowDays: r.WindowDays,
		Status:     r.Status,
	}
}

func (r *ReconciliationAudit) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewReconciliationAudit starts a reconciliation audit in status new.
func NewReconciliationAudit(code string, title string) *ReconciliationAudit {
	return &ReconciliationAudit{
		Code:       code,
		Title:      title,
		Country:    "",
		Score:      0.0,
		Unit:       "",
		StoreID:    "",
		WindowDays: 0,
		Status:     ReconciliationAuditStatusNew,
	}
}

// ReconciliationAuditRule is a rule a reconciliation audit must pass. Check returns its problems, or none.
type ReconciliationAuditRule interface {
	Check(item *ReconciliationAudit) []string
}

type ReconciliationAuditCountryLengthRule struct {
	MaxLength int
}

var _ ReconciliationAuditRule = (*ReconciliationAuditCountryLengthRule)(nil)

func (r *ReconciliationAuditCountryLengthRule) Check(item *ReconciliationAudit) []string {
	size := len(item.Country)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAuditAllowedTitleRule struct {
	Allowed []string
}

var _ ReconciliationAuditRule = (*ReconciliationAuditAllowedTitleRule)(nil)

func (r *ReconciliationAuditAllowedTitleRule) Check(item *ReconciliationAudit) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type ReconciliationAuditRequiredCodeRule struct {
	Message string
}

var _ ReconciliationAuditRule = (*ReconciliationAuditRequiredCodeRule)(nil)

func (r *ReconciliationAuditRequiredCodeRule) Check(item *ReconciliationAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationAuditTitleLengthRule struct {
	MaxLength int
}

var _ ReconciliationAuditRule = (*ReconciliationAuditTitleLengthRule)(nil)

func (r *ReconciliationAuditTitleLengthRule) Check(item *ReconciliationAudit) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAuditRequiredUnitRule struct {
	Message string
}

var _ ReconciliationAuditRule = (*ReconciliationAuditRequiredUnitRule)(nil)

func (r *ReconciliationAuditRequiredUnitRule) Check(item *ReconciliationAudit) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationAuditValidator runs every rule of a reconciliation audit.
type ReconciliationAuditValidator struct {
	Rules []ReconciliationAuditRule
}

func (r *ReconciliationAuditValidator) Validate(item *ReconciliationAudit) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationAuditValidator) RequireValid(item *ReconciliationAudit) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationAuditValidator) ValidateAll(items []*ReconciliationAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationAuditValidator() *ReconciliationAuditValidator {
	return &ReconciliationAuditValidator{
		Rules: []ReconciliationAuditRule{
			&ReconciliationAuditCountryLengthRule{MaxLength: 1000},
			&ReconciliationAuditAllowedTitleRule{Allowed: []string{"primary", "scheduled"}},
			&ReconciliationAuditRequiredCodeRule{Message: "reconciliation audit needs a value"},
			&ReconciliationAuditTitleLengthRule{MaxLength: 255},
			&ReconciliationAuditRequiredUnitRule{Message: "reconciliation audit needs an entry"},
		},
	}
}

// ReconciliationAuditStore keeps reconciliation audits by code.
type ReconciliationAuditStore interface {
	Find(code string) (*ReconciliationAudit, bool)
	Save(item *ReconciliationAudit)
	Remove(code string) bool
	List() []*ReconciliationAudit
}

// MemoryReconciliationAuditStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationAuditStore struct {
	Items map[string]*ReconciliationAudit
	Order []string
}

var _ ReconciliationAuditStore = (*MemoryReconciliationAuditStore)(nil)

func (m *MemoryReconciliationAuditStore) Find(code string) (*ReconciliationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationAuditStore) Save(item *ReconciliationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationAuditStore) Remove(code string) bool {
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

func (m *MemoryReconciliationAuditStore) List() []*ReconciliationAudit {
	out := []*ReconciliationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationAuditStore() ReconciliationAuditStore {
	return &MemoryReconciliationAuditStore{Items: map[string]*ReconciliationAudit{}, Order: []string{}}
}

// CachedReconciliationAuditStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationAuditStore struct {
	Inner  ReconciliationAuditStore
	Cache  *cache.TTLCache[*ReconciliationAudit]
	Hits   int
	Misses int
}

var _ ReconciliationAuditStore = (*CachedReconciliationAuditStore)(nil)

func (c *CachedReconciliationAuditStore) Find(code string) (*ReconciliationAudit, bool) {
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

func (c *CachedReconciliationAuditStore) Save(item *ReconciliationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationAuditStore) List() []*ReconciliationAudit {
	return c.Inner.List()
}

func NewCachedReconciliationAuditStore(inner ReconciliationAuditStore, ttl int, clockValue clock.Clock) ReconciliationAuditStore {
	return &CachedReconciliationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationAuditQuery selects reconciliation audits. Empty fields match all.
type ReconciliationAuditQuery struct {
	Country       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *ReconciliationAuditQuery) Matches(item *ReconciliationAudit) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationAuditQuery) Apply(items []*ReconciliationAudit) []*ReconciliationAudit {
	matched := collections.Filter(items, func(candidate *ReconciliationAudit) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationAudits(store ReconciliationAuditStore, query *ReconciliationAuditQuery) []*ReconciliationAudit {
	return query.Apply(store.List())
}

// ReconciliationAuditAdjuster is one step of the reconciliation audit calculation.
type ReconciliationAuditAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationAudit, value float64) float64
}

type CapReconciliationAuditAdjuster struct {
	Cap float64
}

var _ ReconciliationAuditAdjuster = (*CapReconciliationAuditAdjuster)(nil)

func (c *CapReconciliationAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationAuditAdjuster) Adjust(item *ReconciliationAudit, value float64) float64 {
	return min(value, c.Cap)
}

type TieredReconciliationAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationAuditAdjuster = (*TieredReconciliationAuditAdjuster)(nil)

func (traa *TieredReconciliationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(traa.Bounds))
}

func (traa *TieredReconciliationAuditAdjuster) Adjust(item *ReconciliationAudit, value float64) float64 {
	for index := range len(traa.Bounds) {
		if value <= traa.Bounds[index] && index < len(traa.Rates) {
			return value * traa.Rates[index]
		}
	}
	return value
}

type ReconciliationAuditWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationAuditAdjuster = (*ReconciliationAuditWindowDaysOffsetAdjuster)(nil)

func (r *ReconciliationAuditWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", r.Weight)
}

func (r *ReconciliationAuditWindowDaysOffsetAdjuster) Adjust(item *ReconciliationAudit, value float64) float64 {
	return value + float64(item.WindowDays)*r.Weight
}

type FlaggedReconciliationAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationAuditAdjuster = (*FlaggedReconciliationAuditAdjuster)(nil)

func (f *FlaggedReconciliationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationAuditAdjuster) Adjust(item *ReconciliationAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ReconciliationAuditEngine runs the reconciliation audit steps in order and keeps a trace of each.
type ReconciliationAuditEngine struct {
	Steps   []ReconciliationAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationAuditEngine) Evaluate(item *ReconciliationAudit) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationAuditEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationAuditEngine) EvaluateAll(items []*ReconciliationAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultReconciliationAuditEngine(flagsValue *flags.Registry) *ReconciliationAuditEngine {
	return &ReconciliationAuditEngine{
		Steps: []ReconciliationAuditAdjuster{
			&CapReconciliationAuditAdjuster{Cap: 14059.0},
			&TieredReconciliationAuditAdjuster{
				Bounds: []float64{6498.0, 6550.0, 8240.0},
				Rates:  []float64{1.2, 1.19, 1.16},
			},
			&ReconciliationAuditWindowDaysOffsetAdjuster{Weight: 1.19},
			&FlaggedReconciliationAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-audit-legacy",
				Percent: -1.0,
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 3424.2,
	}
}

// ReconciliationAuditView how screens and exports show a reconciliation audit.
type ReconciliationAuditView struct {
	Code           string
	TitleText      string
	CountryText    string
	Score          string
	UnitText       string
	StoreIDText    string
	WindowDaysText string
	StatusLabel    string
}

func ToReconciliationAuditView(item *ReconciliationAudit) *ReconciliationAuditView {
	return &ReconciliationAuditView{
		Code:           item.Code,
		TitleText:      item.Title,
		CountryText:    text.Truncate(item.Country, 64),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		UnitText:       item.Unit,
		StoreIDText:    item.StoreID,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationAuditViews(items []*ReconciliationAudit) []*ReconciliationAuditView {
	views := []*ReconciliationAuditView{}
	for _, item := range items {
		views = append(views, ToReconciliationAuditView(item))
	}
	return views
}

func SumReconciliationAuditView(view *ReconciliationAuditView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedScore + float64(parsedWindowDays), nil
}

// ReconciliationAuditReport totals of reconciliation audits by country.
type ReconciliationAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationAuditReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationAuditReport(title string, items []*ReconciliationAudit, clockValue clock.Clock) *ReconciliationAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ReconciliationAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationAuditWorkflow moves reconciliation audits through their life cycle and keeps a journal of
// what it did.
type ReconciliationAuditWorkflow struct {
	Store     ReconciliationAuditStore
	Validator *ReconciliationAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationAuditEngine
}

func (r *ReconciliationAuditWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationAuditWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation audit %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationAuditStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *ReconciliationAuditWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation audit %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationAuditStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *ReconciliationAuditWorkflow) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation audit %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationAuditWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationAuditWorkflow(store ReconciliationAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *ReconciliationAuditWorkflow {
	return &ReconciliationAuditWorkflow{
		Store:     store,
		Validator: DefaultReconciliationAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationAuditEngine(flagsValue),
	}
}

// ReconciliationAuditBudgetFit counts how many amounts fit in a budget of 66831.0, in order.
func ReconciliationAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66831.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ReconciliationAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeReconciliationAudit runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationAudit() int {
	policy := retry.DefaultPolicy("reconciliation-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeReconciliationAuditCode puts a reconciliation audit code in its canonical RA- form.
func NormalizeReconciliationAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RA-") {
		return clean
	}
	return fmt.Sprintf("RA-%v", strings.ReplaceAll(clean, " ", "-"))
}
