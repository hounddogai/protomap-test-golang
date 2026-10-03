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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticitySnapshotStatus where a elasticity snapshot is in its life cycle.
type ElasticitySnapshotStatus string

const (
	ElasticitySnapshotStatusCreated   ElasticitySnapshotStatus = "created"
	ElasticitySnapshotStatusValidated ElasticitySnapshotStatus = "validated"
	ElasticitySnapshotStatusPublished ElasticitySnapshotStatus = "published"
	ElasticitySnapshotStatusRetired   ElasticitySnapshotStatus = "retired"
)

// ElasticitySnapshot is one elasticity snapshot, with what the planners need to act on it.
type ElasticitySnapshot struct {
	Code            string
	Label           string
	Discount        float64
	Retries         int
	ContactEmail    string
	Title           string
	Visible         bool
	DurationMinutes int
	GraceDays       int
	Status          ElasticitySnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticitySnapshot) IsTerminal() bool {
	switch e.Status {
	case ElasticitySnapshotStatusRetired:
		return true
	}
	return false
}

func (e *ElasticitySnapshot) CanMoveTo(next ElasticitySnapshotStatus) bool {
	switch e.Status {
	case ElasticitySnapshotStatusCreated:
		return next == ElasticitySnapshotStatusPublished
	case ElasticitySnapshotStatusValidated:
		return next == ElasticitySnapshotStatusPublished || next == ElasticitySnapshotStatusRetired
	case ElasticitySnapshotStatusPublished:
		switch next {
		case ElasticitySnapshotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticitySnapshot) MoveTo(next ElasticitySnapshotStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity snapshot %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticitySnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Label)
}

func (e *ElasticitySnapshot) ProjectedExposure() float64 {
	return math.Round(float64(e.DurationMinutes)*e.Discount*100) / 100
}

func (e *ElasticitySnapshot) Copy() *ElasticitySnapshot {
	return &ElasticitySnapshot{
		Code:            e.Code,
		Label:           e.Label,
		Discount:        e.Discount,
		Retries:         e.Retries,
		ContactEmail:    e.ContactEmail,
		Title:           e.Title,
		Visible:         e.Visible,
		DurationMinutes: e.DurationMinutes,
		GraceDays:       e.GraceDays,
		Status:          e.Status,
	}
}

func (e *ElasticitySnapshot) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticitySnapshot starts a elasticity snapshot in status created.
func NewElasticitySnapshot(code string, label string) *ElasticitySnapshot {
	return &ElasticitySnapshot{
		Code:            code,
		Label:           label,
		Discount:        0.0,
		Retries:         0,
		ContactEmail:    "",
		Title:           "",
		Visible:         false,
		DurationMinutes: 0,
		GraceDays:       0,
		Status:          ElasticitySnapshotStatusCreated,
	}
}

// ElasticitySnapshotRule is a rule a elasticity snapshot must pass. Check returns its problems, or none.
type ElasticitySnapshotRule interface {
	Check(item *ElasticitySnapshot) []string
}

type ElasticitySnapshotDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticitySnapshotRule = (*ElasticitySnapshotDiscountRangeRule)(nil)

func (e *ElasticitySnapshotDiscountRangeRule) Check(item *ElasticitySnapshot) []string {
	value := item.Discount
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticitySnapshotRequiredLabelRule struct {
	Message string
}

var _ ElasticitySnapshotRule = (*ElasticitySnapshotRequiredLabelRule)(nil)

func (e *ElasticitySnapshotRequiredLabelRule) Check(item *ElasticitySnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticitySnapshotContactEmailLengthRule struct {
	MaxLength int
}

var _ ElasticitySnapshotRule = (*ElasticitySnapshotContactEmailLengthRule)(nil)

func (e *ElasticitySnapshotContactEmailLengthRule) Check(item *ElasticitySnapshot) []string {
	size := len(item.ContactEmail)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticitySnapshotValidator runs every rule of a elasticity snapshot.
type ElasticitySnapshotValidator struct {
	Rules []ElasticitySnapshotRule
}

func (e *ElasticitySnapshotValidator) Validate(item *ElasticitySnapshot) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticitySnapshotValidator) RequireValid(item *ElasticitySnapshot) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticitySnapshotValidator) ValidateAll(items []*ElasticitySnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticitySnapshotValidator() *ElasticitySnapshotValidator {
	return &ElasticitySnapshotValidator{
		Rules: []ElasticitySnapshotRule{
			&ElasticitySnapshotDiscountRangeRule{Min: 9.6, Max: 2763.3},
			&ElasticitySnapshotRequiredLabelRule{Message: "elasticity snapshot needs a value"},
			&ElasticitySnapshotContactEmailLengthRule{MaxLength: 80},
		},
	}
}

// ElasticitySnapshotStore keeps elasticity snapshots by code.
type ElasticitySnapshotStore interface {
	Find(code string) (*ElasticitySnapshot, bool)
	Save(item *ElasticitySnapshot)
	Remove(code string) bool
	List() []*ElasticitySnapshot
}

// MemoryElasticitySnapshotStore keeps records in memory, in the order they were first saved.
type MemoryElasticitySnapshotStore struct {
	Items map[string]*ElasticitySnapshot
	Order []string
}

var _ ElasticitySnapshotStore = (*MemoryElasticitySnapshotStore)(nil)

func (m *MemoryElasticitySnapshotStore) Find(code string) (*ElasticitySnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticitySnapshotStore) Save(item *ElasticitySnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticitySnapshotStore) Remove(code string) bool {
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

func (m *MemoryElasticitySnapshotStore) List() []*ElasticitySnapshot {
	out := []*ElasticitySnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticitySnapshotStore() ElasticitySnapshotStore {
	return &MemoryElasticitySnapshotStore{Items: map[string]*ElasticitySnapshot{}, Order: []string{}}
}

// CachedElasticitySnapshotStore serves reads from a short-lived cache in front of another store.
type CachedElasticitySnapshotStore struct {
	Inner  ElasticitySnapshotStore
	Cache  *cache.TTLCache[*ElasticitySnapshot]
	Hits   int
	Misses int
}

var _ ElasticitySnapshotStore = (*CachedElasticitySnapshotStore)(nil)

func (c *CachedElasticitySnapshotStore) Find(code string) (*ElasticitySnapshot, bool) {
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

func (c *CachedElasticitySnapshotStore) Save(item *ElasticitySnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticitySnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticitySnapshotStore) List() []*ElasticitySnapshot {
	return c.Inner.List()
}

func NewCachedElasticitySnapshotStore(inner ElasticitySnapshotStore, ttl int, clockValue clock.Clock) ElasticitySnapshotStore {
	return &CachedElasticitySnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticitySnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticitySnapshotQuery selects elasticity snapshots. Empty fields match all.
type ElasticitySnapshotQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (e *ElasticitySnapshotQuery) Matches(item *ElasticitySnapshot) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.GraceDays < e.MinGraceDays {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticitySnapshotQuery) Apply(items []*ElasticitySnapshot) []*ElasticitySnapshot {
	matched := collections.Filter(items, func(candidate *ElasticitySnapshot) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticitySnapshots(store ElasticitySnapshotStore, query *ElasticitySnapshotQuery) []*ElasticitySnapshot {
	return query.Apply(store.List())
}

// ElasticitySnapshotView how screens and exports show a elasticity snapshot.
type ElasticitySnapshotView struct {
	Code             string
	Label            string
	Discount         string
	Retries          string
	ContactEmailText string
	Title            string
	Visible          string
	DurationMinutes  string
	GraceDays        string
	StatusLabel      string
}

func ToElasticitySnapshotView(item *ElasticitySnapshot) *ElasticitySnapshotView {
	return &ElasticitySnapshotView{
		Code:             text.Truncate(item.Code, 64),
		Label:            item.Label,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Retries:          strconv.Itoa(item.Retries),
		ContactEmailText: text.Truncate(item.ContactEmail, 80),
		Title:            item.Title,
		Visible:          fmt.Sprintf("%v", item.Visible),
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		GraceDays:        strconv.Itoa(item.GraceDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToElasticitySnapshotViews(items []*ElasticitySnapshot) []*ElasticitySnapshotView {
	views := []*ElasticitySnapshotView{}
	for _, item := range items {
		views = append(views, ToElasticitySnapshotView(item))
	}
	return views
}

func SumElasticitySnapshotView(view *ElasticitySnapshotView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedDiscount + float64(parsedRetries) + float64(parsedDurationMinutes), nil
}

// ElasticitySnapshotCoordinator moves elasticity snapshots through their life cycle and keeps a journal of
// what it did.
type ElasticitySnapshotCoordinator struct {
	Store     ElasticitySnapshotStore
	Validator *ElasticitySnapshotValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticitySnapshotCoordinator) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticitySnapshotCoordinator) Submit(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity snapshot %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticitySnapshotStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticitySnapshotCoordinator) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity snapshot %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticitySnapshotStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticitySnapshotCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticitySnapshotCoordinator(store ElasticitySnapshotStore, clockValue clock.Clock) *ElasticitySnapshotCoordinator {
	return &ElasticitySnapshotCoordinator{
		Store:     store,
		Validator: DefaultElasticitySnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ElasticitySnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeElasticitySnapshotCode puts a elasticity snapshot code in its canonical ES- form.
func NormalizeElasticitySnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ES-") {
		return clean
	}
	return fmt.Sprintf("ES-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeElasticitySnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
