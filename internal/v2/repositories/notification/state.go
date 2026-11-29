package notification

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// SetRead records whether a notification has been read by a particular user.
// Callers are responsible for authorizing access to the notification.
func (r *Repository) SetRead(
	ctx context.Context,
	userID, notificationID uuid.UUID,
	isRead bool,
) error {
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO user_notification_states (user_id, notification_id, is_read)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, notification_id)
		 DO UPDATE SET is_read = EXCLUDED.is_read`,
		userID,
		notificationID,
		isRead,
	)
	if err != nil {
		return fmt.Errorf("set notification read state: %w", err)
	}

	return nil
}

// MarkRead sets the read state of the given notifications for the user.
// Only notifications on devices owned by the user are affected; ids that
// do not exist or belong to other users are silently ignored. An empty
// ids list is a no-op.
func (r *Repository) MarkRead(
	ctx context.Context,
	userID uuid.UUID,
	ids []uuid.UUID,
	isRead bool,
) error {
	if len(ids) == 0 {
		return nil
	}

	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = id.String()
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_notification_states (user_id, notification_id, is_read)
		SELECT $1, n.id, $3
		FROM device_notifications n
		JOIN devices d ON d.id = n.device_id
		WHERE d.owner_id = $1 AND n.id = ANY($2::uuid[])
		ON CONFLICT (user_id, notification_id)
		DO UPDATE SET is_read = EXCLUDED.is_read`,
		userID, pq.Array(strIDs), isRead)
	if err != nil {
		return fmt.Errorf("mark notifications read: %w", err)
	}

	return nil
}

// CountUnread returns the number of notifications on the user's devices
// that have no read state or an unread state.
func (r *Repository) CountUnread(
	ctx context.Context,
	userID uuid.UUID,
) (int64, error) {
	var count int64

	err := sqlx.GetContext(ctx, r.db, &count, `
		SELECT count(*)
		FROM device_notifications n
		JOIN devices d ON d.id = n.device_id
		LEFT JOIN user_notification_states s
			ON s.notification_id = n.id AND s.user_id = $1
		WHERE d.owner_id = $1 AND COALESCE(s.is_read, false) = false`,
		userID)
	if err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}

	return count, nil
}
