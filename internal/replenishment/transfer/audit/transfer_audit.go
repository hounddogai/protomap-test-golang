// Package audit holds the transfer audit records of replenishment's transfer work, and the rules, stores, and
// calculations around them.
package audit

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

// TransferAuditStatus where a transfer audit is in its life cycle.
type TransferAuditStatus string

const (
	TransferAuditStatusIdle     TransferAuditStatus = "idle"
	TransferAuditStatusWarming  TransferAuditStatus = "warming"
	TransferAuditStatusReady    TransferAuditStatus = "ready"
	TransferAuditStatusDraining TransferAuditStatus = "draining"
	TransferAuditStatusStopped  TransferAuditStatus = "stopped"
)

// TransferAudit is a transfer audit. Its code is unique within a tenant.
type TransferAudit struct {
	Code      string
	Label     string
	Reviewer  string
	Unit      string
	Segment   string
	PromoCode string
	Approved  bool
	Budget    float64
	Status    TransferAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TransferAudit) IsTerminal() bool {
	switch ta.Status {
	case TransferAuditStatusStopped:
		return true
	}
	return false
}

func (ta *TransferAudit) CanMoveTo(next TransferAuditStatus) bool {
	switch ta.Status {
	case TransferAuditStatusIdle:
		return next == TransferAuditStatusReady
	case TransferAuditStatusWarming:
		switch next {
		case TransferAuditStatusStopped:
			return true
		}
		return false
	case TransferAuditStatusReady:
		return next == TransferAuditStatusStopped
	case TransferAuditStatusDraining:
		switch next {
		case TransferAuditStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (ta *TransferAudit) MoveTo(next TransferAuditStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("transfer audit %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	return nil
}

func (ta *TransferAudit) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", ta.Code, ta.Label)
}

func (ta *TransferAudit) MeasuredValue() float64 {
	return ta.Budget
}

func (ta *TransferAudit) Copy() *TransferAudit {
	return &TransferAudit{
		Code:      ta.Code,
		Label:     ta.Label,
		Reviewer:  ta.Reviewer,
		Unit:      ta.Unit,
		Segment:   ta.Segment,
		PromoCode: ta.PromoCode,
		Approved:  ta.Approved,
		Budget:    ta.Budget,
		Status:    ta.Status,
	}
}

func (ta *TransferAudit) GroupKey() string {
	return text.Normalize(ta.Unit)
}

// NewTransferAudit starts a transfer audit in status idle.
func NewTransferAudit(code string, label string) *TransferAudit {
	return &TransferAudit{
		Code:      code,
		Label:     label,
		Reviewer:  "",
		Unit:      "",
		Segment:   "",
		PromoCode: "",
		Approved:  false,
		Budget:    0.0,
		Status:    TransferAuditStatusIdle,
	}
}

// TransferAuditRule is a rule a transfer audit must pass. Check returns its problems, or none.
type TransferAuditRule interface {
	Check(item *TransferAudit) []string
}

type TransferAuditAllowedLabelRule struct {
	Allowed []string
}

var _ TransferAuditRule = (*TransferAuditAllowedLabelRule)(nil)

func (taalr *TransferAuditAllowedLabelRule) Check(item *TransferAudit) []string {
	if len(taalr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(taalr.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type TransferAuditRequiredCodeRule struct {
	Message string
}

var _ TransferAuditRule = (*TransferAuditRequiredCodeRule)(nil)

func (tarcr *TransferAuditRequiredCodeRule) Check(item *TransferAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tarcr.Message}
	}
	return []string{}
}

type TransferAuditUnitLengthRule struct {
	MaxLength int
}

var _ TransferAuditRule = (*TransferAuditUnitLengthRule)(nil)

func (taulr *TransferAuditUnitLengthRule) Check(item *TransferAudit) []string {
	size := len(item.Unit)
	if size > taulr.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, taulr.MaxLength)}
	}
	return []string{}
}

type TransferAuditBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ TransferAuditRule = (*TransferAuditBudgetRangeRule)(nil)

func (tabrr *TransferAuditBudgetRangeRule) Check(item *TransferAudit) []string {
	value := item.Budget
	problems := []string{}
	if value < tabrr.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, tabrr.Min))
	}
	if value > tabrr.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, tabrr.Max))
	}
	return problems
}

type TransferAuditCodePrefixRule struct {
	Prefix string
}

var _ TransferAuditRule = (*TransferAuditCodePrefixRule)(nil)

func (tacpr *TransferAuditCodePrefixRule) Check(item *TransferAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tacpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tacpr.Prefix)}
	}
	return []string{}
}

type TransferAuditLabelLengthRule struct {
	MaxLength int
}

var _ TransferAuditRule = (*TransferAuditLabelLengthRule)(nil)

func (tallr *TransferAuditLabelLengthRule) Check(item *TransferAudit) []string {
	size := len(item.Label)
	if size > tallr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tallr.MaxLength)}
	}
	return []string{}
}

// TransferAuditValidator runs every rule of a transfer audit.
type TransferAuditValidator struct {
	Rules []TransferAuditRule
}

func (tav *TransferAuditValidator) Validate(item *TransferAudit) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tav *TransferAuditValidator) RequireValid(item *TransferAudit) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TransferAuditValidator) ValidateAll(items []*TransferAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferAuditValidator() *TransferAuditValidator {
	return &TransferAuditValidator{
		Rules: []TransferAuditRule{
			&TransferAuditAllowedLabelRule{Allowed: []string{"regional"}},
			&TransferAuditRequiredCodeRule{Message: "transfer audit needs an entry"},
			&TransferAuditUnitLengthRule{MaxLength: 16},
			&TransferAuditBudgetRangeRule{Min: 3.2, Max: 2707.3},
			&TransferAuditCodePrefixRule{Prefix: "X"},
			&TransferAuditLabelLengthRule{MaxLength: 16},
		},
	}
}

// TransferAuditStore keeps transfer audits by code.
type TransferAuditStore interface {
	Find(code string) (*TransferAudit, bool)
	Save(item *TransferAudit)
	Remove(code string) bool
	List() []*TransferAudit
}

// MemoryTransferAuditStore keeps records in memory, in the order they were first saved.
type MemoryTransferAuditStore struct {
	Items map[string]*TransferAudit
	Order []string
}

var _ TransferAuditStore = (*MemoryTransferAuditStore)(nil)

func (m *MemoryTransferAuditStore) Find(code string) (*TransferAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferAuditStore) Save(item *TransferAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferAuditStore) Remove(code string) bool {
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

func (m *MemoryTransferAuditStore) List() []*TransferAudit {
	out := []*TransferAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferAuditStore() TransferAuditStore {
	return &MemoryTransferAuditStore{Items: map[string]*TransferAudit{}, Order: []string{}}
}

// CachedTransferAuditStore serves reads from a short-lived cache in front of another store.
type CachedTransferAuditStore struct {
	Inner  TransferAuditStore
	Cache  *cache.TTLCache[*TransferAudit]
	Hits   int
	Misses int
}

var _ TransferAuditStore = (*CachedTransferAuditStore)(nil)

func (c *CachedTransferAuditStore) Find(code string) (*TransferAudit, bool) {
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

func (c *CachedTransferAuditStore) Save(item *TransferAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferAuditStore) List() []*TransferAudit {
	return c.Inner.List()
}

func NewCachedTransferAuditStore(inner TransferAuditStore, ttl int, clockValue clock.Clock) TransferAuditStore {
	return &CachedTransferAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferAuditQuery selects transfer audits. Empty fields match all.
type TransferAuditQuery struct {
	Unit      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (taq *TransferAuditQuery) Matches(item *TransferAudit) bool {
	if taq.Unit != "" && text.Normalize(item.Unit) != text.Normalize(taq.Unit) {
		return false
	}
	if item.Budget < taq.MinBudget {
		return false
	}
	if len(taq.Statuses) > 0 && !slices.Contains(taq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (taq *TransferAuditQuery) Apply(items []*TransferAudit) []*TransferAudit {
	matched := collections.Filter(items, func(candidate *TransferAudit) bool { return taq.Matches(candidate) })
	if taq.Limit > 0 && len(matched) > taq.Limit {
		return collections.Take(matched, taq.Limit)
	}
	return matched
}

func FindTransferAudits(store TransferAuditStore, query *TransferAuditQuery) []*TransferAudit {
	return query.Apply(store.List())
}

// TransferAuditStep is one step of the transfer audit calculation.
type TransferAuditStep interface {
	Describe() string
	Adjust(item *TransferAudit, value float64) float64
}

type MinimumTransferAuditAdjuster struct {
	Minimum float64
}

var _ TransferAuditStep = (*MinimumTransferAuditAdjuster)(nil)

func (m *MinimumTransferAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferAuditAdjuster) Adjust(item *TransferAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTransferAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferAuditStep = (*FlaggedTransferAuditAdjuster)(nil)

func (f *FlaggedTransferAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferAuditAdjuster) Adjust(item *TransferAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTransferAuditAdjuster struct {
	Step float64
}

var _ TransferAuditStep = (*RoundingTransferAuditAdjuster)(nil)

func (r *RoundingTransferAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferAuditAdjuster) Adjust(item *TransferAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredTransferAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferAuditStep = (*TieredTransferAuditAdjuster)(nil)

func (ttaa *TieredTransferAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttaa.Bounds))
}

func (ttaa *TieredTransferAuditAdjuster) Adjust(item *TransferAudit, value float64) float64 {
	for index := range len(ttaa.Bounds) {
		if value <= ttaa.Bounds[index] && index < len(ttaa.Rates) {
			return value * ttaa.Rates[index]
		}
	}
	return value
}

type CapTransferAuditAdjuster struct {
	Cap float64
}

var _ TransferAuditStep = (*CapTransferAuditAdjuster)(nil)

func (c *CapTransferAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferAuditAdjuster) Adjust(item *TransferAudit, value float64) float64 {
	return min(value, c.Cap)
}

// TransferAuditEngine runs the transfer audit steps in order and keeps a trace of each.
type TransferAuditEngine struct {
	Steps   []TransferAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TransferAuditEngine) Evaluate(item *TransferAudit) float64 {
	current := item.MeasuredValue()
	tae.Trace = []string{}
	for index := range len(tae.Steps) {
		step := tae.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tae.Trace = append(tae.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tae.Floor {
		return tae.Floor
	}
	if current > tae.Ceiling {
		return tae.Ceiling
	}
	return current
}

func (tae *TransferAuditEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TransferAuditEngine) EvaluateAll(items []*TransferAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Evaluate(item)
	}
	return results
}

func DefaultTransferAuditEngine(flagsValue *flags.Registry) *TransferAuditEngine {
	return &TransferAuditEngine{
		Steps: []TransferAuditStep{
			&MinimumTransferAuditAdjuster{Minimum: 18.3},
			&FlaggedTransferAuditAdjuster{Flags: flagsValue, Flag: "transfer-audit-regional", Percent: -1.1},
			&RoundingTransferAuditAdjuster{Step: 0.05},
			&TieredTransferAuditAdjuster{
				Bounds: []float64{641.0, 1545.0, 1627.0, 4856.0},
				Rates:  []float64{1.02, 1.13, 0.88, 0.98},
			},
			&CapTransferAuditAdjuster{Cap: 10590.0},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 40864.7,
	}
}

// TransferAuditView how screens and exports show a transfer audit.
type TransferAuditView struct {
	CodeText      string
	Label         string
	ReviewerText  string
	Unit          string
	Segment       string
	PromoCodeText string
	Approved      string
	Budget        string
	StatusLabel   string
}

func ToTransferAuditView(item *TransferAudit) *TransferAuditView {
	return &TransferAuditView{
		CodeText:      item.Code,
		Label:         item.Label,
		ReviewerText:  item.Reviewer,
		Unit:          text.Truncate(item.Unit, 64),
		Segment:       text.Truncate(item.Segment, 64),
		PromoCodeText: text.Truncate(item.PromoCode, 80),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTransferAuditViews(items []*TransferAudit) []*TransferAuditView {
	views := []*TransferAuditView{}
	for _, item := range items {
		views = append(views, ToTransferAuditView(item))
	}
	return views
}

func SumTransferAuditView(view *TransferAuditView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

// TransferAuditReport totals of transfer audits by unit.
type TransferAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TransferAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TransferAuditReport) Render() string {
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

func BuildTransferAuditReport(title string, items []*TransferAudit, clockValue clock.Clock) *TransferAuditReport {
	groups := collections.GroupBy(items, func(entry *TransferAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferAudit) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferAuditManager moves transfer audits through their life cycle and keeps a journal of what it did.
type TransferAuditManager struct {
	Store     TransferAuditStore
	Validator *TransferAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferAuditEngine
}

func (tam *TransferAuditManager) note(message string) {
	tam.Journal = append(tam.Journal, fmt.Sprintf("%v %v", tam.Clock.Now(), message))
}

func (tam *TransferAuditManager) Start(code string) error {
	item, ok := tam.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer audit %v not found", code)
	}
	if err := tam.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferAuditStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tam.Store.Save(item)
	tam.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tam *TransferAuditManager) Settle(code string, reason string) error {
	item, ok := tam.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer audit %v not found", code)
	}
	if item.IsTerminal() {
		tam.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferAuditStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tam.Store.Save(item)
	tam.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tam *TransferAuditManager) Score(code string) (float64, error) {
	item, ok := tam.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer audit %v not found", code)
	}
	result := tam.Engine.Evaluate(item)
	tam.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tam *TransferAuditManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range tam.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tam.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tam.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferAuditManager(store TransferAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferAuditManager {
	return &TransferAuditManager{
		Store:     store,
		Validator: DefaultTransferAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferAuditEngine(flagsValue),
	}
}

func TransferAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyTransferAudit names the band a transfer audit score falls in.
func ClassifyTransferAudit(score float64) string {
	if score < 23.5 {
		return "low"
	}
	if score < 26.1 {
		return "ok"
	}
	if score < 51.3 {
		return "minimal"
	}
	if score < 52.3 {
		return "high"
	}
	return "critical"
}

func TransferAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// TransferAuditBudgetFit counts how many amounts fit in a budget of 74824.0, in order.
func TransferAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74824.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
