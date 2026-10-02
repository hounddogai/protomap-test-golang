package preferencemanifest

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

// TieredPreferenceLedgerStatus where a tiered preference ledger is in its life cycle.
type TieredPreferenceLedgerStatus string

const (
	TieredPreferenceLedgerStatusPlanned    TieredPreferenceLedgerStatus = "planned"
	TieredPreferenceLedgerStatusScheduled  TieredPreferenceLedgerStatus = "scheduled"
	TieredPreferenceLedgerStatusInProgress TieredPreferenceLedgerStatus = "in_progress"
	TieredPreferenceLedgerStatusCompleted  TieredPreferenceLedgerStatus = "completed"
	TieredPreferenceLedgerStatusCancelled  TieredPreferenceLedgerStatus = "cancelled"
)

// TieredPreferenceLedger is a tiered preference ledger. Its code is unique within a tenant.
type TieredPreferenceLedger struct {
	Code      string
	Name      string
	ListPrice float64
	Sequence  int
	Phone     string
	Budget    float64
	Status    TieredPreferenceLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpl *TieredPreferenceLedger) IsTerminal() bool {
	switch tpl.Status {
	case TieredPreferenceLedgerStatusCancelled:
		return true
	}
	return false
}

func (tpl *TieredPreferenceLedger) CanMoveTo(next TieredPreferenceLedgerStatus) bool {
	switch tpl.Status {
	case TieredPreferenceLedgerStatusPlanned:
		switch next {
		case TieredPreferenceLedgerStatusInProgress:
			return true
		}
		return false
	case TieredPreferenceLedgerStatusScheduled:
		switch next {
		case TieredPreferenceLedgerStatusInProgress, TieredPreferenceLedgerStatusCancelled:
			return true
		}
		return false
	case TieredPreferenceLedgerStatusInProgress:
		return next == TieredPreferenceLedgerStatusCompleted || next == TieredPreferenceLedgerStatusCancelled
	case TieredPreferenceLedgerStatusCompleted:
		return next == TieredPreferenceLedgerStatusCancelled
	}
	return false
}

func (tpl *TieredPreferenceLedger) MoveTo(next TieredPreferenceLedgerStatus) error {
	if !tpl.CanMoveTo(next) {
		return fmt.Errorf("tiered preference ledger %v cannot move from %v to %v", tpl.Code, tpl.Status, next)
	}
	tpl.Status = next
	return nil
}

func (tpl *TieredPreferenceLedger) Label() string {
	return fmt.Sprintf("%v [%v]", tpl.Code, tpl.Name)
}

func (tpl *TieredPreferenceLedger) EffectiveValue() float64 {
	return math.Round((tpl.ListPrice-tpl.Budget)*100) / 100
}

func (tpl *TieredPreferenceLedger) Copy() *TieredPreferenceLedger {
	return &TieredPreferenceLedger{
		Code:      tpl.Code,
		Name:      tpl.Name,
		ListPrice: tpl.ListPrice,
		Sequence:  tpl.Sequence,
		Phone:     tpl.Phone,
		Budget:    tpl.Budget,
		Status:    tpl.Status,
	}
}

func (tpl *TieredPreferenceLedger) GroupKey() string {
	return text.Normalize(tpl.Name)
}

// NewTieredPreferenceLedger starts a tiered preference ledger in status planned.
func NewTieredPreferenceLedger(code string, name string) *TieredPreferenceLedger {
	return &TieredPreferenceLedger{
		Code:      code,
		Name:      name,
		ListPrice: 0.0,
		Sequence:  0,
		Phone:     "",
		Budget:    0.0,
		Status:    TieredPreferenceLedgerStatusPlanned,
	}
}

// TieredPreferenceLedgerRule is a rule a tiered preference ledger must pass. Check returns its problems, or
// none.
type TieredPreferenceLedgerRule interface {
	Check(item *TieredPreferenceLedger) []string
}

type TieredPreferenceLedgerRequiredPhoneRule struct {
	Message string
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerRequiredPhoneRule)(nil)

func (tplrpr *TieredPreferenceLedgerRequiredPhoneRule) Check(item *TieredPreferenceLedger) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{tplrpr.Message}
	}
	return []string{}
}

type TieredPreferenceLedgerListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerListPriceRangeRule)(nil)

func (tpllprr *TieredPreferenceLedgerListPriceRangeRule) Check(item *TieredPreferenceLedger) []string {
	value := item.ListPrice
	problems := []string{}
	if value < tpllprr.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, tpllprr.Min))
	}
	if value > tpllprr.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, tpllprr.Max))
	}
	return problems
}

type TieredPreferenceLedgerNameLengthRule struct {
	MaxLength int
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerNameLengthRule)(nil)

func (tplnlr *TieredPreferenceLedgerNameLengthRule) Check(item *TieredPreferenceLedger) []string {
	size := len(item.Name)
	if size > tplnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tplnlr.MaxLength)}
	}
	return []string{}
}

type TieredPreferenceLedgerCodePrefixRule struct {
	Prefix string
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerCodePrefixRule)(nil)

func (tplcpr *TieredPreferenceLedgerCodePrefixRule) Check(item *TieredPreferenceLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tplcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tplcpr.Prefix)}
	}
	return []string{}
}

type TieredPreferenceLedgerRequiredCodeRule struct {
	Message string
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerRequiredCodeRule)(nil)

func (tplrcr *TieredPreferenceLedgerRequiredCodeRule) Check(item *TieredPreferenceLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tplrcr.Message}
	}
	return []string{}
}

type TieredPreferenceLedgerSequenceRangeRule struct {
	Min int
	Max int
}

var _ TieredPreferenceLedgerRule = (*TieredPreferenceLedgerSequenceRangeRule)(nil)

func (tplsrr *TieredPreferenceLedgerSequenceRangeRule) Check(item *TieredPreferenceLedger) []string {
	value := item.Sequence
	if value < tplsrr.Min || value > tplsrr.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, tplsrr.Min, tplsrr.Max)}
	}
	return []string{}
}

// TieredPreferenceLedgerValidator runs every rule of a tiered preference ledger.
type TieredPreferenceLedgerValidator struct {
	Rules []TieredPreferenceLedgerRule
}

func (tplv *TieredPreferenceLedgerValidator) Validate(item *TieredPreferenceLedger) []string {
	problems := []string{}
	for _, rule := range tplv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tplv *TieredPreferenceLedgerValidator) RequireValid(item *TieredPreferenceLedger) error {
	problems := tplv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tplv *TieredPreferenceLedgerValidator) ValidateAll(items []*TieredPreferenceLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tplv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPreferenceLedgerValidator() *TieredPreferenceLedgerValidator {
	return &TieredPreferenceLedgerValidator{
		Rules: []TieredPreferenceLedgerRule{
			&TieredPreferenceLedgerRequiredPhoneRule{Message: "tiered preference ledger needs an entry"},
			&TieredPreferenceLedgerListPriceRangeRule{Min: 9.5, Max: 754.0},
			&TieredPreferenceLedgerNameLengthRule{MaxLength: 86400},
			&TieredPreferenceLedgerCodePrefixRule{Prefix: "REF"},
			&TieredPreferenceLedgerRequiredCodeRule{Message: "tiered preference ledger needs a value"},
			&TieredPreferenceLedgerSequenceRangeRule{Min: 86400, Max: 86400},
		},
	}
}

// TieredPreferenceLedgerStore keeps tiered preference ledgers by code.
type TieredPreferenceLedgerStore interface {
	Find(code string) (*TieredPreferenceLedger, bool)
	Save(item *TieredPreferenceLedger)
	Remove(code string) bool
	List() []*TieredPreferenceLedger
}

// MemoryTieredPreferenceLedgerStore keeps records in memory, in the order they were first saved.
type MemoryTieredPreferenceLedgerStore struct {
	Items map[string]*TieredPreferenceLedger
	Order []string
}

var _ TieredPreferenceLedgerStore = (*MemoryTieredPreferenceLedgerStore)(nil)

func (m *MemoryTieredPreferenceLedgerStore) Find(code string) (*TieredPreferenceLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPreferenceLedgerStore) Save(item *TieredPreferenceLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPreferenceLedgerStore) Remove(code string) bool {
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

func (m *MemoryTieredPreferenceLedgerStore) List() []*TieredPreferenceLedger {
	out := []*TieredPreferenceLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPreferenceLedgerStore() TieredPreferenceLedgerStore {
	return &MemoryTieredPreferenceLedgerStore{Items: map[string]*TieredPreferenceLedger{}, Order: []string{}}
}

// CachedTieredPreferenceLedgerStore serves reads from a short-lived cache in front of another store.
type CachedTieredPreferenceLedgerStore struct {
	Inner  TieredPreferenceLedgerStore
	Cache  *cache.TTLCache[*TieredPreferenceLedger]
	Hits   int
	Misses int
}

var _ TieredPreferenceLedgerStore = (*CachedTieredPreferenceLedgerStore)(nil)

func (c *CachedTieredPreferenceLedgerStore) Find(code string) (*TieredPreferenceLedger, bool) {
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

func (c *CachedTieredPreferenceLedgerStore) Save(item *TieredPreferenceLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPreferenceLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPreferenceLedgerStore) List() []*TieredPreferenceLedger {
	return c.Inner.List()
}

func NewCachedTieredPreferenceLedgerStore(inner TieredPreferenceLedgerStore, ttl int, clockValue clock.Clock) TieredPreferenceLedgerStore {
	return &CachedTieredPreferenceLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPreferenceLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPreferenceLedgerQuery selects tiered preference ledgers. Empty fields match all.
type TieredPreferenceLedgerQuery struct {
	Name         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (tplq *TieredPreferenceLedgerQuery) Matches(item *TieredPreferenceLedger) bool {
	if tplq.Name != "" && text.Normalize(item.Name) != text.Normalize(tplq.Name) {
		return false
	}
	if item.ListPrice < tplq.MinListPrice {
		return false
	}
	if len(tplq.Statuses) > 0 && !slices.Contains(tplq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tplq *TieredPreferenceLedgerQuery) Apply(items []*TieredPreferenceLedger) []*TieredPreferenceLedger {
	matched := collections.Filter(items, func(candidate *TieredPreferenceLedger) bool { return tplq.Matches(candidate) })
	if tplq.Limit > 0 && len(matched) > tplq.Limit {
		return collections.Take(matched, tplq.Limit)
	}
	return matched
}

func FindTieredPreferenceLedgers(store TieredPreferenceLedgerStore, query *TieredPreferenceLedgerQuery) []*TieredPreferenceLedger {
	return query.Apply(store.List())
}

// TieredPreferenceLedgerModifier is one step of the tiered preference ledger calculation.
type TieredPreferenceLedgerModifier interface {
	Describe() string
	Adjust(item *TieredPreferenceLedger, value float64) float64
}

type FlaggedTieredPreferenceLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredPreferenceLedgerModifier = (*FlaggedTieredPreferenceLedgerAdjuster)(nil)

func (f *FlaggedTieredPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredPreferenceLedgerAdjuster) Adjust(item *TieredPreferenceLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameTieredPreferenceLedgerAdjuster struct {
	Factors map[string]float64
}

var _ TieredPreferenceLedgerModifier = (*NameTieredPreferenceLedgerAdjuster)(nil)

func (n *NameTieredPreferenceLedgerAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredPreferenceLedgerAdjuster) Adjust(item *TieredPreferenceLedger, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapTieredPreferenceLedgerAdjuster struct {
	Cap float64
}

var _ TieredPreferenceLedgerModifier = (*CapTieredPreferenceLedgerAdjuster)(nil)

func (c *CapTieredPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredPreferenceLedgerAdjuster) Adjust(item *TieredPreferenceLedger, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingTieredPreferenceLedgerAdjuster struct {
	Step float64
}

var _ TieredPreferenceLedgerModifier = (*RoundingTieredPreferenceLedgerAdjuster)(nil)

func (r *RoundingTieredPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPreferenceLedgerAdjuster) Adjust(item *TieredPreferenceLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTieredPreferenceLedgerAdjuster struct {
	Percent float64
}

var _ TieredPreferenceLedgerModifier = (*PercentTieredPreferenceLedgerAdjuster)(nil)

func (p *PercentTieredPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredPreferenceLedgerAdjuster) Adjust(item *TieredPreferenceLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredPreferenceLedgerEngine runs the tiered preference ledger steps in order and keeps a trace of each.
type TieredPreferenceLedgerEngine struct {
	Steps   []TieredPreferenceLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tple *TieredPreferenceLedgerEngine) Compute(item *TieredPreferenceLedger) float64 {
	current := item.EffectiveValue()
	tple.Trace = []string{}
	for _, step := range tple.Steps {
		next := step.Adjust(item, current)
		tple.Trace = append(tple.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tple.Floor, tple.Ceiling)
}

func (tple *TieredPreferenceLedgerEngine) Explain() string {
	return strings.Join(tple.Trace, "\n")
}

func (tple *TieredPreferenceLedgerEngine) EvaluateAll(items []*TieredPreferenceLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tple.Compute(item)
	}
	return results
}

func DefaultTieredPreferenceLedgerEngine(flagsValue *flags.Registry) *TieredPreferenceLedgerEngine {
	return &TieredPreferenceLedgerEngine{
		Steps: []TieredPreferenceLedgerModifier{
			&FlaggedTieredPreferenceLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-preference-ledger-pending",
				Percent: -3.4,
			},
			&NameTieredPreferenceLedgerAdjuster{Factors: map[string]float64{"retail": 1.37, "east": 0.93}},
			&CapTieredPreferenceLedgerAdjuster{Cap: 15615.0},
			&RoundingTieredPreferenceLedgerAdjuster{Step: 0.5},
			&PercentTieredPreferenceLedgerAdjuster{Percent: -20.6},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 93985.8,
	}
}

// TieredPreferenceLedgerView how screens and exports show a tiered preference ledger.
type TieredPreferenceLedgerView struct {
	CodeText      string
	Name          string
	ListPriceText string
	SequenceText  string
	PhoneText     string
	Budget        string
	StatusLabel   string
}

func ToTieredPreferenceLedgerView(item *TieredPreferenceLedger) *TieredPreferenceLedgerView {
	return &TieredPreferenceLedgerView{
		CodeText:      text.Truncate(item.Code, 120),
		Name:          item.Name,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		PhoneText:     text.Truncate(item.Phone, 40),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTieredPreferenceLedgerViews(items []*TieredPreferenceLedger) []*TieredPreferenceLedgerView {
	views := []*TieredPreferenceLedgerView{}
	for _, item := range items {
		views = append(views, ToTieredPreferenceLedgerView(item))
	}
	return views
}

func SumTieredPreferenceLedgerView(view *TieredPreferenceLedgerView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedListPrice + float64(parsedSequence) + parsedBudget, nil
}

// TieredPreferenceLedgerReport totals of tiered preference ledgers by name.
type TieredPreferenceLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tplr *TieredPreferenceLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tplr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tplr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tplr *TieredPreferenceLedgerReport) Render() string {
	tableValue := table.NewTable(tplr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tplr.Totals)) {
		total := tplr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tplr.Totals)) {
		total := tplr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tplr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredPreferenceLedgerReport(title string, items []*TieredPreferenceLedger, clockValue clock.Clock) *TieredPreferenceLedgerReport {
	groups := collections.GroupBy(items, func(entry *TieredPreferenceLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredPreferenceLedger) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredPreferenceLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredPreferenceLedgerWorkflow moves tiered preference ledgers through their life cycle and keeps a journal
// of what it did.
type TieredPreferenceLedgerWorkflow struct {
	Store     TieredPreferenceLedgerStore
	Validator *TieredPreferenceLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredPreferenceLedgerEngine
}

func (tplw *TieredPreferenceLedgerWorkflow) note(message string) {
	tplw.Journal = append(tplw.Journal, fmt.Sprintf("%v %v", tplw.Clock.Now(), message))
}

func (tplw *TieredPreferenceLedgerWorkflow) Start(code string) error {
	item, ok := tplw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered preference ledger %v not found", code)
	}
	if err := tplw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPreferenceLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tplw.Store.Save(item)
	tplw.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tplw *TieredPreferenceLedgerWorkflow) Close(code string, reason string) error {
	item, ok := tplw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered preference ledger %v not found", code)
	}
	if item.IsTerminal() {
		tplw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPreferenceLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tplw.Store.Save(item)
	tplw.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tplw *TieredPreferenceLedgerWorkflow) Score(code string) (float64, error) {
	item, ok := tplw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered preference ledger %v not found", code)
	}
	result := tplw.Engine.Compute(item)
	tplw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tplw *TieredPreferenceLedgerWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range tplw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tplw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tplw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPreferenceLedgerWorkflow(store TieredPreferenceLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredPreferenceLedgerWorkflow {
	return &TieredPreferenceLedgerWorkflow{
		Store:     store,
		Validator: DefaultTieredPreferenceLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredPreferenceLedgerEngine(flagsValue),
	}
}

// ClassifyTieredPreferenceLedger names the band a tiered preference ledger score falls in.
func ClassifyTieredPreferenceLedger(score float64) string {
	if score < 52.4 {
		return "critical"
	}
	if score < 93.4 {
		return "high"
	}
	return "medium"
}

// ProbeTieredPreferenceLedger runs the default retry policy against a probe that succeeds late.
func ProbeTieredPreferenceLedger() int {
	policy := retry.DefaultPolicy("tiered-preference-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
