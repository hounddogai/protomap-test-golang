package main

import (
	"context"
	"fmt"

	admissionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/admissions/v1"
	boxofficev1 "github.com/hounddogai/protomap-test-golang/gen/acme/boxoffice/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// routeBoxOfficeSalesID reads acme.boxoffice.v1.BoxOfficeSaleQueryService/SummarizeBoxOfficeSales and hands what it keeps to the sink of its kind.
func routeBoxOfficeSalesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := boxofficev1.NewBoxOfficeSaleQueryServiceClient(conn)
	found, err := source.SummarizeBoxOfficeSales(ctx, &boxofficev1.SummarizeBoxOfficeSalesRequest{BoxOfficeSaleId: "nightly-route-box-office-sales-id"})
	if err != nil {
		return fmt.Errorf("acme.boxoffice.v1.BoxOfficeSaleQueryService/SummarizeBoxOfficeSales: %w", err)
	}
	entry := routeBoxOfficeSalesIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		Timezone:      found.GetPeriod().GetTimezone(),
	}
	registry := map[string]routeBoxOfficeSalesIDTarget{}
	for _, entry := range []struct {
		kind string
		sink routeBoxOfficeSalesIDTarget
	}{
		{"subscription", routeBoxOfficeSalesIDSubscription{client: subscriptionsv1.NewSubscriptionServiceClient(conn)}},
		{"admission", routeBoxOfficeSalesIDAdmission{client: admissionsv1.NewAdmissionServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["subscription"].Send(ctx, entry)
}

// routeBoxOfficeSalesIDTarget is where routeBoxOfficeSalesID hands each record.
type routeBoxOfficeSalesIDTarget interface {
	Send(ctx context.Context, rec routeBoxOfficeSalesIDRecord) error
}

// routeBoxOfficeSalesIDRecord is what routeBoxOfficeSalesID keeps of each SummarizeBoxOfficeSales response.
type routeBoxOfficeSalesIDRecord struct {
	CorrelationID string
	Timezone      string
}

// routeBoxOfficeSalesIDSubscription passes records to acme.subscriptions.v1.SubscriptionService.
type routeBoxOfficeSalesIDSubscription struct {
	client subscriptionsv1.SubscriptionServiceClient
}

func (s routeBoxOfficeSalesIDSubscription) Send(ctx context.Context, rec routeBoxOfficeSalesIDRecord) error {
	_, err := s.client.CreateSubscription(ctx, &subscriptionsv1.CreateSubscriptionRequest{RequestId: rec.Timezone, Subscription: &subscriptionsv1.Subscription{SubscriptionId: rec.CorrelationID}})
	return err
}

// routeBoxOfficeSalesIDAdmission writes records to acme.admissions.v1.AdmissionService.
type routeBoxOfficeSalesIDAdmission struct {
	client admissionsv1.AdmissionServiceClient
}

func (s routeBoxOfficeSalesIDAdmission) Send(ctx context.Context, rec routeBoxOfficeSalesIDRecord) error {
	_, err := s.client.ListAdmissions(ctx, &admissionsv1.ListAdmissionsRequest{Filter: &admissionsv1.ListAdmissionsRequest_Filter{Query: rec.CorrelationID}})
	return err
}
