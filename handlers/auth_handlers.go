package handlers

import (
	"book-app/services"
	"book-app/utils"
	"fmt"
	"strconv"
	"strings"

	"github.com/graphql-go/graphql"
)

var authService *services.AuthService

func Init(svc *services.AuthService) {
	authService = svc
}

func Register(p graphql.ResolveParams) (interface{}, error) {
	input, ok := p.Args["input"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid input")
	}
	email, _ := input["email"].(string)
	name, _ := input["name"].(string)
	password, _ := input["password"].(string)

	user, token, err := authService.Register(p.Context, email, name, password)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"accessToken": token, "user": user}, nil
}

func Login(p graphql.ResolveParams) (interface{}, error) {
	email, _ := p.Args["email"].(string)
	password, _ := p.Args["password"].(string)

	user, token, err := authService.Login(p.Context, email, password)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"accessToken": token, "user": user}, nil
}

func Me(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	return authService.GetUserByID(p.Context, principal.ID)
}

func Users(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil || principal.Role != "admin" {
		return nil, fmt.Errorf("forbidden")
	}

	limit, offset := 20, 0
	if v, ok := p.Args["limit"].(int); ok {
		limit = v
	}
	if v, ok := p.Args["offset"].(int); ok {
		offset = v
	}

	page, err := authService.ListUsers(p.Context, limit, offset)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"users": page.Users,
		"total": page.Total,
	}, nil
}

func RequestPasswordReset(p graphql.ResolveParams) (interface{}, error) {
	email, ok := p.Args["email"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid email")
	}
	if err := authService.RequestPasswordReset(p.Context, strings.TrimSpace(email)); err != nil {
		return nil, err
	}
	return true, nil
}

func ResetPassword(p graphql.ResolveParams) (interface{}, error) {
	token, _ := p.Args["token"].(string)
	newPassword, _ := p.Args["newPassword"].(string)
	if err := authService.ResetPassword(p.Context, token, newPassword); err != nil {
		return nil, err
	}
	return true, nil
}

func ChangePassword(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	oldPassword, _ := p.Args["oldPassword"].(string)
	newPassword, _ := p.Args["newPassword"].(string)
	if err := authService.ChangePassword(p.Context, principal.ID, oldPassword, newPassword); err != nil {
		return nil, err
	}
	return true, nil
}

func UpdateProfile(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	input, ok := p.Args["input"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid input")
	}
	name, _ := input["name"].(string)
	return authService.UpdateProfile(p.Context, principal.ID, name)
}

// --- Admin handlers ---

func DeactivateUser(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil || principal.Role != "admin" {
		return nil, fmt.Errorf("forbidden")
	}
	targetID, err := argID(p, "id")
	if err != nil {
		return nil, err
	}
	return authService.SetUserActive(p.Context, principal.ID, targetID, false)
}

func ActivateUser(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil || principal.Role != "admin" {
		return nil, fmt.Errorf("forbidden")
	}
	targetID, err := argID(p, "id")
	if err != nil {
		return nil, err
	}
	return authService.SetUserActive(p.Context, principal.ID, targetID, true)
}

func DeleteUser(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil || principal.Role != "admin" {
		return nil, fmt.Errorf("forbidden")
	}
	targetID, err := argID(p, "id")
	if err != nil {
		return nil, err
	}
	if err := authService.DeleteUser(p.Context, principal.ID, targetID); err != nil {
		return nil, err
	}
	return true, nil
}

func ChangeUserRole(p graphql.ResolveParams) (interface{}, error) {
	principal := utils.GetAuthenticatedUser(p.Context)
	if principal == nil || principal.Role != "admin" {
		return nil, fmt.Errorf("forbidden")
	}
	targetID, err := argID(p, "id")
	if err != nil {
		return nil, err
	}
	role, _ := p.Args["role"].(string)
	return authService.ChangeUserRole(p.Context, principal.ID, targetID, role)
}

// argID extracts a GraphQL ID arg and parses it to int64.
func argID(p graphql.ResolveParams, key string) (int64, error) {
	raw, ok := p.Args[key].(string)
	if !ok {
		return 0, fmt.Errorf("missing or invalid %s", key)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s", key)
	}
	return id, nil
}
