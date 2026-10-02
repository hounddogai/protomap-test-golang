// Package window holds the range review window records of assortment's range review work, and the rules,
// stores, and calculations around them.
package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewWindowStatus where a range review window is in its life cycle.
type RangeReviewWindowStatus string

const (
	RangeReviewWindowStatusCreated   RangeReviewWindowStatus = "created"
	RangeReviewWindowStatusValidated RangeReviewWindowStatus = "validated"
	RangeReviewWindowStatusPublished RangeReviewWindowStatus = "published"
	RangeReviewWindowStatusRetired   RangeReviewWindowStatus = "retired"
)

// RangeReviewWindow is a range review window. Its code is unique within a tenant.
type RangeReviewWindow struct {
	Code         string
	Title        string
	Sequence     int
	ContactEmail string
	Segment      string
	Capacity     int
	Tags         []string
	OwnerID      string
	Status       RangeReviewWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewWindow) IsTerminal() bool {
	switch r.Status {
	case RangeReviewWindowStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewWindow) CanMoveTo(next RangeReviewWindowStatus) bool {
	switch r.Status {
	case RangeReviewWindowStatusCreated:
		return next == RangeReviewWindowStatusValidated || next == RangeReviewWindowStatusPublished
	case RangeReviewWindowStatusValidated:
		return next == RangeReviewWindowStatusPublished || next == RangeReviewWindowStatusRetired
	case RangeReviewWindowStatusPublished:
		return next == RangeReviewWindowStatusRetired
	}
	return false
}

func (r *RangeReviewWindow) MoveTo(next RangeReviewWindowStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review window %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewWindow) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RangeReviewWindow) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RangeReviewWindow) EffectiveVolume() float64 {
	return math.Round((float64(r.Sequence)-float64(r.Capacity))*100) / 100
}

func (r *RangeReviewWindow) Copy() *RangeReviewWindow {
	return &RangeReviewWindow{
		Code:         r.Code,
		Title:        r.Title,
		Sequence:     r.Sequence,
		ContactEmail: r.ContactEmail,
		Segment:      r.Segment,
		Capacity:     r.Capacity,
		Tags:         r.Tags,
		OwnerID:      r.OwnerID,
		Status:       r.Status,
	}
}

func (r *RangeReviewWindow) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRangeReviewWindow starts a range review window in status created.
func NewRangeReviewWindow(code string, title string) *RangeReviewWindow {
	return &RangeReviewWindow{
		Code:         code,
		Title:        title,
		Sequence:     0,
		ContactEmail: "",
		Segment:      "",
		Capacity:     0,
		Tags:         []string{},
		OwnerID:      "",
		Status:       RangeReviewWindowStatusCreated,
	}
}

// RangeReviewWindowRule is a rule a range review window must pass. Check returns its problems, or none.
type RangeReviewWindowRule interface {
	Check(item *RangeReviewWindow) []string
}

type RangeReviewWindowTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewWindowRule = (*RangeReviewWindowTitleLengthRule)(nil)

func (r *RangeReviewWindowTitleLengthRule) Check(item *RangeReviewWindow) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewWindowCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewWindowRule = (*RangeReviewWindowCodeLengthRule)(nil)

func (r *RangeReviewWindowCodeLengthRule) Check(item *RangeReviewWindow) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewWindowCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewWindowRule = (*RangeReviewWindowCodePrefixRule)(nil)

func (r *RangeReviewWindowCodePrefixRule) Check(item *RangeReviewWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewWindowSequenceRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewWindowRule = (*RangeReviewWindowSequenceRangeRule)(nil)

func (r *RangeReviewWindowSequenceRangeRule) Check(item *RangeReviewWindow) []string {
	value := item.Sequence
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, r.Max))
	}
	return problems
}

// RangeReviewWindowValidator runs every rule of a range review window.
type RangeReviewWindowValidator struct {
	Rules []RangeReviewWindowRule
}

func (r *RangeReviewWindowValidator) Validate(item *RangeReviewWindow) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewWindowValidator) RequireValid(item *RangeReviewWindow) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewWindowValidator) ValidateAll(items []*RangeReviewWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewWindowValidator() *RangeReviewWindowValidator {
	return &RangeReviewWindowValidator{
		Rules: []RangeReviewWindowRule{
			&RangeReviewWindowTitleLengthRule{MaxLength: 86400},
			&RangeReviewWindowCodeLengthRule{MaxLength: 86400},
			&RangeReviewWindowCodePrefixRule{Prefix: "X"},
			&RangeReviewWindowSequenceRangeRule{Min: 16, Max: 120},
		},
	}
}

// RangeReviewWindowStore keeps range review windows by code.
type RangeReviewWindowStore interface {
	Find(code string) (*RangeReviewWindow, bool)
	Save(item *RangeReviewWindow)
	Remove(code string) bool
	List() []*RangeReviewWindow
}

// MemoryRangeReviewWindowStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewWindowStore struct {
	Items map[string]*RangeReviewWindow
	Order []string
}

var _ RangeReviewWindowStore = (*MemoryRangeReviewWindowStore)(nil)

func (m *MemoryRangeReviewWindowStore) Find(code string) (*RangeReviewWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewWindowStore) Save(item *RangeReviewWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewWindowStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewWindowStore) List() []*RangeReviewWindow {
	out := []*RangeReviewWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewWindowStore() RangeReviewWindowStore {
	return &MemoryRangeReviewWindowStore{Items: map[string]*RangeReviewWindow{}, Order: []string{}}
}

// CachedRangeReviewWindowStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewWindowStore struct {
	Inner  RangeReviewWindowStore
	Cache  *cache.TTLCache[*RangeReviewWindow]
	Hits   int
	Misses int
}

var _ RangeReviewWindowStore = (*CachedRangeReviewWindowStore)(nil)

func (c *CachedRangeReviewWindowStore) Find(code string) (*RangeReviewWindow, bool) {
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

func (c *CachedRangeReviewWindowStore) Save(item *RangeReviewWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewWindowStore) List() []*RangeReviewWindow {
	return c.Inner.List()
}

func NewCachedRangeReviewWindowStore(inner RangeReviewWindowStore, ttl int, clockValue clock.Clock) RangeReviewWindowStore {
	return &CachedRangeReviewWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewWindowQuery selects range review windows. Empty fields match all.
type RangeReviewWindowQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewWindowQuery) Matches(item *RangeReviewWindow) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.Capacity < r.MinCapacity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewWindowQuery) Apply(items []*RangeReviewWindow) []*RangeReviewWindow {
	matched := collections.Filter(items, func(candidate *RangeReviewWindow) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewWindows(store RangeReviewWindowStore, query *RangeReviewWindowQuery) []*RangeReviewWindow {
	return query.Apply(store.List())
}

// RangeReviewWindowView how screens and exports show a range review window.
type RangeReviewWindowView struct {
	CodeText     string
	TitleText    string
	Sequence     string
	ContactEmail string
	SegmentText  string
	Capacity     string
	OwnerID      string
	StatusLabel  string
}

func ToRangeReviewWindowView(item *RangeReviewWindow) *RangeReviewWindowView {
	return &RangeReviewWindowView{
		CodeText:     text.Truncate(item.Code, 120),
		TitleText:    item.Title,
		Sequence:     strconv.Itoa(item.Sequence),
		ContactEmail: text.Truncate(item.ContactEmail, 40),
		SegmentText:  item.Segment,
		Capacity:     strconv.Itoa(item.Capacity),
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewWindowViews(items []*RangeReviewWindow) []*RangeReviewWindowView {
	views := []*RangeReviewWindowView{}
	for _, item := range items {
		views = append(views, ToRangeReviewWindowView(item))
	}
	return views
}

func SumRangeReviewWindowView(view *RangeReviewWindowView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedSequence) + float64(parsedCapacity), nil
}

func RangeReviewWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeRangeReviewWindow runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewWindow() int {
	policy := retry.DefaultPolicy("range-review-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRangeReviewWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRangeReviewWindowCode puts a range review window code in its canonical RRW- form.
func NormalizeRangeReviewWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRW-") {
		return clean
	}
	return fmt.Sprintf("RRW-%v", strings.ReplaceAll(clean, " ", "-"))
}
