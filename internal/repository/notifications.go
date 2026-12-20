package repository

import (
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

type NotificationRepository interface {
	ListDueNotificationDeliveries(time.Time, int) ([]domain.NotificationDelivery, error)
	UpdateNotificationDelivery(domain.NotificationDelivery) error
	ListNotificationDeliveries(int64, int) ([]domain.NotificationDelivery, error)
}
