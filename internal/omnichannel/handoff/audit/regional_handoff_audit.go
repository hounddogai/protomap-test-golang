// Package audit holds the regional handoff audit records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
package audit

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

// RegionalHandoffAuditStatus where a regional handoff audit is in its life cycle.
type RegionalHandoffAuditStatus string

const (
	RegionalHandoffAuditStatusOpen     RegionalHandoffAuditStatus = "open"
	RegionalHandoffAuditStatusInReview RegionalHandoffAuditStatus = "in_review"
	RegionalHandoffAuditStatusResolved RegionalHandoffAuditStatus = "resolved"
	RegionalHandoffAuditStatusReopened RegionalHandoffAuditStatus = "reopened"
	RegionalHandoffAuditStatusArchived RegionalHandoffAuditStatus = "archived"
)

// RegionalHandoffAudit is one regional handoff audit, with what the planners need to act on it.
type RegionalHandoffAudit struct {
	Code         string
	Title        string
	Ratio        float64
	Approved     bool
	ReorderPoint int
	Weight       float64
	Locale       string
	ContactEmail string
	Tags         []string
	Status       RegionalHandoffAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalHandoffAudit) IsTerminal() bool {
	switch r.Status {
	case RegionalHandoffAuditStatusArchived:
		return true
	}
	return false
}

func (r *RegionalHandoffAudit) CanMoveTo(next RegionalHandoffAuditStatus) bool {
	switch r.Status {
	case RegionalHandoffAuditStatusOpen:
		switch next {
		case RegionalHandoffAuditStatusInReview, RegionalHandoffAuditStatusReopened:
			return true
		}
		return false
	case RegionalHandoffAuditStatusInReview:
		return next == RegionalHandoffAuditStatusResolved
	case RegionalHandoffAuditStatusResolved:
		return next == RegionalHandoffAuditStatusArchived
	case RegionalHandoffAuditStatusReopened:
		switch next {
		case RegionalHandoffAuditStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalHandoffAudit) MoveTo(next RegionalHandoffAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional handoff audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalHandoffAudit) Label() string {
	return fmt.Sprintf("%v %v", "regional handoff audit", r.Code)
}

func (r *RegionalHandoffAudit) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RegionalHandoffAudit) WeightedLoad() float64 {
	return math.Round((r.Ratio-float64(r.ReorderPoint))*100) / 100
}

func (r *RegionalHandoffAudit) Copy() *RegionalHandoffAudit {
	return &RegionalHandoffAudit{
		Code:         r.Code,
		Title:        r.Title,
		Ratio:        r.Ratio,
		Approved:     r.Approved,
		ReorderPoint: r.ReorderPoint,
		Weight:       r.Weight,
		Locale:       r.Locale,
		ContactEmail: r.ContactEmail,
		Tags:         r.Tags,
		Status:       r.Status,
	}
}

func (r *RegionalHandoffAudit) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalHandoffAudit starts a regional handoff audit in status open.
func NewRegionalHandoffAudit(code string, title string) *RegionalHandoffAudit {
	return &RegionalHandoffAudit{
		Code:         code,
		Title:        title,
		Ratio:        0.0,
		Approved:     false,
		ReorderPoint: 0,
		Weight:       0.0,
		Locale:       "",
		ContactEmail: "",
		Tags:         []string{},
		Status:       RegionalHandoffAuditStatusOpen,
	}
}

// RegionalHandoffAuditRule is a rule a regional handoff audit must pass. Check returns its problems, or none.
type RegionalHandoffAuditRule interface {
	Check(item *RegionalHandoffAudit) []string
}

type RegionalHandoffAuditApprovedGuardRule struct {
	Limit float64
}

var _ RegionalHandoffAuditRule = (*RegionalHandoffAuditApprovedGuardRule)(nil)

func (r *RegionalHandoffAuditApprovedGuardRule) Check(item *RegionalHandoffAudit) []string {
	if item.Approved && item.Ratio > r.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while approved", item.Ratio, r.Limit)}
	}
	return []string{}
}

type RegionalHandoffAuditWeightRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalHandoffAuditRule = (*RegionalHandoffAuditWeightRangeRule)(nil)

func (r *RegionalHandoffAuditWeightRangeRule) Check(item *RegionalHandoffAudit) []string {
	value := item.Weight
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalHandoffAuditRequiredLocaleRule struct {
	Message string
}

var _ RegionalHandoffAuditRule = (*RegionalHandoffAuditRequiredLocaleRule)(nil)

func (r *RegionalHandoffAuditRequiredLocaleRule) Check(item *RegionalHandoffAudit) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalHandoffAuditValidator runs every rule of a regional handoff audit.
type RegionalHandoffAuditValidator struct {
	Rules []RegionalHandoffAuditRule
}

func (r *RegionalHandoffAuditValidator) Validate(item *RegionalHandoffAudit) []string {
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

func (r *RegionalHandoffAuditValidator) RequireValid(item *RegionalHandoffAudit) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalHandoffAuditValidator) ValidateAll(items []*RegionalHandoffAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalHandoffAuditValidator() *RegionalHandoffAuditValidator {
	return &RegionalHandoffAuditValidator{
		Rules: []RegionalHandoffAuditRule{
			&RegionalHandoffAuditApprovedGuardRule{Limit: 2.7},
			&RegionalHandoffAuditWeightRangeRule{Min: 8.5, Max: 2208.3},
			&RegionalHandoffAuditRequiredLocaleRule{Message: "regional handoff audit needs this field"},
		},
	}
}

// RegionalHandoffAuditStore keeps regional handoff audits by code.
type RegionalHandoffAuditStore interface {
	Find(code string) (*RegionalHandoffAudit, bool)
	Save(item *RegionalHandoffAudit)
	Remove(code string) bool
	List() []*RegionalHandoffAudit
}

// MemoryRegionalHandoffAuditStore keeps records in memory, in the order they were first saved.
type MemoryRegionalHandoffAuditStore struct {
	Items map[string]*RegionalHandoffAudit
	Order []string
}

var _ RegionalHandoffAuditStore = (*MemoryRegionalHandoffAuditStore)(nil)

func (m *MemoryRegionalHandoffAuditStore) Find(code string) (*RegionalHandoffAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalHandoffAuditStore) Save(item *RegionalHandoffAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalHandoffAuditStore) Remove(code string) bool {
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

func (m *MemoryRegionalHandoffAuditStore) List() []*RegionalHandoffAudit {
	out := []*RegionalHandoffAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalHandoffAuditStore() RegionalHandoffAuditStore {
	return &MemoryRegionalHandoffAuditStore{Items: map[string]*RegionalHandoffAudit{}, Order: []string{}}
}

// CachedRegionalHandoffAuditStore serves reads from a short-lived cache in front of another store.
type CachedRegionalHandoffAuditStore struct {
	Inner  RegionalHandoffAuditStore
	Cache  *cache.TTLCache[*RegionalHandoffAudit]
	Hits   int
	Misses int
}

var _ RegionalHandoffAuditStore = (*CachedRegionalHandoffAuditStore)(nil)

func (c *CachedRegionalHandoffAuditStore) Find(code string) (*RegionalHandoffAudit, bool) {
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

func (c *CachedRegionalHandoffAuditStore) Save(item *RegionalHandoffAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalHandoffAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalHandoffAuditStore) List() []*RegionalHandoffAudit {
	return c.Inner.List()
}

func NewCachedRegionalHandoffAuditStore(inner RegionalHandoffAuditStore, ttl int, clockValue clock.Clock) RegionalHandoffAuditStore {
	return &CachedRegionalHandoffAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalHandoffAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalHandoffAuditQuery selects regional handoff audits. Empty fields match all.
type RegionalHandoffAuditQuery struct {
	Locale   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RegionalHandoffAuditQuery) Matches(item *RegionalHandoffAudit) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalHandoffAuditQuery) Apply(items []*RegionalHandoffAudit) []*RegionalHandoffAudit {
	matched := collections.Filter(items, func(candidate *RegionalHandoffAudit) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalHandoffAudits(store RegionalHandoffAuditStore, query *RegionalHandoffAuditQuery) []*RegionalHandoffAudit {
	return query.Apply(store.List())
}

// RegionalHandoffAuditView how screens and exports show a regional handoff audit.
type RegionalHandoffAuditView struct {
	Code         string
	Title        string
	RatioText    string
	Approved     string
	ReorderPoint string
	Weight       string
	Locale       string
	ContactEmail string
	StatusLabel  string
}

func ToRegionalHandoffAuditView(item *RegionalHandoffAudit) *RegionalHandoffAuditView {
	return &RegionalHandoffAuditView{
		Code:         item.Code,
		Title:        item.Title,
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Locale:       item.Locale,
		ContactEmail: item.ContactEmail,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalHandoffAuditViews(items []*RegionalHandoffAudit) []*RegionalHandoffAuditView {
	views := []*RegionalHandoffAuditView{}
	for _, item := range items {
		views = append(views, ToRegionalHandoffAuditView(item))
	}
	return views
}

func SumRegionalHandoffAuditView(view *RegionalHandoffAuditView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedRatio + float64(parsedReorderPoint) + parsedWeight, nil
}

// RegionalHandoffAuditReport totals of regional handoff audits by locale.
type RegionalHandoffAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalHandoffAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalHandoffAuditReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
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

func BuildRegionalHandoffAuditReport(title string, items []*RegionalHandoffAudit, clockValue clock.Clock) *RegionalHandoffAuditReport {
	groups := collections.GroupBy(items, func(entry *RegionalHandoffAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalHandoffAudit) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalHandoffAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalHandoffAuditDesk moves regional handoff audits through their life cycle and keeps a journal of what
// it did.
type RegionalHandoffAuditDesk struct {
	Store     RegionalHandoffAuditStore
	Validator *RegionalHandoffAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalHandoffAuditDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalHandoffAuditDesk) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional handoff audit %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalHandoffAuditStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RegionalHandoffAuditDesk) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional handoff audit %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalHandoffAuditStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RegionalHandoffAuditDesk) ReviewStale(cutoff int) int {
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

func NewRegionalHandoffAuditDesk(store RegionalHandoffAuditStore, clockValue clock.Clock) *RegionalHandoffAuditDesk {
	return &RegionalHandoffAuditDesk{
		Store:     store,
		Validator: DefaultRegionalHandoffAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RegionalHandoffAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyRegionalHandoffAudit names the band a regional handoff audit score falls in.
func ClassifyRegionalHandoffAudit(score float64) string {
	if score < 49.8 {
		return "medium"
	}
	if score < 52.6 {
		return "ok"
	}
	return "elevated"
}
