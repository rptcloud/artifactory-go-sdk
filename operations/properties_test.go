package operations

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/raynaluzier/artifactory-go-sdk/util"
)

func TestClientPropertyMethodsUseExplicitToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer explicit-token" {
			t.Errorf("authorization = %q", got)
		}
		switch r.Method {
		case http.MethodPut:
			if !strings.Contains(r.URL.RawQuery, "release=stable") {
				t.Errorf("property query = %q", r.URL.RawQuery)
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			_, _ = io.WriteString(w, `{"properties":{"release":["stable"]}}`)
		default:
			t.Errorf("unexpected method %q", r.Method)
		}
	}))
	defer server.Close()

	previousToken := util.Token
	util.Token = "different-global-token"
	t.Cleanup(func() { util.Token = previousToken })

	client := NewClient(ClientConfig{Token: "explicit-token", HTTPClient: server.Client()})
	artifactURI := server.URL + "/storage/repo/image.ova"
	status, err := client.SetArtifactProps(artifactURI, []string{"release=stable"})
	if err != nil {
		t.Fatal(err)
	}
	if status != "204" {
		t.Fatalf("status = %q, want 204", status)
	}

	properties, err := client.GetAllPropsForArtifact(artifactURI)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(properties)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "stable") {
		t.Fatalf("properties = %s, want stable value", encoded)
	}
}

func TestClientFiltersPropertiesAndSelectsLatestArtifact(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer explicit-token" {
			t.Errorf("authorization = %q", got)
		}
		if r.URL.Query().Has("properties") {
			_, _ = io.WriteString(w, `{"properties":{"release":["stable"]}}`)
			return
		}
		created := "2025-01-01T00:00:00Z"
		if strings.Contains(r.URL.Path, "newer") {
			created = "2025-02-01T00:00:00Z"
		}
		_, _ = io.WriteString(w, `{"created":"`+created+`"}`)
	}))
	defer server.Close()

	previousToken := util.Token
	util.Token = "different-global-token"
	t.Cleanup(func() { util.Token = previousToken })

	client := NewClient(ClientConfig{Token: "explicit-token", HTTPClient: server.Client()})
	older := server.URL + "/storage/repo/older.ova"
	newer := server.URL + "/storage/repo/newer.ova"
	got, err := client.FilterListByProps([]string{older, newer}, []string{"release=stable"})
	if err != nil {
		t.Fatal(err)
	}
	if got != newer {
		t.Fatalf("artifact = %q, want latest %q", got, newer)
	}
}
