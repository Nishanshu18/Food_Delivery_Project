package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"food_delivery/common"
	"food_delivery/component/appctx"
	"food_delivery/component/uploadprovider"
	"food_delivery/middleware"
	"food_delivery/modules/upload/uploadtransport/ginupload"
	"food_delivery/modules/user/usermodel"
	"food_delivery/modules/user/usertransport/ginuser"
	"food_delivery/pubsub/pblocal"
	"food_delivery/routes/restaurantroute"
	"food_delivery/skio"
	"food_delivery/subscriber"
)

func main() {
	// Load .env file first
	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env file")
	}

	// ✅ Fetch variables
	dsn := os.Getenv("DBConnectionStr")
	s3BucketName := os.Getenv("S3BucketName")
	s3Region := os.Getenv("S3Region")
	s3APIKey := os.Getenv("S3APIKey")
	s3SecretKey := os.Getenv("S3SecretKey")
	s3Domain := os.Getenv("S3Domain")
	secretKey := os.Getenv("SYSTEM_SECRET")

	// Initialize S3 provider (dummy if not used)
	s3Provider := uploadprovider.NewS3Provider(s3BucketName, s3Region, s3APIKey, s3SecretKey, s3Domain)

	// Connect to MySQL
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	fmt.Println(db, err)
	db = db.Debug()
	db = db.Debug()

	if err := db.AutoMigrate(&usermodel.User{}); err != nil {
		log.Fatal("Migration failed:", err)
	}

	if err != nil {
		log.Fatalln(err)
	}

	//  Run the main service
	if err := runService(db, s3Provider, secretKey); err != nil {
		log.Fatalln(err)
	}
}

func runService(db *gorm.DB, provider uploadprovider.UploadProvider, secretKey string) error {
	appCtx := appctx.NewAppContext(db, provider, secretKey, pblocal.NewPubsub())

	r := gin.Default()

	r.GET("/foods", func(c *gin.Context) {
		foods := []map[string]interface{}{
			{"id": 1, "name": "Veg Burger", "price": 99, "category": "Fast Food"},
			{"id": 2, "name": "Paneer Tikka", "price": 150, "category": "Indian"},
		}
		c.JSON(200, foods)
	})

	rtEngine := skio.NewEngine()

	if err := rtEngine.Run(appCtx, r); err != nil {
		log.Fatalln(err)
	}

	if err := subscriber.NewEngine(appCtx, rtEngine).Start(); err != nil {
		log.Fatalln()
	}

	r.Use(middleware.Recover(appCtx))

	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "pong"})
	})

	r.StaticFile("/test", "./test.html")
	r.StaticFile("/demo/", "./demo.html")

	v1 := r.Group("/v1")
	v1.POST("/upload", ginupload.Upload(appCtx))
	v1.POST("/register", ginuser.Register(appCtx))
	v1.POST("/login", ginuser.Login(appCtx))
	v1.GET("/profile", middleware.RequireAuth(appCtx), ginuser.GetProfile(appCtx))

	v1.GET("/encode-uid", func(c *gin.Context) {
		type reqData struct {
			DbType int `form:"type"`
			RealId int `form:"id"`
		}
		var d reqData
		c.ShouldBind(&d)
		c.JSON(http.StatusOK, gin.H{"id": common.NewUID(uint32(d.RealId), d.DbType, 1)})
	})

	restaurantroute.Routes(v1, appCtx)

	admin := v1.Group(
		"/admin",
		middleware.RequireAuth(appCtx),
		middleware.RequireRoles(appCtx, "admin"),
	)
	admin.GET("", func(c *gin.Context) {
		c.JSON(http.StatusOK, common.SimpleSucessResponse("ok"))
	})

	r.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "Welcome to Food Delivery API"})
	})

	return r.Run()
}
