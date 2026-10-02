package digest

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

// FunnelRequestStatus where a funnel request is in its life cycle.
type FunnelRequestStatus string

const (
	FunnelRequestStatusOpen     FunnelRequestStatus = "open"
	FunnelRequestStatusInReview FunnelRequestStatus = "in_review"
	FunnelRequestStatusResolved FunnelRequestStatus = "resolved"
	FunnelRequestStatusReopened FunnelRequestStatus = "reopened"
	FunnelRequestStatusArchived FunnelRequestStatus = "archived"
)

// FunnelRequest is the record of a funnel request and its current status.
type FunnelRequest struct {
	Code         string
	Title        string
	ShelfCode    string
	Attempts     int
	UpdatedAt    int
	GraceDays    int
	ContactEmail string
	Status       FunnelRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelRequest) IsTerminal() bool {
	switch f.Status {
	case FunnelRequestStatusArchived:
		return true
	}
	return false
}

func (f *FunnelRequest) CanMoveTo(next FunnelRequestStatus) bool {
	switch f.Status {
	case FunnelRequestStatusOpen:
		switch next {
		case FunnelRequestStatusArchived:
			return true
		}
		return false
	case FunnelRequestStatusInReview:
		switch next {
		case FunnelRequestStatusReopened:
			return true
		}
		return false
	case FunnelRequestStatusResolved:
		switch next {
		case FunnelRequestStatusReopened, FunnelRequestStatusArchived:
			return true
		}
		return false
	case FunnelRequestStatusReopened:
		switch next {
		case FunnelRequestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelRequest) MoveTo(next FunnelRequestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel request %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelRequest) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Title)
}

func (f *FunnelRequest) NetLoad() float64 {
	return math.Round(float64(f.UpdatedAt)*float64(f.Attempts)*100) / 100
}

func (f *FunnelRequest) Copy() *FunnelRequest {
	return &FunnelRequest{
		Code:         f.Code,
		Title:        f.Title,
		ShelfCode:    f.ShelfCode,
		Attempts:     f.Attempts,
		UpdatedAt:    f.UpdatedAt,
		GraceDays:    f.GraceDays,
		ContactEmail: f.ContactEmail,
		Status:       f.Status,
	}
}

func (f *FunnelRequest) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelRequest starts a funnel request in status open.
func NewFunnelRequest(code string, title string) *FunnelRequest {
	return &FunnelRequest{
		Code:         code,
		Title:        title,
		ShelfCode:    "",
		Attempts:     0,
		UpdatedAt:    0,
		GraceDays:    0,
		ContactEmail: "",
		Status:       FunnelRequestStatusOpen,
	}
}

// FunnelRequestRule is a rule a funnel request must pass. Check returns its problems, or none.
type FunnelRequestRule interface {
	Check(item *FunnelRequest) []string
}

type FunnelRequestCodeLengthRule struct {
	MaxLength int
}

var _ FunnelRequestRule = (*FunnelRequestCodeLengthRule)(nil)

func (f *FunnelRequestCodeLengthRule) Check(item *FunnelRequest) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelRequestRequiredCodeRule struct {
	Message string
}

var _ FunnelRequestRule = (*FunnelRequestRequiredCodeRule)(nil)

func (f *FunnelRequestRequiredCodeRule) Check(item *FunnelRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelRequestCodePrefixRule struct {
	Prefix string
}

var _ FunnelRequestRule = (*FunnelRequestCodePrefixRule)(nil)

func (f *FunnelRequestCodePrefixRule) Check(item *FunnelRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelRequestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FunnelRequestRule = (*FunnelRequestAttemptsRangeRule)(nil)

func (f *FunnelRequestAttemptsRangeRule) Check(item *FunnelRequest) []string {
	value := item.Attempts
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelRequestValidator runs every rule of a funnel request.
type FunnelRequestValidator struct {
	Rules []FunnelRequestRule
}

func (f *FunnelRequestValidator) Validate(item *FunnelRequest) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelRequestValidator) RequireValid(item *FunnelRequest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelRequestValidator) ValidateAll(items []*FunnelRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelRequestValidator() *FunnelRequestValidator {
	return &FunnelRequestValidator{
		Rules: []FunnelRequestRule{
			&FunnelRequestCodeLengthRule{MaxLength: 80},
			&FunnelRequestRequiredCodeRule{Message: "funnel request needs this field"},
			&FunnelRequestCodePrefixRule{Prefix: "OPS"},
			&FunnelRequestAttemptsRangeRule{Min: 120, Max: 1000},
		},
	}
}

// FunnelRequestStore keeps funnel requests by code.
type FunnelRequestStore interface {
	Find(code string) (*FunnelRequest, bool)
	Save(item *FunnelRequest)
	Remove(code string) bool
	List() []*FunnelRequest
}

// MemoryFunnelRequestStore keeps records in memory, in the order they were first saved.
type MemoryFunnelRequestStore struct {
	Items map[string]*FunnelRequest
	Order []string
}

var _ FunnelRequestStore = (*MemoryFunnelRequestStore)(nil)

func (m *MemoryFunnelRequestStore) Find(code string) (*FunnelRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelRequestStore) Save(item *FunnelRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelRequestStore) Remove(code string) bool {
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

func (m *MemoryFunnelRequestStore) List() []*FunnelRequest {
	out := []*FunnelRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelRequestStore() FunnelRequestStore {
	return &MemoryFunnelRequestStore{Items: map[string]*FunnelRequest{}, Order: []string{}}
}

// CachedFunnelRequestStore serves reads from a short-lived cache in front of another store.
type CachedFunnelRequestStore struct {
	Inner  FunnelRequestStore
	Cache  *cache.TTLCache[*FunnelRequest]
	Hits   int
	Misses int
}

var _ FunnelRequestStore = (*CachedFunnelRequestStore)(nil)

func (c *CachedFunnelRequestStore) Find(code string) (*FunnelRequest, bool) {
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

func (c *CachedFunnelRequestStore) Save(item *FunnelRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelRequestStore) List() []*FunnelRequest {
	return c.Inner.List()
}

func NewCachedFunnelRequestStore(inner FunnelRequestStore, ttl int, clockValue clock.Clock) FunnelRequestStore {
	return &CachedFunnelRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelRequestQuery selects funnel requests. Empty fields match all.
type FunnelRequestQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (f *FunnelRequestQuery) Matches(item *FunnelRequest) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.GraceDays < f.MinGraceDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelRequestQuery) Apply(items []*FunnelRequest) []*FunnelRequest {
	matched := collections.Filter(items, func(candidate *FunnelRequest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelRequests(store FunnelRequestStore, query *FunnelRequestQuery) []*FunnelRequest {
	return query.Apply(store.List())
}

// FunnelRequestFactor is one step of the funnel request calculation.
type FunnelRequestFactor interface {
	Describe() string
	Adjust(item *FunnelRequest, value float64) float64
}

type FlaggedFunnelRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelRequestFactor = (*FlaggedFunnelRequestAdjuster)(nil)

func (f *FlaggedFunnelRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelRequestAdjuster) Adjust(item *FunnelRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFunnelRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelRequestFactor = (*TieredFunnelRequestAdjuster)(nil)

func (tfra *TieredFunnelRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfra.Bounds))
}

func (tfra *TieredFunnelRequestAdjuster) Adjust(item *FunnelRequest, value float64) float64 {
	for index := range len(tfra.Bounds) {
		if value <= tfra.Bounds[index] && index < len(tfra.Rates) {
			return value * tfra.Rates[index]
		}
	}
	return value
}

type TitleFunnelRequestAdjuster struct {
	Factors map[string]float64
}

var _ FunnelRequestFactor = (*TitleFunnelRequestAdjuster)(nil)

func (tfra *TitleFunnelRequestAdjuster) Describe() string {
	return "by title"
}

func (tfra *TitleFunnelRequestAdjuster) Adjust(item *FunnelRequest, value float64) float64 {
	factor, ok := tfra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FunnelRequestEngine runs the funnel request steps in order and keeps a trace of each.
type FunnelRequestEngine struct {
	Steps   []FunnelRequestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelRequestEngine) Run(item *FunnelRequest) float64 {
	current := item.NetLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelRequestEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelRequestEngine) EvaluateAll(items []*FunnelRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFunnelRequestEngine(flagsValue *flags.Registry) *FunnelRequestEngine {
	return &FunnelRequestEngine{
		Steps: []FunnelRequestFactor{
			&FlaggedFunnelRequestAdjuster{Flags: flagsValue, Flag: "funnel-request-weighted", Percent: 6.5},
			&TieredFunnelRequestAdjuster{Bounds: []float64{7786.0, 8996.0}, Rates: []float64{0.95, 1.04}},
			&TitleFunnelRequestAdjuster{
				Factors: map[string]float64{"retail": 1.23, "central": 1.34, "online": 0.71},
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 6496.6,
	}
}

// FunnelRequestReport totals of funnel requests by title.
type FunnelRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelRequestReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelRequestReport(title string, items []*FunnelRequest, clockValue clock.Clock) *FunnelRequestReport {
	groups := collections.GroupBy(items, func(entry *FunnelRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelRequest) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FunnelRequestService moves funnel requests through their life cycle and keeps a journal of what it did.
type FunnelRequestService struct {
	Store     FunnelRequestStore
	Validator *FunnelRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelRequestEngine
}

func (f *FunnelRequestService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelRequestService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel request %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelRequestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FunnelRequestService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel request %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelRequestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FunnelRequestService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel request %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelRequestService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelRequestService(store FunnelRequestStore, clockValue clock.Clock, flagsValue *flags.Registry) *FunnelRequestService {
	return &FunnelRequestService{
		Store:     store,
		Validator: DefaultFunnelRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelRequestEngine(flagsValue),
	}
}

func MergeFunnelRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeFunnelRequestCode puts a funnel request code in its canonical FR- form.
func NormalizeFunnelRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FR-") {
		return clean
	}
	return fmt.Sprintf("FR-%v", strings.ReplaceAll(clean, " ", "-"))
}
