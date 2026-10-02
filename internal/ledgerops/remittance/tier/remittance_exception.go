package tier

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

// RemittanceExceptionStatus where a remittance exception is in its life cycle.
type RemittanceExceptionStatus string

const (
	RemittanceExceptionStatusIdle     RemittanceExceptionStatus = "idle"
	RemittanceExceptionStatusWarming  RemittanceExceptionStatus = "warming"
	RemittanceExceptionStatusReady    RemittanceExceptionStatus = "ready"
	RemittanceExceptionStatusDraining RemittanceExceptionStatus = "draining"
	RemittanceExceptionStatusStopped  RemittanceExceptionStatus = "stopped"
)

// RemittanceException is the record of a remittance exception and its current status.
type RemittanceException struct {
	Code            string
	Label           string
	BatchSize       int
	ListPrice       float64
	Margin          float64
	ContactEmail    string
	Name            string
	LeadTimeDays    int
	Country         string
	DurationMinutes int
	Visible         bool
	Status          RemittanceExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceException) IsTerminal() bool {
	switch r.Status {
	case RemittanceExceptionStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceException) CanMoveTo(next RemittanceExceptionStatus) bool {
	switch r.Status {
	case RemittanceExceptionStatusIdle:
		switch next {
		case RemittanceExceptionStatusWarming, RemittanceExceptionStatusStopped:
			return true
		}
		return false
	case RemittanceExceptionStatusWarming:
		switch next {
		case RemittanceExceptionStatusDraining, RemittanceExceptionStatusStopped:
			return true
		}
		return false
	case RemittanceExceptionStatusReady:
		switch next {
		case RemittanceExceptionStatusDraining, RemittanceExceptionStatusStopped:
			return true
		}
		return false
	case RemittanceExceptionStatusDraining:
		switch next {
		case RemittanceExceptionStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceException) MoveTo(next RemittanceExceptionStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance exception %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RemittanceException) NetVolume() float64 {
	return math.Round(float64(r.LeadTimeDays)*r.Margin*100) / 100
}

func (r *RemittanceException) Copy() *RemittanceException {
	return &RemittanceException{
		Code:            r.Code,
		Label:           r.Label,
		BatchSize:       r.BatchSize,
		ListPrice:       r.ListPrice,
		Margin:          r.Margin,
		ContactEmail:    r.ContactEmail,
		Name:            r.Name,
		LeadTimeDays:    r.LeadTimeDays,
		Country:         r.Country,
		DurationMinutes: r.DurationMinutes,
		Visible:         r.Visible,
		Status:          r.Status,
	}
}

func (r *RemittanceException) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRemittanceException starts a remittance exception in status idle.
func NewRemittanceException(code string, label string) *RemittanceException {
	return &RemittanceException{
		Code:            code,
		Label:           label,
		BatchSize:       0,
		ListPrice:       0.0,
		Margin:          0.0,
		ContactEmail:    "",
		Name:            "",
		LeadTimeDays:    0,
		Country:         "",
		DurationMinutes: 0,
		Visible:         false,
		Status:          RemittanceExceptionStatusIdle,
	}
}

// RemittanceExceptionRule is a rule a remittance exception must pass. Check returns its problems, or none.
type RemittanceExceptionRule interface {
	Check(item *RemittanceException) []string
}

type RemittanceExceptionRequiredLabelRule struct {
	Message string
}

var _ RemittanceExceptionRule = (*RemittanceExceptionRequiredLabelRule)(nil)

func (r *RemittanceExceptionRequiredLabelRule) Check(item *RemittanceException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceExceptionVisibleGuardRule struct {
	Limit int
}

var _ RemittanceExceptionRule = (*RemittanceExceptionVisibleGuardRule)(nil)

func (r *RemittanceExceptionVisibleGuardRule) Check(item *RemittanceException) []string {
	if item.Visible && item.BatchSize > r.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while visible", item.BatchSize, r.Limit)}
	}
	return []string{}
}

type RemittanceExceptionListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceExceptionRule = (*RemittanceExceptionListPriceRangeRule)(nil)

func (r *RemittanceExceptionListPriceRangeRule) Check(item *RemittanceException) []string {
	value := item.ListPrice
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RemittanceExceptionValidator runs every rule of a remittance exception.
type RemittanceExceptionValidator struct {
	Rules []RemittanceExceptionRule
}

func (r *RemittanceExceptionValidator) Validate(item *RemittanceException) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceExceptionValidator) RequireValid(item *RemittanceException) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceExceptionValidator) ValidateAll(items []*RemittanceException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceExceptionValidator() *RemittanceExceptionValidator {
	return &RemittanceExceptionValidator{
		Rules: []RemittanceExceptionRule{
			&RemittanceExceptionRequiredLabelRule{Message: "remittance exception needs a value"},
			&RemittanceExceptionVisibleGuardRule{Limit: 255},
			&RemittanceExceptionListPriceRangeRule{Min: 0.7, Max: 1507.8},
		},
	}
}

// RemittanceExceptionStore keeps remittance exceptions by code.
type RemittanceExceptionStore interface {
	Find(code string) (*RemittanceException, bool)
	Save(item *RemittanceException)
	Remove(code string) bool
	List() []*RemittanceException
}

// MemoryRemittanceExceptionStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceExceptionStore struct {
	Items map[string]*RemittanceException
	Order []string
}

var _ RemittanceExceptionStore = (*MemoryRemittanceExceptionStore)(nil)

func (m *MemoryRemittanceExceptionStore) Find(code string) (*RemittanceException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceExceptionStore) Save(item *RemittanceException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceExceptionStore) Remove(code string) bool {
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

func (m *MemoryRemittanceExceptionStore) List() []*RemittanceException {
	out := []*RemittanceException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceExceptionStore() RemittanceExceptionStore {
	return &MemoryRemittanceExceptionStore{Items: map[string]*RemittanceException{}, Order: []string{}}
}

// CachedRemittanceExceptionStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceExceptionStore struct {
	Inner  RemittanceExceptionStore
	Cache  *cache.TTLCache[*RemittanceException]
	Hits   int
	Misses int
}

var _ RemittanceExceptionStore = (*CachedRemittanceExceptionStore)(nil)

func (c *CachedRemittanceExceptionStore) Find(code string) (*RemittanceException, bool) {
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

func (c *CachedRemittanceExceptionStore) Save(item *RemittanceException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceExceptionStore) List() []*RemittanceException {
	return c.Inner.List()
}

func NewCachedRemittanceExceptionStore(inner RemittanceExceptionStore, ttl int, clockValue clock.Clock) RemittanceExceptionStore {
	return &CachedRemittanceExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceExceptionQuery selects remittance exceptions. Empty fields match all.
type RemittanceExceptionQuery struct {
	Country   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RemittanceExceptionQuery) Matches(item *RemittanceException) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Margin < r.MinMargin {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceExceptionQuery) Apply(items []*RemittanceException) []*RemittanceException {
	matched := collections.Filter(items, func(candidate *RemittanceException) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceExceptions(store RemittanceExceptionStore, query *RemittanceExceptionQuery) []*RemittanceException {
	return query.Apply(store.List())
}

// RemittanceExceptionAdjuster is one step of the remittance exception calculation.
type RemittanceExceptionAdjuster interface {
	Describe() string
	Adjust(item *RemittanceException, value float64) float64
}

type MinimumRemittanceExceptionAdjuster struct {
	Minimum float64
}

var _ RemittanceExceptionAdjuster = (*MinimumRemittanceExceptionAdjuster)(nil)

func (m *MinimumRemittanceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceExceptionAdjuster) Adjust(item *RemittanceException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRemittanceExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceExceptionAdjuster = (*TieredRemittanceExceptionAdjuster)(nil)

func (trea *TieredRemittanceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredRemittanceExceptionAdjuster) Adjust(item *RemittanceException, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

type RoundingRemittanceExceptionAdjuster struct {
	Step float64
}

var _ RemittanceExceptionAdjuster = (*RoundingRemittanceExceptionAdjuster)(nil)

func (r *RoundingRemittanceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceExceptionAdjuster) Adjust(item *RemittanceException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RemittanceExceptionEngine runs the remittance exception steps in order and keeps a trace of each.
type RemittanceExceptionEngine struct {
	Steps   []RemittanceExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceExceptionEngine) Compute(item *RemittanceException) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceExceptionEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceExceptionEngine) EvaluateAll(items []*RemittanceException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRemittanceExceptionEngine() *RemittanceExceptionEngine {
	return &RemittanceExceptionEngine{
		Steps: []RemittanceExceptionAdjuster{
			&MinimumRemittanceExceptionAdjuster{Minimum: 5.4},
			&TieredRemittanceExceptionAdjuster{Bounds: []float64{2997.0, 3886.0}, Rates: []float64{0.97, 0.87}},
			&RoundingRemittanceExceptionAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 47385.0,
	}
}

// RemittanceExceptionView how screens and exports show a remittance exception.
type RemittanceExceptionView struct {
	CodeText            string
	Label               string
	BatchSize           string
	ListPriceText       string
	Margin              string
	ContactEmail        string
	NameText            string
	LeadTimeDaysText    string
	Country             string
	DurationMinutesText string
	Visible             string
	StatusLabel         string
}

func ToRemittanceExceptionView(item *RemittanceException) *RemittanceExceptionView {
	return &RemittanceExceptionView{
		CodeText:            text.Truncate(item.Code, 64),
		Label:               item.Label,
		BatchSize:           strconv.Itoa(item.BatchSize),
		ListPriceText:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Margin:              strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ContactEmail:        item.ContactEmail,
		NameText:            item.Name,
		LeadTimeDaysText:    strconv.Itoa(item.LeadTimeDays),
		Country:             item.Country,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Visible:             fmt.Sprintf("%v", item.Visible),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceExceptionViews(items []*RemittanceException) []*RemittanceExceptionView {
	views := []*RemittanceExceptionView{}
	for _, item := range items {
		views = append(views, ToRemittanceExceptionView(item))
	}
	return views
}

func SumRemittanceExceptionView(view *RemittanceExceptionView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedBatchSize) + parsedListPrice + parsedMargin, nil
}

// RemittanceExceptionReport totals of remittance exceptions by country.
type RemittanceExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceExceptionReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceExceptionReport(title string, items []*RemittanceException, clockValue clock.Clock) *RemittanceExceptionReport {
	groups := collections.GroupBy(items, func(entry *RemittanceException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceException) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RemittanceExceptionDesk moves remittance exceptions through their life cycle and keeps a journal of what it
// did.
type RemittanceExceptionDesk struct {
	Store     RemittanceExceptionStore
	Validator *RemittanceExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceExceptionEngine
}

func (r *RemittanceExceptionDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceExceptionDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance exception %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceExceptionStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RemittanceExceptionDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance exception %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceExceptionStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RemittanceExceptionDesk) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance exception %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceExceptionDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceExceptionDesk(store RemittanceExceptionStore, clockValue clock.Clock) *RemittanceExceptionDesk {
	return &RemittanceExceptionDesk{
		Store:     store,
		Validator: DefaultRemittanceExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceExceptionEngine(),
	}
}

func RemittanceExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeRemittanceExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRemittanceExceptionCode puts a remittance exception code in its canonical RE- form.
func NormalizeRemittanceExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RE-") {
		return clean
	}
	return fmt.Sprintf("RE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RemittanceExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
