package dto

type SetUserRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

type UserRoleResource struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}
