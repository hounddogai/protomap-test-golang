package segment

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

// ListingWindowStatus where a listing window is in its life cycle.
type ListingWindowStatus string

const (
	ListingWindowStatusProposed  ListingWindowStatus = "proposed"
	ListingWindowStatusApproved  ListingWindowStatus = "approved"
	ListingWindowStatusRejected  ListingWindowStatus = "rejected"
	ListingWindowStatusWithdrawn ListingWindowStatus = "withdrawn"
)

// ListingWindow is a listing window. Its code is unique within a tenant.
type ListingWindow struct {
	Code         string
	Title        string
	Ratio        float64
	Attempts     int
	ReorderPoint int
	Rate         float64
	Description  string
	Status       ListingWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingWindow) IsTerminal() bool {
	switch l.Status {
	case ListingWindowStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingWindow) CanMoveTo(next ListingWindowStatus) bool {
	switch l.Status {
	case ListingWindowStatusProposed:
		switch next {
		case ListingWindowStatusApproved:
			return true
		}
		return false
	case ListingWindowStatusApproved:
		switch next {
		case ListingWindowStatusRejected, ListingWindowStatusWithdrawn:
			return true
		}
		return false
	case ListingWindowStatusRejected:
		switch next {
		case ListingWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingWindow) MoveTo(next ListingWindowStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing window %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingWindow) Label() string {
	return fmt.Sprintf("%v %v", "listing window", l.Code)
}

func (l *ListingWindow) AdjustedExposure() float64 {
	return math.Round((l.Rate+float64(l.Attempts))*100) / 100
}

func (l *ListingWindow) Copy() *ListingWindow {
	return &ListingWindow{
		Code:         l.Code,
		Title:        l.Title,
		Ratio:        l.Ratio,
		Attempts:     l.Attempts,
		ReorderPoint: l.ReorderPoint,
		Rate:         l.Rate,
		Description:  l.Description,
		Status:       l.Status,
	}
}

func (l *ListingWindow) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingWindow starts a listing window in status proposed.
func NewListingWindow(code string, title string) *ListingWindow {
	return &ListingWindow{
		Code:         code,
		Title:        title,
		Ratio:        0.0,
		Attempts:     0,
		ReorderPoint: 0,
		Rate:         0.0,
		Description:  "",
		Status:       ListingWindowStatusProposed,
	}
}

// ListingWindowRule is a rule a listing window must pass. Check returns its problems, or none.
type ListingWindowRule interface {
	Check(item *ListingWindow) []string
}

type ListingWindowRequiredDescriptionRule struct {
	Message string
}

var _ ListingWindowRule = (*ListingWindowRequiredDescriptionRule)(nil)

func (l *ListingWindowRequiredDescriptionRule) Check(item *ListingWindow) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingWindowTitleLengthRule struct {
	MaxLength int
}

var _ ListingWindowRule = (*ListingWindowTitleLengthRule)(nil)

func (l *ListingWindowTitleLengthRule) Check(item *ListingWindow) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingWindowCodePrefixRule struct {
	Prefix string
}

var _ ListingWindowRule = (*ListingWindowCodePrefixRule)(nil)

func (l *ListingWindowCodePrefixRule) Check(item *ListingWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingWindowRequiredTitleRule struct {
	Message string
}

var _ ListingWindowRule = (*ListingWindowRequiredTitleRule)(nil)

func (l *ListingWindowRequiredTitleRule) Check(item *ListingWindow) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingWindowValidator runs every rule of a listing window.
type ListingWindowValidator struct {
	Rules []ListingWindowRule
}

func (l *ListingWindowValidator) Validate(item *ListingWindow) []string {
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

func (l *ListingWindowValidator) RequireValid(item *ListingWindow) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingWindowValidator) ValidateAll(items []*ListingWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingWindowValidator() *ListingWindowValidator {
	return &ListingWindowValidator{
		Rules: []ListingWindowRule{
			&ListingWindowRequiredDescriptionRule{Message: "listing window needs an entry"},
			&ListingWindowTitleLengthRule{MaxLength: 255},
			&ListingWindowCodePrefixRule{Prefix: "OPS"},
			&ListingWindowRequiredTitleRule{Message: "listing window needs a value"},
		},
	}
}

// ListingWindowStore keeps listing windows by code.
type ListingWindowStore interface {
	Find(code string) (*ListingWindow, bool)
	Save(item *ListingWindow)
	Remove(code string) bool
	List() []*ListingWindow
}

// MemoryListingWindowStore keeps records in memory, in the order they were first saved.
type MemoryListingWindowStore struct {
	Items map[string]*ListingWindow
	Order []string
}

var _ ListingWindowStore = (*MemoryListingWindowStore)(nil)

func (m *MemoryListingWindowStore) Find(code string) (*ListingWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingWindowStore) Save(item *ListingWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingWindowStore) Remove(code string) bool {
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

func (m *MemoryListingWindowStore) List() []*ListingWindow {
	out := []*ListingWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingWindowStore() ListingWindowStore {
	return &MemoryListingWindowStore{Items: map[string]*ListingWindow{}, Order: []string{}}
}

// CachedListingWindowStore serves reads from a short-lived cache in front of another store.
type CachedListingWindowStore struct {
	Inner  ListingWindowStore
	Cache  *cache.TTLCache[*ListingWindow]
	Hits   int
	Misses int
}

var _ ListingWindowStore = (*CachedListingWindowStore)(nil)

func (c *CachedListingWindowStore) Find(code string) (*ListingWindow, bool) {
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

func (c *CachedListingWindowStore) Save(item *ListingWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingWindowStore) List() []*ListingWindow {
	return c.Inner.List()
}

func NewCachedListingWindowStore(inner ListingWindowStore, ttl int, clockValue clock.Clock) ListingWindowStore {
	return &CachedListingWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingWindowQuery selects listing windows. Empty fields match all.
type ListingWindowQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *ListingWindowQuery) Matches(item *ListingWindow) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingWindowQuery) Apply(items []*ListingWindow) []*ListingWindow {
	matched := collections.Filter(items, func(candidate *ListingWindow) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingWindows(store ListingWindowStore, query *ListingWindowQuery) []*ListingWindow {
	return query.Apply(store.List())
}

// ListingWindowFactor is one step of the listing window calculation.
type ListingWindowFactor interface {
	Describe() string
	Adjust(item *ListingWindow, value float64) float64
}

type TieredListingWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingWindowFactor = (*TieredListingWindowAdjuster)(nil)

func (tlwa *TieredListingWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlwa.Bounds))
}

func (tlwa *TieredListingWindowAdjuster) Adjust(item *ListingWindow, value float64) float64 {
	for index := range len(tlwa.Bounds) {
		if value <= tlwa.Bounds[index] && index < len(tlwa.Rates) {
			return value * tlwa.Rates[index]
		}
	}
	return value
}

type CapListingWindowAdjuster struct {
	Cap float64
}

var _ ListingWindowFactor = (*CapListingWindowAdjuster)(nil)

func (c *CapListingWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingWindowAdjuster) Adjust(item *ListingWindow, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingListingWindowAdjuster struct {
	Step float64
}

var _ ListingWindowFactor = (*RoundingListingWindowAdjuster)(nil)

func (r *RoundingListingWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingWindowAdjuster) Adjust(item *ListingWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedListingWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingWindowFactor = (*FlaggedListingWindowAdjuster)(nil)

func (f *FlaggedListingWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingWindowAdjuster) Adjust(item *ListingWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentListingWindowAdjuster struct {
	Percent float64
}

var _ ListingWindowFactor = (*PercentListingWindowAdjuster)(nil)

func (p *PercentListingWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingWindowAdjuster) Adjust(item *ListingWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingWindowEngine runs the listing window steps in order and keeps a trace of each.
type ListingWindowEngine struct {
	Steps   []ListingWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingWindowEngine) Run(item *ListingWindow) float64 {
	current := item.AdjustedExposure()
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

func (l *ListingWindowEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingWindowEngine) EvaluateAll(items []*ListingWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingWindowEngine(flagsValue *flags.Registry) *ListingWindowEngine {
	return &ListingWindowEngine{
		Steps: []ListingWindowFactor{
			&TieredListingWindowAdjuster{
				Bounds: []float64{1732.0, 7846.0, 9216.0, 9293.0},
				Rates:  []float64{0.83, 0.94, 1.14, 0.84},
			},
			&CapListingWindowAdjuster{Cap: 22120.0},
			&RoundingListingWindowAdjuster{Step: 0.05},
			&FlaggedListingWindowAdjuster{Flags: flagsValue, Flag: "listing-window-strict", Percent: 4.2},
			&PercentListingWindowAdjuster{Percent: 14.4},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 7047.5,
	}
}

// ListingWindowView how screens and exports show a listing window.
type ListingWindowView struct {
	Code            string
	Title           string
	Ratio           string
	Attempts        string
	ReorderPoint    string
	Rate            string
	DescriptionText string
	StatusLabel     string
}

func ToListingWindowView(item *ListingWindow) *ListingWindowView {
	return &ListingWindowView{
		Code:            item.Code,
		Title:           text.Truncate(item.Title, 120),
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Attempts:        strconv.Itoa(item.Attempts),
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		Rate:            strconv.FormatFloat(item.Rate, 'f', 2, 64),
		DescriptionText: text.Truncate(item.Description, 120),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToListingWindowViews(items []*ListingWindow) []*ListingWindowView {
	views := []*ListingWindowView{}
	for _, item := range items {
		views = append(views, ToListingWindowView(item))
	}
	return views
}

func SumListingWindowView(view *ListingWindowView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedRatio + float64(parsedAttempts) + float64(parsedReorderPoint), nil
}

// ListingWindowReport totals of listing windows by title.
type ListingWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingWindowReport) Render() string {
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

func BuildListingWindowReport(title string, items []*ListingWindow, clockValue clock.Clock) *ListingWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &ListingWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingWindowService moves listing windows through their life cycle and keeps a journal of what it did.
type ListingWindowService struct {
	Store     ListingWindowStore
	Validator *ListingWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingWindowEngine
}

func (l *ListingWindowService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingWindowService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing window %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingWindowStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *ListingWindowService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing window %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingWindowStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *ListingWindowService) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing window %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingWindowService) Scan(cutoff int) int {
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

func NewListingWindowService(store ListingWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingWindowService {
	return &ListingWindowService{
		Store:     store,
		Validator: DefaultListingWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingWindowEngine(flagsValue),
	}
}

func ListingWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeListingWindowCode puts a listing window code in its canonical LW- form.
func NormalizeListingWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LW-") {
		return clean
	}
	return fmt.Sprintf("LW-%v", strings.ReplaceAll(clean, " ", "-"))
}
