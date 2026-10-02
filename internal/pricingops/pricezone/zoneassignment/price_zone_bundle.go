package zoneassignment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneBundleStatus where a price zone bundle is in its life cycle.
type PriceZoneBundleStatus string

const (
	PriceZoneBundleStatusOpen     PriceZoneBundleStatus = "open"
	PriceZoneBundleStatusInReview PriceZoneBundleStatus = "in_review"
	PriceZoneBundleStatusResolved PriceZoneBundleStatus = "resolved"
	PriceZoneBundleStatusReopened PriceZoneBundleStatus = "reopened"
	PriceZoneBundleStatusArchived PriceZoneBundleStatus = "archived"
)

// PriceZoneBundle is a price zone bundle as the price zone team keeps it.
type PriceZoneBundle struct {
	Code      string
	Title     string
	Checksum  string
	ExpiresAt int
	UnitPrice float64
	Score     float64
	Segment   string
	Approved  bool
	GraceDays int
	Amount    float64
	Status    PriceZoneBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneBundle) IsTerminal() bool {
	switch p.Status {
	case PriceZoneBundleStatusArchived:
		return true
	}
	return false
}

func (p *PriceZoneBundle) CanMoveTo(next PriceZoneBundleStatus) bool {
	switch p.Status {
	case PriceZoneBundleStatusOpen:
		return next == PriceZoneBundleStatusArchived
	case PriceZoneBundleStatusInReview:
		return next == PriceZoneBundleStatusReopened || next == PriceZoneBundleStatusArchived
	case PriceZoneBundleStatusResolved:
		switch next {
		case PriceZoneBundleStatusReopened, PriceZoneBundleStatusArchived:
			return true
		}
		return false
	case PriceZoneBundleStatusReopened:
		return next == PriceZoneBundleStatusArchived
	}
	return false
}

func (p *PriceZoneBundle) MoveTo(next PriceZoneBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneBundle) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PriceZoneBundle) ProjectedVolume() float64 {
	return math.Round((p.UnitPrice-float64(p.ExpiresAt))*100) / 100
}

func (p *PriceZoneBundle) Copy() *PriceZoneBundle {
	return &PriceZoneBundle{
		Code:      p.Code,
		Title:     p.Title,
		Checksum:  p.Checksum,
		ExpiresAt: p.ExpiresAt,
		UnitPrice: p.UnitPrice,
		Score:     p.Score,
		Segment:   p.Segment,
		Approved:  p.Approved,
		GraceDays: p.GraceDays,
		Amount:    p.Amount,
		Status:    p.Status,
	}
}

func (p *PriceZoneBundle) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceZoneBundle starts a price zone bundle in status open.
func NewPriceZoneBundle(code string, title string) *PriceZoneBundle {
	return &PriceZoneBundle{
		Code:      code,
		Title:     title,
		Checksum:  "",
		ExpiresAt: 0,
		UnitPrice: 0.0,
		Score:     0.0,
		Segment:   "",
		Approved:  false,
		GraceDays: 0,
		Amount:    0.0,
		Status:    PriceZoneBundleStatusOpen,
	}
}

// PriceZoneBundleRule is a rule a price zone bundle must pass. Check returns its problems, or none.
type PriceZoneBundleRule interface {
	Check(item *PriceZoneBundle) []string
}

type PriceZoneBundleChecksumLengthRule struct {
	MaxLength int
}

var _ PriceZoneBundleRule = (*PriceZoneBundleChecksumLengthRule)(nil)

func (p *PriceZoneBundleChecksumLengthRule) Check(item *PriceZoneBundle) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneBundleCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneBundleRule = (*PriceZoneBundleCodePrefixRule)(nil)

func (p *PriceZoneBundleCodePrefixRule) Check(item *PriceZoneBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceZoneBundleUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneBundleRule = (*PriceZoneBundleUnitPriceRangeRule)(nil)

func (p *PriceZoneBundleUnitPriceRangeRule) Check(item *PriceZoneBundle) []string {
	value := item.UnitPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneBundleRequiredTitleRule struct {
	Message string
}

var _ PriceZoneBundleRule = (*PriceZoneBundleRequiredTitleRule)(nil)

func (p *PriceZoneBundleRequiredTitleRule) Check(item *PriceZoneBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceZoneBundleValidator runs every rule of a price zone bundle.
type PriceZoneBundleValidator struct {
	Rules []PriceZoneBundleRule
}

func (p *PriceZoneBundleValidator) Validate(item *PriceZoneBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneBundleValidator) RequireValid(item *PriceZoneBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneBundleValidator) ValidateAll(items []*PriceZoneBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneBundleValidator() *PriceZoneBundleValidator {
	return &PriceZoneBundleValidator{
		Rules: []PriceZoneBundleRule{
			&PriceZoneBundleChecksumLengthRule{MaxLength: 32},
			&PriceZoneBundleCodePrefixRule{Prefix: "REF"},
			&PriceZoneBundleUnitPriceRangeRule{Min: 2.7, Max: 3227.1},
			&PriceZoneBundleRequiredTitleRule{Message: "price zone bundle needs an entry"},
		},
	}
}

// PriceZoneBundleReport totals of price zone bundles by segment.
type PriceZoneBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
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

func BuildPriceZoneBundleReport(title string, items []*PriceZoneBundle, clockValue clock.Clock) *PriceZoneBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &PriceZoneBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbePriceZoneBundle runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneBundle() int {
	policy := retry.DefaultPolicy("price-zone-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPriceZoneBundle names the band a price zone bundle score falls in.
func ClassifyPriceZoneBundle(score float64) string {
	if score < 14.6 {
		return "low"
	}
	if score < 79.9 {
		return "high"
	}
	return "medium"
}
