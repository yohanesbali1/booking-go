package router

import "github.com/gin-gonic/gin"

func RegisterQueueRoutes(api *gin.RouterGroup, deps Dependencies) {
	api.POST("/queue/join", perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.Join)
	api.GET("/queue/status", perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.Status)
	api.POST("/queue/heartbeat", perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.Heartbeat)
	api.POST("/queue/leave", perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.Leave)
	api.POST("/queue/validate", deps.QueueGuard, perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.Validate)
	api.DELETE("/queue/token", perm(deps.PermissionChecker, "queue:access"), deps.QueueHandler.DeleteToken)
}
