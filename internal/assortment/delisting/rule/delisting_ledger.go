package rule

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

// DelistingLedgerStatus where a delisting ledger is in its life cycle.
type DelistingLedgerStatus string

const (
	DelistingLedgerStatusRequested DelistingLedgerStatus = "requested"
	DelistingLedgerStatusGranted   DelistingLedgerStatus = "granted"
	DelistingLedgerStatusRevoked   DelistingLedgerStatus = "revoked"
	DelistingLedgerStatusExpired   DelistingLedgerStatus = "expired"
)

// DelistingLedger is one delisting ledger, with what the planners need to act on it.
type DelistingLedger struct {
	Code       string
	Label      string
	Archived   bool
	WindowDays int
	UpdatedAt  int
	Currency   string
	Ratio      float64
	Status     DelistingLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingLedger) IsTerminal() bool {
	switch d.Status {
	case DelistingLedgerStatusExpired:
		return true
	}
	return false
}

func (d *DelistingLedger) CanMoveTo(next DelistingLedgerStatus) bool {
	switch d.Status {
	case DelistingLedgerStatusRequested:
		switch next {
		case DelistingLedgerStatusGranted, DelistingLedgerStatusRevoked:
			return true
		}
		return false
	case DelistingLedgerStatusGranted:
		switch next {
		case DelistingLedgerStatusRevoked:
			return true
		}
		return false
	case DelistingLedgerStatusRevoked:
		switch next {
		case DelistingLedgerStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingLedger) MoveTo(next DelistingLedgerStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting ledger %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DelistingLedger) NetTotal() float64 {
	return math.Round(float64(d.UpdatedAt)*d.Ratio*100) / 100
}

func (d *DelistingLedger) Copy() *DelistingLedger {
	return &DelistingLedger{
		Code:       d.Code,
		Label:      d.Label,
		Archived:   d.Archived,
		WindowDays: d.WindowDays,
		UpdatedAt:  d.UpdatedAt,
		Currency:   d.Currency,
		Ratio:      d.Ratio,
		Status:     d.Status,
	}
}

func (d *DelistingLedger) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingLedger starts a delisting ledger in status requested.
func NewDelistingLedger(code string, label string) *DelistingLedger {
	return &DelistingLedger{
		Code:       code,
		Label:      label,
		Archived:   false,
		WindowDays: 0,
		UpdatedAt:  0,
		Currency:   "",
		Ratio:      0.0,
		Status:     DelistingLedgerStatusRequested,
	}
}

// DelistingLedgerRule is a rule a delisting ledger must pass. Check returns its problems, or none.
type DelistingLedgerRule interface {
	Check(item *DelistingLedger) []string
}

type DelistingLedgerArchivedGuardRule struct {
	Limit int
}

var _ DelistingLedgerRule = (*DelistingLedgerArchivedGuardRule)(nil)

func (d *DelistingLedgerArchivedGuardRule) Check(item *DelistingLedger) []string {
	if item.Archived && item.WindowDays > d.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while archived", item.WindowDays, d.Limit)}
	}
	return []string{}
}

type DelistingLedgerRequiredCurrencyRule struct {
	Message string
}

var _ DelistingLedgerRule = (*DelistingLedgerRequiredCurrencyRule)(nil)

func (d *DelistingLedgerRequiredCurrencyRule) Check(item *DelistingLedger) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingLedgerCurrencyLengthRule struct {
	MaxLength int
}

var _ DelistingLedgerRule = (*DelistingLedgerCurrencyLengthRule)(nil)

func (d *DelistingLedgerCurrencyLengthRule) Check(item *DelistingLedger) []string {
	size := len(item.Currency)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingLedgerRatioRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingLedgerRule = (*DelistingLedgerRatioRangeRule)(nil)

func (d *DelistingLedgerRatioRangeRule) Check(item *DelistingLedger) []string {
	value := item.Ratio
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DelistingLedgerValidator runs every rule of a delisting ledger.
type DelistingLedgerValidator struct {
	Rules []DelistingLedgerRule
}

func (d *DelistingLedgerValidator) Validate(item *DelistingLedger) []string {
	problems := []string{}
	for _, ruleValue := range d.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DelistingLedgerValidator) RequireValid(item *DelistingLedger) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingLedgerValidator) ValidateAll(items []*DelistingLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingLedgerValidator() *DelistingLedgerValidator {
	return &DelistingLedgerValidator{
		Rules: []DelistingLedgerRule{
			&DelistingLedgerArchivedGuardRule{Limit: 120},
			&DelistingLedgerRequiredCurrencyRule{Message: "delisting ledger needs a value"},
			&DelistingLedgerCurrencyLengthRule{MaxLength: 1000},
			&DelistingLedgerRatioRangeRule{Min: 7.6, Max: 2770.1},
		},
	}
}

// DelistingLedgerStore keeps delisting ledgers by code.
type DelistingLedgerStore interface {
	Find(code string) (*DelistingLedger, bool)
	Save(item *DelistingLedger)
	Remove(code string) bool
	List() []*DelistingLedger
}

// MemoryDelistingLedgerStore keeps records in memory, in the order they were first saved.
type MemoryDelistingLedgerStore struct {
	Items map[string]*DelistingLedger
	Order []string
}

var _ DelistingLedgerStore = (*MemoryDelistingLedgerStore)(nil)

func (m *MemoryDelistingLedgerStore) Find(code string) (*DelistingLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingLedgerStore) Save(item *DelistingLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingLedgerStore) Remove(code string) bool {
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

func (m *MemoryDelistingLedgerStore) List() []*DelistingLedger {
	out := []*DelistingLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingLedgerStore() DelistingLedgerStore {
	return &MemoryDelistingLedgerStore{Items: map[string]*DelistingLedger{}, Order: []string{}}
}

// CachedDelistingLedgerStore serves reads from a short-lived cache in front of another store.
type CachedDelistingLedgerStore struct {
	Inner  DelistingLedgerStore
	Cache  *cache.TTLCache[*DelistingLedger]
	Hits   int
	Misses int
}

var _ DelistingLedgerStore = (*CachedDelistingLedgerStore)(nil)

func (c *CachedDelistingLedgerStore) Find(code string) (*DelistingLedger, bool) {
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

func (c *CachedDelistingLedgerStore) Save(item *DelistingLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingLedgerStore) List() []*DelistingLedger {
	return c.Inner.List()
}

func NewCachedDelistingLedgerStore(inner DelistingLedgerStore, ttl int, clockValue clock.Clock) DelistingLedgerStore {
	return &CachedDelistingLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingLedgerQuery selects delisting ledgers. Empty fields match all.
type DelistingLedgerQuery struct {
	Label         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DelistingLedgerQuery) Matches(item *DelistingLedger) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingLedgerQuery) Apply(items []*DelistingLedger) []*DelistingLedger {
	matched := collections.Filter(items, func(candidate *DelistingLedger) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingLedgers(store DelistingLedgerStore, query *DelistingLedgerQuery) []*DelistingLedger {
	return query.Apply(store.List())
}

// DelistingLedgerFactor is one step of the delisting ledger calculation.
type DelistingLedgerFactor interface {
	Describe() string
	Adjust(item *DelistingLedger, value float64) float64
}

type CapDelistingLedgerAdjuster struct {
	Cap float64
}

var _ DelistingLedgerFactor = (*CapDelistingLedgerAdjuster)(nil)

func (c *CapDelistingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingLedgerAdjuster) Adjust(item *DelistingLedger, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDelistingLedgerAdjuster struct {
	Percent float64
}

var _ DelistingLedgerFactor = (*PercentDelistingLedgerAdjuster)(nil)

func (p *PercentDelistingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingLedgerAdjuster) Adjust(item *DelistingLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDelistingLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingLedgerFactor = (*TieredDelistingLedgerAdjuster)(nil)

func (tdla *TieredDelistingLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdla.Bounds))
}

func (tdla *TieredDelistingLedgerAdjuster) Adjust(item *DelistingLedger, value float64) float64 {
	for index := range len(tdla.Bounds) {
		if value <= tdla.Bounds[index] && index < len(tdla.Rates) {
			return value * tdla.Rates[index]
		}
	}
	return value
}

// DelistingLedgerEngine runs the delisting ledger steps in order and keeps a trace of each.
type DelistingLedgerEngine struct {
	Steps   []DelistingLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingLedgerEngine) Run(item *DelistingLedger) float64 {
	current := item.NetTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingLedgerEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingLedgerEngine) EvaluateAll(items []*DelistingLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDelistingLedgerEngine() *DelistingLedgerEngine {
	return &DelistingLedgerEngine{
		Steps: []DelistingLedgerFactor{
			&CapDelistingLedgerAdjuster{Cap: 42095.0},
			&PercentDelistingLedgerAdjuster{Percent: -14.7},
			&TieredDelistingLedgerAdjuster{Bounds: []float64{1615.0, 8587.0}, Rates: []float64{0.92, 1.14}},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 95361.7,
	}
}

// DelistingLedgerView how screens and exports show a delisting ledger.
type DelistingLedgerView struct {
	Code         string
	Label        string
	Archived     string
	WindowDays   string
	UpdatedAt    string
	CurrencyText string
	Ratio        string
	StatusLabel  string
}

func ToDelistingLedgerView(item *DelistingLedger) *DelistingLedgerView {
	return &DelistingLedgerView{
		Code:         text.Truncate(item.Code, 120),
		Label:        item.Label,
		Archived:     fmt.Sprintf("%v", item.Archived),
		WindowDays:   strconv.Itoa(item.WindowDays),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		CurrencyText: item.Currency,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingLedgerViews(items []*DelistingLedger) []*DelistingLedgerView {
	views := []*DelistingLedgerView{}
	for _, item := range items {
		views = append(views, ToDelistingLedgerView(item))
	}
	return views
}

func SumDelistingLedgerView(view *DelistingLedgerView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedUpdatedAt) + parsedRatio, nil
}

// DelistingLedgerReport totals of delisting ledgers by label.
type DelistingLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingLedgerReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingLedgerReport(title string, items []*DelistingLedger, clockValue clock.Clock) *DelistingLedgerReport {
	groups := collections.GroupBy(items, func(entry *DelistingLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingLedger) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingLedgerManager moves delisting ledgers through their life cycle and keeps a journal of what it did.
type DelistingLedgerManager struct {
	Store     DelistingLedgerStore
	Validator *DelistingLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingLedgerEngine
}

func (d *DelistingLedgerManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingLedgerManager) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting ledger %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingLedgerStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DelistingLedgerManager) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting ledger %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingLedgerStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DelistingLedgerManager) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting ledger %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingLedgerManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDelistingLedgerManager(store DelistingLedgerStore, clockValue clock.Clock) *DelistingLedgerManager {
	return &DelistingLedgerManager{
		Store:     store,
		Validator: DefaultDelistingLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingLedgerEngine(),
	}
}

func DelistingLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeDelistingLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDelistingLedger names the band a delisting ledger score falls in.
func ClassifyDelistingLedger(score float64) string {
	if score < 9.6 {
		return "ok"
	}
	if score < 27.5 {
		return "elevated"
	}
	if score < 39.1 {
		return "watch"
	}
	return "high"
}

func DelistingLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
