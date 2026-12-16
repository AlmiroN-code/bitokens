package tables

import "time"

type TableRBACRole struct {
	ID              uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name            string    `gorm:"type:varchar(128);not null;uniqueIndex" json:"name"`
	Description     string    `gorm:"type:text" json:"description"`
	IsSystemRole    bool      `gorm:"default:false" json:"is_system_role"`
	DAC             string    `gorm:"type:varchar(32);default:own-data" json:"dac"`
	CreatedByUserID string    `gorm:"type:varchar(255)" json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (TableRBACRole) TableName() string { return "rbac_roles" }

type TableRBACPermission struct {
	ID        uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	Resource  string `gorm:"type:varchar(128);not null;uniqueIndex:idx_rbac_perm_res_op" json:"resource"`
	Operation string `gorm:"type:varchar(64);not null;uniqueIndex:idx_rbac_perm_res_op" json:"operation"`
}

func (TableRBACPermission) TableName() string { return "rbac_permissions" }

type TableRBACRolePermission struct {
	RoleID       uint `gorm:"primaryKey" json:"role_id"`
	PermissionID uint `gorm:"primaryKey" json:"permission_id"`
}

func (TableRBACRolePermission) TableName() string { return "rbac_role_permissions" }

type TableGovernanceUser struct {
	ID               string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Name             string    `gorm:"type:varchar(255);not null" json:"name"`
	Email            string    `gorm:"type:varchar(255);uniqueIndex" json:"email"`
	IsServiceAccount bool      `gorm:"default:false" json:"is_service_account"`
	Active           *bool     `gorm:"default:true" json:"active"`
	RoleID           *uint     `gorm:"index" json:"role_id"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (TableGovernanceUser) TableName() string { return "governance_users" }

type TableGovernanceUserTeam struct {
	UserID      string    `gorm:"primaryKey;type:varchar(255)" json:"user_id"`
	TeamID      string    `gorm:"primaryKey;type:varchar(255);index" json:"team_id"`
	Source      string    `gorm:"type:varchar(32);default:manual" json:"source"`
	CreatedAt   time.Time `json:"created_at"`
}

func (TableGovernanceUserTeam) TableName() string { return "governance_user_teams" }

type TableBusinessUnit struct {
	ID        string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Name      string    `gorm:"type:varchar(255);not null;uniqueIndex" json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TableBusinessUnit) TableName() string { return "governance_business_units" }

type TableBusinessUnitUser struct {
	BusinessUnitID string    `gorm:"primaryKey;type:varchar(255);index" json:"business_unit_id"`
	UserID         string    `gorm:"primaryKey;type:varchar(255);index" json:"user_id"`
	Source         string    `gorm:"type:varchar(32);default:manual" json:"source"`
	CreatedAt      time.Time `json:"created_at"`
}

func (TableBusinessUnitUser) TableName() string { return "business_unit_users" }

type TableProject struct {
	ID            string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Name          string    `gorm:"type:varchar(255);not null;uniqueIndex" json:"name"`
	Description   string    `gorm:"type:text" json:"description"`
	IsActive      bool      `gorm:"default:true" json:"is_active"`
	ExpiresAt     *time.Time `json:"expires_at"`
	AccessRule    string    `gorm:"type:varchar(32);default:union" json:"access_rule"`
	MembershipMode string   `gorm:"type:varchar(32);default:open" json:"membership_mode"`
	CreatedByUserID string  `gorm:"type:varchar(255)" json:"created_by_user_id"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (TableProject) TableName() string { return "governance_projects" }

type TableProjectMember struct {
	ID        string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	ProjectID string    `gorm:"type:varchar(255);not null;index" json:"project_id"`
	UserID    string    `gorm:"type:varchar(255);not null;index" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TableProjectMember) TableName() string { return "governance_project_members" }
