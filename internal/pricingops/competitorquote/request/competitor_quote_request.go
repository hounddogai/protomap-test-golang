// Package request holds the competitor quote request records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteRequestStatus where a competitor quote request is in its life cycle.
type CompetitorQuoteRequestStatus string

const (
	CompetitorQuoteRequestStatusIdle     CompetitorQuoteRequestStatus = "idle"
	CompetitorQuoteRequestStatusWarming  CompetitorQuoteRequestStatus = "warming"
	CompetitorQuoteRequestStatusReady    CompetitorQuoteRequestStatus = "ready"
	CompetitorQuoteRequestStatusDraining CompetitorQuoteRequestStatus = "draining"
	CompetitorQuoteRequestStatusStopped  CompetitorQuoteRequestStatus = "stopped"
)

// CompetitorQuoteRequest is a competitor quote request as the competitor quote team keeps it.
type CompetitorQuoteRequest struct {
	Code      string
	Title     string
	BatchSize int
	Score     float64
	Approved  bool
	ExpiresAt int
	Status    CompetitorQuoteRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteRequest) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteRequestStatusStopped:
		return true
	}
	return false
}

func (c *CompetitorQuoteRequest) CanMoveTo(next CompetitorQuoteRequestStatus) bool {
	switch c.Status {
	case CompetitorQuoteRequestStatusIdle:
		return next == CompetitorQuoteRequestStatusWarming || next == CompetitorQuoteRequestStatusReady
	case CompetitorQuoteRequestStatusWarming:
		return next == CompetitorQuoteRequestStatusReady || next == CompetitorQuoteRequestStatusStopped
	case CompetitorQuoteRequestStatusReady:
		switch next {
		case CompetitorQuoteRequestStatusDraining, CompetitorQuoteRequestStatusStopped:
			return true
		}
		return false
	case CompetitorQuoteRequestStatusDraining:
		return next == CompetitorQuoteRequestStatusStopped
	}
	return false
}

func (c *CompetitorQuoteRequest) MoveTo(next CompetitorQuoteRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteRequest) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CompetitorQuoteRequest) EffectiveValue() float64 {
	return math.Round((c.Score+float64(c.BatchSize))*100) / 100
}

func (c *CompetitorQuoteRequest) Copy() *CompetitorQuoteRequest {
	return &CompetitorQuoteRequest{
		Code:      c.Code,
		Title:     c.Title,
		BatchSize: c.BatchSize,
		Score:     c.Score,
		Approved:  c.Approved,
		ExpiresAt: c.ExpiresAt,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteRequest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuoteRequest starts a competitor quote request in status idle.
func NewCompetitorQuoteRequest(code string, title string) *CompetitorQuoteRequest {
	return &CompetitorQuoteRequest{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Score:     0.0,
		Approved:  false,
		ExpiresAt: 0,
		Status:    CompetitorQuoteRequestStatusIdle,
	}
}

// CompetitorQuoteRequestRule is a rule a competitor quote request must pass. Check returns its problems, or
// none.
type CompetitorQuoteRequestRule interface {
	Check(item *CompetitorQuoteRequest) []string
}

type CompetitorQuoteRequestApprovedGuardRule struct {
	Limit int
}

var _ CompetitorQuoteRequestRule = (*CompetitorQuoteRequestApprovedGuardRule)(nil)

func (c *CompetitorQuoteRequestApprovedGuardRule) Check(item *CompetitorQuoteRequest) []string {
	if item.Approved && item.BatchSize > c.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while approved", item.BatchSize, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteRequestRequiredTitleRule struct {
	Message string
}

var _ CompetitorQuoteRequestRule = (*CompetitorQuoteRequestRequiredTitleRule)(nil)

func (c *CompetitorQuoteRequestRequiredTitleRule) Check(item *CompetitorQuoteRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteRequestTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteRequestRule = (*CompetitorQuoteRequestTitleLengthRule)(nil)

func (c *CompetitorQuoteRequestTitleLengthRule) Check(item *CompetitorQuoteRequest) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteRequestValidator runs every rule of a competitor quote request.
type CompetitorQuoteRequestValidator struct {
	Rules []CompetitorQuoteRequestRule
}

func (c *CompetitorQuoteRequestValidator) Validate(item *CompetitorQuoteRequest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteRequestValidator) RequireValid(item *CompetitorQuoteRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteRequestValidator) ValidateAll(items []*CompetitorQuoteRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteRequestValidator() *CompetitorQuoteRequestValidator {
	return &CompetitorQuoteRequestValidator{
		Rules: []CompetitorQuoteRequestRule{
			&CompetitorQuoteRequestApprovedGuardRule{Limit: 86400},
			&CompetitorQuoteRequestRequiredTitleRule{Message: "competitor quote request needs a value"},
			&CompetitorQuoteRequestTitleLengthRule{MaxLength: 255},
		},
	}
}

// CompetitorQuoteRequestStore keeps competitor quote requests by code.
type CompetitorQuoteRequestStore interface {
	Find(code string) (*CompetitorQuoteRequest, bool)
	Save(item *CompetitorQuoteRequest)
	Remove(code string) bool
	List() []*CompetitorQuoteRequest
}

// MemoryCompetitorQuoteRequestStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteRequestStore struct {
	Items map[string]*CompetitorQuoteRequest
	Order []string
}

var _ CompetitorQuoteRequestStore = (*MemoryCompetitorQuoteRequestStore)(nil)

func (m *MemoryCompetitorQuoteRequestStore) Find(code string) (*CompetitorQuoteRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteRequestStore) Save(item *CompetitorQuoteRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteRequestStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteRequestStore) List() []*CompetitorQuoteRequest {
	out := []*CompetitorQuoteRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteRequestStore() CompetitorQuoteRequestStore {
	return &MemoryCompetitorQuoteRequestStore{Items: map[string]*CompetitorQuoteRequest{}, Order: []string{}}
}

// CachedCompetitorQuoteRequestStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteRequestStore struct {
	Inner  CompetitorQuoteRequestStore
	Cache  *cache.TTLCache[*CompetitorQuoteRequest]
	Hits   int
	Misses int
}

var _ CompetitorQuoteRequestStore = (*CachedCompetitorQuoteRequestStore)(nil)

func (c *CachedCompetitorQuoteRequestStore) Find(code string) (*CompetitorQuoteRequest, bool) {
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

func (c *CachedCompetitorQuoteRequestStore) Save(item *CompetitorQuoteRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteRequestStore) List() []*CompetitorQuoteRequest {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteRequestStore(inner CompetitorQuoteRequestStore, ttl int, clockValue clock.Clock) CompetitorQuoteRequestStore {
	return &CachedCompetitorQuoteRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteRequestQuery selects competitor quote requests. Empty fields match all.
type CompetitorQuoteRequestQuery struct {
	Title        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteRequestQuery) Matches(item *CompetitorQuoteRequest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteRequestQuery) Apply(items []*CompetitorQuoteRequest) []*CompetitorQuoteRequest {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteRequests(store CompetitorQuoteRequestStore, query *CompetitorQuoteRequestQuery) []*CompetitorQuoteRequest {
	return query.Apply(store.List())
}

// CompetitorQuoteRequestModifier is one step of the competitor quote request calculation.
type CompetitorQuoteRequestModifier interface {
	Describe() string
	Adjust(item *CompetitorQuoteRequest, value float64) float64
}

type PercentCompetitorQuoteRequestAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteRequestModifier = (*PercentCompetitorQuoteRequestAdjuster)(nil)

func (p *PercentCompetitorQuoteRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteRequestAdjuster) Adjust(item *CompetitorQuoteRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCompetitorQuoteRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteRequestModifier = (*FlaggedCompetitorQuoteRequestAdjuster)(nil)

func (f *FlaggedCompetitorQuoteRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteRequestAdjuster) Adjust(item *CompetitorQuoteRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCompetitorQuoteRequestAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteRequestModifier = (*CapCompetitorQuoteRequestAdjuster)(nil)

func (c *CapCompetitorQuoteRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteRequestAdjuster) Adjust(item *CompetitorQuoteRequest, value float64) float64 {
	return min(value, c.Cap)
}

// CompetitorQuoteRequestEngine runs the competitor quote request steps in order and keeps a trace of each.
type CompetitorQuoteRequestEngine struct {
	Steps   []CompetitorQuoteRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteRequestEngine) Run(item *CompetitorQuoteRequest) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteRequestEngine) EvaluateAll(items []*CompetitorQuoteRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteRequestEngine(flagsValue *flags.Registry) *CompetitorQuoteRequestEngine {
	return &CompetitorQuoteRequestEngine{
		Steps: []CompetitorQuoteRequestModifier{
			&PercentCompetitorQuoteRequestAdjuster{Percent: -15.1},
			&FlaggedCompetitorQuoteRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-request-lenient",
				Percent: -5.8,
			},
			&CapCompetitorQuoteRequestAdjuster{Cap: 43716.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 36270.6,
	}
}

// CompetitorQuoteRequestView how screens and exports show a competitor quote request.
type CompetitorQuoteRequestView struct {
	CodeText     string
	Title        string
	BatchSize    string
	ScoreText    string
	ApprovedText string
	ExpiresAt    string
	StatusLabel  string
}

func ToCompetitorQuoteRequestView(item *CompetitorQuoteRequest) *CompetitorQuoteRequestView {
	return &CompetitorQuoteRequestView{
		CodeText:     item.Code,
		Title:        item.Title,
		BatchSize:    strconv.Itoa(item.BatchSize),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteRequestViews(items []*CompetitorQuoteRequest) []*CompetitorQuoteRequestView {
	views := []*CompetitorQuoteRequestView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteRequestView(item))
	}
	return views
}

func SumCompetitorQuoteRequestView(view *CompetitorQuoteRequestView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedBatchSize) + parsedScore + float64(parsedExpiresAt), nil
}

// CompetitorQuoteRequestReport totals of competitor quote requests by title.
type CompetitorQuoteRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteRequestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCompetitorQuoteRequestReport(title string, items []*CompetitorQuoteRequest, clockValue clock.Clock) *CompetitorQuoteRequestReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteRequest) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteRequestService moves competitor quote requests through their life cycle and keeps a journal
// of what it did.
type CompetitorQuoteRequestService struct {
	Store     CompetitorQuoteRequestStore
	Validator *CompetitorQuoteRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteRequestEngine
}

func (c *CompetitorQuoteRequestService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteRequestService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote request %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteRequestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CompetitorQuoteRequestService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote request %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteRequestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteRequestService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote request %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteRequestService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewCompetitorQuoteRequestService(store CompetitorQuoteRequestStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteRequestService {
	return &CompetitorQuoteRequestService{
		Store:     store,
		Validator: DefaultCompetitorQuoteRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteRequestEngine(flagsValue),
	}
}

// NormalizeCompetitorQuoteRequestCode puts a competitor quote request code in its canonical CQR- form.
func NormalizeCompetitorQuoteRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQR-") {
		return clean
	}
	return fmt.Sprintf("CQR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCompetitorQuoteRequest names the band a competitor quote request score falls in.
func ClassifyCompetitorQuoteRequest(score float64) string {
	if score < 2.9 {
		return "watch"
	}
	if score < 8.4 {
		return "medium"
	}
	if score < 94.3 {
		return "elevated"
	}
	return "low"
}
