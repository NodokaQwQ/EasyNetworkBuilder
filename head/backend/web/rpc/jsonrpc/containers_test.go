package jsonrpc

import "testing"

func TestContainerBasicActionsDoNotRequireRotatingGrant(t *testing.T) {
	for _, action := range []string{"inventory", "resources", "container-start", "container-stop", "container-restart", "container-remove", "container-configure", "container-compose-read", "container-compose-validate", "container-compose-apply", "metadata"} {
		if containerNeedsReauth(action, map[string]any{}) {
			t.Fatal("basic action requires reauthentication", action)
		}
	}
	if containerNeedsReauth("metadata", map[string]any{"protected": true}) {
		t.Fatal("enabling protection requires reauthentication")
	}
	for _, action := range []string{"container-exec", "compose-create", "community-deploy", "image-pull", "volume-remove", "unknown"} {
		if !containerNeedsReauth(action, nil) {
			t.Fatal("advanced action skipped reauthentication", action)
		}
	}
	if !containerNeedsReauth("metadata", map[string]any{"protected": false}) {
		t.Fatal("unprotect bypass")
	}
}

func TestContainerRetentionValidationAndDisableConfirmation(t *testing.T) {
	for _, value := range []any{float64(-1), float64(101), float64(1.5), "3", nil} {
		if _, err := containerRetentionSetting(value, true); err == nil {
			t.Fatal("invalid value accepted", value)
		}
	}
	if _, err := containerRetentionSetting(float64(0), false); err == nil {
		t.Fatal("disabled without risk confirmation")
	}
	for _, n := range []float64{0, 1, 3, 100} {
		if got, err := containerRetentionSetting(n, true); err != nil || got != int(n) {
			t.Fatal(got, err)
		}
	}
}
