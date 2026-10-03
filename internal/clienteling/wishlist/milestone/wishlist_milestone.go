// Package milestone holds the wishlist milestone records of clienteling's wishlist work, and the rules,
// stores, and calculations around them.
package milestone

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistMilestoneStatus where a wishlist milestone is in its life cycle.
type WishlistMilestoneStatus string

const (
	WishlistMilestoneStatusPlanned    WishlistMilestoneStatus = "planned"
	WishlistMilestoneStatusScheduled  WishlistMilestoneStatus = "scheduled"
	WishlistMilestoneStatusInProgress WishlistMilestoneStatus = "in_progress"
	WishlistMilestoneStatusCompleted  WishlistMilestoneStatus = "completed"
	WishlistMilestoneStatusCancelled  WishlistMilestoneStatus = "cancelled"
)

// WishlistMilestone is one wishlist milestone, with what the planners need to act on it.
type WishlistMilestone struct {
	Code         string
	Title        string
	Attributes   map[string]string
	Tags         []string
	Revision     int
	ContactEmail string
	StoreID      string
	Version      int
	Notes        string
	Region       string
	ShelfCode    string
	Status       WishlistMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistMilestone) IsTerminal() bool {
	switch w.Status {
	case WishlistMilestoneStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistMilestone) CanMoveTo(next WishlistMilestoneStatus) bool {
	switch w.Status {
	case WishlistMilestoneStatusPlanned:
		return next == WishlistMilestoneStatusInProgress || next == WishlistMilestoneStatusCompleted
	case WishlistMilestoneStatusScheduled:
		switch next {
		case WishlistMilestoneStatusInProgress, WishlistMilestoneStatusCompleted:
			return true
		}
		return false
	case WishlistMilestoneStatusInProgress:
		switch next {
		case WishlistMilestoneStatusCompleted, WishlistMilestoneStatusCancelled:
			return true
		}
		return false
	case WishlistMilestoneStatusCompleted:
		switch next {
		case WishlistMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistMilestone) MoveTo(next WishlistMilestoneStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist milestone %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Revision += 1
	return nil
}

func (w *WishlistMilestone) Label() string {
	return fmt.Sprintf("%v %v", "wishlist milestone", w.Code)
}

func (w *WishlistMilestone) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WishlistMilestone) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WishlistMilestone) AdjustedValue() float64 {
	return math.Round((float64(w.Revision)-float64(w.Version))*100) / 100
}

func (w *WishlistMilestone) Copy() *WishlistMilestone {
	return &WishlistMilestone{
		Code:         w.Code,
		Title:        w.Title,
		Attributes:   w.Attributes,
		Tags:         w.Tags,
		Revision:     w.Revision,
		ContactEmail: w.ContactEmail,
		StoreID:      w.StoreID,
		Version:      w.Version,
		Notes:        w.Notes,
		Region:       w.Region,
		ShelfCode:    w.ShelfCode,
		Status:       w.Status,
	}
}

func (w *WishlistMilestone) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWishlistMilestone starts a wishlist milestone in status planned.
func NewWishlistMilestone(code string, title string) *WishlistMilestone {
	return &WishlistMilestone{
		Code:         code,
		Title:        title,
		Attributes:   map[string]string{},
		Tags:         []string{},
		Revision:     0,
		ContactEmail: "",
		StoreID:      "",
		Version:      0,
		Notes:        "",
		Region:       "",
		ShelfCode:    "",
		Status:       WishlistMilestoneStatusPlanned,
	}
}

// WishlistMilestoneRule is a rule a wishlist milestone must pass. Check returns its problems, or none.
type WishlistMilestoneRule interface {
	Check(item *WishlistMilestone) []string
}

type WishlistMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ WishlistMilestoneRule = (*WishlistMilestoneCodeLengthRule)(nil)

func (w *WishlistMilestoneCodeLengthRule) Check(item *WishlistMilestone) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistMilestoneContactEmailLengthRule struct {
	MaxLength int
}

var _ WishlistMilestoneRule = (*WishlistMilestoneContactEmailLengthRule)(nil)

func (w *WishlistMilestoneContactEmailLengthRule) Check(item *WishlistMilestone) []string {
	size := len(item.ContactEmail)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistMilestoneVersionRangeRule struct {
	Min int
	Max int
}

var _ WishlistMilestoneRule = (*WishlistMilestoneVersionRangeRule)(nil)

func (w *WishlistMilestoneVersionRangeRule) Check(item *WishlistMilestone) []string {
	value := item.Version
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ WishlistMilestoneRule = (*WishlistMilestoneTitleLengthRule)(nil)

func (w *WishlistMilestoneTitleLengthRule) Check(item *WishlistMilestone) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistMilestoneRevisionRangeRule struct {
	Min int
	Max int
}

var _ WishlistMilestoneRule = (*WishlistMilestoneRevisionRangeRule)(nil)

func (w *WishlistMilestoneRevisionRangeRule) Check(item *WishlistMilestone) []string {
	value := item.Revision
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WishlistMilestoneValidator runs every rule of a wishlist milestone.
type WishlistMilestoneValidator struct {
	Rules []WishlistMilestoneRule
}

func (w *WishlistMilestoneValidator) Validate(item *WishlistMilestone) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistMilestoneValidator) RequireValid(item *WishlistMilestone) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistMilestoneValidator) ValidateAll(items []*WishlistMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistMilestoneValidator() *WishlistMilestoneValidator {
	return &WishlistMilestoneValidator{
		Rules: []WishlistMilestoneRule{
			&WishlistMilestoneCodeLengthRule{MaxLength: 120},
			&WishlistMilestoneContactEmailLengthRule{MaxLength: 255},
			&WishlistMilestoneVersionRangeRule{Min: 120, Max: 120},
			&WishlistMilestoneTitleLengthRule{MaxLength: 64},
			&WishlistMilestoneRevisionRangeRule{Min: 16, Max: 80},
		},
	}
}

// WishlistMilestoneStore keeps wishlist milestones by code.
type WishlistMilestoneStore interface {
	Find(code string) (*WishlistMilestone, bool)
	Save(item *WishlistMilestone)
	Remove(code string) bool
	List() []*WishlistMilestone
}

// MemoryWishlistMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryWishlistMilestoneStore struct {
	Items map[string]*WishlistMilestone
	Order []string
}

var _ WishlistMilestoneStore = (*MemoryWishlistMilestoneStore)(nil)

func (m *MemoryWishlistMilestoneStore) Find(code string) (*WishlistMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistMilestoneStore) Save(item *WishlistMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistMilestoneStore) Remove(code string) bool {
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

func (m *MemoryWishlistMilestoneStore) List() []*WishlistMilestone {
	out := []*WishlistMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistMilestoneStore() WishlistMilestoneStore {
	return &MemoryWishlistMilestoneStore{Items: map[string]*WishlistMilestone{}, Order: []string{}}
}

// CachedWishlistMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedWishlistMilestoneStore struct {
	Inner  WishlistMilestoneStore
	Cache  *cache.TTLCache[*WishlistMilestone]
	Hits   int
	Misses int
}

var _ WishlistMilestoneStore = (*CachedWishlistMilestoneStore)(nil)

func (c *CachedWishlistMilestoneStore) Find(code string) (*WishlistMilestone, bool) {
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

func (c *CachedWishlistMilestoneStore) Save(item *WishlistMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistMilestoneStore) List() []*WishlistMilestone {
	return c.Inner.List()
}

func NewCachedWishlistMilestoneStore(inner WishlistMilestoneStore, ttl int, clockValue clock.Clock) WishlistMilestoneStore {
	return &CachedWishlistMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistMilestoneQuery selects wishlist milestones. Empty fields match all.
type WishlistMilestoneQuery struct {
	Region     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (w *WishlistMilestoneQuery) Matches(item *WishlistMilestone) bool {
	if w.Region != "" && text.Normalize(item.Region) != text.Normalize(w.Region) {
		return false
	}
	if item.Version < w.MinVersion {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistMilestoneQuery) Apply(items []*WishlistMilestone) []*WishlistMilestone {
	matched := collections.Filter(items, func(candidate *WishlistMilestone) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistMilestones(store WishlistMilestoneStore, query *WishlistMilestoneQuery) []*WishlistMilestone {
	return query.Apply(store.List())
}

// WishlistMilestoneView how screens and exports show a wishlist milestone.
type WishlistMilestoneView struct {
	Code         string
	TitleText    string
	RevisionText string
	ContactEmail string
	StoreID      string
	Version      string
	Notes        string
	Region       string
	ShelfCode    string
	StatusLabel  string
}

func ToWishlistMilestoneView(item *WishlistMilestone) *WishlistMilestoneView {
	return &WishlistMilestoneView{
		Code:         item.Code,
		TitleText:    item.Title,
		RevisionText: strconv.Itoa(item.Revision),
		ContactEmail: item.ContactEmail,
		StoreID:      item.StoreID,
		Version:      strconv.Itoa(item.Version),
		Notes:        item.Notes,
		Region:       item.Region,
		ShelfCode:    text.Truncate(item.ShelfCode, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistMilestoneViews(items []*WishlistMilestone) []*WishlistMilestoneView {
	views := []*WishlistMilestoneView{}
	for _, item := range items {
		views = append(views, ToWishlistMilestoneView(item))
	}
	return views
}

func SumWishlistMilestoneView(view *WishlistMilestoneView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedRevision) + float64(parsedVersion), nil
}

// WishlistMilestoneManager moves wishlist milestones through their life cycle and keeps a journal of what it
// did.
type WishlistMilestoneManager struct {
	Store     WishlistMilestoneStore
	Validator *WishlistMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistMilestoneManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistMilestoneManager) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist milestone %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistMilestoneStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (w *WishlistMilestoneManager) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist milestone %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistMilestoneStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (w *WishlistMilestoneManager) Scan(cutoff int) int {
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

func NewWishlistMilestoneManager(store WishlistMilestoneStore, clockValue clock.Clock) *WishlistMilestoneManager {
	return &WishlistMilestoneManager{
		Store:     store,
		Validator: DefaultWishlistMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyWishlistMilestone names the band a wishlist milestone score falls in.
func ClassifyWishlistMilestone(score float64) string {
	if score < 67.4 {
		return "ok"
	}
	if score < 73.6 {
		return "minimal"
	}
	if score < 95.8 {
		return "high"
	}
	return "watch"
}

// ProbeWishlistMilestone runs the default retry policy against a probe that succeeds late.
func ProbeWishlistMilestone() int {
	policy := retry.DefaultPolicy("wishlist-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWishlistMilestoneCode puts a wishlist milestone code in its canonical WM- form.
func NormalizeWishlistMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WM-") {
		return clean
	}
	return fmt.Sprintf("WM-%v", strings.ReplaceAll(clean, " ", "-"))
}
