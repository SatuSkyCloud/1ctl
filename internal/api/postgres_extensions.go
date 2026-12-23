package api

import (
	"fmt"
	"net/url"
)

// PostgresExtension is one installed extension of a database.
type PostgresExtension struct {
	Name             string `json:"name"`
	DefaultVersion   string `json:"default_version,omitempty"`
	InstalledVersion string `json:"installed_version,omitempty"`
}

// PostgresAllowedExtension is an extension the platform installs on request.
type PostgresAllowedExtension struct {
	Name             string `json:"name"`
	Available        bool   `json:"available"`
	DefaultVersion   string `json:"default_version,omitempty"`
	InstalledVersion string `json:"installed_version,omitempty"`
	// Desired is the stored choice; nil when nobody chose yet.
	Desired *bool `json:"desired"`
}

// PostgresExtensionApply is the state of the platform's last change.
type PostgresExtensionApply struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// PostgresDatabaseExtensions lists the extensions of one database.
type PostgresDatabaseExtensions struct {
	Name      string                     `json:"name"`
	Owner     string                     `json:"owner"`
	Allowed   []PostgresAllowedExtension `json:"allowed"`
	Installed []PostgresExtension        `json:"installed"`
	Object    *PostgresExtensionApply    `json:"object"`
	Error     string                     `json:"error,omitempty"`
}

// PostgresExtensions lists the extensions of a cluster, per database.
type PostgresExtensions struct {
	StorageID        string   `json:"storage_id"`
	ServerVersionNum int      `json:"server_version_num"`
	AllowedNames     []string `json:"allowed_extensions"`
	// SelfService names the extensions the database user can create itself.
	SelfService []string                     `json:"self_service_extensions"`
	Databases   []PostgresDatabaseExtensions `json:"databases"`
	Truncated   bool                         `json:"truncated"`
}

// SetPostgresExtensionRequest turns one allowed extension on or off.
type SetPostgresExtensionRequest struct {
	Database string `json:"database"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
}

// PostgresExtensionChange is the accepted change. The platform applies it
// shortly after; GetPostgresExtensions reports the outcome.
type PostgresExtensionChange struct {
	StorageID        string `json:"storage_id"`
	Database         string `json:"database"`
	Name             string `json:"name"`
	Enabled          bool   `json:"enabled"`
	Changed          bool   `json:"changed"`
	ProjectionStatus string `json:"projection_status"`
}

func postgresExtensionsPath(storageID string) string {
	return fmt.Sprintf("/databases/%s/extensions", url.PathEscape(storageID))
}

// GetPostgresExtensions lists the extensions of every database of a cluster.
func GetPostgresExtensions(storageID string) (*PostgresExtensions, error) {
	var resp struct {
		Data PostgresExtensions `json:"data"`
	}
	if err := makeMainAPIRequest("GET", postgresExtensionsPath(storageID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// SetPostgresExtension turns an allowed extension on or off in one database.
func SetPostgresExtension(storageID string, req SetPostgresExtensionRequest) (*PostgresExtensionChange, error) {
	var resp struct {
		Data PostgresExtensionChange `json:"data"`
	}
	if err := makeMainAPIRequest("PUT", postgresExtensionsPath(storageID), req, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}
