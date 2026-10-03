package preference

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

// ListingQualityBundleStatus where a listing quality bundle is in its life cycle.
type ListingQualityBundleStatus string

const (
	ListingQualityBundleStatusPlanned    ListingQualityBundleStatus = "planned"
	ListingQualityBundleStatusScheduled  ListingQualityBundleStatus = "scheduled"
	ListingQualityBundleStatusInProgress ListingQualityBundleStatus = "in_progress"
	ListingQualityBundleStatusCompleted  ListingQualityBundleStatus = "completed"
	ListingQualityBundleStatusCancelled  ListingQualityBundleStatus = "cancelled"
)

// ListingQualityBundle is the record of a listing quality bundle and its current status.
type ListingQualityBundle struct {
	Code     string
	Title    string
	Brand    string
	Checksum string
	Sequence int
	Status   ListingQualityBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityBundle) IsTerminal() bool {
	switch l.Status {
	case ListingQualityBundleStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityBundle) CanMoveTo(next ListingQualityBundleStatus) bool {
	switch l.Status {
	case ListingQualityBundleStatusPlanned:
		switch next {
		case ListingQualityBundleStatusInProgress, ListingQualityBundleStatusCancelled:
			return true
		}
		return false
	case ListingQualityBundleStatusScheduled:
		switch next {
		case ListingQualityBundleStatusInProgress:
			return true
		}
		return false
	case ListingQualityBundleStatusInProgress:
		return next == ListingQualityBundleStatusCompleted
	case ListingQualityBundleStatusCompleted:
		switch next {
		case ListingQualityBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityBundle) MoveTo(next ListingQualityBundleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality bundle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityBundle) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingQualityBundle) MeasuredValue() float64 {
	return float64(l.Sequence)
}

func (l *ListingQualityBundle) Copy() *ListingQualityBundle {
	return &ListingQualityBundle{
		Code:     l.Code,
		Title:    l.Title,
		Brand:    l.Brand,
		Checksum: l.Checksum,
		Sequence: l.Sequence,
		Status:   l.Status,
	}
}

func (l *ListingQualityBundle) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualityBundle starts a listing quality bundle in status planned.
func NewListingQualityBundle(code string, title string) *ListingQualityBundle {
	return &ListingQualityBundle{
		Code:     code,
		Title:    title,
		Brand:    "",
		Checksum: "",
		Sequence: 0,
		Status:   ListingQualityBundleStatusPlanned,
	}
}

// ListingQualityBundleRule is a rule a listing quality bundle must pass. Check returns its problems, or none.
type ListingQualityBundleRule interface {
	Check(item *ListingQualityBundle) []string
}

type ListingQualityBundleBrandLengthRule struct {
	MaxLength int
}

var _ ListingQualityBundleRule = (*ListingQualityBundleBrandLengthRule)(nil)

func (l *ListingQualityBundleBrandLengthRule) Check(item *ListingQualityBundle) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityBundleRequiredChecksumRule struct {
	Message string
}

var _ ListingQualityBundleRule = (*ListingQualityBundleRequiredChecksumRule)(nil)

func (l *ListingQualityBundleRequiredChecksumRule) Check(item *ListingQualityBundle) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityBundleRequiredBrandRule struct {
	Message string
}

var _ ListingQualityBundleRule = (*ListingQualityBundleRequiredBrandRule)(nil)

func (l *ListingQualityBundleRequiredBrandRule) Check(item *ListingQualityBundle) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityBundleValidator runs every rule of a listing quality bundle.
type ListingQualityBundleValidator struct {
	Rules []ListingQualityBundleRule
}

func (l *ListingQualityBundleValidator) Validate(item *ListingQualityBundle) []string {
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

func (l *ListingQualityBundleValidator) RequireValid(item *ListingQualityBundle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityBundleValidator) ValidateAll(items []*ListingQualityBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityBundleValidator() *ListingQualityBundleValidator {
	return &ListingQualityBundleValidator{
		Rules: []ListingQualityBundleRule{
			&ListingQualityBundleBrandLengthRule{MaxLength: 32},
			&ListingQualityBundleRequiredChecksumRule{Message: "listing quality bundle needs a value"},
			&ListingQualityBundleRequiredBrandRule{Message: "listing quality bundle needs this field"},
		},
	}
}

// ListingQualityBundleStore keeps listing quality bundles by code.
type ListingQualityBundleStore interface {
	Find(code string) (*ListingQualityBundle, bool)
	Save(item *ListingQualityBundle)
	Remove(code string) bool
	List() []*ListingQualityBundle
}

// MemoryListingQualityBundleStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityBundleStore struct {
	Items map[string]*ListingQualityBundle
	Order []string
}

var _ ListingQualityBundleStore = (*MemoryListingQualityBundleStore)(nil)

func (m *MemoryListingQualityBundleStore) Find(code string) (*ListingQualityBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityBundleStore) Save(item *ListingQualityBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityBundleStore) Remove(code string) bool {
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

func (m *MemoryListingQualityBundleStore) List() []*ListingQualityBundle {
	out := []*ListingQualityBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityBundleStore() ListingQualityBundleStore {
	return &MemoryListingQualityBundleStore{Items: map[string]*ListingQualityBundle{}, Order: []string{}}
}

// CachedListingQualityBundleStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityBundleStore struct {
	Inner  ListingQualityBundleStore
	Cache  *cache.TTLCache[*ListingQualityBundle]
	Hits   int
	Misses int
}

var _ ListingQualityBundleStore = (*CachedListingQualityBundleStore)(nil)

func (c *CachedListingQualityBundleStore) Find(code string) (*ListingQualityBundle, bool) {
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

func (c *CachedListingQualityBundleStore) Save(item *ListingQualityBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityBundleStore) List() []*ListingQualityBundle {
	return c.Inner.List()
}

func NewCachedListingQualityBundleStore(inner ListingQualityBundleStore, ttl int, clockValue clock.Clock) ListingQualityBundleStore {
	return &CachedListingQualityBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityBundleQuery selects listing quality bundles. Empty fields match all.
type ListingQualityBundleQuery struct {
	Title       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityBundleQuery) Matches(item *ListingQualityBundle) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityBundleQuery) Apply(items []*ListingQualityBundle) []*ListingQualityBundle {
	matched := collections.Filter(items, func(candidate *ListingQualityBundle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityBundles(store ListingQualityBundleStore, query *ListingQualityBundleQuery) []*ListingQualityBundle {
	return query.Apply(store.List())
}

// ListingQualityBundleFactor is one step of the listing quality bundle calculation.
type ListingQualityBundleFactor interface {
	Describe() string
	Adjust(item *ListingQualityBundle, value float64) float64
}

type FlaggedListingQualityBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityBundleFactor = (*FlaggedListingQualityBundleAdjuster)(nil)

func (f *FlaggedListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityBundleAdjuster) Adjust(item *ListingQualityBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapListingQualityBundleAdjuster struct {
	Cap float64
}

var _ ListingQualityBundleFactor = (*CapListingQualityBundleAdjuster)(nil)

func (c *CapListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityBundleAdjuster) Adjust(item *ListingQualityBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TitleListingQualityBundleAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityBundleFactor = (*TitleListingQualityBundleAdjuster)(nil)

func (tlqba *TitleListingQualityBundleAdjuster) Describe() string {
	return "by title"
}

func (tlqba *TitleListingQualityBundleAdjuster) Adjust(item *ListingQualityBundle, value float64) float64 {
	factor, ok := tlqba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingQualityBundleEngine runs the listing quality bundle steps in order and keeps a trace of each.
type ListingQualityBundleEngine struct {
	Steps   []ListingQualityBundleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityBundleEngine) Evaluate(item *ListingQualityBundle) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityBundleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityBundleEngine) EvaluateAll(items []*ListingQualityBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityBundleEngine(flagsValue *flags.Registry) *ListingQualityBundleEngine {
	return &ListingQualityBundleEngine{
		Steps: []ListingQualityBundleFactor{
			&FlaggedListingQualityBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-bundle-weighted",
				Percent: -4.4,
			},
			&CapListingQualityBundleAdjuster{Cap: 4795.0},
			&TitleListingQualityBundleAdjuster{Factors: map[string]float64{"online": 0.7}},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 88722.9,
	}
}

// ListingQualityBundleView how screens and exports show a listing quality bundle.
type ListingQualityBundleView struct {
	Code        string
	TitleText   string
	Brand       string
	Checksum    string
	Sequence    string
	StatusLabel string
}

func ToListingQualityBundleView(item *ListingQualityBundle) *ListingQualityBundleView {
	return &ListingQualityBundleView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 40),
		Brand:       text.Truncate(item.Brand, 40),
		Checksum:    item.Checksum,
		Sequence:    strconv.Itoa(item.Sequence),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityBundleViews(items []*ListingQualityBundle) []*ListingQualityBundleView {
	views := []*ListingQualityBundleView{}
	for _, item := range items {
		views = append(views, ToListingQualityBundleView(item))
	}
	return views
}

func SumListingQualityBundleView(view *ListingQualityBundleView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedSequence), nil
}

// ListingQualityBundleReport totals of listing quality bundles by title.
type ListingQualityBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityBundleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildListingQualityBundleReport(title string, items []*ListingQualityBundle, clockValue clock.Clock) *ListingQualityBundleReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityBundle) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityBundleService moves listing quality bundles through their life cycle and keeps a journal of
// what it did.
type ListingQualityBundleService struct {
	Store     ListingQualityBundleStore
	Validator *ListingQualityBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityBundleEngine
}

func (l *ListingQualityBundleService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityBundleService) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality bundle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityBundleService) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality bundle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityBundleService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality bundle %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityBundleService) Audit(cutoff int) int {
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

func NewListingQualityBundleService(store ListingQualityBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingQualityBundleService {
	return &ListingQualityBundleService{
		Store:     store,
		Validator: DefaultListingQualityBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityBundleEngine(flagsValue),
	}
}

// NormalizeListingQualityBundleCode puts a listing quality bundle code in its canonical LQB- form.
func NormalizeListingQualityBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQB-") {
		return clean
	}
	return fmt.Sprintf("LQB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyListingQualityBundle names the band a listing quality bundle score falls in.
func ClassifyListingQualityBundle(score float64) string {
	if score < 43.8 {
		return "medium"
	}
	if score < 72.5 {
		return "watch"
	}
	if score < 77.7 {
		return "high"
	}
	if score < 83.0 {
		return "low"
	}
	return "critical"
}
