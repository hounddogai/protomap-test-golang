package manifest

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

// WishlistTargetStatus where a wishlist target is in its life cycle.
type WishlistTargetStatus string

const (
	WishlistTargetStatusPlanned    WishlistTargetStatus = "planned"
	WishlistTargetStatusScheduled  WishlistTargetStatus = "scheduled"
	WishlistTargetStatusInProgress WishlistTargetStatus = "in_progress"
	WishlistTargetStatusCompleted  WishlistTargetStatus = "completed"
	WishlistTargetStatusCancelled  WishlistTargetStatus = "cancelled"
)

// WishlistTarget is one wishlist target, with what the planners need to act on it.
type WishlistTarget struct {
	Code        string
	Name        string
	Weight      float64
	GraceDays   int
	Threshold   float64
	Version     int
	Reviewer    string
	ExternalRef string
	Budget      float64
	Tags        []string
	Status      WishlistTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistTarget) IsTerminal() bool {
	switch w.Status {
	case WishlistTargetStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistTarget) CanMoveTo(next WishlistTargetStatus) bool {
	switch w.Status {
	case WishlistTargetStatusPlanned:
		return next == WishlistTargetStatusScheduled || next == WishlistTargetStatusCancelled
	case WishlistTargetStatusScheduled:
		switch next {
		case WishlistTargetStatusCompleted:
			return true
		}
		return false
	case WishlistTargetStatusInProgress:
		return next == WishlistTargetStatusCancelled
	case WishlistTargetStatusCompleted:
		switch next {
		case WishlistTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistTarget) MoveTo(next WishlistTargetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist target %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WishlistTarget) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WishlistTarget) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WishlistTarget) ProjectedLoad() float64 {
	return math.Round(float64(w.Version)*w.Threshold*100) / 100
}

func (w *WishlistTarget) Copy() *WishlistTarget {
	return &WishlistTarget{
		Code:        w.Code,
		Name:        w.Name,
		Weight:      w.Weight,
		GraceDays:   w.GraceDays,
		Threshold:   w.Threshold,
		Version:     w.Version,
		Reviewer:    w.Reviewer,
		ExternalRef: w.ExternalRef,
		Budget:      w.Budget,
		Tags:        w.Tags,
		Status:      w.Status,
	}
}

func (w *WishlistTarget) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWishlistTarget starts a wishlist target in status planned.
func NewWishlistTarget(code string, name string) *WishlistTarget {
	return &WishlistTarget{
		Code:        code,
		Name:        name,
		Weight:      0.0,
		GraceDays:   0,
		Threshold:   0.0,
		Version:     0,
		Reviewer:    "",
		ExternalRef: "",
		Budget:      0.0,
		Tags:        []string{},
		Status:      WishlistTargetStatusPlanned,
	}
}

// WishlistTargetRule is a rule a wishlist target must pass. Check returns its problems, or none.
type WishlistTargetRule interface {
	Check(item *WishlistTarget) []string
}

type WishlistTargetRequiredReviewerRule struct {
	Message string
}

var _ WishlistTargetRule = (*WishlistTargetRequiredReviewerRule)(nil)

func (w *WishlistTargetRequiredReviewerRule) Check(item *WishlistTarget) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistTargetRequiredExternalRefRule struct {
	Message string
}

var _ WishlistTargetRule = (*WishlistTargetRequiredExternalRefRule)(nil)

func (w *WishlistTargetRequiredExternalRefRule) Check(item *WishlistTarget) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistTargetThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistTargetRule = (*WishlistTargetThresholdRangeRule)(nil)

func (w *WishlistTargetThresholdRangeRule) Check(item *WishlistTarget) []string {
	value := item.Threshold
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WishlistTargetValidator runs every rule of a wishlist target.
type WishlistTargetValidator struct {
	Rules []WishlistTargetRule
}

func (w *WishlistTargetValidator) Validate(item *WishlistTarget) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistTargetValidator) RequireValid(item *WishlistTarget) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistTargetValidator) ValidateAll(items []*WishlistTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistTargetValidator() *WishlistTargetValidator {
	return &WishlistTargetValidator{
		Rules: []WishlistTargetRule{
			&WishlistTargetRequiredReviewerRule{Message: "wishlist target needs a value"},
			&WishlistTargetRequiredExternalRefRule{Message: "wishlist target needs an entry"},
			&WishlistTargetThresholdRangeRule{Min: 8.4, Max: 1723.8},
		},
	}
}

// WishlistTargetStore keeps wishlist targets by code.
type WishlistTargetStore interface {
	Find(code string) (*WishlistTarget, bool)
	Save(item *WishlistTarget)
	Remove(code string) bool
	List() []*WishlistTarget
}

// MemoryWishlistTargetStore keeps records in memory, in the order they were first saved.
type MemoryWishlistTargetStore struct {
	Items map[string]*WishlistTarget
	Order []string
}

var _ WishlistTargetStore = (*MemoryWishlistTargetStore)(nil)

func (m *MemoryWishlistTargetStore) Find(code string) (*WishlistTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistTargetStore) Save(item *WishlistTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistTargetStore) Remove(code string) bool {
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

func (m *MemoryWishlistTargetStore) List() []*WishlistTarget {
	out := []*WishlistTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistTargetStore() WishlistTargetStore {
	return &MemoryWishlistTargetStore{Items: map[string]*WishlistTarget{}, Order: []string{}}
}

// CachedWishlistTargetStore serves reads from a short-lived cache in front of another store.
type CachedWishlistTargetStore struct {
	Inner  WishlistTargetStore
	Cache  *cache.TTLCache[*WishlistTarget]
	Hits   int
	Misses int
}

var _ WishlistTargetStore = (*CachedWishlistTargetStore)(nil)

func (c *CachedWishlistTargetStore) Find(code string) (*WishlistTarget, bool) {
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

func (c *CachedWishlistTargetStore) Save(item *WishlistTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistTargetStore) List() []*WishlistTarget {
	return c.Inner.List()
}

func NewCachedWishlistTargetStore(inner WishlistTargetStore, ttl int, clockValue clock.Clock) WishlistTargetStore {
	return &CachedWishlistTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistTargetQuery selects wishlist targets. Empty fields match all.
type WishlistTargetQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (w *WishlistTargetQuery) Matches(item *WishlistTarget) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.Budget < w.MinBudget {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistTargetQuery) Apply(items []*WishlistTarget) []*WishlistTarget {
	matched := collections.Filter(items, func(candidate *WishlistTarget) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistTargets(store WishlistTargetStore, query *WishlistTargetQuery) []*WishlistTarget {
	return query.Apply(store.List())
}

// WishlistTargetView how screens and exports show a wishlist target.
type WishlistTargetView struct {
	Code            string
	Name            string
	Weight          string
	GraceDays       string
	Threshold       string
	Version         string
	Reviewer        string
	ExternalRefText string
	Budget          string
	StatusLabel     string
}

func ToWishlistTargetView(item *WishlistTarget) *WishlistTargetView {
	return &WishlistTargetView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 120),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		GraceDays:       strconv.Itoa(item.GraceDays),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Version:         strconv.Itoa(item.Version),
		Reviewer:        item.Reviewer,
		ExternalRefText: item.ExternalRef,
		Budget:          strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistTargetViews(items []*WishlistTarget) []*WishlistTargetView {
	views := []*WishlistTargetView{}
	for _, item := range items {
		views = append(views, ToWishlistTargetView(item))
	}
	return views
}

func SumWishlistTargetView(view *WishlistTargetView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedWeight + float64(parsedGraceDays) + parsedThreshold, nil
}

func MergeWishlistTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWishlistTarget runs the default retry policy against a probe that succeeds late.
func ProbeWishlistTarget() int {
	policy := retry.DefaultPolicy("wishlist-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWishlistTargetCode puts a wishlist target code in its canonical WT- form.
func NormalizeWishlistTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WT-") {
		return clean
	}
	return fmt.Sprintf("WT-%v", strings.ReplaceAll(clean, " ", "-"))
}
