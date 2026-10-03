package aisleslot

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

// EndlessAisleQuotaStatus where a endless aisle quota is in its life cycle.
type EndlessAisleQuotaStatus string

const (
	EndlessAisleQuotaStatusOpen     EndlessAisleQuotaStatus = "open"
	EndlessAisleQuotaStatusInReview EndlessAisleQuotaStatus = "in_review"
	EndlessAisleQuotaStatusResolved EndlessAisleQuotaStatus = "resolved"
	EndlessAisleQuotaStatusReopened EndlessAisleQuotaStatus = "reopened"
	EndlessAisleQuotaStatusArchived EndlessAisleQuotaStatus = "archived"
)

// EndlessAisleQuota is a endless aisle quota as the endless aisle team keeps it.
type EndlessAisleQuota struct {
	Code         string
	Name         string
	Revision     int
	Aisle        string
	Ceiling      float64
	DiscountRate float64
	Brand        string
	Tags         []string
	Status       EndlessAisleQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleQuota) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleQuotaStatusArchived:
		return true
	}
	return false
}

func (e *EndlessAisleQuota) CanMoveTo(next EndlessAisleQuotaStatus) bool {
	switch e.Status {
	case EndlessAisleQuotaStatusOpen:
		return next == EndlessAisleQuotaStatusResolved || next == EndlessAisleQuotaStatusArchived
	case EndlessAisleQuotaStatusInReview:
		return next == EndlessAisleQuotaStatusResolved || next == EndlessAisleQuotaStatusReopened
	case EndlessAisleQuotaStatusResolved:
		return next == EndlessAisleQuotaStatusArchived
	case EndlessAisleQuotaStatusReopened:
		switch next {
		case EndlessAisleQuotaStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleQuota) MoveTo(next EndlessAisleQuotaStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle quota %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Revision += 1
	return nil
}

func (e *EndlessAisleQuota) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *EndlessAisleQuota) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *EndlessAisleQuota) ProjectedExposure() float64 {
	return math.Round(e.DiscountRate*e.Ceiling*100) / 100
}

func (e *EndlessAisleQuota) Copy() *EndlessAisleQuota {
	return &EndlessAisleQuota{
		Code:         e.Code,
		Name:         e.Name,
		Revision:     e.Revision,
		Aisle:        e.Aisle,
		Ceiling:      e.Ceiling,
		DiscountRate: e.DiscountRate,
		Brand:        e.Brand,
		Tags:         e.Tags,
		Status:       e.Status,
	}
}

func (e *EndlessAisleQuota) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleQuota starts a endless aisle quota in status open.
func NewEndlessAisleQuota(code string, name string) *EndlessAisleQuota {
	return &EndlessAisleQuota{
		Code:         code,
		Name:         name,
		Revision:     0,
		Aisle:        "",
		Ceiling:      0.0,
		DiscountRate: 0.0,
		Brand:        "",
		Tags:         []string{},
		Status:       EndlessAisleQuotaStatusOpen,
	}
}

// EndlessAisleQuotaRule is a rule a endless aisle quota must pass. Check returns its problems, or none.
type EndlessAisleQuotaRule interface {
	Check(item *EndlessAisleQuota) []string
}

type EndlessAisleQuotaRequiredBrandRule struct {
	Message string
}

var _ EndlessAisleQuotaRule = (*EndlessAisleQuotaRequiredBrandRule)(nil)

func (e *EndlessAisleQuotaRequiredBrandRule) Check(item *EndlessAisleQuota) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleQuotaAisleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleQuotaRule = (*EndlessAisleQuotaAisleLengthRule)(nil)

func (e *EndlessAisleQuotaAisleLengthRule) Check(item *EndlessAisleQuota) []string {
	size := len(item.Aisle)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleQuotaCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleQuotaRule = (*EndlessAisleQuotaCodeLengthRule)(nil)

func (e *EndlessAisleQuotaCodeLengthRule) Check(item *EndlessAisleQuota) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleQuotaBrandLengthRule struct {
	MaxLength int
}

var _ EndlessAisleQuotaRule = (*EndlessAisleQuotaBrandLengthRule)(nil)

func (e *EndlessAisleQuotaBrandLengthRule) Check(item *EndlessAisleQuota) []string {
	size := len(item.Brand)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleQuotaCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleQuotaRule = (*EndlessAisleQuotaCodePrefixRule)(nil)

func (e *EndlessAisleQuotaCodePrefixRule) Check(item *EndlessAisleQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

// EndlessAisleQuotaValidator runs every rule of a endless aisle quota.
type EndlessAisleQuotaValidator struct {
	Rules []EndlessAisleQuotaRule
}

func (e *EndlessAisleQuotaValidator) Validate(item *EndlessAisleQuota) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleQuotaValidator) RequireValid(item *EndlessAisleQuota) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleQuotaValidator) ValidateAll(items []*EndlessAisleQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleQuotaValidator() *EndlessAisleQuotaValidator {
	return &EndlessAisleQuotaValidator{
		Rules: []EndlessAisleQuotaRule{
			&EndlessAisleQuotaRequiredBrandRule{Message: "endless aisle quota needs this field"},
			&EndlessAisleQuotaAisleLengthRule{MaxLength: 1000},
			&EndlessAisleQuotaCodeLengthRule{MaxLength: 64},
			&EndlessAisleQuotaBrandLengthRule{MaxLength: 1000},
			&EndlessAisleQuotaCodePrefixRule{Prefix: "Q"},
		},
	}
}

// EndlessAisleQuotaStore keeps endless aisle quotas by code.
type EndlessAisleQuotaStore interface {
	Find(code string) (*EndlessAisleQuota, bool)
	Save(item *EndlessAisleQuota)
	Remove(code string) bool
	List() []*EndlessAisleQuota
}

// MemoryEndlessAisleQuotaStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleQuotaStore struct {
	Items map[string]*EndlessAisleQuota
	Order []string
}

var _ EndlessAisleQuotaStore = (*MemoryEndlessAisleQuotaStore)(nil)

func (m *MemoryEndlessAisleQuotaStore) Find(code string) (*EndlessAisleQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleQuotaStore) Save(item *EndlessAisleQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleQuotaStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleQuotaStore) List() []*EndlessAisleQuota {
	out := []*EndlessAisleQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleQuotaStore() EndlessAisleQuotaStore {
	return &MemoryEndlessAisleQuotaStore{Items: map[string]*EndlessAisleQuota{}, Order: []string{}}
}

// CachedEndlessAisleQuotaStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleQuotaStore struct {
	Inner  EndlessAisleQuotaStore
	Cache  *cache.TTLCache[*EndlessAisleQuota]
	Hits   int
	Misses int
}

var _ EndlessAisleQuotaStore = (*CachedEndlessAisleQuotaStore)(nil)

func (c *CachedEndlessAisleQuotaStore) Find(code string) (*EndlessAisleQuota, bool) {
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

func (c *CachedEndlessAisleQuotaStore) Save(item *EndlessAisleQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleQuotaStore) List() []*EndlessAisleQuota {
	return c.Inner.List()
}

func NewCachedEndlessAisleQuotaStore(inner EndlessAisleQuotaStore, ttl int, clockValue clock.Clock) EndlessAisleQuotaStore {
	return &CachedEndlessAisleQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleQuotaQuery selects endless aisle quotas. Empty fields match all.
type EndlessAisleQuotaQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (e *EndlessAisleQuotaQuery) Matches(item *EndlessAisleQuota) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.DiscountRate < e.MinDiscountRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleQuotaQuery) Apply(items []*EndlessAisleQuota) []*EndlessAisleQuota {
	matched := collections.Filter(items, func(candidate *EndlessAisleQuota) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleQuotas(store EndlessAisleQuotaStore, query *EndlessAisleQuotaQuery) []*EndlessAisleQuota {
	return query.Apply(store.List())
}

// EndlessAisleQuotaFactor is one step of the endless aisle quota calculation.
type EndlessAisleQuotaFactor interface {
	Describe() string
	Adjust(item *EndlessAisleQuota, value float64) float64
}

type FlaggedEndlessAisleQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleQuotaFactor = (*FlaggedEndlessAisleQuotaAdjuster)(nil)

func (f *FlaggedEndlessAisleQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumEndlessAisleQuotaAdjuster struct {
	Minimum float64
}

var _ EndlessAisleQuotaFactor = (*MinimumEndlessAisleQuotaAdjuster)(nil)

func (m *MinimumEndlessAisleQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentEndlessAisleQuotaAdjuster struct {
	Percent float64
}

var _ EndlessAisleQuotaFactor = (*PercentEndlessAisleQuotaAdjuster)(nil)

func (p *PercentEndlessAisleQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingEndlessAisleQuotaAdjuster struct {
	Step float64
}

var _ EndlessAisleQuotaFactor = (*RoundingEndlessAisleQuotaAdjuster)(nil)

func (r *RoundingEndlessAisleQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapEndlessAisleQuotaAdjuster struct {
	Cap float64
}

var _ EndlessAisleQuotaFactor = (*CapEndlessAisleQuotaAdjuster)(nil)

func (c *CapEndlessAisleQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	return min(value, c.Cap)
}

type NameEndlessAisleQuotaAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleQuotaFactor = (*NameEndlessAisleQuotaAdjuster)(nil)

func (n *NameEndlessAisleQuotaAdjuster) Describe() string {
	return "by name"
}

func (n *NameEndlessAisleQuotaAdjuster) Adjust(item *EndlessAisleQuota, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// EndlessAisleQuotaEngine runs the endless aisle quota steps in order and keeps a trace of each.
type EndlessAisleQuotaEngine struct {
	Steps   []EndlessAisleQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleQuotaEngine) Run(item *EndlessAisleQuota) float64 {
	current := item.ProjectedExposure()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleQuotaEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleQuotaEngine) EvaluateAll(items []*EndlessAisleQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleQuotaEngine(flagsValue *flags.Registry) *EndlessAisleQuotaEngine {
	return &EndlessAisleQuotaEngine{
		Steps: []EndlessAisleQuotaFactor{
			&FlaggedEndlessAisleQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-quota-capped",
				Percent: -5.3,
			},
			&MinimumEndlessAisleQuotaAdjuster{Minimum: 39.5},
			&PercentEndlessAisleQuotaAdjuster{Percent: 15.2},
			&RoundingEndlessAisleQuotaAdjuster{Step: 0.1},
			&CapEndlessAisleQuotaAdjuster{Cap: 34773.0},
			&NameEndlessAisleQuotaAdjuster{Factors: map[string]float64{"west": 1.14, "online": 1.39}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 49086.9,
	}
}

// EndlessAisleQuotaView how screens and exports show a endless aisle quota.
type EndlessAisleQuotaView struct {
	CodeText     string
	NameText     string
	Revision     string
	Aisle        string
	Ceiling      string
	DiscountRate string
	Brand        string
	StatusLabel  string
}

func ToEndlessAisleQuotaView(item *EndlessAisleQuota) *EndlessAisleQuotaView {
	return &EndlessAisleQuotaView{
		CodeText:     item.Code,
		NameText:     text.Truncate(item.Name, 64),
		Revision:     strconv.Itoa(item.Revision),
		Aisle:        item.Aisle,
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Brand:        item.Brand,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleQuotaViews(items []*EndlessAisleQuota) []*EndlessAisleQuotaView {
	views := []*EndlessAisleQuotaView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleQuotaView(item))
	}
	return views
}

func SumEndlessAisleQuotaView(view *EndlessAisleQuotaView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedRevision) + parsedCeiling + parsedDiscountRate, nil
}

// EndlessAisleQuotaReport totals of endless aisle quotas by name.
type EndlessAisleQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleQuotaReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleQuotaReport(title string, items []*EndlessAisleQuota, clockValue clock.Clock) *EndlessAisleQuotaReport {
	groups := collections.GroupBy(items, func(entry *EndlessAisleQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *EndlessAisleQuota) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &EndlessAisleQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// EndlessAisleQuotaService moves endless aisle quotas through their life cycle and keeps a journal of what it
// did.
type EndlessAisleQuotaService struct {
	Store     EndlessAisleQuotaStore
	Validator *EndlessAisleQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleQuotaEngine
}

func (e *EndlessAisleQuotaService) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleQuotaService) Submit(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle quota %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleQuotaStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (e *EndlessAisleQuotaService) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle quota %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleQuotaStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (e *EndlessAisleQuotaService) Estimate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle quota %v not found", code)
	}
	result := e.Engine.Run(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleQuotaService) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleQuotaService(store EndlessAisleQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAisleQuotaService {
	return &EndlessAisleQuotaService{
		Store:     store,
		Validator: DefaultEndlessAisleQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleQuotaEngine(flagsValue),
	}
}

// EndlessAisleQuotaBudgetFit counts how many amounts fit in a budget of 11882.0, in order.
func EndlessAisleQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11882.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyEndlessAisleQuota names the band a endless aisle quota score falls in.
func ClassifyEndlessAisleQuota(score float64) string {
	if score < 23.5 {
		return "low"
	}
	if score < 80.8 {
		return "minimal"
	}
	if score < 85.2 {
		return "medium"
	}
	return "critical"
}
