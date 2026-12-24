package store

import (
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/stretchr/testify/require"
)

func TestMarkCommandSentRefreshesStaleSentAndIncrementsAttempts(t *testing.T) {
	st := testDB(t)
	cmd := &models.ControlCommand{
		OperationID: "op-retry-backoff",
		NodeUUID:    "n1",
		Kind:        "applyConfig",
		PayloadJSON: "{}",
	}
	require.NoError(t, st.EnqueueCommand(cmd))
	require.NoError(t, st.MarkCommandSent(cmd.OperationID))

	// Backdate updated_at so the command becomes due for retry.
	oldTime := time.Now().UTC().Add(-5 * time.Minute)
	require.NoError(t, st.DB().Model(&models.ControlCommand{}).
		Where("operation_id = ?", cmd.OperationID).
		Update("updated_at", oldTime).Error)

	due, err := st.DueCommands("n1", 2*time.Minute)
	require.NoError(t, err)
	require.Len(t, due, 1)

	// Marking sent again on retry must refresh updated_at and increment attempts
	// so the next tick does not immediately storm-retry.
	require.NoError(t, st.MarkCommandSent(cmd.OperationID))

	dueAfter, err := st.DueCommands("n1", 2*time.Minute)
	require.NoError(t, err)
	require.Empty(t, dueAfter)

	got, err := st.GetCommand(cmd.OperationID)
	require.NoError(t, err)
	require.Equal(t, 2, got.Attempts)
}

func TestRecordUserPresenceToleratesClockSkew(t *testing.T) {
	st := testDB(t)
	user := &models.NodeUser{NodeUUID: "n1", Username: "skew-user"}
	require.NoError(t, st.UpsertUser(user))

	// Negative clock skew (-5m behind Head): active IP must still be recorded.
	require.NoError(t, st.RecordUserPresence("n1", user.ID, true, []UserIPView{
		{IP: "203.0.113.71", SeenAt: time.Now().UTC().Add(-5 * time.Minute)},
	}))
	views, err := st.ListUserViews("")
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Len(t, views[0].OnlineIPs, 1)
	require.Equal(t, "203.0.113.71", views[0].OnlineIPs[0].IP)

	// Positive clock skew (+10m ahead of Head): stored seen_at must not be pinned in the future.
	require.NoError(t, st.RecordUserPresence("n1", user.ID, true, []UserIPView{
		{IP: "203.0.113.72", SeenAt: time.Now().UTC().Add(10 * time.Minute)},
	}))
	stored, err := st.ListUserIPs(user.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.WithinDuration(t, time.Now().UTC(), stored[0].SeenAt, 5*time.Second)
}
