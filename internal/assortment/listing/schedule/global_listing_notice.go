package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalListingNoticeStatus where a global listing notice is in its life cycle.
type GlobalListingNoticeStatus string

const (
	GlobalListingNoticeStatusIdle     GlobalListingNoticeStatus = "idle"
	GlobalListingNoticeStatusWarming  GlobalListingNoticeStatus = "warming"
	GlobalListingNoticeStatusReady    GlobalListingNoticeStatus = "ready"
	GlobalListingNoticeStatusDraining GlobalListingNoticeStatus = "draining"
	GlobalListingNoticeStatusStopped  GlobalListingNoticeStatus = "stopped"
)

// GlobalListingNotice is a global listing notice. Its code is unique within a tenant.
type GlobalListingNotice struct {
	Code        string
	Title       string
	Country     string
	Notes       string
	Cost        float64
	Description string
	TaxCode     string
	Segment     string
	Summary     string
	Archived    bool
	Status      GlobalListingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalListingNotice) IsTerminal() bool {
	switch g.Status {
	case GlobalListingNoticeStatusStopped:
		return true
	}
	return false
}

func (g *GlobalListingNotice) CanMoveTo(next GlobalListingNoticeStatus) bool {
	switch g.Status {
	case GlobalListingNoticeStatusIdle:
		return next == GlobalListingNoticeStatusDraining
	case GlobalListingNoticeStatusWarming:
		switch next {
		case GlobalListingNoticeStatusDraining, GlobalListingNoticeStatusStopped:
			return true
		}
		return false
	case GlobalListingNoticeStatusReady:
		switch next {
		case GlobalListingNoticeStatusDraining, GlobalListingNoticeStatusStopped:
			return true
		}
		return false
	case GlobalListingNoticeStatusDraining:
		switch next {
		case GlobalListingNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalListingNotice) MoveTo(next GlobalListingNoticeStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global listing notice %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalListingNotice) Label() string {
	return fmt.Sprintf("%v %v", "global listing notice", g.Code)
}

func (g *GlobalListingNotice) MeasuredValue() float64 {
	return g.Cost
}

func (g *GlobalListingNotice) Copy() *GlobalListingNotice {
	return &GlobalListingNotice{
		Code:        g.Code,
		Title:       g.Title,
		Country:     g.Country,
		Notes:       g.Notes,
		Cost:        g.Cost,
		Description: g.Description,
		TaxCode:     g.TaxCode,
		Segment:     g.Segment,
		Summary:     g.Summary,
		Archived:    g.Archived,
		Status:      g.Status,
	}
}

func (g *GlobalListingNotice) GroupKey() string {
	return text.Normalize(g.Country)
}

// NewGlobalListingNotice starts a global listing notice in status idle.
func NewGlobalListingNotice(code string, title string) *GlobalListingNotice {
	return &GlobalListingNotice{
		Code:        code,
		Title:       title,
		Country:     "",
		Notes:       "",
		Cost:        0.0,
		Description: "",
		TaxCode:     "",
		Segment:     "",
		Summary:     "",
		Archived:    false,
		Status:      GlobalListingNoticeStatusIdle,
	}
}

// GlobalListingNoticeRule is a rule a global listing notice must pass. Check returns its problems, or none.
type GlobalListingNoticeRule interface {
	Check(item *GlobalListingNotice) []string
}

type GlobalListingNoticeCodePrefixRule struct {
	Prefix string
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeCodePrefixRule)(nil)

func (g *GlobalListingNoticeCodePrefixRule) Check(item *GlobalListingNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalListingNoticeNotesLengthRule struct {
	MaxLength int
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeNotesLengthRule)(nil)

func (g *GlobalListingNoticeNotesLengthRule) Check(item *GlobalListingNotice) []string {
	size := len(item.Notes)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalListingNoticeCountryLengthRule struct {
	MaxLength int
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeCountryLengthRule)(nil)

func (g *GlobalListingNoticeCountryLengthRule) Check(item *GlobalListingNotice) []string {
	size := len(item.Country)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalListingNoticeCostRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeCostRangeRule)(nil)

func (g *GlobalListingNoticeCostRangeRule) Check(item *GlobalListingNotice) []string {
	value := item.Cost
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalListingNoticeAllowedSegmentRule struct {
	Allowed []string
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeAllowedSegmentRule)(nil)

func (g *GlobalListingNoticeAllowedSegmentRule) Check(item *GlobalListingNotice) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is duplicated", item.Segment)}
	}
	return []string{}
}

type GlobalListingNoticeArchivedGuardRule struct {
	Limit float64
}

var _ GlobalListingNoticeRule = (*GlobalListingNoticeArchivedGuardRule)(nil)

func (g *GlobalListingNoticeArchivedGuardRule) Check(item *GlobalListingNotice) []string {
	if item.Archived && item.Cost > g.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while archived", item.Cost, g.Limit)}
	}
	return []string{}
}

// GlobalListingNoticeValidator runs every rule of a global listing notice.
type GlobalListingNoticeValidator struct {
	Rules []GlobalListingNoticeRule
}

func (g *GlobalListingNoticeValidator) Validate(item *GlobalListingNotice) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalListingNoticeValidator) RequireValid(item *GlobalListingNotice) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalListingNoticeValidator) ValidateAll(items []*GlobalListingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalListingNoticeValidator() *GlobalListingNoticeValidator {
	return &GlobalListingNoticeValidator{
		Rules: []GlobalListingNoticeRule{
			&GlobalListingNoticeCodePrefixRule{Prefix: "OPS"},
			&GlobalListingNoticeNotesLengthRule{MaxLength: 86400},
			&GlobalListingNoticeCountryLengthRule{MaxLength: 120},
			&GlobalListingNoticeCostRangeRule{Min: 3.8, Max: 1872.7},
			&GlobalListingNoticeAllowedSegmentRule{Allowed: []string{"manual", "batched", "adaptive"}},
			&GlobalListingNoticeArchivedGuardRule{Limit: 7.8},
		},
	}
}

// GlobalListingNoticeStep is one step of the global listing notice calculation.
type GlobalListingNoticeStep interface {
	Describe() string
	Adjust(item *GlobalListingNotice, value float64) float64
}

type MinimumGlobalListingNoticeAdjuster struct {
	Minimum float64
}

var _ GlobalListingNoticeStep = (*MinimumGlobalListingNoticeAdjuster)(nil)

func (m *MinimumGlobalListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalListingNoticeAdjuster) Adjust(item *GlobalListingNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapGlobalListingNoticeAdjuster struct {
	Cap float64
}

var _ GlobalListingNoticeStep = (*CapGlobalListingNoticeAdjuster)(nil)

func (c *CapGlobalListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalListingNoticeAdjuster) Adjust(item *GlobalListingNotice, value float64) float64 {
	return min(value, c.Cap)
}

type TieredGlobalListingNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalListingNoticeStep = (*TieredGlobalListingNoticeAdjuster)(nil)

func (tglna *TieredGlobalListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tglna.Bounds))
}

func (tglna *TieredGlobalListingNoticeAdjuster) Adjust(item *GlobalListingNotice, value float64) float64 {
	for index := range len(tglna.Bounds) {
		if value <= tglna.Bounds[index] && index < len(tglna.Rates) {
			return value * tglna.Rates[index]
		}
	}
	return value
}

// GlobalListingNoticeEngine runs the global listing notice steps in order and keeps a trace of each.
type GlobalListingNoticeEngine struct {
	Steps   []GlobalListingNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalListingNoticeEngine) Run(item *GlobalListingNotice) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalListingNoticeEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalListingNoticeEngine) EvaluateAll(items []*GlobalListingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalListingNoticeEngine() *GlobalListingNoticeEngine {
	return &GlobalListingNoticeEngine{
		Steps: []GlobalListingNoticeStep{
			&MinimumGlobalListingNoticeAdjuster{Minimum: 17.3},
			&CapGlobalListingNoticeAdjuster{Cap: 15509.0},
			&TieredGlobalListingNoticeAdjuster{Bounds: []float64{5407.0, 6529.0}, Rates: []float64{0.82, 0.86}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 55362.0,
	}
}

// GlobalListingNoticeView how screens and exports show a global listing notice.
type GlobalListingNoticeView struct {
	Code            string
	Title           string
	CountryText     string
	Notes           string
	Cost            string
	DescriptionText string
	TaxCodeText     string
	SegmentText     string
	Summary         string
	Archived        string
	StatusLabel     string
}

func ToGlobalListingNoticeView(item *GlobalListingNotice) *GlobalListingNoticeView {
	return &GlobalListingNoticeView{
		Code:            text.Truncate(item.Code, 80),
		Title:           item.Title,
		CountryText:     item.Country,
		Notes:           item.Notes,
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DescriptionText: text.Truncate(item.Description, 80),
		TaxCodeText:     text.Truncate(item.TaxCode, 64),
		SegmentText:     item.Segment,
		Summary:         text.Truncate(item.Summary, 120),
		Archived:        fmt.Sprintf("%v", item.Archived),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalListingNoticeViews(items []*GlobalListingNotice) []*GlobalListingNoticeView {
	views := []*GlobalListingNoticeView{}
	for _, item := range items {
		views = append(views, ToGlobalListingNoticeView(item))
	}
	return views
}

func SumGlobalListingNoticeView(view *GlobalListingNoticeView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCost, nil
}

func MergeGlobalListingNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// GlobalListingNoticeBudgetFit counts how many amounts fit in a budget of 67119.0, in order.
func GlobalListingNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67119.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
