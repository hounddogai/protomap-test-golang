package snapshot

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

// ListingRequestStatus where a listing request is in its life cycle.
type ListingRequestStatus string

const (
	ListingRequestStatusCreated   ListingRequestStatus = "created"
	ListingRequestStatusValidated ListingRequestStatus = "validated"
	ListingRequestStatusPublished ListingRequestStatus = "published"
	ListingRequestStatusRetired   ListingRequestStatus = "retired"
)

// ListingRequest is the record of a listing request and its current status.
type ListingRequest struct {
	Code      string
	Label     string
	Aisle     string
	Active    bool
	GraceDays int
	UpdatedAt int
	Status    ListingRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingRequest) IsTerminal() bool {
	switch l.Status {
	case ListingRequestStatusRetired:
		return true
	}
	return false
}

func (l *ListingRequest) CanMoveTo(next ListingRequestStatus) bool {
	switch l.Status {
	case ListingRequestStatusCreated:
		switch next {
		case ListingRequestStatusValidated, ListingRequestStatusPublished:
			return true
		}
		return false
	case ListingRequestStatusValidated:
		return next == ListingRequestStatusRetired
	case ListingRequestStatusPublished:
		return next == ListingRequestStatusRetired
	}
	return false
}

func (l *ListingRequest) MoveTo(next ListingRequestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing request %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingRequest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingRequest) AdjustedTotal() float64 {
	return math.Round(float64(l.UpdatedAt)*float64(l.GraceDays)*100) / 100
}

func (l *ListingRequest) Copy() *ListingRequest {
	return &ListingRequest{
		Code:      l.Code,
		Label:     l.Label,
		Aisle:     l.Aisle,
		Active:    l.Active,
		GraceDays: l.GraceDays,
		UpdatedAt: l.UpdatedAt,
		Status:    l.Status,
	}
}

func (l *ListingRequest) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingRequest starts a listing request in status created.
func NewListingRequest(code string, label string) *ListingRequest {
	return &ListingRequest{
		Code:      code,
		Label:     label,
		Aisle:     "",
		Active:    false,
		GraceDays: 0,
		UpdatedAt: 0,
		Status:    ListingRequestStatusCreated,
	}
}

// ListingRequestRule is a rule a listing request must pass. Check returns its problems, or none.
type ListingRequestRule interface {
	Check(item *ListingRequest) []string
}

type ListingRequestRequiredCodeRule struct {
	Message string
}

var _ ListingRequestRule = (*ListingRequestRequiredCodeRule)(nil)

func (l *ListingRequestRequiredCodeRule) Check(item *ListingRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingRequestAisleLengthRule struct {
	MaxLength int
}

var _ ListingRequestRule = (*ListingRequestAisleLengthRule)(nil)

func (l *ListingRequestAisleLengthRule) Check(item *ListingRequest) []string {
	size := len(item.Aisle)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingRequestUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ListingRequestRule = (*ListingRequestUpdatedAtRangeRule)(nil)

func (l *ListingRequestUpdatedAtRangeRule) Check(item *ListingRequest) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, l.Max))
	}
	return problems
}

type ListingRequestGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ListingRequestRule = (*ListingRequestGraceDaysRangeRule)(nil)

func (l *ListingRequestGraceDaysRangeRule) Check(item *ListingRequest) []string {
	value := item.GraceDays
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, l.Max))
	}
	return problems
}

// ListingRequestValidator runs every rule of a listing request.
type ListingRequestValidator struct {
	Rules []ListingRequestRule
}

func (l *ListingRequestValidator) Validate(item *ListingRequest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingRequestValidator) RequireValid(item *ListingRequest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingRequestValidator) ValidateAll(items []*ListingRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingRequestValidator() *ListingRequestValidator {
	return &ListingRequestValidator{
		Rules: []ListingRequestRule{
			&ListingRequestRequiredCodeRule{Message: "listing request needs an entry"},
			&ListingRequestAisleLengthRule{MaxLength: 3600},
			&ListingRequestUpdatedAtRangeRule{Min: 64, Max: 80},
			&ListingRequestGraceDaysRangeRule{Min: 64, Max: 120},
		},
	}
}

// ListingRequestStore keeps listing requests by code.
type ListingRequestStore interface {
	Find(code string) (*ListingRequest, bool)
	Save(item *ListingRequest)
	Remove(code string) bool
	List() []*ListingRequest
}

// MemoryListingRequestStore keeps records in memory, in the order they were first saved.
type MemoryListingRequestStore struct {
	Items map[string]*ListingRequest
	Order []string
}

var _ ListingRequestStore = (*MemoryListingRequestStore)(nil)

func (m *MemoryListingRequestStore) Find(code string) (*ListingRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingRequestStore) Save(item *ListingRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingRequestStore) Remove(code string) bool {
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

func (m *MemoryListingRequestStore) List() []*ListingRequest {
	out := []*ListingRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingRequestStore() ListingRequestStore {
	return &MemoryListingRequestStore{Items: map[string]*ListingRequest{}, Order: []string{}}
}

// CachedListingRequestStore serves reads from a short-lived cache in front of another store.
type CachedListingRequestStore struct {
	Inner  ListingRequestStore
	Cache  *cache.TTLCache[*ListingRequest]
	Hits   int
	Misses int
}

var _ ListingRequestStore = (*CachedListingRequestStore)(nil)

func (c *CachedListingRequestStore) Find(code string) (*ListingRequest, bool) {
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

func (c *CachedListingRequestStore) Save(item *ListingRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingRequestStore) List() []*ListingRequest {
	return c.Inner.List()
}

func NewCachedListingRequestStore(inner ListingRequestStore, ttl int, clockValue clock.Clock) ListingRequestStore {
	return &CachedListingRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingRequestQuery selects listing requests. Empty fields match all.
type ListingRequestQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (l *ListingRequestQuery) Matches(item *ListingRequest) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.UpdatedAt < l.MinUpdatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingRequestQuery) Apply(items []*ListingRequest) []*ListingRequest {
	matched := collections.Filter(items, func(candidate *ListingRequest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingRequests(store ListingRequestStore, query *ListingRequestQuery) []*ListingRequest {
	return query.Apply(store.List())
}

// ListingRequestAdjuster is one step of the listing request calculation.
type ListingRequestAdjuster interface {
	Describe() string
	Adjust(item *ListingRequest, value float64) float64
}

type FlaggedListingRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingRequestAdjuster = (*FlaggedListingRequestAdjuster)(nil)

func (f *FlaggedListingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingRequestAdjuster) Adjust(item *ListingRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelListingRequestAdjuster struct {
	Factors map[string]float64
}

var _ ListingRequestAdjuster = (*LabelListingRequestAdjuster)(nil)

func (l *LabelListingRequestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelListingRequestAdjuster) Adjust(item *ListingRequest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentListingRequestAdjuster struct {
	Percent float64
}

var _ ListingRequestAdjuster = (*PercentListingRequestAdjuster)(nil)

func (p *PercentListingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingRequestAdjuster) Adjust(item *ListingRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingRequestEngine runs the listing request steps in order and keeps a trace of each.
type ListingRequestEngine struct {
	Steps   []ListingRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingRequestEngine) Compute(item *ListingRequest) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingRequestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingRequestEngine) EvaluateAll(items []*ListingRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingRequestEngine(flagsValue *flags.Registry) *ListingRequestEngine {
	return &ListingRequestEngine{
		Steps: []ListingRequestAdjuster{
			&FlaggedListingRequestAdjuster{Flags: flagsValue, Flag: "listing-request-manual", Percent: -8.1},
			&LabelListingRequestAdjuster{
				Factors: map[string]float64{"central": 0.99, "north": 1.24, "online": 1.33},
			},
			&PercentListingRequestAdjuster{Percent: -20.9},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 77013.8,
	}
}

// ListingRequestView how screens and exports show a listing request.
type ListingRequestView struct {
	CodeText    string
	Label       string
	AisleText   string
	ActiveText  string
	GraceDays   string
	UpdatedAt   string
	StatusLabel string
}

func ToListingRequestView(item *ListingRequest) *ListingRequestView {
	return &ListingRequestView{
		CodeText:    item.Code,
		Label:       item.Label,
		AisleText:   text.Truncate(item.Aisle, 64),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		GraceDays:   strconv.Itoa(item.GraceDays),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingRequestViews(items []*ListingRequest) []*ListingRequestView {
	views := []*ListingRequestView{}
	for _, item := range items {
		views = append(views, ToListingRequestView(item))
	}
	return views
}

func SumListingRequestView(view *ListingRequestView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedUpdatedAt), nil
}

// ListingRequestReport totals of listing requests by label.
type ListingRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingRequestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildListingRequestReport(title string, items []*ListingRequest, clockValue clock.Clock) *ListingRequestReport {
	groups := collections.GroupBy(items, func(entry *ListingRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingRequest) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeListingRequestCode puts a listing request code in its canonical LR- form.
func NormalizeListingRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LR-") {
		return clean
	}
	return fmt.Sprintf("LR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
