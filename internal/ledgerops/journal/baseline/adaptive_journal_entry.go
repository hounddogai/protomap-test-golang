package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveJournalEntryStatus where a adaptive journal entry is in its life cycle.
type AdaptiveJournalEntryStatus string

const (
	AdaptiveJournalEntryStatusDraft     AdaptiveJournalEntryStatus = "draft"
	AdaptiveJournalEntryStatusPending   AdaptiveJournalEntryStatus = "pending"
	AdaptiveJournalEntryStatusActive    AdaptiveJournalEntryStatus = "active"
	AdaptiveJournalEntryStatusSuspended AdaptiveJournalEntryStatus = "suspended"
	AdaptiveJournalEntryStatusClosed    AdaptiveJournalEntryStatus = "closed"
)

// AdaptiveJournalEntry is a adaptive journal entry as the journal team keeps it.
type AdaptiveJournalEntry struct {
	Code       string
	Name       string
	Threshold  float64
	Phone      string
	BasketSize int
	Locale     string
	BatchSize  int
	Currency   string
	Reviewer   string
	Status     AdaptiveJournalEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveJournalEntry) IsTerminal() bool {
	switch a.Status {
	case AdaptiveJournalEntryStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveJournalEntry) CanMoveTo(next AdaptiveJournalEntryStatus) bool {
	switch a.Status {
	case AdaptiveJournalEntryStatusDraft:
		return next == AdaptiveJournalEntryStatusPending || next == AdaptiveJournalEntryStatusSuspended
	case AdaptiveJournalEntryStatusPending:
		switch next {
		case AdaptiveJournalEntryStatusSuspended, AdaptiveJournalEntryStatusClosed:
			return true
		}
		return false
	case AdaptiveJournalEntryStatusActive:
		return next == AdaptiveJournalEntryStatusSuspended
	case AdaptiveJournalEntryStatusSuspended:
		return next == AdaptiveJournalEntryStatusClosed
	}
	return false
}

func (a *AdaptiveJournalEntry) MoveTo(next AdaptiveJournalEntryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive journal entry %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveJournalEntry) Label() string {
	return fmt.Sprintf("%v %v", "adaptive journal entry", a.Code)
}

func (a *AdaptiveJournalEntry) EffectiveVolume() float64 {
	return math.Round((a.Threshold+float64(a.BasketSize))*100) / 100
}

func (a *AdaptiveJournalEntry) Copy() *AdaptiveJournalEntry {
	return &AdaptiveJournalEntry{
		Code:       a.Code,
		Name:       a.Name,
		Threshold:  a.Threshold,
		Phone:      a.Phone,
		BasketSize: a.BasketSize,
		Locale:     a.Locale,
		BatchSize:  a.BatchSize,
		Currency:   a.Currency,
		Reviewer:   a.Reviewer,
		Status:     a.Status,
	}
}

func (a *AdaptiveJournalEntry) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAdaptiveJournalEntry starts a adaptive journal entry in status draft.
func NewAdaptiveJournalEntry(code string, name string) *AdaptiveJournalEntry {
	return &AdaptiveJournalEntry{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		Phone:      "",
		BasketSize: 0,
		Locale:     "",
		BatchSize:  0,
		Currency:   "",
		Reviewer:   "",
		Status:     AdaptiveJournalEntryStatusDraft,
	}
}

// AdaptiveJournalEntryRule is a rule a adaptive journal entry must pass. Check returns its problems, or none.
type AdaptiveJournalEntryRule interface {
	Check(item *AdaptiveJournalEntry) []string
}

type AdaptiveJournalEntryNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveJournalEntryRule = (*AdaptiveJournalEntryNameLengthRule)(nil)

func (a *AdaptiveJournalEntryNameLengthRule) Check(item *AdaptiveJournalEntry) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveJournalEntryRequiredLocaleRule struct {
	Message string
}

var _ AdaptiveJournalEntryRule = (*AdaptiveJournalEntryRequiredLocaleRule)(nil)

func (a *AdaptiveJournalEntryRequiredLocaleRule) Check(item *AdaptiveJournalEntry) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveJournalEntryRequiredCodeRule struct {
	Message string
}

var _ AdaptiveJournalEntryRule = (*AdaptiveJournalEntryRequiredCodeRule)(nil)

func (a *AdaptiveJournalEntryRequiredCodeRule) Check(item *AdaptiveJournalEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveJournalEntryLocaleLengthRule struct {
	MaxLength int
}

var _ AdaptiveJournalEntryRule = (*AdaptiveJournalEntryLocaleLengthRule)(nil)

func (a *AdaptiveJournalEntryLocaleLengthRule) Check(item *AdaptiveJournalEntry) []string {
	size := len(item.Locale)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveJournalEntryValidator runs every rule of a adaptive journal entry.
type AdaptiveJournalEntryValidator struct {
	Rules []AdaptiveJournalEntryRule
}

func (a *AdaptiveJournalEntryValidator) Validate(item *AdaptiveJournalEntry) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveJournalEntryValidator) RequireValid(item *AdaptiveJournalEntry) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveJournalEntryValidator) ValidateAll(items []*AdaptiveJournalEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveJournalEntryValidator() *AdaptiveJournalEntryValidator {
	return &AdaptiveJournalEntryValidator{
		Rules: []AdaptiveJournalEntryRule{
			&AdaptiveJournalEntryNameLengthRule{MaxLength: 32},
			&AdaptiveJournalEntryRequiredLocaleRule{Message: "adaptive journal entry needs an entry"},
			&AdaptiveJournalEntryRequiredCodeRule{Message: "adaptive journal entry needs this field"},
			&AdaptiveJournalEntryLocaleLengthRule{MaxLength: 32},
		},
	}
}

// AdaptiveJournalEntryStore keeps adaptive journal entries by code.
type AdaptiveJournalEntryStore interface {
	Find(code string) (*AdaptiveJournalEntry, bool)
	Save(item *AdaptiveJournalEntry)
	Remove(code string) bool
	List() []*AdaptiveJournalEntry
}

// MemoryAdaptiveJournalEntryStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveJournalEntryStore struct {
	Items map[string]*AdaptiveJournalEntry
	Order []string
}

var _ AdaptiveJournalEntryStore = (*MemoryAdaptiveJournalEntryStore)(nil)

func (m *MemoryAdaptiveJournalEntryStore) Find(code string) (*AdaptiveJournalEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveJournalEntryStore) Save(item *AdaptiveJournalEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveJournalEntryStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveJournalEntryStore) List() []*AdaptiveJournalEntry {
	out := []*AdaptiveJournalEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveJournalEntryStore() AdaptiveJournalEntryStore {
	return &MemoryAdaptiveJournalEntryStore{Items: map[string]*AdaptiveJournalEntry{}, Order: []string{}}
}

// CachedAdaptiveJournalEntryStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveJournalEntryStore struct {
	Inner  AdaptiveJournalEntryStore
	Cache  *cache.TTLCache[*AdaptiveJournalEntry]
	Hits   int
	Misses int
}

var _ AdaptiveJournalEntryStore = (*CachedAdaptiveJournalEntryStore)(nil)

func (c *CachedAdaptiveJournalEntryStore) Find(code string) (*AdaptiveJournalEntry, bool) {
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

func (c *CachedAdaptiveJournalEntryStore) Save(item *AdaptiveJournalEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveJournalEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveJournalEntryStore) List() []*AdaptiveJournalEntry {
	return c.Inner.List()
}

func NewCachedAdaptiveJournalEntryStore(inner AdaptiveJournalEntryStore, ttl int, clockValue clock.Clock) AdaptiveJournalEntryStore {
	return &CachedAdaptiveJournalEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveJournalEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveJournalEntryQuery selects adaptive journal entries. Empty fields match all.
type AdaptiveJournalEntryQuery struct {
	Locale       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (a *AdaptiveJournalEntryQuery) Matches(item *AdaptiveJournalEntry) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.Threshold < a.MinThreshold {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveJournalEntryQuery) Apply(items []*AdaptiveJournalEntry) []*AdaptiveJournalEntry {
	matched := collections.Filter(items, func(candidate *AdaptiveJournalEntry) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveJournalEntries(store AdaptiveJournalEntryStore, query *AdaptiveJournalEntryQuery) []*AdaptiveJournalEntry {
	return query.Apply(store.List())
}

// AdaptiveJournalEntryAdjuster is one step of the adaptive journal entry calculation.
type AdaptiveJournalEntryAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveJournalEntry, value float64) float64
}

type TieredAdaptiveJournalEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveJournalEntryAdjuster = (*TieredAdaptiveJournalEntryAdjuster)(nil)

func (tajea *TieredAdaptiveJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tajea.Bounds))
}

func (tajea *TieredAdaptiveJournalEntryAdjuster) Adjust(item *AdaptiveJournalEntry, value float64) float64 {
	for index := range len(tajea.Bounds) {
		if value <= tajea.Bounds[index] && index < len(tajea.Rates) {
			return value * tajea.Rates[index]
		}
	}
	return value
}

type FlaggedAdaptiveJournalEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveJournalEntryAdjuster = (*FlaggedAdaptiveJournalEntryAdjuster)(nil)

func (f *FlaggedAdaptiveJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveJournalEntryAdjuster) Adjust(item *AdaptiveJournalEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type AdaptiveJournalEntryBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveJournalEntryAdjuster = (*AdaptiveJournalEntryBatchSizeOffsetAdjuster)(nil)

func (a *AdaptiveJournalEntryBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", a.Weight)
}

func (a *AdaptiveJournalEntryBatchSizeOffsetAdjuster) Adjust(item *AdaptiveJournalEntry, value float64) float64 {
	return value + float64(item.BatchSize)*a.Weight
}

type LocaleAdaptiveJournalEntryAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveJournalEntryAdjuster = (*LocaleAdaptiveJournalEntryAdjuster)(nil)

func (l *LocaleAdaptiveJournalEntryAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleAdaptiveJournalEntryAdjuster) Adjust(item *AdaptiveJournalEntry, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAdaptiveJournalEntryAdjuster struct {
	Percent float64
}

var _ AdaptiveJournalEntryAdjuster = (*PercentAdaptiveJournalEntryAdjuster)(nil)

func (p *PercentAdaptiveJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveJournalEntryAdjuster) Adjust(item *AdaptiveJournalEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveJournalEntryEngine runs the adaptive journal entry steps in order and keeps a trace of each.
type AdaptiveJournalEntryEngine struct {
	Steps   []AdaptiveJournalEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveJournalEntryEngine) Evaluate(item *AdaptiveJournalEntry) float64 {
	current := item.EffectiveVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveJournalEntryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveJournalEntryEngine) EvaluateAll(items []*AdaptiveJournalEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveJournalEntryEngine(flagsValue *flags.Registry) *AdaptiveJournalEntryEngine {
	return &AdaptiveJournalEntryEngine{
		Steps: []AdaptiveJournalEntryAdjuster{
			&TieredAdaptiveJournalEntryAdjuster{Bounds: []float64{6517.0, 8789.0}, Rates: []float64{1.18, 1.03}},
			&FlaggedAdaptiveJournalEntryAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-journal-entry-legacy",
				Percent: -1.7,
			},
			&AdaptiveJournalEntryBatchSizeOffsetAdjuster{Weight: 1.48},
			&LocaleAdaptiveJournalEntryAdjuster{Factors: map[string]float64{"west": 1.19}},
			&PercentAdaptiveJournalEntryAdjuster{Percent: 6.6},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 70044.4,
	}
}

// AdaptiveJournalEntryView how screens and exports show a adaptive journal entry.
type AdaptiveJournalEntryView struct {
	Code          string
	NameText      string
	Threshold     string
	Phone         string
	BasketSize    string
	Locale        string
	BatchSizeText string
	CurrencyText  string
	ReviewerText  string
	StatusLabel   string
}

func ToAdaptiveJournalEntryView(item *AdaptiveJournalEntry) *AdaptiveJournalEntryView {
	return &AdaptiveJournalEntryView{
		Code:          item.Code,
		NameText:      item.Name,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Phone:         text.Truncate(item.Phone, 40),
		BasketSize:    strconv.Itoa(item.BasketSize),
		Locale:        item.Locale,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		CurrencyText:  text.Truncate(item.Currency, 40),
		ReviewerText:  item.Reviewer,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveJournalEntryViews(items []*AdaptiveJournalEntry) []*AdaptiveJournalEntryView {
	views := []*AdaptiveJournalEntryView{}
	for _, item := range items {
		views = append(views, ToAdaptiveJournalEntryView(item))
	}
	return views
}

func SumAdaptiveJournalEntryView(view *AdaptiveJournalEntryView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedThreshold + float64(parsedBasketSize) + float64(parsedBatchSize), nil
}

// AdaptiveJournalEntryService moves adaptive journal entries through their life cycle and keeps a journal of
// what it did.
type AdaptiveJournalEntryService struct {
	Store     AdaptiveJournalEntryStore
	Validator *AdaptiveJournalEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveJournalEntryEngine
}

func (a *AdaptiveJournalEntryService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveJournalEntryService) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive journal entry %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveJournalEntryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AdaptiveJournalEntryService) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive journal entry %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveJournalEntryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AdaptiveJournalEntryService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive journal entry %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveJournalEntryService) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAdaptiveJournalEntryService(store AdaptiveJournalEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *AdaptiveJournalEntryService {
	return &AdaptiveJournalEntryService{
		Store:     store,
		Validator: DefaultAdaptiveJournalEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveJournalEntryEngine(flagsValue),
	}
}

// ClassifyAdaptiveJournalEntry names the band a adaptive journal entry score falls in.
func ClassifyAdaptiveJournalEntry(score float64) string {
	if score < 32.3 {
		return "elevated"
	}
	if score < 86.3 {
		return "minimal"
	}
	if score < 96.1 {
		return "watch"
	}
	return "critical"
}

// NormalizeAdaptiveJournalEntryCode puts a adaptive journal entry code in its canonical AJE- form.
func NormalizeAdaptiveJournalEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AJE-") {
		return clean
	}
	return fmt.Sprintf("AJE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAdaptiveJournalEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
