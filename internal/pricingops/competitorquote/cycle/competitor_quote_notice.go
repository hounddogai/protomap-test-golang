package cycle

import (
	"fmt"
	"maps"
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

// CompetitorQuoteNoticeStatus where a competitor quote notice is in its life cycle.
type CompetitorQuoteNoticeStatus string

const (
	CompetitorQuoteNoticeStatusRequested CompetitorQuoteNoticeStatus = "requested"
	CompetitorQuoteNoticeStatusGranted   CompetitorQuoteNoticeStatus = "granted"
	CompetitorQuoteNoticeStatusRevoked   CompetitorQuoteNoticeStatus = "revoked"
	CompetitorQuoteNoticeStatusExpired   CompetitorQuoteNoticeStatus = "expired"
)

// CompetitorQuoteNotice is a competitor quote notice. Its code is unique within a tenant.
type CompetitorQuoteNotice struct {
	Code     string
	Label    string
	Minimum  float64
	Unit     string
	Archived bool
	Status   CompetitorQuoteNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteNotice) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteNoticeStatusExpired:
		return true
	}
	return false
}

func (c *CompetitorQuoteNotice) CanMoveTo(next CompetitorQuoteNoticeStatus) bool {
	switch c.Status {
	case CompetitorQuoteNoticeStatusRequested:
		return next == CompetitorQuoteNoticeStatusExpired
	case CompetitorQuoteNoticeStatusGranted:
		return next == CompetitorQuoteNoticeStatusRevoked || next == CompetitorQuoteNoticeStatusExpired
	case CompetitorQuoteNoticeStatusRevoked:
		return next == CompetitorQuoteNoticeStatusExpired
	}
	return false
}

func (c *CompetitorQuoteNotice) MoveTo(next CompetitorQuoteNoticeStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote notice %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteNotice) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CompetitorQuoteNotice) MeasuredValue() float64 {
	return c.Minimum
}

func (c *CompetitorQuoteNotice) Copy() *CompetitorQuoteNotice {
	return &CompetitorQuoteNotice{
		Code:     c.Code,
		Label:    c.Label,
		Minimum:  c.Minimum,
		Unit:     c.Unit,
		Archived: c.Archived,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteNotice) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCompetitorQuoteNotice starts a competitor quote notice in status requested.
func NewCompetitorQuoteNotice(code string, label string) *CompetitorQuoteNotice {
	return &CompetitorQuoteNotice{
		Code:     code,
		Label:    label,
		Minimum:  0.0,
		Unit:     "",
		Archived: false,
		Status:   CompetitorQuoteNoticeStatusRequested,
	}
}

// CompetitorQuoteNoticeRule is a rule a competitor quote notice must pass. Check returns its problems, or
// none.
type CompetitorQuoteNoticeRule interface {
	Check(item *CompetitorQuoteNotice) []string
}

type CompetitorQuoteNoticeCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeCodePrefixRule)(nil)

func (c *CompetitorQuoteNoticeCodePrefixRule) Check(item *CompetitorQuoteNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteNoticeAllowedLabelRule struct {
	Allowed []string
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeAllowedLabelRule)(nil)

func (c *CompetitorQuoteNoticeAllowedLabelRule) Check(item *CompetitorQuoteNotice) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type CompetitorQuoteNoticeMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeMinimumRangeRule)(nil)

func (c *CompetitorQuoteNoticeMinimumRangeRule) Check(item *CompetitorQuoteNotice) []string {
	value := item.Minimum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteNoticeRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeRequiredCodeRule)(nil)

func (c *CompetitorQuoteNoticeRequiredCodeRule) Check(item *CompetitorQuoteNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteNoticeLabelLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeLabelLengthRule)(nil)

func (c *CompetitorQuoteNoticeLabelLengthRule) Check(item *CompetitorQuoteNotice) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteNoticeUnitLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteNoticeRule = (*CompetitorQuoteNoticeUnitLengthRule)(nil)

func (c *CompetitorQuoteNoticeUnitLengthRule) Check(item *CompetitorQuoteNotice) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteNoticeValidator runs every rule of a competitor quote notice.
type CompetitorQuoteNoticeValidator struct {
	Rules []CompetitorQuoteNoticeRule
}

func (c *CompetitorQuoteNoticeValidator) Validate(item *CompetitorQuoteNotice) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteNoticeValidator) RequireValid(item *CompetitorQuoteNotice) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteNoticeValidator) ValidateAll(items []*CompetitorQuoteNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteNoticeValidator() *CompetitorQuoteNoticeValidator {
	return &CompetitorQuoteNoticeValidator{
		Rules: []CompetitorQuoteNoticeRule{
			&CompetitorQuoteNoticeCodePrefixRule{Prefix: "ACM"},
			&CompetitorQuoteNoticeAllowedLabelRule{Allowed: []string{"weighted", "regional"}},
			&CompetitorQuoteNoticeMinimumRangeRule{Min: 5.3, Max: 2424.2},
			&CompetitorQuoteNoticeRequiredCodeRule{Message: "competitor quote notice needs an entry"},
			&CompetitorQuoteNoticeLabelLengthRule{MaxLength: 64},
			&CompetitorQuoteNoticeUnitLengthRule{MaxLength: 64},
		},
	}
}

// CompetitorQuoteNoticeStore keeps competitor quote notices by code.
type CompetitorQuoteNoticeStore interface {
	Find(code string) (*CompetitorQuoteNotice, bool)
	Save(item *CompetitorQuoteNotice)
	Remove(code string) bool
	List() []*CompetitorQuoteNotice
}

// MemoryCompetitorQuoteNoticeStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteNoticeStore struct {
	Items map[string]*CompetitorQuoteNotice
	Order []string
}

var _ CompetitorQuoteNoticeStore = (*MemoryCompetitorQuoteNoticeStore)(nil)

func (m *MemoryCompetitorQuoteNoticeStore) Find(code string) (*CompetitorQuoteNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteNoticeStore) Save(item *CompetitorQuoteNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteNoticeStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteNoticeStore) List() []*CompetitorQuoteNotice {
	out := []*CompetitorQuoteNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteNoticeStore() CompetitorQuoteNoticeStore {
	return &MemoryCompetitorQuoteNoticeStore{Items: map[string]*CompetitorQuoteNotice{}, Order: []string{}}
}

// CachedCompetitorQuoteNoticeStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteNoticeStore struct {
	Inner  CompetitorQuoteNoticeStore
	Cache  *cache.TTLCache[*CompetitorQuoteNotice]
	Hits   int
	Misses int
}

var _ CompetitorQuoteNoticeStore = (*CachedCompetitorQuoteNoticeStore)(nil)

func (c *CachedCompetitorQuoteNoticeStore) Find(code string) (*CompetitorQuoteNotice, bool) {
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

func (c *CachedCompetitorQuoteNoticeStore) Save(item *CompetitorQuoteNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteNoticeStore) List() []*CompetitorQuoteNotice {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteNoticeStore(inner CompetitorQuoteNoticeStore, ttl int, clockValue clock.Clock) CompetitorQuoteNoticeStore {
	return &CachedCompetitorQuoteNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteNoticeQuery selects competitor quote notices. Empty fields match all.
type CompetitorQuoteNoticeQuery struct {
	Unit       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CompetitorQuoteNoticeQuery) Matches(item *CompetitorQuoteNotice) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteNoticeQuery) Apply(items []*CompetitorQuoteNotice) []*CompetitorQuoteNotice {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteNotice) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteNotices(store CompetitorQuoteNoticeStore, query *CompetitorQuoteNoticeQuery) []*CompetitorQuoteNotice {
	return query.Apply(store.List())
}

// CompetitorQuoteNoticeStep is one step of the competitor quote notice calculation.
type CompetitorQuoteNoticeStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteNotice, value float64) float64
}

type PercentCompetitorQuoteNoticeAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteNoticeStep = (*PercentCompetitorQuoteNoticeAdjuster)(nil)

func (p *PercentCompetitorQuoteNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteNoticeAdjuster) Adjust(item *CompetitorQuoteNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCompetitorQuoteNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteNoticeStep = (*FlaggedCompetitorQuoteNoticeAdjuster)(nil)

func (f *FlaggedCompetitorQuoteNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteNoticeAdjuster) Adjust(item *CompetitorQuoteNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type UnitCompetitorQuoteNoticeAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteNoticeStep = (*UnitCompetitorQuoteNoticeAdjuster)(nil)

func (u *UnitCompetitorQuoteNoticeAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCompetitorQuoteNoticeAdjuster) Adjust(item *CompetitorQuoteNotice, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCompetitorQuoteNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteNoticeStep = (*TieredCompetitorQuoteNoticeAdjuster)(nil)

func (tcqna *TieredCompetitorQuoteNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqna.Bounds))
}

func (tcqna *TieredCompetitorQuoteNoticeAdjuster) Adjust(item *CompetitorQuoteNotice, value float64) float64 {
	for index := range len(tcqna.Bounds) {
		if value <= tcqna.Bounds[index] && index < len(tcqna.Rates) {
			return value * tcqna.Rates[index]
		}
	}
	return value
}

// CompetitorQuoteNoticeEngine runs the competitor quote notice steps in order and keeps a trace of each.
type CompetitorQuoteNoticeEngine struct {
	Steps   []CompetitorQuoteNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteNoticeEngine) Price(item *CompetitorQuoteNotice) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteNoticeEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteNoticeEngine) EvaluateAll(items []*CompetitorQuoteNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCompetitorQuoteNoticeEngine(flagsValue *flags.Registry) *CompetitorQuoteNoticeEngine {
	return &CompetitorQuoteNoticeEngine{
		Steps: []CompetitorQuoteNoticeStep{
			&PercentCompetitorQuoteNoticeAdjuster{Percent: -3.1},
			&FlaggedCompetitorQuoteNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-notice-capped",
				Percent: -4.5,
			},
			&UnitCompetitorQuoteNoticeAdjuster{Factors: map[string]float64{"south": 1.29, "online": 1.03}},
			&TieredCompetitorQuoteNoticeAdjuster{Bounds: []float64{56.0, 1788.0}, Rates: []float64{1.09, 1.02}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 89778.5,
	}
}

// CompetitorQuoteNoticeView how screens and exports show a competitor quote notice.
type CompetitorQuoteNoticeView struct {
	CodeText    string
	Label       string
	MinimumText string
	Unit        string
	Archived    string
	StatusLabel string
}

func ToCompetitorQuoteNoticeView(item *CompetitorQuoteNotice) *CompetitorQuoteNoticeView {
	return &CompetitorQuoteNoticeView{
		CodeText:    item.Code,
		Label:       item.Label,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Unit:        item.Unit,
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteNoticeViews(items []*CompetitorQuoteNotice) []*CompetitorQuoteNoticeView {
	views := []*CompetitorQuoteNoticeView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteNoticeView(item))
	}
	return views
}

func SumCompetitorQuoteNoticeView(view *CompetitorQuoteNoticeView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMinimum, nil
}

// CompetitorQuoteNoticeReport totals of competitor quote notices by unit.
type CompetitorQuoteNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteNoticeReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuoteNoticeReport(title string, items []*CompetitorQuoteNotice, clockValue clock.Clock) *CompetitorQuoteNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CompetitorQuoteNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteNoticeDesk moves competitor quote notices through their life cycle and keeps a journal of
// what it did.
type CompetitorQuoteNoticeDesk struct {
	Store     CompetitorQuoteNoticeStore
	Validator *CompetitorQuoteNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteNoticeEngine
}

func (c *CompetitorQuoteNoticeDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteNoticeDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote notice %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteNoticeStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CompetitorQuoteNoticeDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote notice %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteNoticeStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteNoticeDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote notice %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteNoticeDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCompetitorQuoteNoticeDesk(store CompetitorQuoteNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteNoticeDesk {
	return &CompetitorQuoteNoticeDesk{
		Store:     store,
		Validator: DefaultCompetitorQuoteNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteNoticeEngine(flagsValue),
	}
}

// ProbeCompetitorQuoteNotice runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteNotice() int {
	policy := retry.DefaultPolicy("competitor-quote-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CompetitorQuoteNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func CompetitorQuoteNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// CompetitorQuoteNoticeBudgetFit counts how many amounts fit in a budget of 54241.0, in order.
func CompetitorQuoteNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54241.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
