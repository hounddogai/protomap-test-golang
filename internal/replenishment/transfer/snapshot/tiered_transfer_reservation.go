package snapshot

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

// TieredTransferReservationStatus where a tiered transfer reservation is in its life cycle.
type TieredTransferReservationStatus string

const (
	TieredTransferReservationStatusRequested TieredTransferReservationStatus = "requested"
	TieredTransferReservationStatusGranted   TieredTransferReservationStatus = "granted"
	TieredTransferReservationStatusRevoked   TieredTransferReservationStatus = "revoked"
	TieredTransferReservationStatusExpired   TieredTransferReservationStatus = "expired"
)

// TieredTransferReservation is a tiered transfer reservation as the transfer team keeps it.
type TieredTransferReservation struct {
	Code      string
	Label     string
	ListPrice float64
	Segment   string
	GraceDays int
	Timezone  string
	Limit     int
	Maximum   float64
	Reviewer  string
	Phone     string
	Source    string
	Status    TieredTransferReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ttr *TieredTransferReservation) IsTerminal() bool {
	switch ttr.Status {
	case TieredTransferReservationStatusExpired:
		return true
	}
	return false
}

func (ttr *TieredTransferReservation) CanMoveTo(next TieredTransferReservationStatus) bool {
	switch ttr.Status {
	case TieredTransferReservationStatusRequested:
		return next == TieredTransferReservationStatusExpired
	case TieredTransferReservationStatusGranted:
		return next == TieredTransferReservationStatusRevoked || next == TieredTransferReservationStatusExpired
	case TieredTransferReservationStatusRevoked:
		switch next {
		case TieredTransferReservationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (ttr *TieredTransferReservation) MoveTo(next TieredTransferReservationStatus) error {
	if !ttr.CanMoveTo(next) {
		return fmt.Errorf("tiered transfer reservation %v cannot move from %v to %v", ttr.Code, ttr.Status, next)
	}
	ttr.Status = next
	return nil
}

func (ttr *TieredTransferReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", ttr.Code, ttr.Label)
}

func (ttr *TieredTransferReservation) EffectiveVolume() float64 {
	return math.Round((ttr.Maximum-float64(ttr.GraceDays))*100) / 100
}

func (ttr *TieredTransferReservation) Copy() *TieredTransferReservation {
	return &TieredTransferReservation{
		Code:      ttr.Code,
		Label:     ttr.Label,
		ListPrice: ttr.ListPrice,
		Segment:   ttr.Segment,
		GraceDays: ttr.GraceDays,
		Timezone:  ttr.Timezone,
		Limit:     ttr.Limit,
		Maximum:   ttr.Maximum,
		Reviewer:  ttr.Reviewer,
		Phone:     ttr.Phone,
		Source:    ttr.Source,
		Status:    ttr.Status,
	}
}

func (ttr *TieredTransferReservation) GroupKey() string {
	return text.Normalize(ttr.Segment)
}

// NewTieredTransferReservation starts a tiered transfer reservation in status requested.
func NewTieredTransferReservation(code string, label string) *TieredTransferReservation {
	return &TieredTransferReservation{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Segment:   "",
		GraceDays: 0,
		Timezone:  "",
		Limit:     0,
		Maximum:   0.0,
		Reviewer:  "",
		Phone:     "",
		Source:    "",
		Status:    TieredTransferReservationStatusRequested,
	}
}

// TieredTransferReservationRule is a rule a tiered transfer reservation must pass. Check returns its
// problems, or none.
type TieredTransferReservationRule interface {
	Check(item *TieredTransferReservation) []string
}

type TieredTransferReservationAllowedReviewerRule struct {
	Allowed []string
}

var _ TieredTransferReservationRule = (*TieredTransferReservationAllowedReviewerRule)(nil)

func (ttrarr *TieredTransferReservationAllowedReviewerRule) Check(item *TieredTransferReservation) []string {
	if len(ttrarr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(ttrarr.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is expired", item.Reviewer)}
	}
	return []string{}
}

type TieredTransferReservationGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredTransferReservationRule = (*TieredTransferReservationGraceDaysRangeRule)(nil)

func (ttrgdrr *TieredTransferReservationGraceDaysRangeRule) Check(item *TieredTransferReservation) []string {
	value := item.GraceDays
	problems := []string{}
	if value < ttrgdrr.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, ttrgdrr.Min))
	}
	if value > ttrgdrr.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, ttrgdrr.Max))
	}
	return problems
}

type TieredTransferReservationCodeLengthRule struct {
	MaxLength int
}

var _ TieredTransferReservationRule = (*TieredTransferReservationCodeLengthRule)(nil)

func (ttrclr *TieredTransferReservationCodeLengthRule) Check(item *TieredTransferReservation) []string {
	size := len(item.Code)
	if size > ttrclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, ttrclr.MaxLength)}
	}
	return []string{}
}

type TieredTransferReservationRequiredCodeRule struct {
	Message string
}

var _ TieredTransferReservationRule = (*TieredTransferReservationRequiredCodeRule)(nil)

func (ttrrcr *TieredTransferReservationRequiredCodeRule) Check(item *TieredTransferReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{ttrrcr.Message}
	}
	return []string{}
}

type TieredTransferReservationLimitRangeRule struct {
	Min int
	Max int
}

var _ TieredTransferReservationRule = (*TieredTransferReservationLimitRangeRule)(nil)

func (ttrlrr *TieredTransferReservationLimitRangeRule) Check(item *TieredTransferReservation) []string {
	value := item.Limit
	problems := []string{}
	if value < ttrlrr.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, ttrlrr.Min))
	}
	if value > ttrlrr.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, ttrlrr.Max))
	}
	return problems
}

type TieredTransferReservationRequiredSegmentRule struct {
	Message string
}

var _ TieredTransferReservationRule = (*TieredTransferReservationRequiredSegmentRule)(nil)

func (ttrrsr *TieredTransferReservationRequiredSegmentRule) Check(item *TieredTransferReservation) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{ttrrsr.Message}
	}
	return []string{}
}

// TieredTransferReservationValidator runs every rule of a tiered transfer reservation.
type TieredTransferReservationValidator struct {
	Rules []TieredTransferReservationRule
}

func (ttrv *TieredTransferReservationValidator) Validate(item *TieredTransferReservation) []string {
	problems := []string{}
	for _, rule := range ttrv.Rules {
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

func (ttrv *TieredTransferReservationValidator) RequireValid(item *TieredTransferReservation) error {
	problems := ttrv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (ttrv *TieredTransferReservationValidator) ValidateAll(items []*TieredTransferReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := ttrv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredTransferReservationValidator() *TieredTransferReservationValidator {
	return &TieredTransferReservationValidator{
		Rules: []TieredTransferReservationRule{
			&TieredTransferReservationAllowedReviewerRule{Allowed: []string{"batched", "legacy"}},
			&TieredTransferReservationGraceDaysRangeRule{Min: 1000, Max: 3600},
			&TieredTransferReservationCodeLengthRule{MaxLength: 80},
			&TieredTransferReservationRequiredCodeRule{Message: "tiered transfer reservation needs a value"},
			&TieredTransferReservationLimitRangeRule{Min: 64, Max: 1000},
			&TieredTransferReservationRequiredSegmentRule{Message: "tiered transfer reservation needs an entry"},
		},
	}
}

// TieredTransferReservationStore keeps tiered transfer reservations by code.
type TieredTransferReservationStore interface {
	Find(code string) (*TieredTransferReservation, bool)
	Save(item *TieredTransferReservation)
	Remove(code string) bool
	List() []*TieredTransferReservation
}

// MemoryTieredTransferReservationStore keeps records in memory, in the order they were first saved.
type MemoryTieredTransferReservationStore struct {
	Items map[string]*TieredTransferReservation
	Order []string
}

var _ TieredTransferReservationStore = (*MemoryTieredTransferReservationStore)(nil)

func (m *MemoryTieredTransferReservationStore) Find(code string) (*TieredTransferReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredTransferReservationStore) Save(item *TieredTransferReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredTransferReservationStore) Remove(code string) bool {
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

func (m *MemoryTieredTransferReservationStore) List() []*TieredTransferReservation {
	out := []*TieredTransferReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredTransferReservationStore() TieredTransferReservationStore {
	return &MemoryTieredTransferReservationStore{
		Items: map[string]*TieredTransferReservation{},
		Order: []string{},
	}
}

// CachedTieredTransferReservationStore serves reads from a short-lived cache in front of another store.
type CachedTieredTransferReservationStore struct {
	Inner  TieredTransferReservationStore
	Cache  *cache.TTLCache[*TieredTransferReservation]
	Hits   int
	Misses int
}

var _ TieredTransferReservationStore = (*CachedTieredTransferReservationStore)(nil)

func (c *CachedTieredTransferReservationStore) Find(code string) (*TieredTransferReservation, bool) {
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

func (c *CachedTieredTransferReservationStore) Save(item *TieredTransferReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredTransferReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredTransferReservationStore) List() []*TieredTransferReservation {
	return c.Inner.List()
}

func NewCachedTieredTransferReservationStore(inner TieredTransferReservationStore, ttl int, clockValue clock.Clock) TieredTransferReservationStore {
	return &CachedTieredTransferReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredTransferReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredTransferReservationQuery selects tiered transfer reservations. Empty fields match all.
type TieredTransferReservationQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (ttrq *TieredTransferReservationQuery) Matches(item *TieredTransferReservation) bool {
	if ttrq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(ttrq.Segment) {
		return false
	}
	if item.GraceDays < ttrq.MinGraceDays {
		return false
	}
	if len(ttrq.Statuses) > 0 && !slices.Contains(ttrq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttrq *TieredTransferReservationQuery) Apply(items []*TieredTransferReservation) []*TieredTransferReservation {
	matched := collections.Filter(items, func(candidate *TieredTransferReservation) bool { return ttrq.Matches(candidate) })
	if ttrq.Limit > 0 && len(matched) > ttrq.Limit {
		return collections.Take(matched, ttrq.Limit)
	}
	return matched
}

func FindTieredTransferReservations(store TieredTransferReservationStore, query *TieredTransferReservationQuery) []*TieredTransferReservation {
	return query.Apply(store.List())
}

// TieredTransferReservationView how screens and exports show a tiered transfer reservation.
type TieredTransferReservationView struct {
	Code        string
	LabelText   string
	ListPrice   string
	SegmentText string
	GraceDays   string
	Timezone    string
	Limit       string
	MaximumText string
	Reviewer    string
	PhoneText   string
	Source      string
	StatusLabel string
}

func ToTieredTransferReservationView(item *TieredTransferReservation) *TieredTransferReservationView {
	return &TieredTransferReservationView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 40),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SegmentText: item.Segment,
		GraceDays:   strconv.Itoa(item.GraceDays),
		Timezone:    item.Timezone,
		Limit:       strconv.Itoa(item.Limit),
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Reviewer:    text.Truncate(item.Reviewer, 120),
		PhoneText:   item.Phone,
		Source:      item.Source,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredTransferReservationViews(items []*TieredTransferReservation) []*TieredTransferReservationView {
	views := []*TieredTransferReservationView{}
	for _, item := range items {
		views = append(views, ToTieredTransferReservationView(item))
	}
	return views
}

func SumTieredTransferReservationView(view *TieredTransferReservationView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedListPrice + float64(parsedGraceDays) + float64(parsedLimit), nil
}

// TieredTransferReservationWorkflow moves tiered transfer reservations through their life cycle and keeps a
// journal of what it did.
type TieredTransferReservationWorkflow struct {
	Store     TieredTransferReservationStore
	Validator *TieredTransferReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (ttrw *TieredTransferReservationWorkflow) note(message string) {
	ttrw.Journal = append(ttrw.Journal, fmt.Sprintf("%v %v", ttrw.Clock.Now(), message))
}

func (ttrw *TieredTransferReservationWorkflow) Advance(code string) error {
	item, ok := ttrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered transfer reservation %v not found", code)
	}
	if err := ttrw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredTransferReservationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	ttrw.Store.Save(item)
	ttrw.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (ttrw *TieredTransferReservationWorkflow) Close(code string, reason string) error {
	item, ok := ttrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered transfer reservation %v not found", code)
	}
	if item.IsTerminal() {
		ttrw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredTransferReservationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	ttrw.Store.Save(item)
	ttrw.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (ttrw *TieredTransferReservationWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range ttrw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := ttrw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		ttrw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredTransferReservationWorkflow(store TieredTransferReservationStore, clockValue clock.Clock) *TieredTransferReservationWorkflow {
	return &TieredTransferReservationWorkflow{
		Store:     store,
		Validator: DefaultTieredTransferReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredTransferReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeTieredTransferReservationCode puts a tiered transfer reservation code in its canonical TTR- form.
func NormalizeTieredTransferReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TTR-") {
		return clean
	}
	return fmt.Sprintf("TTR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeTieredTransferReservation runs the default retry policy against a probe that succeeds late.
func ProbeTieredTransferReservation() int {
	policy := retry.DefaultPolicy("tiered-transfer-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
