package schedule

import (
	"fmt"
	"maps"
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

// CappedElasticityEntryStatus where a capped elasticity entry is in its life cycle.
type CappedElasticityEntryStatus string

const (
	CappedElasticityEntryStatusProposed  CappedElasticityEntryStatus = "proposed"
	CappedElasticityEntryStatusApproved  CappedElasticityEntryStatus = "approved"
	CappedElasticityEntryStatusRejected  CappedElasticityEntryStatus = "rejected"
	CappedElasticityEntryStatusWithdrawn CappedElasticityEntryStatus = "withdrawn"
)

// CappedElasticityEntry is a capped elasticity entry as the elasticity team keeps it.
type CappedElasticityEntry struct {
	Code     string
	Name     string
	Segment  string
	Phone    string
	Timezone string
	Quantity int
	Status   CappedElasticityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedElasticityEntry) IsTerminal() bool {
	switch c.Status {
	case CappedElasticityEntryStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedElasticityEntry) CanMoveTo(next CappedElasticityEntryStatus) bool {
	switch c.Status {
	case CappedElasticityEntryStatusProposed:
		switch next {
		case CappedElasticityEntryStatusRejected:
			return true
		}
		return false
	case CappedElasticityEntryStatusApproved:
		switch next {
		case CappedElasticityEntryStatusRejected, CappedElasticityEntryStatusWithdrawn:
			return true
		}
		return false
	case CappedElasticityEntryStatusRejected:
		return next == CappedElasticityEntryStatusWithdrawn
	}
	return false
}

func (c *CappedElasticityEntry) MoveTo(next CappedElasticityEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped elasticity entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedElasticityEntry) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CappedElasticityEntry) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *CappedElasticityEntry) Copy() *CappedElasticityEntry {
	return &CappedElasticityEntry{
		Code:     c.Code,
		Name:     c.Name,
		Segment:  c.Segment,
		Phone:    c.Phone,
		Timezone: c.Timezone,
		Quantity: c.Quantity,
		Status:   c.Status,
	}
}

func (c *CappedElasticityEntry) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCappedElasticityEntry starts a capped elasticity entry in status proposed.
func NewCappedElasticityEntry(code string, name string) *CappedElasticityEntry {
	return &CappedElasticityEntry{
		Code:     code,
		Name:     name,
		Segment:  "",
		Phone:    "",
		Timezone: "",
		Quantity: 0,
		Status:   CappedElasticityEntryStatusProposed,
	}
}

// CappedElasticityEntryRule is a rule a capped elasticity entry must pass. Check returns its problems, or
// none.
type CappedElasticityEntryRule interface {
	Check(item *CappedElasticityEntry) []string
}

type CappedElasticityEntryRequiredPhoneRule struct {
	Message string
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntryRequiredPhoneRule)(nil)

func (c *CappedElasticityEntryRequiredPhoneRule) Check(item *CappedElasticityEntry) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedElasticityEntryRequiredCodeRule struct {
	Message string
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntryRequiredCodeRule)(nil)

func (c *CappedElasticityEntryRequiredCodeRule) Check(item *CappedElasticityEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedElasticityEntryQuantityRangeRule struct {
	Min int
	Max int
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntryQuantityRangeRule)(nil)

func (c *CappedElasticityEntryQuantityRangeRule) Check(item *CappedElasticityEntry) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedElasticityEntrySegmentLengthRule struct {
	MaxLength int
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntrySegmentLengthRule)(nil)

func (c *CappedElasticityEntrySegmentLengthRule) Check(item *CappedElasticityEntry) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedElasticityEntryCodeLengthRule struct {
	MaxLength int
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntryCodeLengthRule)(nil)

func (c *CappedElasticityEntryCodeLengthRule) Check(item *CappedElasticityEntry) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedElasticityEntryPhoneLengthRule struct {
	MaxLength int
}

var _ CappedElasticityEntryRule = (*CappedElasticityEntryPhoneLengthRule)(nil)

func (c *CappedElasticityEntryPhoneLengthRule) Check(item *CappedElasticityEntry) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedElasticityEntryValidator runs every rule of a capped elasticity entry.
type CappedElasticityEntryValidator struct {
	Rules []CappedElasticityEntryRule
}

func (c *CappedElasticityEntryValidator) Validate(item *CappedElasticityEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedElasticityEntryValidator) RequireValid(item *CappedElasticityEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedElasticityEntryValidator) ValidateAll(items []*CappedElasticityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedElasticityEntryValidator() *CappedElasticityEntryValidator {
	return &CappedElasticityEntryValidator{
		Rules: []CappedElasticityEntryRule{
			&CappedElasticityEntryRequiredPhoneRule{Message: "capped elasticity entry needs an entry"},
			&CappedElasticityEntryRequiredCodeRule{Message: "capped elasticity entry needs a value"},
			&CappedElasticityEntryQuantityRangeRule{Min: 16, Max: 120},
			&CappedElasticityEntrySegmentLengthRule{MaxLength: 16},
			&CappedElasticityEntryCodeLengthRule{MaxLength: 1000},
			&CappedElasticityEntryPhoneLengthRule{MaxLength: 16},
		},
	}
}

// CappedElasticityEntryStore keeps capped elasticity entries by code.
type CappedElasticityEntryStore interface {
	Find(code string) (*CappedElasticityEntry, bool)
	Save(item *CappedElasticityEntry)
	Remove(code string) bool
	List() []*CappedElasticityEntry
}

// MemoryCappedElasticityEntryStore keeps records in memory, in the order they were first saved.
type MemoryCappedElasticityEntryStore struct {
	Items map[string]*CappedElasticityEntry
	Order []string
}

var _ CappedElasticityEntryStore = (*MemoryCappedElasticityEntryStore)(nil)

func (m *MemoryCappedElasticityEntryStore) Find(code string) (*CappedElasticityEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedElasticityEntryStore) Save(item *CappedElasticityEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedElasticityEntryStore) Remove(code string) bool {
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

func (m *MemoryCappedElasticityEntryStore) List() []*CappedElasticityEntry {
	out := []*CappedElasticityEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedElasticityEntryStore() CappedElasticityEntryStore {
	return &MemoryCappedElasticityEntryStore{Items: map[string]*CappedElasticityEntry{}, Order: []string{}}
}

// CachedCappedElasticityEntryStore serves reads from a short-lived cache in front of another store.
type CachedCappedElasticityEntryStore struct {
	Inner  CappedElasticityEntryStore
	Cache  *cache.TTLCache[*CappedElasticityEntry]
	Hits   int
	Misses int
}

var _ CappedElasticityEntryStore = (*CachedCappedElasticityEntryStore)(nil)

func (c *CachedCappedElasticityEntryStore) Find(code string) (*CappedElasticityEntry, bool) {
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

func (c *CachedCappedElasticityEntryStore) Save(item *CappedElasticityEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedElasticityEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedElasticityEntryStore) List() []*CappedElasticityEntry {
	return c.Inner.List()
}

func NewCachedCappedElasticityEntryStore(inner CappedElasticityEntryStore, ttl int, clockValue clock.Clock) CappedElasticityEntryStore {
	return &CachedCappedElasticityEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedElasticityEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedElasticityEntryQuery selects capped elasticity entries. Empty fields match all.
type CappedElasticityEntryQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CappedElasticityEntryQuery) Matches(item *CappedElasticityEntry) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedElasticityEntryQuery) Apply(items []*CappedElasticityEntry) []*CappedElasticityEntry {
	matched := collections.Filter(items, func(candidate *CappedElasticityEntry) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedElasticityEntries(store CappedElasticityEntryStore, query *CappedElasticityEntryQuery) []*CappedElasticityEntry {
	return query.Apply(store.List())
}

// CappedElasticityEntryView how screens and exports show a capped elasticity entry.
type CappedElasticityEntryView struct {
	Code        string
	Name        string
	Segment     string
	PhoneText   string
	Timezone    string
	Quantity    string
	StatusLabel string
}

func ToCappedElasticityEntryView(item *CappedElasticityEntry) *CappedElasticityEntryView {
	return &CappedElasticityEntryView{
		Code:        text.Truncate(item.Code, 120),
		Name:        item.Name,
		Segment:     item.Segment,
		PhoneText:   text.Truncate(item.Phone, 40),
		Timezone:    item.Timezone,
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedElasticityEntryViews(items []*CappedElasticityEntry) []*CappedElasticityEntryView {
	views := []*CappedElasticityEntryView{}
	for _, item := range items {
		views = append(views, ToCappedElasticityEntryView(item))
	}
	return views
}

func SumCappedElasticityEntryView(view *CappedElasticityEntryView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// CappedElasticityEntryReport totals of capped elasticity entries by segment.
type CappedElasticityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedElasticityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedElasticityEntryReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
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

func BuildCappedElasticityEntryReport(title string, items []*CappedElasticityEntry, clockValue clock.Clock) *CappedElasticityEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CappedElasticityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedElasticityEntryService moves capped elasticity entries through their life cycle and keeps a journal
// of what it did.
type CappedElasticityEntryService struct {
	Store     CappedElasticityEntryStore
	Validator *CappedElasticityEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedElasticityEntryService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedElasticityEntryService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped elasticity entry %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedElasticityEntryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedElasticityEntryService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped elasticity entry %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedElasticityEntryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedElasticityEntryService) Audit(cutoff int) int {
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

func NewCappedElasticityEntryService(store CappedElasticityEntryStore, clockValue clock.Clock) *CappedElasticityEntryService {
	return &CappedElasticityEntryService{
		Store:     store,
		Validator: DefaultCappedElasticityEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCappedElasticityEntryCode puts a capped elasticity entry code in its canonical CEE- form.
func NormalizeCappedElasticityEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CEE-") {
		return clean
	}
	return fmt.Sprintf("CEE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CappedElasticityEntryBudgetFit counts how many amounts fit in a budget of 91344.0, in order.
func CappedElasticityEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91344.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCappedElasticityEntry names the band a capped elasticity entry score falls in.
func ClassifyCappedElasticityEntry(score float64) string {
	if score < 48.0 {
		return "critical"
	}
	if score < 98.7 {
		return "high"
	}
	return "minimal"
}

func CappedElasticityEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
