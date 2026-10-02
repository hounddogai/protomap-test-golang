package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewRollupStatus where a range review rollup is in its life cycle.
type RangeReviewRollupStatus string

const (
	RangeReviewRollupStatusProposed  RangeReviewRollupStatus = "proposed"
	RangeReviewRollupStatusApproved  RangeReviewRollupStatus = "approved"
	RangeReviewRollupStatusRejected  RangeReviewRollupStatus = "rejected"
	RangeReviewRollupStatusWithdrawn RangeReviewRollupStatus = "withdrawn"
)

// RangeReviewRollup is a range review rollup as the range review team keeps it.
type RangeReviewRollup struct {
	Code     string
	Name     string
	Checksum string
	PackSize int
	Category string
	Status   RangeReviewRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewRollup) IsTerminal() bool {
	switch r.Status {
	case RangeReviewRollupStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewRollup) CanMoveTo(next RangeReviewRollupStatus) bool {
	switch r.Status {
	case RangeReviewRollupStatusProposed:
		return next == RangeReviewRollupStatusRejected || next == RangeReviewRollupStatusWithdrawn
	case RangeReviewRollupStatusApproved:
		switch next {
		case RangeReviewRollupStatusRejected:
			return true
		}
		return false
	case RangeReviewRollupStatusRejected:
		switch next {
		case RangeReviewRollupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewRollup) MoveTo(next RangeReviewRollupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review rollup %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewRollup) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RangeReviewRollup) MeasuredValue() float64 {
	return float64(r.PackSize)
}

func (r *RangeReviewRollup) Copy() *RangeReviewRollup {
	return &RangeReviewRollup{
		Code:     r.Code,
		Name:     r.Name,
		Checksum: r.Checksum,
		PackSize: r.PackSize,
		Category: r.Category,
		Status:   r.Status,
	}
}

func (r *RangeReviewRollup) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRangeReviewRollup starts a range review rollup in status proposed.
func NewRangeReviewRollup(code string, name string) *RangeReviewRollup {
	return &RangeReviewRollup{
		Code:     code,
		Name:     name,
		Checksum: "",
		PackSize: 0,
		Category: "",
		Status:   RangeReviewRollupStatusProposed,
	}
}

// RangeReviewRollupRule is a rule a range review rollup must pass. Check returns its problems, or none.
type RangeReviewRollupRule interface {
	Check(item *RangeReviewRollup) []string
}

type RangeReviewRollupChecksumLengthRule struct {
	MaxLength int
}

var _ RangeReviewRollupRule = (*RangeReviewRollupChecksumLengthRule)(nil)

func (r *RangeReviewRollupChecksumLengthRule) Check(item *RangeReviewRollup) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewRollupCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewRollupRule = (*RangeReviewRollupCodePrefixRule)(nil)

func (r *RangeReviewRollupCodePrefixRule) Check(item *RangeReviewRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewRollupPackSizeRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewRollupRule = (*RangeReviewRollupPackSizeRangeRule)(nil)

func (r *RangeReviewRollupPackSizeRangeRule) Check(item *RangeReviewRollup) []string {
	value := item.PackSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewRollupRequiredCategoryRule struct {
	Message string
}

var _ RangeReviewRollupRule = (*RangeReviewRollupRequiredCategoryRule)(nil)

func (r *RangeReviewRollupRequiredCategoryRule) Check(item *RangeReviewRollup) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewRollupValidator runs every rule of a range review rollup.
type RangeReviewRollupValidator struct {
	Rules []RangeReviewRollupRule
}

func (r *RangeReviewRollupValidator) Validate(item *RangeReviewRollup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewRollupValidator) RequireValid(item *RangeReviewRollup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewRollupValidator) ValidateAll(items []*RangeReviewRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewRollupValidator() *RangeReviewRollupValidator {
	return &RangeReviewRollupValidator{
		Rules: []RangeReviewRollupRule{
			&RangeReviewRollupChecksumLengthRule{MaxLength: 32},
			&RangeReviewRollupCodePrefixRule{Prefix: "Q"},
			&RangeReviewRollupPackSizeRangeRule{Min: 255, Max: 3600},
			&RangeReviewRollupRequiredCategoryRule{Message: "range review rollup needs a value"},
		},
	}
}

// RangeReviewRollupStore keeps range review rollups by code.
type RangeReviewRollupStore interface {
	Find(code string) (*RangeReviewRollup, bool)
	Save(item *RangeReviewRollup)
	Remove(code string) bool
	List() []*RangeReviewRollup
}

// MemoryRangeReviewRollupStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewRollupStore struct {
	Items map[string]*RangeReviewRollup
	Order []string
}

var _ RangeReviewRollupStore = (*MemoryRangeReviewRollupStore)(nil)

func (m *MemoryRangeReviewRollupStore) Find(code string) (*RangeReviewRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewRollupStore) Save(item *RangeReviewRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewRollupStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewRollupStore) List() []*RangeReviewRollup {
	out := []*RangeReviewRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewRollupStore() RangeReviewRollupStore {
	return &MemoryRangeReviewRollupStore{Items: map[string]*RangeReviewRollup{}, Order: []string{}}
}

// CachedRangeReviewRollupStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewRollupStore struct {
	Inner  RangeReviewRollupStore
	Cache  *cache.TTLCache[*RangeReviewRollup]
	Hits   int
	Misses int
}

var _ RangeReviewRollupStore = (*CachedRangeReviewRollupStore)(nil)

func (c *CachedRangeReviewRollupStore) Find(code string) (*RangeReviewRollup, bool) {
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

func (c *CachedRangeReviewRollupStore) Save(item *RangeReviewRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewRollupStore) List() []*RangeReviewRollup {
	return c.Inner.List()
}

func NewCachedRangeReviewRollupStore(inner RangeReviewRollupStore, ttl int, clockValue clock.Clock) RangeReviewRollupStore {
	return &CachedRangeReviewRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewRollupQuery selects range review rollups. Empty fields match all.
type RangeReviewRollupQuery struct {
	Category    string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewRollupQuery) Matches(item *RangeReviewRollup) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewRollupQuery) Apply(items []*RangeReviewRollup) []*RangeReviewRollup {
	matched := collections.Filter(items, func(candidate *RangeReviewRollup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewRollups(store RangeReviewRollupStore, query *RangeReviewRollupQuery) []*RangeReviewRollup {
	return query.Apply(store.List())
}

// RangeReviewRollupView how screens and exports show a range review rollup.
type RangeReviewRollupView struct {
	Code         string
	NameText     string
	ChecksumText string
	PackSize     string
	Category     string
	StatusLabel  string
}

func ToRangeReviewRollupView(item *RangeReviewRollup) *RangeReviewRollupView {
	return &RangeReviewRollupView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 40),
		ChecksumText: item.Checksum,
		PackSize:     strconv.Itoa(item.PackSize),
		Category:     item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewRollupViews(items []*RangeReviewRollup) []*RangeReviewRollupView {
	views := []*RangeReviewRollupView{}
	for _, item := range items {
		views = append(views, ToRangeReviewRollupView(item))
	}
	return views
}

func SumRangeReviewRollupView(view *RangeReviewRollupView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedPackSize), nil
}

func RangeReviewRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RangeReviewRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
