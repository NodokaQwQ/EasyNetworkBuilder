package notification

import (
	"context"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/database/notificationdefaults"
)

func init() {
	notificationdefaults.RegisterTrafficReportRetentionReconciler(func() error {
		return EnsureTrafficReportMetricRetention(context.Background())
	})
}
