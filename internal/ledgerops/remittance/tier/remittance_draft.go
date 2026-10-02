package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceDraftStatus where a remittance draft is in its life cycle.
type RemittanceDraftStatus string

const (
	RemittanceDraftStatusRequested RemittanceDraftStatus = "requested"
	RemittanceDraftStatusGranted   RemittanceDraftStatus = "granted"
	RemittanceDraftStatusRevoked   RemittanceDraftStatus = "revoked"
	RemittanceDraftStatusExpired   RemittanceDraftStatus = "expired"
)

// RemittanceDraft is one remittance draft, with what the planners need to act on it.
type RemittanceDraft struct {
	Code      string
	Title     string
	Discount  float64
	Active    bool
	PromoCode string
	Aisle     string
	Currency  string
	Checksum  string
	Status    RemittanceDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceDraft) IsTerminal() bool {
	switch r.Status {
	case RemittanceDraftStatusExpired:
		return true
	}
	return false
}

func (r *RemittanceDraft) CanMoveTo(next RemittanceDraftStatus) bool {
	switch r.Status {
	case RemittanceDraftStatusRequested:
		switch next {
		case RemittanceDraftStatusGranted, RemittanceDraftStatusRevoked:
			return true
		}
		return false
	case RemittanceDraftStatusGranted:
		switch next {
		case RemittanceDraftStatusRevoked, RemittanceDraftStatusExpired:
			return true
		}
		return false
	case RemittanceDraftStatusRevoked:
		switch next {
		case RemittanceDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceDraft) MoveTo(next RemittanceDraftStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance draft %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceDraft) Label() string {
	return fmt.Sprintf("%v %v", "remittance draft", r.Code)
}

func (r *RemittanceDraft) MeasuredValue() float64 {
	return r.Discount
}

func (r *RemittanceDraft) Copy() *RemittanceDraft {
	return &RemittanceDraft{
		Code:      r.Code,
		Title:     r.Title,
		Discount:  r.Discount,
		Active:    r.Active,
		PromoCode: r.PromoCode,
		Aisle:     r.Aisle,
		Currency:  r.Currency,
		Checksum:  r.Checksum,
		Status:    r.Status,
	}
}

func (r *RemittanceDraft) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRemittanceDraft starts a remittance draft in status requested.
func NewRemittanceDraft(code string, title string) *RemittanceDraft {
	return &RemittanceDraft{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		Active:    false,
		PromoCode: "",
		Aisle:     "",
		Currency:  "",
		Checksum:  "",
		Status:    RemittanceDraftStatusRequested,
	}
}

// RemittanceDraftRule is a rule a remittance draft must pass. Check returns its problems, or none.
type RemittanceDraftRule interface {
	Check(item *RemittanceDraft) []string
}

type RemittanceDraftCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceDraftRule = (*RemittanceDraftCodeLengthRule)(nil)

func (r *RemittanceDraftCodeLengthRule) Check(item *RemittanceDraft) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceDraftTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceDraftRule = (*RemittanceDraftTitleLengthRule)(nil)

func (r *RemittanceDraftTitleLengthRule) Check(item *RemittanceDraft) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceDraftRequiredPromoCodeRule struct {
	Message string
}

var _ RemittanceDraftRule = (*RemittanceDraftRequiredPromoCodeRule)(nil)

func (r *RemittanceDraftRequiredPromoCodeRule) Check(item *RemittanceDraft) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceDraftAisleLengthRule struct {
	MaxLength int
}

var _ RemittanceDraftRule = (*RemittanceDraftAisleLengthRule)(nil)

func (r *RemittanceDraftAisleLengthRule) Check(item *RemittanceDraft) []string {
	size := len(item.Aisle)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceDraftRequiredTitleRule struct {
	Message string
}

var _ RemittanceDraftRule = (*RemittanceDraftRequiredTitleRule)(nil)

func (r *RemittanceDraftRequiredTitleRule) Check(item *RemittanceDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceDraftAllowedCodeRule struct {
	Allowed []string
}

var _ RemittanceDraftRule = (*RemittanceDraftAllowedCodeRule)(nil)

func (r *RemittanceDraftAllowedCodeRule) Check(item *RemittanceDraft) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

// RemittanceDraftValidator runs every rule of a remittance draft.
type RemittanceDraftValidator struct {
	Rules []RemittanceDraftRule
}

func (r *RemittanceDraftValidator) Validate(item *RemittanceDraft) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceDraftValidator) RequireValid(item *RemittanceDraft) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceDraftValidator) ValidateAll(items []*RemittanceDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceDraftValidator() *RemittanceDraftValidator {
	return &RemittanceDraftValidator{
		Rules: []RemittanceDraftRule{
			&RemittanceDraftCodeLengthRule{MaxLength: 16},
			&RemittanceDraftTitleLengthRule{MaxLength: 80},
			&RemittanceDraftRequiredPromoCodeRule{Message: "remittance draft needs this field"},
			&RemittanceDraftAisleLengthRule{MaxLength: 1000},
			&RemittanceDraftRequiredTitleRule{Message: "remittance draft needs an entry"},
			&RemittanceDraftAllowedCodeRule{Allowed: []string{"lenient"}},
		},
	}
}

// RemittanceDraftStore keeps remittance drafts by code.
type RemittanceDraftStore interface {
	Find(code string) (*RemittanceDraft, bool)
	Save(item *RemittanceDraft)
	Remove(code string) bool
	List() []*RemittanceDraft
}

// MemoryRemittanceDraftStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceDraftStore struct {
	Items map[string]*RemittanceDraft
	Order []string
}

var _ RemittanceDraftStore = (*MemoryRemittanceDraftStore)(nil)

func (m *MemoryRemittanceDraftStore) Find(code string) (*RemittanceDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceDraftStore) Save(item *RemittanceDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceDraftStore) Remove(code string) bool {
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

func (m *MemoryRemittanceDraftStore) List() []*RemittanceDraft {
	out := []*RemittanceDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceDraftStore() RemittanceDraftStore {
	return &MemoryRemittanceDraftStore{Items: map[string]*RemittanceDraft{}, Order: []string{}}
}

// CachedRemittanceDraftStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceDraftStore struct {
	Inner  RemittanceDraftStore
	Cache  *cache.TTLCache[*RemittanceDraft]
	Hits   int
	Misses int
}

var _ RemittanceDraftStore = (*CachedRemittanceDraftStore)(nil)

func (c *CachedRemittanceDraftStore) Find(code string) (*RemittanceDraft, bool) {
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

func (c *CachedRemittanceDraftStore) Save(item *RemittanceDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceDraftStore) List() []*RemittanceDraft {
	return c.Inner.List()
}

func NewCachedRemittanceDraftStore(inner RemittanceDraftStore, ttl int, clockValue clock.Clock) RemittanceDraftStore {
	return &CachedRemittanceDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceDraftQuery selects remittance drafts. Empty fields match all.
type RemittanceDraftQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (r *RemittanceDraftQuery) Matches(item *RemittanceDraft) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Discount < r.MinDiscount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceDraftQuery) Apply(items []*RemittanceDraft) []*RemittanceDraft {
	matched := collections.Filter(items, func(candidate *RemittanceDraft) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceDrafts(store RemittanceDraftStore, query *RemittanceDraftQuery) []*RemittanceDraft {
	return query.Apply(store.List())
}

// RemittanceDraftAdjuster is one step of the remittance draft calculation.
type RemittanceDraftAdjuster interface {
	Describe() string
	Adjust(item *RemittanceDraft, value float64) float64
}

type RoundingRemittanceDraftAdjuster struct {
	Step float64
}

var _ RemittanceDraftAdjuster = (*RoundingRemittanceDraftAdjuster)(nil)

func (r *RoundingRemittanceDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceDraftAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRemittanceDraftAdjuster struct {
	Cap float64
}

var _ RemittanceDraftAdjuster = (*CapRemittanceDraftAdjuster)(nil)

func (c *CapRemittanceDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceDraftAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRemittanceDraftAdjuster struct {
	Percent float64
}

var _ RemittanceDraftAdjuster = (*PercentRemittanceDraftAdjuster)(nil)

func (p *PercentRemittanceDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceDraftAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRemittanceDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceDraftAdjuster = (*TieredRemittanceDraftAdjuster)(nil)

func (trda *TieredRemittanceDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trda.Bounds))
}

func (trda *TieredRemittanceDraftAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	for index := range len(trda.Bounds) {
		if value <= trda.Bounds[index] && index < len(trda.Rates) {
			return value * trda.Rates[index]
		}
	}
	return value
}

type FlaggedRemittanceDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceDraftAdjuster = (*FlaggedRemittanceDraftAdjuster)(nil)

func (f *FlaggedRemittanceDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceDraftAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RemittanceDraftDiscountOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceDraftAdjuster = (*RemittanceDraftDiscountOffsetAdjuster)(nil)

func (r *RemittanceDraftDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", r.Weight)
}

func (r *RemittanceDraftDiscountOffsetAdjuster) Adjust(item *RemittanceDraft, value float64) float64 {
	return value + item.Discount*r.Weight
}

// RemittanceDraftEngine runs the remittance draft steps in order and keeps a trace of each.
type RemittanceDraftEngine struct {
	Steps   []RemittanceDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceDraftEngine) Evaluate(item *RemittanceDraft) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceDraftEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceDraftEngine) EvaluateAll(items []*RemittanceDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceDraftEngine(flagsValue *flags.Registry) *RemittanceDraftEngine {
	return &RemittanceDraftEngine{
		Steps: []RemittanceDraftAdjuster{
			&RoundingRemittanceDraftAdjuster{Step: 1.0},
			&CapRemittanceDraftAdjuster{Cap: 15847.0},
			&PercentRemittanceDraftAdjuster{Percent: 4.6},
			&TieredRemittanceDraftAdjuster{Bounds: []float64{4876.0, 7537.0}, Rates: []float64{1.19, 1.0}},
			&FlaggedRemittanceDraftAdjuster{Flags: flagsValue, Flag: "remittance-draft-legacy", Percent: 5.1},
			&RemittanceDraftDiscountOffsetAdjuster{Weight: 0.91},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 83150.3,
	}
}

// RemittanceDraftReport totals of remittance drafts by title.
type RemittanceDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceDraftReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRemittanceDraftReport(title string, items []*RemittanceDraft, clockValue clock.Clock) *RemittanceDraftReport {
	groups := collections.GroupBy(items, func(entry *RemittanceDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceDraft) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceDraftService moves remittance drafts through their life cycle and keeps a journal of what it did.
type RemittanceDraftService struct {
	Store     RemittanceDraftStore
	Validator *RemittanceDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceDraftEngine
}

func (r *RemittanceDraftService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceDraftService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance draft %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *RemittanceDraftService) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance draft %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *RemittanceDraftService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance draft %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceDraftService) Sweep(cutoff int) int {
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

func NewRemittanceDraftService(store RemittanceDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceDraftService {
	return &RemittanceDraftService{
		Store:     store,
		Validator: DefaultRemittanceDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceDraftEngine(flagsValue),
	}
}

func RemittanceDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRemittanceDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RemittanceDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRemittanceDraftCode puts a remittance draft code in its canonical RD- form.
func NormalizeRemittanceDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RD-") {
		return clean
	}
	return fmt.Sprintf("RD-%v", strings.ReplaceAll(clean, " ", "-"))
}
