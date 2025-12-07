// File: system/user/interfaces.go
package models

import "time"

// User represents an individual user account within the Farmer application.
// It holds profile information, authentication details (though secrets are handled carefully),
// permissions, and metadata.
type User struct {
	// ID is a unique identifier for the user (e.g., a UUID or a generated string).
	ID string `json:"id" yaml:"id"`

	// Username is the primary login identifier for the user. It should be unique.
	Username string `json:"username" yaml:"username"`

	// AuthSecret is a placeholder for the user's authentication secret (e.g., hashed password, API token).
	// It is explicitly marked to be omitted from direct JSON/YAML serialization (`json:"-" yaml:"-"`)
	// for security reasons. Actual storage and handling of secrets should be done securely,
	// often involving hashing for passwords or secure storage for tokens.
	AuthSecret string `json:"authSecret" yaml:"authSecret"` // Hashed password or token, NOT serialized.

	// AuthMethod indicates the authentication method configured for this user (e.g., "password", "token", "oauth").
	AuthMethod string `json:"authMethod" yaml:"authMethod"`

	// Email of the user, can be used for notifications or recovery.
	Email string `json:"email,omitempty" yaml:"email,omitempty"`

	// FullName of the user.
	FullName string `json:"fullName,omitempty" yaml:"fullName,omitempty"`

	// Permissions is a list of strings representing the user's permissions or roles.
	// The interpretation of these strings (e.g., "admin", "ground:read:my_ground", "scenario:execute:backup_script")
	// depends on the authorization logic implemented in the application.
	Permissions []string `json:"permissions,omitempty" yaml:"permissions,omitempty"`

	// IsActive indicates whether the user account is currently active or disabled.
	IsActive bool `json:"isActive" yaml:"isActive"`

	// Metadata can store additional, arbitrary key-value information associated with the user.
	// This could include preferences, profile details, or application-specific data.
	Metadata map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`

	// CreatedAt records the timestamp when the user account was created.
	CreatedAt time.Time `json:"createdAt" yaml:"createdAt"`

	// UpdatedAt records the timestamp of the last modification to the user account.
	UpdatedAt time.Time `json:"updatedAt,omitempty" yaml:"updatedAt,omitempty"`

	// LastLogin records the timestamp of the user's last successful login.
	LastLoginAt time.Time `json:"lastLoginAt,omitempty" yaml:"lastLoginAt,omitempty"`
}

// AccessControlEntry (ACE) could define a more granular permission.
// For simplicity, we are starting with string-based permissions in the User struct.
// If more complex ACLs are needed, this struct (or similar) could be used.
// Example:
// type AccessControlEntry struct {
// 	PrincipalID string   // User ID or Role ID
// 	Resource    string   // e.g., "ground:default", "scenario:reports/*"
// 	Actions     []string // e.g., "read", "write", "execute", "delete", "list"
// 	Effect      string   // "allow" or "deny"
// }

// Session represents an active user session.
// This might be used if session management involves more than just a current user object,
// e.g., session tokens, expiry times, IP addresses.
// For now, the active user is primarily tracked by the user.Manager.
// type Session struct {
// 	ID        string    `json:"id"`
// 	UserID    string    `json:"userId"`
// 	Token     string    `json:"-"` // Session token, not serialized
// 	CreatedAt time.Time `json:"createdAt"`
// 	ExpiresAt time.Time `json:"expiresAt"`
// 	IPAddress string    `json:"ipAddress,omitempty"`
// 	UserAgent string    `json:"userAgent,omitempty"`
// }
