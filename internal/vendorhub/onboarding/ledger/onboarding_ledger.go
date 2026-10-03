// Package ledger holds the onboarding ledger records of vendorhub's onboarding work, and the rules, stores,
// and calculations around them.
package ledger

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

// OnboardingLedgerStatus where a onboarding ledger is in its life cycle.
type OnboardingLedgerStatus string

const (
	OnboardingLedgerStatusNew     OnboardingLedgerStatus = "new"
	OnboardingLedgerStatusQueued  OnboardingLedgerStatus = "queued"
	OnboardingLedgerStatusRunning OnboardingLedgerStatus = "running"
	OnboardingLedgerStatusDone    OnboardingLedgerStatus = "done"
	OnboardingLedgerStatusFailed  OnboardingLedgerStatus = "failed"
)

// OnboardingLedger is a onboarding ledger. Its code is unique within a tenant.
type OnboardingLedger struct {
	Code      string
	Name      string
	Retries   int
	Discount  float64
	UnitPrice float64
	Pinned    bool
	Channel   string
	PackSize  int
	Status    OnboardingLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingLedger) IsTerminal() bool {
	switch o.Status {
	case OnboardingLedgerStatusFailed:
		return true
	}
	return false
}

func (o *OnboardingLedger) CanMoveTo(next OnboardingLedgerStatus) bool {
	switch o.Status {
	case OnboardingLedgerStatusNew:
		switch next {
		case OnboardingLedgerStatusQueued, OnboardingLedgerStatusRunning:
			return true
		}
		return false
	case OnboardingLedgerStatusQueued:
		return next == OnboardingLedgerStatusRunning || next == OnboardingLedgerStatusFailed
	case OnboardingLedgerStatusRunning:
		switch next {
		case OnboardingLedgerStatusFailed:
			return true
		}
		return false
	case OnboardingLedgerStatusDone:
		return next == OnboardingLedgerStatusFailed
	}
	return false
}

func (o *OnboardingLedger) MoveTo(next OnboardingLedgerStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding ledger %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingLedger) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Name)
}

func (o *OnboardingLedger) AdjustedExposure() float64 {
	return math.Round((float64(o.Retries)-o.Discount)*100) / 100
}

func (o *OnboardingLedger) Copy() *OnboardingLedger {
	return &OnboardingLedger{
		Code:      o.Code,
		Name:      o.Name,
		Retries:   o.Retries,
		Discount:  o.Discount,
		UnitPrice: o.UnitPrice,
		Pinned:    o.Pinned,
		Channel:   o.Channel,
		PackSize:  o.PackSize,
		Status:    o.Status,
	}
}

func (o *OnboardingLedger) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOnboardingLedger starts a onboarding ledger in status new.
func NewOnboardingLedger(code string, name string) *OnboardingLedger {
	return &OnboardingLedger{
		Code:      code,
		Name:      name,
		Retries:   0,
		Discount:  0.0,
		UnitPrice: 0.0,
		Pinned:    false,
		Channel:   "",
		PackSize:  0,
		Status:    OnboardingLedgerStatusNew,
	}
}

// OnboardingLedgerRule is a rule a onboarding ledger must pass. Check returns its problems, or none.
type OnboardingLedgerRule interface {
	Check(item *OnboardingLedger) []string
}

type OnboardingLedgerRequiredChannelRule struct {
	Message string
}

var _ OnboardingLedgerRule = (*OnboardingLedgerRequiredChannelRule)(nil)

func (o *OnboardingLedgerRequiredChannelRule) Check(item *OnboardingLedger) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingLedgerRequiredNameRule struct {
	Message string
}

var _ OnboardingLedgerRule = (*OnboardingLedgerRequiredNameRule)(nil)

func (o *OnboardingLedgerRequiredNameRule) Check(item *OnboardingLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingLedgerAllowedChannelRule struct {
	Allowed []string
}

var _ OnboardingLedgerRule = (*OnboardingLedgerAllowedChannelRule)(nil)

func (o *OnboardingLedgerAllowedChannelRule) Check(item *OnboardingLedger) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is expired", item.Channel)}
	}
	return []string{}
}

type OnboardingLedgerNameLengthRule struct {
	MaxLength int
}

var _ OnboardingLedgerRule = (*OnboardingLedgerNameLengthRule)(nil)

func (o *OnboardingLedgerNameLengthRule) Check(item *OnboardingLedger) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingLedgerRequiredCodeRule struct {
	Message string
}

var _ OnboardingLedgerRule = (*OnboardingLedgerRequiredCodeRule)(nil)

func (o *OnboardingLedgerRequiredCodeRule) Check(item *OnboardingLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingLedgerUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingLedgerRule = (*OnboardingLedgerUnitPriceRangeRule)(nil)

func (o *OnboardingLedgerUnitPriceRangeRule) Check(item *OnboardingLedger) []string {
	value := item.UnitPrice
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingLedgerValidator runs every rule of a onboarding ledger.
type OnboardingLedgerValidator struct {
	Rules []OnboardingLedgerRule
}

func (o *OnboardingLedgerValidator) Validate(item *OnboardingLedger) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingLedgerValidator) RequireValid(item *OnboardingLedger) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingLedgerValidator) ValidateAll(items []*OnboardingLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingLedgerValidator() *OnboardingLedgerValidator {
	return &OnboardingLedgerValidator{
		Rules: []OnboardingLedgerRule{
			&OnboardingLedgerRequiredChannelRule{Message: "onboarding ledger needs an entry"},
			&OnboardingLedgerRequiredNameRule{Message: "onboarding ledger needs an entry"},
			&OnboardingLedgerAllowedChannelRule{Allowed: []string{"batched", "lenient", "global"}},
			&OnboardingLedgerNameLengthRule{MaxLength: 16},
			&OnboardingLedgerRequiredCodeRule{Message: "onboarding ledger needs an entry"},
			&OnboardingLedgerUnitPriceRangeRule{Min: 1.2, Max: 1258.1},
		},
	}
}

// OnboardingLedgerStore keeps onboarding ledgers by code.
type OnboardingLedgerStore interface {
	Find(code string) (*OnboardingLedger, bool)
	Save(item *OnboardingLedger)
	Remove(code string) bool
	List() []*OnboardingLedger
}

// MemoryOnboardingLedgerStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingLedgerStore struct {
	Items map[string]*OnboardingLedger
	Order []string
}

var _ OnboardingLedgerStore = (*MemoryOnboardingLedgerStore)(nil)

func (m *MemoryOnboardingLedgerStore) Find(code string) (*OnboardingLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingLedgerStore) Save(item *OnboardingLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingLedgerStore) Remove(code string) bool {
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

func (m *MemoryOnboardingLedgerStore) List() []*OnboardingLedger {
	out := []*OnboardingLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingLedgerStore() OnboardingLedgerStore {
	return &MemoryOnboardingLedgerStore{Items: map[string]*OnboardingLedger{}, Order: []string{}}
}

// CachedOnboardingLedgerStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingLedgerStore struct {
	Inner  OnboardingLedgerStore
	Cache  *cache.TTLCache[*OnboardingLedger]
	Hits   int
	Misses int
}

var _ OnboardingLedgerStore = (*CachedOnboardingLedgerStore)(nil)

func (c *CachedOnboardingLedgerStore) Find(code string) (*OnboardingLedger, bool) {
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

func (c *CachedOnboardingLedgerStore) Save(item *OnboardingLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingLedgerStore) List() []*OnboardingLedger {
	return c.Inner.List()
}

func NewCachedOnboardingLedgerStore(inner OnboardingLedgerStore, ttl int, clockValue clock.Clock) OnboardingLedgerStore {
	return &CachedOnboardingLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingLedgerQuery selects onboarding ledgers. Empty fields match all.
type OnboardingLedgerQuery struct {
	Channel    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (o *OnboardingLedgerQuery) Matches(item *OnboardingLedger) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.Retries < o.MinRetries {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingLedgerQuery) Apply(items []*OnboardingLedger) []*OnboardingLedger {
	matched := collections.Filter(items, func(candidate *OnboardingLedger) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingLedgers(store OnboardingLedgerStore, query *OnboardingLedgerQuery) []*OnboardingLedger {
	return query.Apply(store.List())
}

// OnboardingLedgerModifier is one step of the onboarding ledger calculation.
type OnboardingLedgerModifier interface {
	Describe() string
	Adjust(item *OnboardingLedger, value float64) float64
}

type RoundingOnboardingLedgerAdjuster struct {
	Step float64
}

var _ OnboardingLedgerModifier = (*RoundingOnboardingLedgerAdjuster)(nil)

func (r *RoundingOnboardingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingLedgerAdjuster) Adjust(item *OnboardingLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChannelOnboardingLedgerAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingLedgerModifier = (*ChannelOnboardingLedgerAdjuster)(nil)

func (c *ChannelOnboardingLedgerAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelOnboardingLedgerAdjuster) Adjust(item *OnboardingLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OnboardingLedgerPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingLedgerModifier = (*OnboardingLedgerPackSizeOffsetAdjuster)(nil)

func (o *OnboardingLedgerPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", o.Weight)
}

func (o *OnboardingLedgerPackSizeOffsetAdjuster) Adjust(item *OnboardingLedger, value float64) float64 {
	return value + float64(item.PackSize)*o.Weight
}

type PercentOnboardingLedgerAdjuster struct {
	Percent float64
}

var _ OnboardingLedgerModifier = (*PercentOnboardingLedgerAdjuster)(nil)

func (p *PercentOnboardingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingLedgerAdjuster) Adjust(item *OnboardingLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredOnboardingLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingLedgerModifier = (*TieredOnboardingLedgerAdjuster)(nil)

func (tola *TieredOnboardingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tola.Bounds))
}

func (tola *TieredOnboardingLedgerAdjuster) Adjust(item *OnboardingLedger, value float64) float64 {
	for index := range len(tola.Bounds) {
		if value <= tola.Bounds[index] && index < len(tola.Rates) {
			return value * tola.Rates[index]
		}
	}
	return value
}

// OnboardingLedgerEngine runs the onboarding ledger steps in order and keeps a trace of each.
type OnboardingLedgerEngine struct {
	Steps   []OnboardingLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingLedgerEngine) Evaluate(item *OnboardingLedger) float64 {
	current := item.AdjustedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingLedgerEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingLedgerEngine) EvaluateAll(items []*OnboardingLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingLedgerEngine() *OnboardingLedgerEngine {
	return &OnboardingLedgerEngine{
		Steps: []OnboardingLedgerModifier{
			&RoundingOnboardingLedgerAdjuster{Step: 0.1},
			&ChannelOnboardingLedgerAdjuster{Factors: map[string]float64{"north": 0.9, "central": 0.91}},
			&OnboardingLedgerPackSizeOffsetAdjuster{Weight: 0.69},
			&PercentOnboardingLedgerAdjuster{Percent: -18.9},
			&TieredOnboardingLedgerAdjuster{
				Bounds: []float64{1759.0, 3429.0, 6201.0},
				Rates:  []float64{1.01, 0.94, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 65151.4,
	}
}

// OnboardingLedgerView how screens and exports show a onboarding ledger.
type OnboardingLedgerView struct {
	Code        string
	Name        string
	RetriesText string
	Discount    string
	UnitPrice   string
	Pinned      string
	Channel     string
	PackSize    string
	StatusLabel string
}

func ToOnboardingLedgerView(item *OnboardingLedger) *OnboardingLedgerView {
	return &OnboardingLedgerView{
		Code:        item.Code,
		Name:        item.Name,
		RetriesText: strconv.Itoa(item.Retries),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Channel:     text.Truncate(item.Channel, 120),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingLedgerViews(items []*OnboardingLedger) []*OnboardingLedgerView {
	views := []*OnboardingLedgerView{}
	for _, item := range items {
		views = append(views, ToOnboardingLedgerView(item))
	}
	return views
}

func SumOnboardingLedgerView(view *OnboardingLedgerView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedRetries) + parsedDiscount + parsedUnitPrice, nil
}

// OnboardingLedgerReport totals of onboarding ledgers by channel.
type OnboardingLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingLedgerReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingLedgerReport(title string, items []*OnboardingLedger, clockValue clock.Clock) *OnboardingLedgerReport {
	groups := collections.GroupBy(items, func(entry *OnboardingLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingLedger) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OnboardingLedgerWorkflow moves onboarding ledgers through their life cycle and keeps a journal of what it
// did.
type OnboardingLedgerWorkflow struct {
	Store     OnboardingLedgerStore
	Validator *OnboardingLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingLedgerEngine
}

func (o *OnboardingLedgerWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingLedgerWorkflow) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding ledger %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingLedgerStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OnboardingLedgerWorkflow) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding ledger %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingLedgerStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OnboardingLedgerWorkflow) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding ledger %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingLedgerWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingLedgerWorkflow(store OnboardingLedgerStore, clockValue clock.Clock) *OnboardingLedgerWorkflow {
	return &OnboardingLedgerWorkflow{
		Store:     store,
		Validator: DefaultOnboardingLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingLedgerEngine(),
	}
}

func OnboardingLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// OnboardingLedgerBudgetFit counts how many amounts fit in a budget of 47420.0, in order.
func OnboardingLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47420.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeOnboardingLedgerCode puts a onboarding ledger code in its canonical OL- form.
func NormalizeOnboardingLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OL-") {
		return clean
	}
	return fmt.Sprintf("OL-%v", strings.ReplaceAll(clean, " ", "-"))
}
