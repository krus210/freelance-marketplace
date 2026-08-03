package handler

import (
	"context"

	notificationv1 "github.com/sskorolev/freelance-marketplace/gen/notification/v1"
)

type NotificationUseCase interface {
	SendOffer(workerID, taskID, message string) (string, bool)
	SendNotification(notifType, recipientID, title string) (string, bool)
	RejectOffer(workerID, taskID, reason string) (string, bool)
	SendClientNotification(clientID, notifType, title, body string) (string, bool)
}

type NotificationHandler struct {
	notificationv1.UnimplementedNotificationServiceServer
	uc NotificationUseCase
}

func NewNotificationHandler(uc NotificationUseCase) *NotificationHandler {
	return &NotificationHandler{uc: uc}
}

func (h *NotificationHandler) SendOffer(_ context.Context, req *notificationv1.SendOfferRequest) (*notificationv1.SendOfferResponse, error) {
	notifID, success := h.uc.SendOffer(req.GetWorkerId(), req.GetTaskId(), req.GetMessage())
	return &notificationv1.SendOfferResponse{
		Success:        success,
		NotificationId: notifID,
	}, nil
}

func (h *NotificationHandler) SendNotification(_ context.Context, req *notificationv1.SendNotificationRequest) (*notificationv1.SendNotificationResponse, error) {
	notifID, success := h.uc.SendNotification(req.GetType(), req.GetRecipientId(), req.GetTitle())
	return &notificationv1.SendNotificationResponse{
		Success:        success,
		NotificationId: notifID,
	}, nil
}

func (h *NotificationHandler) RejectOffer(_ context.Context, req *notificationv1.RejectOfferRequest) (*notificationv1.RejectOfferResponse, error) {
	notifID, success := h.uc.RejectOffer(req.GetWorkerId(), req.GetTaskId(), req.GetReason())
	return &notificationv1.RejectOfferResponse{
		Success:        success,
		NotificationId: notifID,
	}, nil
}

func (h *NotificationHandler) SendClientNotification(_ context.Context, req *notificationv1.SendClientNotificationRequest) (*notificationv1.SendClientNotificationResponse, error) {
	notifID, success := h.uc.SendClientNotification(req.GetClientId(), req.GetType(), req.GetTitle(), req.GetBody())
	return &notificationv1.SendClientNotificationResponse{
		Success:        success,
		NotificationId: notifID,
	}, nil
}
