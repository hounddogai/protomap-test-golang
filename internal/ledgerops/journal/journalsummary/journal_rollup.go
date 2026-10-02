package journalsummary

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalRollupStatus where a journal rollup is in its life cycle.
type JournalRollupStatus string

const (
	JournalRollupStatusDraft     JournalRollupStatus = "draft"
	JournalRollupStatusPending   JournalRollupStatus = "pending"
	JournalRollupStatusActive    JournalRollupStatus = "active"
	JournalRollupStatusSuspended JournalRollupStatus = "suspended"
	JournalRollupStatusClosed    JournalRollupStatus = "closed"
)

// JournalRollup is one journal rollup, with what the planners need to act on it.
type JournalRollup struct {
	Code      string
	Name      string
	ShelfCode string
	Notes     string
	Maximum   float64
	Active    bool
	Label     string
	Status    JournalRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalRollup) IsTerminal() bool {
	switch j.Status {
	case JournalRollupStatusClosed:
		return true
	}
	return false
}

func (j *JournalRollup) CanMoveTo(next JournalRollupStatus) bool {
	switch j.Status {
	case JournalRollupStatusDraft:
		switch next {
		case JournalRollupStatusPending, JournalRollupStatusSuspended:
			return true
		}
		return false
	case JournalRollupStatusPending:
		return next == JournalRollupStatusSuspended
	case JournalRollupStatusActive:
		switch next {
		case JournalRollupStatusSuspended, JournalRollupStatusClosed:
			return true
		}
		return false
	case JournalRollupStatusSuspended:
		switch next {
		case JournalRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (j *JournalRollup) MoveTo(next JournalRollupStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal rollup %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalRollup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", j.Code, j.Name)
}

func (j *JournalRollup) MeasuredValue() float64 {
	return j.Maximum
}

func (j *JournalRollup) Copy() *JournalRollup {
	return &JournalRollup{
		Code:      j.Code,
		Name:      j.Name,
		ShelfCode: j.ShelfCode,
		Notes:     j.Notes,
		Maximum:   j.Maximum,
		Active:    j.Active,
		Label:     j.Label,
		Status:    j.Status,
	}
}

func (j *JournalRollup) GroupKey() string {
	return text.Normalize(j.Name)
}

// NewJournalRollup starts a journal rollup in status draft.
func NewJournalRollup(code string, name string) *JournalRollup {
	return &JournalRollup{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		Notes:     "",
		Maximum:   0.0,
		Active:    false,
		Label:     "",
		Status:    JournalRollupStatusDraft,
	}
}

// JournalRollupRule is a rule a journal rollup must pass. Check returns its problems, or none.
type JournalRollupRule interface {
	Check(item *JournalRollup) []string
}

type JournalRollupRequiredCodeRule struct {
	Message string
}

var _ JournalRollupRule = (*JournalRollupRequiredCodeRule)(nil)

func (j *JournalRollupRequiredCodeRule) Check(item *JournalRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalRollupRequiredNotesRule struct {
	Message string
}

var _ JournalRollupRule = (*JournalRollupRequiredNotesRule)(nil)

func (j *JournalRollupRequiredNotesRule) Check(item *JournalRollup) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalRollupRequiredShelfCodeRule struct {
	Message string
}

var _ JournalRollupRule = (*JournalRollupRequiredShelfCodeRule)(nil)

func (j *JournalRollupRequiredShelfCodeRule) Check(item *JournalRollup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalRollupValidator runs every rule of a journal rollup.
type JournalRollupValidator struct {
	Rules []JournalRollupRule
}

func (j *JournalRollupValidator) Validate(item *JournalRollup) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalRollupValidator) RequireValid(item *JournalRollup) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalRollupValidator) ValidateAll(items []*JournalRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalRollupValidator() *JournalRollupValidator {
	return &JournalRollupValidator{
		Rules: []JournalRollupRule{
			&JournalRollupRequiredCodeRule{Message: "journal rollup needs a value"},
			&JournalRollupRequiredNotesRule{Message: "journal rollup needs an entry"},
			&JournalRollupRequiredShelfCodeRule{Message: "journal rollup needs this field"},
		},
	}
}

// JournalRollupStore keeps journal rollups by code.
type JournalRollupStore interface {
	Find(code string) (*JournalRollup, bool)
	Save(item *JournalRollup)
	Remove(code string) bool
	List() []*JournalRollup
}

// MemoryJournalRollupStore keeps records in memory, in the order they were first saved.
type MemoryJournalRollupStore struct {
	Items map[string]*JournalRollup
	Order []string
}

var _ JournalRollupStore = (*MemoryJournalRollupStore)(nil)

func (m *MemoryJournalRollupStore) Find(code string) (*JournalRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalRollupStore) Save(item *JournalRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalRollupStore) Remove(code string) bool {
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

func (m *MemoryJournalRollupStore) List() []*JournalRollup {
	out := []*JournalRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalRollupStore() JournalRollupStore {
	return &MemoryJournalRollupStore{Items: map[string]*JournalRollup{}, Order: []string{}}
}

// CachedJournalRollupStore serves reads from a short-lived cache in front of another store.
type CachedJournalRollupStore struct {
	Inner  JournalRollupStore
	Cache  *cache.TTLCache[*JournalRollup]
	Hits   int
	Misses int
}

var _ JournalRollupStore = (*CachedJournalRollupStore)(nil)

func (c *CachedJournalRollupStore) Find(code string) (*JournalRollup, bool) {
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

func (c *CachedJournalRollupStore) Save(item *JournalRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalRollupStore) List() []*JournalRollup {
	return c.Inner.List()
}

func NewCachedJournalRollupStore(inner JournalRollupStore, ttl int, clockValue clock.Clock) JournalRollupStore {
	return &CachedJournalRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalRollupQuery selects journal rollups. Empty fields match all.
type JournalRollupQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (j *JournalRollupQuery) Matches(item *JournalRollup) bool {
	if j.Name != "" && text.Normalize(item.Name) != text.Normalize(j.Name) {
		return false
	}
	if item.Maximum < j.MinMaximum {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalRollupQuery) Apply(items []*JournalRollup) []*JournalRollup {
	matched := collections.Filter(items, func(candidate *JournalRollup) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalRollups(store JournalRollupStore, query *JournalRollupQuery) []*JournalRollup {
	return query.Apply(store.List())
}

// JournalRollupView how screens and exports show a journal rollup.
type JournalRollupView struct {
	Code        string
	Name        string
	ShelfCode   string
	Notes       string
	MaximumText string
	Active      string
	LabelText   string
	StatusLabel string
}

func ToJournalRollupView(item *JournalRollup) *JournalRollupView {
	return &JournalRollupView{
		Code:        item.Code,
		Name:        item.Name,
		ShelfCode:   item.ShelfCode,
		Notes:       item.Notes,
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		LabelText:   item.Label,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalRollupViews(items []*JournalRollup) []*JournalRollupView {
	views := []*JournalRollupView{}
	for _, item := range items {
		views = append(views, ToJournalRollupView(item))
	}
	return views
}

func SumJournalRollupView(view *JournalRollupView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

// JournalRollupService moves journal rollups through their life cycle and keeps a journal of what it did.
type JournalRollupService struct {
	Store     JournalRollupStore
	Validator *JournalRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (j *JournalRollupService) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalRollupService) Submit(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal rollup %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalRollupStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (j *JournalRollupService) Finish(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal rollup %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalRollupStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (j *JournalRollupService) Scan(cutoff int) int {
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

func NewJournalRollupService(store JournalRollupStore, clockValue clock.Clock) *JournalRollupService {
	return &JournalRollupService{
		Store:     store,
		Validator: DefaultJournalRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// JournalRollupBudgetFit counts how many amounts fit in a budget of 63511.0, in order.
func JournalRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63511.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeJournalRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func JournalRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
