package Middleware

import (
	"OBPkg/Database"
	"OBPkg/Model"
	"OBPkg/Utility"

	"github.com/gin-gonic/gin"
)

func BanCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.Next()
			return
		}
		jwtUser := user.(*JWTUser)
		db := Database.GetDB()
		var uploader Model.Uploader
		if db.Select("privilege").First(&uploader, jwtUser.UID).RecordNotFound() {
			Utility.ERR_DATA_NOT_FOUND.PrintResponse(c)
			c.Abort()
			return
		}
		if uploader.Privilege < 0 {
			Utility.ERR_BANNED.PrintResponse(c)
			c.Abort()
			return
		}
		c.Next()
	}
}
