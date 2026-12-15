package main

import (
	"OBPkg/Config"
	"OBPkg/Router"
	"OBPkg/Utility"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"OBPkg/Model"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/ymzuiku/hit"
)

func main() {
	cfgFile := flag.String("c", "./obpkg.json", "Config file used by the server")
	flag.Parse()
	Config.InitConfig(*cfgFile)
	if err := Config.LoadDevSpec(Config.CurrentConfig.DevSpecFile); err != nil {
		log.Printf("Warning: failed to load devspec: %v", err)
	}
	Utility.InitDescriptionTemplateCache(Config.CurrentConfig.TemplateDir)
	Utility.InitEmailTemplateCache(Config.CurrentConfig.EmailTemplateDir)
	gin.SetMode(hit.If(Config.CurrentConfig.Gin.Debug, gin.DebugMode, gin.ReleaseMode).(string))

	router := gin.New()
	router.Use(gin.Recovery())
	router.SetTrustedProxies([]string{"127.0.0.1"})
	corsConfig := cors.DefaultConfig()
	if len(Config.CurrentConfig.Gin.AllowOrigin) == 0 ||
		(len(Config.CurrentConfig.Gin.AllowOrigin) == 1 && Config.CurrentConfig.Gin.AllowOrigin[0] == "*") {
		corsConfig.AllowAllOrigins = true
	} else {
		corsConfig.AllowOrigins = Config.CurrentConfig.Gin.AllowOrigin
	}
	corsConfig.AllowMethods = []string{"OPTION", "HEAD", "GET", "POST", "PUT", "DELETE"}
	corsConfig.AllowHeaders = []string{"Authorization", "Content-Type", "Range", "Sentry-Trace"}
	corsConfig.ExposeHeaders = []string{"Accept-Ranges", "Content-Range"}
	router.Use(cors.New(corsConfig))
	Router.SetRoutes(router)

	var gormMode string
	if Config.CurrentConfig.MySql.Debug {
		gormMode = "Debug"
	} else {
		gormMode = "Release"
	}

	// Send startup notification to Discord
	startupDetails := []Utility.DiscordEmbedField{
		{Name: "Status", Value: "Application Started Successfully", Inline: false},
		{Name: "Listening On", Value: Config.CurrentConfig.Gin.Address, Inline: true},
		{Name: "Gin Mode", Value: gin.Mode(), Inline: true},
		{Name: "Gorm Mode", Value: gormMode, Inline: true},
	}
	// UserID 0 and Privilege -1 can signify a system event
	Utility.LogAuditEvent("OBPkg Application Startup", startupDetails, 0, Model.Privilege(-1))

	// SIGHUP handler for hot-reloading all configs and templates
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGHUP)
	go func() {
		for range sigCh {
			log.Println("SIGHUP received, reloading all configs and templates...")
			if err := Config.LoadDevSpec(Config.CurrentConfig.DevSpecFile); err != nil {
				log.Printf("Failed to reload devspec: %v", err)
			} else {
				log.Println("DevSpec config reloaded successfully")
			}
			Utility.DescTplCache.Reload()
			Utility.EmailTplCache.Reload()
			log.Println("All configs and templates reloaded")
		}
	}()

	var err error
	if Config.CurrentConfig.Gin.TLS {
		fmt.Printf("Server starting with TLS on %s\n", Config.CurrentConfig.Gin.Address)
		err = router.RunTLS(Config.CurrentConfig.Gin.Address, Config.CurrentConfig.Gin.CertFile, Config.CurrentConfig.Gin.KeyFile)
	} else {
		fmt.Printf("Server starting without TLS on %s\n", Config.CurrentConfig.Gin.Address)
		err = router.Run(Config.CurrentConfig.Gin.Address)
	}
	if err != nil {
		failureDetails := []Utility.DiscordEmbedField{
			{Name: "Status", Value: "Application Failed to Start!", Inline: false},
			{Name: "Error", Value: err.Error(), Inline: false},
			{Name: "Listening On", Value: Config.CurrentConfig.Gin.Address, Inline: true},
			{Name: "TLS Attempted", Value: fmt.Sprintf("%t", Config.CurrentConfig.Gin.TLS), Inline: true},
			{Name: "Gorm Mode", Value: gormMode, Inline: true},
		}
		Utility.LogAuditEvent("OBPkg Application CRITICAL FAILURE", failureDetails, 0, Model.Privilege(-1))
		panic(err)
	}
}
