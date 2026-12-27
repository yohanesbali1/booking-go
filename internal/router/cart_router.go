package router

import "github.com/gin-gonic/gin"

func RegisterCartRoutes(rg *gin.RouterGroup, deps Dependencies) {
	rg.POST("/cart/items", perm(deps.PermissionChecker, "cart:own"), deps.CartHandler.AddItem)
	rg.GET("/cart", perm(deps.PermissionChecker, "cart:own"), deps.CartHandler.GetCart)
	rg.DELETE("/cart/items/:ticket_id", perm(deps.PermissionChecker, "cart:own"), deps.CartHandler.RemoveItem)
	rg.DELETE("/cart", perm(deps.PermissionChecker, "cart:own"), deps.CartHandler.ClearCart)
	rg.POST("/order", perm(deps.PermissionChecker, "order:own"), deps.CartHandler.Order)
}
