package router

import "github.com/gin-gonic/gin"

func RegisterUserRoutes(rg *gin.RouterGroup, deps Dependencies) {
	rg.GET("/me", perm(deps.PermissionChecker, "booking:own"), deps.UserHandler.Me)
	rg.PATCH("/me", perm(deps.PermissionChecker, "booking:own"), deps.UserHandler.UpdateMe)
	rg.DELETE("/me", perm(deps.PermissionChecker, "booking:own"), deps.UserHandler.DeleteMe)
}
