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

// DelistingGroupStatus where a delisting group is in its life cycle.
type DelistingGroupStatus string

const (
	DelistingGroupStatusProposed  DelistingGroupStatus = "proposed"
	DelistingGroupStatusApproved  DelistingGroupStatus = "approved"
	DelistingGroupStatusRejected  DelistingGroupStatus = "rejected"
	DelistingGroupStatusWithdrawn DelistingGroupStatus = "withdrawn"
)

// DelistingGroup is a delisting group as the delisting team keeps it.
type DelistingGroup struct {
	Code      string
	Name      string
	UnitPrice float64
	Attempts  int
	Tags      []string
	StoreID   string
	Sequence  int
	Margin    float64
	Locale    string
	Unit      string
	Status    DelistingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingGroup) IsTerminal() bool {
	switch d.Status {
	case DelistingGroupStatusWithdrawn:
		return true
	}
	return false
}

func (d *DelistingGroup) CanMoveTo(next DelistingGroupStatus) bool {
	switch d.Status {
	case DelistingGroupStatusProposed:
		return next == DelistingGroupStatusRejected
	case DelistingGroupStatusApproved:
		return next == DelistingGroupStatusRejected || next == DelistingGroupStatusWithdrawn
	case DelistingGroupStatusRejected:
		switch next {
		case DelistingGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingGroup) MoveTo(next DelistingGroupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting group %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingGroup) Label() string {
	return fmt.Sprintf("%v %v", "delisting group", d.Code)
}

func (d *DelistingGroup) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DelistingGroup) NetLoad() float64 {
	return math.Round((float64(d.Attempts)-float64(d.Sequence))*100) / 100
}

func (d *DelistingGroup) Copy() *DelistingGroup {
	return &DelistingGroup{
		Code:      d.Code,
		Name:      d.Name,
		UnitPrice: d.UnitPrice,
		Attempts:  d.Attempts,
		Tags:      d.Tags,
		StoreID:   d.StoreID,
		Sequence:  d.Sequence,
		Margin:    d.Margin,
		Locale:    d.Locale,
		Unit:      d.Unit,
		Status:    d.Status,
	}
}

func (d *DelistingGroup) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDelistingGroup starts a delisting group in status proposed.
func NewDelistingGroup(code string, name string) *DelistingGroup {
	return &DelistingGroup{
		Code:      code,
		Name:      name,
		UnitPrice: 0.0,
		Attempts:  0,
		Tags:      []string{},
		StoreID:   "",
		Sequence:  0,
		Margin:    0.0,
		Locale:    "",
		Unit:      "",
		Status:    DelistingGroupStatusProposed,
	}
}

// DelistingGroupRule is a rule a delisting group must pass. Check returns its problems, or none.
type DelistingGroupRule interface {
	Check(item *DelistingGroup) []string
}

type DelistingGroupAllowedStoreIDRule struct {
	Allowed []string
}

var _ DelistingGroupRule = (*DelistingGroupAllowedStoreIDRule)(nil)

func (d *DelistingGroupAllowedStoreIDRule) Check(item *DelistingGroup) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is above maximum", item.StoreID)}
	}
	return []string{}
}

type DelistingGroupRequiredLocaleRule struct {
	Message string
}

var _ DelistingGroupRule = (*DelistingGroupRequiredLocaleRule)(nil)

func (d *DelistingGroupRequiredLocaleRule) Check(item *DelistingGroup) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingGroupCodeLengthRule struct {
	MaxLength int
}

var _ DelistingGroupRule = (*DelistingGroupCodeLengthRule)(nil)

func (d *DelistingGroupCodeLengthRule) Check(item *DelistingGroup) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingGroupRequiredCodeRule struct {
	Message string
}

var _ DelistingGroupRule = (*DelistingGroupRequiredCodeRule)(nil)

func (d *DelistingGroupRequiredCodeRule) Check(item *DelistingGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingGroupValidator runs every rule of a delisting group.
type DelistingGroupValidator struct {
	Rules []DelistingGroupRule
}

func (d *DelistingGroupValidator) Validate(item *DelistingGroup) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingGroupValidator) RequireValid(item *DelistingGroup) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingGroupValidator) ValidateAll(items []*DelistingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingGroupValidator() *DelistingGroupValidator {
	return &DelistingGroupValidator{
		Rules: []DelistingGroupRule{
			&DelistingGroupAllowedStoreIDRule{Allowed: []string{"lenient", "rolling", "global"}},
			&DelistingGroupRequiredLocaleRule{Message: "delisting group needs an entry"},
			&DelistingGroupCodeLengthRule{MaxLength: 3600},
			&DelistingGroupRequiredCodeRule{Message: "delisting group needs a value"},
		},
	}
}

// DelistingGroupStore keeps delisting groups by code.
type DelistingGroupStore interface {
	Find(code string) (*DelistingGroup, bool)
	Save(item *DelistingGroup)
	Remove(code string) bool
	List() []*DelistingGroup
}

// MemoryDelistingGroupStore keeps records in memory, in the order they were first saved.
type MemoryDelistingGroupStore struct {
	Items map[string]*DelistingGroup
	Order []string
}

var _ DelistingGroupStore = (*MemoryDelistingGroupStore)(nil)

func (m *MemoryDelistingGroupStore) Find(code string) (*DelistingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingGroupStore) Save(item *DelistingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingGroupStore) Remove(code string) bool {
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

func (m *MemoryDelistingGroupStore) List() []*DelistingGroup {
	out := []*DelistingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingGroupStore() DelistingGroupStore {
	return &MemoryDelistingGroupStore{Items: map[string]*DelistingGroup{}, Order: []string{}}
}

// CachedDelistingGroupStore serves reads from a short-lived cache in front of another store.
type CachedDelistingGroupStore struct {
	Inner  DelistingGroupStore
	Cache  *cache.TTLCache[*DelistingGroup]
	Hits   int
	Misses int
}

var _ DelistingGroupStore = (*CachedDelistingGroupStore)(nil)

func (c *CachedDelistingGroupStore) Find(code string) (*DelistingGroup, bool) {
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

func (c *CachedDelistingGroupStore) Save(item *DelistingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingGroupStore) List() []*DelistingGroup {
	return c.Inner.List()
}

func NewCachedDelistingGroupStore(inner DelistingGroupStore, ttl int, clockValue clock.Clock) DelistingGroupStore {
	return &CachedDelistingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingGroupQuery selects delisting groups. Empty fields match all.
type DelistingGroupQuery struct {
	Locale      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (d *DelistingGroupQuery) Matches(item *DelistingGroup) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.Sequence < d.MinSequence {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingGroupQuery) Apply(items []*DelistingGroup) []*DelistingGroup {
	matched := collections.Filter(items, func(candidate *DelistingGroup) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingGroups(store DelistingGroupStore, query *DelistingGroupQuery) []*DelistingGroup {
	return query.Apply(store.List())
}

// DelistingGroupView how screens and exports show a delisting group.
type DelistingGroupView struct {
	CodeText     string
	Name         string
	UnitPrice    string
	Attempts     string
	StoreIDText  string
	SequenceText string
	Margin       string
	Locale       string
	Unit         string
	StatusLabel  string
}

func ToDelistingGroupView(item *DelistingGroup) *DelistingGroupView {
	return &DelistingGroupView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 80),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		StoreIDText:  item.StoreID,
		SequenceText: strconv.Itoa(item.Sequence),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Locale:       item.Locale,
		Unit:         item.Unit,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingGroupViews(items []*DelistingGroup) []*DelistingGroupView {
	views := []*DelistingGroupView{}
	for _, item := range items {
		views = append(views, ToDelistingGroupView(item))
	}
	return views
}

func SumDelistingGroupView(view *DelistingGroupView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedUnitPrice + float64(parsedAttempts) + float64(parsedSequence), nil
}

// DelistingGroupReport totals of delisting groups by locale.
type DelistingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingGroupReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDelistingGroupReport(title string, items []*DelistingGroup, clockValue clock.Clock) *DelistingGroupReport {
	groups := collections.GroupBy(items, func(entry *DelistingGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingGroup) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingGroupDesk moves delisting groups through their life cycle and keeps a journal of what it did.
type DelistingGroupDesk struct {
	Store     DelistingGroupStore
	Validator *DelistingGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DelistingGroupDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingGroupDesk) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting group %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingGroupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DelistingGroupDesk) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting group %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingGroupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DelistingGroupDesk) Sweep(cutoff int) int {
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

func NewDelistingGroupDesk(store DelistingGroupStore, clockValue clock.Clock) *DelistingGroupDesk {
	return &DelistingGroupDesk{
		Store:     store,
		Validator: DefaultDelistingGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DelistingGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// DelistingGroupBudgetFit counts how many amounts fit in a budget of 40160.0, in order.
func DelistingGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40160.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
