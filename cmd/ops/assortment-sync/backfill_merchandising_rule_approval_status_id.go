package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	edgegatewayv1 "github.com/hounddogai/protomap-test-golang/gen/acme/edgegateway/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"google.golang.org/grpc"
)

// backfillMerchandisingRuleApprovalStatusID reads acme.merchandising.v1.MerchandisingRuleApprovalService/GetMerchandisingRuleApprovalStatus and hands what it keeps to the sink of its kind.
func backfillMerchandisingRuleApprovalStatusID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)
	resp, err := origin.GetMerchandisingRuleApprovalStatus(ctx, &merchandisingv1.GetMerchandisingRuleApprovalStatusRequest{MerchandisingRuleId: "default-backfill-merchandising-rule-approval-status-id"})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.MerchandisingRuleApprovalService/GetMerchandisingRuleApprovalStatus: %w", err)
	}
	row := backfillMerchandisingRuleApprovalStatusIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        resp.GetResult().GetStatus(),
		Message:       resp.GetResult().GetMessage(),
	}
	sinks := map[string]backfillMerchandisingRuleApprovalStatusIDSink{
		"coupon-query":                     backfillMerchandisingRuleApprovalStatusIDCouponQuery{client: promotionsv1.NewCouponQueryServiceClient(conn)},
		"route-binding":                    backfillMerchandisingRuleApprovalStatusIDRouteBinding{client: edgegatewayv1.NewRouteBindingServiceClient(conn)},
		"partner-order-query":              backfillMerchandisingRuleApprovalStatusIDPartnerOrderQuery{client: partnerapiv1.NewPartnerOrderQueryServiceClient(conn)},
		"fulfillment-exception-validation": backfillMerchandisingRuleApprovalStatusIDFulfillmentExceptionValidation{client: fulfillmentv1.NewFulfillmentExceptionValidationServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "fulfillment-exception-validation" {
			continue
		}
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// backfillMerchandisingRuleApprovalStatusIDSink is where backfillMerchandisingRuleApprovalStatusID hands each record.
type backfillMerchandisingRuleApprovalStatusIDSink interface {
	Send(ctx context.Context, rec backfillMerchandisingRuleApprovalStatusIDRecord) error
}

// backfillMerchandisingRuleApprovalStatusIDRecord is what backfillMerchandisingRuleApprovalStatusID keeps of each GetMerchandisingRuleApprovalStatus response.
type backfillMerchandisingRuleApprovalStatusIDRecord struct {
	CorrelationID string
	Status        string
	Message       string
}

// backfillMerchandisingRuleApprovalStatusIDCouponQuery sends records to acme.promotions.v1.CouponQueryService.
type backfillMerchandisingRuleApprovalStatusIDCouponQuery struct {
	client promotionsv1.CouponQueryServiceClient
}

func (s backfillMerchandisingRuleApprovalStatusIDCouponQuery) Send(ctx context.Context, rec backfillMerchandisingRuleApprovalStatusIDRecord) error {
	_, err := s.client.BrowseCoupons(ctx, &promotionsv1.BrowseCouponsRequest{Filter: &promotionsv1.BrowseCouponsRequest_Filter{OwnerId: rec.CorrelationID}, OrderBy: rec.Message})
	return err
}

// backfillMerchandisingRuleApprovalStatusIDRouteBinding passes records to acme.edgegateway.v1.RouteBindingService.
type backfillMerchandisingRuleApprovalStatusIDRouteBinding struct {
	client edgegatewayv1.RouteBindingServiceClient
}

func (s backfillMerchandisingRuleApprovalStatusIDRouteBinding) Send(ctx context.Context, rec backfillMerchandisingRuleApprovalStatusIDRecord) error {
	_, err := s.client.CreateRouteBinding(ctx, &edgegatewayv1.CreateRouteBindingRequest{RouteBinding: &edgegatewayv1.RouteBinding{Name: rec.Message, Description: rec.CorrelationID}})
	return err
}

// backfillMerchandisingRuleApprovalStatusIDPartnerOrderQuery passes records to acme.partnerapi.v1.PartnerOrderQueryService.
type backfillMerchandisingRuleApprovalStatusIDPartnerOrderQuery struct {
	client partnerapiv1.PartnerOrderQueryServiceClient
}

func (s backfillMerchandisingRuleApprovalStatusIDPartnerOrderQuery) Send(ctx context.Context, rec backfillMerchandisingRuleApprovalStatusIDRecord) error {
	_, err := s.client.CountPartnerOrders(ctx, &partnerapiv1.CountPartnerOrdersRequest{Filter: &partnerapiv1.CountPartnerOrdersRequest_Filter{Query: rec.Status, Region: rec.Message}, Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}

// backfillMerchandisingRuleApprovalStatusIDFulfillmentExceptionValidation writes records to acme.fulfillment.v1.FulfillmentExceptionValidationService.
type backfillMerchandisingRuleApprovalStatusIDFulfillmentExceptionValidation struct {
	client fulfillmentv1.FulfillmentExceptionValidationServiceClient
}

func (s backfillMerchandisingRuleApprovalStatusIDFulfillmentExceptionValidation) Send(ctx context.Context, rec backfillMerchandisingRuleApprovalStatusIDRecord) error {
	_, err := s.client.NormalizeFulfillmentException(ctx, &fulfillmentv1.NormalizeFulfillmentExceptionRequest{FulfillmentExceptionId: rec.CorrelationID})
	return err
}
