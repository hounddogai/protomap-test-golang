package transfersnapshot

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

// ManualTransferNoticeStatus where a manual transfer notice is in its life cycle.
type ManualTransferNoticeStatus string

const (
	ManualTransferNoticeStatusNew     ManualTransferNoticeStatus = "new"
	ManualTransferNoticeStatusQueued  ManualTransferNoticeStatus = "queued"
	ManualTransferNoticeStatusRunning ManualTransferNoticeStatus = "running"
	ManualTransferNoticeStatusDone    ManualTransferNoticeStatus = "done"
	ManualTransferNoticeStatusFailed  ManualTransferNoticeStatus = "failed"
)

// ManualTransferNotice is a manual transfer notice. Its code is unique within a tenant.
type ManualTransferNotice struct {
	Code            string
	Title           string
	Source          string
	Score           float64
	MarginRate      float64
	DurationMinutes int
	Country         string
	Approved        bool
	ShelfCode       string
	Quantity        int
	Status          ManualTransferNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualTransferNotice) IsTerminal() bool {
	switch m.Status {
	case ManualTransferNoticeStatusFailed:
		return true
	}
	return false
}

func (m *ManualTransferNotice) CanMoveTo(next ManualTransferNoticeStatus) bool {
	switch m.Status {
	case ManualTransferNoticeStatusNew:
		return next == ManualTransferNoticeStatusRunning || next == ManualTransferNoticeStatusDone
	case ManualTransferNoticeStatusQueued:
		return next == ManualTransferNoticeStatusRunning || next == ManualTransferNoticeStatusFailed
	case ManualTransferNoticeStatusRunning:
		return next == ManualTransferNoticeStatusDone || next == ManualTransferNoticeStatusFailed
	case ManualTransferNoticeStatusDone:
		switch next {
		case ManualTransferNoticeStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualTransferNotice) MoveTo(next ManualTransferNoticeStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual transfer notice %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualTransferNotice) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *ManualTransferNotice) ProjectedTotal() float64 {
	return math.Round(float64(m.DurationMinutes)*m.MarginRate*100) / 100
}

func (m *ManualTransferNotice) Copy() *ManualTransferNotice {
	return &ManualTransferNotice{
		Code:            m.Code,
		Title:           m.Title,
		Source:          m.Source,
		Score:           m.Score,
		MarginRate:      m.MarginRate,
		DurationMinutes: m.DurationMinutes,
		Country:         m.Country,
		Approved:        m.Approved,
		ShelfCode:       m.ShelfCode,
		Quantity:        m.Quantity,
		Status:          m.Status,
	}
}

func (m *ManualTransferNotice) GroupKey() string {
	return text.Normalize(m.Source)
}

// NewManualTransferNotice starts a manual transfer notice in status new.
func NewManualTransferNotice(code string, title string) *ManualTransferNotice {
	return &ManualTransferNotice{
		Code:            code,
		Title:           title,
		Source:          "",
		Score:           0.0,
		MarginRate:      0.0,
		DurationMinutes: 0,
		Country:         "",
		Approved:        false,
		ShelfCode:       "",
		Quantity:        0,
		Status:          ManualTransferNoticeStatusNew,
	}
}

// ManualTransferNoticeRule is a rule a manual transfer notice must pass. Check returns its problems, or none.
type ManualTransferNoticeRule interface {
	Check(item *ManualTransferNotice) []string
}

type ManualTransferNoticeRequiredCountryRule struct {
	Message string
}

var _ ManualTransferNoticeRule = (*ManualTransferNoticeRequiredCountryRule)(nil)

func (m *ManualTransferNoticeRequiredCountryRule) Check(item *ManualTransferNotice) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualTransferNoticeRequiredCodeRule struct {
	Message string
}

var _ ManualTransferNoticeRule = (*ManualTransferNoticeRequiredCodeRule)(nil)

func (m *ManualTransferNoticeRequiredCodeRule) Check(item *ManualTransferNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualTransferNoticeApprovedGuardRule struct {
	Limit float64
}

var _ ManualTransferNoticeRule = (*ManualTransferNoticeApprovedGuardRule)(nil)

func (m *ManualTransferNoticeApprovedGuardRule) Check(item *ManualTransferNotice) []string {
	if item.Approved && item.Score > m.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while approved", item.Score, m.Limit)}
	}
	return []string{}
}

type ManualTransferNoticeRequiredSourceRule struct {
	Message string
}

var _ ManualTransferNoticeRule = (*ManualTransferNoticeRequiredSourceRule)(nil)

func (m *ManualTransferNoticeRequiredSourceRule) Check(item *ManualTransferNotice) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualTransferNoticeValidator runs every rule of a manual transfer notice.
type ManualTransferNoticeValidator struct {
	Rules []ManualTransferNoticeRule
}

func (m *ManualTransferNoticeValidator) Validate(item *ManualTransferNotice) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualTransferNoticeValidator) RequireValid(item *ManualTransferNotice) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualTransferNoticeValidator) ValidateAll(items []*ManualTransferNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualTransferNoticeValidator() *ManualTransferNoticeValidator {
	return &ManualTransferNoticeValidator{
		Rules: []ManualTransferNoticeRule{
			&ManualTransferNoticeRequiredCountryRule{Message: "manual transfer notice needs a value"},
			&ManualTransferNoticeRequiredCodeRule{Message: "manual transfer notice needs this field"},
			&ManualTransferNoticeApprovedGuardRule{Limit: 9.3},
			&ManualTransferNoticeRequiredSourceRule{Message: "manual transfer notice needs a value"},
		},
	}
}

// ManualTransferNoticeStore keeps manual transfer notices by code.
type ManualTransferNoticeStore interface {
	Find(code string) (*ManualTransferNotice, bool)
	Save(item *ManualTransferNotice)
	Remove(code string) bool
	List() []*ManualTransferNotice
}

// MemoryManualTransferNoticeStore keeps records in memory, in the order they were first saved.
type MemoryManualTransferNoticeStore struct {
	Items map[string]*ManualTransferNotice
	Order []string
}

var _ ManualTransferNoticeStore = (*MemoryManualTransferNoticeStore)(nil)

func (m *MemoryManualTransferNoticeStore) Find(code string) (*ManualTransferNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualTransferNoticeStore) Save(item *ManualTransferNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualTransferNoticeStore) Remove(code string) bool {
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

func (m *MemoryManualTransferNoticeStore) List() []*ManualTransferNotice {
	out := []*ManualTransferNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualTransferNoticeStore() ManualTransferNoticeStore {
	return &MemoryManualTransferNoticeStore{Items: map[string]*ManualTransferNotice{}, Order: []string{}}
}

// CachedManualTransferNoticeStore serves reads from a short-lived cache in front of another store.
type CachedManualTransferNoticeStore struct {
	Inner  ManualTransferNoticeStore
	Cache  *cache.TTLCache[*ManualTransferNotice]
	Hits   int
	Misses int
}

var _ ManualTransferNoticeStore = (*CachedManualTransferNoticeStore)(nil)

func (c *CachedManualTransferNoticeStore) Find(code string) (*ManualTransferNotice, bool) {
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

func (c *CachedManualTransferNoticeStore) Save(item *ManualTransferNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualTransferNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualTransferNoticeStore) List() []*ManualTransferNotice {
	return c.Inner.List()
}

func NewCachedManualTransferNoticeStore(inner ManualTransferNoticeStore, ttl int, clockValue clock.Clock) ManualTransferNoticeStore {
	return &CachedManualTransferNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualTransferNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualTransferNoticeQuery selects manual transfer notices. Empty fields match all.
type ManualTransferNoticeQuery struct {
	Source             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (m *ManualTransferNoticeQuery) Matches(item *ManualTransferNotice) bool {
	if m.Source != "" && text.Normalize(item.Source) != text.Normalize(m.Source) {
		return false
	}
	if item.DurationMinutes < m.MinDurationMinutes {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualTransferNoticeQuery) Apply(items []*ManualTransferNotice) []*ManualTransferNotice {
	matched := collections.Filter(items, func(candidate *ManualTransferNotice) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualTransferNotices(store ManualTransferNoticeStore, query *ManualTransferNoticeQuery) []*ManualTransferNotice {
	return query.Apply(store.List())
}

// ManualTransferNoticeAdjuster is one step of the manual transfer notice calculation.
type ManualTransferNoticeAdjuster interface {
	Describe() string
	Adjust(item *ManualTransferNotice, value float64) float64
}

type SourceManualTransferNoticeAdjuster struct {
	Factors map[string]float64
}

var _ ManualTransferNoticeAdjuster = (*SourceManualTransferNoticeAdjuster)(nil)

func (s *SourceManualTransferNoticeAdjuster) Describe() string {
	return "by source"
}

func (s *SourceManualTransferNoticeAdjuster) Adjust(item *ManualTransferNotice, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ManualTransferNoticeScoreOffsetAdjuster struct {
	Weight float64
}

var _ ManualTransferNoticeAdjuster = (*ManualTransferNoticeScoreOffsetAdjuster)(nil)

func (m *ManualTransferNoticeScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", m.Weight)
}

func (m *ManualTransferNoticeScoreOffsetAdjuster) Adjust(item *ManualTransferNotice, value float64) float64 {
	return value + item.Score*m.Weight
}

type PercentManualTransferNoticeAdjuster struct {
	Percent float64
}

var _ ManualTransferNoticeAdjuster = (*PercentManualTransferNoticeAdjuster)(nil)

func (p *PercentManualTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualTransferNoticeAdjuster) Adjust(item *ManualTransferNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualTransferNoticeEngine runs the manual transfer notice steps in order and keeps a trace of each.
type ManualTransferNoticeEngine struct {
	Steps   []ManualTransferNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualTransferNoticeEngine) Evaluate(item *ManualTransferNotice) float64 {
	current := item.ProjectedTotal()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualTransferNoticeEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualTransferNoticeEngine) EvaluateAll(items []*ManualTransferNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualTransferNoticeEngine() *ManualTransferNoticeEngine {
	return &ManualTransferNoticeEngine{
		Steps: []ManualTransferNoticeAdjuster{
			&SourceManualTransferNoticeAdjuster{
				Factors: map[string]float64{"west": 0.77, "central": 0.78, "online": 0.92},
			},
			&ManualTransferNoticeScoreOffsetAdjuster{Weight: 0.21},
			&PercentManualTransferNoticeAdjuster{Percent: 21.6},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 66729.5,
	}
}

// ManualTransferNoticeReport totals of manual transfer notices by source.
type ManualTransferNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualTransferNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualTransferNoticeReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"source", "count", "total", "share"})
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

func BuildManualTransferNoticeReport(title string, items []*ManualTransferNotice, clockValue clock.Clock) *ManualTransferNoticeReport {
	groups := collections.GroupBy(items, func(entry *ManualTransferNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualTransferNotice) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualTransferNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualTransferNoticeService moves manual transfer notices through their life cycle and keeps a journal of
// what it did.
type ManualTransferNoticeService struct {
	Store     ManualTransferNoticeStore
	Validator *ManualTransferNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualTransferNoticeEngine
}

func (m *ManualTransferNoticeService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualTransferNoticeService) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual transfer notice %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualTransferNoticeStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (m *ManualTransferNoticeService) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual transfer notice %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualTransferNoticeStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (m *ManualTransferNoticeService) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual transfer notice %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualTransferNoticeService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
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

func NewManualTransferNoticeService(store ManualTransferNoticeStore, clockValue clock.Clock) *ManualTransferNoticeService {
	return &ManualTransferNoticeService{
		Store:     store,
		Validator: DefaultManualTransferNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualTransferNoticeEngine(),
	}
}

// ProbeManualTransferNotice runs the default retry policy against a probe that succeeds late.
func ProbeManualTransferNotice() int {
	policy := retry.DefaultPolicy("manual-transfer-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyManualTransferNotice names the band a manual transfer notice score falls in.
func ClassifyManualTransferNotice(score float64) string {
	if score < 5.7 {
		return "critical"
	}
	if score < 55.4 {
		return "elevated"
	}
	if score < 62.0 {
		return "watch"
	}
	if score < 73.4 {
		return "medium"
	}
	return "minimal"
}

// ManualTransferNoticeBudgetFit counts how many amounts fit in a budget of 41131.0, in order.
func ManualTransferNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41131.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
