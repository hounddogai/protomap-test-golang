package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingRecordStatus where a facing record is in its life cycle.
type FacingRecordStatus string

const (
	FacingRecordStatusProposed  FacingRecordStatus = "proposed"
	FacingRecordStatusApproved  FacingRecordStatus = "approved"
	FacingRecordStatusRejected  FacingRecordStatus = "rejected"
	FacingRecordStatusWithdrawn FacingRecordStatus = "withdrawn"
)

// FacingRecord is one facing record, with what the planners need to act on it.
type FacingRecord struct {
	Code      string
	Label     string
	Notes     string
	Archived  bool
	Visible   bool
	UnitPrice float64
	Status    FacingRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingRecord) IsTerminal() bool {
	switch f.Status {
	case FacingRecordStatusWithdrawn:
		return true
	}
	return false
}

func (f *FacingRecord) CanMoveTo(next FacingRecordStatus) bool {
	switch f.Status {
	case FacingRecordStatusProposed:
		return next == FacingRecordStatusApproved || next == FacingRecordStatusRejected
	case FacingRecordStatusApproved:
		switch next {
		case FacingRecordStatusRejected:
			return true
		}
		return false
	case FacingRecordStatusRejected:
		switch next {
		case FacingRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FacingRecord) MoveTo(next FacingRecordStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing record %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingRecord) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FacingRecord) MeasuredValue() float64 {
	return f.UnitPrice
}

func (f *FacingRecord) Copy() *FacingRecord {
	return &FacingRecord{
		Code:      f.Code,
		Label:     f.Label,
		Notes:     f.Notes,
		Archived:  f.Archived,
		Visible:   f.Visible,
		UnitPrice: f.UnitPrice,
		Status:    f.Status,
	}
}

func (f *FacingRecord) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingRecord starts a facing record in status proposed.
func NewFacingRecord(code string, label string) *FacingRecord {
	return &FacingRecord{
		Code:      code,
		Label:     label,
		Notes:     "",
		Archived:  false,
		Visible:   false,
		UnitPrice: 0.0,
		Status:    FacingRecordStatusProposed,
	}
}

// FacingRecordRule is a rule a facing record must pass. Check returns its problems, or none.
type FacingRecordRule interface {
	Check(item *FacingRecord) []string
}

type FacingRecordCodePrefixRule struct {
	Prefix string
}

var _ FacingRecordRule = (*FacingRecordCodePrefixRule)(nil)

func (f *FacingRecordCodePrefixRule) Check(item *FacingRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingRecordRequiredNotesRule struct {
	Message string
}

var _ FacingRecordRule = (*FacingRecordRequiredNotesRule)(nil)

func (f *FacingRecordRequiredNotesRule) Check(item *FacingRecord) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingRecordAllowedNotesRule struct {
	Allowed []string
}

var _ FacingRecordRule = (*FacingRecordAllowedNotesRule)(nil)

func (f *FacingRecordAllowedNotesRule) Check(item *FacingRecord) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is too long", item.Notes)}
	}
	return []string{}
}

type FacingRecordLabelLengthRule struct {
	MaxLength int
}

var _ FacingRecordRule = (*FacingRecordLabelLengthRule)(nil)

func (f *FacingRecordLabelLengthRule) Check(item *FacingRecord) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingRecordArchivedGuardRule struct {
	Limit float64
}

var _ FacingRecordRule = (*FacingRecordArchivedGuardRule)(nil)

func (f *FacingRecordArchivedGuardRule) Check(item *FacingRecord) []string {
	if item.Archived && item.UnitPrice > f.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while archived", item.UnitPrice, f.Limit)}
	}
	return []string{}
}

type FacingRecordNotesLengthRule struct {
	MaxLength int
}

var _ FacingRecordRule = (*FacingRecordNotesLengthRule)(nil)

func (f *FacingRecordNotesLengthRule) Check(item *FacingRecord) []string {
	size := len(item.Notes)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingRecordValidator runs every rule of a facing record.
type FacingRecordValidator struct {
	Rules []FacingRecordRule
}

func (f *FacingRecordValidator) Validate(item *FacingRecord) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingRecordValidator) RequireValid(item *FacingRecord) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingRecordValidator) ValidateAll(items []*FacingRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingRecordValidator() *FacingRecordValidator {
	return &FacingRecordValidator{
		Rules: []FacingRecordRule{
			&FacingRecordCodePrefixRule{Prefix: "Q"},
			&FacingRecordRequiredNotesRule{Message: "facing record needs an entry"},
			&FacingRecordAllowedNotesRule{Allowed: []string{"manual", "manual", "primary"}},
			&FacingRecordLabelLengthRule{MaxLength: 16},
			&FacingRecordArchivedGuardRule{Limit: 7.8},
			&FacingRecordNotesLengthRule{MaxLength: 32},
		},
	}
}

// FacingRecordStore keeps facing records by code.
type FacingRecordStore interface {
	Find(code string) (*FacingRecord, bool)
	Save(item *FacingRecord)
	Remove(code string) bool
	List() []*FacingRecord
}

// MemoryFacingRecordStore keeps records in memory, in the order they were first saved.
type MemoryFacingRecordStore struct {
	Items map[string]*FacingRecord
	Order []string
}

var _ FacingRecordStore = (*MemoryFacingRecordStore)(nil)

func (m *MemoryFacingRecordStore) Find(code string) (*FacingRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingRecordStore) Save(item *FacingRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingRecordStore) Remove(code string) bool {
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

func (m *MemoryFacingRecordStore) List() []*FacingRecord {
	out := []*FacingRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingRecordStore() FacingRecordStore {
	return &MemoryFacingRecordStore{Items: map[string]*FacingRecord{}, Order: []string{}}
}

// CachedFacingRecordStore serves reads from a short-lived cache in front of another store.
type CachedFacingRecordStore struct {
	Inner  FacingRecordStore
	Cache  *cache.TTLCache[*FacingRecord]
	Hits   int
	Misses int
}

var _ FacingRecordStore = (*CachedFacingRecordStore)(nil)

func (c *CachedFacingRecordStore) Find(code string) (*FacingRecord, bool) {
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

func (c *CachedFacingRecordStore) Save(item *FacingRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingRecordStore) List() []*FacingRecord {
	return c.Inner.List()
}

func NewCachedFacingRecordStore(inner FacingRecordStore, ttl int, clockValue clock.Clock) FacingRecordStore {
	return &CachedFacingRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingRecordQuery selects facing records. Empty fields match all.
type FacingRecordQuery struct {
	Label        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *FacingRecordQuery) Matches(item *FacingRecord) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.UnitPrice < f.MinUnitPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingRecordQuery) Apply(items []*FacingRecord) []*FacingRecord {
	matched := collections.Filter(items, func(candidate *FacingRecord) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingRecords(store FacingRecordStore, query *FacingRecordQuery) []*FacingRecord {
	return query.Apply(store.List())
}

// FacingRecordView how screens and exports show a facing record.
type FacingRecordView struct {
	Code          string
	Label         string
	Notes         string
	Archived      string
	VisibleText   string
	UnitPriceText string
	StatusLabel   string
}

func ToFacingRecordView(item *FacingRecord) *FacingRecordView {
	return &FacingRecordView{
		Code:          item.Code,
		Label:         item.Label,
		Notes:         item.Notes,
		Archived:      fmt.Sprintf("%v", item.Archived),
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFacingRecordViews(items []*FacingRecord) []*FacingRecordView {
	views := []*FacingRecordView{}
	for _, item := range items {
		views = append(views, ToFacingRecordView(item))
	}
	return views
}

func SumFacingRecordView(view *FacingRecordView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// FacingRecordReport totals of facing records by label.
type FacingRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingRecordReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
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

func BuildFacingRecordReport(title string, items []*FacingRecord, clockValue clock.Clock) *FacingRecordReport {
	groups := collections.GroupBy(items, func(entryValue *FacingRecord) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *FacingRecord) float64 { return entryValue.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingRecordManager moves facing records through their life cycle and keeps a journal of what it did.
type FacingRecordManager struct {
	Store     FacingRecordStore
	Validator *FacingRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FacingRecordManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingRecordManager) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing record %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingRecordStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FacingRecordManager) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing record %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingRecordStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FacingRecordManager) ReviewStale(cutoff int) int {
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

func NewFacingRecordManager(store FacingRecordStore, clockValue clock.Clock) *FacingRecordManager {
	return &FacingRecordManager{
		Store:     store,
		Validator: DefaultFacingRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeFacingRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyFacingRecord names the band a facing record score falls in.
func ClassifyFacingRecord(score float64) string {
	if score < 63.3 {
		return "critical"
	}
	if score < 73.7 {
		return "low"
	}
	if score < 83.3 {
		return "minimal"
	}
	if score < 91.3 {
		return "watch"
	}
	return "ok"
}

// ProbeFacingRecord runs the default retry policy against a probe that succeeds late.
func ProbeFacingRecord() int {
	policy := retry.DefaultPolicy("facing-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
