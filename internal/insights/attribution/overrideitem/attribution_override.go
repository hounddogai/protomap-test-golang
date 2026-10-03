// Package overrideitem holds the attribution override records of insights's attribution work, and the rules,
// stores, and calculations around them.
package overrideitem

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionOverrideStatus where a attribution override is in its life cycle.
type AttributionOverrideStatus string

const (
	AttributionOverrideStatusNew     AttributionOverrideStatus = "new"
	AttributionOverrideStatusQueued  AttributionOverrideStatus = "queued"
	AttributionOverrideStatusRunning AttributionOverrideStatus = "running"
	AttributionOverrideStatusDone    AttributionOverrideStatus = "done"
	AttributionOverrideStatusFailed  AttributionOverrideStatus = "failed"
)

// AttributionOverride is a attribution override as the attribution team keeps it.
type AttributionOverride struct {
	Code         string
	Label        string
	LeadTimeDays int
	UnitPrice    float64
	Visible      bool
	Description  string
	SKU          string
	Active       bool
	Region       string
	Name         string
	MarginRate   float64
	Status       AttributionOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionOverride) IsTerminal() bool {
	switch a.Status {
	case AttributionOverrideStatusFailed:
		return true
	}
	return false
}

func (a *AttributionOverride) CanMoveTo(next AttributionOverrideStatus) bool {
	switch a.Status {
	case AttributionOverrideStatusNew:
		switch next {
		case AttributionOverrideStatusQueued, AttributionOverrideStatusFailed:
			return true
		}
		return false
	case AttributionOverrideStatusQueued:
		return next == AttributionOverrideStatusDone || next == AttributionOverrideStatusFailed
	case AttributionOverrideStatusRunning:
		return next == AttributionOverrideStatusDone
	case AttributionOverrideStatusDone:
		switch next {
		case AttributionOverrideStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionOverride) MoveTo(next AttributionOverrideStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution override %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution override", a.Code)
}

func (a *AttributionOverride) AdjustedValue() float64 {
	return math.Round((float64(a.LeadTimeDays)-a.UnitPrice)*100) / 100
}

func (a *AttributionOverride) Copy() *AttributionOverride {
	return &AttributionOverride{
		Code:         a.Code,
		Label:        a.Label,
		LeadTimeDays: a.LeadTimeDays,
		UnitPrice:    a.UnitPrice,
		Visible:      a.Visible,
		Description:  a.Description,
		SKU:          a.SKU,
		Active:       a.Active,
		Region:       a.Region,
		Name:         a.Name,
		MarginRate:   a.MarginRate,
		Status:       a.Status,
	}
}

func (a *AttributionOverride) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAttributionOverride starts a attribution override in status new.
func NewAttributionOverride(code string, label string) *AttributionOverride {
	return &AttributionOverride{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		UnitPrice:    0.0,
		Visible:      false,
		Description:  "",
		SKU:          "",
		Active:       false,
		Region:       "",
		Name:         "",
		MarginRate:   0.0,
		Status:       AttributionOverrideStatusNew,
	}
}

// AttributionOverrideView how screens and exports show a attribution override.
type AttributionOverrideView struct {
	Code             string
	Label            string
	LeadTimeDaysText string
	UnitPrice        string
	Visible          string
	Description      string
	SKU              string
	ActiveText       string
	Region           string
	Name             string
	MarginRate       string
	StatusLabel      string
}

func ToAttributionOverrideView(item *AttributionOverride) *AttributionOverrideView {
	return &AttributionOverrideView{
		Code:             item.Code,
		Label:            item.Label,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Visible:          fmt.Sprintf("%v", item.Visible),
		Description:      item.Description,
		SKU:              text.Truncate(item.SKU, 80),
		ActiveText:       fmt.Sprintf("%v", item.Active),
		Region:           item.Region,
		Name:             item.Name,
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionOverrideViews(items []*AttributionOverride) []*AttributionOverrideView {
	views := []*AttributionOverrideView{}
	for _, item := range items {
		views = append(views, ToAttributionOverrideView(item))
	}
	return views
}

func SumAttributionOverrideView(view *AttributionOverrideView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedUnitPrice + parsedMarginRate, nil
}

// AttributionOverrideBudgetFit counts how many amounts fit in a budget of 50600.0, in order.
func AttributionOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50600.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeAttributionOverrideCode puts a attribution override code in its canonical AO- form.
func NormalizeAttributionOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AO-") {
		return clean
	}
	return fmt.Sprintf("AO-%v", strings.ReplaceAll(clean, " ", "-"))
}
