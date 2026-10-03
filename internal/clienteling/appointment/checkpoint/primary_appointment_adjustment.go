package checkpoint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryAppointmentAdjustmentStatus where a primary appointment adjustment is in its life cycle.
type PrimaryAppointmentAdjustmentStatus string

const (
	PrimaryAppointmentAdjustmentStatusCreated   PrimaryAppointmentAdjustmentStatus = "created"
	PrimaryAppointmentAdjustmentStatusValidated PrimaryAppointmentAdjustmentStatus = "validated"
	PrimaryAppointmentAdjustmentStatusPublished PrimaryAppointmentAdjustmentStatus = "published"
	PrimaryAppointmentAdjustmentStatusRetired   PrimaryAppointmentAdjustmentStatus = "retired"
)

// PrimaryAppointmentAdjustment is one primary appointment adjustment, with what the planners need to act on
// it.
type PrimaryAppointmentAdjustment struct {
	Code         string
	Label        string
	ContactEmail string
	PackSize     int
	Attempts     int
	StartsAt     int
	Status       PrimaryAppointmentAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryAppointmentAdjustment) IsTerminal() bool {
	switch p.Status {
	case PrimaryAppointmentAdjustmentStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryAppointmentAdjustment) CanMoveTo(next PrimaryAppointmentAdjustmentStatus) bool {
	switch p.Status {
	case PrimaryAppointmentAdjustmentStatusCreated:
		return next == PrimaryAppointmentAdjustmentStatusValidated
	case PrimaryAppointmentAdjustmentStatusValidated:
		switch next {
		case PrimaryAppointmentAdjustmentStatusPublished:
			return true
		}
		return false
	case PrimaryAppointmentAdjustmentStatusPublished:
		switch next {
		case PrimaryAppointmentAdjustmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryAppointmentAdjustment) MoveTo(next PrimaryAppointmentAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary appointment adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryAppointmentAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary appointment adjustment", p.Code)
}

func (p *PrimaryAppointmentAdjustment) ProjectedLoad() float64 {
	return math.Round(float64(p.StartsAt)*float64(p.Attempts)*100) / 100
}

func (p *PrimaryAppointmentAdjustment) Copy() *PrimaryAppointmentAdjustment {
	return &PrimaryAppointmentAdjustment{
		Code:         p.Code,
		Label:        p.Label,
		ContactEmail: p.ContactEmail,
		PackSize:     p.PackSize,
		Attempts:     p.Attempts,
		StartsAt:     p.StartsAt,
		Status:       p.Status,
	}
}

func (p *PrimaryAppointmentAdjustment) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryAppointmentAdjustment starts a primary appointment adjustment in status created.
func NewPrimaryAppointmentAdjustment(code string, label string) *PrimaryAppointmentAdjustment {
	return &PrimaryAppointmentAdjustment{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		PackSize:     0,
		Attempts:     0,
		StartsAt:     0,
		Status:       PrimaryAppointmentAdjustmentStatusCreated,
	}
}

// PrimaryAppointmentAdjustmentRule is a rule a primary appointment adjustment must pass. Check returns its
// problems, or none.
type PrimaryAppointmentAdjustmentRule interface {
	Check(item *PrimaryAppointmentAdjustment) []string
}

type PrimaryAppointmentAdjustmentAllowedContactEmailRule struct {
	Allowed []string
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentAllowedContactEmailRule)(nil)

func (p *PrimaryAppointmentAdjustmentAllowedContactEmailRule) Check(item *PrimaryAppointmentAdjustment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is out of range", item.ContactEmail)}
	}
	return []string{}
}

type PrimaryAppointmentAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentLabelLengthRule)(nil)

func (p *PrimaryAppointmentAdjustmentLabelLengthRule) Check(item *PrimaryAppointmentAdjustment) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryAppointmentAdjustmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentStartsAtRangeRule)(nil)

func (p *PrimaryAppointmentAdjustmentStartsAtRangeRule) Check(item *PrimaryAppointmentAdjustment) []string {
	value := item.StartsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryAppointmentAdjustmentRequiredCodeRule struct {
	Message string
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentRequiredCodeRule)(nil)

func (p *PrimaryAppointmentAdjustmentRequiredCodeRule) Check(item *PrimaryAppointmentAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryAppointmentAdjustmentRequiredContactEmailRule struct {
	Message string
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentRequiredContactEmailRule)(nil)

func (p *PrimaryAppointmentAdjustmentRequiredContactEmailRule) Check(item *PrimaryAppointmentAdjustment) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryAppointmentAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryAppointmentAdjustmentRule = (*PrimaryAppointmentAdjustmentCodeLengthRule)(nil)

func (p *PrimaryAppointmentAdjustmentCodeLengthRule) Check(item *PrimaryAppointmentAdjustment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryAppointmentAdjustmentValidator runs every rule of a primary appointment adjustment.
type PrimaryAppointmentAdjustmentValidator struct {
	Rules []PrimaryAppointmentAdjustmentRule
}

func (p *PrimaryAppointmentAdjustmentValidator) Validate(item *PrimaryAppointmentAdjustment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryAppointmentAdjustmentValidator) RequireValid(item *PrimaryAppointmentAdjustment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryAppointmentAdjustmentValidator) ValidateAll(items []*PrimaryAppointmentAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryAppointmentAdjustmentValidator() *PrimaryAppointmentAdjustmentValidator {
	return &PrimaryAppointmentAdjustmentValidator{
		Rules: []PrimaryAppointmentAdjustmentRule{
			&PrimaryAppointmentAdjustmentAllowedContactEmailRule{Allowed: []string{"pending"}},
			&PrimaryAppointmentAdjustmentLabelLengthRule{MaxLength: 255},
			&PrimaryAppointmentAdjustmentStartsAtRangeRule{Min: 16, Max: 255},
			&PrimaryAppointmentAdjustmentRequiredCodeRule{
				Message: "primary appointment adjustment needs a value",
			},
			&PrimaryAppointmentAdjustmentRequiredContactEmailRule{
				Message: "primary appointment adjustment needs a value",
			},
			&PrimaryAppointmentAdjustmentCodeLengthRule{MaxLength: 120},
		},
	}
}

// PrimaryAppointmentAdjustmentStore keeps primary appointment adjustments by code.
type PrimaryAppointmentAdjustmentStore interface {
	Find(code string) (*PrimaryAppointmentAdjustment, bool)
	Save(item *PrimaryAppointmentAdjustment)
	Remove(code string) bool
	List() []*PrimaryAppointmentAdjustment
}

// MemoryPrimaryAppointmentAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryAppointmentAdjustmentStore struct {
	Items map[string]*PrimaryAppointmentAdjustment
	Order []string
}

var _ PrimaryAppointmentAdjustmentStore = (*MemoryPrimaryAppointmentAdjustmentStore)(nil)

func (m *MemoryPrimaryAppointmentAdjustmentStore) Find(code string) (*PrimaryAppointmentAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryAppointmentAdjustmentStore) Save(item *PrimaryAppointmentAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryAppointmentAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryPrimaryAppointmentAdjustmentStore) List() []*PrimaryAppointmentAdjustment {
	out := []*PrimaryAppointmentAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryAppointmentAdjustmentStore() PrimaryAppointmentAdjustmentStore {
	return &MemoryPrimaryAppointmentAdjustmentStore{
		Items: map[string]*PrimaryAppointmentAdjustment{},
		Order: []string{},
	}
}

// CachedPrimaryAppointmentAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryAppointmentAdjustmentStore struct {
	Inner  PrimaryAppointmentAdjustmentStore
	Cache  *cache.TTLCache[*PrimaryAppointmentAdjustment]
	Hits   int
	Misses int
}

var _ PrimaryAppointmentAdjustmentStore = (*CachedPrimaryAppointmentAdjustmentStore)(nil)

func (c *CachedPrimaryAppointmentAdjustmentStore) Find(code string) (*PrimaryAppointmentAdjustment, bool) {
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

func (c *CachedPrimaryAppointmentAdjustmentStore) Save(item *PrimaryAppointmentAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryAppointmentAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryAppointmentAdjustmentStore) List() []*PrimaryAppointmentAdjustment {
	return c.Inner.List()
}

func NewCachedPrimaryAppointmentAdjustmentStore(inner PrimaryAppointmentAdjustmentStore, ttl int, clockValue clock.Clock) PrimaryAppointmentAdjustmentStore {
	return &CachedPrimaryAppointmentAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryAppointmentAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryAppointmentAdjustmentQuery selects primary appointment adjustments. Empty fields match all.
type PrimaryAppointmentAdjustmentQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (p *PrimaryAppointmentAdjustmentQuery) Matches(item *PrimaryAppointmentAdjustment) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Attempts < p.MinAttempts {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryAppointmentAdjustmentQuery) Apply(items []*PrimaryAppointmentAdjustment) []*PrimaryAppointmentAdjustment {
	matched := collections.Filter(items, func(candidate *PrimaryAppointmentAdjustment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryAppointmentAdjustments(store PrimaryAppointmentAdjustmentStore, query *PrimaryAppointmentAdjustmentQuery) []*PrimaryAppointmentAdjustment {
	return query.Apply(store.List())
}

// PrimaryAppointmentAdjustmentView how screens and exports show a primary appointment adjustment.
type PrimaryAppointmentAdjustmentView struct {
	Code             string
	Label            string
	ContactEmailText string
	PackSize         string
	Attempts         string
	StartsAt         string
	StatusLabel      string
}

func ToPrimaryAppointmentAdjustmentView(item *PrimaryAppointmentAdjustment) *PrimaryAppointmentAdjustmentView {
	return &PrimaryAppointmentAdjustmentView{
		Code:             text.Truncate(item.Code, 120),
		Label:            item.Label,
		ContactEmailText: item.ContactEmail,
		PackSize:         strconv.Itoa(item.PackSize),
		Attempts:         strconv.Itoa(item.Attempts),
		StartsAt:         strconv.Itoa(item.StartsAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryAppointmentAdjustmentViews(items []*PrimaryAppointmentAdjustment) []*PrimaryAppointmentAdjustmentView {
	views := []*PrimaryAppointmentAdjustmentView{}
	for _, item := range items {
		views = append(views, ToPrimaryAppointmentAdjustmentView(item))
	}
	return views
}

func SumPrimaryAppointmentAdjustmentView(view *PrimaryAppointmentAdjustmentView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedAttempts) + float64(parsedStartsAt), nil
}

// PrimaryAppointmentAdjustmentReport totals of primary appointment adjustments by label.
type PrimaryAppointmentAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryAppointmentAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryAppointmentAdjustmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryAppointmentAdjustmentReport(title string, items []*PrimaryAppointmentAdjustment, clockValue clock.Clock) *PrimaryAppointmentAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *PrimaryAppointmentAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryAppointmentAdjustment) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryAppointmentAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryAppointmentAdjustmentService moves primary appointment adjustments through their life cycle and
// keeps a journal of what it did.
type PrimaryAppointmentAdjustmentService struct {
	Store     PrimaryAppointmentAdjustmentStore
	Validator *PrimaryAppointmentAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryAppointmentAdjustmentService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryAppointmentAdjustmentService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary appointment adjustment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryAppointmentAdjustmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryAppointmentAdjustmentService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary appointment adjustment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryAppointmentAdjustmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryAppointmentAdjustmentService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryAppointmentAdjustmentService(store PrimaryAppointmentAdjustmentStore, clockValue clock.Clock) *PrimaryAppointmentAdjustmentService {
	return &PrimaryAppointmentAdjustmentService{
		Store:     store,
		Validator: DefaultPrimaryAppointmentAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPrimaryAppointmentAdjustment names the band a primary appointment adjustment score falls in.
func ClassifyPrimaryAppointmentAdjustment(score float64) string {
	if score < 39.6 {
		return "high"
	}
	if score < 70.4 {
		return "low"
	}
	if score < 80.5 {
		return "medium"
	}
	return "ok"
}

func PrimaryAppointmentAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// PrimaryAppointmentAdjustmentBudgetFit counts how many amounts fit in a budget of 91999.0, in order.
func PrimaryAppointmentAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91999.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryAppointmentAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
