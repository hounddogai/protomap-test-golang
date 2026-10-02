package preference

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

// DefaultForecastRunReservationStatus where a default forecast run reservation is in its life cycle.
type DefaultForecastRunReservationStatus string

const (
	DefaultForecastRunReservationStatusCreated   DefaultForecastRunReservationStatus = "created"
	DefaultForecastRunReservationStatusValidated DefaultForecastRunReservationStatus = "validated"
	DefaultForecastRunReservationStatusPublished DefaultForecastRunReservationStatus = "published"
	DefaultForecastRunReservationStatusRetired   DefaultForecastRunReservationStatus = "retired"
)

// DefaultForecastRunReservation is a default forecast run reservation. Its code is unique within a tenant.
type DefaultForecastRunReservation struct {
	Code    string
	Title   string
	Rate    float64
	Country string
	Limit   int
	TaxCode string
	Status  DefaultForecastRunReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultForecastRunReservation) IsTerminal() bool {
	switch d.Status {
	case DefaultForecastRunReservationStatusRetired:
		return true
	}
	return false
}

func (d *DefaultForecastRunReservation) CanMoveTo(next DefaultForecastRunReservationStatus) bool {
	switch d.Status {
	case DefaultForecastRunReservationStatusCreated:
		switch next {
		case DefaultForecastRunReservationStatusValidated, DefaultForecastRunReservationStatusPublished:
			return true
		}
		return false
	case DefaultForecastRunReservationStatusValidated:
		return next == DefaultForecastRunReservationStatusPublished
	case DefaultForecastRunReservationStatusPublished:
		switch next {
		case DefaultForecastRunReservationStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultForecastRunReservation) MoveTo(next DefaultForecastRunReservationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default forecast run reservation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultForecastRunReservation) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DefaultForecastRunReservation) WeightedVolume() float64 {
	return math.Round(d.Rate*float64(d.Limit)*100) / 100
}

func (d *DefaultForecastRunReservation) Copy() *DefaultForecastRunReservation {
	return &DefaultForecastRunReservation{
		Code:    d.Code,
		Title:   d.Title,
		Rate:    d.Rate,
		Country: d.Country,
		Limit:   d.Limit,
		TaxCode: d.TaxCode,
		Status:  d.Status,
	}
}

func (d *DefaultForecastRunReservation) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultForecastRunReservation starts a default forecast run reservation in status created.
func NewDefaultForecastRunReservation(code string, title string) *DefaultForecastRunReservation {
	return &DefaultForecastRunReservation{
		Code:    code,
		Title:   title,
		Rate:    0.0,
		Country: "",
		Limit:   0,
		TaxCode: "",
		Status:  DefaultForecastRunReservationStatusCreated,
	}
}

// DefaultForecastRunReservationRule is a rule a default forecast run reservation must pass. Check returns its
// problems, or none.
type DefaultForecastRunReservationRule interface {
	Check(item *DefaultForecastRunReservation) []string
}

type DefaultForecastRunReservationAllowedTitleRule struct {
	Allowed []string
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationAllowedTitleRule)(nil)

func (d *DefaultForecastRunReservationAllowedTitleRule) Check(item *DefaultForecastRunReservation) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

type DefaultForecastRunReservationLimitRangeRule struct {
	Min int
	Max int
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationLimitRangeRule)(nil)

func (d *DefaultForecastRunReservationLimitRangeRule) Check(item *DefaultForecastRunReservation) []string {
	value := item.Limit
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultForecastRunReservationCodeLengthRule struct {
	MaxLength int
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationCodeLengthRule)(nil)

func (d *DefaultForecastRunReservationCodeLengthRule) Check(item *DefaultForecastRunReservation) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultForecastRunReservationRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationRateRangeRule)(nil)

func (d *DefaultForecastRunReservationRateRangeRule) Check(item *DefaultForecastRunReservation) []string {
	value := item.Rate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultForecastRunReservationCodePrefixRule struct {
	Prefix string
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationCodePrefixRule)(nil)

func (d *DefaultForecastRunReservationCodePrefixRule) Check(item *DefaultForecastRunReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultForecastRunReservationRequiredTitleRule struct {
	Message string
}

var _ DefaultForecastRunReservationRule = (*DefaultForecastRunReservationRequiredTitleRule)(nil)

func (d *DefaultForecastRunReservationRequiredTitleRule) Check(item *DefaultForecastRunReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultForecastRunReservationValidator runs every rule of a default forecast run reservation.
type DefaultForecastRunReservationValidator struct {
	Rules []DefaultForecastRunReservationRule
}

func (d *DefaultForecastRunReservationValidator) Validate(item *DefaultForecastRunReservation) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultForecastRunReservationValidator) RequireValid(item *DefaultForecastRunReservation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultForecastRunReservationValidator) ValidateAll(items []*DefaultForecastRunReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultForecastRunReservationValidator() *DefaultForecastRunReservationValidator {
	return &DefaultForecastRunReservationValidator{
		Rules: []DefaultForecastRunReservationRule{
			&DefaultForecastRunReservationAllowedTitleRule{Allowed: []string{"scheduled"}},
			&DefaultForecastRunReservationLimitRangeRule{Min: 32, Max: 3600},
			&DefaultForecastRunReservationCodeLengthRule{MaxLength: 3600},
			&DefaultForecastRunReservationRateRangeRule{Min: 9.4, Max: 2034.5},
			&DefaultForecastRunReservationCodePrefixRule{Prefix: "X"},
			&DefaultForecastRunReservationRequiredTitleRule{
				Message: "default forecast run reservation needs a value",
			},
		},
	}
}

// DefaultForecastRunReservationStore keeps default forecast run reservations by code.
type DefaultForecastRunReservationStore interface {
	Find(code string) (*DefaultForecastRunReservation, bool)
	Save(item *DefaultForecastRunReservation)
	Remove(code string) bool
	List() []*DefaultForecastRunReservation
}

// MemoryDefaultForecastRunReservationStore keeps records in memory, in the order they were first saved.
type MemoryDefaultForecastRunReservationStore struct {
	Items map[string]*DefaultForecastRunReservation
	Order []string
}

var _ DefaultForecastRunReservationStore = (*MemoryDefaultForecastRunReservationStore)(nil)

func (m *MemoryDefaultForecastRunReservationStore) Find(code string) (*DefaultForecastRunReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultForecastRunReservationStore) Save(item *DefaultForecastRunReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultForecastRunReservationStore) Remove(code string) bool {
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

func (m *MemoryDefaultForecastRunReservationStore) List() []*DefaultForecastRunReservation {
	out := []*DefaultForecastRunReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultForecastRunReservationStore() DefaultForecastRunReservationStore {
	return &MemoryDefaultForecastRunReservationStore{
		Items: map[string]*DefaultForecastRunReservation{},
		Order: []string{},
	}
}

// CachedDefaultForecastRunReservationStore serves reads from a short-lived cache in front of another store.
type CachedDefaultForecastRunReservationStore struct {
	Inner  DefaultForecastRunReservationStore
	Cache  *cache.TTLCache[*DefaultForecastRunReservation]
	Hits   int
	Misses int
}

var _ DefaultForecastRunReservationStore = (*CachedDefaultForecastRunReservationStore)(nil)

func (c *CachedDefaultForecastRunReservationStore) Find(code string) (*DefaultForecastRunReservation, bool) {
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

func (c *CachedDefaultForecastRunReservationStore) Save(item *DefaultForecastRunReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultForecastRunReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultForecastRunReservationStore) List() []*DefaultForecastRunReservation {
	return c.Inner.List()
}

func NewCachedDefaultForecastRunReservationStore(inner DefaultForecastRunReservationStore, ttl int, clockValue clock.Clock) DefaultForecastRunReservationStore {
	return &CachedDefaultForecastRunReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultForecastRunReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultForecastRunReservationQuery selects default forecast run reservations. Empty fields match all.
type DefaultForecastRunReservationQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (d *DefaultForecastRunReservationQuery) Matches(item *DefaultForecastRunReservation) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Rate < d.MinRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultForecastRunReservationQuery) Apply(items []*DefaultForecastRunReservation) []*DefaultForecastRunReservation {
	matched := collections.Filter(items, func(candidate *DefaultForecastRunReservation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultForecastRunReservations(store DefaultForecastRunReservationStore, query *DefaultForecastRunReservationQuery) []*DefaultForecastRunReservation {
	return query.Apply(store.List())
}

// DefaultForecastRunReservationFactor is one step of the default forecast run reservation calculation.
type DefaultForecastRunReservationFactor interface {
	Describe() string
	Adjust(item *DefaultForecastRunReservation, value float64) float64
}

type PercentDefaultForecastRunReservationAdjuster struct {
	Percent float64
}

var _ DefaultForecastRunReservationFactor = (*PercentDefaultForecastRunReservationAdjuster)(nil)

func (p *PercentDefaultForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultForecastRunReservationAdjuster) Adjust(item *DefaultForecastRunReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DefaultForecastRunReservationRateOffsetAdjuster struct {
	Weight float64
}

var _ DefaultForecastRunReservationFactor = (*DefaultForecastRunReservationRateOffsetAdjuster)(nil)

func (d *DefaultForecastRunReservationRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", d.Weight)
}

func (d *DefaultForecastRunReservationRateOffsetAdjuster) Adjust(item *DefaultForecastRunReservation, value float64) float64 {
	return value + item.Rate*d.Weight
}

type CountryDefaultForecastRunReservationAdjuster struct {
	Factors map[string]float64
}

var _ DefaultForecastRunReservationFactor = (*CountryDefaultForecastRunReservationAdjuster)(nil)

func (c *CountryDefaultForecastRunReservationAdjuster) Describe() string {
	return "by country"
}

func (c *CountryDefaultForecastRunReservationAdjuster) Adjust(item *DefaultForecastRunReservation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDefaultForecastRunReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultForecastRunReservationFactor = (*FlaggedDefaultForecastRunReservationAdjuster)(nil)

func (f *FlaggedDefaultForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultForecastRunReservationAdjuster) Adjust(item *DefaultForecastRunReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDefaultForecastRunReservationAdjuster struct {
	Cap float64
}

var _ DefaultForecastRunReservationFactor = (*CapDefaultForecastRunReservationAdjuster)(nil)

func (c *CapDefaultForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultForecastRunReservationAdjuster) Adjust(item *DefaultForecastRunReservation, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultForecastRunReservationEngine runs the default forecast run reservation steps in order and keeps a
// trace of each.
type DefaultForecastRunReservationEngine struct {
	Steps   []DefaultForecastRunReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultForecastRunReservationEngine) Price(item *DefaultForecastRunReservation) float64 {
	current := item.WeightedVolume()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultForecastRunReservationEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultForecastRunReservationEngine) EvaluateAll(items []*DefaultForecastRunReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultForecastRunReservationEngine(flagsValue *flags.Registry) *DefaultForecastRunReservationEngine {
	return &DefaultForecastRunReservationEngine{
		Steps: []DefaultForecastRunReservationFactor{
			&PercentDefaultForecastRunReservationAdjuster{Percent: 17.5},
			&DefaultForecastRunReservationRateOffsetAdjuster{Weight: 0.49},
			&CountryDefaultForecastRunReservationAdjuster{
				Factors: map[string]float64{"west": 1.08, "north": 1.26, "central": 1.28},
			},
			&FlaggedDefaultForecastRunReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "default-forecast-run-reservation-weighted",
				Percent: -5.8,
			},
			&CapDefaultForecastRunReservationAdjuster{Cap: 3633.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 25271.3,
	}
}

// DefaultForecastRunReservationView how screens and exports show a default forecast run reservation.
type DefaultForecastRunReservationView struct {
	Code        string
	Title       string
	RateText    string
	CountryText string
	Limit       string
	TaxCodeText string
	StatusLabel string
}

func ToDefaultForecastRunReservationView(item *DefaultForecastRunReservation) *DefaultForecastRunReservationView {
	return &DefaultForecastRunReservationView{
		Code:        text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 120),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CountryText: item.Country,
		Limit:       strconv.Itoa(item.Limit),
		TaxCodeText: item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultForecastRunReservationViews(items []*DefaultForecastRunReservation) []*DefaultForecastRunReservationView {
	views := []*DefaultForecastRunReservationView{}
	for _, item := range items {
		views = append(views, ToDefaultForecastRunReservationView(item))
	}
	return views
}

func SumDefaultForecastRunReservationView(view *DefaultForecastRunReservationView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedRate + float64(parsedLimit), nil
}

// DefaultForecastRunReservationReport totals of default forecast run reservations by country.
type DefaultForecastRunReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultForecastRunReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultForecastRunReservationReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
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

func BuildDefaultForecastRunReservationReport(title string, items []*DefaultForecastRunReservation, clockValue clock.Clock) *DefaultForecastRunReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &DefaultForecastRunReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultForecastRunReservationWorkflow moves default forecast run reservations through their life cycle and
// keeps a journal of what it did.
type DefaultForecastRunReservationWorkflow struct {
	Store     DefaultForecastRunReservationStore
	Validator *DefaultForecastRunReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultForecastRunReservationEngine
}

func (d *DefaultForecastRunReservationWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultForecastRunReservationWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default forecast run reservation %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultForecastRunReservationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DefaultForecastRunReservationWorkflow) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default forecast run reservation %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultForecastRunReservationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DefaultForecastRunReservationWorkflow) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default forecast run reservation %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultForecastRunReservationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDefaultForecastRunReservationWorkflow(store DefaultForecastRunReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultForecastRunReservationWorkflow {
	return &DefaultForecastRunReservationWorkflow{
		Store:     store,
		Validator: DefaultDefaultForecastRunReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultForecastRunReservationEngine(flagsValue),
	}
}

func DefaultForecastRunReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeDefaultForecastRunReservationCode puts a default forecast run reservation code in its canonical
// DFRR- form.
func NormalizeDefaultForecastRunReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DFRR-") {
		return clean
	}
	return fmt.Sprintf("DFRR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultForecastRunReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
