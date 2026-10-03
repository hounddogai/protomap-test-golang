// Package audit holds the listing audit records of assortment's listing work, and the rules, stores, and
// calculations around them.
package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingAuditStatus where a listing audit is in its life cycle.
type ListingAuditStatus string

const (
	ListingAuditStatusRequested ListingAuditStatus = "requested"
	ListingAuditStatusGranted   ListingAuditStatus = "granted"
	ListingAuditStatusRevoked   ListingAuditStatus = "revoked"
	ListingAuditStatusExpired   ListingAuditStatus = "expired"
)

// ListingAudit is a listing audit. Its code is unique within a tenant.
type ListingAudit struct {
	Code            string
	Name            string
	DurationMinutes int
	Category        string
	Region          string
	Minimum         float64
	StoreID         string
	Priority        int
	Retries         int
	Country         string
	Status          ListingAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingAudit) IsTerminal() bool {
	switch l.Status {
	case ListingAuditStatusExpired:
		return true
	}
	return false
}

func (l *ListingAudit) CanMoveTo(next ListingAuditStatus) bool {
	switch l.Status {
	case ListingAuditStatusRequested:
		switch next {
		case ListingAuditStatusGranted, ListingAuditStatusExpired:
			return true
		}
		return false
	case ListingAuditStatusGranted:
		return next == ListingAuditStatusRevoked || next == ListingAuditStatusExpired
	case ListingAuditStatusRevoked:
		switch next {
		case ListingAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *ListingAudit) MoveTo(next ListingAuditStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing audit %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingAudit) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingAudit) ProjectedValue() float64 {
	return math.Round(float64(l.Retries)*float64(l.Priority)*100) / 100
}

func (l *ListingAudit) Copy() *ListingAudit {
	return &ListingAudit{
		Code:            l.Code,
		Name:            l.Name,
		DurationMinutes: l.DurationMinutes,
		Category:        l.Category,
		Region:          l.Region,
		Minimum:         l.Minimum,
		StoreID:         l.StoreID,
		Priority:        l.Priority,
		Retries:         l.Retries,
		Country:         l.Country,
		Status:          l.Status,
	}
}

func (l *ListingAudit) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewListingAudit starts a listing audit in status requested.
func NewListingAudit(code string, name string) *ListingAudit {
	return &ListingAudit{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Category:        "",
		Region:          "",
		Minimum:         0.0,
		StoreID:         "",
		Priority:        0,
		Retries:         0,
		Country:         "",
		Status:          ListingAuditStatusRequested,
	}
}

// ListingAuditRule is a rule a listing audit must pass. Check returns its problems, or none.
type ListingAuditRule interface {
	Check(item *ListingAudit) []string
}

type ListingAuditCodePrefixRule struct {
	Prefix string
}

var _ ListingAuditRule = (*ListingAuditCodePrefixRule)(nil)

func (l *ListingAuditCodePrefixRule) Check(item *ListingAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingAuditPriorityRangeRule struct {
	Min int
	Max int
}

var _ ListingAuditRule = (*ListingAuditPriorityRangeRule)(nil)

func (l *ListingAuditPriorityRangeRule) Check(item *ListingAudit) []string {
	value := item.Priority
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingAuditDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ListingAuditRule = (*ListingAuditDurationMinutesRangeRule)(nil)

func (l *ListingAuditDurationMinutesRangeRule) Check(item *ListingAudit) []string {
	value := item.DurationMinutes
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingAuditRetriesRangeRule struct {
	Min int
	Max int
}

var _ ListingAuditRule = (*ListingAuditRetriesRangeRule)(nil)

func (l *ListingAuditRetriesRangeRule) Check(item *ListingAudit) []string {
	value := item.Retries
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, l.Max))
	}
	return problems
}

// ListingAuditValidator runs every rule of a listing audit.
type ListingAuditValidator struct {
	Rules []ListingAuditRule
}

func (l *ListingAuditValidator) Validate(item *ListingAudit) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingAuditValidator) RequireValid(item *ListingAudit) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingAuditValidator) ValidateAll(items []*ListingAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingAuditValidator() *ListingAuditValidator {
	return &ListingAuditValidator{
		Rules: []ListingAuditRule{
			&ListingAuditCodePrefixRule{Prefix: "ACM"},
			&ListingAuditPriorityRangeRule{Min: 64, Max: 1000},
			&ListingAuditDurationMinutesRangeRule{Min: 16, Max: 3600},
			&ListingAuditRetriesRangeRule{Min: 1000, Max: 3600},
		},
	}
}

// ListingAuditStore keeps listing audits by code.
type ListingAuditStore interface {
	Find(code string) (*ListingAudit, bool)
	Save(item *ListingAudit)
	Remove(code string) bool
	List() []*ListingAudit
}

// MemoryListingAuditStore keeps records in memory, in the order they were first saved.
type MemoryListingAuditStore struct {
	Items map[string]*ListingAudit
	Order []string
}

var _ ListingAuditStore = (*MemoryListingAuditStore)(nil)

func (m *MemoryListingAuditStore) Find(code string) (*ListingAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingAuditStore) Save(item *ListingAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingAuditStore) Remove(code string) bool {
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

func (m *MemoryListingAuditStore) List() []*ListingAudit {
	out := []*ListingAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingAuditStore() ListingAuditStore {
	return &MemoryListingAuditStore{Items: map[string]*ListingAudit{}, Order: []string{}}
}

// CachedListingAuditStore serves reads from a short-lived cache in front of another store.
type CachedListingAuditStore struct {
	Inner  ListingAuditStore
	Cache  *cache.TTLCache[*ListingAudit]
	Hits   int
	Misses int
}

var _ ListingAuditStore = (*CachedListingAuditStore)(nil)

func (c *CachedListingAuditStore) Find(code string) (*ListingAudit, bool) {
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

func (c *CachedListingAuditStore) Save(item *ListingAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingAuditStore) List() []*ListingAudit {
	return c.Inner.List()
}

func NewCachedListingAuditStore(inner ListingAuditStore, ttl int, clockValue clock.Clock) ListingAuditStore {
	return &CachedListingAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingAudit](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingAuditQuery selects listing audits. Empty fields match all.
type ListingAuditQuery struct {
	Category           string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *ListingAuditQuery) Matches(item *ListingAudit) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingAuditQuery) Apply(items []*ListingAudit) []*ListingAudit {
	matched := collections.Filter(items, func(candidate *ListingAudit) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingAudits(store ListingAuditStore, query *ListingAuditQuery) []*ListingAudit {
	return query.Apply(store.List())
}

// ListingAuditAdjuster is one step of the listing audit calculation.
type ListingAuditAdjuster interface {
	Describe() string
	Adjust(item *ListingAudit, value float64) float64
}

type CapListingAuditAdjuster struct {
	Cap float64
}

var _ ListingAuditAdjuster = (*CapListingAuditAdjuster)(nil)

func (c *CapListingAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingAuditAdjuster) Adjust(item *ListingAudit, value float64) float64 {
	return min(value, c.Cap)
}

type PercentListingAuditAdjuster struct {
	Percent float64
}

var _ ListingAuditAdjuster = (*PercentListingAuditAdjuster)(nil)

func (p *PercentListingAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingAuditAdjuster) Adjust(item *ListingAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CategoryListingAuditAdjuster struct {
	Factors map[string]float64
}

var _ ListingAuditAdjuster = (*CategoryListingAuditAdjuster)(nil)

func (c *CategoryListingAuditAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryListingAuditAdjuster) Adjust(item *ListingAudit, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingAuditEngine runs the listing audit steps in order and keeps a trace of each.
type ListingAuditEngine struct {
	Steps   []ListingAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingAuditEngine) Compute(item *ListingAudit) float64 {
	current := item.ProjectedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingAuditEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingAuditEngine) EvaluateAll(items []*ListingAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingAuditEngine() *ListingAuditEngine {
	return &ListingAuditEngine{
		Steps: []ListingAuditAdjuster{
			&CapListingAuditAdjuster{Cap: 18991.0},
			&PercentListingAuditAdjuster{Percent: -10.5},
			&CategoryListingAuditAdjuster{Factors: map[string]float64{"retail": 0.95}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 79266.2,
	}
}

// ListingAuditView how screens and exports show a listing audit.
type ListingAuditView struct {
	Code            string
	Name            string
	DurationMinutes string
	Category        string
	Region          string
	Minimum         string
	StoreID         string
	Priority        string
	Retries         string
	Country         string
	StatusLabel     string
}

func ToListingAuditView(item *ListingAudit) *ListingAuditView {
	return &ListingAuditView{
		Code:            text.Truncate(item.Code, 40),
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Category:        item.Category,
		Region:          text.Truncate(item.Region, 64),
		Minimum:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StoreID:         item.StoreID,
		Priority:        strconv.Itoa(item.Priority),
		Retries:         strconv.Itoa(item.Retries),
		Country:         text.Truncate(item.Country, 80),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToListingAuditViews(items []*ListingAudit) []*ListingAuditView {
	views := []*ListingAuditView{}
	for _, item := range items {
		views = append(views, ToListingAuditView(item))
	}
	return views
}

func SumListingAuditView(view *ListingAuditView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedMinimum + float64(parsedPriority), nil
}

// ListingAuditCoordinator moves listing audits through their life cycle and keeps a journal of what it did.
type ListingAuditCoordinator struct {
	Store     ListingAuditStore
	Validator *ListingAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingAuditEngine
}

func (l *ListingAuditCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingAuditCoordinator) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing audit %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingAuditStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *ListingAuditCoordinator) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing audit %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingAuditStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *ListingAuditCoordinator) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing audit %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingAuditCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingAuditCoordinator(store ListingAuditStore, clockValue clock.Clock) *ListingAuditCoordinator {
	return &ListingAuditCoordinator{
		Store:     store,
		Validator: DefaultListingAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingAuditEngine(),
	}
}

// ProbeListingAudit runs the default retry policy against a probe that succeeds late.
func ProbeListingAudit() int {
	policy := retry.DefaultPolicy("listing-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyListingAudit names the band a listing audit score falls in.
func ClassifyListingAudit(score float64) string {
	if score < 56.6 {
		return "watch"
	}
	if score < 95.5 {
		return "high"
	}
	return "critical"
}
