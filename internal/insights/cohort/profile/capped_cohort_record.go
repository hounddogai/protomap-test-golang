package profile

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

// CappedCohortRecordStatus where a capped cohort record is in its life cycle.
type CappedCohortRecordStatus string

const (
	CappedCohortRecordStatusProposed  CappedCohortRecordStatus = "proposed"
	CappedCohortRecordStatusApproved  CappedCohortRecordStatus = "approved"
	CappedCohortRecordStatusRejected  CappedCohortRecordStatus = "rejected"
	CappedCohortRecordStatusWithdrawn CappedCohortRecordStatus = "withdrawn"
)

// CappedCohortRecord is a capped cohort record. Its code is unique within a tenant.
type CappedCohortRecord struct {
	Code       string
	Name       string
	Title      string
	Label      string
	FloorValue float64
	Minimum    float64
	UnitPrice  float64
	Channel    string
	Locale     string
	Status     CappedCohortRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCohortRecord) IsTerminal() bool {
	switch c.Status {
	case CappedCohortRecordStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedCohortRecord) CanMoveTo(next CappedCohortRecordStatus) bool {
	switch c.Status {
	case CappedCohortRecordStatusProposed:
		switch next {
		case CappedCohortRecordStatusApproved, CappedCohortRecordStatusWithdrawn:
			return true
		}
		return false
	case CappedCohortRecordStatusApproved:
		switch next {
		case CappedCohortRecordStatusRejected:
			return true
		}
		return false
	case CappedCohortRecordStatusRejected:
		return next == CappedCohortRecordStatusWithdrawn
	}
	return false
}

func (c *CappedCohortRecord) MoveTo(next CappedCohortRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped cohort record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedCohortRecord) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CappedCohortRecord) WeightedVolume() float64 {
	return math.Round((c.UnitPrice+c.Minimum)*100) / 100
}

func (c *CappedCohortRecord) Copy() *CappedCohortRecord {
	return &CappedCohortRecord{
		Code:       c.Code,
		Name:       c.Name,
		Title:      c.Title,
		Label:      c.Label,
		FloorValue: c.FloorValue,
		Minimum:    c.Minimum,
		UnitPrice:  c.UnitPrice,
		Channel:    c.Channel,
		Locale:     c.Locale,
		Status:     c.Status,
	}
}

func (c *CappedCohortRecord) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCappedCohortRecord starts a capped cohort record in status proposed.
func NewCappedCohortRecord(code string, name string) *CappedCohortRecord {
	return &CappedCohortRecord{
		Code:       code,
		Name:       name,
		Title:      "",
		Label:      "",
		FloorValue: 0.0,
		Minimum:    0.0,
		UnitPrice:  0.0,
		Channel:    "",
		Locale:     "",
		Status:     CappedCohortRecordStatusProposed,
	}
}

// CappedCohortRecordRule is a rule a capped cohort record must pass. Check returns its problems, or none.
type CappedCohortRecordRule interface {
	Check(item *CappedCohortRecord) []string
}

type CappedCohortRecordCodePrefixRule struct {
	Prefix string
}

var _ CappedCohortRecordRule = (*CappedCohortRecordCodePrefixRule)(nil)

func (c *CappedCohortRecordCodePrefixRule) Check(item *CappedCohortRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedCohortRecordFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CappedCohortRecordRule = (*CappedCohortRecordFloorValueRangeRule)(nil)

func (c *CappedCohortRecordFloorValueRangeRule) Check(item *CappedCohortRecord) []string {
	value := item.FloorValue
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, c.Max))
	}
	return problems
}

type CappedCohortRecordRequiredCodeRule struct {
	Message string
}

var _ CappedCohortRecordRule = (*CappedCohortRecordRequiredCodeRule)(nil)

func (c *CappedCohortRecordRequiredCodeRule) Check(item *CappedCohortRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCohortRecordLabelLengthRule struct {
	MaxLength int
}

var _ CappedCohortRecordRule = (*CappedCohortRecordLabelLengthRule)(nil)

func (c *CappedCohortRecordLabelLengthRule) Check(item *CappedCohortRecord) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedCohortRecordValidator runs every rule of a capped cohort record.
type CappedCohortRecordValidator struct {
	Rules []CappedCohortRecordRule
}

func (c *CappedCohortRecordValidator) Validate(item *CappedCohortRecord) []string {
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

func (c *CappedCohortRecordValidator) RequireValid(item *CappedCohortRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCohortRecordValidator) ValidateAll(items []*CappedCohortRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCohortRecordValidator() *CappedCohortRecordValidator {
	return &CappedCohortRecordValidator{
		Rules: []CappedCohortRecordRule{
			&CappedCohortRecordCodePrefixRule{Prefix: "OPS"},
			&CappedCohortRecordFloorValueRangeRule{Min: 3.9, Max: 4517.7},
			&CappedCohortRecordRequiredCodeRule{Message: "capped cohort record needs this field"},
			&CappedCohortRecordLabelLengthRule{MaxLength: 64},
		},
	}
}

// CappedCohortRecordStore keeps capped cohort records by code.
type CappedCohortRecordStore interface {
	Find(code string) (*CappedCohortRecord, bool)
	Save(item *CappedCohortRecord)
	Remove(code string) bool
	List() []*CappedCohortRecord
}

// MemoryCappedCohortRecordStore keeps records in memory, in the order they were first saved.
type MemoryCappedCohortRecordStore struct {
	Items map[string]*CappedCohortRecord
	Order []string
}

var _ CappedCohortRecordStore = (*MemoryCappedCohortRecordStore)(nil)

func (m *MemoryCappedCohortRecordStore) Find(code string) (*CappedCohortRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedCohortRecordStore) Save(item *CappedCohortRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedCohortRecordStore) Remove(code string) bool {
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

func (m *MemoryCappedCohortRecordStore) List() []*CappedCohortRecord {
	out := []*CappedCohortRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedCohortRecordStore() CappedCohortRecordStore {
	return &MemoryCappedCohortRecordStore{Items: map[string]*CappedCohortRecord{}, Order: []string{}}
}

// CachedCappedCohortRecordStore serves reads from a short-lived cache in front of another store.
type CachedCappedCohortRecordStore struct {
	Inner  CappedCohortRecordStore
	Cache  *cache.TTLCache[*CappedCohortRecord]
	Hits   int
	Misses int
}

var _ CappedCohortRecordStore = (*CachedCappedCohortRecordStore)(nil)

func (c *CachedCappedCohortRecordStore) Find(code string) (*CappedCohortRecord, bool) {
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

func (c *CachedCappedCohortRecordStore) Save(item *CappedCohortRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedCohortRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedCohortRecordStore) List() []*CappedCohortRecord {
	return c.Inner.List()
}

func NewCachedCappedCohortRecordStore(inner CappedCohortRecordStore, ttl int, clockValue clock.Clock) CappedCohortRecordStore {
	return &CachedCappedCohortRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedCohortRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedCohortRecordQuery selects capped cohort records. Empty fields match all.
type CappedCohortRecordQuery struct {
	Channel    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CappedCohortRecordQuery) Matches(item *CappedCohortRecord) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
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

func (c *CappedCohortRecordQuery) Apply(items []*CappedCohortRecord) []*CappedCohortRecord {
	matched := collections.Filter(items, func(candidate *CappedCohortRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedCohortRecords(store CappedCohortRecordStore, query *CappedCohortRecordQuery) []*CappedCohortRecord {
	return query.Apply(store.List())
}

// CappedCohortRecordView how screens and exports show a capped cohort record.
type CappedCohortRecordView struct {
	Code           string
	Name           string
	Title          string
	LabelText      string
	FloorValueText string
	Minimum        string
	UnitPrice      string
	ChannelText    string
	Locale         string
	StatusLabel    string
}

func ToCappedCohortRecordView(item *CappedCohortRecord) *CappedCohortRecordView {
	return &CappedCohortRecordView{
		Code:           text.Truncate(item.Code, 40),
		Name:           item.Name,
		Title:          text.Truncate(item.Title, 40),
		LabelText:      item.Label,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		UnitPrice:      strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ChannelText:    item.Channel,
		Locale:         text.Truncate(item.Locale, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCappedCohortRecordViews(items []*CappedCohortRecord) []*CappedCohortRecordView {
	views := []*CappedCohortRecordView{}
	for _, item := range items {
		views = append(views, ToCappedCohortRecordView(item))
	}
	return views
}

func SumCappedCohortRecordView(view *CappedCohortRecordView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedFloorValue + parsedMinimum + parsedUnitPrice, nil
}

// CappedCohortRecordReport totals of capped cohort records by channel.
type CappedCohortRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedCohortRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedCohortRecordReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildCappedCohortRecordReport(title string, items []*CappedCohortRecord, clockValue clock.Clock) *CappedCohortRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &CappedCohortRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedCohortRecordService moves capped cohort records through their life cycle and keeps a journal of what
// it did.
type CappedCohortRecordService struct {
	Store     CappedCohortRecordStore
	Validator *CappedCohortRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedCohortRecordService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedCohortRecordService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped cohort record %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedCohortRecordStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedCohortRecordService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped cohort record %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedCohortRecordStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedCohortRecordService) ReviewStale(cutoff int) int {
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

func NewCappedCohortRecordService(store CappedCohortRecordStore, clockValue clock.Clock) *CappedCohortRecordService {
	return &CappedCohortRecordService{
		Store:     store,
		Validator: DefaultCappedCohortRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeCappedCohortRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CappedCohortRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
