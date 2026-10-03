// Package estimate holds the listing quality estimate records of marketplace's listing quality work, and the
// rules, stores, and calculations around them.
package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityEstimateStatus where a listing quality estimate is in its life cycle.
type ListingQualityEstimateStatus string

const (
	ListingQualityEstimateStatusCreated   ListingQualityEstimateStatus = "created"
	ListingQualityEstimateStatusValidated ListingQualityEstimateStatus = "validated"
	ListingQualityEstimateStatusPublished ListingQualityEstimateStatus = "published"
	ListingQualityEstimateStatusRetired   ListingQualityEstimateStatus = "retired"
)

// ListingQualityEstimate is the record of a listing quality estimate and its current status.
type ListingQualityEstimate struct {
	Code        string
	Name        string
	Checksum    string
	UnitPrice   float64
	ExpiresAt   int
	Description string
	Sequence    int
	PromoCode   string
	MarginRate  float64
	Region      string
	Status      ListingQualityEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityEstimate) IsTerminal() bool {
	switch l.Status {
	case ListingQualityEstimateStatusRetired:
		return true
	}
	return false
}

func (l *ListingQualityEstimate) CanMoveTo(next ListingQualityEstimateStatus) bool {
	switch l.Status {
	case ListingQualityEstimateStatusCreated:
		switch next {
		case ListingQualityEstimateStatusValidated, ListingQualityEstimateStatusPublished:
			return true
		}
		return false
	case ListingQualityEstimateStatusValidated:
		return next == ListingQualityEstimateStatusPublished || next == ListingQualityEstimateStatusRetired
	case ListingQualityEstimateStatusPublished:
		return next == ListingQualityEstimateStatusRetired
	}
	return false
}

func (l *ListingQualityEstimate) MoveTo(next ListingQualityEstimateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality estimate %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityEstimate) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *ListingQualityEstimate) AdjustedExposure() float64 {
	return math.Round((l.UnitPrice+l.MarginRate)*100) / 100
}

func (l *ListingQualityEstimate) Copy() *ListingQualityEstimate {
	return &ListingQualityEstimate{
		Code:        l.Code,
		Name:        l.Name,
		Checksum:    l.Checksum,
		UnitPrice:   l.UnitPrice,
		ExpiresAt:   l.ExpiresAt,
		Description: l.Description,
		Sequence:    l.Sequence,
		PromoCode:   l.PromoCode,
		MarginRate:  l.MarginRate,
		Region:      l.Region,
		Status:      l.Status,
	}
}

func (l *ListingQualityEstimate) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityEstimate starts a listing quality estimate in status created.
func NewListingQualityEstimate(code string, name string) *ListingQualityEstimate {
	return &ListingQualityEstimate{
		Code:        code,
		Name:        name,
		Checksum:    "",
		UnitPrice:   0.0,
		ExpiresAt:   0,
		Description: "",
		Sequence:    0,
		PromoCode:   "",
		MarginRate:  0.0,
		Region:      "",
		Status:      ListingQualityEstimateStatusCreated,
	}
}

// ListingQualityEstimateRule is a rule a listing quality estimate must pass. Check returns its problems, or
// none.
type ListingQualityEstimateRule interface {
	Check(item *ListingQualityEstimate) []string
}

type ListingQualityEstimateAllowedPromoCodeRule struct {
	Allowed []string
}

var _ ListingQualityEstimateRule = (*ListingQualityEstimateAllowedPromoCodeRule)(nil)

func (l *ListingQualityEstimateAllowedPromoCodeRule) Check(item *ListingQualityEstimate) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is below minimum", item.PromoCode)}
	}
	return []string{}
}

type ListingQualityEstimateRequiredChecksumRule struct {
	Message string
}

var _ ListingQualityEstimateRule = (*ListingQualityEstimateRequiredChecksumRule)(nil)

func (l *ListingQualityEstimateRequiredChecksumRule) Check(item *ListingQualityEstimate) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityEstimateMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityEstimateRule = (*ListingQualityEstimateMarginRateRangeRule)(nil)

func (l *ListingQualityEstimateMarginRateRangeRule) Check(item *ListingQualityEstimate) []string {
	value := item.MarginRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityEstimateChecksumLengthRule struct {
	MaxLength int
}

var _ ListingQualityEstimateRule = (*ListingQualityEstimateChecksumLengthRule)(nil)

func (l *ListingQualityEstimateChecksumLengthRule) Check(item *ListingQualityEstimate) []string {
	size := len(item.Checksum)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityEstimateValidator runs every rule of a listing quality estimate.
type ListingQualityEstimateValidator struct {
	Rules []ListingQualityEstimateRule
}

func (l *ListingQualityEstimateValidator) Validate(item *ListingQualityEstimate) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityEstimateValidator) RequireValid(item *ListingQualityEstimate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityEstimateValidator) ValidateAll(items []*ListingQualityEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityEstimateValidator() *ListingQualityEstimateValidator {
	return &ListingQualityEstimateValidator{
		Rules: []ListingQualityEstimateRule{
			&ListingQualityEstimateAllowedPromoCodeRule{Allowed: []string{"default"}},
			&ListingQualityEstimateRequiredChecksumRule{Message: "listing quality estimate needs an entry"},
			&ListingQualityEstimateMarginRateRangeRule{Min: 10.0, Max: 3448.5},
			&ListingQualityEstimateChecksumLengthRule{MaxLength: 32},
		},
	}
}

// ListingQualityEstimateFactor is one step of the listing quality estimate calculation.
type ListingQualityEstimateFactor interface {
	Describe() string
	Adjust(item *ListingQualityEstimate, value float64) float64
}

type PercentListingQualityEstimateAdjuster struct {
	Percent float64
}

var _ ListingQualityEstimateFactor = (*PercentListingQualityEstimateAdjuster)(nil)

func (p *PercentListingQualityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredListingQualityEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityEstimateFactor = (*TieredListingQualityEstimateAdjuster)(nil)

func (tlqea *TieredListingQualityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqea.Bounds))
}

func (tlqea *TieredListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	for index := range len(tlqea.Bounds) {
		if value <= tlqea.Bounds[index] && index < len(tlqea.Rates) {
			return value * tlqea.Rates[index]
		}
	}
	return value
}

type RegionListingQualityEstimateAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityEstimateFactor = (*RegionListingQualityEstimateAdjuster)(nil)

func (r *RegionListingQualityEstimateAdjuster) Describe() string {
	return "by region"
}

func (r *RegionListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedListingQualityEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityEstimateFactor = (*FlaggedListingQualityEstimateAdjuster)(nil)

func (f *FlaggedListingQualityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingListingQualityEstimateAdjuster struct {
	Step float64
}

var _ ListingQualityEstimateFactor = (*RoundingListingQualityEstimateAdjuster)(nil)

func (r *RoundingListingQualityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingQualityEstimateAdjuster struct {
	Cap float64
}

var _ ListingQualityEstimateFactor = (*CapListingQualityEstimateAdjuster)(nil)

func (c *CapListingQualityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityEstimateAdjuster) Adjust(item *ListingQualityEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualityEstimateEngine runs the listing quality estimate steps in order and keeps a trace of each.
type ListingQualityEstimateEngine struct {
	Steps   []ListingQualityEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityEstimateEngine) Run(item *ListingQualityEstimate) float64 {
	current := item.AdjustedExposure()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityEstimateEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityEstimateEngine) EvaluateAll(items []*ListingQualityEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityEstimateEngine(flagsValue *flags.Registry) *ListingQualityEstimateEngine {
	return &ListingQualityEstimateEngine{
		Steps: []ListingQualityEstimateFactor{
			&PercentListingQualityEstimateAdjuster{Percent: -16.2},
			&TieredListingQualityEstimateAdjuster{
				Bounds: []float64{2537.0, 9435.0},
				Rates:  []float64{1.14, 0.91},
			},
			&RegionListingQualityEstimateAdjuster{Factors: map[string]float64{"south": 0.85, "east": 1.2}},
			&FlaggedListingQualityEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-estimate-seasonal",
				Percent: 1.3,
			},
			&RoundingListingQualityEstimateAdjuster{Step: 0.5},
			&CapListingQualityEstimateAdjuster{Cap: 13825.0},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 97480.5,
	}
}

// ListingQualityEstimateView how screens and exports show a listing quality estimate.
type ListingQualityEstimateView struct {
	Code           string
	NameText       string
	ChecksumText   string
	UnitPrice      string
	ExpiresAtText  string
	Description    string
	Sequence       string
	PromoCodeText  string
	MarginRateText string
	Region         string
	StatusLabel    string
}

func ToListingQualityEstimateView(item *ListingQualityEstimate) *ListingQualityEstimateView {
	return &ListingQualityEstimateView{
		Code:           text.Truncate(item.Code, 64),
		NameText:       item.Name,
		ChecksumText:   item.Checksum,
		UnitPrice:      strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExpiresAtText:  strconv.Itoa(item.ExpiresAt),
		Description:    text.Truncate(item.Description, 40),
		Sequence:       strconv.Itoa(item.Sequence),
		PromoCodeText:  item.PromoCode,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Region:         item.Region,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityEstimateViews(items []*ListingQualityEstimate) []*ListingQualityEstimateView {
	views := []*ListingQualityEstimateView{}
	for _, item := range items {
		views = append(views, ToListingQualityEstimateView(item))
	}
	return views
}

func SumListingQualityEstimateView(view *ListingQualityEstimateView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedUnitPrice + float64(parsedExpiresAt) + float64(parsedSequence), nil
}

// ProbeListingQualityEstimate runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityEstimate() int {
	policy := retry.DefaultPolicy("listing-quality-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeListingQualityEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeListingQualityEstimateCode puts a listing quality estimate code in its canonical LQE- form.
func NormalizeListingQualityEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQE-") {
		return clean
	}
	return fmt.Sprintf("LQE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ListingQualityEstimateBudgetFit counts how many amounts fit in a budget of 75974.0, in order.
func ListingQualityEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75974.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
