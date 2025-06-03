package Controller

import (
	"OBPkg/Config"
	"OBPkg/Database"
	"OBPkg/Middleware"
	"OBPkg/Model"
	"OBPkg/Utility"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func fileGetFullList(c *gin.Context, platform Model.PlatformType, validated *bool) []Model.File {
	var db = Database.GetDB()
	var requestUser, _ = c.Get("user")
	var returningModels, filteredModels []Model.File
	tx := db.Order("id desc")
	if platform != 0 {
		tx = tx.Where("platform = ?", platform)
	}
	tx.Find(&returningModels)
	canViewParameter := requestUser != nil && requestUser.(*Middleware.JWTUser).Privilege >= Model.Validator
	for index := range returningModels {
		fileCreateFetchURL(&returningModels[index], c, !canViewParameter)
	}
	if validated != nil {
		for _, model := range returningModels {
			var actuallyValidated = !model.NeedValidation || model.Validated

			if !actuallyValidated && len(model.RejectReason) != 0 {
				actuallyValidated = true // Don't show files that are seen by the admins
			}
			if actuallyValidated == *validated {
				filteredModels = append(filteredModels, model)
			}
		}
	} else {
		filteredModels = returningModels
	}
	return filteredModels
}

func FileHead(c *gin.Context) error {
	var filterPlatform Model.PlatformType = 0
	var filterValidated *bool = nil
	if platform, ok := c.GetQuery("platform"); ok {
		ptInt, ok := Config.CurrentConfig.Platform.DatabaseMap[platform]
		if !ok {
			return Utility.ERR_BAD_PARAMETER
		}
		filterPlatform = Model.PlatformType(ptInt)
	}
	if validated, ok := c.GetQuery("validated"); ok {
		validBool, ok := strconv.ParseBool(validated)
		if ok != nil {
			return Utility.ERR_BAD_PARAMETER
		}
		filterValidated = &validBool
	}
	var returningModels = fileGetFullList(c, filterPlatform, filterValidated)
	c.Header("Accept-Ranges", "files")
	c.Header("Content-Range",
		fmt.Sprintf("files %d-%d/%d", 0, len(returningModels)-1, len(returningModels)))
	return nil
}

func FileList(c *gin.Context) error {
	var filterPlatform Model.PlatformType = 0
	var filterValidated *bool = nil
	if platform, ok := c.GetQuery("platform"); ok {
		ptInt, ok := Config.CurrentConfig.Platform.DatabaseMap[platform]
		if !ok {
			return Utility.ERR_BAD_PARAMETER
		}
		filterPlatform = Model.PlatformType(ptInt)
	}
	if validated, ok := c.GetQuery("validated"); ok {
		validBool, ok := strconv.ParseBool(validated)
		if ok != nil {
			return Utility.ERR_BAD_PARAMETER
		}
		filterValidated = &validBool
	}
	var returningModels = fileGetFullList(c, filterPlatform, filterValidated)
	begin, end, err := Utility.ParseRange(c, len(returningModels))
	if err != nil {
		return err
	}
	c.Header("Accept-Ranges", "files")
	c.Header("Content-Range", fmt.Sprintf("files %d-%d/%d", begin, end-1, len(returningModels)))
	if len(returningModels) == 0 {
		Utility.MarshalResponse(c, 206, []Model.File{})
	} else {
		Utility.MarshalResponse(c, 206, returningModels[begin:end])
	}
	return nil
}

func FileGet(c *gin.Context) error {
	db := Database.GetDB()
	var returningModel Model.File
	var requestUser = c.MustGet("user").(*Middleware.JWTUser)
	fileID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return Utility.ERR_BAD_PARAMETER
	}
	if db.Preload("Package").First(&returningModel, uint(fileID)).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}

	var canViewParameter = requestUser.Privilege >= Model.Validator || returningModel.Package.UploaderID == requestUser.UID
	fileCreateFetchURL(&returningModel, c, !canViewParameter)
	returningModel.Package = nil

	Utility.MarshalResponse(c, 200, returningModel)
	return nil
}

func FilePost(c *gin.Context) error {
	db := Database.GetDB()
	var requestModel, originalModel, modifyingModel Model.File
	var requestUser = c.MustGet("user").(*Middleware.JWTUser)
	fileID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return Utility.ERR_BAD_PARAMETER.WithData(err.Error())
	}
	if db.Preload("Package").First(&originalModel, uint(fileID)).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}
	modifyingModel = originalModel
	if errUnMarshal := Utility.UnMarshalBody(c, &requestModel); errUnMarshal != nil {
		return Utility.ERR_BAD_PARAMETER.WithData(errUnMarshal.Error())
	}
	if errUnMarshal := Utility.UnMarshalBody(c, &modifyingModel); errUnMarshal != nil {
		return Utility.ERR_BAD_PARAMETER.WithData(errUnMarshal.Error())
	}

	fileClean(&modifyingModel)
	modifyingModel.ID = uint(fileID)
	if requestUser.Privilege < Model.Moderator {
		if originalModel.Package.UploaderID != requestUser.UID {
			return Utility.ERR_LOW_PRIV
		}
		modifyingModel.PackageID = originalModel.PackageID
		if Config.CurrentConfig.Platform.NeedValidation[modifyingModel.Platform.String()] {
			modifyingModel.Validated = false
		}
		modifyingModel.RejectReason = ""
	}
	if err := fileValidate(&modifyingModel); err != "" {
		return Utility.ERR_FORM_VALIDATE.WithData(err)
	}
	db.Save(&modifyingModel)

	// Audit Log for File Update
	wasRejected := originalModel.Validated == false && originalModel.RejectReason != ""
	isResubmissionByNonModerator := false
	if requestUser, ok := c.MustGet("user").(*Middleware.JWTUser); ok {
		logFields := Utility.FormatModelForLog(modifyingModel)
		logFields = append(logFields, Utility.DiscordEmbedField{Name: "OriginalValidated", Value: fmt.Sprintf("%t", originalModel.Validated), Inline: true})
		logFields = append(logFields, Utility.DiscordEmbedField{Name: "OriginalRejectReason", Value: originalModel.RejectReason, Inline: true})
		Utility.LogAuditEvent("File Updated", logFields, requestUser.UID, requestUser.Privilege)

		// Moderator Notification for resubmitted rejected file by non-moderator
		if requestUser.Privilege < Model.Moderator &&
			Config.CurrentConfig.Platform.NeedValidation[modifyingModel.Platform.String()] &&
			wasRejected &&
			!modifyingModel.Validated && modifyingModel.RejectReason == "" { // Implicit resubmission
			isResubmissionByNonModerator = true
			modNotificationFields := []Utility.DiscordEmbedField{
				{Name: "FileID", Value: fmt.Sprintf("%d", modifyingModel.ID), Inline: true},
				{Name: "FileName", Value: fmt.Sprintf("Version: %s, Platform: %s", modifyingModel.Version, modifyingModel.Platform.String()), Inline: false},
				{Name: "PackageID", Value: fmt.Sprintf("%d", originalModel.PackageID), Inline: true},
				{Name: "Status", Value: "Resubmitted after rejection", Inline: false},
				{Name: "UploaderID", Value: fmt.Sprintf("%d", originalModel.Package.UploaderID), Inline: true},
			}
			Utility.NotifyModerators("Rejected File Updated by User",
				fmt.Sprintf("File ID: %d (Package ID: %d) which was previously rejected, has been updated by User ID: %d and needs re-validation.",
					modifyingModel.ID, originalModel.PackageID, originalModel.Package.UploaderID),
				modNotificationFields, 0xFFD700, // Gold for attention
			)
		}
	}

	// Existing email notification logic
	if originalModel.Validated != modifyingModel.Validated && !isResubmissionByNonModerator { // Avoid double notification if already handled above
		var containingPackage Model.Package
		if !db.Preload("Uploader").First(&containingPackage, originalModel.PackageID).RecordNotFound() {
			_ = Utility.EmailSendFileUpdate(containingPackage.Uploader.Email, modifyingModel.Validated,
				modifyingModel.ID, containingPackage.ID, containingPackage.Name.Local, modifyingModel.RejectReason)
		}
	} else if !modifyingModel.Validated && len(originalModel.RejectReason) == 0 && len(modifyingModel.RejectReason) > 0 && !isResubmissionByNonModerator { // Moderator rejected
		var containingPackage Model.Package
		if !db.Preload("Uploader").First(&containingPackage, originalModel.PackageID).RecordNotFound() {
			_ = Utility.EmailSendFileUpdate(containingPackage.Uploader.Email, modifyingModel.Validated,
				modifyingModel.ID, containingPackage.ID, containingPackage.Name.Local, modifyingModel.RejectReason)
		}
	}

	return FileGet(c)
}

func FilePut(c *gin.Context) error {
	var db = Database.GetDB()
	var creatingModel, checkModel Model.File
	var parentPackageModel Model.Package
	var requestUser = c.MustGet("user").(*Middleware.JWTUser)
	if err := Utility.UnMarshalBody(c, &creatingModel); err != nil {
		return err
	}
	if db.First(&parentPackageModel, creatingModel.PackageID).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}

	fileClean(&creatingModel)
	creatingModel.ID = 0
	if err := fileValidate(&creatingModel); err != "" {
		return Utility.ERR_FORM_VALIDATE.WithData(err)
	}
	if parentPackageModel.UploaderID != c.MustGet("user").(*Middleware.JWTUser).UID &&
		requestUser.Privilege < Model.Moderator {
		return Utility.ERR_LOW_PRIV
	}
	if !db.Where(&Model.File{
		PackageID: creatingModel.PackageID,
		Platform:  creatingModel.Platform,
		Version:   creatingModel.Version,
	}).Find(&checkModel).RecordNotFound() {
		return Utility.ERR_PLAT_VER_TAKEN
	}
	db.Create(&creatingModel)

	// Audit Log for File Creation
	if requestUser, ok := c.MustGet("user").(*Middleware.JWTUser); ok {
		logFields := Utility.FormatModelForLog(creatingModel)
		logFields = append(logFields, Utility.DiscordEmbedField{Name: "ParentPackageID", Value: fmt.Sprintf("%d", parentPackageModel.ID), Inline: true})
		logFields = append(logFields, Utility.DiscordEmbedField{Name: "ParentPackageName", Value: parentPackageModel.Name.Local, Inline: true})
		Utility.LogAuditEvent("File Created", logFields, requestUser.UID, requestUser.Privilege)

		// Moderator Notification for New File
		modNotificationFields := []Utility.DiscordEmbedField{
			{Name: "FileID", Value: fmt.Sprintf("%d", creatingModel.ID), Inline: true},
			{Name: "FileName", Value: fmt.Sprintf("Version: %s, Platform: %s", creatingModel.Version, creatingModel.Platform.String()), Inline: false},
			{Name: "PackageID", Value: fmt.Sprintf("%d", parentPackageModel.ID), Inline: true},
			{Name: "PackageName", Value: parentPackageModel.Name.Local, Inline: true},
			{Name: "UploaderID", Value: fmt.Sprintf("%d", parentPackageModel.UploaderID), Inline: true},
		}
		if Config.CurrentConfig.Platform.NeedValidation[creatingModel.Platform.String()] {
			Utility.NotifyModerators("New File Needs Validation",
				fmt.Sprintf("A new file (ID: %d) has been uploaded by User ID: %d for package '%s' (ID: %d) and requires validation.",
					creatingModel.ID, parentPackageModel.UploaderID, parentPackageModel.Name.Local, parentPackageModel.ID),
				modNotificationFields, 0x00FF00, // Green
			)
		} else {
			Utility.NotifyModerators("New File Uploaded",
				fmt.Sprintf("A new file (ID: %d) has been uploaded by User ID: %d for package '%s' (ID: %d). This platform does not require validation.",
					creatingModel.ID, parentPackageModel.UploaderID, parentPackageModel.Name.Local, parentPackageModel.ID),
				modNotificationFields, 0x1E90FF, // DodgerBlue
			)
		}
	}

	// See PackagePut
	//db.First(&creatingModel, creatingModel.ID)
	Utility.MarshalResponse(c, 201, creatingModel)
	return nil
}

func FileDelete(c *gin.Context) error {
	var db = Database.GetDB()
	var removingModel Model.File
	var requestUser = c.MustGet("user").(*Middleware.JWTUser)
	fileID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return Utility.ERR_BAD_PARAMETER
	}

	if db.Preload("Package").First(&removingModel, uint(fileID)).RecordNotFound() {
		return Utility.ERR_DATA_NOT_FOUND
	}
	if requestUser.Privilege < Model.Moderator && removingModel.Package.UploaderID != requestUser.UID {
		return Utility.ERR_LOW_PRIV
	}

	// Log file deletion - log details of removingModel *before* deletion
	if requestUser, ok := c.MustGet("user").(*Middleware.JWTUser); ok {
		logFields := Utility.FormatModelForLog(removingModel)
		// Add parent package info for context
		if removingModel.Package != nil { // removingModel.Package should be preloaded
			logFields = append(logFields, Utility.DiscordEmbedField{Name: "ParentPackageID", Value: fmt.Sprintf("%d", removingModel.PackageID), Inline: true})
			logFields = append(logFields, Utility.DiscordEmbedField{Name: "ParentPackageName", Value: removingModel.Package.Name.Local, Inline: true})
		} else {
			logFields = append(logFields, Utility.DiscordEmbedField{Name: "ParentPackageID", Value: fmt.Sprintf("%d", removingModel.PackageID), Inline: true})
		}
		Utility.LogAuditEvent("File Deleted", logFields, requestUser.UID, requestUser.Privilege)
	}

	db.Delete(&removingModel)

	return Utility.SUCCESS_NO_BODY
}

func fileClean(newFileModel *Model.File) {
	newFileModel.Package = nil
	newFileModel.FetchURL = ""
}

func fileValidate(newFileModel *Model.File) string {
	if newFileModel.Platform.String() == "" {
		return "Platform"
	}
	if newFileModel.Service.String() == "" {
		return "Service"
	}
	var versionParts = strings.Split(newFileModel.Version, ".")
	if len(versionParts) < 2 || len(versionParts) > 4 {
		return "Version:Part"
	}
	for _, v := range versionParts {
		if v != strings.TrimSpace(v) {
			return "Version:Trim"
		}
		if _, err := strconv.Atoi(v); err != nil {
			return "Version:NAN"
		}
	}
	var sizeParts = strings.Split(newFileModel.Size, " ")
	if len(sizeParts) != 2 {
		return "Size:Part"
	}
	if _, err := strconv.ParseFloat(sizeParts[0], 64); err != nil {
		return "Size:NAN"
	}
	switch sizeParts[1] {
	case "B", "KB", "MB", "GB", "TB":
		break
	default:
		return "Size:Unit"
	}
	return ""
}

func fileCreateFetchURL(f *Model.File, c *gin.Context, hideParameter bool) {
	var urlTemplate = Config.CurrentConfig.FileService.URLMap[f.Service.String()]
	urlTemplate = strings.Replace(urlTemplate, "{FILE_ID}", strconv.Itoa(int(f.ID)), -1)
	urlTemplate = strings.Replace(urlTemplate, "{URL_PARAM}", f.URLParam, -1)
	urlTemplate = strings.Replace(urlTemplate, "{AUTH_PARAM}", f.AuthParam, -1)
	urlTemplate = strings.Replace(urlTemplate, "{EMAIL_DOT}", strings.Replace(f.AuthParam, "@", ".", -1), -1)
	f.FetchURL = urlTemplate
	if hideParameter {
		f.Service = 0
		f.URLParam = ""
		f.AuthParam = ""
	}
}
