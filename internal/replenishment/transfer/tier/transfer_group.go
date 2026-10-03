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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferGroupStatus where a transfer group is in its life cycle.
type TransferGroupStatus string

const (
	TransferGroupStatusRequested TransferGroupStatus = "requested"
	TransferGroupStatusGranted   TransferGroupStatus = "granted"
	TransferGroupStatusRevoked   TransferGroupStatus = "revoked"
	TransferGroupStatusExpired   TransferGroupStatus = "expired"
)

// TransferGroup is the record of a transfer group and its current status.
type TransferGroup struct {
	Code       string
	Name       string
	Visible    bool
	Pinned     bool
	FloorValue float64
	OwnerID    string
	Status     TransferGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tg *TransferGroup) IsTerminal() bool {
	switch tg.Status {
	case TransferGroupStatusExpired:
		return true
	}
	return false
}

func (tg *TransferGroup) CanMoveTo(next TransferGroupStatus) bool {
	switch tg.Status {
	case TransferGroupStatusRequested:
		switch next {
		case TransferGroupStatusGranted, TransferGroupStatusExpired:
			return true
		}
		return false
	case TransferGroupStatusGranted:
		return next == TransferGroupStatusExpired
	case TransferGroupStatusRevoked:
		switch next {
		case TransferGroupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tg *TransferGroup) MoveTo(next TransferGroupStatus) error {
	if !tg.CanMoveTo(next) {
		return fmt.Errorf("transfer group %v cannot move from %v to %v", tg.Code, tg.Status, next)
	}
	tg.Status = next
	return nil
}

func (tg *TransferGroup) Label() string {
	return fmt.Sprintf("%v %v", "transfer group", tg.Code)
}

func (tg *TransferGroup) MeasuredValue() float64 {
	return tg.FloorValue
}

func (tg *TransferGroup) Copy() *TransferGroup {
	return &TransferGroup{
		Code:       tg.Code,
		Name:       tg.Name,
		Visible:    tg.Visible,
		Pinned:     tg.Pinned,
		FloorValue: tg.FloorValue,
		OwnerID:    tg.OwnerID,
		Status:     tg.Status,
	}
}

func (tg *TransferGroup) GroupKey() string {
	return text.Normalize(tg.Name)
}

// NewTransferGroup starts a transfer group in status requested.
func NewTransferGroup(code string, name string) *TransferGroup {
	return &TransferGroup{
		Code:       code,
		Name:       name,
		Visible:    false,
		Pinned:     false,
		FloorValue: 0.0,
		OwnerID:    "",
		Status:     TransferGroupStatusRequested,
	}
}

// TransferGroupRule is a rule a transfer group must pass. Check returns its problems, or none.
type TransferGroupRule interface {
	Check(item *TransferGroup) []string
}

type TransferGroupNameLengthRule struct {
	MaxLength int
}

var _ TransferGroupRule = (*TransferGroupNameLengthRule)(nil)

func (tgnlr *TransferGroupNameLengthRule) Check(item *TransferGroup) []string {
	size := len(item.Name)
	if size > tgnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tgnlr.MaxLength)}
	}
	return []string{}
}

type TransferGroupCodeLengthRule struct {
	MaxLength int
}

var _ TransferGroupRule = (*TransferGroupCodeLengthRule)(nil)

func (tgclr *TransferGroupCodeLengthRule) Check(item *TransferGroup) []string {
	size := len(item.Code)
	if size > tgclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tgclr.MaxLength)}
	}
	return []string{}
}

type TransferGroupFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TransferGroupRule = (*TransferGroupFloorValueRangeRule)(nil)

func (tgfvrr *TransferGroupFloorValueRangeRule) Check(item *TransferGroup) []string {
	value := item.FloorValue
	problems := []string{}
	if value < tgfvrr.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, tgfvrr.Min))
	}
	if value > tgfvrr.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, tgfvrr.Max))
	}
	return problems
}

// TransferGroupValidator runs every rule of a transfer group.
type TransferGroupValidator struct {
	Rules []TransferGroupRule
}

func (tgv *TransferGroupValidator) Validate(item *TransferGroup) []string {
	problems := []string{}
	for _, rule := range tgv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tgv *TransferGroupValidator) RequireValid(item *TransferGroup) error {
	problems := tgv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tgv *TransferGroupValidator) ValidateAll(items []*TransferGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tgv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferGroupValidator() *TransferGroupValidator {
	return &TransferGroupValidator{
		Rules: []TransferGroupRule{
			&TransferGroupNameLengthRule{MaxLength: 64},
			&TransferGroupCodeLengthRule{MaxLength: 86400},
			&TransferGroupFloorValueRangeRule{Min: 6.5, Max: 4287.6},
		},
	}
}

// TransferGroupStore keeps transfer groups by code.
type TransferGroupStore interface {
	Find(code string) (*TransferGroup, bool)
	Save(item *TransferGroup)
	Remove(code string) bool
	List() []*TransferGroup
}

// MemoryTransferGroupStore keeps records in memory, in the order they were first saved.
type MemoryTransferGroupStore struct {
	Items map[string]*TransferGroup
	Order []string
}

var _ TransferGroupStore = (*MemoryTransferGroupStore)(nil)

func (m *MemoryTransferGroupStore) Find(code string) (*TransferGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferGroupStore) Save(item *TransferGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferGroupStore) Remove(code string) bool {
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

func (m *MemoryTransferGroupStore) List() []*TransferGroup {
	out := []*TransferGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferGroupStore() TransferGroupStore {
	return &MemoryTransferGroupStore{Items: map[string]*TransferGroup{}, Order: []string{}}
}

// CachedTransferGroupStore serves reads from a short-lived cache in front of another store.
type CachedTransferGroupStore struct {
	Inner  TransferGroupStore
	Cache  *cache.TTLCache[*TransferGroup]
	Hits   int
	Misses int
}

var _ TransferGroupStore = (*CachedTransferGroupStore)(nil)

func (c *CachedTransferGroupStore) Find(code string) (*TransferGroup, bool) {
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

func (c *CachedTransferGroupStore) Save(item *TransferGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferGroupStore) List() []*TransferGroup {
	return c.Inner.List()
}

func NewCachedTransferGroupStore(inner TransferGroupStore, ttl int, clockValue clock.Clock) TransferGroupStore {
	return &CachedTransferGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferGroupQuery selects transfer groups. Empty fields match all.
type TransferGroupQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (tgq *TransferGroupQuery) Matches(item *TransferGroup) bool {
	if tgq.Name != "" && text.Normalize(item.Name) != text.Normalize(tgq.Name) {
		return false
	}
	if item.FloorValue < tgq.MinFloorValue {
		return false
	}
	if len(tgq.Statuses) > 0 && !slices.Contains(tgq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tgq *TransferGroupQuery) Apply(items []*TransferGroup) []*TransferGroup {
	matched := collections.Filter(items, func(candidate *TransferGroup) bool { return tgq.Matches(candidate) })
	if tgq.Limit > 0 && len(matched) > tgq.Limit {
		return collections.Take(matched, tgq.Limit)
	}
	return matched
}

func FindTransferGroups(store TransferGroupStore, query *TransferGroupQuery) []*TransferGroup {
	return query.Apply(store.List())
}

// TransferGroupView how screens and exports show a transfer group.
type TransferGroupView struct {
	CodeText    string
	Name        string
	Visible     string
	PinnedText  string
	FloorValue  string
	OwnerID     string
	StatusLabel string
}

func ToTransferGroupView(item *TransferGroup) *TransferGroupView {
	return &TransferGroupView{
		CodeText:    item.Code,
		Name:        item.Name,
		Visible:     fmt.Sprintf("%v", item.Visible),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferGroupViews(items []*TransferGroup) []*TransferGroupView {
	views := []*TransferGroupView{}
	for _, item := range items {
		views = append(views, ToTransferGroupView(item))
	}
	return views
}

func SumTransferGroupView(view *TransferGroupView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedFloorValue, nil
}

// TransferGroupReport totals of transfer groups by name.
type TransferGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tgr *TransferGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tgr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tgr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tgr *TransferGroupReport) Render() string {
	tableValue := table.NewTable(tgr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tgr.Totals)) {
		total := tgr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tgr.Totals)) {
		total := tgr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tgr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferGroupReport(title string, items []*TransferGroup, clockValue clock.Clock) *TransferGroupReport {
	groups := collections.GroupBy(items, func(entry *TransferGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferGroup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferGroupManager moves transfer groups through their life cycle and keeps a journal of what it did.
type TransferGroupManager struct {
	Store     TransferGroupStore
	Validator *TransferGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (tgm *TransferGroupManager) note(message string) {
	tgm.Journal = append(tgm.Journal, fmt.Sprintf("%v %v", tgm.Clock.Now(), message))
}

func (tgm *TransferGroupManager) Submit(code string) error {
	item, ok := tgm.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer group %v not found", code)
	}
	if err := tgm.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferGroupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tgm.Store.Save(item)
	tgm.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tgm *TransferGroupManager) Close(code string, reason string) error {
	item, ok := tgm.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer group %v not found", code)
	}
	if item.IsTerminal() {
		tgm.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferGroupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tgm.Store.Save(item)
	tgm.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tgm *TransferGroupManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tgm.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tgm.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tgm.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferGroupManager(store TransferGroupStore, clockValue clock.Clock) *TransferGroupManager {
	return &TransferGroupManager{
		Store:     store,
		Validator: DefaultTransferGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeTransferGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TransferGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeTransferGroup runs the default retry policy against a probe that succeeds late.
func ProbeTransferGroup() int {
	policy := retry.DefaultPolicy("transfer-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TransferGroupBudgetFit counts how many amounts fit in a budget of 88121.0, in order.
func TransferGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88121.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
