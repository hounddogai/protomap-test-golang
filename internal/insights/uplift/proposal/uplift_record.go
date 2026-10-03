package proposal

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

// UpliftRecordStatus where a uplift record is in its life cycle.
type UpliftRecordStatus string

const (
	UpliftRecordStatusDraft     UpliftRecordStatus = "draft"
	UpliftRecordStatusPending   UpliftRecordStatus = "pending"
	UpliftRecordStatusActive    UpliftRecordStatus = "active"
	UpliftRecordStatusSuspended UpliftRecordStatus = "suspended"
	UpliftRecordStatusClosed    UpliftRecordStatus = "closed"
)

// UpliftRecord is a uplift record. Its code is unique within a tenant.
type UpliftRecord struct {
	Code            string
	Name            string
	Category        string
	Source          string
	Version         int
	Active          bool
	Weight          float64
	VendorID        string
	DurationMinutes int
	Status          UpliftRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftRecord) IsTerminal() bool {
	switch u.Status {
	case UpliftRecordStatusClosed:
		return true
	}
	return false
}

func (u *UpliftRecord) CanMoveTo(next UpliftRecordStatus) bool {
	switch u.Status {
	case UpliftRecordStatusDraft:
		return next == UpliftRecordStatusPending || next == UpliftRecordStatusSuspended
	case UpliftRecordStatusPending:
		switch next {
		case UpliftRecordStatusActive:
			return true
		}
		return false
	case UpliftRecordStatusActive:
		return next == UpliftRecordStatusSuspended || next == UpliftRecordStatusClosed
	case UpliftRecordStatusSuspended:
		switch next {
		case UpliftRecordStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftRecord) MoveTo(next UpliftRecordStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift record %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.Version += 1
	return nil
}

func (u *UpliftRecord) Label() string {
	return fmt.Sprintf("%v: %v", u.Code, u.Name)
}

func (u *UpliftRecord) WeightedTotal() float64 {
	return math.Round((float64(u.DurationMinutes)+u.Weight)*100) / 100
}

func (u *UpliftRecord) Copy() *UpliftRecord {
	return &UpliftRecord{
		Code:            u.Code,
		Name:            u.Name,
		Category:        u.Category,
		Source:          u.Source,
		Version:         u.Version,
		Active:          u.Active,
		Weight:          u.Weight,
		VendorID:        u.VendorID,
		DurationMinutes: u.DurationMinutes,
		Status:          u.Status,
	}
}

func (u *UpliftRecord) GroupKey() string {
	return text.Normalize(u.Category)
}

// NewUpliftRecord starts a uplift record in status draft.
func NewUpliftRecord(code string, name string) *UpliftRecord {
	return &UpliftRecord{
		Code:            code,
		Name:            name,
		Category:        "",
		Source:          "",
		Version:         0,
		Active:          false,
		Weight:          0.0,
		VendorID:        "",
		DurationMinutes: 0,
		Status:          UpliftRecordStatusDraft,
	}
}

// UpliftRecordRule is a rule a uplift record must pass. Check returns its problems, or none.
type UpliftRecordRule interface {
	Check(item *UpliftRecord) []string
}

type UpliftRecordCodePrefixRule struct {
	Prefix string
}

var _ UpliftRecordRule = (*UpliftRecordCodePrefixRule)(nil)

func (u *UpliftRecordCodePrefixRule) Check(item *UpliftRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftRecordRequiredNameRule struct {
	Message string
}

var _ UpliftRecordRule = (*UpliftRecordRequiredNameRule)(nil)

func (u *UpliftRecordRequiredNameRule) Check(item *UpliftRecord) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftRecordRequiredCodeRule struct {
	Message string
}

var _ UpliftRecordRule = (*UpliftRecordRequiredCodeRule)(nil)

func (u *UpliftRecordRequiredCodeRule) Check(item *UpliftRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftRecordNameLengthRule struct {
	MaxLength int
}

var _ UpliftRecordRule = (*UpliftRecordNameLengthRule)(nil)

func (u *UpliftRecordNameLengthRule) Check(item *UpliftRecord) []string {
	size := len(item.Name)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftRecordSourceLengthRule struct {
	MaxLength int
}

var _ UpliftRecordRule = (*UpliftRecordSourceLengthRule)(nil)

func (u *UpliftRecordSourceLengthRule) Check(item *UpliftRecord) []string {
	size := len(item.Source)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftRecordValidator runs every rule of a uplift record.
type UpliftRecordValidator struct {
	Rules []UpliftRecordRule
}

func (u *UpliftRecordValidator) Validate(item *UpliftRecord) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftRecordValidator) RequireValid(item *UpliftRecord) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftRecordValidator) ValidateAll(items []*UpliftRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftRecordValidator() *UpliftRecordValidator {
	return &UpliftRecordValidator{
		Rules: []UpliftRecordRule{
			&UpliftRecordCodePrefixRule{Prefix: "REF"},
			&UpliftRecordRequiredNameRule{Message: "uplift record needs a value"},
			&UpliftRecordRequiredCodeRule{Message: "uplift record needs an entry"},
			&UpliftRecordNameLengthRule{MaxLength: 255},
			&UpliftRecordSourceLengthRule{MaxLength: 64},
		},
	}
}

// UpliftRecordStore keeps uplift records by code.
type UpliftRecordStore interface {
	Find(code string) (*UpliftRecord, bool)
	Save(item *UpliftRecord)
	Remove(code string) bool
	List() []*UpliftRecord
}

// MemoryUpliftRecordStore keeps records in memory, in the order they were first saved.
type MemoryUpliftRecordStore struct {
	Items map[string]*UpliftRecord
	Order []string
}

var _ UpliftRecordStore = (*MemoryUpliftRecordStore)(nil)

func (m *MemoryUpliftRecordStore) Find(code string) (*UpliftRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftRecordStore) Save(item *UpliftRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftRecordStore) Remove(code string) bool {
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

func (m *MemoryUpliftRecordStore) List() []*UpliftRecord {
	out := []*UpliftRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftRecordStore() UpliftRecordStore {
	return &MemoryUpliftRecordStore{Items: map[string]*UpliftRecord{}, Order: []string{}}
}

// CachedUpliftRecordStore serves reads from a short-lived cache in front of another store.
type CachedUpliftRecordStore struct {
	Inner  UpliftRecordStore
	Cache  *cache.TTLCache[*UpliftRecord]
	Hits   int
	Misses int
}

var _ UpliftRecordStore = (*CachedUpliftRecordStore)(nil)

func (c *CachedUpliftRecordStore) Find(code string) (*UpliftRecord, bool) {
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

func (c *CachedUpliftRecordStore) Save(item *UpliftRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftRecordStore) List() []*UpliftRecord {
	return c.Inner.List()
}

func NewCachedUpliftRecordStore(inner UpliftRecordStore, ttl int, clockValue clock.Clock) UpliftRecordStore {
	return &CachedUpliftRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftRecordQuery selects uplift records. Empty fields match all.
type UpliftRecordQuery struct {
	Category   string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (u *UpliftRecordQuery) Matches(item *UpliftRecord) bool {
	if u.Category != "" && text.Normalize(item.Category) != text.Normalize(u.Category) {
		return false
	}
	if item.Version < u.MinVersion {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftRecordQuery) Apply(items []*UpliftRecord) []*UpliftRecord {
	matched := collections.Filter(items, func(candidate *UpliftRecord) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftRecords(store UpliftRecordStore, query *UpliftRecordQuery) []*UpliftRecord {
	return query.Apply(store.List())
}

// UpliftRecordFactor is one step of the uplift record calculation.
type UpliftRecordFactor interface {
	Describe() string
	Adjust(item *UpliftRecord, value float64) float64
}

type FlaggedUpliftRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftRecordFactor = (*FlaggedUpliftRecordAdjuster)(nil)

func (f *FlaggedUpliftRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftRecordAdjuster) Adjust(item *UpliftRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapUpliftRecordAdjuster struct {
	Cap float64
}

var _ UpliftRecordFactor = (*CapUpliftRecordAdjuster)(nil)

func (c *CapUpliftRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftRecordAdjuster) Adjust(item *UpliftRecord, value float64) float64 {
	return min(value, c.Cap)
}

type CategoryUpliftRecordAdjuster struct {
	Factors map[string]float64
}

var _ UpliftRecordFactor = (*CategoryUpliftRecordAdjuster)(nil)

func (c *CategoryUpliftRecordAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryUpliftRecordAdjuster) Adjust(item *UpliftRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredUpliftRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftRecordFactor = (*TieredUpliftRecordAdjuster)(nil)

func (tura *TieredUpliftRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tura.Bounds))
}

func (tura *TieredUpliftRecordAdjuster) Adjust(item *UpliftRecord, value float64) float64 {
	for index := range len(tura.Bounds) {
		if value <= tura.Bounds[index] && index < len(tura.Rates) {
			return value * tura.Rates[index]
		}
	}
	return value
}

// UpliftRecordEngine runs the uplift record steps in order and keeps a trace of each.
type UpliftRecordEngine struct {
	Steps   []UpliftRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftRecordEngine) Price(item *UpliftRecord) float64 {
	current := item.WeightedTotal()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftRecordEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftRecordEngine) EvaluateAll(items []*UpliftRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Price(item)
	}
	return results
}

func DefaultUpliftRecordEngine(flagsValue *flags.Registry) *UpliftRecordEngine {
	return &UpliftRecordEngine{
		Steps: []UpliftRecordFactor{
			&FlaggedUpliftRecordAdjuster{Flags: flagsValue, Flag: "uplift-record-primary", Percent: 9.2},
			&CapUpliftRecordAdjuster{Cap: 29379.0},
			&CategoryUpliftRecordAdjuster{Factors: map[string]float64{"retail": 0.75}},
			&TieredUpliftRecordAdjuster{Bounds: []float64{4551.0, 7170.0}, Rates: []float64{0.97, 0.9}},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 67775.6,
	}
}

// UpliftRecordView how screens and exports show a uplift record.
type UpliftRecordView struct {
	Code            string
	Name            string
	CategoryText    string
	SourceText      string
	Version         string
	Active          string
	Weight          string
	VendorID        string
	DurationMinutes string
	StatusLabel     string
}

func ToUpliftRecordView(item *UpliftRecord) *UpliftRecordView {
	return &UpliftRecordView{
		Code:            item.Code,
		Name:            item.Name,
		CategoryText:    item.Category,
		SourceText:      text.Truncate(item.Source, 40),
		Version:         strconv.Itoa(item.Version),
		Active:          fmt.Sprintf("%v", item.Active),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		VendorID:        item.VendorID,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftRecordViews(items []*UpliftRecord) []*UpliftRecordView {
	views := []*UpliftRecordView{}
	for _, item := range items {
		views = append(views, ToUpliftRecordView(item))
	}
	return views
}

func SumUpliftRecordView(view *UpliftRecordView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedVersion) + parsedWeight + float64(parsedDurationMinutes), nil
}

// UpliftRecordReport totals of uplift records by category.
type UpliftRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftRecordReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftRecordReport(title string, items []*UpliftRecord, clockValue clock.Clock) *UpliftRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &UpliftRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftRecordManager moves uplift records through their life cycle and keeps a journal of what it did.
type UpliftRecordManager struct {
	Store     UpliftRecordStore
	Validator *UpliftRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftRecordEngine
}

func (u *UpliftRecordManager) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftRecordManager) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift record %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftRecordStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (u *UpliftRecordManager) Finish(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift record %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftRecordStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (u *UpliftRecordManager) Estimate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift record %v not found", code)
	}
	result := u.Engine.Price(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftRecordManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftRecordManager(store UpliftRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftRecordManager {
	return &UpliftRecordManager{
		Store:     store,
		Validator: DefaultUpliftRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftRecordEngine(flagsValue),
	}
}

func MergeUpliftRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeUpliftRecordCode puts a uplift record code in its canonical UR- form.
func NormalizeUpliftRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UR-") {
		return clean
	}
	return fmt.Sprintf("UR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeUpliftRecord runs the default retry policy against a probe that succeeds late.
func ProbeUpliftRecord() int {
	policy := retry.DefaultPolicy("uplift-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
