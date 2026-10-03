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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultEndlessAislePlanStatus where a default endless aisle plan is in its life cycle.
type DefaultEndlessAislePlanStatus string

const (
	DefaultEndlessAislePlanStatusCreated   DefaultEndlessAislePlanStatus = "created"
	DefaultEndlessAislePlanStatusValidated DefaultEndlessAislePlanStatus = "validated"
	DefaultEndlessAislePlanStatusPublished DefaultEndlessAislePlanStatus = "published"
	DefaultEndlessAislePlanStatusRetired   DefaultEndlessAislePlanStatus = "retired"
)

// DefaultEndlessAislePlan is one default endless aisle plan, with what the planners need to act on it.
type DefaultEndlessAislePlan struct {
	Code       string
	Label      string
	Channel    string
	MarginRate float64
	Region     string
	Currency   string
	WindowDays int
	Status     DefaultEndlessAislePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultEndlessAislePlan) IsTerminal() bool {
	switch d.Status {
	case DefaultEndlessAislePlanStatusRetired:
		return true
	}
	return false
}

func (d *DefaultEndlessAislePlan) CanMoveTo(next DefaultEndlessAislePlanStatus) bool {
	switch d.Status {
	case DefaultEndlessAislePlanStatusCreated:
		return next == DefaultEndlessAislePlanStatusValidated || next == DefaultEndlessAislePlanStatusRetired
	case DefaultEndlessAislePlanStatusValidated:
		return next == DefaultEndlessAislePlanStatusRetired
	case DefaultEndlessAislePlanStatusPublished:
		switch next {
		case DefaultEndlessAislePlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultEndlessAislePlan) MoveTo(next DefaultEndlessAislePlanStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default endless aisle plan %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultEndlessAislePlan) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default endless aisle plan", d.Code)
}

func (d *DefaultEndlessAislePlan) AdjustedVolume() float64 {
	return math.Round((d.MarginRate-float64(d.WindowDays))*100) / 100
}

func (d *DefaultEndlessAislePlan) Copy() *DefaultEndlessAislePlan {
	return &DefaultEndlessAislePlan{
		Code:       d.Code,
		Label:      d.Label,
		Channel:    d.Channel,
		MarginRate: d.MarginRate,
		Region:     d.Region,
		Currency:   d.Currency,
		WindowDays: d.WindowDays,
		Status:     d.Status,
	}
}

func (d *DefaultEndlessAislePlan) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultEndlessAislePlan starts a default endless aisle plan in status created.
func NewDefaultEndlessAislePlan(code string, label string) *DefaultEndlessAislePlan {
	return &DefaultEndlessAislePlan{
		Code:       code,
		Label:      label,
		Channel:    "",
		MarginRate: 0.0,
		Region:     "",
		Currency:   "",
		WindowDays: 0,
		Status:     DefaultEndlessAislePlanStatusCreated,
	}
}

// DefaultEndlessAislePlanRule is a rule a default endless aisle plan must pass. Check returns its problems,
// or none.
type DefaultEndlessAislePlanRule interface {
	Check(item *DefaultEndlessAislePlan) []string
}

type DefaultEndlessAislePlanRequiredChannelRule struct {
	Message string
}

var _ DefaultEndlessAislePlanRule = (*DefaultEndlessAislePlanRequiredChannelRule)(nil)

func (d *DefaultEndlessAislePlanRequiredChannelRule) Check(item *DefaultEndlessAislePlan) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultEndlessAislePlanAllowedRegionRule struct {
	Allowed []string
}

var _ DefaultEndlessAislePlanRule = (*DefaultEndlessAislePlanAllowedRegionRule)(nil)

func (d *DefaultEndlessAislePlanAllowedRegionRule) Check(item *DefaultEndlessAislePlan) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is blocked", item.Region)}
	}
	return []string{}
}

type DefaultEndlessAislePlanMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultEndlessAislePlanRule = (*DefaultEndlessAislePlanMarginRateRangeRule)(nil)

func (d *DefaultEndlessAislePlanMarginRateRangeRule) Check(item *DefaultEndlessAislePlan) []string {
	value := item.MarginRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultEndlessAislePlanLabelLengthRule struct {
	MaxLength int
}

var _ DefaultEndlessAislePlanRule = (*DefaultEndlessAislePlanLabelLengthRule)(nil)

func (d *DefaultEndlessAislePlanLabelLengthRule) Check(item *DefaultEndlessAislePlan) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultEndlessAislePlanValidator runs every rule of a default endless aisle plan.
type DefaultEndlessAislePlanValidator struct {
	Rules []DefaultEndlessAislePlanRule
}

func (d *DefaultEndlessAislePlanValidator) Validate(item *DefaultEndlessAislePlan) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultEndlessAislePlanValidator) RequireValid(item *DefaultEndlessAislePlan) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultEndlessAislePlanValidator) ValidateAll(items []*DefaultEndlessAislePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultEndlessAislePlanValidator() *DefaultEndlessAislePlanValidator {
	return &DefaultEndlessAislePlanValidator{
		Rules: []DefaultEndlessAislePlanRule{
			&DefaultEndlessAislePlanRequiredChannelRule{Message: "default endless aisle plan needs an entry"},
			&DefaultEndlessAislePlanAllowedRegionRule{Allowed: []string{"capped", "batched", "regional"}},
			&DefaultEndlessAislePlanMarginRateRangeRule{Min: 6.5, Max: 277.7},
			&DefaultEndlessAislePlanLabelLengthRule{MaxLength: 32},
		},
	}
}

// DefaultEndlessAislePlanStore keeps default endless aisle plans by code.
type DefaultEndlessAislePlanStore interface {
	Find(code string) (*DefaultEndlessAislePlan, bool)
	Save(item *DefaultEndlessAislePlan)
	Remove(code string) bool
	List() []*DefaultEndlessAislePlan
}

// MemoryDefaultEndlessAislePlanStore keeps records in memory, in the order they were first saved.
type MemoryDefaultEndlessAislePlanStore struct {
	Items map[string]*DefaultEndlessAislePlan
	Order []string
}

var _ DefaultEndlessAislePlanStore = (*MemoryDefaultEndlessAislePlanStore)(nil)

func (m *MemoryDefaultEndlessAislePlanStore) Find(code string) (*DefaultEndlessAislePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultEndlessAislePlanStore) Save(item *DefaultEndlessAislePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultEndlessAislePlanStore) Remove(code string) bool {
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

func (m *MemoryDefaultEndlessAislePlanStore) List() []*DefaultEndlessAislePlan {
	out := []*DefaultEndlessAislePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultEndlessAislePlanStore() DefaultEndlessAislePlanStore {
	return &MemoryDefaultEndlessAislePlanStore{Items: map[string]*DefaultEndlessAislePlan{}, Order: []string{}}
}

// CachedDefaultEndlessAislePlanStore serves reads from a short-lived cache in front of another store.
type CachedDefaultEndlessAislePlanStore struct {
	Inner  DefaultEndlessAislePlanStore
	Cache  *cache.TTLCache[*DefaultEndlessAislePlan]
	Hits   int
	Misses int
}

var _ DefaultEndlessAislePlanStore = (*CachedDefaultEndlessAislePlanStore)(nil)

func (c *CachedDefaultEndlessAislePlanStore) Find(code string) (*DefaultEndlessAislePlan, bool) {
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

func (c *CachedDefaultEndlessAislePlanStore) Save(item *DefaultEndlessAislePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultEndlessAislePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultEndlessAislePlanStore) List() []*DefaultEndlessAislePlan {
	return c.Inner.List()
}

func NewCachedDefaultEndlessAislePlanStore(inner DefaultEndlessAislePlanStore, ttl int, clockValue clock.Clock) DefaultEndlessAislePlanStore {
	return &CachedDefaultEndlessAislePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultEndlessAislePlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultEndlessAislePlanQuery selects default endless aisle plans. Empty fields match all.
type DefaultEndlessAislePlanQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DefaultEndlessAislePlanQuery) Matches(item *DefaultEndlessAislePlan) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultEndlessAislePlanQuery) Apply(items []*DefaultEndlessAislePlan) []*DefaultEndlessAislePlan {
	matched := collections.Filter(items, func(candidate *DefaultEndlessAislePlan) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultEndlessAislePlans(store DefaultEndlessAislePlanStore, query *DefaultEndlessAislePlanQuery) []*DefaultEndlessAislePlan {
	return query.Apply(store.List())
}

// DefaultEndlessAislePlanView how screens and exports show a default endless aisle plan.
type DefaultEndlessAislePlanView struct {
	Code        string
	Label       string
	Channel     string
	MarginRate  string
	RegionText  string
	Currency    string
	WindowDays  string
	StatusLabel string
}

func ToDefaultEndlessAislePlanView(item *DefaultEndlessAislePlan) *DefaultEndlessAislePlanView {
	return &DefaultEndlessAislePlanView{
		Code:        item.Code,
		Label:       item.Label,
		Channel:     item.Channel,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		RegionText:  item.Region,
		Currency:    item.Currency,
		WindowDays:  strconv.Itoa(item.WindowDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultEndlessAislePlanViews(items []*DefaultEndlessAislePlan) []*DefaultEndlessAislePlanView {
	views := []*DefaultEndlessAislePlanView{}
	for _, item := range items {
		views = append(views, ToDefaultEndlessAislePlanView(item))
	}
	return views
}

func SumDefaultEndlessAislePlanView(view *DefaultEndlessAislePlanView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedMarginRate + float64(parsedWindowDays), nil
}

// DefaultEndlessAislePlanService moves default endless aisle plans through their life cycle and keeps a
// journal of what it did.
type DefaultEndlessAislePlanService struct {
	Store     DefaultEndlessAislePlanStore
	Validator *DefaultEndlessAislePlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultEndlessAislePlanService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultEndlessAislePlanService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default endless aisle plan %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultEndlessAislePlanStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DefaultEndlessAislePlanService) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default endless aisle plan %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultEndlessAislePlanStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DefaultEndlessAislePlanService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultEndlessAislePlanService(store DefaultEndlessAislePlanStore, clockValue clock.Clock) *DefaultEndlessAislePlanService {
	return &DefaultEndlessAislePlanService{
		Store:     store,
		Validator: DefaultDefaultEndlessAislePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DefaultEndlessAislePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// DefaultEndlessAislePlanBudgetFit counts how many amounts fit in a budget of 52627.0, in order.
func DefaultEndlessAislePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52627.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDefaultEndlessAislePlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
