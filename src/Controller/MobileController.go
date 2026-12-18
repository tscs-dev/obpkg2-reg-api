package Controller

import (
	"OBPkg/Config"
	"OBPkg/Database"
	"OBPkg/Model"
	"OBPkg/Utility"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const mobileProtocolVersion = "2.1"

// MobileCatalog handles GET /v2/mobile/catalog
func MobileCatalog(c *gin.Context) error {
	db := Database.GetDB()
	platformIDs := parsePlatformIDs(c)

	clientRules := buildClientRuleDTOs()

	emptyResponse := Model.CatalogResponse{
		ProtocolVersion: mobileProtocolVersion,
		ClientRules:     clientRules,
		Uploaders:       []Model.CatalogUploader{},
		Packages:        []Model.CatalogPackage{},
	}

	if len(platformIDs) == 0 {
		return respondCatalogJSON(c, emptyResponse)
	}

	// Q1: files for target platforms (preview users also see pending-validation files)
	var files []Model.File
	if Config.CanPreviewPending(c.GetHeader("X-BCS-UUID")) {
		db.Where("platform IN (?) AND (validated = ? OR (validated = ? AND reject_reason = ?))",
			platformIDs, true, false, "").Find(&files)
	} else {
		db.Where("platform IN (?) AND validated = ?", platformIDs, true).Find(&files)
	}

	if len(files) == 0 {
		return respondCatalogJSON(c, emptyResponse)
	}

	// Group by (PackageID, Platform), keep latest version per group
	type fileKey struct {
		PackageID uint
		Platform  Model.PlatformType
	}
	latestByKey := make(map[fileKey]*Model.File)
	for i := range files {
		f := &files[i]
		key := fileKey{f.PackageID, f.Platform}
		if existing, ok := latestByKey[key]; !ok || Utility.CompareVersions(f.Version, existing.Version) > 0 {
			latestByKey[key] = f
		}
	}

	// Build per-package latest files map
	pkgLatest := make(map[uint]map[string]Model.LatestFileInfo)
	packageIDSet := make(map[uint]bool)
	for key, f := range latestByKey {
		packageIDSet[key.PackageID] = true
		if pkgLatest[key.PackageID] == nil {
			pkgLatest[key.PackageID] = make(map[string]Model.LatestFileInfo)
		}
		pkgLatest[key.PackageID][f.Platform.String()] = Model.LatestFileInfo{
			Version: f.Version,
			Size:    f.Size,
		}
	}

	packageIDs := mapKeys(packageIDSet)

	// Q2: packages (soft-delete auto-filtered by gorm)
	var packages []Model.Package
	db.Where("id IN (?)", packageIDs).Order("updated_at desc").Find(&packages)

	// Collect uploader IDs
	uploaderIDSet := make(map[uint]bool)
	for i := range packages {
		uploaderIDSet[packages[i].UploaderID] = true
	}
	uploaderIDs := mapKeys(uploaderIDSet)

	// Q3: uploaders (ordered for deterministic ETag)
	var uploaders []Model.Uploader
	if len(uploaderIDs) > 0 {
		db.Where("id IN (?)", uploaderIDs).Order("id").Find(&uploaders)
	}

	uploaderMap := make(map[uint]*Model.Uploader, len(uploaders))
	for i := range uploaders {
		uploaderMap[uploaders[i].ID] = &uploaders[i]
	}

	// Assemble uploader DTOs
	catalogUploaders := make([]Model.CatalogUploader, 0, len(uploaders))
	for _, u := range uploaders {
		catalogUploaders = append(catalogUploaders, Model.CatalogUploader{
			Email:    u.Email,
			NameLo:   u.Name.Local,
			NameEn:   u.Name.English,
			NameSa:   u.Name.Tag,
			Homepage: u.Homepage,
		})
	}

	// Assemble package DTOs
	catalogPackages := make([]Model.CatalogPackage, 0, len(packages))
	for _, pkg := range packages {
		cp := Model.CatalogPackage{
			Identifier:  pkg.Identifier,
			NameLo:      pkg.Name.Local,
			NameEn:      pkg.Name.English,
			NameSa:      pkg.Name.Tag,
			Thumbnail:   pkg.Thumbnail,
			ThumbnailLq: pkg.ThumbnailLQ,
			Timestamp:   pkg.UpdatedAt.Unix(),
			LatestFiles: pkgLatest[pkg.ID],
		}
		if cp.LatestFiles == nil {
			cp.LatestFiles = make(map[string]Model.LatestFileInfo)
		}
		if u, ok := uploaderMap[pkg.UploaderID]; ok {
			cp.Uploader = u.Email
		}
		if pkg.Author != nil {
			cp.OriginLo = pkg.Author.Name.Local
			cp.OriginEn = pkg.Author.Name.English
			cp.OriginSa = pkg.Author.Name.Tag
		}
		catalogPackages = append(catalogPackages, cp)
	}

	return respondCatalogJSON(c, Model.CatalogResponse{
		ProtocolVersion: mobileProtocolVersion,
		ClientRules:     clientRules,
		Uploaders:       catalogUploaders,
		Packages:        catalogPackages,
	})
}

// MobilePackageDetail handles GET /v2/mobile/packages/:identifier
func MobilePackageDetail(c *gin.Context) error {
	db := Database.GetDB()
	identifier := c.Param("identifier")
	platformIDs := parsePlatformIDs(c)

	var pkg Model.Package
	if db.Where("identifier = ?", identifier).First(&pkg).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}

	var files []Model.File
	if len(platformIDs) > 0 {
		if Config.CanPreviewPending(c.GetHeader("X-BCS-UUID")) {
			db.Where("package_id = ? AND platform IN (?) AND (validated = ? OR (validated = ? AND reject_reason = ?))",
				pkg.ID, platformIDs, true, false, "").Find(&files)
		} else {
			db.Where("package_id = ? AND validated = ? AND platform IN (?)",
				pkg.ID, true, platformIDs).Find(&files)
		}
	}

	fileDetails := make([]Model.FileDetail, 0, len(files))
	for i := range files {
		f := &files[i]
		fd := Model.FileDetail{
			Platform: f.Platform.String(),
			Version:  f.Version,
			Size:     f.Size,
		}
		if f.URLParam == "/" {
			fd.NoFile = true
			// TODO remove this hardcode string
			pkg.Homepage = "https://storage.zbx1425.cn/dl-dispatch/withdrawn.html"
		} else {
			fd.FileUrl = mobileComputeFetchURL(f)
		}
		fileDetails = append(fileDetails, fd)
	}

	resp := Model.PackageDetailResponse{
		Identifier: pkg.Identifier,
		Homepage:   pkg.Homepage,
		AutoOpen:   pkg.ForcePopup,
		Files:      fileDetails,
	}
	if pkg.Author != nil && pkg.Author.Email != "" {
		resp.OriginEmail = pkg.Author.Email
	}
	if pkg.Author != nil && pkg.Author.Homepage != "" {
		resp.OriginHomepage = pkg.Author.Homepage
	}
	c.JSON(200, resp)
	return nil
}

// MobileDescription handles GET /v2/mobile/description
func MobileDescription(c *gin.Context) error {
	lang := resolveLanguage(c)

	if identifier := c.Query("pack"); identifier != "" {
		return mobileDescriptionPack(c, identifier, lang)
	}
	if email := c.Query("uploader"); email != "" {
		return mobileDescriptionUploader(c, email)
	}
	return Utility.ERR_BAD_PARAMETER
}

func mobileDescriptionPack(c *gin.Context, identifier, lang string) error {
	db := Database.GetDB()

	var pkg Model.Package
	if db.Where("identifier = ?", identifier).First(&pkg).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}

	var html strings.Builder

	// Notice template (includes <html><head> with CSS/JS)
	html.WriteString(Utility.DescTplCache.LoadTemplate("notice", lang))

	// Hmmsim Legacy import notice (if the package has validated HL files)
	hlPlatformID, hlConfigured := Config.CurrentConfig.Platform.DatabaseMap["hmmsimlegacy"]
	if hlConfigured {
		var hlCount int
		db.Model(&Model.File{}).Where("package_id = ? AND platform = ? AND validated = ?",
			pkg.ID, hlPlatformID, true).Count(&hlCount)
		if hlCount > 0 {
			html.WriteString(Utility.DescTplCache.LoadTemplate("notice_hmmsimlegacy", lang))
		}
	}

	// Repost notice (if the package has an original author with a name)
	if pkg.Author != nil && (pkg.Author.Name.Local != "" || pkg.Author.Name.English != "") {
		authorName := pkg.Author.Name.Local
		if authorName == "" {
			authorName = pkg.Author.Name.English
		}
		repost := Utility.DescTplCache.LoadTemplate("repost", lang)
		repost = strings.ReplaceAll(repost, "{{author}}", authorName)
		html.WriteString(repost)
	}

	// DB description + closing tags
	html.WriteString(pkg.Description)
	html.WriteString("\n</body></html>")

	c.Data(200, "text/html; charset=utf-8", []byte(html.String()))
	return nil
}

func mobileDescriptionUploader(c *gin.Context, email string) error {
	db := Database.GetDB()

	var uploader Model.Uploader
	if db.Where("email = ?", email).First(&uploader).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}

	c.Data(200, "text/html; charset=utf-8", []byte(uploader.Description))
	return nil
}

// --- helpers ---

func respondCatalogJSON(c *gin.Context, response Model.CatalogResponse) error {
	jsonBytes, err := json.Marshal(response)
	if err != nil {
		return Utility.UnknownError(err.Error())
	}

	hash := sha256.Sum256(jsonBytes)
	etag := fmt.Sprintf(`"%x"`, hash[:8])

	if match := c.GetHeader("If-None-Match"); match == etag {
		c.Header("ETag", etag)
		c.Status(304)
		return nil
	}

	c.Header("ETag", etag)
	c.Data(200, "application/json; charset=utf-8", jsonBytes)
	return nil
}

func parsePlatformIDs(c *gin.Context) []int {
	var names []string
	if q := c.Query("platforms"); q != "" {
		names = strings.Split(q, ",")
	} else {
		names = Config.CurrentConfig.MobilePlatforms
	}
	var ids []int
	for _, name := range names {
		name = strings.TrimSpace(name)
		if id, ok := Config.CurrentConfig.Platform.DatabaseMap[name]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func resolveLanguage(c *gin.Context) string {
	if lang := c.Query("lang"); lang != "" {
		return lang
	}
	if lang := c.GetHeader("X-BCS-LANG"); lang != "" {
		return lang
	}
	if al := c.GetHeader("Accept-Language"); al != "" {
		lang := al
		if idx := strings.Index(lang, ","); idx > 0 {
			lang = lang[:idx]
		}
		if idx := strings.Index(lang, ";"); idx > 0 {
			lang = lang[:idx]
		}
		return strings.TrimSpace(lang)
	}
	return "en"
}

func mobileComputeFetchURL(f *Model.File) string {
	tpl := Config.CurrentConfig.FileService.URLMap[f.Service.String()]
	tpl = strings.Replace(tpl, "{FILE_ID}", strconv.Itoa(int(f.ID)), -1)
	tpl = strings.Replace(tpl, "{URL_PARAM}", f.URLParam, -1)
	tpl = strings.Replace(tpl, "{AUTH_PARAM}", f.AuthParam, -1)
	tpl = strings.Replace(tpl, "{EMAIL_DOT}", strings.Replace(f.AuthParam, "@", ".", -1), -1)
	return tpl
}

func buildClientRuleDTOs() []Model.ClientRuleDTO {
	rules := Config.GetDevSpec()
	var dtos []Model.ClientRuleDTO
	for _, r := range rules {
		if r.Throttle == 0 && r.Notice == "" {
			continue
		}
		dtos = append(dtos, Model.ClientRuleDTO{
			UUIDs:    r.UUIDs,
			Throttle: r.Throttle,
			Notice:   r.Notice,
		})
	}
	return dtos
}

func mapKeys(set map[uint]bool) []uint {
	keys := make([]uint, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	return keys
}
