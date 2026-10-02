package main

import (
	"context"
	"fmt"

	anomaliesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/anomalies/v1"
	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyGiftCardBatchMessage reads acme.giftcards.v1.GiftCardBatchValidationService/PreviewGiftCardBatch and hands what it keeps to the sink of its kind.
func copyGiftCardBatchMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := giftcardsv1.NewGiftCardBatchValidationServiceClient(conn)
	resp, err := origin.PreviewGiftCardBatch(ctx, &giftcardsv1.PreviewGiftCardBatchRequest{Reason: "live-copy-gift-card-batch-message"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardBatchValidationService/PreviewGiftCardBatch: %w", err)
	}
	rec := copyGiftCardBatchMessageRecord{
		Message: resp.GetResult().GetMessage(),
		Notes:   resp.GetGiftCardBatch().GetNotes(),
	}
	return actOnCopyGiftCardBatchMessage(ctx, "anomaly", rec, conn)
}

// copyGiftCardBatchMessageTarget is where copyGiftCardBatchMessage hands each record.
type copyGiftCardBatchMessageTarget interface {
	Write(ctx context.Context, rec copyGiftCardBatchMessageRecord) error
}

// copyGiftCardBatchMessageRecord is what copyGiftCardBatchMessage keeps of each PreviewGiftCardBatch response.
type copyGiftCardBatchMessageRecord struct {
	Message string
	Notes   string
}

// copyGiftCardBatchMessagePreferenceImport passes records to acme.customers.v1.PreferenceImportService.
type copyGiftCardBatchMessagePreferenceImport struct {
	client customersv1.PreferenceImportServiceClient
}

func (s copyGiftCardBatchMessagePreferenceImport) Write(ctx context.Context, rec copyGiftCardBatchMessageRecord) error {
	_, err := s.client.ListPreferenceImports(ctx, &customersv1.ListPreferenceImportsRequest{Filter: &customersv1.ListPreferenceImportsRequest_Filter{Region: rec.Message, Query: rec.Notes}})
	return err
}

// copyGiftCardBatchMessageSavedListQuery hands records to acme.cart.v1.SavedListQueryService.
type copyGiftCardBatchMessageSavedListQuery struct {
	client cartv1.SavedListQueryServiceClient
}

func (s copyGiftCardBatchMessageSavedListQuery) Write(ctx context.Context, rec copyGiftCardBatchMessageRecord) error {
	_, err := s.client.SummarizeSavedLists(ctx, &cartv1.SummarizeSavedListsRequest{SavedListId: rec.Notes})
	return err
}

// copyGiftCardBatchMessageAnomaly passes records to acme.anomalies.v1.AnomalyService.
type copyGiftCardBatchMessageAnomaly struct {
	client anomaliesv1.AnomalyServiceClient
}

func (s copyGiftCardBatchMessageAnomaly) Write(ctx context.Context, rec copyGiftCardBatchMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchAnomalies, &anomaliesv1.SearchAnomaliesRequest{Filter: &anomaliesv1.SearchAnomaliesRequest_Filter{Region: rec.Notes, Query: rec.Message}})
	return err
}

// actOnCopyGiftCardBatchMessage runs the action registered for kind.
func actOnCopyGiftCardBatchMessage(ctx context.Context, kind string, rec copyGiftCardBatchMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"preference-import": func(ctx context.Context) error {
			return copyGiftCardBatchMessagePreferenceImport{client: customersv1.NewPreferenceImportServiceClient(conn)}.Write(ctx, rec)
		},
		"saved-list-query": func(ctx context.Context) error {
			return copyGiftCardBatchMessageSavedListQuery{client: cartv1.NewSavedListQueryServiceClient(conn)}.Write(ctx, rec)
		},
		"anomaly": func(ctx context.Context) error {
			return copyGiftCardBatchMessageAnomaly{client: anomaliesv1.NewAnomalyServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
