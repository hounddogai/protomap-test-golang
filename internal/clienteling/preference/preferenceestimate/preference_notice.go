package preferenceestimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceNoticeStatus where a preference notice is in its life cycle.
type PreferenceNoticeStatus string

const (
	PreferenceNoticeStatusPlanned    PreferenceNoticeStatus = "planned"
	PreferenceNoticeStatusScheduled  PreferenceNoticeStatus = "scheduled"
	PreferenceNoticeStatusInProgress PreferenceNoticeStatus = "in_progress"
	PreferenceNoticeStatusCompleted  PreferenceNoticeStatus = "completed"
	PreferenceNoticeStatusCancelled  PreferenceNoticeStatus = "cancelled"
)

// PreferenceNotice is one preference notice, with what the planners need to act on it.
type PreferenceNotice struct {
	Code     string
	Title    string
	EndsAt   int
	Retries  int
	Archived bool
	Minimum  float64
	Limit    int
	Status   PreferenceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceNotice) IsTerminal() bool {
	switch p.Status {
	case PreferenceNoticeStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceNotice) CanMoveTo(next PreferenceNoticeStatus) bool {
	switch p.Status {
	case PreferenceNoticeStatusPlanned:
		switch next {
		case PreferenceNoticeStatusCancelled:
			return true
		}
		return false
	case PreferenceNoticeStatusScheduled:
		return next == PreferenceNoticeStatusCancelled
	case PreferenceNoticeStatusInProgress:
		switch next {
		case PreferenceNoticeStatusCompleted, PreferenceNoticeStatusCancelled:
			return true
		}
		return false
	case PreferenceNoticeStatusCompleted:
		switch next {
		case PreferenceNoticeStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceNotice) MoveTo(next PreferenceNoticeStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference notice %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PreferenceNotice) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceNotice) WeightedTotal() float64 {
	return math.Round((float64(p.Limit)-float64(p.EndsAt))*100) / 100
}

func (p *PreferenceNotice) Copy() *PreferenceNotice {
	return &PreferenceNotice{
		Code:     p.Code,
		Title:    p.Title,
		EndsAt:   p.EndsAt,
		Retries:  p.Retries,
		Archived: p.Archived,
		Minimum:  p.Minimum,
		Limit:    p.Limit,
		Status:   p.Status,
	}
}

func (p *PreferenceNotice) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPreferenceNotice starts a preference notice in status planned.
func NewPreferenceNotice(code string, title string) *PreferenceNotice {
	return &PreferenceNotice{
		Code:     code,
		Title:    title,
		EndsAt:   0,
		Retries:  0,
		Archived: false,
		Minimum:  0.0,
		Limit:    0,
		Status:   PreferenceNoticeStatusPlanned,
	}
}

// PreferenceNoticeRule is a rule a preference notice must pass. Check returns its problems, or none.
type PreferenceNoticeRule interface {
	Check(item *PreferenceNotice) []string
}

type PreferenceNoticeRequiredCodeRule struct {
	Message string
}

var _ PreferenceNoticeRule = (*PreferenceNoticeRequiredCodeRule)(nil)

func (p *PreferenceNoticeRequiredCodeRule) Check(item *PreferenceNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceNoticeEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PreferenceNoticeRule = (*PreferenceNoticeEndsAtRangeRule)(nil)

func (p *PreferenceNoticeEndsAtRangeRule) Check(item *PreferenceNotice) []string {
	value := item.EndsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceNoticeLimitRangeRule struct {
	Min int
	Max int
}

var _ PreferenceNoticeRule = (*PreferenceNoticeLimitRangeRule)(nil)

func (p *PreferenceNoticeLimitRangeRule) Check(item *PreferenceNotice) []string {
	value := item.Limit
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceNoticeCodePrefixRule struct {
	Prefix string
}

var _ PreferenceNoticeRule = (*PreferenceNoticeCodePrefixRule)(nil)

func (p *PreferenceNoticeCodePrefixRule) Check(item *PreferenceNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PreferenceNoticeRetriesRangeRule struct {
	Min int
	Max int
}

var _ PreferenceNoticeRule = (*PreferenceNoticeRetriesRangeRule)(nil)

func (p *PreferenceNoticeRetriesRangeRule) Check(item *PreferenceNotice) []string {
	value := item.Retries
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, p.Max))
	}
	return problems
}

// PreferenceNoticeValidator runs every rule of a preference notice.
type PreferenceNoticeValidator struct {
	Rules []PreferenceNoticeRule
}

func (p *PreferenceNoticeValidator) Validate(item *PreferenceNotice) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceNoticeValidator) RequireValid(item *PreferenceNotice) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceNoticeValidator) ValidateAll(items []*PreferenceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceNoticeValidator() *PreferenceNoticeValidator {
	return &PreferenceNoticeValidator{
		Rules: []PreferenceNoticeRule{
			&PreferenceNoticeRequiredCodeRule{Message: "preference notice needs a value"},
			&PreferenceNoticeEndsAtRangeRule{Min: 16, Max: 16},
			&PreferenceNoticeLimitRangeRule{Min: 64, Max: 3600},
			&PreferenceNoticeCodePrefixRule{Prefix: "OPS"},
			&PreferenceNoticeRetriesRangeRule{Min: 32, Max: 80},
		},
	}
}

// PreferenceNoticeStore keeps preference notices by code.
type PreferenceNoticeStore interface {
	Find(code string) (*PreferenceNotice, bool)
	Save(item *PreferenceNotice)
	Remove(code string) bool
	List() []*PreferenceNotice
}

// MemoryPreferenceNoticeStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceNoticeStore struct {
	Items map[string]*PreferenceNotice
	Order []string
}

var _ PreferenceNoticeStore = (*MemoryPreferenceNoticeStore)(nil)

func (m *MemoryPreferenceNoticeStore) Find(code string) (*PreferenceNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceNoticeStore) Save(item *PreferenceNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceNoticeStore) Remove(code string) bool {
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

func (m *MemoryPreferenceNoticeStore) List() []*PreferenceNotice {
	out := []*PreferenceNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceNoticeStore() PreferenceNoticeStore {
	return &MemoryPreferenceNoticeStore{Items: map[string]*PreferenceNotice{}, Order: []string{}}
}

// CachedPreferenceNoticeStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceNoticeStore struct {
	Inner  PreferenceNoticeStore
	Cache  *cache.TTLCache[*PreferenceNotice]
	Hits   int
	Misses int
}

var _ PreferenceNoticeStore = (*CachedPreferenceNoticeStore)(nil)

func (c *CachedPreferenceNoticeStore) Find(code string) (*PreferenceNotice, bool) {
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

func (c *CachedPreferenceNoticeStore) Save(item *PreferenceNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceNoticeStore) List() []*PreferenceNotice {
	return c.Inner.List()
}

func NewCachedPreferenceNoticeStore(inner PreferenceNoticeStore, ttl int, clockValue clock.Clock) PreferenceNoticeStore {
	return &CachedPreferenceNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceNoticeQuery selects preference notices. Empty fields match all.
type PreferenceNoticeQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PreferenceNoticeQuery) Matches(item *PreferenceNotice) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceNoticeQuery) Apply(items []*PreferenceNotice) []*PreferenceNotice {
	matched := collections.Filter(items, func(candidate *PreferenceNotice) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceNotices(store PreferenceNoticeStore, query *PreferenceNoticeQuery) []*PreferenceNotice {
	return query.Apply(store.List())
}

// PreferenceNoticeView how screens and exports show a preference notice.
type PreferenceNoticeView struct {
	Code        string
	Title       string
	EndsAt      string
	Retries     string
	Archived    string
	Minimum     string
	Limit       string
	StatusLabel string
}

func ToPreferenceNoticeView(item *PreferenceNotice) *PreferenceNoticeView {
	return &PreferenceNoticeView{
		Code:        item.Code,
		Title:       item.Title,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Retries:     strconv.Itoa(item.Retries),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Limit:       strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceNoticeViews(items []*PreferenceNotice) []*PreferenceNoticeView {
	views := []*PreferenceNoticeView{}
	for _, item := range items {
		views = append(views, ToPreferenceNoticeView(item))
	}
	return views
}

func SumPreferenceNoticeView(view *PreferenceNoticeView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRetries) + parsedMinimum, nil
}

// PreferenceNoticeReport totals of preference notices by title.
type PreferenceNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceNoticeReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceNoticeReport(title string, items []*PreferenceNotice, clockValue clock.Clock) *PreferenceNoticeReport {
	groups := collections.GroupBy(items, func(entry *PreferenceNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PreferenceNotice) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PreferenceNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PreferenceNoticeCoordinator moves preference notices through their life cycle and keeps a journal of what
// it did.
type PreferenceNoticeCoordinator struct {
	Store     PreferenceNoticeStore
	Validator *PreferenceNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceNoticeCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceNoticeCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference notice %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceNoticeStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PreferenceNoticeCoordinator) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference notice %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceNoticeStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PreferenceNoticeCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPreferenceNoticeCoordinator(store PreferenceNoticeStore, clockValue clock.Clock) *PreferenceNoticeCoordinator {
	return &PreferenceNoticeCoordinator{
		Store:     store,
		Validator: DefaultPreferenceNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizePreferenceNoticeCode puts a preference notice code in its canonical PN- form.
func NormalizePreferenceNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PN-") {
		return clean
	}
	return fmt.Sprintf("PN-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePreferenceNotice runs the default retry policy against a probe that succeeds late.
func ProbePreferenceNotice() int {
	policy := retry.DefaultPolicy("preference-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
