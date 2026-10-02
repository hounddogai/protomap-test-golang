package budget

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingTargetStatus where a onboarding target is in its life cycle.
type OnboardingTargetStatus string

const (
	OnboardingTargetStatusCreated   OnboardingTargetStatus = "created"
	OnboardingTargetStatusValidated OnboardingTargetStatus = "validated"
	OnboardingTargetStatusPublished OnboardingTargetStatus = "published"
	OnboardingTargetStatusRetired   OnboardingTargetStatus = "retired"
)

// OnboardingTarget is a onboarding target as the onboarding team keeps it.
type OnboardingTarget struct {
	Code      string
	Name      string
	VendorID  string
	ShelfCode string
	Approved  bool
	Phone     string
	Rate      float64
	Title     string
	Status    OnboardingTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingTarget) IsTerminal() bool {
	switch o.Status {
	case OnboardingTargetStatusRetired:
		return true
	}
	return false
}

func (o *OnboardingTarget) CanMoveTo(next OnboardingTargetStatus) bool {
	switch o.Status {
	case OnboardingTargetStatusCreated:
		return next == OnboardingTargetStatusValidated || next == OnboardingTargetStatusRetired
	case OnboardingTargetStatusValidated:
		return next == OnboardingTargetStatusPublished || next == OnboardingTargetStatusRetired
	case OnboardingTargetStatusPublished:
		switch next {
		case OnboardingTargetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingTarget) MoveTo(next OnboardingTargetStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding target %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingTarget) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Name)
}

func (o *OnboardingTarget) MeasuredValue() float64 {
	return o.Rate
}

func (o *OnboardingTarget) Copy() *OnboardingTarget {
	return &OnboardingTarget{
		Code:      o.Code,
		Name:      o.Name,
		VendorID:  o.VendorID,
		ShelfCode: o.ShelfCode,
		Approved:  o.Approved,
		Phone:     o.Phone,
		Rate:      o.Rate,
		Title:     o.Title,
		Status:    o.Status,
	}
}

func (o *OnboardingTarget) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOnboardingTarget starts a onboarding target in status created.
func NewOnboardingTarget(code string, name string) *OnboardingTarget {
	return &OnboardingTarget{
		Code:      code,
		Name:      name,
		VendorID:  "",
		ShelfCode: "",
		Approved:  false,
		Phone:     "",
		Rate:      0.0,
		Title:     "",
		Status:    OnboardingTargetStatusCreated,
	}
}

// OnboardingTargetRule is a rule a onboarding target must pass. Check returns its problems, or none.
type OnboardingTargetRule interface {
	Check(item *OnboardingTarget) []string
}

type OnboardingTargetNameLengthRule struct {
	MaxLength int
}

var _ OnboardingTargetRule = (*OnboardingTargetNameLengthRule)(nil)

func (o *OnboardingTargetNameLengthRule) Check(item *OnboardingTarget) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingTargetCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingTargetRule = (*OnboardingTargetCodeLengthRule)(nil)

func (o *OnboardingTargetCodeLengthRule) Check(item *OnboardingTarget) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingTargetAllowedTitleRule struct {
	Allowed []string
}

var _ OnboardingTargetRule = (*OnboardingTargetAllowedTitleRule)(nil)

func (o *OnboardingTargetAllowedTitleRule) Check(item *OnboardingTarget) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is too long", item.Title)}
	}
	return []string{}
}

// OnboardingTargetValidator runs every rule of a onboarding target.
type OnboardingTargetValidator struct {
	Rules []OnboardingTargetRule
}

func (o *OnboardingTargetValidator) Validate(item *OnboardingTarget) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingTargetValidator) RequireValid(item *OnboardingTarget) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingTargetValidator) ValidateAll(items []*OnboardingTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingTargetValidator() *OnboardingTargetValidator {
	return &OnboardingTargetValidator{
		Rules: []OnboardingTargetRule{
			&OnboardingTargetNameLengthRule{MaxLength: 1000},
			&OnboardingTargetCodeLengthRule{MaxLength: 86400},
			&OnboardingTargetAllowedTitleRule{Allowed: []string{"pending", "default"}},
		},
	}
}

// OnboardingTargetStore keeps onboarding targets by code.
type OnboardingTargetStore interface {
	Find(code string) (*OnboardingTarget, bool)
	Save(item *OnboardingTarget)
	Remove(code string) bool
	List() []*OnboardingTarget
}

// MemoryOnboardingTargetStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingTargetStore struct {
	Items map[string]*OnboardingTarget
	Order []string
}

var _ OnboardingTargetStore = (*MemoryOnboardingTargetStore)(nil)

func (m *MemoryOnboardingTargetStore) Find(code string) (*OnboardingTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingTargetStore) Save(item *OnboardingTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingTargetStore) Remove(code string) bool {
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

func (m *MemoryOnboardingTargetStore) List() []*OnboardingTarget {
	out := []*OnboardingTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingTargetStore() OnboardingTargetStore {
	return &MemoryOnboardingTargetStore{Items: map[string]*OnboardingTarget{}, Order: []string{}}
}

// CachedOnboardingTargetStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingTargetStore struct {
	Inner  OnboardingTargetStore
	Cache  *cache.TTLCache[*OnboardingTarget]
	Hits   int
	Misses int
}

var _ OnboardingTargetStore = (*CachedOnboardingTargetStore)(nil)

func (c *CachedOnboardingTargetStore) Find(code string) (*OnboardingTarget, bool) {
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

func (c *CachedOnboardingTargetStore) Save(item *OnboardingTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingTargetStore) List() []*OnboardingTarget {
	return c.Inner.List()
}

func NewCachedOnboardingTargetStore(inner OnboardingTargetStore, ttl int, clockValue clock.Clock) OnboardingTargetStore {
	return &CachedOnboardingTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingTargetQuery selects onboarding targets. Empty fields match all.
type OnboardingTargetQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (o *OnboardingTargetQuery) Matches(item *OnboardingTarget) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Rate < o.MinRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingTargetQuery) Apply(items []*OnboardingTarget) []*OnboardingTarget {
	matched := collections.Filter(items, func(candidate *OnboardingTarget) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingTargets(store OnboardingTargetStore, query *OnboardingTargetQuery) []*OnboardingTarget {
	return query.Apply(store.List())
}

// OnboardingTargetReport totals of onboarding targets by name.
type OnboardingTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingTargetReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingTargetReport(title string, items []*OnboardingTarget, clockValue clock.Clock) *OnboardingTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &OnboardingTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OnboardingTargetManager moves onboarding targets through their life cycle and keeps a journal of what it
// did.
type OnboardingTargetManager struct {
	Store     OnboardingTargetStore
	Validator *OnboardingTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OnboardingTargetManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingTargetManager) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding target %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OnboardingTargetManager) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding target %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OnboardingTargetManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingTargetManager(store OnboardingTargetStore, clockValue clock.Clock) *OnboardingTargetManager {
	return &OnboardingTargetManager{
		Store:     store,
		Validator: DefaultOnboardingTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OnboardingTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// OnboardingTargetBudgetFit counts how many amounts fit in a budget of 86737.0, in order.
func OnboardingTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86737.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeOnboardingTargetCode puts a onboarding target code in its canonical OT- form.
func NormalizeOnboardingTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OT-") {
		return clean
	}
	return fmt.Sprintf("OT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOnboardingTarget names the band a onboarding target score falls in.
func ClassifyOnboardingTarget(score float64) string {
	if score < 4.3 {
		return "low"
	}
	if score < 44.9 {
		return "critical"
	}
	if score < 73.6 {
		return "ok"
	}
	return "minimal"
}
