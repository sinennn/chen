package auth

import (
	"chen/internal/referrals"
	interlude "chen/pkg/interlude"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type UserProfile struct {
	ID                  string `json:"id"`
	Email               string `json:"email"`
	Username            string `json:"username"`
	UserTag             string `json:"user_tag,omitempty"`
	AvatarID            string `json:"avatar_id"`
	IsPremium           bool   `json:"is_premium"`
	ThemePreference     string `json:"theme_preference,omitempty"`
	ReferralCode        string `json:"referral_code,omitempty"`
	OnboardingCompleted string `json:"onboarding_completed_at,omitempty"`
	CreatedAt           string `json:"created_at"`
}

const userProfileColumns = "id,email,username,user_tag,avatar_id,is_premium,theme_preference,referral_code,onboarding_completed_at,created_at"

// editableProfileFields are the only columns users may change on their own
// profile. Privileged columns (is_premium, is_super_user, ...) must never be
// added here.
var editableProfileFields = []string{"username", "user_tag", "avatar_id", "theme_preference"}

func RegisterPublicRoutes(rg *gin.RouterGroup) {
	rg.POST("/callback", handleAuthCallback)
	rg.POST("/signout", handleSignOut)
}

func RegisterProtectedRoutes(rg *gin.RouterGroup) {
	rg.GET("/user", handleGetUser)
	rg.POST("/user", handleUpdateUser)
}

// @Summary Auth Callback
// @Description OAuth callback endpoint for authentication providers
// @Tags auth
// @Produce json
// @Success 200 {object} map[string]string
// @Router /auth/callback [post]
func handleAuthCallback(c *gin.Context) {
	// This will be called after successful OAuth
	// For now, just return success
	c.JSON(http.StatusOK, gin.H{
		"message": "Auth callback received",
		"status":  "success",
	})
}

// @Summary Get Current User
// @Description Fetch the current authenticated user's profile
// @Tags auth
// @Produce json
// @Success 200 {object} UserProfile
// @Failure 401 {object} map[string]string
// @Security Bearer
// @Router /auth/user [get]
func handleGetUser(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userIDStr, ok := userID.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	// Query the imported users table through Interlude.
	client := interlude.GetClient()
	data, _, err := client.From("users").
		Select(userProfileColumns, "", false).
		Eq("id", userIDStr).
		Execute()

	if err != nil {
		log.Printf("Error fetching user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})
		return
	}

	// Parse the JSON response
	var users []UserProfile
	if err := json.Unmarshal(data, &users); err != nil {
		log.Printf("Error parsing user data: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse user data"})
		return
	}

	if len(users) == 0 {
		// First sign-in: the user exists in Interlude Auth but has no profile yet.
		profile, err := createUserProfile(client, userIDStr, c.GetString("user_email"))
		if err != nil {
			log.Printf("Error creating user profile: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user profile"})
			return
		}
		users = []UserProfile{profile}
	}

	// Return user data directly (not wrapped in "user" key)
	c.JSON(http.StatusOK, users[0])
}

// @Summary Update Current User
// @Description Update the current authenticated user's profile (username, avatar, etc.)
// @Tags auth
// @Accept json
// @Produce json
// @Param request body map[string]interface{} true "User profile updates"
// @Success 200 {object} UserProfile
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Security Bearer
// @Router /auth/user [post]
func handleUpdateUser(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userIDStr, ok := userID.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updateData := make(map[string]interface{}, len(editableProfileFields))
	for _, field := range editableProfileFields {
		if value, ok := body[field]; ok {
			updateData[field] = value
		}
	}
	if len(updateData) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No editable profile fields provided"})
		return
	}

	client := interlude.GetClient()

	// If updating username, check for uniqueness
	if username, exists := updateData["username"]; exists {
		usernameStr, ok := username.(string)
		if !ok || strings.TrimSpace(usernameStr) == "" || interlude.IsPendingUsername(usernameStr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid username format"})
			return
		}

		// Check if username is already taken by another user
		data, _, err := client.From("users").
			Select("id", "", false).
			Eq("username", usernameStr).
			Neq("id", userIDStr).
			Execute()

		if err != nil {
			log.Printf("Error checking username uniqueness: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to validate username"})
			return
		}

		// Parse response to check if any users found
		var existingUsers []map[string]interface{}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &existingUsers); err == nil && len(existingUsers) > 0 {
				c.JSON(http.StatusConflict, gin.H{"error": "Username is already taken"})
				return
			}
		}
	}

	// An empty tag clears it. Store NULL, not "", because tags must be unique.
	if userTag, exists := updateData["user_tag"]; exists && userTag == "" {
		updateData["user_tag"] = nil
	}

	// If updating user_tag, check for uniqueness
	if userTag := updateData["user_tag"]; userTag != nil {
		userTagStr, ok := userTag.(string)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user_tag format"})
			return
		}

		// Check if user_tag is already taken by another user
		data, _, err := client.From("users").
			Select("id", "", false).
			Eq("user_tag", userTagStr).
			Neq("id", userIDStr).
			Execute()

		if err != nil {
			log.Printf("Error checking user_tag uniqueness: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to validate user_tag"})
			return
		}

		// Parse response to check if any users found
		var existingUsers []map[string]interface{}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &existingUsers); err == nil && len(existingUsers) > 0 {
				c.JSON(http.StatusConflict, gin.H{"error": "User tag is already taken"})
				return
			}
		}
	}

	// Update the user profile through Interlude.
	if themePreference, exists := updateData["theme_preference"]; exists {
		themeKey, ok := themePreference.(string)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid theme_preference format"})
			return
		}

		normalizedTheme := strings.TrimSpace(themeKey)
		allowed, err := referrals.ThemeAccessible(userIDStr, normalizedTheme)
		if err != nil {
			log.Printf("Error validating theme access: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to validate theme access"})
			return
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "Theme is locked"})
			return
		}
		updateData["theme_preference"] = normalizedTheme
	}

	_, _, err := client.From("users").
		Update(updateData, "", "").
		Eq("id", userIDStr).
		Execute()

	if err != nil {
		log.Printf("Error updating user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update user"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "User updated successfully",
	})
}

// @Summary Sign Out
// @Description Sign out the current user
// @Tags auth
// @Produce json
// @Success 200 {object} map[string]string
// @Security Bearer
// @Router /auth/signout [post]
func handleSignOut(c *gin.Context) {
	// Handle sign out logic
	c.JSON(http.StatusOK, gin.H{
		"message": "Successfully signed out",
	})
}

// createUserProfile inserts the profile row for a first-time user. If a
// parallel request created it first, the existing row is returned.
func createUserProfile(client *interlude.Client, userID, email string) (UserProfile, error) {
	row := map[string]any{
		"id":               userID,
		"username":         interlude.PendingUsername(userID),
		"avatar_id":        "",
		"is_premium":       false,
		"is_super_user":    false,
		"theme_preference": "default",
	}
	if email != "" {
		row["email"] = email
	}

	data, _, insertErr := client.From("users").Insert(row, false, "", "", "").Execute()
	if insertErr != nil {
		var err error
		data, _, err = client.From("users").
			Select(userProfileColumns, "", false).
			Eq("id", userID).
			Execute()
		if err != nil {
			return UserProfile{}, errors.Join(insertErr, err)
		}
	}

	var users []UserProfile
	if err := json.Unmarshal(data, &users); err != nil {
		return UserProfile{}, err
	}
	if len(users) == 0 {
		return UserProfile{}, insertErr
	}
	return users[0], nil
}
