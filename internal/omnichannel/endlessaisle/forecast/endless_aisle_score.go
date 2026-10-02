package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleScoreStatus where a endless aisle score is in its life cycle.
type EndlessAisleScoreStatus string

const (
	EndlessAisleScoreStatusPlanned    EndlessAisleScoreStatus = "planned"
	EndlessAisleScoreStatusScheduled  EndlessAisleScoreStatus = "scheduled"
	EndlessAisleScoreStatusInProgress EndlessAisleScoreStatus = "in_progress"
	EndlessAisleScoreStatusCompleted  EndlessAisleScoreStatus = "completed"
	EndlessAisleScoreStatusCancelled  EndlessAisleScoreStatus = "cancelled"
)

// EndlessAisleScore is a endless aisle score. Its code is unique within a tenant.
type EndlessAisleScore struct {
	Code       string
	Title      string
	WindowDays int
	Archived   bool
	UpdatedAt  int
	Status     EndlessAisleScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleScore) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleScoreStatusCancelled:
		return true
	}
	return false
}

func (e *EndlessAisleScore) CanMoveTo(next EndlessAisleScoreStatus) bool {
	switch e.Status {
	case EndlessAisleScoreStatusPlanned:
		return next == EndlessAisleScoreStatusCompleted || next == EndlessAisleScoreStatusCancelled
	case EndlessAisleScoreStatusScheduled:
		switch next {
		case EndlessAisleScoreStatusInProgress:
			return true
		}
		return false
	case EndlessAisleScoreStatusInProgress:
		switch next {
		case EndlessAisleScoreStatusCancelled:
			return true
		}
		return false
	case EndlessAisleScoreStatusCompleted:
		switch next {
		case EndlessAisleScoreStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleScore) MoveTo(next EndlessAisleScoreStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle score %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleScore) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Title)
}

func (e *EndlessAisleScore) NetVolume() float64 {
	return math.Round((float64(e.UpdatedAt)+float64(e.WindowDays))*100) / 100
}

func (e *EndlessAisleScore) Copy() *EndlessAisleScore {
	return &EndlessAisleScore{
		Code:       e.Code,
		Title:      e.Title,
		WindowDays: e.WindowDays,
		Archived:   e.Archived,
		UpdatedAt:  e.UpdatedAt,
		Status:     e.Status,
	}
}

func (e *EndlessAisleScore) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleScore starts a endless aisle score in status planned.
func NewEndlessAisleScore(code string, title string) *EndlessAisleScore {
	return &EndlessAisleScore{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Archived:   false,
		UpdatedAt:  0,
		Status:     EndlessAisleScoreStatusPlanned,
	}
}

// EndlessAisleScoreRule is a rule a endless aisle score must pass. Check returns its problems, or none.
type EndlessAisleScoreRule interface {
	Check(item *EndlessAisleScore) []string
}

type EndlessAisleScoreCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleScoreRule = (*EndlessAisleScoreCodePrefixRule)(nil)

func (e *EndlessAisleScoreCodePrefixRule) Check(item *EndlessAisleScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleScoreRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleScoreRule = (*EndlessAisleScoreRequiredCodeRule)(nil)

func (e *EndlessAisleScoreRequiredCodeRule) Check(item *EndlessAisleScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleScoreTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleScoreRule = (*EndlessAisleScoreTitleLengthRule)(nil)

func (e *EndlessAisleScoreTitleLengthRule) Check(item *EndlessAisleScore) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleScoreUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleScoreRule = (*EndlessAisleScoreUpdatedAtRangeRule)(nil)

func (e *EndlessAisleScoreUpdatedAtRangeRule) Check(item *EndlessAisleScore) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleScoreValidator runs every rule of a endless aisle score.
type EndlessAisleScoreValidator struct {
	Rules []EndlessAisleScoreRule
}

func (e *EndlessAisleScoreValidator) Validate(item *EndlessAisleScore) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleScoreValidator) RequireValid(item *EndlessAisleScore) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleScoreValidator) ValidateAll(items []*EndlessAisleScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleScoreValidator() *EndlessAisleScoreValidator {
	return &EndlessAisleScoreValidator{
		Rules: []EndlessAisleScoreRule{
			&EndlessAisleScoreCodePrefixRule{Prefix: "X"},
			&EndlessAisleScoreRequiredCodeRule{Message: "endless aisle score needs an entry"},
			&EndlessAisleScoreTitleLengthRule{MaxLength: 80},
			&EndlessAisleScoreUpdatedAtRangeRule{Min: 32, Max: 32},
		},
	}
}

// EndlessAisleScoreStore keeps endless aisle scores by code.
type EndlessAisleScoreStore interface {
	Find(code string) (*EndlessAisleScore, bool)
	Save(item *EndlessAisleScore)
	Remove(code string) bool
	List() []*EndlessAisleScore
}

// MemoryEndlessAisleScoreStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleScoreStore struct {
	Items map[string]*EndlessAisleScore
	Order []string
}

var _ EndlessAisleScoreStore = (*MemoryEndlessAisleScoreStore)(nil)

func (m *MemoryEndlessAisleScoreStore) Find(code string) (*EndlessAisleScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleScoreStore) Save(item *EndlessAisleScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleScoreStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleScoreStore) List() []*EndlessAisleScore {
	out := []*EndlessAisleScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleScoreStore() EndlessAisleScoreStore {
	return &MemoryEndlessAisleScoreStore{Items: map[string]*EndlessAisleScore{}, Order: []string{}}
}

// CachedEndlessAisleScoreStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleScoreStore struct {
	Inner  EndlessAisleScoreStore
	Cache  *cache.TTLCache[*EndlessAisleScore]
	Hits   int
	Misses int
}

var _ EndlessAisleScoreStore = (*CachedEndlessAisleScoreStore)(nil)

func (c *CachedEndlessAisleScoreStore) Find(code string) (*EndlessAisleScore, bool) {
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

func (c *CachedEndlessAisleScoreStore) Save(item *EndlessAisleScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleScoreStore) List() []*EndlessAisleScore {
	return c.Inner.List()
}

func NewCachedEndlessAisleScoreStore(inner EndlessAisleScoreStore, ttl int, clockValue clock.Clock) EndlessAisleScoreStore {
	return &CachedEndlessAisleScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleScoreQuery selects endless aisle scores. Empty fields match all.
type EndlessAisleScoreQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (e *EndlessAisleScoreQuery) Matches(item *EndlessAisleScore) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.UpdatedAt < e.MinUpdatedAt {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleScoreQuery) Apply(items []*EndlessAisleScore) []*EndlessAisleScore {
	matched := collections.Filter(items, func(candidate *EndlessAisleScore) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleScores(store EndlessAisleScoreStore, query *EndlessAisleScoreQuery) []*EndlessAisleScore {
	return query.Apply(store.List())
}

// EndlessAisleScoreView how screens and exports show a endless aisle score.
type EndlessAisleScoreView struct {
	Code           string
	Title          string
	WindowDaysText string
	ArchivedText   string
	UpdatedAt      string
	StatusLabel    string
}

func ToEndlessAisleScoreView(item *EndlessAisleScore) *EndlessAisleScoreView {
	return &EndlessAisleScoreView{
		Code:           item.Code,
		Title:          item.Title,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		ArchivedText:   fmt.Sprintf("%v", item.Archived),
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleScoreViews(items []*EndlessAisleScore) []*EndlessAisleScoreView {
	views := []*EndlessAisleScoreView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleScoreView(item))
	}
	return views
}

func SumEndlessAisleScoreView(view *EndlessAisleScoreView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedUpdatedAt), nil
}

// ClassifyEndlessAisleScore names the band a endless aisle score score falls in.
func ClassifyEndlessAisleScore(score float64) string {
	if score < 15.9 {
		return "medium"
	}
	if score < 40.7 {
		return "ok"
	}
	return "watch"
}

func MergeEndlessAisleScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func EndlessAisleScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func EndlessAisleScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
