package group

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

// JournalDraftStatus where a journal draft is in its life cycle.
type JournalDraftStatus string

const (
	JournalDraftStatusPlanned    JournalDraftStatus = "planned"
	JournalDraftStatusScheduled  JournalDraftStatus = "scheduled"
	JournalDraftStatusInProgress JournalDraftStatus = "in_progress"
	JournalDraftStatusCompleted  JournalDraftStatus = "completed"
	JournalDraftStatusCancelled  JournalDraftStatus = "cancelled"
)

// JournalDraft is one journal draft, with what the planners need to act on it.
type JournalDraft struct {
	Code         string
	Title        string
	Ratio        float64
	Visible      bool
	Brand        string
	Threshold    float64
	Revision     int
	Retries      int
	ContactEmail string
	Status       JournalDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalDraft) IsTerminal() bool {
	switch j.Status {
	case JournalDraftStatusCancelled:
		return true
	}
	return false
}

func (j *JournalDraft) CanMoveTo(next JournalDraftStatus) bool {
	switch j.Status {
	case JournalDraftStatusPlanned:
		return next == JournalDraftStatusCancelled
	case JournalDraftStatusScheduled:
		switch next {
		case JournalDraftStatusCancelled:
			return true
		}
		return false
	case JournalDraftStatusInProgress:
		switch next {
		case JournalDraftStatusCancelled:
			return true
		}
		return false
	case JournalDraftStatusCompleted:
		return next == JournalDraftStatusCancelled
	}
	return false
}

func (j *JournalDraft) MoveTo(next JournalDraftStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal draft %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.Revision += 1
	return nil
}

func (j *JournalDraft) Label() string {
	return fmt.Sprintf("%v %v", "journal draft", j.Code)
}

func (j *JournalDraft) EffectiveExposure() float64 {
	return math.Round(j.Ratio*float64(j.Retries)*100) / 100
}

func (j *JournalDraft) Copy() *JournalDraft {
	return &JournalDraft{
		Code:         j.Code,
		Title:        j.Title,
		Ratio:        j.Ratio,
		Visible:      j.Visible,
		Brand:        j.Brand,
		Threshold:    j.Threshold,
		Revision:     j.Revision,
		Retries:      j.Retries,
		ContactEmail: j.ContactEmail,
		Status:       j.Status,
	}
}

func (j *JournalDraft) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalDraft starts a journal draft in status planned.
func NewJournalDraft(code string, title string) *JournalDraft {
	return &JournalDraft{
		Code:         code,
		Title:        title,
		Ratio:        0.0,
		Visible:      false,
		Brand:        "",
		Threshold:    0.0,
		Revision:     0,
		Retries:      0,
		ContactEmail: "",
		Status:       JournalDraftStatusPlanned,
	}
}

// JournalDraftRule is a rule a journal draft must pass. Check returns its problems, or none.
type JournalDraftRule interface {
	Check(item *JournalDraft) []string
}

type JournalDraftThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ JournalDraftRule = (*JournalDraftThresholdRangeRule)(nil)

func (j *JournalDraftThresholdRangeRule) Check(item *JournalDraft) []string {
	value := item.Threshold
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, j.Max))
	}
	return problems
}

type JournalDraftBrandLengthRule struct {
	MaxLength int
}

var _ JournalDraftRule = (*JournalDraftBrandLengthRule)(nil)

func (j *JournalDraftBrandLengthRule) Check(item *JournalDraft) []string {
	size := len(item.Brand)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalDraftRequiredCodeRule struct {
	Message string
}

var _ JournalDraftRule = (*JournalDraftRequiredCodeRule)(nil)

func (j *JournalDraftRequiredCodeRule) Check(item *JournalDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalDraftCodeLengthRule struct {
	MaxLength int
}

var _ JournalDraftRule = (*JournalDraftCodeLengthRule)(nil)

func (j *JournalDraftCodeLengthRule) Check(item *JournalDraft) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalDraftRequiredTitleRule struct {
	Message string
}

var _ JournalDraftRule = (*JournalDraftRequiredTitleRule)(nil)

func (j *JournalDraftRequiredTitleRule) Check(item *JournalDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalDraftValidator runs every rule of a journal draft.
type JournalDraftValidator struct {
	Rules []JournalDraftRule
}

func (j *JournalDraftValidator) Validate(item *JournalDraft) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalDraftValidator) RequireValid(item *JournalDraft) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalDraftValidator) ValidateAll(items []*JournalDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalDraftValidator() *JournalDraftValidator {
	return &JournalDraftValidator{
		Rules: []JournalDraftRule{
			&JournalDraftThresholdRangeRule{Min: 5.8, Max: 385.5},
			&JournalDraftBrandLengthRule{MaxLength: 86400},
			&JournalDraftRequiredCodeRule{Message: "journal draft needs an entry"},
			&JournalDraftCodeLengthRule{MaxLength: 80},
			&JournalDraftRequiredTitleRule{Message: "journal draft needs this field"},
		},
	}
}

// JournalDraftStore keeps journal drafts by code.
type JournalDraftStore interface {
	Find(code string) (*JournalDraft, bool)
	Save(item *JournalDraft)
	Remove(code string) bool
	List() []*JournalDraft
}

// MemoryJournalDraftStore keeps records in memory, in the order they were first saved.
type MemoryJournalDraftStore struct {
	Items map[string]*JournalDraft
	Order []string
}

var _ JournalDraftStore = (*MemoryJournalDraftStore)(nil)

func (m *MemoryJournalDraftStore) Find(code string) (*JournalDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalDraftStore) Save(item *JournalDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalDraftStore) Remove(code string) bool {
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

func (m *MemoryJournalDraftStore) List() []*JournalDraft {
	out := []*JournalDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalDraftStore() JournalDraftStore {
	return &MemoryJournalDraftStore{Items: map[string]*JournalDraft{}, Order: []string{}}
}

// CachedJournalDraftStore serves reads from a short-lived cache in front of another store.
type CachedJournalDraftStore struct {
	Inner  JournalDraftStore
	Cache  *cache.TTLCache[*JournalDraft]
	Hits   int
	Misses int
}

var _ JournalDraftStore = (*CachedJournalDraftStore)(nil)

func (c *CachedJournalDraftStore) Find(code string) (*JournalDraft, bool) {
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

func (c *CachedJournalDraftStore) Save(item *JournalDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalDraftStore) List() []*JournalDraft {
	return c.Inner.List()
}

func NewCachedJournalDraftStore(inner JournalDraftStore, ttl int, clockValue clock.Clock) JournalDraftStore {
	return &CachedJournalDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalDraftQuery selects journal drafts. Empty fields match all.
type JournalDraftQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (j *JournalDraftQuery) Matches(item *JournalDraft) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.Retries < j.MinRetries {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalDraftQuery) Apply(items []*JournalDraft) []*JournalDraft {
	matched := collections.Filter(items, func(candidate *JournalDraft) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalDrafts(store JournalDraftStore, query *JournalDraftQuery) []*JournalDraft {
	return query.Apply(store.List())
}

// JournalDraftView how screens and exports show a journal draft.
type JournalDraftView struct {
	CodeText      string
	TitleText     string
	Ratio         string
	Visible       string
	Brand         string
	ThresholdText string
	Revision      string
	Retries       string
	ContactEmail  string
	StatusLabel   string
}

func ToJournalDraftView(item *JournalDraft) *JournalDraftView {
	return &JournalDraftView{
		CodeText:      item.Code,
		TitleText:     text.Truncate(item.Title, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Brand:         item.Brand,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Revision:      strconv.Itoa(item.Revision),
		Retries:       strconv.Itoa(item.Retries),
		ContactEmail:  item.ContactEmail,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToJournalDraftViews(items []*JournalDraft) []*JournalDraftView {
	views := []*JournalDraftView{}
	for _, item := range items {
		views = append(views, ToJournalDraftView(item))
	}
	return views
}

func SumJournalDraftView(view *JournalDraftView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedRatio + parsedThreshold + float64(parsedRevision), nil
}

// JournalDraftManager moves journal drafts through their life cycle and keeps a journal of what it did.
type JournalDraftManager struct {
	Store     JournalDraftStore
	Validator *JournalDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (j *JournalDraftManager) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalDraftManager) Start(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal draft %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (j *JournalDraftManager) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal draft %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (j *JournalDraftManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalDraftManager(store JournalDraftStore, clockValue clock.Clock) *JournalDraftManager {
	return &JournalDraftManager{
		Store:     store,
		Validator: DefaultJournalDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func JournalDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeJournalDraftCode puts a journal draft code in its canonical JD- form.
func NormalizeJournalDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JD-") {
		return clean
	}
	return fmt.Sprintf("JD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func JournalDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeJournalDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
