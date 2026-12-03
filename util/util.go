package util

// Global Variables
// Deprecated: use operations.Client configuration for Artifactory requests.
var Token string
// Deprecated: use operations.Client configuration for Artifactory requests.
var ServerApi string
// Logging remains process-global; configure it before starting concurrent operations.
var Logging string
// Deprecated: use operations.Client configuration for artifact downloads.
var OutputDir string

func init() {}