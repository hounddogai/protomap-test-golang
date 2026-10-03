package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistNoticeStatus where a wishlist notice is in its life cycle.
type WishlistNoticeStatus string

const (
	WishlistNoticeStatusOpen     WishlistNoticeStatus = "open"
	WishlistNoticeStatusInReview WishlistNoticeStatus = "in_review"
	WishlistNoticeStatusResolved WishlistNoticeStatus = "resolved"
	WishlistNoticeStatusReopened WishlistNoticeStatus = "reopened"
	WishlistNoticeStatusArchived WishlistNoticeStatus = "archived"
)

// WishlistNotice is one wishlist notice, with what the planners need to act on it.
type WishlistNotice struct {
	Code       string
	Name       string
	Locale     string
	StoreID    string
	Ceiling    float64
	WindowDays int
	Attempts   int
	Status     WishlistNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistNotice) IsTerminal() bool {
	switch w.Status {
	case WishlistNoticeStatusArchived:
		return true
	}
	return false
}

func (w *WishlistNotice) CanMoveTo(next WishlistNoticeStatus) bool {
	switch w.Status {
	case WishlistNoticeStatusOpen:
		switch next {
		case WishlistNoticeStatusArchived:
			return true
		}
		return false
	case WishlistNoticeStatusInReview:
		return next == WishlistNoticeStatusReopened
	case WishlistNoticeStatusResolved:
		switch next {
		case WishlistNoticeStatusReopened:
			return true
		}
		return false
	case WishlistNoticeStatusReopened:
		switch next {
		case WishlistNoticeStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistNotice) MoveTo(next WishlistNoticeStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist notice %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistNotice) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Name)
}

func (w *WishlistNotice) EffectiveExposure() float64 {
	return math.Round(w.Ceiling*float64(w.Attempts)*100) / 100
}

func (w *WishlistNotice) Copy() *WishlistNotice {
	return &WishlistNotice{
		Code:       w.Code,
		Name:       w.Name,
		Locale:     w.Locale,
		StoreID:    w.StoreID,
		Ceiling:    w.Ceiling,
		WindowDays: w.WindowDays,
		Attempts:   w.Attempts,
		Status:     w.Status,
	}
}

func (w *WishlistNotice) GroupKey() string {
	return text.Normalize(w.Locale)
}

// NewWishlistNotice starts a wishlist notice in status open.
func NewWishlistNotice(code string, name string) *WishlistNotice {
	return &WishlistNotice{
		Code:       code,
		Name:       name,
		Locale:     "",
		StoreID:    "",
		Ceiling:    0.0,
		WindowDays: 0,
		Attempts:   0,
		Status:     WishlistNoticeStatusOpen,
	}
}

// WishlistNoticeRule is a rule a wishlist notice must pass. Check returns its problems, or none.
type WishlistNoticeRule interface {
	Check(item *WishlistNotice) []string
}

type WishlistNoticeRequiredCodeRule struct {
	Message string
}

var _ WishlistNoticeRule = (*WishlistNoticeRequiredCodeRule)(nil)

func (w *WishlistNoticeRequiredCodeRule) Check(item *WishlistNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistNoticeRequiredNameRule struct {
	Message string
}

var _ WishlistNoticeRule = (*WishlistNoticeRequiredNameRule)(nil)

func (w *WishlistNoticeRequiredNameRule) Check(item *WishlistNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistNoticeLocaleLengthRule struct {
	MaxLength int
}

var _ WishlistNoticeRule = (*WishlistNoticeLocaleLengthRule)(nil)

func (w *WishlistNoticeLocaleLengthRule) Check(item *WishlistNotice) []string {
	size := len(item.Locale)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistNoticeValidator runs every rule of a wishlist notice.
type WishlistNoticeValidator struct {
	Rules []WishlistNoticeRule
}

func (w *WishlistNoticeValidator) Validate(item *WishlistNotice) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistNoticeValidator) RequireValid(item *WishlistNotice) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistNoticeValidator) ValidateAll(items []*WishlistNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistNoticeValidator() *WishlistNoticeValidator {
	return &WishlistNoticeValidator{
		Rules: []WishlistNoticeRule{
			&WishlistNoticeRequiredCodeRule{Message: "wishlist notice needs this field"},
			&WishlistNoticeRequiredNameRule{Message: "wishlist notice needs an entry"},
			&WishlistNoticeLocaleLengthRule{MaxLength: 3600},
		},
	}
}

// WishlistNoticeStore keeps wishlist notices by code.
type WishlistNoticeStore interface {
	Find(code string) (*WishlistNotice, bool)
	Save(item *WishlistNotice)
	Remove(code string) bool
	List() []*WishlistNotice
}

// MemoryWishlistNoticeStore keeps records in memory, in the order they were first saved.
type MemoryWishlistNoticeStore struct {
	Items map[string]*WishlistNotice
	Order []string
}

var _ WishlistNoticeStore = (*MemoryWishlistNoticeStore)(nil)

func (m *MemoryWishlistNoticeStore) Find(code string) (*WishlistNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistNoticeStore) Save(item *WishlistNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistNoticeStore) Remove(code string) bool {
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

func (m *MemoryWishlistNoticeStore) List() []*WishlistNotice {
	out := []*WishlistNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistNoticeStore() WishlistNoticeStore {
	return &MemoryWishlistNoticeStore{Items: map[string]*WishlistNotice{}, Order: []string{}}
}

// CachedWishlistNoticeStore serves reads from a short-lived cache in front of another store.
type CachedWishlistNoticeStore struct {
	Inner  WishlistNoticeStore
	Cache  *cache.TTLCache[*WishlistNotice]
	Hits   int
	Misses int
}

var _ WishlistNoticeStore = (*CachedWishlistNoticeStore)(nil)

func (c *CachedWishlistNoticeStore) Find(code string) (*WishlistNotice, bool) {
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

func (c *CachedWishlistNoticeStore) Save(item *WishlistNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistNoticeStore) List() []*WishlistNotice {
	return c.Inner.List()
}

func NewCachedWishlistNoticeStore(inner WishlistNoticeStore, ttl int, clockValue clock.Clock) WishlistNoticeStore {
	return &CachedWishlistNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistNoticeQuery selects wishlist notices. Empty fields match all.
type WishlistNoticeQuery struct {
	Locale     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (w *WishlistNoticeQuery) Matches(item *WishlistNotice) bool {
	if w.Locale != "" && text.Normalize(item.Locale) != text.Normalize(w.Locale) {
		return false
	}
	if item.Ceiling < w.MinCeiling {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistNoticeQuery) Apply(items []*WishlistNotice) []*WishlistNotice {
	matched := collections.Filter(items, func(candidate *WishlistNotice) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistNotices(store WishlistNoticeStore, query *WishlistNoticeQuery) []*WishlistNotice {
	return query.Apply(store.List())
}

// WishlistNoticeView how screens and exports show a wishlist notice.
type WishlistNoticeView struct {
	CodeText     string
	NameText     string
	LocaleText   string
	StoreID      string
	CeilingText  string
	WindowDays   string
	AttemptsText string
	StatusLabel  string
}

func ToWishlistNoticeView(item *WishlistNotice) *WishlistNoticeView {
	return &WishlistNoticeView{
		CodeText:     item.Code,
		NameText:     text.Truncate(item.Name, 64),
		LocaleText:   item.Locale,
		StoreID:      item.StoreID,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		WindowDays:   strconv.Itoa(item.WindowDays),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistNoticeViews(items []*WishlistNotice) []*WishlistNoticeView {
	views := []*WishlistNoticeView{}
	for _, item := range items {
		views = append(views, ToWishlistNoticeView(item))
	}
	return views
}

func SumWishlistNoticeView(view *WishlistNoticeView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedCeiling + float64(parsedWindowDays) + float64(parsedAttempts), nil
}

// WishlistNoticeReport totals of wishlist notices by locale.
type WishlistNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistNoticeReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistNoticeReport(title string, items []*WishlistNotice, clockValue clock.Clock) *WishlistNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &WishlistNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistNoticeCoordinator moves wishlist notices through their life cycle and keeps a journal of what it
// did.
type WishlistNoticeCoordinator struct {
	Store     WishlistNoticeStore
	Validator *WishlistNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistNoticeCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistNoticeCoordinator) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist notice %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistNoticeStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WishlistNoticeCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist notice %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistNoticeStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WishlistNoticeCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWishlistNoticeCoordinator(store WishlistNoticeStore, clockValue clock.Clock) *WishlistNoticeCoordinator {
	return &WishlistNoticeCoordinator{
		Store:     store,
		Validator: DefaultWishlistNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyWishlistNotice names the band a wishlist notice score falls in.
func ClassifyWishlistNotice(score float64) string {
	if score < 21.8 {
		return "ok"
	}
	if score < 34.0 {
		return "elevated"
	}
	if score < 93.1 {
		return "low"
	}
	return "high"
}

func WishlistNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
