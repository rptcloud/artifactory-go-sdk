# artifactory-go-sdk

## Summary
This SDK is a collection of Golang functions used to interact with JFrog Artifactory. While the functions can be called independently, the intent is to use them with a custom Packer plugin integration.

## Pre-Requisites
To run functions from this module, the following pre-requisites must be met:

1. An instance of Artifactory up and running, configured, and setup with at least a Pro license (which allows making REST API calls against it)

2. An account (such as a service account) on the Artifactory instance that can read and write to target repos, and that can read/write/delete artifacts from those target repos

3. An Identity Token created off the Artifactory account that will be running the functions/plugin

4. Go is installed on the system where the functions/plugin will be run: https://go.dev/doc/install

5. Ensure the Go binary is available on `PATH`. This module uses Go modules; `GOPATH` configuration is not required.

6. Supply the Artifactory server and identity token to the client or task API. Legacy package-level functions still read `ServerApi`, `Token`, and `OutputDir` from `util`; logging configuration remains global.

Every Artifactory API call requires passing the bearer token, and several require the Artifactory API server. Therefore, these MUST be set.

The SDK does not load `.env` files itself. If you use one, load its values into the process environment before calling the SDK. The output directory is optional for downloads; without it, artifacts are written to the user's home directory.

    * `ARTIFACTORY_TOKEN`     - Artifactory Identity Token --> Ex:  ARTIFACTORY_TOKEN=1234567890abcdefghijklmnopqrstuv
    * `ARTIFACTORY_SERVER`    - Artifactory Server         --> Ex:  ARTIFACTORY_SERVER=https://server.com:8081/artifactory/api
    * `OUTPUTDIR` - Output directory for downloading artifacts --> Ex: OUTPUTDIR=H:\output-dir\path\ or /output-dir/path/
    * `LOGGING`   - Logging level (INFO, WARN, ERROR, DEBUG); defaults to 'INFO' --> Ex: LOGGING=DEBUG

For concurrent or independently configured calls, create an `operations.Client` or `search.Client` with the server, token, and optional output directory. Package-level operation/search functions remain available for compatibility and use the legacy `util` globals. Logging level configuration remains global.

## Housekeeping
- It's important to note that Artifactory property key/values, artifact URIs, download URIs, Artifactory paths (/repo/folder/...), and file names are CASE SENSITIVE. There are a few exceptions, however, it's best to assume case sensitivity for successful outcomes. This is a behavior of the Artifactory API and not something we can control. 

## About
This SDK is broken into several packages: `common`, `operations`, `search`, `tasks`, and `util` based on the underlying behavior of the functions. Some functions are specifically related to certain behaviors so they have been grouped together into packages as described below. 

What is returned from these functions (or what they can perform against artifacts) is entirely dependent on the permissions of the account running the functions. If the account can only see a single repo but 1,000 repos exist, then running the `ListRepos()` function is only going to return a single repo.

### Common
These functions perform small, generalized supporting tasks for the other behavior-specific modules. These functions can be found under the `common.go` file.

### Operations
These functions are related operational-type behaviors. 

**properties** - Functions related to operational actions involving properties can be found under the `properties.go` file. This would be functions such as GETTING specific property values of an artifact, GETTING all properties/values of a given artifact, FILTERING artifacts by properties/values, SETTING property values, and DELETING property values.

**general** - Functions related to more general operational actions can be found under the `general.go` file. This would be functions such as LISTING all repos, GETTING all child objects of an item, GETTING the path to an artifact, GETTING the download URI, GETTING the created date of an artifact, RETRIEVING (downloading) an artifact, UPLOADING a new artifact, and DELETING an artifact from Artifactory. 

### Search
These functions are related specifically to searching for one or many artifacts. There's multiple ways to do this and how that's done is dependent on the information provided. These functions can be found under the `search.go` file. Functions such as GETTING a list of artifacts by a certain property(ies), GETTING a list of artifacts by name, and FILTERING a list of artifacts by file type would be found here.

### Tasks
These functions group lower-level SDK calls into larger operations for the Packer plugin. Production task functions pass server, token, and output directory values through client-scoped APIs rather than storing them in package globals.

These larger tasks also group the targeted functions of a desired behavior into a single operation and keep the plugin code to a minimum and simplify performing that desired behavior. For example, finding an image/artifact and returning it's name, created date, and download URI involves six (6) different function calls and passing in specific information. Using the `GetImageDetails()` function is just a single call which handles those underlying function calls 'behind the scenes'.

### Utils
The `util` package retains configuration globals for compatibility with package-level legacy functions. New code should prefer `operations.NewClient` or `search.NewClient` and pass configuration explicitly.

### Archive
Archive also exists as a package, but it's really just a place to hold potentially useful functions that were created but have no immediate use. Artifacts are split into archive files that match their associated behaviors.

The `archive-search.go` file contains functions that are more specific to artifacts that make use of Layouts, which may/may not be the case and would result in different behaviors or errors if used against artifacts that did not use Layouts. Therefore, more generalized operations and search capabilities were favored instead.

The `archive-general.go` file contains functions related to finding a specific artifact and then returning it's file path through recursive searches. Instead, finding the artifact by name, then filtering by file type, and optionally filtering by one or more specific properties/values was easier and more accurate. Therefore, the path-related functions were archived. 

The `archive-tasks.go` file contains functions related more involved tasks that were intended to be used with the Artifactory plugin.

## Function Reference
A reference outline of each function's behavior and any special notes can be found in the corresponding documents below.

- [Common](https://github.com/raynaluzier/artifactory-go-sdk/blob/main/docs/common.md)

- [Operations/General](https://github.com/raynaluzier/artifactory-go-sdk/blob/main/docs/ops-general.md)

- [Operations/Properties](https://github.com/raynaluzier/artifactory-go-sdk/blob/main/docs/ops-properties.md)

- [Search](https://github.com/raynaluzier/artifactory-go-sdk/blob/main/docs/search.md)

- [Tasks](https://github.com/raynaluzier/artifactory-go-sdk/blob/main/docs/tasks.md)
