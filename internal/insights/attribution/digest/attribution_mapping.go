package digest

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

// AttributionMappingStatus where a attribution mapping is in its life cycle.
type AttributionMappingStatus string

const (
	AttributionMappingStatusPlanned    AttributionMappingStatus = "planned"
	AttributionMappingStatusScheduled  AttributionMappingStatus = "scheduled"
	AttributionMappingStatusInProgress AttributionMappingStatus = "in_progress"
	AttributionMappingStatusCompleted  AttributionMappingStatus = "completed"
	AttributionMappingStatusCancelled  AttributionMappingStatus = "cancelled"
)

// AttributionMapping is a attribution mapping. Its code is unique within a tenant.
type AttributionMapping struct {
	Code      string
	Title     string
	Brand     string
	Ratio     float64
	Locale    string
	UpdatedAt int
	Margin    float64
	Version   int
	Phone     string
	Quantity  int
	CreatedAt int
	Status    AttributionMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionMapping) IsTerminal() bool {
	switch a.Status {
	case AttributionMappingStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionMapping) CanMoveTo(next AttributionMappingStatus) bool {
	switch a.Status {
	case AttributionMappingStatusPlanned:
		switch next {
		case AttributionMappingStatusCancelled:
			return true
		}
		return false
	case AttributionMappingStatusScheduled:
		switch next {
		case AttributionMappingStatusInProgress, AttributionMappingStatusCompleted:
			return true
		}
		return false
	case AttributionMappingStatusInProgress:
		switch next {
		case AttributionMappingStatusCompleted, AttributionMappingStatusCancelled:
			return true
		}
		return false
	case AttributionMappingStatusCompleted:
		switch next {
		case AttributionMappingStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionMapping) MoveTo(next AttributionMappingStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution mapping %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	a.Version += 1
	return nil
}

func (a *AttributionMapping) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AttributionMapping) NetTotal() float64 {
	return math.Round(a.Margin*float64(a.CreatedAt)*100) / 100
}

func (a *AttributionMapping) Copy() *AttributionMapping {
	return &AttributionMapping{
		Code:      a.Code,
		Title:     a.Title,
		Brand:     a.Brand,
		Ratio:     a.Ratio,
		Locale:    a.Locale,
		UpdatedAt: a.UpdatedAt,
		Margin:    a.Margin,
		Version:   a.Version,
		Phone:     a.Phone,
		Quantity:  a.Quantity,
		CreatedAt: a.CreatedAt,
		Status:    a.Status,
	}
}

func (a *AttributionMapping) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAttributionMapping starts a attribution mapping in status planned.
func NewAttributionMapping(code string, title string) *AttributionMapping {
	return &AttributionMapping{
		Code:      code,
		Title:     title,
		Brand:     "",
		Ratio:     0.0,
		Locale:    "",
		UpdatedAt: 0,
		Margin:    0.0,
		Version:   0,
		Phone:     "",
		Quantity:  0,
		CreatedAt: 0,
		Status:    AttributionMappingStatusPlanned,
	}
}

// AttributionMappingRule is a rule a attribution mapping must pass. Check returns its problems, or none.
type AttributionMappingRule interface {
	Check(item *AttributionMapping) []string
}

type AttributionMappingRatioRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionMappingRule = (*AttributionMappingRatioRangeRule)(nil)

func (a *AttributionMappingRatioRangeRule) Check(item *AttributionMapping) []string {
	value := item.Ratio
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionMappingRequiredCodeRule struct {
	Message string
}

var _ AttributionMappingRule = (*AttributionMappingRequiredCodeRule)(nil)

func (a *AttributionMappingRequiredCodeRule) Check(item *AttributionMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionMappingBrandLengthRule struct {
	MaxLength int
}

var _ AttributionMappingRule = (*AttributionMappingBrandLengthRule)(nil)

func (a *AttributionMappingBrandLengthRule) Check(item *AttributionMapping) []string {
	size := len(item.Brand)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMappingLocaleLengthRule struct {
	MaxLength int
}

var _ AttributionMappingRule = (*AttributionMappingLocaleLengthRule)(nil)

func (a *AttributionMappingLocaleLengthRule) Check(item *AttributionMapping) []string {
	size := len(item.Locale)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMappingCodeLengthRule struct {
	MaxLength int
}

var _ AttributionMappingRule = (*AttributionMappingCodeLengthRule)(nil)

func (a *AttributionMappingCodeLengthRule) Check(item *AttributionMapping) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionMappingRequiredBrandRule struct {
	Message string
}

var _ AttributionMappingRule = (*AttributionMappingRequiredBrandRule)(nil)

func (a *AttributionMappingRequiredBrandRule) Check(item *AttributionMapping) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionMappingValidator runs every rule of a attribution mapping.
type AttributionMappingValidator struct {
	Rules []AttributionMappingRule
}

func (a *AttributionMappingValidator) Validate(item *AttributionMapping) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionMappingValidator) RequireValid(item *AttributionMapping) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionMappingValidator) ValidateAll(items []*AttributionMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionMappingValidator() *AttributionMappingValidator {
	return &AttributionMappingValidator{
		Rules: []AttributionMappingRule{
			&AttributionMappingRatioRangeRule{Min: 0.9, Max: 3518.4},
			&AttributionMappingRequiredCodeRule{Message: "attribution mapping needs a value"},
			&AttributionMappingBrandLengthRule{MaxLength: 32},
			&AttributionMappingLocaleLengthRule{MaxLength: 32},
			&AttributionMappingCodeLengthRule{MaxLength: 64},
			&AttributionMappingRequiredBrandRule{Message: "attribution mapping needs a value"},
		},
	}
}

// AttributionMappingStore keeps attribution mappings by code.
type AttributionMappingStore interface {
	Find(code string) (*AttributionMapping, bool)
	Save(item *AttributionMapping)
	Remove(code string) bool
	List() []*AttributionMapping
}

// MemoryAttributionMappingStore keeps records in memory, in the order they were first saved.
type MemoryAttributionMappingStore struct {
	Items map[string]*AttributionMapping
	Order []string
}

var _ AttributionMappingStore = (*MemoryAttributionMappingStore)(nil)

func (m *MemoryAttributionMappingStore) Find(code string) (*AttributionMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionMappingStore) Save(item *AttributionMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionMappingStore) Remove(code string) bool {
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

func (m *MemoryAttributionMappingStore) List() []*AttributionMapping {
	out := []*AttributionMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionMappingStore() AttributionMappingStore {
	return &MemoryAttributionMappingStore{Items: map[string]*AttributionMapping{}, Order: []string{}}
}

// CachedAttributionMappingStore serves reads from a short-lived cache in front of another store.
type CachedAttributionMappingStore struct {
	Inner  AttributionMappingStore
	Cache  *cache.TTLCache[*AttributionMapping]
	Hits   int
	Misses int
}

var _ AttributionMappingStore = (*CachedAttributionMappingStore)(nil)

func (c *CachedAttributionMappingStore) Find(code string) (*AttributionMapping, bool) {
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

func (c *CachedAttributionMappingStore) Save(item *AttributionMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionMappingStore) List() []*AttributionMapping {
	return c.Inner.List()
}

func NewCachedAttributionMappingStore(inner AttributionMappingStore, ttl int, clockValue clock.Clock) AttributionMappingStore {
	return &CachedAttributionMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionMappingQuery selects attribution mappings. Empty fields match all.
type AttributionMappingQuery struct {
	Locale       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (a *AttributionMappingQuery) Matches(item *AttributionMapping) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.UpdatedAt < a.MinUpdatedAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionMappingQuery) Apply(items []*AttributionMapping) []*AttributionMapping {
	matched := collections.Filter(items, func(candidate *AttributionMapping) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionMappings(store AttributionMappingStore, query *AttributionMappingQuery) []*AttributionMapping {
	return query.Apply(store.List())
}

// AttributionMappingStep is one step of the attribution mapping calculation.
type AttributionMappingStep interface {
	Describe() string
	Adjust(item *AttributionMapping, value float64) float64
}

type LocaleAttributionMappingAdjuster struct {
	Factors map[string]float64
}

var _ AttributionMappingStep = (*LocaleAttributionMappingAdjuster)(nil)

func (l *LocaleAttributionMappingAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleAttributionMappingAdjuster) Adjust(item *AttributionMapping, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAttributionMappingAdjuster struct {
	Cap float64
}

var _ AttributionMappingStep = (*CapAttributionMappingAdjuster)(nil)

func (c *CapAttributionMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionMappingAdjuster) Adjust(item *AttributionMapping, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAttributionMappingAdjuster struct {
	Step float64
}

var _ AttributionMappingStep = (*RoundingAttributionMappingAdjuster)(nil)

func (r *RoundingAttributionMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionMappingAdjuster) Adjust(item *AttributionMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAttributionMappingAdjuster struct {
	Minimum float64
}

var _ AttributionMappingStep = (*MinimumAttributionMappingAdjuster)(nil)

func (m *MinimumAttributionMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionMappingAdjuster) Adjust(item *AttributionMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAttributionMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionMappingStep = (*FlaggedAttributionMappingAdjuster)(nil)

func (f *FlaggedAttributionMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionMappingAdjuster) Adjust(item *AttributionMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AttributionMappingEngine runs the attribution mapping steps in order and keeps a trace of each.
type AttributionMappingEngine struct {
	Steps   []AttributionMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionMappingEngine) Evaluate(item *AttributionMapping) float64 {
	current := item.NetTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionMappingEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionMappingEngine) EvaluateAll(items []*AttributionMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionMappingEngine(flagsValue *flags.Registry) *AttributionMappingEngine {
	return &AttributionMappingEngine{
		Steps: []AttributionMappingStep{
			&LocaleAttributionMappingAdjuster{
				Factors: map[string]float64{"retail": 0.94, "south": 1.37, "west": 0.96},
			},
			&CapAttributionMappingAdjuster{Cap: 47474.0},
			&RoundingAttributionMappingAdjuster{Step: 0.1},
			&MinimumAttributionMappingAdjuster{Minimum: 42.4},
			&FlaggedAttributionMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-mapping-batched",
				Percent: 7.7,
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 11123.5,
	}
}

// AttributionMappingView how screens and exports show a attribution mapping.
type AttributionMappingView struct {
	Code          string
	Title         string
	BrandText     string
	Ratio         string
	Locale        string
	UpdatedAt     string
	Margin        string
	VersionText   string
	Phone         string
	Quantity      string
	CreatedAtText string
	StatusLabel   string
}

func ToAttributionMappingView(item *AttributionMapping) *AttributionMappingView {
	return &AttributionMappingView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 64),
		BrandText:     item.Brand,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Locale:        item.Locale,
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		VersionText:   strconv.Itoa(item.Version),
		Phone:         item.Phone,
		Quantity:      strconv.Itoa(item.Quantity),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionMappingViews(items []*AttributionMapping) []*AttributionMappingView {
	views := []*AttributionMappingView{}
	for _, item := range items {
		views = append(views, ToAttributionMappingView(item))
	}
	return views
}

func SumAttributionMappingView(view *AttributionMappingView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedRatio + float64(parsedUpdatedAt) + parsedMargin, nil
}

// AttributionMappingReport totals of attribution mappings by locale.
type AttributionMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionMappingReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAttributionMappingReport(title string, items []*AttributionMapping, clockValue clock.Clock) *AttributionMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &AttributionMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AttributionMappingManager moves attribution mappings through their life cycle and keeps a journal of what
// it did.
type AttributionMappingManager struct {
	Store     AttributionMappingStore
	Validator *AttributionMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionMappingEngine
}

func (a *AttributionMappingManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionMappingManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution mapping %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionMappingStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AttributionMappingManager) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution mapping %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionMappingStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AttributionMappingManager) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution mapping %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionMappingManager) Scan(cutoff int) int {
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

func NewAttributionMappingManager(store AttributionMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *AttributionMappingManager {
	return &AttributionMappingManager{
		Store:     store,
		Validator: DefaultAttributionMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionMappingEngine(flagsValue),
	}
}

// AttributionMappingBudgetFit counts how many amounts fit in a budget of 94305.0, in order.
func AttributionMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94305.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AttributionMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func AttributionMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAttributionMappingCode puts a attribution mapping code in its canonical AM- form.
func NormalizeAttributionMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}
