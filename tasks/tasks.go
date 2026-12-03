package tasks

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/raynaluzier/artifactory-go-sdk/common"
	"github.com/raynaluzier/artifactory-go-sdk/operations"
	"github.com/raynaluzier/artifactory-go-sdk/search"
)

type TaskStatus string

const (
	TaskSucceeded        TaskStatus = "succeeded"
	TaskFailed           TaskStatus = "failed"
	TaskInvalidInput     TaskStatus = "invalid_input"
	TaskNotFound         TaskStatus = "not_found"
	TaskUnsupportedInput TaskStatus = "unsupported_input"
)

type TaskResult struct {
	Status  TaskStatus
	Message string
}

func (r TaskResult) IsSuccess() bool {
	return r.Status == TaskSucceeded
}

func GetImageDetails(serverApi, token, artifName, ext string, kvProps []string) (string, string, string, string, error) {
	searchClient := search.NewClient(search.ClientConfig{ServerAPI: serverApi, Token: token})
	operationsClient := operations.NewClient(operations.ClientConfig{ServerAPI: serverApi, Token: token})
	var artifactUri string
	var strErr string

	common.LogTxtHandler().Debug(">>> GETTING IMAGE DETAILS...")
	common.LogTxtHandler().Debug("Getting artifacts by name...")
	listArtifacts, err := searchClient.GetArtifactsByName(artifName)
	if err != nil {
		strErr = fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error getting list of matching artifacts - " + strErr)
		return "", "", "", "", err
	}

	common.LogTxtHandler().Debug("Filtering list of artifacts by file type...")
	listByFileType, err := search.FilterListByFileType(ext, listArtifacts)
	if err != nil {
		strErr = fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error filtering artifacts by file type - " + strErr)
		return "", "", "", "", err
	}

	if len(kvProps) != 0 {
		// A property filter always applies, even when only one artifact matches the name and type;
		// otherwise a single non-matching artifact would be returned as if it had matched.
		common.LogTxtHandler().Debug("Filtering list of artifacts by properties...")
		artifactUri, err = operationsClient.FilterListByProps(listByFileType, kvProps)
		if err != nil {
			strErr = fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error filtering artifacts by properties - " + strErr)
			return "", "", "", "", err
		}
		common.LogTxtHandler().Debug("Artifact found: " + artifactUri)

	} else if len(listByFileType) == 1 {
		// if just one artifact and no property filter, we'll return it
		common.LogTxtHandler().Debug("List of artifacts contains one value...")
		artifactUri = listByFileType[0]

		common.LogTxtHandler().Debug("Artifact found: " + artifactUri)

	} else {
		// if no props passed, but more than one artif is in list, return latest
		common.LogTxtHandler().Debug("List of artifacts contains multiple values...")
		common.LogTxtHandler().Debug("Returning latest...")
		artifactUri, err = operationsClient.GetLatestArtifactFromList(listByFileType)
		if err != nil {
			strErr = fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error getting latest artifact from list - " + strErr)
			return "", "", "", "", err
		}
		common.LogTxtHandler().Debug("Artifact found: " + artifactUri)
	}

	if artifactUri != "" {
		common.LogTxtHandler().Debug("Getting artifact name...")
		artifactName := operations.GetArtifactNameFromUri(artifactUri)
		common.LogTxtHandler().Debug("Artifact Name: " + artifactName)

		common.LogTxtHandler().Debug("Getting creation date for artifact...")
		createDate, err := operationsClient.GetCreateDate(artifactUri)
		if err != nil {
			strErr = fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Unable to get create date of artifact - " + strErr)
			return "", "", "", "", err
		}
		common.LogTxtHandler().Debug("Creation Date is: " + createDate)

		common.LogTxtHandler().Debug("Getting download URI for artifact...")
		downloadUri, err := operationsClient.GetDownloadUri(artifactUri)
		if err != nil {
			strErr = fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Unable to get download URI - " + strErr)
			return "", "", "", "", err
		}
		common.LogTxtHandler().Debug("Download URI: " + downloadUri)

		return artifactUri, artifactName, createDate, downloadUri, nil
	} else {
		return "", "", "", "", err
	}
}

// Must have Artifactory instance licensed at Pro or higher, access to create/remove repos and artifacts
func SetupTest(serverApi, token, testArtifactPath string, kvProps []string, uploadArtifact bool) (string, error) {
	// testArtifactPath is the full path to the artifact -> ex - c:\lab\test-artifact.txt
	// testRepoPath is the target path to put the artifact in -> /test-packer-plugin
	commonClient := common.NewClient(common.ClientConfig{ServerAPI: serverApi, Token: token})
	operationsClient := operations.NewClient(operations.ClientConfig{ServerAPI: serverApi, Token: token})

	// Setup test repo
	testRepoPath, err := commonClient.CreateTestRepo() //-->  /test-packer-plugin
	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Unable to create repo: " + strErr)
		return "Incomplete", err
	}

	if uploadArtifact == true {
		// Upload test artifact to test repo
		// Checks for ending slash on target repo path as part of this
		downloadUri, err := operationsClient.UploadFile(testArtifactPath, testRepoPath)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Unable to get download URI: " + strErr)
			return "", err
		}

		artifactUri := common.ArtifactURIFromDownloadURI(downloadUri, serverApi)

		// Set properties on the test artifact
		statusCode, err := operationsClient.SetArtifactProps(artifactUri, kvProps)
		if statusCode != "204" {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error setting artifact properties: " + strErr)
		}
		return artifactUri, nil
	} else {
		return "Complete", nil
	}

}

func TeardownTest(serverApi, token string) string {
	client := common.NewClient(common.ClientConfig{ServerAPI: serverApi, Token: token})
	common.LogTxtHandler().Debug("DELETING TEST REPO AND ARTIFACT...")

	// Deletes test repo; also deletes test artifact with it
	statusCode, err := client.DeleteTestRepo()
	if statusCode == "200" {
		common.LogTxtHandler().Info("Deletion of test repo with test artifact completed successfully.")
	} else {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Unable to delete test repo and artifact - " + strErr)
	}

	if statusCode == "200" {
		return statusCode
	} else {
		return statusCode
	}
}

func UploadGeneralArtifact(serverApi, token, sourcePath, artifPath, fileName string) (string, error) {
	// Single file at a time
	client := operations.NewClient(operations.ClientConfig{ServerAPI: serverApi, Token: token})

	common.LogTxtHandler().Info(">>> Beginning validation and upload of " + fileName)
	sourcePath = common.CheckAddSlashToPath(sourcePath)
	artifPath = common.CheckAddSlashToPath(artifPath)

	common.LogTxtHandler().Debug("Source Path: " + sourcePath)
	common.LogTxtHandler().Debug("Artifact Path: " + artifPath)

	result, err := client.CheckFileAndUpload(sourcePath, artifPath, fileName, "")

	if result == "Success" {
		common.LogTxtHandler().Info("Successfully uploaded file: " + fileName)
		return result, nil
	} else if result == "Failed" && err == nil {
		common.LogTxtHandler().Info("File not found.")
		return result, nil
	} else {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error uploading file: " + fileName + " - " + strErr)
		return result, err
	}
}

func DownloadGeneralArtifact(serverApi, token, outputDir, artifPath, fileName, task string) (string, error) {
	common.LogTxtHandler().Info(">>> Beginning validation and download of " + fileName)

	serverApi = common.FormatServerForDownloadUri(serverApi)
	serverApi = common.TrimEndSlashUrl(serverApi)
	downloadPath := serverApi + artifPath
	downloadPath = common.CheckAddSlashToPath(downloadPath)

	common.LogTxtHandler().Debug("Server API: " + serverApi)
	common.LogTxtHandler().Debug("Download Path: " + downloadPath)

	client := operations.NewClient(operations.ClientConfig{Token: token, OutputDir: outputDir})
	result, err := client.CheckFileAndDownload(fileName, downloadPath, task)
	if result == "Failed" {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Error downloading file: " + fileName + " - " + strErr)
		return result, err
	} else {
		common.LogTxtHandler().Debug("Successfully downloaded file: " + fileName)
		return result, nil
	}
}

func numberedImageFiles(imageName, separator, suffix string) []string {
	files := make([]string, 0, 14)
	for disk := 1; disk < 15; disk++ {
		files = append(files, imageName+separator+strconv.Itoa(disk)+suffix)
	}
	return files
}

func snapshotImageFiles(imageName, suffix string) []string {
	files := make([]string, 0, 14)
	for disk := 1; disk < 15; disk++ {
		files = append(files, fmt.Sprintf("%s-%06d%s", imageName, disk, suffix))
	}
	return files
}

func uploadSequentialFiles(client *operations.Client, sourceDir, targetDir, imageName string, files []string, requireFirst bool) (string, error) {
	for index, fileName := range files {
		common.LogTxtHandler().Debug("Searching for File Name: " + fileName)
		result, err := client.CheckFileAndUpload(sourceDir, targetDir, fileName, imageName)
		if err != nil {
			return "", fmt.Errorf("upload %s: %w", fileName, err)
		}
		if result == "Failed" {
			if index == 0 && requireFirst {
				return fileName, nil
			}
			break
		}
		common.LogTxtHandler().Info("Successfully uploaded file: " + fileName)
	}
	return "", nil
}

func UploadArtifacts(serverApi, token, imageType, imageName, sourceDir, targetDir string) string {
	return UploadArtifactsResult(serverApi, token, imageType, imageName, sourceDir, targetDir).Message
}

func UploadArtifactsResult(serverApi, token, imageType, imageName, sourceDir, targetDir string) TaskResult {
	// Image files will placed in a folder named after the image, so no need to define a folder specifically for the image
	// targetDir --> /repo/ --> files will be in path: /repo/image1234/image1234.ova, for example

	// sourceDir ex: c:\\lab\\image_name or /lab/image_name - We'll check for/add ending slash if needed
	// targetDir ex: /repo-name/folder - We'll check for/add ending slash if needed
	client := operations.NewClient(operations.ClientConfig{ServerAPI: serverApi, Token: token})
	var fileName string
	var err error
	var fileTypes, failedFiles, notFoundFiles []string
	imageType = strings.ToLower(imageType)

	if imageName != "" && sourceDir != "" && targetDir != "" {
		common.LogTxtHandler().Debug("UPLOADING NEW ARTIFACTS TO ARTIFACTORY...")
		newSourceDir := common.CheckAddSlashToPath(sourceDir) // makes sure ending slash exists
		newTargetDir := common.CheckAddSlashToPath(targetDir)
		//items, _ := os.ReadDir(sourceDir)

		if imageType == "ova" {
			fileName = imageName + ".ova"
			common.LogTxtHandler().Info("Searching for File Name: " + fileName)

			result, err := client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)
			common.LogTxtHandler().Info(result)

			if result == "Failed" && err == nil {
				common.LogTxtHandler().Error("File: " + fileName + " not found.")
				return TaskResult{Status: TaskNotFound, Message: "File: " + fileName + " not found"}
			} else if result == "Failed" && err != nil {
				strErr := fmt.Sprintf("%v", err)
				return TaskResult{Status: TaskFailed, Message: "Error uploading file: " + fileName + " - " + strErr}
			} else {
				return TaskResult{Status: TaskSucceeded, Message: "End of upload process"}
			}

		} else if imageType == "ovf" {
			fileTypes = []string{".ovf", ".mf"}
			for _, ft := range fileTypes {
				fileName = imageName + ft
				common.LogTxtHandler().Info("Searching for File Name: " + fileName)

				result, err := client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)
				common.LogTxtHandler().Info(result)

				if result == "Failed" && err == nil {
					common.LogTxtHandler().Error("File: " + fileName + " not found.")
					notFoundFiles = append(notFoundFiles, fileName)
					break // if one of the core files isn't found, we're stopping here
				} else if result == "Failed" && err != nil {
					strErr := fmt.Sprintf("%v", err)
					common.LogTxtHandler().Error("Error uploading file: " + fileName + " - " + strErr)
					failedFiles = append(failedFiles, fileName)
					break // if one of the core files isn't uploaded, we're stopping here
				} else {
					common.LogTxtHandler().Info("Successfully uploaded: " + fileName)
				}
			}

			// If there were no issues with the main files, we'll continue on
			// But we'll stop checking files if we run into issues
			common.LogTxtHandler().Debug("Starting search for disk files. Up to 15 possible disks will be checked for.")
			common.LogTxtHandler().Debug("Disk check stops after first occurance of disk not found.")
			common.LogTxtHandler().Debug("This can be due to the machine doesn't have any more disks to check, or the disk name doesn't match.")

			if len(notFoundFiles) == 0 && len(failedFiles) == 0 {
				missingFile, err := uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, numberedImageFiles(imageName, "-disk", ".vmdk"), true)
				if err != nil {
					common.LogTxtHandler().Error(err.Error())
					failedFiles = append(failedFiles, "OVF disk files")
				} else if missingFile != "" {
					common.LogTxtHandler().Error("Unable to locate first disk file: " + missingFile)
					notFoundFiles = append(notFoundFiles, missingFile)
				}
			}

			if len(failedFiles) > 0 {
				return TaskResult{Status: TaskFailed, Message: "Errors uploading one or more image files."}
			} else if len(notFoundFiles) > 0 {
				return TaskResult{Status: TaskNotFound, Message: "One or more image files not found."}
			} else {
				return TaskResult{Status: TaskSucceeded, Message: "End of upload process"}
			}

		} else if imageType == "vmtx" {
			var result string
			fileTypes = []string{".vmtx", ".nvram", ".vmsd", ".vmxf"}
			for _, ft := range fileTypes {
				fileName = imageName + ft
				common.LogTxtHandler().Info("Searching for File Name: " + fileName)

				result, err = client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)
				common.LogTxtHandler().Info(result)

				if result == "Failed" && err == nil {
					common.LogTxtHandler().Error("File: " + fileName + " not found.")
					notFoundFiles = append(notFoundFiles, fileName)
					break // if one of the core files isn't found, we're stopping here

				} else if result == "Failed" && err != nil {
					strErr := fmt.Sprintf("%v", err)
					common.LogTxtHandler().Error("Error uploading file: " + fileName + " - " + strErr)
					failedFiles = append(failedFiles, fileName)
					break // if one of the core files isn't uploaded, we're stopping here

				} else {
					common.LogTxtHandler().Info("Successfully uploaded: " + fileName)
				}
			}

			// If there were no issues with the main files, we'll continue on
			// But we'll stop checking files if we run into issues
			// Disk files can start their numbering at different spots/formats, so we have to be careful how we define an error
			if len(notFoundFiles) == 0 && len(failedFiles) == 0 {
				// Search and upload non-numbered virtual disk file
				common.LogTxtHandler().Debug("Starting search for disk files...")
				fileName = imageName + ".vmdk"
				common.LogTxtHandler().Debug("Searching for File Name: " + fileName)

				result, err = client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)
				common.LogTxtHandler().Info(result)

				if err != nil {
					strErr := fmt.Sprintf("%v", err)
					common.LogTxtHandler().Error(result + " - " + strErr)
				}

				common.LogTxtHandler().Debug("Starting search for numbered disk files. Up to 14 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, numberedImageFiles(imageName, "_", ".vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "numbered base VMDK files")
				}

				// Search and upload -ctk disk files ----------------------------------->
				// Search and upload non-numbered virtual disk file
				fileName = imageName + "-ctk.vmdk"
				common.LogTxtHandler().Debug("Searching for File Name: " + fileName)

				result, err = client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)

				if result == "Failed" && err == nil {
					common.LogTxtHandler().Debug("File: " + fileName + " not found.")
				} else if result == "Failed" && err != nil {
					strErr := fmt.Sprintf("%v", err)
					common.LogTxtHandler().Error("Error uploading file: " + fileName + " - " + strErr)
					failedFiles = append(failedFiles, fileName)
				} else {
					common.LogTxtHandler().Info("Successfully uploaded file: " + fileName)
				}

				// Search and upload numbered -ctk disk files
				common.LogTxtHandler().Debug("Starting search for numbered CTK disk files. Up to 15 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, numberedImageFiles(imageName, "_", "-ctk.vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "numbered CTK VMDK files")
				}

				// Search and upload -flat disk files ----------------------------------->
				// Search and upload non-numbered virtual disk file
				fileName = imageName + "-flat.vmdk"
				common.LogTxtHandler().Debug("Searching for File Name: " + fileName)

				result, err = client.CheckFileAndUpload(newSourceDir, newTargetDir, fileName, imageName)

				if result == "Failed" && err == nil {
					common.LogTxtHandler().Debug("File: " + fileName + " not found.")
				} else if result == "Failed" && err != nil {
					strErr := fmt.Sprintf("%v", err)
					common.LogTxtHandler().Error("Error uploading file: " + fileName + " - " + strErr)
					failedFiles = append(failedFiles, fileName)
				} else {
					common.LogTxtHandler().Info("Successfully uploaded file: " + fileName)
				}

				// Search and upload numbered -flat disk files
				common.LogTxtHandler().Debug("Starting search for numbered FLAT disk files. Up to 15 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, numberedImageFiles(imageName, "_", "-flat.vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "numbered flat VMDK files")
				}

				//------- Just covering our bases on other possible disk files that may be present ---------
				// Search [image]-00000#.vmdk files
				common.LogTxtHandler().Info("Doing due diligence check for other possible disk files...")
				common.LogTxtHandler().Debug("Starting search for -00000# disk files. Up to 15 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, snapshotImageFiles(imageName, ".vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "snapshot VMDK files")
				}

				// Search [image]-00000#-ctk.vmdk files
				common.LogTxtHandler().Debug("Starting search for -00000#-ctk disk files. Up to 15 possible disks will be checked.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, snapshotImageFiles(imageName, "-ctk.vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "snapshot CTK VMDK files")
				}

				// Search [image]-00000#-delta.vmdk files // should only exist if there's a snapshot, including just in case
				common.LogTxtHandler().Debug("Starting search for -00000#-delta disk files. Up to 15 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, snapshotImageFiles(imageName, "-delta.vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "snapshot delta VMDK files")
				}

				// Search [image]-00000#-flat.vmdk files
				common.LogTxtHandler().Debug("Starting search for -00000#-flat disk files. Up to 15 possible disks will be checked for.")
				_, err = uploadSequentialFiles(client, newSourceDir, newTargetDir, imageName, snapshotImageFiles(imageName, "-flat.vmdk"), false)
				if err != nil {
					failedFiles = append(failedFiles, "snapshot flat VMDK files")
				}

				if len(failedFiles) > 0 {
					return TaskResult{Status: TaskFailed, Message: "Errors uploading one or more image files."}
				} else if len(notFoundFiles) > 0 {
					return TaskResult{Status: TaskNotFound, Message: "One or more image files not found."}
				} else {
					return TaskResult{Status: TaskSucceeded, Message: "End of upload process"}
				}
			} else {
				return TaskResult{Status: TaskFailed, Message: "Unable to find and/or upload one or more files."}
			}

		} else {
			common.LogTxtHandler().Error("Unsupported or blank image type. Supported image types are OVA, OVF, and VMTX.")
			if imageType != "" {
				return TaskResult{Status: TaskUnsupportedInput, Message: "Unsupported image type"}
			} else {
				return TaskResult{Status: TaskInvalidInput, Message: "Image type is blank"}
			}
		}
	} else {
		common.LogTxtHandler().Error("One or more required inputs have not been provided.")
		common.LogTxtHandler().Error("IMAGE TYPE: " + imageType)
		common.LogTxtHandler().Error("IMAGE NAME: " + imageName)
		common.LogTxtHandler().Error("SOURCE DIR: " + sourceDir)
		common.LogTxtHandler().Error("TARGET DIR:" + targetDir)
		return TaskResult{Status: TaskInvalidInput, Message: "Missing required inputs"}
	}
}

func SetProps(serverApi, token, artifUri string, kvProps []string) (string, error) {
	client := operations.NewClient(operations.ClientConfig{ServerAPI: serverApi, Token: token})

	common.LogTxtHandler().Debug("UPDATING PROPERTIES OF ARTIFACT...")

	statusCode, err := client.SetArtifactProps(artifUri, kvProps)
	common.LogTxtHandler().Debug("Status code of Set Artifact Properties task: " + statusCode)

	if statusCode == "204" {
		props, err := client.GetAllPropsForArtifact(artifUri)

		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Unable to get artifact properties - " + strErr)
			return "", err
		}
		fmt.Println(props)
		return statusCode, nil

	} else {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Unable to set artifact properties - " + strErr)
		return "", err
	}
}

func DownloadArtifacts(serverApi, token, downloadUri, outputDir string) string {
	return DownloadArtifactsResult(serverApi, token, downloadUri, outputDir).Message
}

func DownloadArtifactsResult(serverApi, token, downloadUri, outputDir string) TaskResult {
	// Takes in download URI that corresponds to OVA, OVF, or VMTX file in Artifactory;
	// Will then determine other expected associated artifacts and download those as well
	// Appends an incrementing numeric value (string; up to 15) to disk type and checks for existance of disk file
	// At first occurrance of the file not being found, the check breaks and moves on
	// ** If planning to import image file into vCenter, make the output directory the destination datastore

	common.LogTxtHandler().Info("DOWNLOADING ARTIFACT(S) FROM ARTIFACTORY...")

	var artifactPath string
	var downloadList []string
	var resultMsg string
	var err error
	var strI string
	var extString string
	var task string

	if downloadUri != "" && outputDir != "" {
		fileName := common.ParseUriForFilename(downloadUri)
		downloadPath := strings.TrimSuffix(downloadUri, fileName) // still has slash
		ext := strings.ToLower(filepath.Ext(fileName))
		imageName := common.ParseFilenameForImageName(fileName)

		common.LogTxtHandler().Debug("File Name: " + fileName)
		common.LogTxtHandler().Debug("Download Path: " + downloadPath)
		common.LogTxtHandler().Debug("Extension of File: " + ext)
		common.LogTxtHandler().Debug("Image Name: " + imageName)

		// Create imageName-based folder under Output Dir to house file downloads
		newOutputDir := filepath.Join(outputDir, imageName)
		common.LogTxtHandler().Debug("Original Output Directory: " + outputDir)
		common.LogTxtHandler().Debug("New Output Directory: " + newOutputDir)

		client := operations.NewClient(operations.ClientConfig{Token: token, OutputDir: newOutputDir})
		// Check for output directory and create if it doesn't exist
		if err := os.MkdirAll(newOutputDir, 0755); err != nil {
			common.LogTxtHandler().Error("Error creating directory: " + newOutputDir + " - " + err.Error())
			return TaskResult{Status: TaskFailed, Message: "File download failed"}
		}

		if ext == ".ova" {
			common.LogTxtHandler().Info("Image type identified as OVA. Downloading OVA file...")
			resultMsg, err = client.RetrieveArtifact(downloadUri)
			if err != nil {
				common.LogTxtHandler().Error(resultMsg) // Will contain "Error" with additional info
				return TaskResult{Status: TaskFailed, Message: "File download failed"}
			}

		} else if ext == ".ovf" {
			// Download OVF and assoc files
			common.LogTxtHandler().Info("Image type identified as OVF. Downloading OVF files...")
			downloadList = []string{".ovf", ".mf"}
			for _, item := range downloadList {
				artifactPath = downloadPath + imageName + item // builds URI path for each expected file type
				common.LogTxtHandler().Info("Downloading: " + artifactPath)
				resultMsg, err = client.RetrieveArtifact(artifactPath)
				if err != nil {
					common.LogTxtHandler().Error("Error downloading " + artifactPath)
					common.LogTxtHandler().Error(resultMsg)
					break
				}
			}
			if err != nil {
				common.LogTxtHandler().Error("Download OVF files: " + resultMsg) // Will contain "Error" with additional info
				return TaskResult{Status: TaskFailed, Message: "File download failed"}
			} else {
				common.LogTxtHandler().Info("Download OVF files: " + resultMsg) // "Completed file download"
			}

			// We want the downloadList to fully complete before moving on, but if there were any errors,
			// we won't try to download the disk files.
			if err == nil {
				// Download Disk File(s)
				for i := 1; i < 15; i++ { // allowing possibility of up to 15 disk files
					strI = strconv.Itoa(i)
					checkFile := imageName + "-disk" + strI + ".vmdk" // changing from -disk-# to -disk#
					common.LogTxtHandler().Info("Checking for existance of disk file: " + checkFile)

					statusCode, err := client.GetArtifact(downloadPath + checkFile)
					if err != nil {
						common.LogTxtHandler().Error("Error checking for disk file: " + err.Error())
						return TaskResult{Status: TaskFailed, Message: "File download failed"}
					}
					if statusCode == "200" {
						// If we found the artifact, download it...
						common.LogTxtHandler().Info("Disk file FOUND. Downloading...")
						resultMsg, err = client.RetrieveArtifact(downloadPath + checkFile)
						if err != nil {
							common.LogTxtHandler().Error(resultMsg) // Will contain "Error" with additional info
							return TaskResult{Status: TaskFailed, Message: "File download failed"}
						}
					} else {
						common.LogTxtHandler().Info("Disk file doesn't exist. Reached end of disk files.")
						common.LogTxtHandler().Info("End of OVF disk file checks.")
						break
					}
				}
			} else {
				common.LogTxtHandler().Error("Errors encountered. The remainder of the file download process will terminate.")
			}
		} else if ext == ".vmtx" {
			// Download known, static VMTX files
			common.LogTxtHandler().Info("Image type identified as VMTX. Downloading VMTX files...")
			downloadList = []string{".nvram", ".vmsd", ".vmtx", ".vmxf"}
			for _, item := range downloadList {
				artifactPath = downloadPath + imageName + item // builds URI path for each expected file type
				common.LogTxtHandler().Info("Downloading: " + artifactPath)

				resultMsg, err = client.RetrieveArtifact(artifactPath)
				if err != nil {
					common.LogTxtHandler().Error("Error downloading " + artifactPath)
					common.LogTxtHandler().Error(resultMsg)
					break
				}
			}
			if err != nil {
				common.LogTxtHandler().Error("Download VMTX files: " + resultMsg) // Will contain "Error" with additional info
				return TaskResult{Status: TaskFailed, Message: "File download failed"}
			} else {
				common.LogTxtHandler().Info("Download VMTX files: " + resultMsg) // "Completed file download"
			}

			// We want the downloadList to fully complete before moving on, but if there were any errors,
			// we won't try to download the disk files.
			if err == nil {
				// Download Disk File(s)
				checkFile := imageName + ".vmdk"
				common.LogTxtHandler().Info("Checking for existance of disk file: " + checkFile)
				task = "Unnumbered virtual disk file check"
				resultMsg, err = client.CheckFileAndDownload(checkFile, downloadPath, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				// Loop for virtual disk files ----------------------------->
				extString = ".vmdk"
				task = "Numbered virtual disk file check"
				resultMsg, err = client.CheckFileLoopAndDownload(imageName, downloadPath, extString, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				// Loop for disk -ctk files ----------------------------->
				checkFile = imageName + "-ctk.vmdk"
				common.LogTxtHandler().Info("Checking for existance of disk file: " + checkFile)
				task = "Unnumbered virtual ctk disk file check"
				resultMsg, err = client.CheckFileAndDownload(checkFile, downloadPath, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				extString = "-ctk.vmdk"
				task = "Numbered virtual ctk disk file check"
				resultMsg, err = client.CheckFileLoopAndDownload(imageName, downloadPath, extString, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				// Loop for VM data disk (-flat) files ----------------------------->
				checkFile = imageName + "-flat.vmdk"
				common.LogTxtHandler().Info("Checking for existance of disk file: " + checkFile)
				task = "Unnumbered virtual data disk file check"
				resultMsg, err = client.CheckFileAndDownload(checkFile, downloadPath, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				extString = "-flat.vmdk"
				task = "Numbered virtual data disk file check"
				resultMsg, err = client.CheckFileLoopAndDownload(imageName, downloadPath, extString, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}

				// Download associated vmware.log, if it exists  -------------------->
				checkFile = "vmware.log"
				common.LogTxtHandler().Info("Checking for existance of file: " + checkFile)
				task = "vmware.log file check"
				resultMsg, err = client.CheckFileAndDownload(checkFile, downloadPath, task)
				if err != nil {
					common.LogTxtHandler().Error(resultMsg)
				}
			} else {
				common.LogTxtHandler().Error("Errors encountered. The remainder of the file download process will terminate.")
				return TaskResult{Status: TaskFailed, Message: "File download failed"}
			}
			// We are ignoring any potential .scoreboard and .hlog files that may exist
			// They are not necessary for the imaging process.
		} else {
			common.LogTxtHandler().Error("Unsupported image type: " + ext)
			return TaskResult{Status: TaskUnsupportedInput, Message: "Unsupported image type"}
		}
		return TaskResult{Status: TaskSucceeded, Message: "End of download process"}
	} else {
		common.LogTxtHandler().Error("One or more required inputs have not been provided.")
		common.LogTxtHandler().Error("DOWNLOAD URI: " + downloadUri)
		common.LogTxtHandler().Error("OUTPUT DIRECTORY: " + outputDir)
		return TaskResult{Status: TaskInvalidInput, Message: "Missing required inputs"}
	}
}
