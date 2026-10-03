package runthreshold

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

// ForecastRunEntryStatus where a forecast run entry is in its life cycle.
type ForecastRunEntryStatus string

const (
	ForecastRunEntryStatusCreated   ForecastRunEntryStatus = "created"
	ForecastRunEntryStatusValidated ForecastRunEntryStatus = "validated"
	ForecastRunEntryStatusPublished ForecastRunEntryStatus = "published"
	ForecastRunEntryStatusRetired   ForecastRunEntryStatus = "retired"
)

// ForecastRunEntry is the record of a forecast run entry and its current status.
type ForecastRunEntry struct {
	Code        string
	Title       string
	Priority    int
	Rate        float64
	Description string
	UnitPrice   float64
	ExternalRef string
	Reviewer    string
	Status      ForecastRunEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunEntry) IsTerminal() bool {
	switch f.Status {
	case ForecastRunEntryStatusRetired:
		return true
	}
	return false
}

func (f *ForecastRunEntry) CanMoveTo(next ForecastRunEntryStatus) bool {
	switch f.Status {
	case ForecastRunEntryStatusCreated:
		switch next {
		case ForecastRunEntryStatusValidated, ForecastRunEntryStatusRetired:
			return true
		}
		return false
	case ForecastRunEntryStatusValidated:
		return next == ForecastRunEntryStatusPublished || next == ForecastRunEntryStatusRetired
	case ForecastRunEntryStatusPublished:
		return next == ForecastRunEntryStatusRetired
	}
	return false
}

func (f *ForecastRunEntry) MoveTo(next ForecastRunEntryStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run entry %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunEntry) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *ForecastRunEntry) EffectiveTotal() float64 {
	return math.Round((f.Rate+float64(f.Priority))*100) / 100
}

func (f *ForecastRunEntry) Copy() *ForecastRunEntry {
	return &ForecastRunEntry{
		Code:        f.Code,
		Title:       f.Title,
		Priority:    f.Priority,
		Rate:        f.Rate,
		Description: f.Description,
		UnitPrice:   f.UnitPrice,
		ExternalRef: f.ExternalRef,
		Reviewer:    f.Reviewer,
		Status:      f.Status,
	}
}

func (f *ForecastRunEntry) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewForecastRunEntry starts a forecast run entry in status created.
func NewForecastRunEntry(code string, title string) *ForecastRunEntry {
	return &ForecastRunEntry{
		Code:        code,
		Title:       title,
		Priority:    0,
		Rate:        0.0,
		Description: "",
		UnitPrice:   0.0,
		ExternalRef: "",
		Reviewer:    "",
		Status:      ForecastRunEntryStatusCreated,
	}
}

// ForecastRunEntryRule is a rule a forecast run entry must pass. Check returns its problems, or none.
type ForecastRunEntryRule interface {
	Check(item *ForecastRunEntry) []string
}

type ForecastRunEntryRequiredCodeRule struct {
	Message string
}

var _ ForecastRunEntryRule = (*ForecastRunEntryRequiredCodeRule)(nil)

func (f *ForecastRunEntryRequiredCodeRule) Check(item *ForecastRunEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunEntryTitleLengthRule struct {
	MaxLength int
}

var _ ForecastRunEntryRule = (*ForecastRunEntryTitleLengthRule)(nil)

func (f *ForecastRunEntryTitleLengthRule) Check(item *ForecastRunEntry) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunEntryRateRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunEntryRule = (*ForecastRunEntryRateRangeRule)(nil)

func (f *ForecastRunEntryRateRangeRule) Check(item *ForecastRunEntry) []string {
	value := item.Rate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunEntryRequiredTitleRule struct {
	Message string
}

var _ ForecastRunEntryRule = (*ForecastRunEntryRequiredTitleRule)(nil)

func (f *ForecastRunEntryRequiredTitleRule) Check(item *ForecastRunEntry) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunEntryExternalRefLengthRule struct {
	MaxLength int
}

var _ ForecastRunEntryRule = (*ForecastRunEntryExternalRefLengthRule)(nil)

func (f *ForecastRunEntryExternalRefLengthRule) Check(item *ForecastRunEntry) []string {
	size := len(item.ExternalRef)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunEntryCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunEntryRule = (*ForecastRunEntryCodePrefixRule)(nil)

func (f *ForecastRunEntryCodePrefixRule) Check(item *ForecastRunEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// ForecastRunEntryValidator runs every rule of a forecast run entry.
type ForecastRunEntryValidator struct {
	Rules []ForecastRunEntryRule
}

func (f *ForecastRunEntryValidator) Validate(item *ForecastRunEntry) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunEntryValidator) RequireValid(item *ForecastRunEntry) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunEntryValidator) ValidateAll(items []*ForecastRunEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunEntryValidator() *ForecastRunEntryValidator {
	return &ForecastRunEntryValidator{
		Rules: []ForecastRunEntryRule{
			&ForecastRunEntryRequiredCodeRule{Message: "forecast run entry needs a value"},
			&ForecastRunEntryTitleLengthRule{MaxLength: 120},
			&ForecastRunEntryRateRangeRule{Min: 4.2, Max: 2577.4},
			&ForecastRunEntryRequiredTitleRule{Message: "forecast run entry needs an entry"},
			&ForecastRunEntryExternalRefLengthRule{MaxLength: 16},
			&ForecastRunEntryCodePrefixRule{Prefix: "X"},
		},
	}
}

// ForecastRunEntryStore keeps forecast run entries by code.
type ForecastRunEntryStore interface {
	Find(code string) (*ForecastRunEntry, bool)
	Save(item *ForecastRunEntry)
	Remove(code string) bool
	List() []*ForecastRunEntry
}

// MemoryForecastRunEntryStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunEntryStore struct {
	Items map[string]*ForecastRunEntry
	Order []string
}

var _ ForecastRunEntryStore = (*MemoryForecastRunEntryStore)(nil)

func (m *MemoryForecastRunEntryStore) Find(code string) (*ForecastRunEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunEntryStore) Save(item *ForecastRunEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunEntryStore) Remove(code string) bool {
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

func (m *MemoryForecastRunEntryStore) List() []*ForecastRunEntry {
	out := []*ForecastRunEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunEntryStore() ForecastRunEntryStore {
	return &MemoryForecastRunEntryStore{Items: map[string]*ForecastRunEntry{}, Order: []string{}}
}

// CachedForecastRunEntryStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunEntryStore struct {
	Inner  ForecastRunEntryStore
	Cache  *cache.TTLCache[*ForecastRunEntry]
	Hits   int
	Misses int
}

var _ ForecastRunEntryStore = (*CachedForecastRunEntryStore)(nil)

func (c *CachedForecastRunEntryStore) Find(code string) (*ForecastRunEntry, bool) {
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

func (c *CachedForecastRunEntryStore) Save(item *ForecastRunEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunEntryStore) List() []*ForecastRunEntry {
	return c.Inner.List()
}

func NewCachedForecastRunEntryStore(inner ForecastRunEntryStore, ttl int, clockValue clock.Clock) ForecastRunEntryStore {
	return &CachedForecastRunEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunEntryQuery selects forecast run entries. Empty fields match all.
type ForecastRunEntryQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (f *ForecastRunEntryQuery) Matches(item *ForecastRunEntry) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Rate < f.MinRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunEntryQuery) Apply(items []*ForecastRunEntry) []*ForecastRunEntry {
	matched := collections.Filter(items, func(candidate *ForecastRunEntry) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunEntries(store ForecastRunEntryStore, query *ForecastRunEntryQuery) []*ForecastRunEntry {
	return query.Apply(store.List())
}

// ForecastRunEntryView how screens and exports show a forecast run entry.
type ForecastRunEntryView struct {
	CodeText    string
	TitleText   string
	Priority    string
	Rate        string
	Description string
	UnitPrice   string
	ExternalRef string
	Reviewer    string
	StatusLabel string
}

func ToForecastRunEntryView(item *ForecastRunEntry) *ForecastRunEntryView {
	return &ForecastRunEntryView{
		CodeText:    item.Code,
		TitleText:   item.Title,
		Priority:    strconv.Itoa(item.Priority),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Description: item.Description,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExternalRef: item.ExternalRef,
		Reviewer:    item.Reviewer,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunEntryViews(items []*ForecastRunEntry) []*ForecastRunEntryView {
	views := []*ForecastRunEntryView{}
	for _, item := range items {
		views = append(views, ToForecastRunEntryView(item))
	}
	return views
}

func SumForecastRunEntryView(view *ForecastRunEntryView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedPriority) + parsedRate + parsedUnitPrice, nil
}

// ForecastRunEntryReport totals of forecast run entries by title.
type ForecastRunEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunEntryReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunEntryReport(title string, items []*ForecastRunEntry, clockValue clock.Clock) *ForecastRunEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &ForecastRunEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ForecastRunEntryService moves forecast run entries through their life cycle and keeps a journal of what it
// did.
type ForecastRunEntryService struct {
	Store     ForecastRunEntryStore
	Validator *ForecastRunEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *ForecastRunEntryService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunEntryService) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run entry %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunEntryStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *ForecastRunEntryService) Complete(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run entry %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunEntryStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *ForecastRunEntryService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewForecastRunEntryService(store ForecastRunEntryStore, clockValue clock.Clock) *ForecastRunEntryService {
	return &ForecastRunEntryService{
		Store:     store,
		Validator: DefaultForecastRunEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeForecastRunEntryCode puts a forecast run entry code in its canonical FRE- form.
func NormalizeForecastRunEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRE-") {
		return clean
	}
	return fmt.Sprintf("FRE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeForecastRunEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ForecastRunEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
