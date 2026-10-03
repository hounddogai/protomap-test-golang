package cycle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualDisputeCycleStatus where a manual dispute cycle is in its life cycle.
type ManualDisputeCycleStatus string

const (
	ManualDisputeCycleStatusNew     ManualDisputeCycleStatus = "new"
	ManualDisputeCycleStatusQueued  ManualDisputeCycleStatus = "queued"
	ManualDisputeCycleStatusRunning ManualDisputeCycleStatus = "running"
	ManualDisputeCycleStatusDone    ManualDisputeCycleStatus = "done"
	ManualDisputeCycleStatusFailed  ManualDisputeCycleStatus = "failed"
)

// ManualDisputeCycle is a manual dispute cycle. Its code is unique within a tenant.
type ManualDisputeCycle struct {
	Code      string
	Label     string
	Summary   string
	ExpiresAt int
	Aisle     string
	Ratio     float64
	Limit     int
	Status    ManualDisputeCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualDisputeCycle) IsTerminal() bool {
	switch m.Status {
	case ManualDisputeCycleStatusFailed:
		return true
	}
	return false
}

func (m *ManualDisputeCycle) CanMoveTo(next ManualDisputeCycleStatus) bool {
	switch m.Status {
	case ManualDisputeCycleStatusNew:
		switch next {
		case ManualDisputeCycleStatusRunning, ManualDisputeCycleStatusFailed:
			return true
		}
		return false
	case ManualDisputeCycleStatusQueued:
		switch next {
		case ManualDisputeCycleStatusRunning:
			return true
		}
		return false
	case ManualDisputeCycleStatusRunning:
		return next == ManualDisputeCycleStatusFailed
	case ManualDisputeCycleStatusDone:
		switch next {
		case ManualDisputeCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualDisputeCycle) MoveTo(next ManualDisputeCycleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual dispute cycle %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualDisputeCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual dispute cycle", m.Code)
}

func (m *ManualDisputeCycle) NetValue() float64 {
	return math.Round((m.Ratio+float64(m.Limit))*100) / 100
}

func (m *ManualDisputeCycle) Copy() *ManualDisputeCycle {
	return &ManualDisputeCycle{
		Code:      m.Code,
		Label:     m.Label,
		Summary:   m.Summary,
		ExpiresAt: m.ExpiresAt,
		Aisle:     m.Aisle,
		Ratio:     m.Ratio,
		Limit:     m.Limit,
		Status:    m.Status,
	}
}

func (m *ManualDisputeCycle) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualDisputeCycle starts a manual dispute cycle in status new.
func NewManualDisputeCycle(code string, label string) *ManualDisputeCycle {
	return &ManualDisputeCycle{
		Code:      code,
		Label:     label,
		Summary:   "",
		ExpiresAt: 0,
		Aisle:     "",
		Ratio:     0.0,
		Limit:     0,
		Status:    ManualDisputeCycleStatusNew,
	}
}

// ManualDisputeCycleRule is a rule a manual dispute cycle must pass. Check returns its problems, or none.
type ManualDisputeCycleRule interface {
	Check(item *ManualDisputeCycle) []string
}

type ManualDisputeCycleRequiredSummaryRule struct {
	Message string
}

var _ ManualDisputeCycleRule = (*ManualDisputeCycleRequiredSummaryRule)(nil)

func (m *ManualDisputeCycleRequiredSummaryRule) Check(item *ManualDisputeCycle) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualDisputeCycleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ ManualDisputeCycleRule = (*ManualDisputeCycleExpiresAtRangeRule)(nil)

func (m *ManualDisputeCycleExpiresAtRangeRule) Check(item *ManualDisputeCycle) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, m.Max))
	}
	return problems
}

type ManualDisputeCycleCodePrefixRule struct {
	Prefix string
}

var _ ManualDisputeCycleRule = (*ManualDisputeCycleCodePrefixRule)(nil)

func (m *ManualDisputeCycleCodePrefixRule) Check(item *ManualDisputeCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualDisputeCycleCodeLengthRule struct {
	MaxLength int
}

var _ ManualDisputeCycleRule = (*ManualDisputeCycleCodeLengthRule)(nil)

func (m *ManualDisputeCycleCodeLengthRule) Check(item *ManualDisputeCycle) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualDisputeCycleValidator runs every rule of a manual dispute cycle.
type ManualDisputeCycleValidator struct {
	Rules []ManualDisputeCycleRule
}

func (m *ManualDisputeCycleValidator) Validate(item *ManualDisputeCycle) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualDisputeCycleValidator) RequireValid(item *ManualDisputeCycle) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualDisputeCycleValidator) ValidateAll(items []*ManualDisputeCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualDisputeCycleValidator() *ManualDisputeCycleValidator {
	return &ManualDisputeCycleValidator{
		Rules: []ManualDisputeCycleRule{
			&ManualDisputeCycleRequiredSummaryRule{Message: "manual dispute cycle needs this field"},
			&ManualDisputeCycleExpiresAtRangeRule{Min: 64, Max: 86400},
			&ManualDisputeCycleCodePrefixRule{Prefix: "ACM"},
			&ManualDisputeCycleCodeLengthRule{MaxLength: 16},
		},
	}
}

// ManualDisputeCycleStore keeps manual dispute cycles by code.
type ManualDisputeCycleStore interface {
	Find(code string) (*ManualDisputeCycle, bool)
	Save(item *ManualDisputeCycle)
	Remove(code string) bool
	List() []*ManualDisputeCycle
}

// MemoryManualDisputeCycleStore keeps records in memory, in the order they were first saved.
type MemoryManualDisputeCycleStore struct {
	Items map[string]*ManualDisputeCycle
	Order []string
}

var _ ManualDisputeCycleStore = (*MemoryManualDisputeCycleStore)(nil)

func (m *MemoryManualDisputeCycleStore) Find(code string) (*ManualDisputeCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualDisputeCycleStore) Save(item *ManualDisputeCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualDisputeCycleStore) Remove(code string) bool {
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

func (m *MemoryManualDisputeCycleStore) List() []*ManualDisputeCycle {
	out := []*ManualDisputeCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualDisputeCycleStore() ManualDisputeCycleStore {
	return &MemoryManualDisputeCycleStore{Items: map[string]*ManualDisputeCycle{}, Order: []string{}}
}

// CachedManualDisputeCycleStore serves reads from a short-lived cache in front of another store.
type CachedManualDisputeCycleStore struct {
	Inner  ManualDisputeCycleStore
	Cache  *cache.TTLCache[*ManualDisputeCycle]
	Hits   int
	Misses int
}

var _ ManualDisputeCycleStore = (*CachedManualDisputeCycleStore)(nil)

func (c *CachedManualDisputeCycleStore) Find(code string) (*ManualDisputeCycle, bool) {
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

func (c *CachedManualDisputeCycleStore) Save(item *ManualDisputeCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualDisputeCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualDisputeCycleStore) List() []*ManualDisputeCycle {
	return c.Inner.List()
}

func NewCachedManualDisputeCycleStore(inner ManualDisputeCycleStore, ttl int, clockValue clock.Clock) ManualDisputeCycleStore {
	return &CachedManualDisputeCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualDisputeCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualDisputeCycleQuery selects manual dispute cycles. Empty fields match all.
type ManualDisputeCycleQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (m *ManualDisputeCycleQuery) Matches(item *ManualDisputeCycle) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Limit < m.MinLimit {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualDisputeCycleQuery) Apply(items []*ManualDisputeCycle) []*ManualDisputeCycle {
	matched := collections.Filter(items, func(candidate *ManualDisputeCycle) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualDisputeCycles(store ManualDisputeCycleStore, query *ManualDisputeCycleQuery) []*ManualDisputeCycle {
	return query.Apply(store.List())
}

// ManualDisputeCycleView how screens and exports show a manual dispute cycle.
type ManualDisputeCycleView struct {
	Code          string
	Label         string
	Summary       string
	ExpiresAtText string
	AisleText     string
	Ratio         string
	Limit         string
	StatusLabel   string
}

func ToManualDisputeCycleView(item *ManualDisputeCycle) *ManualDisputeCycleView {
	return &ManualDisputeCycleView{
		Code:          item.Code,
		Label:         item.Label,
		Summary:       text.Truncate(item.Summary, 40),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		AisleText:     item.Aisle,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Limit:         strconv.Itoa(item.Limit),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToManualDisputeCycleViews(items []*ManualDisputeCycle) []*ManualDisputeCycleView {
	views := []*ManualDisputeCycleView{}
	for _, item := range items {
		views = append(views, ToManualDisputeCycleView(item))
	}
	return views
}

func SumManualDisputeCycleView(view *ManualDisputeCycleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedExpiresAt) + parsedRatio + float64(parsedLimit), nil
}

// ManualDisputeCycleReport totals of manual dispute cycles by label.
type ManualDisputeCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualDisputeCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualDisputeCycleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualDisputeCycleReport(title string, items []*ManualDisputeCycle, clockValue clock.Clock) *ManualDisputeCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &ManualDisputeCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualDisputeCycleDesk moves manual dispute cycles through their life cycle and keeps a journal of what it
// did.
type ManualDisputeCycleDesk struct {
	Store     ManualDisputeCycleStore
	Validator *ManualDisputeCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *ManualDisputeCycleDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualDisputeCycleDesk) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual dispute cycle %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualDisputeCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (m *ManualDisputeCycleDesk) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual dispute cycle %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualDisputeCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (m *ManualDisputeCycleDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualDisputeCycleDesk(store ManualDisputeCycleStore, clockValue clock.Clock) *ManualDisputeCycleDesk {
	return &ManualDisputeCycleDesk{
		Store:     store,
		Validator: DefaultManualDisputeCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ManualDisputeCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ManualDisputeCycleBudgetFit counts how many amounts fit in a budget of 48665.0, in order.
func ManualDisputeCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48665.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
