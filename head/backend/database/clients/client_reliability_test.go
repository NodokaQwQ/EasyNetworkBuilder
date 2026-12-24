package clients

import (
	"math"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveClientInfoAllowlistRejectsPrivilegedAndIgnoresUnknownColumns(t *testing.T) {
	db := newClientTestDB(t, "basic-info-allowlist")
	now := time.Date(2026, 8, 19, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Client{
		UUID:      "node-allowlist",
		Token:     "orig-token",
		Name:      "orig-name",
		Hidden:    false,
		CreatedAt: now,
		UpdatedAt: now,
	}).Error)

	err := saveClientInfoWithAutoOrder(db, map[string]interface{}{
		"uuid":                  "node-allowlist",
		"version":               "0.4.3",
		"remote_permissions":    "terminal,files",
		"token":                 "evil-token",
		"name":                  "evil-name",
		"hidden":                true,
		"month_rotate_time":     "00:00:00",
		"month_rotate_timezone": "Asia/Shanghai",
		"nonexistent_column":    "ignored",
	}, false)
	require.NoError(t, err)

	var got models.Client
	require.NoError(t, db.First(&got, "uuid = ?", "node-allowlist").Error)
	assert.Equal(t, "0.4.3", got.Version)
	assert.Equal(t, "terminal,files", got.RemotePermissions)
	assert.Equal(t, "orig-token", got.Token)
	assert.Equal(t, "orig-name", got.Name)
	assert.False(t, got.Hidden)
}

func TestReportVerifyRejectsNaNInfAndNegativeUptime(t *testing.T) {
	valid := v2.Report{
		CPU:    v2.CPUReport{Usage: 50},
		Load:   v2.LoadReport{Load1: 1500, Load5: 1200, Load15: 900},
		Uptime: 3600,
	}
	require.NoError(t, ReportVerify(valid))

	cases := []struct {
		name   string
		mutate func(*v2.Report)
	}{
		{"nan-cpu", func(r *v2.Report) { r.CPU.Usage = math.NaN() }},
		{"inf-load1", func(r *v2.Report) { r.Load.Load1 = math.Inf(1) }},
		{"neg-load5", func(r *v2.Report) { r.Load.Load5 = -0.1 }},
		{"nan-load15", func(r *v2.Report) { r.Load.Load15 = math.NaN() }},
		{"neg-uptime", func(r *v2.Report) { r.Uptime = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := valid
			tc.mutate(&r)
			assert.Error(t, ReportVerify(r))
		})
	}
}
