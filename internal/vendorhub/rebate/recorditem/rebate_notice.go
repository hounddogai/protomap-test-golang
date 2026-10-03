package recorditem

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

// RebateNoticeStatus where a rebate notice is in its life cycle.
type RebateNoticeStatus string

const (
	RebateNoticeStatusProposed  RebateNoticeStatus = "proposed"
	RebateNoticeStatusApproved  RebateNoticeStatus = "approved"
	RebateNoticeStatusRejected  RebateNoticeStatus = "rejected"
	RebateNoticeStatusWithdrawn RebateNoticeStatus = "withdrawn"
)

// RebateNotice is one rebate notice, with what the planners need to act on it.
type RebateNotice struct {
	Code     string
	Title    string
	Label    string
	Budget   float64
	OwnerID  string
	Rate     float64
	Ratio    float64
	Version  int
	PackSize int
	Status   RebateNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateNotice) IsTerminal() bool {
	switch r.Status {
	case RebateNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (r *RebateNotice) CanMoveTo(next RebateNoticeStatus) bool {
	switch r.Status {
	case RebateNoticeStatusProposed:
		return next == RebateNoticeStatusApproved || next == RebateNoticeStatusRejected
	case RebateNoticeStatusApproved:
		return next == RebateNoticeStatusWithdrawn
	case RebateNoticeStatusRejected:
		return next == RebateNoticeStatusWithdrawn
	}
	return false
}

func (r *RebateNotice) MoveTo(next RebateNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RebateNotice) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RebateNotice) AdjustedExposure() float64 {
	return math.Round(r.Rate*r.Budget*100) / 100
}

func (r *RebateNotice) Copy() *RebateNotice {
	return &RebateNotice{
		Code:     r.Code,
		Title:    r.Title,
		Label:    r.Label,
		Budget:   r.Budget,
		OwnerID:  r.OwnerID,
		Rate:     r.Rate,
		Ratio:    r.Ratio,
		Version:  r.Version,
		PackSize: r.PackSize,
		Status:   r.Status,
	}
}

func (r *RebateNotice) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateNotice starts a rebate notice in status proposed.
func NewRebateNotice(code string, title string) *RebateNotice {
	return &RebateNotice{
		Code:     code,
		Title:    title,
		Label:    "",
		Budget:   0.0,
		OwnerID:  "",
		Rate:     0.0,
		Ratio:    0.0,
		Version:  0,
		PackSize: 0,
		Status:   RebateNoticeStatusProposed,
	}
}

// RebateNoticeRule is a rule a rebate notice must pass. Check returns its problems, or none.
type RebateNoticeRule interface {
	Check(item *RebateNotice) []string
}

type RebateNoticeCodePrefixRule struct {
	Prefix string
}

var _ RebateNoticeRule = (*RebateNoticeCodePrefixRule)(nil)

func (r *RebateNoticeCodePrefixRule) Check(item *RebateNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateNoticeRequiredLabelRule struct {
	Message string
}

var _ RebateNoticeRule = (*RebateNoticeRequiredLabelRule)(nil)

func (r *RebateNoticeRequiredLabelRule) Check(item *RebateNotice) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateNoticeOwnerIDLengthRule struct {
	MaxLength int
}

var _ RebateNoticeRule = (*RebateNoticeOwnerIDLengthRule)(nil)

func (r *RebateNoticeOwnerIDLengthRule) Check(item *RebateNotice) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateNoticeValidator runs every rule of a rebate notice.
type RebateNoticeValidator struct {
	Rules []RebateNoticeRule
}

func (r *RebateNoticeValidator) Validate(item *RebateNotice) []string {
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

func (r *RebateNoticeValidator) RequireValid(item *RebateNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateNoticeValidator) ValidateAll(items []*RebateNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateNoticeValidator() *RebateNoticeValidator {
	return &RebateNoticeValidator{
		Rules: []RebateNoticeRule{
			&RebateNoticeCodePrefixRule{Prefix: "ACM"},
			&RebateNoticeRequiredLabelRule{Message: "rebate notice needs an entry"},
			&RebateNoticeOwnerIDLengthRule{MaxLength: 32},
		},
	}
}

// RebateNoticeStore keeps rebate notices by code.
type RebateNoticeStore interface {
	Find(code string) (*RebateNotice, bool)
	Save(item *RebateNotice)
	Remove(code string) bool
	List() []*RebateNotice
}

// MemoryRebateNoticeStore keeps records in memory, in the order they were first saved.
type MemoryRebateNoticeStore struct {
	Items map[string]*RebateNotice
	Order []string
}

var _ RebateNoticeStore = (*MemoryRebateNoticeStore)(nil)

func (m *MemoryRebateNoticeStore) Find(code string) (*RebateNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateNoticeStore) Save(item *RebateNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateNoticeStore) Remove(code string) bool {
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

func (m *MemoryRebateNoticeStore) List() []*RebateNotice {
	out := []*RebateNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateNoticeStore() RebateNoticeStore {
	return &MemoryRebateNoticeStore{Items: map[string]*RebateNotice{}, Order: []string{}}
}

// CachedRebateNoticeStore serves reads from a short-lived cache in front of another store.
type CachedRebateNoticeStore struct {
	Inner  RebateNoticeStore
	Cache  *cache.TTLCache[*RebateNotice]
	Hits   int
	Misses int
}

var _ RebateNoticeStore = (*CachedRebateNoticeStore)(nil)

func (c *CachedRebateNoticeStore) Find(code string) (*RebateNotice, bool) {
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

func (c *CachedRebateNoticeStore) Save(item *RebateNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateNoticeStore) List() []*RebateNotice {
	return c.Inner.List()
}

func NewCachedRebateNoticeStore(inner RebateNoticeStore, ttl int, clockValue clock.Clock) RebateNoticeStore {
	return &CachedRebateNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateNoticeQuery selects rebate notices. Empty fields match all.
type RebateNoticeQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RebateNoticeQuery) Matches(item *RebateNotice) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateNoticeQuery) Apply(items []*RebateNotice) []*RebateNotice {
	matched := collections.Filter(items, func(candidate *RebateNotice) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateNotices(store RebateNoticeStore, query *RebateNoticeQuery) []*RebateNotice {
	return query.Apply(store.List())
}

// RebateNoticeView how screens and exports show a rebate notice.
type RebateNoticeView struct {
	Code        string
	TitleText   string
	Label       string
	BudgetText  string
	OwnerID     string
	Rate        string
	RatioText   string
	Version     string
	PackSize    string
	StatusLabel string
}

func ToRebateNoticeView(item *RebateNotice) *RebateNoticeView {
	return &RebateNoticeView{
		Code:        text.Truncate(item.Code, 80),
		TitleText:   item.Title,
		Label:       item.Label,
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRebateNoticeViews(items []*RebateNotice) []*RebateNoticeView {
	views := []*RebateNoticeView{}
	for _, item := range items {
		views = append(views, ToRebateNoticeView(item))
	}
	return views
}

func SumRebateNoticeView(view *RebateNoticeView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedBudget + parsedRate + parsedRatio, nil
}

// RebateNoticeReport totals of rebate notices by title.
type RebateNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateNoticeReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRebateNoticeReport(title string, items []*RebateNotice, clockValue clock.Clock) *RebateNoticeReport {
	groups := collections.GroupBy(items, func(entry *RebateNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateNotice) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateNoticeWorkflow moves rebate notices through their life cycle and keeps a journal of what it did.
type RebateNoticeWorkflow struct {
	Store     RebateNoticeStore
	Validator *RebateNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RebateNoticeWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateNoticeWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate notice %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateNoticeStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RebateNoticeWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate notice %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateNoticeStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RebateNoticeWorkflow) Sweep(cutoff int) int {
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

func NewRebateNoticeWorkflow(store RebateNoticeStore, clockValue clock.Clock) *RebateNoticeWorkflow {
	return &RebateNoticeWorkflow{
		Store:     store,
		Validator: DefaultRebateNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRebateNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RebateNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// RebateNoticeBudgetFit counts how many amounts fit in a budget of 14737.0, in order.
func RebateNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14737.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RebateNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
