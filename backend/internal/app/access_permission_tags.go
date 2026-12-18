package app

const (
	accessSystemUserAdministratorTagID      int64 = -3
	accessSystemUserCredentialOperatorTagID int64 = -4

	accessSystemAdministratorKey      = "administrator"
	accessSystemCredentialOperatorKey = "credential_operator"
)

func credentialOperatorPermissionKeys() []string {
	return []string{
		permissionCredentialsView,
		permissionCredentialsManage,
		permissionCredentialInspectionManage,
		permissionProxiesUse,
		permissionInsightsUsageRead,
		permissionInsightsBillingRead,
		permissionInsightsRecordsRead,
	}
}
