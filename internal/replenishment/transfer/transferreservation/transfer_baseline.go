package transferreservation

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

// TransferBaselineStatus where a transfer baseline is in its life cycle.
type TransferBaselineStatus string

const (
	TransferBaselineStatusCreated   TransferBaselineStatus = "created"
	TransferBaselineStatusValidated TransferBaselineStatus = "validated"
	TransferBaselineStatusPublished TransferBaselineStatus = "published"
	TransferBaselineStatusRetired   TransferBaselineStatus = "retired"
)

// TransferBaseline is the record of a transfer baseline and its current status.
type TransferBaseline struct {
	Code       string
	Name       string
	BatchSize  int
	OwnerID    string
	SKU        string
	Archived   bool
	Locale     string
	MarginRate float64
	Phone      string
	Brand      string
	Status     TransferBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tb *TransferBaseline) IsTerminal() bool {
	switch tb.Status {
	case TransferBaselineStatusRetired:
		return true
	}
	return false
}

func (tb *TransferBaseline) CanMoveTo(next TransferBaselineStatus) bool {
	switch tb.Status {
	case TransferBaselineStatusCreated:
		return next == TransferBaselineStatusRetired
	case TransferBaselineStatusValidated:
		return next == TransferBaselineStatusPublished || next == TransferBaselineStatusRetired
	case TransferBaselineStatusPublished:
		switch next {
		case TransferBaselineStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (tb *TransferBaseline) MoveTo(next TransferBaselineStatus) error {
	if !tb.CanMoveTo(next) {
		return fmt.Errorf("transfer baseline %v cannot move from %v to %v", tb.Code, tb.Status, next)
	}
	tb.Status = next
	return nil
}

func (tb *TransferBaseline) Label() string {
	return fmt.Sprintf("%v [%v]", tb.Code, tb.Name)
}

func (tb *TransferBaseline) WeightedValue() float64 {
	return math.Round(tb.MarginRate*float64(tb.BatchSize)*100) / 100
}

func (tb *TransferBaseline) Copy() *TransferBaseline {
	return &TransferBaseline{
		Code:       tb.Code,
		Name:       tb.Name,
		BatchSize:  tb.BatchSize,
		OwnerID:    tb.OwnerID,
		SKU:        tb.SKU,
		Archived:   tb.Archived,
		Locale:     tb.Locale,
		MarginRate: tb.MarginRate,
		Phone:      tb.Phone,
		Brand:      tb.Brand,
		Status:     tb.Status,
	}
}

func (tb *TransferBaseline) GroupKey() string {
	return text.Normalize(tb.Locale)
}

// NewTransferBaseline starts a transfer baseline in status created.
func NewTransferBaseline(code string, name string) *TransferBaseline {
	return &TransferBaseline{
		Code:       code,
		Name:       name,
		BatchSize:  0,
		OwnerID:    "",
		SKU:        "",
		Archived:   false,
		Locale:     "",
		MarginRate: 0.0,
		Phone:      "",
		Brand:      "",
		Status:     TransferBaselineStatusCreated,
	}
}

// TransferBaselineRule is a rule a transfer baseline must pass. Check returns its problems, or none.
type TransferBaselineRule interface {
	Check(item *TransferBaseline) []string
}

type TransferBaselineRequiredCodeRule struct {
	Message string
}

var _ TransferBaselineRule = (*TransferBaselineRequiredCodeRule)(nil)

func (tbrcr *TransferBaselineRequiredCodeRule) Check(item *TransferBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tbrcr.Message}
	}
	return []string{}
}

type TransferBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ TransferBaselineRule = (*TransferBaselineAllowedCodeRule)(nil)

func (tbacr *TransferBaselineAllowedCodeRule) Check(item *TransferBaseline) []string {
	if len(tbacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tbacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type TransferBaselineNameLengthRule struct {
	MaxLength int
}

var _ TransferBaselineRule = (*TransferBaselineNameLengthRule)(nil)

func (tbnlr *TransferBaselineNameLengthRule) Check(item *TransferBaseline) []string {
	size := len(item.Name)
	if size > tbnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tbnlr.MaxLength)}
	}
	return []string{}
}

type TransferBaselineCodePrefixRule struct {
	Prefix string
}

var _ TransferBaselineRule = (*TransferBaselineCodePrefixRule)(nil)

func (tbcpr *TransferBaselineCodePrefixRule) Check(item *TransferBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tbcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tbcpr.Prefix)}
	}
	return []string{}
}

// TransferBaselineValidator runs every rule of a transfer baseline.
type TransferBaselineValidator struct {
	Rules []TransferBaselineRule
}

func (tbv *TransferBaselineValidator) Validate(item *TransferBaseline) []string {
	problems := []string{}
	for _, rule := range tbv.Rules {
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

func (tbv *TransferBaselineValidator) RequireValid(item *TransferBaseline) error {
	problems := tbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tbv *TransferBaselineValidator) ValidateAll(items []*TransferBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferBaselineValidator() *TransferBaselineValidator {
	return &TransferBaselineValidator{
		Rules: []TransferBaselineRule{
			&TransferBaselineRequiredCodeRule{Message: "transfer baseline needs this field"},
			&TransferBaselineAllowedCodeRule{Allowed: []string{}},
			&TransferBaselineNameLengthRule{MaxLength: 3600},
			&TransferBaselineCodePrefixRule{Prefix: "Q"},
		},
	}
}

// TransferBaselineStore keeps transfer baselines by code.
type TransferBaselineStore interface {
	Find(code string) (*TransferBaseline, bool)
	Save(item *TransferBaseline)
	Remove(code string) bool
	List() []*TransferBaseline
}

// MemoryTransferBaselineStore keeps records in memory, in the order they were first saved.
type MemoryTransferBaselineStore struct {
	Items map[string]*TransferBaseline
	Order []string
}

var _ TransferBaselineStore = (*MemoryTransferBaselineStore)(nil)

func (m *MemoryTransferBaselineStore) Find(code string) (*TransferBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferBaselineStore) Save(item *TransferBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferBaselineStore) Remove(code string) bool {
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

func (m *MemoryTransferBaselineStore) List() []*TransferBaseline {
	out := []*TransferBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferBaselineStore() TransferBaselineStore {
	return &MemoryTransferBaselineStore{Items: map[string]*TransferBaseline{}, Order: []string{}}
}

// CachedTransferBaselineStore serves reads from a short-lived cache in front of another store.
type CachedTransferBaselineStore struct {
	Inner  TransferBaselineStore
	Cache  *cache.TTLCache[*TransferBaseline]
	Hits   int
	Misses int
}

var _ TransferBaselineStore = (*CachedTransferBaselineStore)(nil)

func (c *CachedTransferBaselineStore) Find(code string) (*TransferBaseline, bool) {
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

func (c *CachedTransferBaselineStore) Save(item *TransferBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferBaselineStore) List() []*TransferBaseline {
	return c.Inner.List()
}

func NewCachedTransferBaselineStore(inner TransferBaselineStore, ttl int, clockValue clock.Clock) TransferBaselineStore {
	return &CachedTransferBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferBaselineQuery selects transfer baselines. Empty fields match all.
type TransferBaselineQuery struct {
	Locale       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (tbq *TransferBaselineQuery) Matches(item *TransferBaseline) bool {
	if tbq.Locale != "" && text.Normalize(item.Locale) != text.Normalize(tbq.Locale) {
		return false
	}
	if item.BatchSize < tbq.MinBatchSize {
		return false
	}
	if len(tbq.Statuses) > 0 && !slices.Contains(tbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tbq *TransferBaselineQuery) Apply(items []*TransferBaseline) []*TransferBaseline {
	matched := collections.Filter(items, func(candidate *TransferBaseline) bool { return tbq.Matches(candidate) })
	if tbq.Limit > 0 && len(matched) > tbq.Limit {
		return collections.Take(matched, tbq.Limit)
	}
	return matched
}

func FindTransferBaselines(store TransferBaselineStore, query *TransferBaselineQuery) []*TransferBaseline {
	return query.Apply(store.List())
}

// TransferBaselineStep is one step of the transfer baseline calculation.
type TransferBaselineStep interface {
	Describe() string
	Adjust(item *TransferBaseline, value float64) float64
}

type MinimumTransferBaselineAdjuster struct {
	Minimum float64
}

var _ TransferBaselineStep = (*MinimumTransferBaselineAdjuster)(nil)

func (m *MinimumTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferBaselineAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredTransferBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferBaselineStep = (*TieredTransferBaselineAdjuster)(nil)

func (ttba *TieredTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttba.Bounds))
}

func (ttba *TieredTransferBaselineAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	for index := range len(ttba.Bounds) {
		if value <= ttba.Bounds[index] && index < len(ttba.Rates) {
			return value * ttba.Rates[index]
		}
	}
	return value
}

type PercentTransferBaselineAdjuster struct {
	Percent float64
}

var _ TransferBaselineStep = (*PercentTransferBaselineAdjuster)(nil)

func (p *PercentTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferBaselineAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedTransferBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferBaselineStep = (*FlaggedTransferBaselineAdjuster)(nil)

func (f *FlaggedTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferBaselineAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapTransferBaselineAdjuster struct {
	Cap float64
}

var _ TransferBaselineStep = (*CapTransferBaselineAdjuster)(nil)

func (c *CapTransferBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferBaselineAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type TransferBaselineMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ TransferBaselineStep = (*TransferBaselineMarginRateOffsetAdjuster)(nil)

func (tbmroa *TransferBaselineMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", tbmroa.Weight)
}

func (tbmroa *TransferBaselineMarginRateOffsetAdjuster) Adjust(item *TransferBaseline, value float64) float64 {
	return value + item.MarginRate*tbmroa.Weight
}

// TransferBaselineEngine runs the transfer baseline steps in order and keeps a trace of each.
type TransferBaselineEngine struct {
	Steps   []TransferBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tbe *TransferBaselineEngine) Evaluate(item *TransferBaseline) float64 {
	current := item.WeightedValue()
	tbe.Trace = []string{}
	for _, step := range tbe.Steps {
		next := step.Adjust(item, current)
		tbe.Trace = append(tbe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tbe.Floor, tbe.Ceiling)
}

func (tbe *TransferBaselineEngine) Explain() string {
	return strings.Join(tbe.Trace, "\n")
}

func (tbe *TransferBaselineEngine) EvaluateAll(items []*TransferBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tbe.Evaluate(item)
	}
	return results
}

func DefaultTransferBaselineEngine(flagsValue *flags.Registry) *TransferBaselineEngine {
	return &TransferBaselineEngine{
		Steps: []TransferBaselineStep{
			&MinimumTransferBaselineAdjuster{Minimum: 31.2},
			&TieredTransferBaselineAdjuster{
				Bounds: []float64{4641.0, 8495.0, 8593.0},
				Rates:  []float64{0.81, 0.91, 1.06},
			},
			&PercentTransferBaselineAdjuster{Percent: -8.0},
			&FlaggedTransferBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "transfer-baseline-adaptive",
				Percent: 5.7,
			},
			&CapTransferBaselineAdjuster{Cap: 13360.0},
			&TransferBaselineMarginRateOffsetAdjuster{Weight: 0.8},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 54780.4,
	}
}

// TransferBaselineView how screens and exports show a transfer baseline.
type TransferBaselineView struct {
	Code           string
	Name           string
	BatchSize      string
	OwnerID        string
	SKU            string
	ArchivedText   string
	Locale         string
	MarginRateText string
	Phone          string
	BrandText      string
	StatusLabel    string
}

func ToTransferBaselineView(item *TransferBaseline) *TransferBaselineView {
	return &TransferBaselineView{
		Code:           item.Code,
		Name:           item.Name,
		BatchSize:      strconv.Itoa(item.BatchSize),
		OwnerID:        item.OwnerID,
		SKU:            item.SKU,
		ArchivedText:   fmt.Sprintf("%v", item.Archived),
		Locale:         text.Truncate(item.Locale, 40),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Phone:          item.Phone,
		BrandText:      item.Brand,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTransferBaselineViews(items []*TransferBaseline) []*TransferBaselineView {
	views := []*TransferBaselineView{}
	for _, item := range items {
		views = append(views, ToTransferBaselineView(item))
	}
	return views
}

func SumTransferBaselineView(view *TransferBaselineView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedBatchSize) + parsedMarginRate, nil
}

// TransferBaselineReport totals of transfer baselines by locale.
type TransferBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tbr *TransferBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tbr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tbr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tbr *TransferBaselineReport) Render() string {
	tableValue := table.NewTable(tbr.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tbr.Totals)) {
		total := tbr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tbr.Totals)) {
		total := tbr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tbr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferBaselineReport(title string, items []*TransferBaseline, clockValue clock.Clock) *TransferBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &TransferBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferBaselineWorkflow moves transfer baselines through their life cycle and keeps a journal of what it
// did.
type TransferBaselineWorkflow struct {
	Store     TransferBaselineStore
	Validator *TransferBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferBaselineEngine
}

func (tbw *TransferBaselineWorkflow) note(message string) {
	tbw.Journal = append(tbw.Journal, fmt.Sprintf("%v %v", tbw.Clock.Now(), message))
}

func (tbw *TransferBaselineWorkflow) Start(code string) error {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer baseline %v not found", code)
	}
	if err := tbw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferBaselineStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tbw.Store.Save(item)
	tbw.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (tbw *TransferBaselineWorkflow) Settle(code string, reason string) error {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer baseline %v not found", code)
	}
	if item.IsTerminal() {
		tbw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferBaselineStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tbw.Store.Save(item)
	tbw.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (tbw *TransferBaselineWorkflow) Estimate(code string) (float64, error) {
	item, ok := tbw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer baseline %v not found", code)
	}
	result := tbw.Engine.Evaluate(item)
	tbw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tbw *TransferBaselineWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tbw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tbw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tbw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferBaselineWorkflow(store TransferBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferBaselineWorkflow {
	return &TransferBaselineWorkflow{
		Store:     store,
		Validator: DefaultTransferBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferBaselineEngine(flagsValue),
	}
}

func TransferBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizeTransferBaselineCode puts a transfer baseline code in its canonical TB- form.
func NormalizeTransferBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TB-") {
		return clean
	}
	return fmt.Sprintf("TB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeTransferBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
