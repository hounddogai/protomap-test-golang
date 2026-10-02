package lookbookcheckpoint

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

// LookbookRequestStatus where a lookbook request is in its life cycle.
type LookbookRequestStatus string

const (
	LookbookRequestStatusOpen     LookbookRequestStatus = "open"
	LookbookRequestStatusInReview LookbookRequestStatus = "in_review"
	LookbookRequestStatusResolved LookbookRequestStatus = "resolved"
	LookbookRequestStatusReopened LookbookRequestStatus = "reopened"
	LookbookRequestStatusArchived LookbookRequestStatus = "archived"
)

// LookbookRequest is a lookbook request. Its code is unique within a tenant.
type LookbookRequest struct {
	Code     string
	Label    string
	Budget   float64
	Category string
	Retries  int
	Status   LookbookRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookRequest) IsTerminal() bool {
	switch l.Status {
	case LookbookRequestStatusArchived:
		return true
	}
	return false
}

func (l *LookbookRequest) CanMoveTo(next LookbookRequestStatus) bool {
	switch l.Status {
	case LookbookRequestStatusOpen:
		return next == LookbookRequestStatusInReview || next == LookbookRequestStatusArchived
	case LookbookRequestStatusInReview:
		switch next {
		case LookbookRequestStatusReopened, LookbookRequestStatusArchived:
			return true
		}
		return false
	case LookbookRequestStatusResolved:
		switch next {
		case LookbookRequestStatusReopened, LookbookRequestStatusArchived:
			return true
		}
		return false
	case LookbookRequestStatusReopened:
		switch next {
		case LookbookRequestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookRequest) MoveTo(next LookbookRequestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook request %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookRequest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LookbookRequest) WeightedLoad() float64 {
	return math.Round((l.Budget-float64(l.Retries))*100) / 100
}

func (l *LookbookRequest) Copy() *LookbookRequest {
	return &LookbookRequest{
		Code:     l.Code,
		Label:    l.Label,
		Budget:   l.Budget,
		Category: l.Category,
		Retries:  l.Retries,
		Status:   l.Status,
	}
}

func (l *LookbookRequest) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLookbookRequest starts a lookbook request in status open.
func NewLookbookRequest(code string, label string) *LookbookRequest {
	return &LookbookRequest{
		Code:     code,
		Label:    label,
		Budget:   0.0,
		Category: "",
		Retries:  0,
		Status:   LookbookRequestStatusOpen,
	}
}

// LookbookRequestRule is a rule a lookbook request must pass. Check returns its problems, or none.
type LookbookRequestRule interface {
	Check(item *LookbookRequest) []string
}

type LookbookRequestLabelLengthRule struct {
	MaxLength int
}

var _ LookbookRequestRule = (*LookbookRequestLabelLengthRule)(nil)

func (l *LookbookRequestLabelLengthRule) Check(item *LookbookRequest) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookRequestCodePrefixRule struct {
	Prefix string
}

var _ LookbookRequestRule = (*LookbookRequestCodePrefixRule)(nil)

func (l *LookbookRequestCodePrefixRule) Check(item *LookbookRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookRequestRequiredLabelRule struct {
	Message string
}

var _ LookbookRequestRule = (*LookbookRequestRequiredLabelRule)(nil)

func (l *LookbookRequestRequiredLabelRule) Check(item *LookbookRequest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookRequestCategoryLengthRule struct {
	MaxLength int
}

var _ LookbookRequestRule = (*LookbookRequestCategoryLengthRule)(nil)

func (l *LookbookRequestCategoryLengthRule) Check(item *LookbookRequest) []string {
	size := len(item.Category)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LookbookRequestValidator runs every rule of a lookbook request.
type LookbookRequestValidator struct {
	Rules []LookbookRequestRule
}

func (l *LookbookRequestValidator) Validate(item *LookbookRequest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookRequestValidator) RequireValid(item *LookbookRequest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookRequestValidator) ValidateAll(items []*LookbookRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookRequestValidator() *LookbookRequestValidator {
	return &LookbookRequestValidator{
		Rules: []LookbookRequestRule{
			&LookbookRequestLabelLengthRule{MaxLength: 120},
			&LookbookRequestCodePrefixRule{Prefix: "X"},
			&LookbookRequestRequiredLabelRule{Message: "lookbook request needs an entry"},
			&LookbookRequestCategoryLengthRule{MaxLength: 80},
		},
	}
}

// LookbookRequestStore keeps lookbook requests by code.
type LookbookRequestStore interface {
	Find(code string) (*LookbookRequest, bool)
	Save(item *LookbookRequest)
	Remove(code string) bool
	List() []*LookbookRequest
}

// MemoryLookbookRequestStore keeps records in memory, in the order they were first saved.
type MemoryLookbookRequestStore struct {
	Items map[string]*LookbookRequest
	Order []string
}

var _ LookbookRequestStore = (*MemoryLookbookRequestStore)(nil)

func (m *MemoryLookbookRequestStore) Find(code string) (*LookbookRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookRequestStore) Save(item *LookbookRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookRequestStore) Remove(code string) bool {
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

func (m *MemoryLookbookRequestStore) List() []*LookbookRequest {
	out := []*LookbookRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookRequestStore() LookbookRequestStore {
	return &MemoryLookbookRequestStore{Items: map[string]*LookbookRequest{}, Order: []string{}}
}

// CachedLookbookRequestStore serves reads from a short-lived cache in front of another store.
type CachedLookbookRequestStore struct {
	Inner  LookbookRequestStore
	Cache  *cache.TTLCache[*LookbookRequest]
	Hits   int
	Misses int
}

var _ LookbookRequestStore = (*CachedLookbookRequestStore)(nil)

func (c *CachedLookbookRequestStore) Find(code string) (*LookbookRequest, bool) {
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

func (c *CachedLookbookRequestStore) Save(item *LookbookRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookRequestStore) List() []*LookbookRequest {
	return c.Inner.List()
}

func NewCachedLookbookRequestStore(inner LookbookRequestStore, ttl int, clockValue clock.Clock) LookbookRequestStore {
	return &CachedLookbookRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookRequestQuery selects lookbook requests. Empty fields match all.
type LookbookRequestQuery struct {
	Category   string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *LookbookRequestQuery) Matches(item *LookbookRequest) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookRequestQuery) Apply(items []*LookbookRequest) []*LookbookRequest {
	matched := collections.Filter(items, func(candidate *LookbookRequest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookRequests(store LookbookRequestStore, query *LookbookRequestQuery) []*LookbookRequest {
	return query.Apply(store.List())
}

// LookbookRequestFactor is one step of the lookbook request calculation.
type LookbookRequestFactor interface {
	Describe() string
	Adjust(item *LookbookRequest, value float64) float64
}

type CategoryLookbookRequestAdjuster struct {
	Factors map[string]float64
}

var _ LookbookRequestFactor = (*CategoryLookbookRequestAdjuster)(nil)

func (c *CategoryLookbookRequestAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLookbookRequestAdjuster) Adjust(item *LookbookRequest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLookbookRequestAdjuster struct {
	Cap float64
}

var _ LookbookRequestFactor = (*CapLookbookRequestAdjuster)(nil)

func (c *CapLookbookRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookRequestAdjuster) Adjust(item *LookbookRequest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLookbookRequestAdjuster struct {
	Percent float64
}

var _ LookbookRequestFactor = (*PercentLookbookRequestAdjuster)(nil)

func (p *PercentLookbookRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookRequestAdjuster) Adjust(item *LookbookRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLookbookRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookRequestFactor = (*FlaggedLookbookRequestAdjuster)(nil)

func (f *FlaggedLookbookRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookRequestAdjuster) Adjust(item *LookbookRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LookbookRequestEngine runs the lookbook request steps in order and keeps a trace of each.
type LookbookRequestEngine struct {
	Steps   []LookbookRequestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookRequestEngine) Run(item *LookbookRequest) float64 {
	current := item.WeightedLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookRequestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookRequestEngine) EvaluateAll(items []*LookbookRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLookbookRequestEngine(flagsValue *flags.Registry) *LookbookRequestEngine {
	return &LookbookRequestEngine{
		Steps: []LookbookRequestFactor{
			&CategoryLookbookRequestAdjuster{Factors: map[string]float64{"online": 1.19}},
			&CapLookbookRequestAdjuster{Cap: 11607.0},
			&PercentLookbookRequestAdjuster{Percent: -12.4},
			&FlaggedLookbookRequestAdjuster{Flags: flagsValue, Flag: "lookbook-request-scheduled", Percent: 0.8},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 1932.4,
	}
}

// LookbookRequestView how screens and exports show a lookbook request.
type LookbookRequestView struct {
	Code        string
	Label       string
	Budget      string
	Category    string
	Retries     string
	StatusLabel string
}

func ToLookbookRequestView(item *LookbookRequest) *LookbookRequestView {
	return &LookbookRequestView{
		Code:        item.Code,
		Label:       item.Label,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Category:    item.Category,
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookRequestViews(items []*LookbookRequest) []*LookbookRequestView {
	views := []*LookbookRequestView{}
	for _, item := range items {
		views = append(views, ToLookbookRequestView(item))
	}
	return views
}

func SumLookbookRequestView(view *LookbookRequestView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedBudget + float64(parsedRetries), nil
}

// LookbookRequestReport totals of lookbook requests by category.
type LookbookRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookRequestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookRequestReport(title string, items []*LookbookRequest, clockValue clock.Clock) *LookbookRequestReport {
	groups := collections.GroupBy(items, func(entry *LookbookRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookRequest) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeLookbookRequest runs the default retry policy against a probe that succeeds late.
func ProbeLookbookRequest() int {
	policy := retry.DefaultPolicy("lookbook-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LookbookRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
