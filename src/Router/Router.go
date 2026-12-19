package Router

import (
	"OBPkg/Controller"
	"OBPkg/Middleware"
	"OBPkg/Utility"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func NoRouteHandler(c *gin.Context) {
	Utility.ERR_NOT_FOUND_URL.PrintResponse(c)
}

func NoMethodHandler(c *gin.Context) {
	Utility.ERR_NOT_ALLOWED.PrintResponse(c)
}

func SetRoutes(router *gin.Engine) {
	var authMiddleware = Middleware.GetAuthMiddleware().MiddlewareFunc()
	var banCheck = Middleware.BanCheckMiddleware()
	var optionalMiddleware = func(c *gin.Context) {
		if header := c.Request.Header.Get("Authorization"); header != "" {
			authMiddleware(c)
		}
	}
	router.NoRoute(NoRouteHandler)
	router.NoMethod(NoMethodHandler)

	// --- v1: existing management API (with request logging) ---
	v1 := router.Group("/v1")
	v1.Use(gin.Logger())
	{
		v1.POST("/auth/login", Middleware.GetAuthMiddleware().LoginHandler)
		v1.GET("/auth/refresh_token", Middleware.GetAuthMiddleware().RefreshHandler)
		v1.POST("/auth/register", Utility.Wrapper(Controller.AuthRegister))
		v1.POST("/auth/check_token", Utility.Wrapper(Controller.AuthCheckToken))
		v1.POST("/auth/activate", Utility.Wrapper(Controller.AuthActivate))
		v1.GET("/auth/activate/:token", Utility.Wrapper(Controller.AuthEmailAffair))
		v1.POST("/auth/change_password", authMiddleware, banCheck, Utility.Wrapper(Controller.AuthChangePassword))

		v1.HEAD("/packages", Utility.Wrapper(Controller.PackageHead))
		v1.GET("/packages", Utility.Wrapper(Controller.PackageList))
		v1.GET("/packages/:id", optionalMiddleware, Utility.Wrapper(Controller.PackageGet))
		v1.PUT("/packages", authMiddleware, banCheck, Utility.Wrapper(Controller.PackagePut))
		v1.POST("/packages/:id", authMiddleware, banCheck, Utility.Wrapper(Controller.PackagePost))
		v1.DELETE("/packages/:id", authMiddleware, banCheck, Utility.Wrapper(Controller.PackageDelete))

		v1.HEAD("/files", Utility.Wrapper(Controller.FileHead))
		v1.GET("/files", optionalMiddleware, Utility.Wrapper(Controller.FileList))
		v1.GET("/files/:id", authMiddleware, Utility.Wrapper(Controller.FileGet))
		v1.PUT("/files", authMiddleware, banCheck, Utility.Wrapper(Controller.FilePut))
		v1.POST("/files/:id", authMiddleware, banCheck, Utility.Wrapper(Controller.FilePost))
		v1.DELETE("/files/:id", authMiddleware, banCheck, Utility.Wrapper(Controller.FileDelete))

		v1.GET("/uploaders/:id", Utility.Wrapper(Controller.UploaderGet))
		v1.POST("/uploaders/:id", authMiddleware, banCheck, Utility.Wrapper(Controller.UploaderPost))
	}

	// --- v2: mobile read-only API ---
	v2Mobile := router.Group("/v2/mobile")
	v2Mobile.Use(gzip.Gzip(gzip.DefaultCompression))
	{
		v2Mobile.GET("/catalog", Utility.Wrapper(Controller.MobileCatalog))
		v2Mobile.GET("/packages/:identifier", Utility.Wrapper(Controller.MobilePackageDetail))
		v2Mobile.GET("/uploaders/:email", Utility.Wrapper(Controller.MobileUploaderDetail))
	}
}
