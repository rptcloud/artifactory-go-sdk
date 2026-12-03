package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/raynaluzier/artifactory-go-sdk/common"
	"github.com/raynaluzier/artifactory-go-sdk/util"
)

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

func GetArtifactsByProps(listKvProps []string) ([]string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).GetArtifactsByProps(listKvProps)
}

func (c *Client) GetArtifactsByProps(listKvProps []string) ([]string, error) {
	// Takes in list of property key/values strings (ex: 'release=latest-stable', 'testing=passed')
	var strKvProps string
	listArtifUris := []string{}
	bearer := common.SetBearer(c.token)
	requestPath := c.serverAPI + "/search/prop?"
	var request *http.Request
	var err error

	common.LogTxtHandler().Info(">>> Getting Artifacts by Property Names/Values...")

	if len(listKvProps) != 0 {
		if len(listKvProps) > 1 {
			// If there's more than one prop name/value supplied, adds the required '&' separater between them
			strKvProps = strings.Join(listKvProps, "&")
			request, err = http.NewRequest("GET", requestPath+strKvProps, nil)
			common.LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + requestPath + strKvProps)

		} else {
			request, err = http.NewRequest("GET", requestPath+listKvProps[0], nil)
			common.LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + requestPath + listKvProps[0])
		}

		if err != nil {
			return nil, err
		}
		request.Header.Add("Authorization", bearer)

		response, err := c.httpClient.Do(request)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error on API response from 'GET' " + requestPath + " - " + strErr)
			return nil, err

		} else {
			defer response.Body.Close()
			if err := common.CheckResponseStatus(response); err != nil {
				return nil, err
			}
			body, err := io.ReadAll(response.Body)
			common.LogTxtHandler().Debug("REQUEST RESPONSE: " + string(body))

			// JSON return is results with an array of one or more URI strings
			type resultsJson struct {
				Results []struct {
					Uri string `json:"uri"`
				} `json:"results"`
			}

			// Unmarshal the JSON return
			var jsonData *resultsJson
			err = json.Unmarshal(body, &jsonData)
			if err != nil {
				strErr := fmt.Sprintf("%v\n", err)
				common.LogTxtHandler().Error("Could not unmarshal response - " + strErr)
			}

			// As long as the results are not empty, parse thru the results and append the URI for each
			// matching artifact to a list of strings
			if jsonData != nil && len(jsonData.Results) != 0 {
				for idx, r := range jsonData.Results {
					r = jsonData.Results[idx]
					listArtifUris = append(listArtifUris, r.Uri)
					common.LogTxtHandler().Info("FOUND ARTIFACT: " + r.Uri)
				}
				return listArtifUris, nil
			} else {
				err := errors.New("No artifacts returned.")
				common.LogTxtHandler().Warn("No artifacts returned.")
				return nil, err
			}
		}
	} else {
		// If no properties were supplied, we'll throw an error
		err := errors.New("Unable to search by Property without at least one Property Name and, optionally, Value")
		common.LogTxtHandler().Error("Supplied Property Name(s)/Value(s): " + strKvProps)
		common.LogTxtHandler().Error("Unable to search by Property without at least one Property Name and, optionally, Value")
		return nil, err
	}

	if err != nil {
		strErr := fmt.Sprintf("%v\n", err)
		common.LogTxtHandler().Error("Unable to parse URL - " + strErr)
		return nil, err
	}
	return listArtifUris, nil
}

func GetArtifactsByName(artifName string) ([]string, error) {
	return NewClient(ClientConfig{ServerAPI: util.ServerApi, Token: util.Token}).GetArtifactsByName(artifName)
}

func (c *Client) GetArtifactsByName(artifName string) ([]string, error) {
	// Searches for artifacts by artifact name (can be partial)
	listArtifUris := []string{}
	bearer := common.SetBearer(c.token)
	requestPath := c.serverAPI + "/search/artifact?name=" + artifName

	common.LogTxtHandler().Info(">>> Getting Artifacts by Name...")

	if artifName != "" {
		common.LogTxtHandler().Debug("REQUEST: Sending 'GET' request to: " + requestPath)
		request, err := http.NewRequest("GET", requestPath, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Add("Authorization", bearer)

		response, err := c.httpClient.Do(request)
		if err != nil {
			strErr := fmt.Sprintf("%v\n", err)
			common.LogTxtHandler().Error("Error on response. " + strErr)
			return nil, err

		} else {
			defer response.Body.Close()
			if err := common.CheckResponseStatus(response); err != nil {
				return nil, err
			}
			body, err := io.ReadAll(response.Body)
			common.LogTxtHandler().Debug("REQUEST RESPONSE: " + string(body))

			// JSON return is results with an array of one or more URI strings
			type resultsJson struct {
				Results []struct {
					Uri string `json:"uri"`
				} `json:"results"`
			}

			// Unmarshal the JSON return
			var jsonData *resultsJson
			err = json.Unmarshal(body, &jsonData)
			if err != nil {
				strErr := fmt.Sprintf("%v\n", err)
				common.LogTxtHandler().Error("Could not unmarshal response - " + strErr)
			}

			// As long as the results are not empty, parse thru the results and append the URI for each
			// matching artifact to a list of strings
			if jsonData != nil && len(jsonData.Results) != 0 {
				for idx, r := range jsonData.Results {
					r = jsonData.Results[idx]
					listArtifUris = append(listArtifUris, r.Uri)
					common.LogTxtHandler().Info("FOUND ARTIFACT: " + r.Uri)
				}
				return listArtifUris, nil
			} else {
				err := errors.New("No results returned")
				common.LogTxtHandler().Warn("No results returned")
				return nil, err
			}
		}
	} else {
		// If at least a partial artifact name isn't supplied, we'll throw an error
		err := errors.New("Unable to search for Artifact without at least a partial Artifact name.")
		common.LogTxtHandler().Error("Supplied Artifact name is: " + artifName)
		common.LogTxtHandler().Error("Unable to search for Artifact without at least a partial Artifact name.")
		return nil, err
	}
}

func FilterListByFileType(ext string, listArtifacts []string) ([]string, error) {
	// Filters list of artifact URIs by file type
	// If no extension is provided, the default filter will be VMware Templates (.vmtx)
	var filteredList []string

	common.LogTxtHandler().Info(">>> Filtering Artifact URIs by File Extension...")
	common.LogTxtHandler().Info(">>>---> " + ext)

	if ext == "" {
		common.LogTxtHandler().Warn("*** No file type was specified. Using DEFAULT file type of '.vmtx' (VM Template).")
		common.LogTxtHandler().Warn("*** To change this, include a desired file type.")
		ext = ".vmtx"
	}

	if len(listArtifacts) != 0 {
		if strings.Contains(ext, ".") { // If the file extension already contains '.', don't do anything
		} else {
			ext = "." + ext // Otherwise, add leading '.'
		}

		for _, item := range listArtifacts {
			if path.Ext(item) == ext {
				filteredList = append(filteredList, item)
				common.LogTxtHandler().Debug("FOUND MATCHING ARTIFACT WITH EXTENSTION " + ext + ": " + item)
			}
		}
	} else {
		err := errors.New("List of artifacts cannot be empty.")
		common.LogTxtHandler().Error("List of artifacts cannot be empty.")
		return nil, err
	}
	return filteredList, nil
}
