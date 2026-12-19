package Model

// --- Catalog response (GET /v2/mobile/catalog) ---

type CatalogResponse struct {
	ProtocolVersion string            `json:"protocolVersion"`
	ClientRules     []ClientRuleDTO   `json:"clientRules,omitempty"`
	Uploaders       []CatalogUploader `json:"uploaders"`
	Packages        []CatalogPackage  `json:"packages"`
}

type ClientRuleDTO struct {
	UUIDs    []string `json:"uuids"`
	Throttle int      `json:"throttle,omitempty"`
	Notice   string   `json:"notice,omitempty"`
}

type CatalogUploader struct {
	Email    string `json:"email"`
	NameLo   string `json:"nameLo"`
	NameEn   string `json:"nameEn,omitempty"`
	NameSa   string `json:"nameSa,omitempty"`
	Homepage string `json:"homepage,omitempty"`
}

type CatalogPackage struct {
	Identifier  string                    `json:"identifier"`
	Uploader    string                    `json:"uploader"`
	NameLo      string                    `json:"nameLo"`
	NameEn      string                    `json:"nameEn,omitempty"`
	NameSa      string                    `json:"nameSa,omitempty"`
	OriginLo    string                    `json:"originLo,omitempty"`
	OriginEn    string                    `json:"originEn,omitempty"`
	OriginSa    string                    `json:"originSa,omitempty"`
	Thumbnail   string                    `json:"thumbnail,omitempty"`
	ThumbnailLq string                    `json:"thumbnailLq,omitempty"`
	Timestamp   int64                     `json:"timestamp"`
	LatestFiles map[string]LatestFileInfo `json:"latestFiles"`
}

type LatestFileInfo struct {
	Version string `json:"version"`
	Size    string `json:"size"`
}

// --- Package detail response (GET /v2/mobile/packages/:identifier) ---

type PackageDetailResponse struct {
	Identifier          string       `json:"identifier"`
	Homepage            string       `json:"homepage,omitempty"`
	AutoOpen            bool         `json:"autoOpen,omitempty"`
	DisallowSwitchTrain bool         `json:"disallowSwitchTrain,omitempty"`
	OriginEmail         string       `json:"originEmail,omitempty"`
	OriginHomepage      string       `json:"originHomepage,omitempty"`
	Description         string       `json:"description"`
	Files               []FileDetail `json:"files"`
}

// --- Uploader detail response (GET /v2/mobile/uploaders/:email) ---

type UploaderDetailResponse struct {
	Description string `json:"description"`
}

type FileDetail struct {
	Platform       string `json:"platform"`
	Version        string `json:"version"`
	Size           string `json:"size"`
	FileUrl        string `json:"fileUrl,omitempty"`
	SourceChoose   *bool  `json:"sourceChoose,omitempty"`
	NoFile         bool   `json:"noFile,omitempty"`
	GuidedDownload bool   `json:"guidedDownload,omitempty"`
	ForceView      bool   `json:"forceView,omitempty"`
	Referer        string `json:"referer,omitempty"`
}
