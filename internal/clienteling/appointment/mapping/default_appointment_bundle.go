package mapping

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

// DefaultAppointmentBundleStatus where a default appointment bundle is in its life cycle.
type DefaultAppointmentBundleStatus string

const (
	DefaultAppointmentBundleStatusNew     DefaultAppointmentBundleStatus = "new"
	DefaultAppointmentBundleStatusQueued  DefaultAppointmentBundleStatus = "queued"
	DefaultAppointmentBundleStatusRunning DefaultAppointmentBundleStatus = "running"
	DefaultAppointmentBundleStatusDone    DefaultAppointmentBundleStatus = "done"
	DefaultAppointmentBundleStatusFailed  DefaultAppointmentBundleStatus = "failed"
)

// DefaultAppointmentBundle is the record of a default appointment bundle and its current status.
type DefaultAppointmentBundle struct {
	Code     string
	Name     string
	Archived bool
	Phone    string
	Approved bool
	TaxCode  string
	Channel  string
	Cost     float64
	Status   DefaultAppointmentBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAppointmentBundle) IsTerminal() bool {
	switch d.Status {
	case DefaultAppointmentBundleStatusFailed:
		return true
	}
	return false
}

func (d *DefaultAppointmentBundle) CanMoveTo(next DefaultAppointmentBundleStatus) bool {
	switch d.Status {
	case DefaultAppointmentBundleStatusNew:
		return next == DefaultAppointmentBundleStatusDone
	case DefaultAppointmentBundleStatusQueued:
		return next == DefaultAppointmentBundleStatusRunning || next == DefaultAppointmentBundleStatusDone
	case DefaultAppointmentBundleStatusRunning:
		switch next {
		case DefaultAppointmentBundleStatusDone, DefaultAppointmentBundleStatusFailed:
			return true
		}
		return false
	case DefaultAppointmentBundleStatusDone:
		return next == DefaultAppointmentBundleStatusFailed
	}
	return false
}

func (d *DefaultAppointmentBundle) MoveTo(next DefaultAppointmentBundleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default appointment bundle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultAppointmentBundle) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DefaultAppointmentBundle) MeasuredValue() float64 {
	return d.Cost
}

func (d *DefaultAppointmentBundle) Copy() *DefaultAppointmentBundle {
	return &DefaultAppointmentBundle{
		Code:     d.Code,
		Name:     d.Name,
		Archived: d.Archived,
		Phone:    d.Phone,
		Approved: d.Approved,
		TaxCode:  d.TaxCode,
		Channel:  d.Channel,
		Cost:     d.Cost,
		Status:   d.Status,
	}
}

func (d *DefaultAppointmentBundle) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultAppointmentBundle starts a default appointment bundle in status new.
func NewDefaultAppointmentBundle(code string, name string) *DefaultAppointmentBundle {
	return &DefaultAppointmentBundle{
		Code:     code,
		Name:     name,
		Archived: false,
		Phone:    "",
		Approved: false,
		TaxCode:  "",
		Channel:  "",
		Cost:     0.0,
		Status:   DefaultAppointmentBundleStatusNew,
	}
}

// DefaultAppointmentBundleRule is a rule a default appointment bundle must pass. Check returns its problems,
// or none.
type DefaultAppointmentBundleRule interface {
	Check(item *DefaultAppointmentBundle) []string
}

type DefaultAppointmentBundleRequiredCodeRule struct {
	Message string
}

var _ DefaultAppointmentBundleRule = (*DefaultAppointmentBundleRequiredCodeRule)(nil)

func (d *DefaultAppointmentBundleRequiredCodeRule) Check(item *DefaultAppointmentBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultAppointmentBundlePhoneLengthRule struct {
	MaxLength int
}

var _ DefaultAppointmentBundleRule = (*DefaultAppointmentBundlePhoneLengthRule)(nil)

func (d *DefaultAppointmentBundlePhoneLengthRule) Check(item *DefaultAppointmentBundle) []string {
	size := len(item.Phone)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAppointmentBundleArchivedGuardRule struct {
	Limit float64
}

var _ DefaultAppointmentBundleRule = (*DefaultAppointmentBundleArchivedGuardRule)(nil)

func (d *DefaultAppointmentBundleArchivedGuardRule) Check(item *DefaultAppointmentBundle) []string {
	if item.Archived && item.Cost > d.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while archived", item.Cost, d.Limit)}
	}
	return []string{}
}

type DefaultAppointmentBundleAllowedPhoneRule struct {
	Allowed []string
}

var _ DefaultAppointmentBundleRule = (*DefaultAppointmentBundleAllowedPhoneRule)(nil)

func (d *DefaultAppointmentBundleAllowedPhoneRule) Check(item *DefaultAppointmentBundle) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is unknown", item.Phone)}
	}
	return []string{}
}

type DefaultAppointmentBundleNameLengthRule struct {
	MaxLength int
}

var _ DefaultAppointmentBundleRule = (*DefaultAppointmentBundleNameLengthRule)(nil)

func (d *DefaultAppointmentBundleNameLengthRule) Check(item *DefaultAppointmentBundle) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultAppointmentBundleValidator runs every rule of a default appointment bundle.
type DefaultAppointmentBundleValidator struct {
	Rules []DefaultAppointmentBundleRule
}

func (d *DefaultAppointmentBundleValidator) Validate(item *DefaultAppointmentBundle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultAppointmentBundleValidator) RequireValid(item *DefaultAppointmentBundle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAppointmentBundleValidator) ValidateAll(items []*DefaultAppointmentBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAppointmentBundleValidator() *DefaultAppointmentBundleValidator {
	return &DefaultAppointmentBundleValidator{
		Rules: []DefaultAppointmentBundleRule{
			&DefaultAppointmentBundleRequiredCodeRule{Message: "default appointment bundle needs this field"},
			&DefaultAppointmentBundlePhoneLengthRule{MaxLength: 120},
			&DefaultAppointmentBundleArchivedGuardRule{Limit: 2.8},
			&DefaultAppointmentBundleAllowedPhoneRule{Allowed: []string{}},
			&DefaultAppointmentBundleNameLengthRule{MaxLength: 80},
		},
	}
}

// DefaultAppointmentBundleStore keeps default appointment bundles by code.
type DefaultAppointmentBundleStore interface {
	Find(code string) (*DefaultAppointmentBundle, bool)
	Save(item *DefaultAppointmentBundle)
	Remove(code string) bool
	List() []*DefaultAppointmentBundle
}

// MemoryDefaultAppointmentBundleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAppointmentBundleStore struct {
	Items map[string]*DefaultAppointmentBundle
	Order []string
}

var _ DefaultAppointmentBundleStore = (*MemoryDefaultAppointmentBundleStore)(nil)

func (m *MemoryDefaultAppointmentBundleStore) Find(code string) (*DefaultAppointmentBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAppointmentBundleStore) Save(item *DefaultAppointmentBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAppointmentBundleStore) Remove(code string) bool {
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

func (m *MemoryDefaultAppointmentBundleStore) List() []*DefaultAppointmentBundle {
	out := []*DefaultAppointmentBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAppointmentBundleStore() DefaultAppointmentBundleStore {
	return &MemoryDefaultAppointmentBundleStore{
		Items: map[string]*DefaultAppointmentBundle{},
		Order: []string{},
	}
}

// CachedDefaultAppointmentBundleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAppointmentBundleStore struct {
	Inner  DefaultAppointmentBundleStore
	Cache  *cache.TTLCache[*DefaultAppointmentBundle]
	Hits   int
	Misses int
}

var _ DefaultAppointmentBundleStore = (*CachedDefaultAppointmentBundleStore)(nil)

func (c *CachedDefaultAppointmentBundleStore) Find(code string) (*DefaultAppointmentBundle, bool) {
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

func (c *CachedDefaultAppointmentBundleStore) Save(item *DefaultAppointmentBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAppointmentBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAppointmentBundleStore) List() []*DefaultAppointmentBundle {
	return c.Inner.List()
}

func NewCachedDefaultAppointmentBundleStore(inner DefaultAppointmentBundleStore, ttl int, clockValue clock.Clock) DefaultAppointmentBundleStore {
	return &CachedDefaultAppointmentBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAppointmentBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAppointmentBundleQuery selects default appointment bundles. Empty fields match all.
type DefaultAppointmentBundleQuery struct {
	Channel  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (d *DefaultAppointmentBundleQuery) Matches(item *DefaultAppointmentBundle) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.Cost < d.MinCost {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultAppointmentBundleQuery) Apply(items []*DefaultAppointmentBundle) []*DefaultAppointmentBundle {
	matched := collections.Filter(items, func(candidate *DefaultAppointmentBundle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAppointmentBundles(store DefaultAppointmentBundleStore, query *DefaultAppointmentBundleQuery) []*DefaultAppointmentBundle {
	return query.Apply(store.List())
}

// DefaultAppointmentBundleView how screens and exports show a default appointment bundle.
type DefaultAppointmentBundleView struct {
	Code         string
	Name         string
	ArchivedText string
	Phone        string
	ApprovedText string
	TaxCodeText  string
	Channel      string
	CostText     string
	StatusLabel  string
}

func ToDefaultAppointmentBundleView(item *DefaultAppointmentBundle) *DefaultAppointmentBundleView {
	return &DefaultAppointmentBundleView{
		Code:         text.Truncate(item.Code, 64),
		Name:         text.Truncate(item.Name, 120),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Phone:        item.Phone,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		TaxCodeText:  item.TaxCode,
		Channel:      item.Channel,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultAppointmentBundleViews(items []*DefaultAppointmentBundle) []*DefaultAppointmentBundleView {
	views := []*DefaultAppointmentBundleView{}
	for _, item := range items {
		views = append(views, ToDefaultAppointmentBundleView(item))
	}
	return views
}

func SumDefaultAppointmentBundleView(view *DefaultAppointmentBundleView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCost, nil
}

// DefaultAppointmentBundleReport totals of default appointment bundles by channel.
type DefaultAppointmentBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAppointmentBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAppointmentBundleReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultAppointmentBundleReport(title string, items []*DefaultAppointmentBundle, clockValue clock.Clock) *DefaultAppointmentBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DefaultAppointmentBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultAppointmentBundleBudgetFit counts how many amounts fit in a budget of 32321.0, in order.
func DefaultAppointmentBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32321.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDefaultAppointmentBundleCode puts a default appointment bundle code in its canonical DAB- form.
func NormalizeDefaultAppointmentBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DAB-") {
		return clean
	}
	return fmt.Sprintf("DAB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDefaultAppointmentBundle names the band a default appointment bundle score falls in.
func ClassifyDefaultAppointmentBundle(score float64) string {
	if score < 10.4 {
		return "medium"
	}
	if score < 61.1 {
		return "elevated"
	}
	if score < 78.4 {
		return "low"
	}
	return "critical"
}

func DefaultAppointmentBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
