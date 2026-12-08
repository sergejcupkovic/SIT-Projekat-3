package resilience

import (
	notificationspb "stashr/proto/notifications"
	storagepb "stashr/proto/storage"
	userspb "stashr/proto/users"
)

var RetryableMethods = []string{
	userspb.UsersService_GetLimits_FullMethodName,
	userspb.UsersService_ValidateResetToken_FullMethodName,
	userspb.UsersService_ListUsers_FullMethodName,
	userspb.QuotaRequestService_ListMyQuotaRequests_FullMethodName,
	userspb.QuotaRequestService_ListQuotaRequests_FullMethodName,
	userspb.QuotaService_GetQuota_FullMethodName,

	storagepb.StorageService_BrowseFolder_FullMethodName,
	storagepb.StorageService_GetQuota_FullMethodName,
	storagepb.StorageService_VerifyFileIntegrity_FullMethodName,

	notificationspb.NotificationService_GetNotifications_FullMethodName,
}

var SlowMethods = map[string]bool{
	storagepb.StorageService_VerifyFileIntegrity_FullMethodName: true,
}
