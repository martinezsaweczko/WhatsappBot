package model

type VersionInfo struct {
	Version   string `json:"version"`
	BuildTime string `json:"buildTime"`
	AppName   string `json:"appName"`
}

type HTTPError struct {
	Message string `json:"message"`
}
