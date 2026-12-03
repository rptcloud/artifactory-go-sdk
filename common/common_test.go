package common

import (
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/raynaluzier/artifactory-go-sdk/util"
)

func TestCheckResponseStatus(t *testing.T) {
	for _, tc := range []struct {
		status   int
		wantErr  bool
		wantAuth bool
	}{
		{http.StatusOK, false, false},
		{http.StatusNoContent, false, false},
		{http.StatusUnauthorized, true, true},
		{http.StatusForbidden, true, true},
		{http.StatusNotFound, true, false},
		{http.StatusInternalServerError, true, false},
	} {
		err := CheckResponseStatus(&http.Response{StatusCode: tc.status})
		if (err != nil) != tc.wantErr {
			t.Errorf("status %d: err = %v, want error %v", tc.status, err, tc.wantErr)
		}
		if errors.Is(err, ErrAuthentication) != tc.wantAuth {
			t.Errorf("status %d: authentication error = %v, want %v", tc.status, errors.Is(err, ErrAuthentication), tc.wantAuth)
		}
	}
}

func TestSetLoggingLevelFallsBackToEnvironment(t *testing.T) {
	previous := util.Logging
	t.Cleanup(func() { util.Logging = previous })

	util.Logging = ""
	t.Setenv("LOGGING", "debug")
	if got := SetLoggingLevel(); got != slog.LevelDebug {
		t.Fatalf("level = %v, want DEBUG from LOGGING env var", got)
	}

	util.Logging = "ERROR"
	if got := SetLoggingLevel(); got != slog.LevelError {
		t.Fatalf("level = %v, want util.Logging to take precedence", got)
	}
}
