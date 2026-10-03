// Package exception holds the global accrual exception records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalAccrualExceptionStatus where a global accrual exception is in its life cycle.
type GlobalAccrualExceptionStatus string

const (
	GlobalAccrualExceptionStatusNew     GlobalAccrualExceptionStatus = "new"
	GlobalAccrualExceptionStatusQueued  GlobalAccrualExceptionStatus = "queued"
	GlobalAccrualExceptionStatusRunning GlobalAccrualExceptionStatus = "running"
	GlobalAccrualExceptionStatusDone    GlobalAccrualExceptionStatus = "done"
	GlobalAccrualExceptionStatusFailed  GlobalAccrualExceptionStatus = "failed"
)

// GlobalAccrualException is a global accrual exception as the accrual team keeps it.
type GlobalAccrualException struct {
	Code         string
	Name         string
	Currency     string
	LeadTimeDays int
	WindowDays   int
	Discount     float64
	StoreID      string
	Weight       float64
	Country      string
	UpdatedAt    int
	Status       GlobalAccrualExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAccrualException) IsTerminal() bool {
	switch g.Status {
	case GlobalAccrualExceptionStatusFailed:
		return true
	}
	return false
}

func (g *GlobalAccrualException) CanMoveTo(next GlobalAccrualExceptionStatus) bool {
	switch g.Status {
	case GlobalAccrualExceptionStatusNew:
		return next == GlobalAccrualExceptionStatusRunning || next == GlobalAccrualExceptionStatusDone
	case GlobalAccrualExceptionStatusQueued:
		return next == GlobalAccrualExceptionStatusDone || next == GlobalAccrualExceptionStatusFailed
	case GlobalAccrualExceptionStatusRunning:
		return next == GlobalAccrualExceptionStatusDone || next == GlobalAccrualExceptionStatusFailed
	case GlobalAccrualExceptionStatusDone:
		return next == GlobalAccrualExceptionStatusFailed
	}
	return false
}

func (g *GlobalAccrualException) MoveTo(next GlobalAccrualExceptionStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global accrual exception %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalAccrualException) Label() string {
	return fmt.Sprintf("%v %v", "global accrual exception", g.Code)
}

func (g *GlobalAccrualException) NetExposure() float64 {
	return math.Round(g.Discount*float64(g.LeadTimeDays)*100) / 100
}

func (g *GlobalAccrualException) Copy() *GlobalAccrualException {
	return &GlobalAccrualException{
		Code:         g.Code,
		Name:         g.Name,
		Currency:     g.Currency,
		LeadTimeDays: g.LeadTimeDays,
		WindowDays:   g.WindowDays,
		Discount:     g.Discount,
		StoreID:      g.StoreID,
		Weight:       g.Weight,
		Country:      g.Country,
		UpdatedAt:    g.UpdatedAt,
		Status:       g.Status,
	}
}

func (g *GlobalAccrualException) GroupKey() string {
	return text.Normalize(g.Country)
}

// NewGlobalAccrualException starts a global accrual exception in status new.
func NewGlobalAccrualException(code string, name string) *GlobalAccrualException {
	return &GlobalAccrualException{
		Code:         code,
		Name:         name,
		Currency:     "",
		LeadTimeDays: 0,
		WindowDays:   0,
		Discount:     0.0,
		StoreID:      "",
		Weight:       0.0,
		Country:      "",
		UpdatedAt:    0,
		Status:       GlobalAccrualExceptionStatusNew,
	}
}

// GlobalAccrualExceptionRule is a rule a global accrual exception must pass. Check returns its problems, or
// none.
type GlobalAccrualExceptionRule interface {
	Check(item *GlobalAccrualException) []string
}

type GlobalAccrualExceptionCodeLengthRule struct {
	MaxLength int
}

var _ GlobalAccrualExceptionRule = (*GlobalAccrualExceptionCodeLengthRule)(nil)

func (g *GlobalAccrualExceptionCodeLengthRule) Check(item *GlobalAccrualException) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAccrualExceptionRequiredNameRule struct {
	Message string
}

var _ GlobalAccrualExceptionRule = (*GlobalAccrualExceptionRequiredNameRule)(nil)

func (g *GlobalAccrualExceptionRequiredNameRule) Check(item *GlobalAccrualException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAccrualExceptionCodePrefixRule struct {
	Prefix string
}

var _ GlobalAccrualExceptionRule = (*GlobalAccrualExceptionCodePrefixRule)(nil)

func (g *GlobalAccrualExceptionCodePrefixRule) Check(item *GlobalAccrualException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalAccrualExceptionLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ GlobalAccrualExceptionRule = (*GlobalAccrualExceptionLeadTimeDaysRangeRule)(nil)

func (g *GlobalAccrualExceptionLeadTimeDaysRangeRule) Check(item *GlobalAccrualException) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalAccrualExceptionStoreIDLengthRule struct {
	MaxLength int
}

var _ GlobalAccrualExceptionRule = (*GlobalAccrualExceptionStoreIDLengthRule)(nil)

func (g *GlobalAccrualExceptionStoreIDLengthRule) Check(item *GlobalAccrualException) []string {
	size := len(item.StoreID)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalAccrualExceptionValidator runs every rule of a global accrual exception.
type GlobalAccrualExceptionValidator struct {
	Rules []GlobalAccrualExceptionRule
}

func (g *GlobalAccrualExceptionValidator) Validate(item *GlobalAccrualException) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalAccrualExceptionValidator) RequireValid(item *GlobalAccrualException) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAccrualExceptionValidator) ValidateAll(items []*GlobalAccrualException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAccrualExceptionValidator() *GlobalAccrualExceptionValidator {
	return &GlobalAccrualExceptionValidator{
		Rules: []GlobalAccrualExceptionRule{
			&GlobalAccrualExceptionCodeLengthRule{MaxLength: 120},
			&GlobalAccrualExceptionRequiredNameRule{Message: "global accrual exception needs this field"},
			&GlobalAccrualExceptionCodePrefixRule{Prefix: "X"},
			&GlobalAccrualExceptionLeadTimeDaysRangeRule{Min: 3600, Max: 3600},
			&GlobalAccrualExceptionStoreIDLengthRule{MaxLength: 16},
		},
	}
}

// GlobalAccrualExceptionStore keeps global accrual exceptions by code.
type GlobalAccrualExceptionStore interface {
	Find(code string) (*GlobalAccrualException, bool)
	Save(item *GlobalAccrualException)
	Remove(code string) bool
	List() []*GlobalAccrualException
}

// MemoryGlobalAccrualExceptionStore keeps records in memory, in the order they were first saved.
type MemoryGlobalAccrualExceptionStore struct {
	Items map[string]*GlobalAccrualException
	Order []string
}

var _ GlobalAccrualExceptionStore = (*MemoryGlobalAccrualExceptionStore)(nil)

func (m *MemoryGlobalAccrualExceptionStore) Find(code string) (*GlobalAccrualException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalAccrualExceptionStore) Save(item *GlobalAccrualException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalAccrualExceptionStore) Remove(code string) bool {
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

func (m *MemoryGlobalAccrualExceptionStore) List() []*GlobalAccrualException {
	out := []*GlobalAccrualException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalAccrualExceptionStore() GlobalAccrualExceptionStore {
	return &MemoryGlobalAccrualExceptionStore{Items: map[string]*GlobalAccrualException{}, Order: []string{}}
}

// CachedGlobalAccrualExceptionStore serves reads from a short-lived cache in front of another store.
type CachedGlobalAccrualExceptionStore struct {
	Inner  GlobalAccrualExceptionStore
	Cache  *cache.TTLCache[*GlobalAccrualException]
	Hits   int
	Misses int
}

var _ GlobalAccrualExceptionStore = (*CachedGlobalAccrualExceptionStore)(nil)

func (c *CachedGlobalAccrualExceptionStore) Find(code string) (*GlobalAccrualException, bool) {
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

func (c *CachedGlobalAccrualExceptionStore) Save(item *GlobalAccrualException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalAccrualExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalAccrualExceptionStore) List() []*GlobalAccrualException {
	return c.Inner.List()
}

func NewCachedGlobalAccrualExceptionStore(inner GlobalAccrualExceptionStore, ttl int, clockValue clock.Clock) GlobalAccrualExceptionStore {
	return &CachedGlobalAccrualExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalAccrualException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalAccrualExceptionQuery selects global accrual exceptions. Empty fields match all.
type GlobalAccrualExceptionQuery struct {
	Country     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (g *GlobalAccrualExceptionQuery) Matches(item *GlobalAccrualException) bool {
	if g.Country != "" && text.Normalize(item.Country) != text.Normalize(g.Country) {
		return false
	}
	if item.Discount < g.MinDiscount {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalAccrualExceptionQuery) Apply(items []*GlobalAccrualException) []*GlobalAccrualException {
	matched := collections.Filter(items, func(candidate *GlobalAccrualException) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalAccrualExceptions(store GlobalAccrualExceptionStore, query *GlobalAccrualExceptionQuery) []*GlobalAccrualException {
	return query.Apply(store.List())
}

// GlobalAccrualExceptionAdjuster is one step of the global accrual exception calculation.
type GlobalAccrualExceptionAdjuster interface {
	Describe() string
	Adjust(item *GlobalAccrualException, value float64) float64
}

type TieredGlobalAccrualExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalAccrualExceptionAdjuster = (*TieredGlobalAccrualExceptionAdjuster)(nil)

func (tgaea *TieredGlobalAccrualExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgaea.Bounds))
}

func (tgaea *TieredGlobalAccrualExceptionAdjuster) Adjust(item *GlobalAccrualException, value float64) float64 {
	for index := range len(tgaea.Bounds) {
		if value <= tgaea.Bounds[index] && index < len(tgaea.Rates) {
			return value * tgaea.Rates[index]
		}
	}
	return value
}

type CountryGlobalAccrualExceptionAdjuster struct {
	Factors map[string]float64
}

var _ GlobalAccrualExceptionAdjuster = (*CountryGlobalAccrualExceptionAdjuster)(nil)

func (c *CountryGlobalAccrualExceptionAdjuster) Describe() string {
	return "by country"
}

func (c *CountryGlobalAccrualExceptionAdjuster) Adjust(item *GlobalAccrualException, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedGlobalAccrualExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalAccrualExceptionAdjuster = (*FlaggedGlobalAccrualExceptionAdjuster)(nil)

func (f *FlaggedGlobalAccrualExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalAccrualExceptionAdjuster) Adjust(item *GlobalAccrualException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalAccrualExceptionEngine runs the global accrual exception steps in order and keeps a trace of each.
type GlobalAccrualExceptionEngine struct {
	Steps   []GlobalAccrualExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAccrualExceptionEngine) Compute(item *GlobalAccrualException) float64 {
	current := item.NetExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalAccrualExceptionEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAccrualExceptionEngine) EvaluateAll(items []*GlobalAccrualException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalAccrualExceptionEngine(flagsValue *flags.Registry) *GlobalAccrualExceptionEngine {
	return &GlobalAccrualExceptionEngine{
		Steps: []GlobalAccrualExceptionAdjuster{
			&TieredGlobalAccrualExceptionAdjuster{
				Bounds: []float64{2600.0, 6088.0},
				Rates:  []float64{1.07, 1.13},
			},
			&CountryGlobalAccrualExceptionAdjuster{Factors: map[string]float64{"south": 0.89}},
			&FlaggedGlobalAccrualExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "global-accrual-exception-capped",
				Percent: 8.9,
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 74822.1,
	}
}

// GlobalAccrualExceptionView how screens and exports show a global accrual exception.
type GlobalAccrualExceptionView struct {
	Code          string
	Name          string
	CurrencyText  string
	LeadTimeDays  string
	WindowDays    string
	Discount      string
	StoreID       string
	WeightText    string
	Country       string
	UpdatedAtText string
	StatusLabel   string
}

func ToGlobalAccrualExceptionView(item *GlobalAccrualException) *GlobalAccrualExceptionView {
	return &GlobalAccrualExceptionView{
		Code:          text.Truncate(item.Code, 64),
		Name:          item.Name,
		CurrencyText:  item.Currency,
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StoreID:       item.StoreID,
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Country:       item.Country,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalAccrualExceptionViews(items []*GlobalAccrualException) []*GlobalAccrualExceptionView {
	views := []*GlobalAccrualExceptionView{}
	for _, item := range items {
		views = append(views, ToGlobalAccrualExceptionView(item))
	}
	return views
}

func SumGlobalAccrualExceptionView(view *GlobalAccrualExceptionView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedWindowDays) + parsedDiscount, nil
}

// GlobalAccrualExceptionReport totals of global accrual exceptions by country.
type GlobalAccrualExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalAccrualExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalAccrualExceptionReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalAccrualExceptionReport(title string, items []*GlobalAccrualException, clockValue clock.Clock) *GlobalAccrualExceptionReport {
	groups := collections.GroupBy(items, func(entry *GlobalAccrualException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalAccrualException) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalAccrualExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalAccrualExceptionManager moves global accrual exceptions through their life cycle and keeps a journal
// of what it did.
type GlobalAccrualExceptionManager struct {
	Store     GlobalAccrualExceptionStore
	Validator *GlobalAccrualExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalAccrualExceptionEngine
}

func (g *GlobalAccrualExceptionManager) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalAccrualExceptionManager) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global accrual exception %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalAccrualExceptionStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalAccrualExceptionManager) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global accrual exception %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalAccrualExceptionStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalAccrualExceptionManager) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global accrual exception %v not found", code)
	}
	result := g.Engine.Compute(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalAccrualExceptionManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalAccrualExceptionManager(store GlobalAccrualExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalAccrualExceptionManager {
	return &GlobalAccrualExceptionManager{
		Store:     store,
		Validator: DefaultGlobalAccrualExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalAccrualExceptionEngine(flagsValue),
	}
}

func GlobalAccrualExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func GlobalAccrualExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
