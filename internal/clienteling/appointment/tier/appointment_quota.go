package tier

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

// AppointmentQuotaStatus where a appointment quota is in its life cycle.
type AppointmentQuotaStatus string

const (
	AppointmentQuotaStatusOpen     AppointmentQuotaStatus = "open"
	AppointmentQuotaStatusInReview AppointmentQuotaStatus = "in_review"
	AppointmentQuotaStatusResolved AppointmentQuotaStatus = "resolved"
	AppointmentQuotaStatusReopened AppointmentQuotaStatus = "reopened"
	AppointmentQuotaStatusArchived AppointmentQuotaStatus = "archived"
)

// AppointmentQuota is a appointment quota as the appointment team keeps it.
type AppointmentQuota struct {
	Code       string
	Title      string
	UpdatedAt  int
	Threshold  float64
	FloorValue float64
	Approved   bool
	Active     bool
	Status     AppointmentQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentQuota) IsTerminal() bool {
	switch a.Status {
	case AppointmentQuotaStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentQuota) CanMoveTo(next AppointmentQuotaStatus) bool {
	switch a.Status {
	case AppointmentQuotaStatusOpen:
		switch next {
		case AppointmentQuotaStatusResolved:
			return true
		}
		return false
	case AppointmentQuotaStatusInReview:
		return next == AppointmentQuotaStatusReopened
	case AppointmentQuotaStatusResolved:
		return next == AppointmentQuotaStatusReopened
	case AppointmentQuotaStatusReopened:
		return next == AppointmentQuotaStatusArchived
	}
	return false
}

func (a *AppointmentQuota) MoveTo(next AppointmentQuotaStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment quota %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentQuota) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AppointmentQuota) AdjustedVolume() float64 {
	return math.Round((a.FloorValue-float64(a.UpdatedAt))*100) / 100
}

func (a *AppointmentQuota) Copy() *AppointmentQuota {
	return &AppointmentQuota{
		Code:       a.Code,
		Title:      a.Title,
		UpdatedAt:  a.UpdatedAt,
		Threshold:  a.Threshold,
		FloorValue: a.FloorValue,
		Approved:   a.Approved,
		Active:     a.Active,
		Status:     a.Status,
	}
}

func (a *AppointmentQuota) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAppointmentQuota starts a appointment quota in status open.
func NewAppointmentQuota(code string, title string) *AppointmentQuota {
	return &AppointmentQuota{
		Code:       code,
		Title:      title,
		UpdatedAt:  0,
		Threshold:  0.0,
		FloorValue: 0.0,
		Approved:   false,
		Active:     false,
		Status:     AppointmentQuotaStatusOpen,
	}
}

// AppointmentQuotaRule is a rule a appointment quota must pass. Check returns its problems, or none.
type AppointmentQuotaRule interface {
	Check(item *AppointmentQuota) []string
}

type AppointmentQuotaCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentQuotaRule = (*AppointmentQuotaCodeLengthRule)(nil)

func (a *AppointmentQuotaCodeLengthRule) Check(item *AppointmentQuota) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentQuotaCodePrefixRule struct {
	Prefix string
}

var _ AppointmentQuotaRule = (*AppointmentQuotaCodePrefixRule)(nil)

func (a *AppointmentQuotaCodePrefixRule) Check(item *AppointmentQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentQuotaFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentQuotaRule = (*AppointmentQuotaFloorValueRangeRule)(nil)

func (a *AppointmentQuotaFloorValueRangeRule) Check(item *AppointmentQuota) []string {
	value := item.FloorValue
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AppointmentQuotaValidator runs every rule of a appointment quota.
type AppointmentQuotaValidator struct {
	Rules []AppointmentQuotaRule
}

func (a *AppointmentQuotaValidator) Validate(item *AppointmentQuota) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentQuotaValidator) RequireValid(item *AppointmentQuota) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentQuotaValidator) ValidateAll(items []*AppointmentQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentQuotaValidator() *AppointmentQuotaValidator {
	return &AppointmentQuotaValidator{
		Rules: []AppointmentQuotaRule{
			&AppointmentQuotaCodeLengthRule{MaxLength: 32},
			&AppointmentQuotaCodePrefixRule{Prefix: "X"},
			&AppointmentQuotaFloorValueRangeRule{Min: 6.9, Max: 1868.1},
		},
	}
}

// AppointmentQuotaStore keeps appointment quotas by code.
type AppointmentQuotaStore interface {
	Find(code string) (*AppointmentQuota, bool)
	Save(item *AppointmentQuota)
	Remove(code string) bool
	List() []*AppointmentQuota
}

// MemoryAppointmentQuotaStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentQuotaStore struct {
	Items map[string]*AppointmentQuota
	Order []string
}

var _ AppointmentQuotaStore = (*MemoryAppointmentQuotaStore)(nil)

func (m *MemoryAppointmentQuotaStore) Find(code string) (*AppointmentQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentQuotaStore) Save(item *AppointmentQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentQuotaStore) Remove(code string) bool {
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

func (m *MemoryAppointmentQuotaStore) List() []*AppointmentQuota {
	out := []*AppointmentQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentQuotaStore() AppointmentQuotaStore {
	return &MemoryAppointmentQuotaStore{Items: map[string]*AppointmentQuota{}, Order: []string{}}
}

// CachedAppointmentQuotaStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentQuotaStore struct {
	Inner  AppointmentQuotaStore
	Cache  *cache.TTLCache[*AppointmentQuota]
	Hits   int
	Misses int
}

var _ AppointmentQuotaStore = (*CachedAppointmentQuotaStore)(nil)

func (c *CachedAppointmentQuotaStore) Find(code string) (*AppointmentQuota, bool) {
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

func (c *CachedAppointmentQuotaStore) Save(item *AppointmentQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentQuotaStore) List() []*AppointmentQuota {
	return c.Inner.List()
}

func NewCachedAppointmentQuotaStore(inner AppointmentQuotaStore, ttl int, clockValue clock.Clock) AppointmentQuotaStore {
	return &CachedAppointmentQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentQuota](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentQuotaQuery selects appointment quotas. Empty fields match all.
type AppointmentQuotaQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (a *AppointmentQuotaQuery) Matches(item *AppointmentQuota) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Threshold < a.MinThreshold {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentQuotaQuery) Apply(items []*AppointmentQuota) []*AppointmentQuota {
	matched := collections.Filter(items, func(candidate *AppointmentQuota) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentQuotas(store AppointmentQuotaStore, query *AppointmentQuotaQuery) []*AppointmentQuota {
	return query.Apply(store.List())
}

// AppointmentQuotaAdjuster is one step of the appointment quota calculation.
type AppointmentQuotaAdjuster interface {
	Describe() string
	Adjust(item *AppointmentQuota, value float64) float64
}

type TieredAppointmentQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentQuotaAdjuster = (*TieredAppointmentQuotaAdjuster)(nil)

func (taqa *TieredAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taqa.Bounds))
}

func (taqa *TieredAppointmentQuotaAdjuster) Adjust(item *AppointmentQuota, value float64) float64 {
	for index := range len(taqa.Bounds) {
		if value <= taqa.Bounds[index] && index < len(taqa.Rates) {
			return value * taqa.Rates[index]
		}
	}
	return value
}

type CapAppointmentQuotaAdjuster struct {
	Cap float64
}

var _ AppointmentQuotaAdjuster = (*CapAppointmentQuotaAdjuster)(nil)

func (c *CapAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentQuotaAdjuster) Adjust(item *AppointmentQuota, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAppointmentQuotaAdjuster struct {
	Step float64
}

var _ AppointmentQuotaAdjuster = (*RoundingAppointmentQuotaAdjuster)(nil)

func (r *RoundingAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentQuotaAdjuster) Adjust(item *AppointmentQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAppointmentQuotaAdjuster struct {
	Minimum float64
}

var _ AppointmentQuotaAdjuster = (*MinimumAppointmentQuotaAdjuster)(nil)

func (m *MinimumAppointmentQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentQuotaAdjuster) Adjust(item *AppointmentQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AppointmentQuotaEngine runs the appointment quota steps in order and keeps a trace of each.
type AppointmentQuotaEngine struct {
	Steps   []AppointmentQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentQuotaEngine) Evaluate(item *AppointmentQuota) float64 {
	current := item.AdjustedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentQuotaEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentQuotaEngine) EvaluateAll(items []*AppointmentQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentQuotaEngine() *AppointmentQuotaEngine {
	return &AppointmentQuotaEngine{
		Steps: []AppointmentQuotaAdjuster{
			&TieredAppointmentQuotaAdjuster{Bounds: []float64{9403.0, 9508.0}, Rates: []float64{1.16, 1.15}},
			&CapAppointmentQuotaAdjuster{Cap: 17397.0},
			&RoundingAppointmentQuotaAdjuster{Step: 0.5},
			&MinimumAppointmentQuotaAdjuster{Minimum: 31.1},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 33138.9,
	}
}

// AppointmentQuotaView how screens and exports show a appointment quota.
type AppointmentQuotaView struct {
	Code        string
	Title       string
	UpdatedAt   string
	Threshold   string
	FloorValue  string
	Approved    string
	Active      string
	StatusLabel string
}

func ToAppointmentQuotaView(item *AppointmentQuota) *AppointmentQuotaView {
	return &AppointmentQuotaView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 64),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Approved:    fmt.Sprintf("%v", item.Approved),
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentQuotaViews(items []*AppointmentQuota) []*AppointmentQuotaView {
	views := []*AppointmentQuotaView{}
	for _, item := range items {
		views = append(views, ToAppointmentQuotaView(item))
	}
	return views
}

func SumAppointmentQuotaView(view *AppointmentQuotaView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedThreshold + parsedFloorValue, nil
}

// AppointmentQuotaReport totals of appointment quotas by title.
type AppointmentQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentQuotaReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAppointmentQuotaReport(title string, items []*AppointmentQuota, clockValue clock.Clock) *AppointmentQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &AppointmentQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AppointmentQuotaWorkflow moves appointment quotas through their life cycle and keeps a journal of what it
// did.
type AppointmentQuotaWorkflow struct {
	Store     AppointmentQuotaStore
	Validator *AppointmentQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentQuotaEngine
}

func (a *AppointmentQuotaWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentQuotaWorkflow) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment quota %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentQuotaStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AppointmentQuotaWorkflow) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment quota %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentQuotaStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AppointmentQuotaWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment quota %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentQuotaWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentQuotaWorkflow(store AppointmentQuotaStore, clockValue clock.Clock) *AppointmentQuotaWorkflow {
	return &AppointmentQuotaWorkflow{
		Store:     store,
		Validator: DefaultAppointmentQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentQuotaEngine(),
	}
}

func MergeAppointmentQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AppointmentQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// NormalizeAppointmentQuotaCode puts a appointment quota code in its canonical AQ- form.
func NormalizeAppointmentQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AQ-") {
		return clean
	}
	return fmt.Sprintf("AQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
