package operations

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/raynaluzier/artifactory-go-sdk/common"
	"github.com/raynaluzier/artifactory-go-sdk/util"
)

type Contents struct {
	Child    string
	IsFolder bool
}

type artifJson struct {
	Repo         string `json:"repo"`
	Path         string `json:"path"`
	Created      string `json:"created"`
	CreatedBy    string `json:"createdBy"`
	LastModified string `json:"lastModified"`
	ModifiedBy   string `json:"modifiedBy"`
	LastUpdated  string `json:"lastUpdated"`
	DownloadUri  string `json:"downloadUri"`
	MimeType     string `json:"mimeType"`
	Size         string `json:"size"`
	Checksums    struct {
		Sha1   string `json:"sha1"`
		Md5    string `json:"md5"`
		Sha256 string `json:"sha256"`
	} `json:"checksums"`
	OriginalChecksums struct {
		Sha1   string `json:"sha1"`
		Md5    string `json:"md5"`
		Sha256 string `json:"sha256"`
	} `json:"originalChecksums"`
	Uri string `json:"uri"`
}

var foundPaths []string

func ListRepos() ([]string, error) {
	var listRepos []string
	bearer := common.SetBearer(util.Token)
	requestPath := util.ServerApi + "/repositories"

	common.LogTxtHandler().Info(">>> Getting list of available repos...")
	common.LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + requestPath)

	request, err := http.NewRequest("GET", requestPath, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Add("Authorization", bearer)

	client := &http.Client{}
	response, err := client.Do(request)
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error on API response from 'GET' " + requestPath + " - " + strErr)
		return nil, err
	} else {
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		common.LogTxtHandler().Debug("REQUEST RESPONSE: " + string(body))

		// JSON return is an array of strings '[{"key":"repo_name1, "type":"LOCAL"...}, {"key":"repo_name2"}...]'
		type reposJson struct {
			Key         string `json:"key"`
			Description string `json:"description"`
			Type        string `json:"type"`
			Url         string `json:"url"`
			PackageType string `json:"packageType"`
		}

		var jsonData []reposJson
		err = json.Unmarshal(body, &jsonData)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Could not unmarshal response - " + strErr)
		}

		if len(jsonData) != 0 {
			for _, k := range jsonData {
				listRepos = append(listRepos, k.Key)
				common.LogTxtHandler().Debug("FOUND REPO: " + k.Key)
			}
			return listRepos, nil
		} else {
			err := errors.New("No repos found")
			common.LogTxtHandler().Warn("No repos found")
			return nil, err
		}
	}
	return listRepos, nil
}

func GetDownloadUri(artifUri string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token}).GetDownloadUri(artifUri)
}

func (c *Client) getArtifactDetails(artifUri string) (*artifJson, error) {
	if artifUri == "" {
		return nil, errors.New("artifact URI is required")
	}
	request, err := http.NewRequest(http.MethodGet, artifUri, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", common.SetBearer(c.token))
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if err := common.CheckResponseStatus(response); err != nil {
		return nil, fmt.Errorf("get artifact details: %w", err)
	}
	var details artifJson
	if err := json.NewDecoder(response.Body).Decode(&details); err != nil {
		return nil, fmt.Errorf("decode artifact details: %w", err)
	}
	return &details, nil
}

func (c *Client) GetDownloadUri(artifUri string) (string, error) {
	common.LogTxtHandler().Info(">>> Getting Download URI from Artifact URI: " + artifUri + "...")
	details, err := c.getArtifactDetails(artifUri)
	if err != nil {
		return "", err
	}
	if details.DownloadUri == "" {
		return "", errors.New("artifact response did not include a download URI")
	}
	return details.DownloadUri, nil
}

func GetCreateDate(artifUri string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token}).GetCreateDate(artifUri)
}

func (c *Client) GetCreateDate(artifUri string) (string, error) {
	common.LogTxtHandler().Info(">>> Getting Create Date for Artifact: " + artifUri + "...")
	details, err := c.getArtifactDetails(artifUri)
	if err != nil {
		return "", err
	}
	if details.Created == "" {
		return "", errors.New("artifact response did not include a creation date")
	}
	return details.Created, nil
}

func GetArtifactNameFromUri(artifUri string) string {
	// Parses artifact name from artifact's URI
	common.LogTxtHandler().Info(">>> Getting Artifact Name from URI...")
	fileName := path.Base(artifUri)
	ext := filepath.Ext(fileName)
	artifactName := strings.TrimSuffix(fileName, ext)
	common.LogTxtHandler().Info("ARTIFACT NAME: " + artifactName)
	return artifactName
}

type ClientConfig struct {
	ServerAPI  string
	Token      string
	OutputDir  string
	HTTPClient *http.Client
}

type Client struct {
	serverAPI  string
	token      string
	outputDir  string
	httpClient *http.Client
}

func NewClient(config ClientConfig) *Client {
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{
		serverAPI:  config.ServerAPI,
		token:      config.Token,
		outputDir:  config.OutputDir,
		httpClient: httpClient,
	}
}

func RetrieveArtifact(downloadUri string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token, OutputDir: util.OutputDir}).RetrieveArtifact(downloadUri)
}

func (c *Client) RetrieveArtifact(downloadUri string) (string, error) {
	if downloadUri == "" {
		return "File download failed.", errors.New("no download URI was provided")
	}

	fileURL, err := url.Parse(downloadUri)
	if err != nil {
		return "File download failed.", fmt.Errorf("parse download URI: %w", err)
	}
	fileName := path.Base(fileURL.Path)
	if fileName == "." || fileName == "/" || fileName == "" {
		return "File download failed.", errors.New("download URI does not include a file name")
	}

	outputDir := c.outputDir
	if outputDir == "" {
		outputDir, err = os.UserHomeDir()
		if err != nil {
			return "File download failed.", fmt.Errorf("get user's home directory: %w", err)
		}
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "File download failed.", fmt.Errorf("create output directory: %w", err)
	}

	request, err := http.NewRequest(http.MethodGet, downloadUri, nil)
	if err != nil {
		return "File download failed.", err
	}
	request.Header.Set("Authorization", common.SetBearer(c.token))
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "File download failed.", err
	}
	defer response.Body.Close()

	if err := common.CheckResponseStatus(response); err != nil {
		return "File download failed.", fmt.Errorf("download: %w", err)
	}
	file, err := os.Create(filepath.Join(outputDir, fileName))
	if err != nil {
		return "File download failed.", fmt.Errorf("create destination file: %w", err)
	}
	if _, err := io.Copy(file, response.Body); err != nil {
		file.Close()
		return "File download failed.", fmt.Errorf("write downloaded artifact: %w", err)
	}
	if err := file.Close(); err != nil {
		return "File download failed.", fmt.Errorf("close downloaded artifact: %w", err)
	}
	return "Completed file download", nil
}

func UploadFile(sourcePath, targetPath string) (string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).UploadFile(sourcePath, targetPath)
}

func (c *Client) UploadFile(sourcePath, targetPath string) (string, error) {
	if sourcePath == "" || targetPath == "" {
		return "", errors.New("cannot upload without a source file and target path")
	}
	if filepath.Ext(sourcePath) == "" {
		return "", errors.New("source path must include a filename with an extension")
	}

	filePath := filepath.Dir(sourcePath)
	fileName := filepath.Base(sourcePath)
	filesInDirectory, err := os.ReadDir(filePath)
	if err != nil {
		return "", err
	}
	for _, file := range filesInDirectory {
		if strings.EqualFold(fileName, file.Name()) {
			fileName = file.Name()
			break
		}
	}
	actualSourcePath := filepath.Join(filePath, fileName)
	file, err := os.Open(actualSourcePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			common.LogTxtHandler().Warn("File doesn't exist.")
			return "", nil
		}
		return "", err
	}
	defer file.Close()

	baseURL := strings.TrimSuffix(strings.TrimRight(c.serverAPI, "/"), "/api")
	artifactURL := strings.TrimRight(baseURL, "/") + "/" + strings.Trim(targetPath, "/") + "/" + url.PathEscape(fileName)
	request, err := http.NewRequest(http.MethodPut, artifactURL, file)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", common.SetBearer(c.token))

	common.LogTxtHandler().Debug("REQUEST: Sending 'PUT' request to: " + artifactURL)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("Artifactory upload failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var result artifJson
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode Artifactory upload response: %w", err)
	}
	if result.DownloadUri == "" {
		return "", errors.New("Artifactory upload response did not include a download URI")
	}
	return result.DownloadUri, nil
}

func DeleteArtifact(artifUri string) (string, error) {
	bearer := common.SetBearer(util.Token)
	var statusCode string
	common.LogTxtHandler().Info(">>> Deleting Artifact: " + artifUri + "...")

	if artifUri != "" {
		common.LogTxtHandler().Debug("REQUEST: Sending 'DELETE' request to: " + artifUri)
		request, err := http.NewRequest("DELETE", artifUri, nil)
		if err != nil {
			return "", err
		}
		request.Header.Add("Authorization", bearer)

		client := &http.Client{}
		response, err := client.Do(request)

		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error on response. " + strErr)
			return "", err
		} else {
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				strErr := fmt.Sprintf("%v\n", err)
				common.LogTxtHandler().Error("Error getting response body. " + strErr)
			}
			common.LogTxtHandler().Info("REQUEST RESPONSE: " + string(body))

			if response.StatusCode == 204 {
				common.LogTxtHandler().Info("Request completed successfully")
				statusCode = "204"
			} else {
				common.LogTxtHandler().Info("Unable to complete request")
				statusCode = "404"
			}
		}
	} else {
		err := errors.New("Unable to DELETE item without artifact URI.")
		common.LogTxtHandler().Error("Supplied artifact path is: " + artifUri)
		common.LogTxtHandler().Error("Unable to DELETE item without artifact URI.")
		return "", err
	}
	return statusCode, nil
}

func GetLatestArtifactFromList(list []string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token}).GetLatestArtifactFromList(list)
}

func (c *Client) GetLatestArtifactFromList(list []string) (string, error) {
	var latestItem string
	var dateMap []map[string]string
	if len(list) == 0 {
		return "", errors.New("cannot select a latest artifact from an empty list")
	}

	for item := 0; item < len(list); item++ {
		addMap := make(map[string]string)
		created, err := c.GetCreateDate(list[item])
		if err != nil {
			return "", fmt.Errorf("get created date for %q: %w", list[item], err)
		}
		common.LogTxtHandler().Info("CREATED DATE RETRIEVED:" + created)
		addMap["artifact"] = list[item]
		addMap["created"] = created
		dateMap = append(dateMap, addMap)
	}

	sort.Slice(dateMap, func(i, j int) bool {
		return dateMap[i]["created"] < dateMap[j]["created"]
	})

	latest := len(dateMap) - 1
	latestItem = dateMap[latest]["artifact"]
	common.LogTxtHandler().Info("LATEST ITEM: " + latestItem)
	return latestItem, nil
}

func GetArtifact(downloadUri string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token}).GetArtifact(downloadUri)
}

func (c *Client) GetArtifact(downloadUri string) (string, error) {
	var statusCode string
	common.LogTxtHandler().Info(">>> Getting artifact: " + downloadUri)

	if downloadUri != "" {
		request, err := http.NewRequest("GET", downloadUri, nil)
		if err != nil {
			return "", err
		}
		common.LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + downloadUri)
		request.Header.Set("Authorization", common.SetBearer(c.token))

		response, err := c.httpClient.Do(request)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error on response. " + strErr)
			return "", err
		} else {
			defer response.Body.Close()

			// 200 = found, 404 = not found; anything else (bad token, server error) is a real error,
			// not "not found", so the caller can report it accurately.
			if response.StatusCode == http.StatusOK {
				common.LogTxtHandler().Info("Request completed successfully")
				statusCode = "200"
			} else if response.StatusCode == http.StatusNotFound {
				common.LogTxtHandler().Info("Artifact not found.")
				statusCode = "404"
			} else if err := common.CheckResponseStatus(response); err != nil {
				return "", err
			} else {
				return "", fmt.Errorf("unexpected HTTP status %d getting artifact", response.StatusCode)
			}
		}
	} else {
		err := errors.New("Unable to get artifact without artifact's download URI.")
		common.LogTxtHandler().Error("No download URI provided. Unable to get artifact without artifact's download URI.")
		return "", err
	}

	return statusCode, nil
}

func CheckFileAndUpload_OLD(items []os.DirEntry, sourceDir, targetDir, fileName, imageName string) (string, error) {
	// sourceDir ex: c:\\lab\\ or /lab/ - assumes ending slash
	// targetDir ex: /repo-name/folder/ - assumes ending slash
	var sourcePath, targetPath, downloadUri string
	var err error

	for _, item := range items {
		common.LogTxtHandler().Debug("Checking " + fileName + " against " + item.Name() + "...")
		// File comparison is case-sensitive; it will fail if they don't match.
		// So we'll convert them both to lowercase first...
		itemNameLower := strings.ToLower(item.Name())
		fileNameLower := strings.ToLower(fileName)
		imageNameLower := strings.ToLower(imageName) // as the filename will be lowercase, making folder name match case otherwise will be in a separate folder if existing image folder already exists in lowercase

		if itemNameLower == fileNameLower { //item.Name() == fileName {
			common.LogTxtHandler().Debug("File matches...preparing to upload.")
			sourcePath = sourceDir + fileName

			if imageName != "" {
				targetPath = targetDir + imageNameLower + "/"
			} else {
				targetPath = common.CheckAddSlashToPath(targetDir)
			}

			common.LogTxtHandler().Debug("Source Path: " + sourcePath)
			common.LogTxtHandler().Debug("Target Path: " + targetPath)

			downloadUri, err = UploadFile(sourcePath, targetPath)

			if err != nil {
				strErr := fmt.Sprintf("%v\n", err)
				common.LogTxtHandler().Error("Error uploading: " + fileName + " to: " + targetPath + " - " + strErr)

			} else if downloadUri != "" {
				common.LogTxtHandler().Info("File: " + fileName + " uploaded.")
				common.LogTxtHandler().Info("Download URI: " + downloadUri)
			}
			break
		} else {
			common.LogTxtHandler().Debug("Checking next file...")
		}
	}

	if downloadUri != "" {
		return "Success", nil
	} else if downloadUri == "" && err == nil {
		return "Failed", nil
	} else {
		return "Failed", err
	}
}

func CheckFileAndUpload(sourceDir, targetDir, fileName, imageName string) (string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).CheckFileAndUpload(sourceDir, targetDir, fileName, imageName)
}

func (c *Client) CheckFileAndUpload(sourceDir, targetDir, fileName, imageName string) (string, error) {
	// sourceDir ex: c:\\lab\\ or /lab/ - assumes ending slash
	// targetDir ex: /repo-name/folder/ - assumes ending slash
	var sourcePath, targetPath, downloadUri string
	var err error

	sourcePath = sourceDir + fileName

	if imageName != "" {
		targetPath = targetDir + imageName + "/"
	} else {
		targetPath = common.CheckAddSlashToPath(targetDir)
	}

	common.LogTxtHandler().Debug("Source Path: " + sourcePath)
	common.LogTxtHandler().Debug("Target Path: " + targetPath)

	// 'UploadFile' validates file before upload
	downloadUri, err = c.UploadFile(sourcePath, targetPath)

	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error uploading: " + fileName + " to: " + targetPath + " - " + strErr)
	} else if downloadUri != "" {
		common.LogTxtHandler().Info("File: " + fileName + " uploaded.")
		common.LogTxtHandler().Info("Download URI: " + downloadUri)
	} else {
		common.LogTxtHandler().Debug("Checking next file...")
	}

	if downloadUri != "" {
		return "Success", nil
	} else if downloadUri == "" && err == nil {
		return "Failed", nil
	} else {
		return "Failed", err
	}
}

func CheckFileAndDownload(checkFile, downloadPath, task string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token, OutputDir: util.OutputDir}).CheckFileAndDownload(checkFile, downloadPath, task)
}

func (c *Client) CheckFileAndDownload(checkFile, downloadPath, task string) (string, error) {
	// checkFile - filename with extension
	// downloadPath - parsed Artifactory path to artifact without the artifact file name
	// task - what file check we are performing
	var resultMsg string
	common.LogTxtHandler().Debug("Download Path: " + downloadPath)
	statusCode, err := c.GetArtifact(downloadPath + checkFile)
	if err != nil {
		return "Failed", err
	}
	common.LogTxtHandler().Debug("Status code of GetArtifact: " + statusCode)

	if statusCode == "200" {
		// If we found the artifact, download it...
		resultMsg, err = c.RetrieveArtifact(downloadPath + checkFile)
		if err != nil {
			common.LogTxtHandler().Error(resultMsg)
			return "Failed", err
		}
		common.LogTxtHandler().Info("End of " + task)
		return "Success", nil
	} else {
		common.LogTxtHandler().Error("Artifact not found. Check the server path or artifact name.")
		err := errors.New("Artifact not found. Check the server path or artifact name.")
		return "Failed", err
	}
}

func CheckFileLoopAndDownload(imageName, downloadPath, extString, task string) (string, error) {
	return NewClient(ClientConfig{Token: util.Token, OutputDir: util.OutputDir}).CheckFileLoopAndDownload(imageName, downloadPath, extString, task)
}

func (c *Client) CheckFileLoopAndDownload(imageName, downloadPath, extString, task string) (string, error) {
	// imageName - name of image we'll use to construct the filename with
	// downloadPath - parsed Artifactory path to artifact without the artifact file name
	// extString - vSphere-based disk file extension - ex: ".vmdk", "-ctk.vmdk", "-flat.vmdk"
	// task - what file check we are performing
	var resultMsg, strI string
	for i := 1; i < 15; i++ { // allowing possibility of up to 15 disk files
		strI = strconv.Itoa(i)
		checkFile := imageName + "_" + strI + extString
		statusCode, err := c.GetArtifact(downloadPath + checkFile)
		if err != nil {
			return "Failed", err
		}
		if statusCode == "200" {
			// If we found the artifact, download it...
			resultMsg, err = c.RetrieveArtifact(downloadPath + checkFile)
			if err != nil {
				common.LogTxtHandler().Error(resultMsg)
				return "Failed", err
			}
		} else {
			common.LogTxtHandler().Info("End of " + task)
			break
		}
	}
	return "Success", nil
}
