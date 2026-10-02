// Package transferreservation holds the adaptive transfer reservation records of replenishment's transfer
// work, and the rules, stores, and calculations around them.
package transferreservation

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveTransferReservationStatus where a adaptive transfer reservation is in its life cycle.
type AdaptiveTransferReservationStatus string

const (
	AdaptiveTransferReservationStatusNew     AdaptiveTransferReservationStatus = "new"
	AdaptiveTransferReservationStatusQueued  AdaptiveTransferReservationStatus = "queued"
	AdaptiveTransferReservationStatusRunning AdaptiveTransferReservationStatus = "running"
	AdaptiveTransferReservationStatusDone    AdaptiveTransferReservationStatus = "done"
	AdaptiveTransferReservationStatusFailed  AdaptiveTransferReservationStatus = "failed"
)

// AdaptiveTransferReservation is a adaptive transfer reservation as the transfer team keeps it.
type AdaptiveTransferReservation struct {
	Code        string
	Name        string
	Version     int
	PromoCode   string
	Limit       int
	Description string
	Status      AdaptiveTransferReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveTransferReservation) IsTerminal() bool {
	switch a.Status {
	case AdaptiveTransferReservationStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveTransferReservation) CanMoveTo(next AdaptiveTransferReservationStatus) bool {
	switch a.Status {
	case AdaptiveTransferReservationStatusNew:
		switch next {
		case AdaptiveTransferReservationStatusRunning, AdaptiveTransferReservationStatusDone:
			return true
		}
		return false
	case AdaptiveTransferReservationStatusQueued:
		switch next {
		case AdaptiveTransferReservationStatusDone:
			return true
		}
		return false
	case AdaptiveTransferReservationStatusRunning:
		switch next {
		case AdaptiveTransferReservationStatusDone:
			return true
		}
		return false
	case AdaptiveTransferReservationStatusDone:
		return next == AdaptiveTransferReservationStatusFailed
	}
	return false
}

func (a *AdaptiveTransferReservation) MoveTo(next AdaptiveTransferReservationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive transfer reservation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AdaptiveTransferReservation) Label() string {
	return fmt.Sprintf("%v %v", "adaptive transfer reservation", a.Code)
}

func (a *AdaptiveTransferReservation) ProjectedTotal() float64 {
	return math.Round(float64(a.Version)*float64(a.Limit)*100) / 100
}

func (a *AdaptiveTransferReservation) Copy() *AdaptiveTransferReservation {
	return &AdaptiveTransferReservation{
		Code:        a.Code,
		Name:        a.Name,
		Version:     a.Version,
		PromoCode:   a.PromoCode,
		Limit:       a.Limit,
		Description: a.Description,
		Status:      a.Status,
	}
}

func (a *AdaptiveTransferReservation) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveTransferReservation starts a adaptive transfer reservation in status new.
func NewAdaptiveTransferReservation(code string, name string) *AdaptiveTransferReservation {
	return &AdaptiveTransferReservation{
		Code:        code,
		Name:        name,
		Version:     0,
		PromoCode:   "",
		Limit:       0,
		Description: "",
		Status:      AdaptiveTransferReservationStatusNew,
	}
}

// AdaptiveTransferReservationRule is a rule a adaptive transfer reservation must pass. Check returns its
// problems, or none.
type AdaptiveTransferReservationRule interface {
	Check(item *AdaptiveTransferReservation) []string
}

type AdaptiveTransferReservationPromoCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveTransferReservationRule = (*AdaptiveTransferReservationPromoCodeLengthRule)(nil)

func (a *AdaptiveTransferReservationPromoCodeLengthRule) Check(item *AdaptiveTransferReservation) []string {
	size := len(item.PromoCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTransferReservationCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveTransferReservationRule = (*AdaptiveTransferReservationCodePrefixRule)(nil)

func (a *AdaptiveTransferReservationCodePrefixRule) Check(item *AdaptiveTransferReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveTransferReservationNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveTransferReservationRule = (*AdaptiveTransferReservationNameLengthRule)(nil)

func (a *AdaptiveTransferReservationNameLengthRule) Check(item *AdaptiveTransferReservation) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTransferReservationRequiredNameRule struct {
	Message string
}

var _ AdaptiveTransferReservationRule = (*AdaptiveTransferReservationRequiredNameRule)(nil)

func (a *AdaptiveTransferReservationRequiredNameRule) Check(item *AdaptiveTransferReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveTransferReservationAllowedCodeRule struct {
	Allowed []string
}

var _ AdaptiveTransferReservationRule = (*AdaptiveTransferReservationAllowedCodeRule)(nil)

func (a *AdaptiveTransferReservationAllowedCodeRule) Check(item *AdaptiveTransferReservation) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

// AdaptiveTransferReservationValidator runs every rule of a adaptive transfer reservation.
type AdaptiveTransferReservationValidator struct {
	Rules []AdaptiveTransferReservationRule
}

func (a *AdaptiveTransferReservationValidator) Validate(item *AdaptiveTransferReservation) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveTransferReservationValidator) RequireValid(item *AdaptiveTransferReservation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveTransferReservationValidator) ValidateAll(items []*AdaptiveTransferReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveTransferReservationValidator() *AdaptiveTransferReservationValidator {
	return &AdaptiveTransferReservationValidator{
		Rules: []AdaptiveTransferReservationRule{
			&AdaptiveTransferReservationPromoCodeLengthRule{MaxLength: 86400},
			&AdaptiveTransferReservationCodePrefixRule{Prefix: "ACM"},
			&AdaptiveTransferReservationNameLengthRule{MaxLength: 255},
			&AdaptiveTransferReservationRequiredNameRule{Message: "adaptive transfer reservation needs a value"},
			&AdaptiveTransferReservationAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// AdaptiveTransferReservationView how screens and exports show a adaptive transfer reservation.
type AdaptiveTransferReservationView struct {
	Code            string
	Name            string
	Version         string
	PromoCode       string
	Limit           string
	DescriptionText string
	StatusLabel     string
}

func ToAdaptiveTransferReservationView(item *AdaptiveTransferReservation) *AdaptiveTransferReservationView {
	return &AdaptiveTransferReservationView{
		Code:            text.Truncate(item.Code, 40),
		Name:            item.Name,
		Version:         strconv.Itoa(item.Version),
		PromoCode:       text.Truncate(item.PromoCode, 40),
		Limit:           strconv.Itoa(item.Limit),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveTransferReservationViews(items []*AdaptiveTransferReservation) []*AdaptiveTransferReservationView {
	views := []*AdaptiveTransferReservationView{}
	for _, item := range items {
		views = append(views, ToAdaptiveTransferReservationView(item))
	}
	return views
}

func SumAdaptiveTransferReservationView(view *AdaptiveTransferReservationView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedVersion) + float64(parsedLimit), nil
}

// AdaptiveTransferReservationReport totals of adaptive transfer reservations by name.
type AdaptiveTransferReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveTransferReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveTransferReservationReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveTransferReservationReport(title string, items []*AdaptiveTransferReservation, clockValue clock.Clock) *AdaptiveTransferReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &AdaptiveTransferReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAdaptiveTransferReservation runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveTransferReservation() int {
	policy := retry.DefaultPolicy("adaptive-transfer-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptiveTransferReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func AdaptiveTransferReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
