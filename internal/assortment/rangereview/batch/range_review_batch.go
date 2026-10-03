// Package batch holds the range review batch records of assortment's range review work, and the rules,
// stores, and calculations around them.
package batch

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

// RangeReviewBatchStatus where a range review batch is in its life cycle.
type RangeReviewBatchStatus string

const (
	RangeReviewBatchStatusProposed  RangeReviewBatchStatus = "proposed"
	RangeReviewBatchStatusApproved  RangeReviewBatchStatus = "approved"
	RangeReviewBatchStatusRejected  RangeReviewBatchStatus = "rejected"
	RangeReviewBatchStatusWithdrawn RangeReviewBatchStatus = "withdrawn"
)

// RangeReviewBatch is one range review batch, with what the planners need to act on it.
type RangeReviewBatch struct {
	Code       string
	Name       string
	ListPrice  float64
	FloorValue float64
	Revision   int
	Status     RangeReviewBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewBatch) IsTerminal() bool {
	switch r.Status {
	case RangeReviewBatchStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewBatch) CanMoveTo(next RangeReviewBatchStatus) bool {
	switch r.Status {
	case RangeReviewBatchStatusProposed:
		return next == RangeReviewBatchStatusRejected
	case RangeReviewBatchStatusApproved:
		return next == RangeReviewBatchStatusWithdrawn
	case RangeReviewBatchStatusRejected:
		switch next {
		case RangeReviewBatchStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewBatch) MoveTo(next RangeReviewBatchStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review batch %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RangeReviewBatch) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RangeReviewBatch) AdjustedExposure() float64 {
	return math.Round(float64(r.Revision)*r.FloorValue*100) / 100
}

func (r *RangeReviewBatch) Copy() *RangeReviewBatch {
	return &RangeReviewBatch{
		Code:       r.Code,
		Name:       r.Name,
		ListPrice:  r.ListPrice,
		FloorValue: r.FloorValue,
		Revision:   r.Revision,
		Status:     r.Status,
	}
}

func (r *RangeReviewBatch) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRangeReviewBatch starts a range review batch in status proposed.
func NewRangeReviewBatch(code string, name string) *RangeReviewBatch {
	return &RangeReviewBatch{
		Code:       code,
		Name:       name,
		ListPrice:  0.0,
		FloorValue: 0.0,
		Revision:   0,
		Status:     RangeReviewBatchStatusProposed,
	}
}

// RangeReviewBatchRule is a rule a range review batch must pass. Check returns its problems, or none.
type RangeReviewBatchRule interface {
	Check(item *RangeReviewBatch) []string
}

type RangeReviewBatchRequiredCodeRule struct {
	Message string
}

var _ RangeReviewBatchRule = (*RangeReviewBatchRequiredCodeRule)(nil)

func (r *RangeReviewBatchRequiredCodeRule) Check(item *RangeReviewBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewBatchNameLengthRule struct {
	MaxLength int
}

var _ RangeReviewBatchRule = (*RangeReviewBatchNameLengthRule)(nil)

func (r *RangeReviewBatchNameLengthRule) Check(item *RangeReviewBatch) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBatchCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewBatchRule = (*RangeReviewBatchCodeLengthRule)(nil)

func (r *RangeReviewBatchCodeLengthRule) Check(item *RangeReviewBatch) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBatchCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewBatchRule = (*RangeReviewBatchCodePrefixRule)(nil)

func (r *RangeReviewBatchCodePrefixRule) Check(item *RangeReviewBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RangeReviewBatchValidator runs every rule of a range review batch.
type RangeReviewBatchValidator struct {
	Rules []RangeReviewBatchRule
}

func (r *RangeReviewBatchValidator) Validate(item *RangeReviewBatch) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RangeReviewBatchValidator) RequireValid(item *RangeReviewBatch) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewBatchValidator) ValidateAll(items []*RangeReviewBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewBatchValidator() *RangeReviewBatchValidator {
	return &RangeReviewBatchValidator{
		Rules: []RangeReviewBatchRule{
			&RangeReviewBatchRequiredCodeRule{Message: "range review batch needs an entry"},
			&RangeReviewBatchNameLengthRule{MaxLength: 120},
			&RangeReviewBatchCodeLengthRule{MaxLength: 64},
			&RangeReviewBatchCodePrefixRule{Prefix: "REF"},
		},
	}
}

// RangeReviewBatchStore keeps range review batches by code.
type RangeReviewBatchStore interface {
	Find(code string) (*RangeReviewBatch, bool)
	Save(item *RangeReviewBatch)
	Remove(code string) bool
	List() []*RangeReviewBatch
}

// MemoryRangeReviewBatchStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewBatchStore struct {
	Items map[string]*RangeReviewBatch
	Order []string
}

var _ RangeReviewBatchStore = (*MemoryRangeReviewBatchStore)(nil)

func (m *MemoryRangeReviewBatchStore) Find(code string) (*RangeReviewBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewBatchStore) Save(item *RangeReviewBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewBatchStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewBatchStore) List() []*RangeReviewBatch {
	out := []*RangeReviewBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewBatchStore() RangeReviewBatchStore {
	return &MemoryRangeReviewBatchStore{Items: map[string]*RangeReviewBatch{}, Order: []string{}}
}

// CachedRangeReviewBatchStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewBatchStore struct {
	Inner  RangeReviewBatchStore
	Cache  *cache.TTLCache[*RangeReviewBatch]
	Hits   int
	Misses int
}

var _ RangeReviewBatchStore = (*CachedRangeReviewBatchStore)(nil)

func (c *CachedRangeReviewBatchStore) Find(code string) (*RangeReviewBatch, bool) {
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

func (c *CachedRangeReviewBatchStore) Save(item *RangeReviewBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewBatchStore) List() []*RangeReviewBatch {
	return c.Inner.List()
}

func NewCachedRangeReviewBatchStore(inner RangeReviewBatchStore, ttl int, clockValue clock.Clock) RangeReviewBatchStore {
	return &CachedRangeReviewBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewBatchQuery selects range review batches. Empty fields match all.
type RangeReviewBatchQuery struct {
	Name         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (r *RangeReviewBatchQuery) Matches(item *RangeReviewBatch) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.ListPrice < r.MinListPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewBatchQuery) Apply(items []*RangeReviewBatch) []*RangeReviewBatch {
	matched := collections.Filter(items, func(candidate *RangeReviewBatch) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewBatches(store RangeReviewBatchStore, query *RangeReviewBatchQuery) []*RangeReviewBatch {
	return query.Apply(store.List())
}

// RangeReviewBatchView how screens and exports show a range review batch.
type RangeReviewBatchView struct {
	CodeText    string
	Name        string
	ListPrice   string
	FloorValue  string
	Revision    string
	StatusLabel string
}

func ToRangeReviewBatchView(item *RangeReviewBatch) *RangeReviewBatchView {
	return &RangeReviewBatchView{
		CodeText:    item.Code,
		Name:        item.Name,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewBatchViews(items []*RangeReviewBatch) []*RangeReviewBatchView {
	views := []*RangeReviewBatchView{}
	for _, item := range items {
		views = append(views, ToRangeReviewBatchView(item))
	}
	return views
}

func SumRangeReviewBatchView(view *RangeReviewBatchView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedListPrice + parsedFloorValue + float64(parsedRevision), nil
}

// RangeReviewBatchReport totals of range review batches by name.
type RangeReviewBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewBatchReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRangeReviewBatchReport(title string, items []*RangeReviewBatch, clockValue clock.Clock) *RangeReviewBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &RangeReviewBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RangeReviewBatchManager moves range review batches through their life cycle and keeps a journal of what it
// did.
type RangeReviewBatchManager struct {
	Store     RangeReviewBatchStore
	Validator *RangeReviewBatchValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewBatchManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewBatchManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review batch %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewBatchStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RangeReviewBatchManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review batch %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewBatchStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RangeReviewBatchManager) Sweep(cutoff int) int {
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

func NewRangeReviewBatchManager(store RangeReviewBatchStore, clockValue clock.Clock) *RangeReviewBatchManager {
	return &RangeReviewBatchManager{
		Store:     store,
		Validator: DefaultRangeReviewBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRangeReviewBatch names the band a range review batch score falls in.
func ClassifyRangeReviewBatch(score float64) string {
	if score < 21.5 {
		return "medium"
	}
	if score < 31.2 {
		return "watch"
	}
	if score < 34.7 {
		return "critical"
	}
	if score < 78.0 {
		return "high"
	}
	return "low"
}

// NormalizeRangeReviewBatchCode puts a range review batch code in its canonical RRB- form.
func NormalizeRangeReviewBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRB-") {
		return clean
	}
	return fmt.Sprintf("RRB-%v", strings.ReplaceAll(clean, " ", "-"))
}
