package router

import "github.com/gin-gonic/gin"

func RegisterAuthRoutes(rg *gin.RouterGroup, deps Dependencies) {
	rg.POST("/register", deps.AuthHandler.Register)
	rg.POST("/login", deps.AuthHandler.Login)
}
