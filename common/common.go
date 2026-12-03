package common

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/raynaluzier/artifactory-go-sdk/util"
)

var logLevel slog.Level

type ClientConfig struct {
	ServerAPI  string
	Token      string
	HTTPClient *http.Client
}

type Client struct {
	serverAPI  string
	token      string
	httpClient *http.Client
}

func NewClient(config ClientConfig) *Client {
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{serverAPI: config.ServerAPI, token: config.Token, httpClient: httpClient}
}

func SetBearer(token string) string {
	bearer := "Bearer " + token
	return bearer
}

// ErrAuthentication is returned (wrapped) when Artifactory rejects the token. Callers can test for it with errors.Is.
var ErrAuthentication = errors.New("Artifactory rejected the request: check the Artifactory token and that it has access to this repository")

// CheckResponseStatus returns nil for 2xx responses, an error wrapping ErrAuthentication for 401/403,
// and an error naming the status code for anything else. Callers that treat 404 as "not found"
// should check for it before calling this.
func CheckResponseStatus(response *http.Response) error {
	switch {
	case response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices:
		return nil
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		LogTxtHandler().Error(ErrAuthentication.Error() + fmt.Sprintf(" (HTTP %d)", response.StatusCode))
		return fmt.Errorf("%w (HTTP %d)", ErrAuthentication, response.StatusCode)
	default:
		return fmt.Errorf("Artifactory request failed with HTTP status %d", response.StatusCode)
	}
}

func CheckOsPlatform() string {
	// Detects the operating system this program is running on
	os := runtime.GOOS
	return os
}

func ConvertToLowercase(inputStr string) string {
	lowerStr := strings.ToLower(inputStr)
	return lowerStr
}

func ConvertToUppercase(inputStr string) string {
	upperStr := strings.ToUpper(inputStr)
	return upperStr
}

func RemoveDuplicateStrings(listOfStrings []string) []string {
	allStrings := make(map[string]bool)

	list := []string{}
	for _, item := range listOfStrings {
		if _, value := allStrings[item]; !value {
			allStrings[item] = true
			list = append(list, item)
		}
	}
	return list
}

func ReturnWithDupCounts(listOfStrings []string) map[string]int {
	countMap := make(map[string]int)

	for _, str := range listOfStrings {
		countMap[str]++
	}
	return countMap
}

func ReturnDuplicates(countMap map[string]int) []string {
	// Takes in a count map of strings and their number of duplicate occurances (map[str1:1, str2:5, str3:1])
	// For any strings with more than one occurance, the string is added to the duplicates list and returned
	duplicates := []string{}

	for str, count := range countMap {
		if count > 1 {
			duplicates = append(duplicates, str)
		}
	}
	return duplicates
}

func SetArtifUriFromDownloadUri(downloadUri string) string {
	return ArtifactURIFromDownloadURI(downloadUri, util.ServerApi)
}

func ArtifactURIFromDownloadURI(downloadUri, serverAPI string) string {
	var artifPrefixUri string
	var artifSuffix string
	var artifUri string

	if strings.Contains(downloadUri, "8082") { // if self-hosted, port was 8082		(http://server.com:8082/artfactory/repo-key/folder/artifact.ext)
		downloadUri = strings.Replace(downloadUri, "8082", "8081", 1) // Replace port 8082 with 8081			(http://server.com:8081/artfactory/api)
		artifPrefixUri = strings.TrimSuffix(serverAPI, "/api")        // Trim ending '/api' from server url   (http://server.com:8081/artfactory)
		artifSuffix = strings.TrimPrefix(downloadUri, artifPrefixUri) // Trim server url to get artifact path (/repo-key/folder/artifact.ext)
		artifUri = artifPrefixUri + "/api/storage" + artifSuffix      // Form artifact URI -> http://server.com:8081/artfactory/api/storage/repo-key/folder/artifact.ext

	} else { // self-hosted with port 8081 or hosted jfrog.io
		artifPrefixUri = strings.TrimSuffix(serverAPI, "/api")        // Trim ending '/api' from server url
		artifSuffix = strings.TrimPrefix(downloadUri, artifPrefixUri) // Trim server url to get artifact path (/repo-key/folder/artifact.ext)
		artifUri = artifPrefixUri + "/api/storage" + artifSuffix      // Form artifact URI
	}
	return artifUri
}

func FormatServerForDownloadUri(serverApi string) string {
	// When we're building the download URI rather than providing it, we need to trim "api" from the server path
	// The order of the strings check matters
	if strings.Contains(serverApi, "api/") { // http://server.com:8081/artfactory/api/
		trimmedServer := strings.TrimSuffix(serverApi, "api/") // http://server.com:8081/artfactory/
		return trimmedServer
	} else if strings.Contains(serverApi, "api") {
		trimmedServer := strings.TrimSuffix(serverApi, "api")
		return trimmedServer
	} else {
		return serverApi
	}
}

func SearchForExactString(searchTerm, inputStr string) (bool, error) {
	// For example: "win2022" will return true if input string is "win2022", false if "win2022-iis"
	result, err := regexp.MatchString("(?sm)^"+searchTerm+"$", inputStr)
	if err != nil {
		fmt.Println("Error searching for : " + searchTerm)
		return result, err
	}
	return result, err
}

func EscapeSpecialChars(input string) string {
	// Takes the output directory provided from the environment variable and adds escape characters
	// For Ex: F:\mypath\ becomes F:\\mypath\\
	var js json.RawMessage
	// Replace newlines with space rather than escaping them
	input = strings.ReplaceAll(input, "\n", " ")
	// Done to take the help of the json.Unmarshal function
	jsonString := createJsonString(input)
	byteValue := []byte(jsonString)
	err := json.Unmarshal(byteValue, &js)

	// Escape special characters only if JSON unmarshal results in an error
	if err != nil {
		out, err := json.Marshal(input)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			LogTxtHandler().Error("JSON marshalling failed with an error. " + strErr)
			return input
		} else {
			// JSON marshal quotes the entire string which results in double quotes at beginning/end of string
			return string(out[1 : len(out)-1])
		}
	}
	return input
}

func createJsonString(input string) string {
	// Used with EscapeSpecialChars function to properly format output directories that may include "\" in path
	jsonString := "{\"key\":\""
	endJson := "\"}"
	jsonString = jsonString + input + endJson
	return jsonString
}

func CheckPathType(path string) bool {
	// Checks path to see if path is Unix-based (has '/') or Windows-based (has '\')
	isWinPath := strings.Contains(path, "\\")
	return isWinPath
}

func StringCompare(inputStr, actualStr string) bool {
	// Performs case INSENSITIVE comparision of strings (like file names)
	// Does NOT do partial string comparisons
	if strings.EqualFold(inputStr, actualStr) {
		return true
	} else { // Different strings
		return false
	}
}

func CheckAddSlashToPath(path string) string {
	lastChar := path[len(path)-1:]
	winPath := CheckPathType(path)

	if winPath == true {
		if lastChar == "\\" {
			LogTxtHandler().Debug("Path: '" + path + "' is formatted properly")
			return path
		} else {
			// Add backslash to path
			path = path + "\\"
			return path
		}
	} else { // Unix Path
		if lastChar == "/" {
			LogTxtHandler().Debug("Path: '" + path + "' is formatted properly")
			return path
		} else {
			// Add forwardslash to path
			path = path + "/"
			return path
		}
	}
}

func ContainsSpecialChars(strings []string) bool {
	// Checks for the special characters disallowed by Artifactory in Properties
	// Returns true if ANY of the chars are found; false if not
	pattern := regexp.MustCompile("[(){}\\[\\]*+^$\\/~`!@#%&<>;, ]") // add '=' back later
	for idx := 0; idx < len(strings); idx++ {
		if pattern.MatchString(strings[idx]) {
			return true
		}
	}
	return false
}

func ParseArtifUriForPath(serverApi, artifactUri string) string {
	if serverApi == "" {
		serverApi = util.ServerApi
	}
	fileName := path.Base(artifactUri)
	artifactPath := strings.TrimSuffix(artifactUri, fileName)
	artifactPath = strings.TrimPrefix(artifactPath, serverApi+"/storage")
	return artifactPath
}

func ParseUriForFilename(artifactUri string) string {
	// This can be the download or artifact URI
	fileName := path.Base(artifactUri)
	return fileName
}

func ParseFilenameForImageName(fileName string) string {
	ext := filepath.Ext(fileName)
	imageName := strings.TrimSuffix(fileName, ext)
	return imageName
}

func SetLoggingLevel() slog.Level {
	// util.Logging wins when a caller sets it; otherwise use the LOGGING environment variable,
	// so the level can be set for plugin runs, where nothing sets util.Logging.
	level := util.Logging
	if level == "" {
		level = os.Getenv("LOGGING")
	}
	level = strings.ToUpper(strings.TrimSpace(level))

	switch level {
	case "INFO":
		logLevel = slog.LevelInfo
	case "WARN":
		logLevel = slog.LevelWarn
	case "ERROR":
		logLevel = slog.LevelError
	case "DEBUG":
		logLevel = slog.LevelDebug
	default:
		logLevel = slog.LevelInfo
	}
	return logLevel
}

func LogTxtHandler() *slog.Logger {
	loggingLevel := SetLoggingLevel()
	opts := &slog.HandlerOptions{
		Level: slog.Level(loggingLevel),
	}
	handler := slog.NewTextHandler(os.Stderr, opts) // stderr: a Packer plugin's stdout is not captured
	txtLogger := slog.New(handler)
	return txtLogger
}

func LogJsonHandler() *slog.Logger {
	loggingLevel := SetLoggingLevel()
	opts := &slog.HandlerOptions{
		Level: slog.Level(loggingLevel),
	}
	handler := slog.NewJSONHandler(os.Stderr, opts)
	jsonLogger := slog.New(handler)
	return jsonLogger
}

func TrimEndSlashUrl(url string) string {
	trimmedUrl := strings.TrimSuffix(url, "/")
	return trimmedUrl
}

// --> The following functions are used for setting up a test environment for artifactory plugin acceptance testing

func CreateTestDirectory(dirName string) string {
	userHomeDir, err := os.UserHomeDir() //does not include ending slash
	if err != nil {
		fmt.Println("Error getting user's home directory: ", err)
	}

	updatedDirPath := CheckAddSlashToPath(userHomeDir)
	dirPath := updatedDirPath + dirName
	newDirPath := CheckAddSlashToPath(dirPath) //adds ending slash

	err = os.Mkdir(newDirPath, 0755)
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error creating directory: " + newDirPath + " - " + strErr)
	} else {
		LogTxtHandler().Info("Successfully created directory: " + newDirPath)
	}

	return newDirPath
}

func RenameFile(oldFilePath, newFilePath string) string {
	// Full path to files
	err := os.Rename(oldFilePath, newFilePath)
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error renaming file - " + strErr)
		return "Failed"
	} else {
		return "Success"
	}
}

// create test artifact...
func CreateTestFile(dirPath, fileName, fileContents string, setAsOva bool) string {
	// fileName should be "file.ext" format
	var (
		err               error
		tmpFile, openFile *os.File
		filePath          string
	)

	filePath = dirPath + fileName

	if tmpFile, err = os.Create(filePath); err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error creating test file - " + strErr)
	}

	err = os.WriteFile(filePath, []byte(fileContents), 0755)
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error writing contents to test file - " + strErr)
	} else {
		LogTxtHandler().Info("File contents written successfully.")
	}

	if err = tmpFile.Close(); err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error closing test tmp file - " + strErr)
	}

	if openFile, err = os.Open(filePath); err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error opening test file - " + strErr)
	}

	if err = openFile.Close(); err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error closing test file - " + strErr)
	}

	if setAsOva == true {
		baseFile := strings.TrimSuffix(fileName, ".txt")
		newFile := baseFile + ".ova"
		newFilePath := dirPath + newFile

		RenameFile(filePath, newFilePath)
		return newFilePath // ex: c:\lab\file.ova
	} else {
		return filePath
	}
}

const testRepoName = "test-packer-plugin" // DO NOT MODIFY

func CreateTestRepo() (string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).CreateTestRepo()
}

func (c *Client) CreateTestRepo() (string, error) {
	LogTxtHandler().Info(">>> Creating test repo: " + testRepoName + "...")

	// this was the only way not to get a JSON parsing error from Artifactory
	jsonData, err := json.Marshal(map[string]interface{}{
		"key":         "test-packer-plugin",
		"rclass":      "local",
		"description": "temporary; test repo for packer plugin testing",
	})
	if err != nil {
		return "", fmt.Errorf("encode test repository request: %w", err)
	}
	requestPath := c.serverAPI + "/repositories/" + testRepoName
	LogTxtHandler().Debug("REQUEST: Sending 'PUT' request to: " + requestPath)

	request, err := http.NewRequest(http.MethodPut, requestPath, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", SetBearer(c.token))
	request.Header.Add("Content-Type", "application/json")

	response, err := c.httpClient.Do(request)

	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error: " + strErr)
		return "", err
	} else {
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		LogTxtHandler().Info(string(body))

		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			LogTxtHandler().Error("Error: " + strErr)
			return "", err
		}

		if response.StatusCode == 200 {
			LogTxtHandler().Info("Request completed successfully")
			testRepoPath := "/" + testRepoName
			return testRepoPath, nil
		} else {
			return "", fmt.Errorf("create test repository failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
		}
	}
}

func DeleteTestRepo() (string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).DeleteTestRepo()
}

func (c *Client) DeleteTestRepo() (string, error) {
	LogTxtHandler().Info(">>> Deleting test repo...")
	var statusCode string
	requestPath := c.serverAPI + "/repositories/" + testRepoName
	LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + requestPath)

	request, err := http.NewRequest(http.MethodDelete, requestPath, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", SetBearer(c.token))
	response, err := c.httpClient.Do(request)

	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error deleting test repo: " + strErr)
		return "", err
	} else {
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		LogTxtHandler().Info(string(body))

		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			LogTxtHandler().Error("Error deleting test repo - " + strErr)
		}

		if response.StatusCode == 200 {
			LogTxtHandler().Info("Request completed successfully")
			statusCode = "200"
		} else {
			LogTxtHandler().Info("Unable to complete request")
			statusCode = "400"
		}
		return statusCode, nil
	}
}

func DeleteTestFile(filePath string) {
	if err := os.Remove(filePath); err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error removing test file - " + strErr)
	} else {
		LogTxtHandler().Info("Successfully removed file: " + filePath)
	}
}

func DeleteTestDirectory(dirPath string) {
	err := os.Remove(dirPath)
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		LogTxtHandler().Error("Error removing test directory - " + strErr)
	} else {
		LogTxtHandler().Info("Successfully removed test directory: " + dirPath)
	}
}
