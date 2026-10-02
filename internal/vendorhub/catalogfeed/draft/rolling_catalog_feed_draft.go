package draft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingCatalogFeedDraftStatus where a rolling catalog feed draft is in its life cycle.
type RollingCatalogFeedDraftStatus string

const (
	RollingCatalogFeedDraftStatusPlanned    RollingCatalogFeedDraftStatus = "planned"
	RollingCatalogFeedDraftStatusScheduled  RollingCatalogFeedDraftStatus = "scheduled"
	RollingCatalogFeedDraftStatusInProgress RollingCatalogFeedDraftStatus = "in_progress"
	RollingCatalogFeedDraftStatusCompleted  RollingCatalogFeedDraftStatus = "completed"
	RollingCatalogFeedDraftStatusCancelled  RollingCatalogFeedDraftStatus = "cancelled"
)

// RollingCatalogFeedDraft is one rolling catalog feed draft, with what the planners need to act on it.
type RollingCatalogFeedDraft struct {
	Code         string
	Title        string
	Description  string
	ReorderPoint int
	DiscountRate float64
	Phone        string
	Status       RollingCatalogFeedDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCatalogFeedDraft) IsTerminal() bool {
	switch r.Status {
	case RollingCatalogFeedDraftStatusCancelled:
		return true
	}
	return false
}

func (r *RollingCatalogFeedDraft) CanMoveTo(next RollingCatalogFeedDraftStatus) bool {
	switch r.Status {
	case RollingCatalogFeedDraftStatusPlanned:
		return next == RollingCatalogFeedDraftStatusInProgress || next == RollingCatalogFeedDraftStatusCompleted
	case RollingCatalogFeedDraftStatusScheduled:
		return next == RollingCatalogFeedDraftStatusCompleted || next == RollingCatalogFeedDraftStatusCancelled
	case RollingCatalogFeedDraftStatusInProgress:
		return next == RollingCatalogFeedDraftStatusCompleted || next == RollingCatalogFeedDraftStatusCancelled
	case RollingCatalogFeedDraftStatusCompleted:
		switch next {
		case RollingCatalogFeedDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RollingCatalogFeedDraft) MoveTo(next RollingCatalogFeedDraftStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling catalog feed draft %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingCatalogFeedDraft) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RollingCatalogFeedDraft) WeightedValue() float64 {
	return math.Round((r.DiscountRate+float64(r.ReorderPoint))*100) / 100
}

func (r *RollingCatalogFeedDraft) Copy() *RollingCatalogFeedDraft {
	return &RollingCatalogFeedDraft{
		Code:         r.Code,
		Title:        r.Title,
		Description:  r.Description,
		ReorderPoint: r.ReorderPoint,
		DiscountRate: r.DiscountRate,
		Phone:        r.Phone,
		Status:       r.Status,
	}
}

func (r *RollingCatalogFeedDraft) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingCatalogFeedDraft starts a rolling catalog feed draft in status planned.
func NewRollingCatalogFeedDraft(code string, title string) *RollingCatalogFeedDraft {
	return &RollingCatalogFeedDraft{
		Code:         code,
		Title:        title,
		Description:  "",
		ReorderPoint: 0,
		DiscountRate: 0.0,
		Phone:        "",
		Status:       RollingCatalogFeedDraftStatusPlanned,
	}
}

// RollingCatalogFeedDraftRule is a rule a rolling catalog feed draft must pass. Check returns its problems,
// or none.
type RollingCatalogFeedDraftRule interface {
	Check(item *RollingCatalogFeedDraft) []string
}

type RollingCatalogFeedDraftRequiredDescriptionRule struct {
	Message string
}

var _ RollingCatalogFeedDraftRule = (*RollingCatalogFeedDraftRequiredDescriptionRule)(nil)

func (r *RollingCatalogFeedDraftRequiredDescriptionRule) Check(item *RollingCatalogFeedDraft) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingCatalogFeedDraftRequiredPhoneRule struct {
	Message string
}

var _ RollingCatalogFeedDraftRule = (*RollingCatalogFeedDraftRequiredPhoneRule)(nil)

func (r *RollingCatalogFeedDraftRequiredPhoneRule) Check(item *RollingCatalogFeedDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingCatalogFeedDraftPhoneLengthRule struct {
	MaxLength int
}

var _ RollingCatalogFeedDraftRule = (*RollingCatalogFeedDraftPhoneLengthRule)(nil)

func (r *RollingCatalogFeedDraftPhoneLengthRule) Check(item *RollingCatalogFeedDraft) []string {
	size := len(item.Phone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCatalogFeedDraftCodeLengthRule struct {
	MaxLength int
}

var _ RollingCatalogFeedDraftRule = (*RollingCatalogFeedDraftCodeLengthRule)(nil)

func (r *RollingCatalogFeedDraftCodeLengthRule) Check(item *RollingCatalogFeedDraft) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingCatalogFeedDraftValidator runs every rule of a rolling catalog feed draft.
type RollingCatalogFeedDraftValidator struct {
	Rules []RollingCatalogFeedDraftRule
}

func (r *RollingCatalogFeedDraftValidator) Validate(item *RollingCatalogFeedDraft) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingCatalogFeedDraftValidator) RequireValid(item *RollingCatalogFeedDraft) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCatalogFeedDraftValidator) ValidateAll(items []*RollingCatalogFeedDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCatalogFeedDraftValidator() *RollingCatalogFeedDraftValidator {
	return &RollingCatalogFeedDraftValidator{
		Rules: []RollingCatalogFeedDraftRule{
			&RollingCatalogFeedDraftRequiredDescriptionRule{
				Message: "rolling catalog feed draft needs this field",
			},
			&RollingCatalogFeedDraftRequiredPhoneRule{Message: "rolling catalog feed draft needs an entry"},
			&RollingCatalogFeedDraftPhoneLengthRule{MaxLength: 80},
			&RollingCatalogFeedDraftCodeLengthRule{MaxLength: 1000},
		},
	}
}

// RollingCatalogFeedDraftStore keeps rolling catalog feed drafts by code.
type RollingCatalogFeedDraftStore interface {
	Find(code string) (*RollingCatalogFeedDraft, bool)
	Save(item *RollingCatalogFeedDraft)
	Remove(code string) bool
	List() []*RollingCatalogFeedDraft
}

// MemoryRollingCatalogFeedDraftStore keeps records in memory, in the order they were first saved.
type MemoryRollingCatalogFeedDraftStore struct {
	Items map[string]*RollingCatalogFeedDraft
	Order []string
}

var _ RollingCatalogFeedDraftStore = (*MemoryRollingCatalogFeedDraftStore)(nil)

func (m *MemoryRollingCatalogFeedDraftStore) Find(code string) (*RollingCatalogFeedDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingCatalogFeedDraftStore) Save(item *RollingCatalogFeedDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingCatalogFeedDraftStore) Remove(code string) bool {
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

func (m *MemoryRollingCatalogFeedDraftStore) List() []*RollingCatalogFeedDraft {
	out := []*RollingCatalogFeedDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingCatalogFeedDraftStore() RollingCatalogFeedDraftStore {
	return &MemoryRollingCatalogFeedDraftStore{Items: map[string]*RollingCatalogFeedDraft{}, Order: []string{}}
}

// CachedRollingCatalogFeedDraftStore serves reads from a short-lived cache in front of another store.
type CachedRollingCatalogFeedDraftStore struct {
	Inner  RollingCatalogFeedDraftStore
	Cache  *cache.TTLCache[*RollingCatalogFeedDraft]
	Hits   int
	Misses int
}

var _ RollingCatalogFeedDraftStore = (*CachedRollingCatalogFeedDraftStore)(nil)

func (c *CachedRollingCatalogFeedDraftStore) Find(code string) (*RollingCatalogFeedDraft, bool) {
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

func (c *CachedRollingCatalogFeedDraftStore) Save(item *RollingCatalogFeedDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingCatalogFeedDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingCatalogFeedDraftStore) List() []*RollingCatalogFeedDraft {
	return c.Inner.List()
}

func NewCachedRollingCatalogFeedDraftStore(inner RollingCatalogFeedDraftStore, ttl int, clockValue clock.Clock) RollingCatalogFeedDraftStore {
	return &CachedRollingCatalogFeedDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingCatalogFeedDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingCatalogFeedDraftQuery selects rolling catalog feed drafts. Empty fields match all.
type RollingCatalogFeedDraftQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (r *RollingCatalogFeedDraftQuery) Matches(item *RollingCatalogFeedDraft) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.DiscountRate < r.MinDiscountRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingCatalogFeedDraftQuery) Apply(items []*RollingCatalogFeedDraft) []*RollingCatalogFeedDraft {
	matched := collections.Filter(items, func(candidate *RollingCatalogFeedDraft) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingCatalogFeedDrafts(store RollingCatalogFeedDraftStore, query *RollingCatalogFeedDraftQuery) []*RollingCatalogFeedDraft {
	return query.Apply(store.List())
}

// RollingCatalogFeedDraftFactor is one step of the rolling catalog feed draft calculation.
type RollingCatalogFeedDraftFactor interface {
	Describe() string
	Adjust(item *RollingCatalogFeedDraft, value float64) float64
}

type RoundingRollingCatalogFeedDraftAdjuster struct {
	Step float64
}

var _ RollingCatalogFeedDraftFactor = (*RoundingRollingCatalogFeedDraftAdjuster)(nil)

func (r *RoundingRollingCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingCatalogFeedDraftAdjuster) Adjust(item *RollingCatalogFeedDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRollingCatalogFeedDraftAdjuster struct {
	Cap float64
}

var _ RollingCatalogFeedDraftFactor = (*CapRollingCatalogFeedDraftAdjuster)(nil)

func (c *CapRollingCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingCatalogFeedDraftAdjuster) Adjust(item *RollingCatalogFeedDraft, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRollingCatalogFeedDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingCatalogFeedDraftFactor = (*FlaggedRollingCatalogFeedDraftAdjuster)(nil)

func (f *FlaggedRollingCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingCatalogFeedDraftAdjuster) Adjust(item *RollingCatalogFeedDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RollingCatalogFeedDraftEngine runs the rolling catalog feed draft steps in order and keeps a trace of each.
type RollingCatalogFeedDraftEngine struct {
	Steps   []RollingCatalogFeedDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingCatalogFeedDraftEngine) Run(item *RollingCatalogFeedDraft) float64 {
	current := item.WeightedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingCatalogFeedDraftEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingCatalogFeedDraftEngine) EvaluateAll(items []*RollingCatalogFeedDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingCatalogFeedDraftEngine(flagsValue *flags.Registry) *RollingCatalogFeedDraftEngine {
	return &RollingCatalogFeedDraftEngine{
		Steps: []RollingCatalogFeedDraftFactor{
			&RoundingRollingCatalogFeedDraftAdjuster{Step: 0.25},
			&CapRollingCatalogFeedDraftAdjuster{Cap: 18925.0},
			&FlaggedRollingCatalogFeedDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-catalog-feed-draft-manual",
				Percent: 3.0,
			},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 93016.1,
	}
}

// RollingCatalogFeedDraftView how screens and exports show a rolling catalog feed draft.
type RollingCatalogFeedDraftView struct {
	Code            string
	Title           string
	DescriptionText string
	ReorderPoint    string
	DiscountRate    string
	PhoneText       string
	StatusLabel     string
}

func ToRollingCatalogFeedDraftView(item *RollingCatalogFeedDraft) *RollingCatalogFeedDraftView {
	return &RollingCatalogFeedDraftView{
		Code:            item.Code,
		Title:           item.Title,
		DescriptionText: text.Truncate(item.Description, 40),
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		PhoneText:       item.Phone,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRollingCatalogFeedDraftViews(items []*RollingCatalogFeedDraft) []*RollingCatalogFeedDraftView {
	views := []*RollingCatalogFeedDraftView{}
	for _, item := range items {
		views = append(views, ToRollingCatalogFeedDraftView(item))
	}
	return views
}

func SumRollingCatalogFeedDraftView(view *RollingCatalogFeedDraftView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedReorderPoint) + parsedDiscountRate, nil
}

// RollingCatalogFeedDraftService moves rolling catalog feed drafts through their life cycle and keeps a
// journal of what it did.
type RollingCatalogFeedDraftService struct {
	Store     RollingCatalogFeedDraftStore
	Validator *RollingCatalogFeedDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingCatalogFeedDraftEngine
}

func (r *RollingCatalogFeedDraftService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingCatalogFeedDraftService) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling catalog feed draft %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingCatalogFeedDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RollingCatalogFeedDraftService) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling catalog feed draft %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingCatalogFeedDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RollingCatalogFeedDraftService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling catalog feed draft %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingCatalogFeedDraftService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingCatalogFeedDraftService(store RollingCatalogFeedDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingCatalogFeedDraftService {
	return &RollingCatalogFeedDraftService{
		Store:     store,
		Validator: DefaultRollingCatalogFeedDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingCatalogFeedDraftEngine(flagsValue),
	}
}

// NormalizeRollingCatalogFeedDraftCode puts a rolling catalog feed draft code in its canonical RCFD- form.
func NormalizeRollingCatalogFeedDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCFD-") {
		return clean
	}
	return fmt.Sprintf("RCFD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RollingCatalogFeedDraftBudgetFit counts how many amounts fit in a budget of 43184.0, in order.
func RollingCatalogFeedDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43184.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
