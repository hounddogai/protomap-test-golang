package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityRequestStatus where a elasticity request is in its life cycle.
type ElasticityRequestStatus string

const (
	ElasticityRequestStatusCreated   ElasticityRequestStatus = "created"
	ElasticityRequestStatusValidated ElasticityRequestStatus = "validated"
	ElasticityRequestStatusPublished ElasticityRequestStatus = "published"
	ElasticityRequestStatusRetired   ElasticityRequestStatus = "retired"
)

// ElasticityRequest is a elasticity request as the elasticity team keeps it.
type ElasticityRequest struct {
	Code      string
	Title     string
	Notes     string
	Discount  float64
	StoreID   string
	Revision  int
	Cost      float64
	Tags      []string
	PromoCode string
	Status    ElasticityRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityRequest) IsTerminal() bool {
	switch e.Status {
	case ElasticityRequestStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityRequest) CanMoveTo(next ElasticityRequestStatus) bool {
	switch e.Status {
	case ElasticityRequestStatusCreated:
		return next == ElasticityRequestStatusPublished
	case ElasticityRequestStatusValidated:
		switch next {
		case ElasticityRequestStatusPublished, ElasticityRequestStatusRetired:
			return true
		}
		return false
	case ElasticityRequestStatusPublished:
		switch next {
		case ElasticityRequestStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityRequest) MoveTo(next ElasticityRequestStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity request %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Revision += 1
	return nil
}

func (e *ElasticityRequest) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Title)
}

func (e *ElasticityRequest) HasTag(tag string) bool {
	for _, candidate := range e.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (e *ElasticityRequest) AdjustedValue() float64 {
	return math.Round((e.Discount-e.Cost)*100) / 100
}

func (e *ElasticityRequest) Copy() *ElasticityRequest {
	return &ElasticityRequest{
		Code:      e.Code,
		Title:     e.Title,
		Notes:     e.Notes,
		Discount:  e.Discount,
		StoreID:   e.StoreID,
		Revision:  e.Revision,
		Cost:      e.Cost,
		Tags:      e.Tags,
		PromoCode: e.PromoCode,
		Status:    e.Status,
	}
}

func (e *ElasticityRequest) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewElasticityRequest starts a elasticity request in status created.
func NewElasticityRequest(code string, title string) *ElasticityRequest {
	return &ElasticityRequest{
		Code:      code,
		Title:     title,
		Notes:     "",
		Discount:  0.0,
		StoreID:   "",
		Revision:  0,
		Cost:      0.0,
		Tags:      []string{},
		PromoCode: "",
		Status:    ElasticityRequestStatusCreated,
	}
}

// ElasticityRequestRule is a rule a elasticity request must pass. Check returns its problems, or none.
type ElasticityRequestRule interface {
	Check(item *ElasticityRequest) []string
}

type ElasticityRequestRequiredTitleRule struct {
	Message string
}

var _ ElasticityRequestRule = (*ElasticityRequestRequiredTitleRule)(nil)

func (e *ElasticityRequestRequiredTitleRule) Check(item *ElasticityRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityRequestStoreIDLengthRule struct {
	MaxLength int
}

var _ ElasticityRequestRule = (*ElasticityRequestStoreIDLengthRule)(nil)

func (e *ElasticityRequestStoreIDLengthRule) Check(item *ElasticityRequest) []string {
	size := len(item.StoreID)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityRequestTitleLengthRule struct {
	MaxLength int
}

var _ ElasticityRequestRule = (*ElasticityRequestTitleLengthRule)(nil)

func (e *ElasticityRequestTitleLengthRule) Check(item *ElasticityRequest) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityRequestRevisionRangeRule struct {
	Min int
	Max int
}

var _ ElasticityRequestRule = (*ElasticityRequestRevisionRangeRule)(nil)

func (e *ElasticityRequestRevisionRangeRule) Check(item *ElasticityRequest) []string {
	value := item.Revision
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityRequestCostRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityRequestRule = (*ElasticityRequestCostRangeRule)(nil)

func (e *ElasticityRequestCostRangeRule) Check(item *ElasticityRequest) []string {
	value := item.Cost
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, e.Max))
	}
	return problems
}

// ElasticityRequestValidator runs every rule of a elasticity request.
type ElasticityRequestValidator struct {
	Rules []ElasticityRequestRule
}

func (e *ElasticityRequestValidator) Validate(item *ElasticityRequest) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityRequestValidator) RequireValid(item *ElasticityRequest) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityRequestValidator) ValidateAll(items []*ElasticityRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityRequestValidator() *ElasticityRequestValidator {
	return &ElasticityRequestValidator{
		Rules: []ElasticityRequestRule{
			&ElasticityRequestRequiredTitleRule{Message: "elasticity request needs a value"},
			&ElasticityRequestStoreIDLengthRule{MaxLength: 255},
			&ElasticityRequestTitleLengthRule{MaxLength: 3600},
			&ElasticityRequestRevisionRangeRule{Min: 32, Max: 3600},
			&ElasticityRequestCostRangeRule{Min: 7.1, Max: 2272.3},
		},
	}
}

// ElasticityRequestStore keeps elasticity requests by code.
type ElasticityRequestStore interface {
	Find(code string) (*ElasticityRequest, bool)
	Save(item *ElasticityRequest)
	Remove(code string) bool
	List() []*ElasticityRequest
}

// MemoryElasticityRequestStore keeps records in memory, in the order they were first saved.
type MemoryElasticityRequestStore struct {
	Items map[string]*ElasticityRequest
	Order []string
}

var _ ElasticityRequestStore = (*MemoryElasticityRequestStore)(nil)

func (m *MemoryElasticityRequestStore) Find(code string) (*ElasticityRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityRequestStore) Save(item *ElasticityRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityRequestStore) Remove(code string) bool {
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

func (m *MemoryElasticityRequestStore) List() []*ElasticityRequest {
	out := []*ElasticityRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityRequestStore() ElasticityRequestStore {
	return &MemoryElasticityRequestStore{Items: map[string]*ElasticityRequest{}, Order: []string{}}
}

// CachedElasticityRequestStore serves reads from a short-lived cache in front of another store.
type CachedElasticityRequestStore struct {
	Inner  ElasticityRequestStore
	Cache  *cache.TTLCache[*ElasticityRequest]
	Hits   int
	Misses int
}

var _ ElasticityRequestStore = (*CachedElasticityRequestStore)(nil)

func (c *CachedElasticityRequestStore) Find(code string) (*ElasticityRequest, bool) {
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

func (c *CachedElasticityRequestStore) Save(item *ElasticityRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityRequestStore) List() []*ElasticityRequest {
	return c.Inner.List()
}

func NewCachedElasticityRequestStore(inner ElasticityRequestStore, ttl int, clockValue clock.Clock) ElasticityRequestStore {
	return &CachedElasticityRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityRequestQuery selects elasticity requests. Empty fields match all.
type ElasticityRequestQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (e *ElasticityRequestQuery) Matches(item *ElasticityRequest) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Cost < e.MinCost {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityRequestQuery) Apply(items []*ElasticityRequest) []*ElasticityRequest {
	matched := collections.Filter(items, func(candidate *ElasticityRequest) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityRequests(store ElasticityRequestStore, query *ElasticityRequestQuery) []*ElasticityRequest {
	return query.Apply(store.List())
}

// ElasticityRequestModifier is one step of the elasticity request calculation.
type ElasticityRequestModifier interface {
	Describe() string
	Adjust(item *ElasticityRequest, value float64) float64
}

type TieredElasticityRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityRequestModifier = (*TieredElasticityRequestAdjuster)(nil)

func (tera *TieredElasticityRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tera.Bounds))
}

func (tera *TieredElasticityRequestAdjuster) Adjust(item *ElasticityRequest, value float64) float64 {
	for index := range len(tera.Bounds) {
		if value <= tera.Bounds[index] && index < len(tera.Rates) {
			return value * tera.Rates[index]
		}
	}
	return value
}

type FlaggedElasticityRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityRequestModifier = (*FlaggedElasticityRequestAdjuster)(nil)

func (f *FlaggedElasticityRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityRequestAdjuster) Adjust(item *ElasticityRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentElasticityRequestAdjuster struct {
	Percent float64
}

var _ ElasticityRequestModifier = (*PercentElasticityRequestAdjuster)(nil)

func (p *PercentElasticityRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityRequestAdjuster) Adjust(item *ElasticityRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ElasticityRequestEngine runs the elasticity request steps in order and keeps a trace of each.
type ElasticityRequestEngine struct {
	Steps   []ElasticityRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityRequestEngine) Run(item *ElasticityRequest) float64 {
	current := item.AdjustedValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityRequestEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityRequestEngine) EvaluateAll(items []*ElasticityRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultElasticityRequestEngine(flagsValue *flags.Registry) *ElasticityRequestEngine {
	return &ElasticityRequestEngine{
		Steps: []ElasticityRequestModifier{
			&TieredElasticityRequestAdjuster{Bounds: []float64{1581.0, 4156.0}, Rates: []float64{0.88, 0.84}},
			&FlaggedElasticityRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-request-adaptive",
				Percent: -8.2,
			},
			&PercentElasticityRequestAdjuster{Percent: 1.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 44593.8,
	}
}

// ElasticityRequestReport totals of elasticity requests by title.
type ElasticityRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityRequestReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityRequestReport(title string, items []*ElasticityRequest, clockValue clock.Clock) *ElasticityRequestReport {
	groups := collections.GroupBy(items, func(entry *ElasticityRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityRequest) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ElasticityRequestManager moves elasticity requests through their life cycle and keeps a journal of what it
// did.
type ElasticityRequestManager struct {
	Store     ElasticityRequestStore
	Validator *ElasticityRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityRequestEngine
}

func (e *ElasticityRequestManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityRequestManager) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity request %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticityRequestManager) Close(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity request %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticityRequestManager) Score(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity request %v not found", code)
	}
	result := e.Engine.Run(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityRequestManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticityRequestManager(store ElasticityRequestStore, clockValue clock.Clock, flagsValue *flags.Registry) *ElasticityRequestManager {
	return &ElasticityRequestManager{
		Store:     store,
		Validator: DefaultElasticityRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityRequestEngine(flagsValue),
	}
}

// ProbeElasticityRequest runs the default retry policy against a probe that succeeds late.
func ProbeElasticityRequest() int {
	policy := retry.DefaultPolicy("elasticity-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyElasticityRequest names the band a elasticity request score falls in.
func ClassifyElasticityRequest(score float64) string {
	if score < 37.8 {
		return "critical"
	}
	if score < 51.4 {
		return "medium"
	}
	return "minimal"
}

func ElasticityRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func ElasticityRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
