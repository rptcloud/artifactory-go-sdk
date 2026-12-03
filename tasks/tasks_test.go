package tasks

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/raynaluzier/artifactory-go-sdk/common"
	"github.com/raynaluzier/artifactory-go-sdk/operations"
	"github.com/raynaluzier/artifactory-go-sdk/util"
)

func TestNumberedImageFilesPreservesNamingAndLimit(t *testing.T) {
	got := numberedImageFiles("image", "_", "-ctk.vmdk")
	if len(got) != 14 {
		t.Fatalf("got %d filenames, want 14", len(got))
	}
	if got[0] != "image_1-ctk.vmdk" || got[len(got)-1] != "image_14-ctk.vmdk" {
		t.Fatalf("unexpected numbered filenames: first=%q last=%q", got[0], got[len(got)-1])
	}
}

func TestSnapshotImageFilesPreservesZeroPadding(t *testing.T) {
	got := snapshotImageFiles("image", "-flat.vmdk")
	if len(got) != 14 {
		t.Fatalf("got %d filenames, want 14", len(got))
	}
	if got[0] != "image-000001-flat.vmdk" || got[len(got)-1] != "image-000014-flat.vmdk" {
		t.Fatalf("unexpected snapshot filenames: first=%q last=%q", got[0], got[len(got)-1])
	}
}

func TestUploadSequentialFilesRequiresFirstOnlyWhenConfigured(t *testing.T) {
	sourceDir := t.TempDir()
	files := []string{"image-disk1.vmdk", "image-disk2.vmdk"}

	client := operations.NewClient(operations.ClientConfig{ServerAPI: "http://unused", Token: "unused"})
	missing, err := uploadSequentialFiles(client, sourceDir, "/repo/", "image", files, true)
	if err != nil {
		t.Fatal(err)
	}
	if missing != files[0] {
		t.Fatalf("required missing file = %q, want %q", missing, files[0])
	}

	missing, err = uploadSequentialFiles(client, sourceDir, "/repo/", "image", files, false)
	if err != nil {
		t.Fatal(err)
	}
	if missing != "" {
		t.Fatalf("optional missing file = %q, want empty", missing)
	}
}

func TestDownloadArtifactsPreservesURLCase(t *testing.T) {
	outputDir := t.TempDir()
	requestedPath := "/Repo/MixedCase.OVA"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != requestedPath {
			t.Errorf("path = %q, want %q", r.URL.Path, requestedPath)
		}
		_, _ = io.WriteString(w, "artifact bytes")
	}))
	defer server.Close()

	previousServer, previousToken, previousOutputDir := util.ServerApi, util.Token, util.OutputDir
	util.ServerApi, util.Token, util.OutputDir = "sentinel-server", "sentinel-token", "sentinel-output"
	t.Cleanup(func() {
		util.ServerApi, util.Token, util.OutputDir = previousServer, previousToken, previousOutputDir
	})

	if got := DownloadArtifacts(server.URL+"/artifactory/api", "test-token", server.URL+requestedPath, outputDir); got != "End of download process" {
		t.Fatalf("result = %q, want successful completion", got)
	}
	if util.ServerApi != "sentinel-server" || util.Token != "sentinel-token" || util.OutputDir != "sentinel-output" {
		t.Fatal("DownloadArtifacts changed package-level configuration")
	}
	contents, err := os.ReadFile(filepath.Join(outputDir, "MixedCase", "MixedCase.OVA"))
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "artifact bytes" {
		t.Fatalf("downloaded contents = %q", contents)
	}
}

func TestDownloadArtifactsReportsPrimaryDownloadFailure(t *testing.T) {
	outputDir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer server.Close()

	previousServer, previousToken, previousOutputDir := util.ServerApi, util.Token, util.OutputDir
	util.ServerApi = server.URL + "/artifactory/api"
	util.Token = "test-token"
	util.OutputDir = outputDir
	t.Cleanup(func() {
		util.ServerApi, util.Token, util.OutputDir = previousServer, previousToken, previousOutputDir
	})

	if got := DownloadArtifacts(util.ServerApi, util.Token, server.URL+"/Repo/MixedCase.OVA", outputDir); got != "File download failed" {
		t.Fatalf("result = %q, want download failure", got)
	}
}

func TestTypedTaskResultsReportInvalidInputs(t *testing.T) {
	uploadResult := UploadArtifactsResult("server", "token", "ova", "", "", "/repo")
	if uploadResult.Status != TaskInvalidInput || uploadResult.IsSuccess() {
		t.Fatalf("upload result = %#v, want invalid input", uploadResult)
	}
	if uploadResult.Message != "Missing required inputs" {
		t.Fatalf("upload message = %q", uploadResult.Message)
	}

	downloadResult := DownloadArtifactsResult("server", "token", "", "")
	if downloadResult.Status != TaskInvalidInput || downloadResult.IsSuccess() {
		t.Fatalf("download result = %#v, want invalid input", downloadResult)
	}
	if downloadResult.Message != "Missing required inputs" {
		t.Fatalf("download message = %q", downloadResult.Message)
	}
}

func TestGetImageDetailsUsesExplicitConfiguration(t *testing.T) {
	artifactURI := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer explicit-token" {
			t.Errorf("authorization = %q", got)
		}
		switch r.URL.Path {
		case "/artifactory/api/search/artifact":
			artifactURI = serverURL(r) + "/artifactory/api/storage/repo/Image.ova"
			_, _ = io.WriteString(w, `{"results":[{"uri":"`+artifactURI+`"}]}`)
		case "/artifactory/api/storage/repo/Image.ova":
			_, _ = io.WriteString(w, `{"created":"2025-01-02T03:04:05Z","downloadUri":"https://artifactory.example/repo/Image.ova"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	previousServer, previousToken := util.ServerApi, util.Token
	util.ServerApi, util.Token = "sentinel-server", "sentinel-token"
	t.Cleanup(func() { util.ServerApi, util.Token = previousServer, previousToken })

	gotURI, gotName, gotDate, gotDownloadURI, err := GetImageDetails(server.URL+"/artifactory/api", "explicit-token", "image", "ova", nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotURI != artifactURI || gotName != "Image" || gotDate != "2025-01-02T03:04:05Z" || gotDownloadURI != "https://artifactory.example/repo/Image.ova" {
		t.Fatalf("unexpected artifact details: uri=%q name=%q date=%q download=%q", gotURI, gotName, gotDate, gotDownloadURI)
	}
	if util.ServerApi != "sentinel-server" || util.Token != "sentinel-token" {
		t.Fatal("GetImageDetails changed package-level configuration")
	}
}

// A property filter must apply even when only one artifact matches the name and type (test 1.8 bug).
func TestGetImageDetailsAppliesFilterToSingleMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/artifactory/api/search/artifact":
			_, _ = io.WriteString(w, `{"results":[{"uri":"`+serverURL(r)+`/artifactory/api/storage/repo/image.ovf"}]}`)
		case r.URL.Path == "/artifactory/api/storage/repo/image.ovf" && r.URL.RawQuery == "properties":
			_, _ = io.WriteString(w, `{"properties":{"release":["stable"]}}`)
		case r.URL.Path == "/artifactory/api/storage/repo/image.ovf":
			_, _ = io.WriteString(w, `{"created":"2025-01-02T03:04:05Z","downloadUri":"https://artifactory.example/repo/image.ovf"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api := server.URL + "/artifactory/api"

	if uri, _, _, _, err := GetImageDetails(api, "token", "image", "ovf", []string{"release=nope"}); err == nil {
		t.Fatalf("non-matching filter returned %q, want an error", uri)
	}

	uri, _, _, _, err := GetImageDetails(api, "token", "image", "ovf", []string{"release=stable"})
	if err != nil {
		t.Fatalf("matching filter: %v", err)
	}
	if !strings.HasSuffix(uri, "/repo/image.ovf") {
		t.Fatalf("matching filter returned %q", uri)
	}
}

// A rejected token must be reported as an authentication problem, not "no results" (test 1.N3).
func TestGetImageDetailsReportsRejectedToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"errors":[{"status":401,"message":"Bad credentials"}]}`, http.StatusUnauthorized)
	}))
	defer server.Close()

	_, _, _, _, err := GetImageDetails(server.URL+"/artifactory/api", "bad-token", "image", "ova", nil)
	if !errors.Is(err, common.ErrAuthentication) {
		t.Fatalf("err = %v, want ErrAuthentication", err)
	}
}

func TestDownloadGeneralArtifactReportsRejectedToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := DownloadGeneralArtifact(server.URL+"/artifactory/api", "bad-token", t.TempDir(), "/repo/folder/", "file.txt", "test")
	if !errors.Is(err, common.ErrAuthentication) {
		t.Fatalf("err = %v, want ErrAuthentication", err)
	}
}

func TestSetupTestUsesExplicitConfiguration(t *testing.T) {
	localArtifact := filepath.Join(t.TempDir(), "test-artifact.txt")
	if err := os.WriteFile(localArtifact, []byte("test artifact"), 0600); err != nil {
		t.Fatal(err)
	}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer explicit-token" {
			t.Errorf("authorization = %q", got)
		}
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/artifactory/api/repositories/test-packer-plugin":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPut && r.URL.Path == "/artifactory/test-packer-plugin/test-artifact.txt":
			_, _ = io.WriteString(w, `{"downloadUri":"`+server.URL+`/artifactory/test-packer-plugin/test-artifact.txt"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/artifactory/api/storage/test-packer-plugin/test-artifact.txt":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	previousServer, previousToken := util.ServerApi, util.Token
	util.ServerApi, util.Token = "sentinel-server", "sentinel-token"
	t.Cleanup(func() { util.ServerApi, util.Token = previousServer, previousToken })

	artifactURI, err := SetupTest(server.URL+"/artifactory/api", "explicit-token", localArtifact, []string{"release=stable"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := server.URL + "/artifactory/api/storage/test-packer-plugin/test-artifact.txt"; artifactURI != want {
		t.Fatalf("artifact URI = %q, want %q", artifactURI, want)
	}
	if util.ServerApi != "sentinel-server" || util.Token != "sentinel-token" {
		t.Fatal("SetupTest changed package-level configuration")
	}
}

func TestTeardownTestUsesExplicitConfiguration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/artifactory/api/repositories/test-packer-plugin" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer explicit-token" {
			t.Errorf("authorization = %q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	previousServer, previousToken := util.ServerApi, util.Token
	util.ServerApi, util.Token = "sentinel-server", "sentinel-token"
	t.Cleanup(func() { util.ServerApi, util.Token = previousServer, previousToken })

	if got := TeardownTest(server.URL+"/artifactory/api", "explicit-token"); got != "200" {
		t.Fatalf("teardown status = %q, want 200", got)
	}
	if util.ServerApi != "sentinel-server" || util.Token != "sentinel-token" {
		t.Fatal("TeardownTest changed package-level configuration")
	}
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
}
